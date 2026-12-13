package dugum

// ★★★ BU DOSYA SİZİN YAZACAĞINIZ KISIMDIR (Görev A: sistem çağrılarıyla diske yazma) ★★★
//
// DiskDepo, Depo arayüzünü (depo.go) diske yazarak gerçekleştirmektedir. Düğüm
// "-depo disk" parametresiyle (docker-compose.yml'de DEPO=disk) bu depoyu kullanmaktadır.
// Bütün ayrıntılar ödev dokümanının "Görev A" bölümündedir. Özet:
//
// DOSYALAR (veri klasöründe, ikisi de yalnızca sona ekleme ile yazılmaktadır):
//
//	metin.dat   [id: uint64][uzunluk: uint32][crc32: uint32][metin: uzunluk bayt]
//	vektor.dat  [id: uint64][384 × float32]            (sabit 1544 bayt)
//
//	Bütün sayılar little-endian'dır. crc32, metin baytlarının IEEE CRC32 değeridir.
//
// KAYDET (yazma sırası değiştirilmemelidir):
//
//  1. metin.dat sonuna ekleyiniz → fsync
//  2. vektor.dat sonuna ekleyiniz → fsync
//  3. Ancak bundan sonra nil döndürünüz.
//
//	Aynı id ikinci kez gelirse diske yazmadan nil döndürünüz.
//
// AÇILIŞ (kill -9 sonrası kurtarma):
//
//  1. metin.dat'ı baştan okuyunuz, her kaydın CRC'sini doğrulayınız ve bellekte
//     id → dosya ofseti haritasını kurunuz. Sondaki yarım ya da bozuk kaydı
//     ftruncate ile kesiniz.
//  2. vektor.dat boyutu 1544'ün katı değilse sondaki yarım kaydı kesiniz.
//     (metin.dat'ta olmayan id'lerin vektörleri ne olacak? Kurgulayınız.)
//  3. vektor.dat'ı mmap ile belleğe eşleyiniz.
//
// ARA:
//
//	mmap edilmiş vektor.dat üzerinde brute-force iç çarpım yapınız (vektor.IcCarpim,
//	vektor.EnIyiK hazırdır). Dosya büyüdükçe eşlemenin nasıl genişletileceğini
//	kurgulayınız ve README'de açıklayınız. Ara sürerken Kaydet gelebilmektedir.
//
// Kullanılabilecek paketler: os, syscall, golang.org/x/sys/unix, encoding/binary,
// hash/crc32, sync. Hazır veritabanı kütüphanesi kullanılamaz.

import (
	"encoding/binary" // LittleEndian
	"errors"          // New
	"fmt"             // Errorf
	"hash/crc32"      // ChecksumIEEE
	"os"              // File, OpenFile, MkdirAll
	"path/filepath"   // Join
	"sync"            // RWMutex

	"vektordeposu/vektor" // Sonuc
)

const (
	baslikBoyu      = 16             // metin.dat kayıt başlığı: id (8) + uzunluk (4) + crc32 (4)
	vektorBoyu      = 1536           // 384 × float32
	vektorKayitBoyu = 8 + vektorBoyu // vektor.dat'ta bir kayıt: id (8) + vektör = 1544
)

type DiskDepo struct {
	klasor string

	mu sync.RWMutex // Kaydet ve Ara aynı anda çalışabilmektedir

	metinDosya  *os.File // açık metin.dat
	vektorDosya *os.File // açık vektor.dat

	harita    map[uint64]int64 // id → kaydın metin.dat'taki başlangıç konumu
	metinBoyu int64            // metin.dat'ın şu anki boyu (yeni kayıt buradan başlar)

	// TODO (Merve): mmap edilmiş bölge
}

// AcDiskDepo, klasördeki dosyaları açmakta (yoksa oluşturmakta) ve depoyu
// kullanıma hazırlamaktadır.
//
// TODO (2. hafta): açılışta metin.dat'ı tarayıp haritayı kurmak, CRC doğrulamak ve
// yarım sonu ftruncate ile kesmek (kurtarma, ödev metni 5.3). O zamana kadar harita
// boş başlamaktadır; yani düğüm yeniden açılınca idempotentlik yalnızca o açılıştan
// sonra gelen kayıtlar için geçerlidir.
func AcDiskDepo(klasor string) (*DiskDepo, error) {
	// Veri klasörü yoksa oluştur
	if err := os.MkdirAll(klasor, 0755); err != nil {
		return nil, err
	}

	// İki dosyayı aç. O_APPEND: her write dosyanın sonuna yapılır (append-only).
	metinD, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	vektorD, err := os.OpenFile(filepath.Join(klasor, "vektor.dat"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		metinD.Close()
		return nil, err
	}

	// Yeni kaydın metin.dat'ta nereden başlayacağını bilmek için mevcut boyu al
	st, err := metinD.Stat()
	if err != nil {
		metinD.Close()
		vektorD.Close()
		return nil, err
	}
	return &DiskDepo{
		klasor:      klasor,
		metinDosya:  metinD,
		vektorDosya: vektorD,
		harita:      map[uint64]int64{},
		metinBoyu:   st.Size(),
	}, nil
}

// ekle, baytları dosyanın sonuna yazmakta ve diske zorlamaktadır (write → fsync).
func ekle(f *os.File, b []byte) error {
	if _, err := f.Write(b); err != nil {
		return err
	}
	return f.Sync()
}

// Kaydet, ödev metni 5.2'deki sırayı uygulamaktadır:
// metin.dat → fsync → vektor.dat → fsync → nil.
func (d *DiskDepo) Kaydet(id uint64, metin string, v []byte) error {
	if len(v) != vektorBoyu {
		return fmt.Errorf("vektör %d bayt olmalıdır, %d bayt geldi", vektorBoyu, len(v))
	}
	if metin == "" {
		return errors.New("boş metin kaydedilemez")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	// Aynı id ikinci kez geldiyse hiçbir şey yazmadan başarılı dön (idempotent).
	if _, var_ := d.harita[id]; var_ {
		return nil
	}

	// metin.dat kaydı: [id][uzunluk][crc32][metin], tek write ile yazılır
	kayit := make([]byte, baslikBoyu+len(metin))
	binary.LittleEndian.PutUint64(kayit[0:8], id)
	binary.LittleEndian.PutUint32(kayit[8:12], uint32(len(metin)))
	binary.LittleEndian.PutUint32(kayit[12:16], crc32.ChecksumIEEE([]byte(metin)))
	copy(kayit[baslikBoyu:], metin)

	// vektor.dat kaydı: [id][384 × float32]
	vk := make([]byte, vektorKayitBoyu)
	binary.LittleEndian.PutUint64(vk[0:8], id)
	copy(vk[8:], v)

	// 1. metin.dat → fsync
	if err := ekle(d.metinDosya, kayit); err != nil {
		return err
	}
	// 2. vektor.dat → fsync
	if err := ekle(d.vektorDosya, vk); err != nil {
		return err
	}
	// 3. Ancak şimdi haritaya ekle ve başarılı dön
	d.harita[id] = d.metinBoyu
	d.metinBoyu += int64(len(kayit))
	return nil
}

func (d *DiskDepo) Getir(id uint64) (string, bool, error) {
	// TODO: id → ofset haritasından metin.dat'taki yeri bulunuz (pread kullanılabilir).
	return "", false, ErrYapilmadi
}

func (d *DiskDepo) Ara(sorgu []float32, k int) ([]vektor.Sonuc, error) {
	// TODO
	return nil, ErrYapilmadi
}

func (d *DiskDepo) Sayi() int {
	// TODO
	return 0
}

func (d *DiskDepo) Kapat() error {
	// TODO: munmap, close
	return nil
}
