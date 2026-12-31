package dugum

// disk_ara.go — Merve'nin parçası: vektor.dat'ı mmap ile belleğe eşleyip
// en yakın vektörleri bulan kısım. DiskDepo (disk.go) bu dosyadaki
// fonksiyonları çağırır; bu dosya disk.go'dan hiçbir şey çağırmaz.

import (
	"encoding/binary" // LittleEndian: baytları sayıya çevirmek
	"log"             // Printf
	"math"            // Float32frombits
	"os"              // File
	"sync"            // RWMutex
	"syscall"         // Mmap, Munmap

	"vektordeposu/vektor" // Bayt, Sonuc
)

// kayitBoyu, vektor.dat'taki bir kaydın bayt uzunluğudur: 8 (id) + 1536 (vektör) = 1544.
const kayitBoyu = 8 + vektor.Bayt

// enAzEsleme, ilk büyütmede ayrılan en küçük eşleme boyudur (64 MB).
const enAzEsleme = 64 << 20

// VektorEsleme, mmap edilmiş vektor.dat'ı ve onu koruyan kilidi tutar.
type VektorEsleme struct {
	mu     sync.RWMutex // Tara okuma kilidi, Buyut ve Kapat yazma kilidi alır
	dosya  *os.File     // Meryem'in açtığı vektor.dat (kapatmak Meryem'in işi)
	esleme []byte       // mmap'in döndürdüğü bellek bölgesi
	adet   int          // eşlemede geçerli (okunabilir) kayıt sayısı
}

// YeniEsleme, açık vektor.dat dosyasını mmap ile belleğe eşler.
// AcDiskDepo, kurtarma (ftruncate) bittikten SONRA çağırır.
func YeniEsleme(f *os.File) (*VektorEsleme, error) {
	bilgi, err := f.Stat() // fstat: dosyanın boyunu öğren
	if err != nil {
		return nil, err
	}
	boyut := int(bilgi.Size()) // Kaç kayıt olduğunu hesaplar
	e := &VektorEsleme{dosya: f, adet: boyut / kayitBoyu}

	if boyut == 0 { // boş dosya eşlenemez; ilk kayıtta Buyut eşleyecek
		return e, nil
	}

	m, err := syscall.Mmap(int(f.Fd()), 0, boyut, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil { // Eşleme başarısız olursa hata döner
		return nil, err
	}
	e.esleme = m
	return e, nil
}

// Buyut, dosyaya yeni kayıt eklendiğinde çağrılır. Kaydet, iki fsync
// bittikten SONRA çağırır. yeniAdet: dosyadaki toplam kayıt sayısı.
func (e *VektorEsleme) Buyut(yeniAdet int) error {
	e.mu.Lock() // yazma kilidi: eşlemeyi değiştirirken kimse aramasın
	defer e.mu.Unlock()

	gereken := yeniAdet * kayitBoyu
	if gereken > len(e.esleme) { // eşleme yetmiyor: büyüt
		yeniBoyut := 2 * len(e.esleme)
		if yeniBoyut < enAzEsleme {
			yeniBoyut = enAzEsleme
		}
		for yeniBoyut < gereken {
			yeniBoyut *= 2
		}
		m, err := syscall.Mmap(int(e.dosya.Fd()), 0, yeniBoyut, syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			return err // eski eşleme hâlâ sağlam, aramalar devam eder
		}
		eski := e.esleme
		e.esleme = m // önce yeni pencereye geç
		if eski != nil {
			if err := syscall.Munmap(eski); err != nil { // eski pencereyi kapat
				log.Printf("eski eşleme kaldırılamadı: %v", err)
			}
		}
	}
	e.adet = yeniAdet // artık Tara yeni kayıtları da görür
	return nil
}

// Tara, sorguya en yakın k kaydın id ve skorunu döndürür. Metin boştur;
// metni DiskDepo.Ara metin.dat'tan okuyup doldurur.
func (e *VektorEsleme) Tara(sorgu []float32, k int) []vektor.Sonuc {
	if k <= 0 || len(sorgu) != vektor.Boyut { // geçersiz istek: arama yapma
		return nil
	}
	e.mu.RLock() // okuma kilidi: aramalar aynı anda olabilir, Buyut beklesin
	defer e.mu.RUnlock()

	enIyi := make([]vektor.Sonuc, 0, k+1) // "en iyi k aday" listesi

	for i := 0; i < e.adet; i++ {
		kayit := e.esleme[i*kayitBoyu : (i+1)*kayitBoyu] // i. kaydın 1544 baytı
		id := binary.LittleEndian.Uint64(kayit[0:8])     // ilk 8 bayt: id

		var skor float32
		for j := 0; j < vektor.Boyut; j++ { // 384 sayı
			x := math.Float32frombits(binary.LittleEndian.Uint32(kayit[8+j*4:]))
			skor += float32(x * sorgu[j]) // iç çarpım
		}

		if len(enIyi) < k { // liste daha dolmadı: direkt ekle
			enIyi = append(enIyi, vektor.Sonuc{ID: id, Skor: skor})
			enIyi = vektor.EnIyiK(enIyi, k)
			continue
		}
		son := enIyi[k-1] // listedeki en kötü aday
		if skor > son.Skor || (skor == son.Skor && id < son.ID) {
			enIyi = append(enIyi, vektor.Sonuc{ID: id, Skor: skor})
			enIyi = vektor.EnIyiK(enIyi, k) // sırala, en kötüyü at
		}
	}
	return enIyi
}

// Kapat, eşlemeyi kaldırır (munmap). Dosyayı kapatmaz.
func (e *VektorEsleme) Kapat() error {
	e.mu.Lock() // devam eden aramalar bitsin
	defer e.mu.Unlock()

	if e.esleme == nil { // hiç eşlenmemiş (boş dosya) ya da zaten kapalı
		return nil
	}
	err := syscall.Munmap(e.esleme) // pencereyi kapat
	e.esleme = nil
	e.adet = 0 // bundan sonra Tara çağrılırsa çökmesin, boş dönsün
	return err

}
