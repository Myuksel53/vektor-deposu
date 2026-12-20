package koordinator

// ShardYerlesim (Görev B, Üye 3). Katalog tipi katalog.go'dandır (Üye 4).

import (
	"context"
	"sort"
	"sync"
	"time"

	"vektordeposu/kumepb"
	"vektordeposu/vektor"
)

const (
	ShardSayisi      = 1024 // README'ye gerekçe: çok shard → T1 dağılım ölçütü (±%20) rahat tutar
	kaydetZamanAsimi = 3 * time.Second
	getirZamanAsimi  = 1 * time.Second
	araZamanAsimi    = 2 * time.Second
)

type ShardYerlesim struct {
	kume    *Kume
	kopya   int    // R
	veri    string // katalog.log'un klasörü
	katalog *Katalog
}

// YeniShardYerlesim, katalogu diskten yükleyip yerleşimi hazırlamaktadır.
func YeniShardYerlesim(kume *Kume, kopya int, veri string) (*ShardYerlesim, error) {
	kat, err := KatalogAc(veri)
	if err != nil {
		return nil, err
	}
	return &ShardYerlesim{kume: kume, kopya: kopya, veri: veri, katalog: kat}, nil
}

// ---- Shard hesabı -------------------------------------------------------

func karistir(x uint64) uint64 { // splitmix64: sıralı id'leri de eşit dağıtır
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func shardOf(id uint64) int { return int(karistir(id) % ShardSayisi) }

// adaylar: canlı üyeleri, bu shard için tercih sırasına dizer (rendezvous hashing).
// İlk R tanesi asıl kopyalar, kalanlar yedek düğümlerdir. Düğüm ölünce listeden
// düşer, sıradaki yedek devreye girer. Kaydın gerçekte hangi düğümlerde olduğu
// katalogda tutulduğu için harita değişse bile eski kayıtlar bulunur.
func (y *ShardYerlesim) adaylar(shard int) []Uye {
	uyeler := append([]Uye(nil), y.kume.CanliUyeler()...)
	sort.Slice(uyeler, func(i, j int) bool {
		si := karistir(uint64(shard)<<32 | uint64(uyeler[i].ID))
		sj := karistir(uint64(shard)<<32 | uint64(uyeler[j].ID))
		return si > sj
	})
	return uyeler
}

// ---- gRPC çağrıları (basit_yerlesim.go ile aynı biçimde) ----------------

func (y *ShardYerlesim) dugumeKaydet(ctx context.Context, u Uye, id uint64, metin string, v []byte) error {
	c, err := y.kume.Istemci(u.ID)
	if err != nil {
		return err
	}
	_, err = c.Kaydet(ctx, &kumepb.KaydetIstek{Id: id, Metin: metin, Vektor: v})
	return err
}

func (y *ShardYerlesim) dugumdenGetir(ctx context.Context, dugumID uint32, id uint64) (string, bool, error) {
	c, err := y.kume.Istemci(dugumID)
	if err != nil {
		return "", false, err
	}
	g, err := c.Getir(ctx, &kumepb.GetirIstek{Id: id})
	if err != nil {
		return "", false, err
	}
	return g.Metin, g.Bulundu, nil
}

func (y *ShardYerlesim) dugumdenAra(ctx context.Context, u Uye, v []byte, k int) ([]vektor.Sonuc, error) {
	c, err := y.kume.Istemci(u.ID)
	if err != nil {
		return nil, err
	}
	a, err := c.Ara(ctx, &kumepb.AraIstek{Vektor: v, K: uint32(k)})
	if err != nil {
		return nil, err
	}
	sonuclar := make([]vektor.Sonuc, 0, len(a.Sonuclar))
	for _, s := range a.Sonuclar {
		sonuclar = append(sonuclar, vektor.Sonuc{ID: s.Id, Skor: s.Skor, Metin: s.Metin})
	}
	return sonuclar, nil
}

// ---- Ekle ---------------------------------------------------------------

func (y *ShardYerlesim) Ekle(ctx context.Context, id uint64, metin string, v []byte) error {
	if !y.katalog.Ayir(id) { // aynı id için eşzamanlı ADD'lerden yalnızca biri geçer
		return ErrVar
	}
	adaylar := y.adaylar(shardOf(id))
	if len(adaylar) < y.kopya {
		y.katalog.Iptal(id)
		return ErrYetersizKopya
	}

	var onaylilar []uint32
	sonraki := 0
	for len(onaylilar) < y.kopya && sonraki < len(adaylar) {
		eksik := y.kopya - len(onaylilar)
		bitis := sonraki + eksik
		if bitis > len(adaylar) {
			bitis = len(adaylar)
		}
		grup := adaylar[sonraki:bitis]
		sonraki = bitis

		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, u := range grup {
			wg.Add(1)
			go func(u Uye) {
				defer wg.Done()
				c, iptal := context.WithTimeout(ctx, kaydetZamanAsimi)
				defer iptal()
				if err := y.dugumeKaydet(c, u, id, metin, v); err == nil {
					mu.Lock()
					onaylilar = append(onaylilar, u.ID)
					mu.Unlock()
				}
			}(u)
		}
		wg.Wait() // eksik kalırsa döngü sıradaki yedek düğümleri dener (Kaydet idempotent)
	}

	if len(onaylilar) < y.kopya {
		y.katalog.Iptal(id)
		return ErrYetersizKopya
	}
	// OK bir sözdür: R onay + katalog fsync tamamlanmadan nil dönülmez.
	if err := y.katalog.Kesinlestir(id, onaylilar); err != nil {
		y.katalog.Iptal(id)
		return err
	}
	return nil
}

// ---- Getir --------------------------------------------------------------

func (y *ShardYerlesim) Getir(ctx context.Context, id uint64) (string, error) {
	kopyalar, ok := y.katalog.Bul(id)
	if !ok {
		return "", ErrBulunamadi
	}
	// canlı kopyalar önce
	sirali := make([]uint32, 0, len(kopyalar))
	var olu []uint32
	for _, d := range kopyalar {
		if u, var_ := y.kume.Uye(d); var_ && u.Canli {
			sirali = append(sirali, d)
		} else {
			olu = append(olu, d)
		}
	}
	sirali = append(sirali, olu...)

	for _, d := range sirali {
		c, iptal := context.WithTimeout(ctx, getirZamanAsimi)
		metin, bulundu, err := y.dugumdenGetir(c, d, id)
		iptal()
		if err == nil && bulundu {
			return metin, nil
		}
	}
	return "", ErrErisilemez
}

// ---- Sor (scatter-gather) ----------------------------------------------

func (y *ShardYerlesim) Sor(ctx context.Context, v []byte, k int) ([]vektor.Sonuc, int, int, error) {
	uyeler := y.kume.CanliUyeler()
	sorgulanan := len(uyeler)

	c, iptal := context.WithTimeout(ctx, araZamanAsimi)
	defer iptal()

	var mu sync.Mutex
	var wg sync.WaitGroup
	var hepsi []vektor.Sonuc
	cevapVeren := 0
	for _, u := range uyeler {
		wg.Add(1)
		go func(u Uye) {
			defer wg.Done()
			sn, err := y.dugumdenAra(c, u, v, k)
			if err != nil {
				return
			}
			mu.Lock()
			cevapVeren++
			hepsi = append(hepsi, sn...)
			mu.Unlock()
		}(u)
	}
	wg.Wait()

	// kopyalar aynı kaydı iki kez döndürür → tekilleştir; katalogda olmayanı at
	goruldu := map[uint64]bool{}
	var temiz []vektor.Sonuc
	for _, s := range hepsi {
		if goruldu[s.ID] {
			continue
		}
		if _, kayitli := y.katalog.Bul(s.ID); !kayitli {
			continue
		}
		goruldu[s.ID] = true
		temiz = append(temiz, s)
	}
	return vektor.EnIyiK(temiz, k), cevapVeren, sorgulanan, nil
}

func (y *ShardYerlesim) Toplam() int { return y.katalog.Toplam() }
