package dugum

// disk_ara.go — Merve'nin parçası: vektor.dat'ı mmap ile belleğe eşleyip
// en yakın vektörleri bulan kısım. DiskDepo (disk.go) bu dosyadaki
// fonksiyonları çağırır; bu dosya disk.go'dan hiçbir şey çağırmaz.

import (
	"os"      // File
	"sync"    // RWMutex
	"syscall" // Mmap, Munmap

	"vektordeposu/vektor" // Bayt, Sonuc
)

// kayitBoyu, vektor.dat'taki bir kaydın bayt uzunluğudur: 8 (id) + 1536 (vektör) = 1544.
const kayitBoyu = 8 + vektor.Bayt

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
	boyut := int(bilgi.Size())
	e := &VektorEsleme{dosya: f, adet: boyut / kayitBoyu}

	if boyut == 0 { // boş dosya eşlenemez; ilk kayıtta Buyut eşleyecek
		return e, nil
	}

	m, err := syscall.Mmap(int(f.Fd()), 0, boyut, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	e.esleme = m
	return e, nil
}

// Buyut, dosyaya yeni kayıt eklendiğinde çağrılır. Kaydet, iki fsync
// bittikten SONRA çağırır. yeniAdet: dosyadaki toplam kayıt sayısı.
func (e *VektorEsleme) Buyut(yeniAdet int) error {
	// TODO (Adım 7)
	return nil
}

// Tara, sorguya en yakın k kaydın id ve skorunu döndürür. Metin boştur;
// metni DiskDepo.Ara metin.dat'tan okuyup doldurur.
func (e *VektorEsleme) Tara(sorgu []float32, k int) []vektor.Sonuc {
	// TODO (Adım 6)
	return nil
}

// Kapat, eşlemeyi kaldırır (munmap). Dosyayı kapatmaz.
func (e *VektorEsleme) Kapat() error {
	// TODO (Adım 8)
	return nil
}
