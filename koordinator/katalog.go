package koordinator

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// katalog.log kaydı (little-endian):
//
//	[id: uint64][adet: uint32][crc32: uint32][düğüm id: uint32 × adet]
//
// crc32, kendisi dışındaki bütün baytları korur.

//1.BÖLÜM: KAYIT BİÇİMİ, DOSYA AÇMA KURTARMA

const (
	katalogBaslik = 16
	maksKopya     = 64
)

type Katalog struct {
	yazMu sync.Mutex // dosyaya aynı anda tek kişi yazar
	dosya *os.File
	boy   int64 // son sağlam kaydın bittiği yer

	mu       sync.Mutex          // aşağıdaki iki haritayı korur
	kayitlar map[uint64][]uint32 // id → düğümler
	bekleyen map[uint64]bool     // şu an eklenmekte olan id'ler
}

func katalogCRC(b []byte) uint32 {
	c := crc32.ChecksumIEEE(b[:12])
	return crc32.Update(c, crc32.IEEETable, b[katalogBaslik:])
}

func katalogKaydi(id uint64, dugumler []uint32) []byte {
	b := make([]byte, katalogBaslik+4*len(dugumler))
	binary.LittleEndian.PutUint64(b[0:], id)
	binary.LittleEndian.PutUint32(b[8:], uint32(len(dugumler)))
	for i, d := range dugumler {
		binary.LittleEndian.PutUint32(b[katalogBaslik+4*i:], d)
	}
	binary.LittleEndian.PutUint32(b[12:], katalogCRC(b))
	return b
}

// KatalogAc, katalog.log'u açar (yoksa oluşturur) ve kayıtları belleğe yükler.
func KatalogAc(klasor string) (*Katalog, error) {
	if err := os.MkdirAll(klasor, 0o755); err != nil {
		return nil, err
	}
	yol := filepath.Join(klasor, "katalog.log")
	f, err := os.OpenFile(yol, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	k := &Katalog{dosya: f, kayitlar: map[uint64][]uint32{}, bekleyen: map[uint64]bool{}}
	if err := k.kurtar(); err != nil {
		f.Close()
		return nil, fmt.Errorf("katalog kurtarılamadı: %w", err)
	}
	// Yeni dosyanın adı da kalıcı olsun diye klasör fsync edilir.
	d, err := os.Open(klasor)
	if err != nil {
		f.Close()
		return nil, err
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		f.Close()
		return nil, err
	}
	return k, nil
}

// kurtar, dosyayı baştan okur ve sondaki yarım ya da bozuk kısmı keser.
func (k *Katalog) kurtar() error {
	b, err := io.ReadAll(k.dosya)
	if err != nil {
		return err
	}
	ofset := 0
	for len(b)-ofset >= katalogBaslik {
		adet := int(binary.LittleEndian.Uint32(b[ofset+8:]))
		if adet < 1 || adet > maksKopya {
			break
		}
		son := ofset + katalogBaslik + 4*adet
		if son > len(b) {
			break // yarım kayıt
		}
		kayit := b[ofset:son]
		if binary.LittleEndian.Uint32(kayit[12:]) != katalogCRC(kayit) {
			break // bozuk kayıt
		}
		dugumler := make([]uint32, adet)
		for i := range dugumler {
			dugumler[i] = binary.LittleEndian.Uint32(kayit[katalogBaslik+4*i:])
		}
		k.kayitlar[binary.LittleEndian.Uint64(kayit)] = dugumler
		ofset = son
	}
	if ofset < len(b) {
		log.Printf("katalog: sondaki %d bozuk bayt kesiliyor", len(b)-ofset)
		if err := k.dosya.Truncate(int64(ofset)); err != nil {
			return err
		}
	}
	k.boy = int64(ofset)
	return k.dosya.Sync()
}

//2.BÖLÜM: ID AYIRMA

// Ayir, id'yi eklenmek üzere ayırır. Aynı id için yalnızca bir istek true alır.
func (k *Katalog) Ayir(id uint64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, kayitli := k.kayitlar[id]; kayitli || k.bekleyen[id] {
		return false
	}
	k.bekleyen[id] = true
	return true
}

// Iptal, ekleme başarısız olursa ayrılan id'yi serbest bırakır.
func (k *Katalog) Iptal(id uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.bekleyen, id)
}

// Bul, kaydın hangi düğümlerde olduğunu söyler.
func (k *Katalog) Bul(id uint64) ([]uint32, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	dugumler, kayitli := k.kayitlar[id]
	return dugumler, kayitli
}

// Toplam, katalogdaki kayıt sayısıdır.
func (k *Katalog) Toplam() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.kayitlar)
}

// Kesinlestir, kaydı deftere yazar. nil döndüyse kayıt diskte kalıcıdır.
func (k *Katalog) Kesinlestir(id uint64, dugumler []uint32) error {
	if len(dugumler) < 1 || len(dugumler) > maksKopya {
		return fmt.Errorf("katalog: geçersiz düğüm sayısı: %d", len(dugumler))
	}
	kayit := katalogKaydi(id, dugumler)

	k.yazMu.Lock()
	defer k.yazMu.Unlock()

	_, err := k.dosya.Write(kayit)
	if err == nil {
		err = k.dosya.Sync()
	}
	if err != nil {
		// Yarım satır kalmasın. Kesilemiyorsa defter kapatılır, artık yazılmaz.
		if k.dosya.Truncate(k.boy) != nil {
			k.dosya.Close()
		}
		return err
	}
	k.boy += int64(len(kayit))

	k.mu.Lock()
	defer k.mu.Unlock()
	k.kayitlar[id] = dugumler
	delete(k.bekleyen, id)
	return nil
}
