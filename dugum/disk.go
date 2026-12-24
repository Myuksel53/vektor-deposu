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
	"log"             // Printf
	"os"              // File, OpenFile, MkdirAll
	"path/filepath"   // Join
	"sync"            // RWMutex

	"vektordeposu/vektor" // Sonuc
)

const (
	baslikBoyu      = 16             // metin.dat kayıt başlığı: id (8) + uzunluk (4) + crc32 (4)
	vektorBoyu      = 1536           // 384 × float32
	vektorKayitBoyu = 8 + vektorBoyu // vektor.dat'ta bir kayıt: id (8) + vektör = 1544
	enFazlaMetin    = 16 << 20       // bundan büyük uzunluk alanı bozuk başlık demektir
)

type DiskDepo struct {
	klasor string

	mu sync.RWMutex // Kaydet ve Ara aynı anda çalışabilmektedir

	metinDosya  *os.File // açık metin.dat
	vektorDosya *os.File // açık vektor.dat

	harita    map[uint64]int64 // id → kaydın metin.dat'taki başlangıç konumu
	metinBoyu int64            // metin.dat'ın şu anki boyu (yeni kayıt buradan başlar)

	vek *VektorEsleme // mmap edilmiş vektor.dat (disk_ara.go)
}

// AcDiskDepo, klasördeki dosyaları açmakta (yoksa oluşturmakta), kurtarma
// adımlarını uygulamakta (kurtar) ve depoyu kullanıma hazırlamaktadır.
func AcDiskDepo(klasor string) (*DiskDepo, error) {
	// Veri klasörü yoksa oluştur
	if err := os.MkdirAll(klasor, 0755); err != nil {
		return nil, err
	}

	// İki dosyayı aç. O_APPEND: her write dosyanın sonuna yapılır (append-only).
	metinD, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644) // append olmasaydı düğüm yeniden açıldıktan sonra kaydet kadyı dosyanın  başına yazardo ofset 0 dan
	if err != nil {
		return nil, err
	}
	vektorD, err := os.OpenFile(filepath.Join(klasor, "vektor.dat"), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644) // create olmasaydı düğüm ilk kez açıldığında idosya yoktur-düğüm programı kapanır kümeye hiç katılamazdı
	if err != nil {
		metinD.Close() //
		return nil, err
	}

	// Kurtarma: haritayı kur, yarım ya da uyuşmayan sonları kes
	d := &DiskDepo{klasor: klasor, metinDosya: metinD, vektorDosya: vektorD}
	if err := d.kurtar(); err != nil {
		metinD.Close()
		vektorD.Close()
		return nil, err
	}
	// vektor.dat'ı mmap ile belleğe eşle (disk_ara.go). kurtar'dan SONRA yapılır:
	// yarım kayıtlar kesilmeden eşlenirse kayıt sayısı yanlış hesaplanır.
	vek, err := YeniEsleme(vektorD)
	if err != nil {
		// Eşleme kurulamadı: açık dosyaları kapat, hatayı bildir
		metinD.Close()
		vektorD.Close()
		return nil, err
	}
	d.vek = vek // Ara, Kaydet ve Kapat eşlemeye buradan ulaşır
	return d, nil
}

// kayitKonumu, taramada bulunan bir kaydın id'sini ve metin.dat'taki başlangıç konumunu tutar.
type kayitKonumu struct {
	id    uint64
	ofset int64
}

// kurtar, açılışta (kill -9 sonrası dahil) iki dosyayı tutarlı hâle getirmekte ve
// id → ofset haritasını kurmaktadır
func (d *DiskDepo) kurtar() error {
	// --- metin.dat'ı baştan tara: her kaydın CRC'sini doğrula ---
	st, err := d.metinDosya.Stat() // stat dosyanın boyunu öğrenir
	if err != nil {
		return err
	}
	boy := st.Size()

	var kayitlar []kayitKonumu // sağlam olanlar id ve konumuyla
	var ofset int64
	for ofset < boy { //  dosyanın sonuna kadar tekrarla
		var b [baslikBoyu]byte
		if _, err := d.metinDosya.ReadAt(b[:], ofset); err != nil { //16 baytlık başlığı okurr
			break // başlık yarım
		}
		id := binary.LittleEndian.Uint64(b[0:8]) // başlığı 3 e böldü
		uz := binary.LittleEndian.Uint32(b[8:12])
		crc := binary.LittleEndian.Uint32(b[12:16])
		if uz == 0 || uz > enFazlaMetin {
			break // saçma uzunluk
		}
		metin := make([]byte, uz) //başlığın dediği kadar metni okur
		if _, err := d.metinDosya.ReadAt(metin, ofset+baslikBoyu); err != nil {
			break // dosya metnin ortasında bitti
		}
		if crc32.ChecksumIEEE(metin) != crc { //okunan metnin crcsini hesaplar
			break // aynı değikse bozuk
		}
		kayitlar = append(kayitlar, kayitKonumu{id, ofset}) //listeye ekler sağlam
		ofset += baslikBoyu + int64(uz)                     // ofseti 16 + uz bayt  ileri taşırr
	}

	// --- vektor.dat'taki tam kayıt sayısı (yarım sondaki kayıt sayılmaz) ---
	vst, err := d.vektorDosya.Stat()
	if err != nil {
		return err
	}
	vektorSayisi := vst.Size() / vektorKayitBoyu

	// --- iki dosyayı uyuştur ---
	// Kaydet önce metin.dat'a, sonra vektor.dat'a yazdığı için iki dosyada ortak olan,
	// baştaki n kayıttır. Fazlası, istemciye OK denmemiş yarım kalmış bir Kaydet'tir.
	toplam := int64(len(kayitlar)) //sağlam skayıt sayısı
	n := toplam                    // ikisinin en küçüğü (ortak olan)
	if vektorSayisi < n {
		n = vektorSayisi
	}
	yeniMetinBoyu := ofset
	if n < toplam { //metin fazlaysa //koşul olmassaydı  n= toplam ,düğüm çökerdi ama yarım kalma(kill -9) açılma türünde düğüm çalışırdı
		yeniMetinBoyu = kayitlar[n].ofset //n kaydın başladıüı konum --neden n çünkü liste(kayıt) 0 dan saymaya başlar
	} // değilse taramını bittiği ofset (n ==toplam)

	kayitlar = kayitlar[:n] // o numaralı n çıkarılır-- 4 kayıt varsa kayı0123 var kayıt 4 yok o yüzden n çıkarılır

	if yeniMetinBoyu < boy { //metin.dat Truncate ile kısaltır
		log.Printf("disk: metin.dat'ın sonundaki %d bayt kesiliyor (yarım/bozuk/uyuşmayan kayıt)", boy-yeniMetinBoyu)
		if err := d.metinDosya.Truncate(yeniMetinBoyu); err != nil { // ftruncate- printf olduğu için düğümün günlüğüne yazaar-dccker compose log ike görürsün
			return err
		} //n. kayıt + yarım kayıt gider
		if err := d.metinDosya.Sync(); err != nil { // sync ile kalıcı yapar
			return err
		}
	}
	if vst.Size() > n*vektorKayitBoyu {
		log.Printf("disk: vektor.dat'ın sonundaki %d bayt kesiliyor", vst.Size()-n*vektorKayitBoyu)
		if err := d.vektorDosya.Truncate(n * vektorKayitBoyu); err != nil { // n *1544 fazla bayt varsa
			return err //kes
		}
		if err := d.vektorDosya.Sync(); err != nil {
			return err
		}
	}

	// --- haritayı kur ---
	d.harita = make(map[uint64]int64, len(kayitlar)) // boş harita yap
	for _, k := range kayitlar {                     //kalan her n kaydı için harita[id] = ofset yazar
		d.harita[k.id] = k.ofset
	}
	d.metinBoyu = yeniMetinBoyu //metin boyu güncellernir kaydet oradan başlar
	return nil                  //hata yokk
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
	defer d.mu.Unlock() //bu ve üstte ki olmasaydı  iki istek(kaydet örn x ve y) gelirdi ve aynı id o zaman (metinda.t ve verktor datta iki kez olurdu )-idempotemlik bozulur sonra iki farklı kayıt aynı anda ileryeleyen aşamada aynı boyda olduğu ölçülür ofsette aynı (aşlangıç konumu) ama dosyada farklı yerdeler Getir(Y) farklı yerden okur ve crc hatası alırdı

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
	// 4. Eşlemeye yeni kayıt sayısını bildir; Ara bu kaydı artık görür.
	// Yer yetmezse Buyut eşlemeyi 2 katına çıkarır (disk_ara.go).
	return d.vek.Buyut(len(d.harita))
}

func (d *DiskDepo) Getir(id uint64) (string, bool, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	ofset, var_ := d.harita[id]
	if !var_ { //id haritası yoksa hata dönmez  RETURN "" METİNİN İÇİ BOŞ
		return "", false, nil // false  bulundu:böyle kayıt yok,kayot var okudu true ve nil,yoksa false ve nil
	}
	var b [baslikBoyu]byte
	if _, err := d.metinDosya.ReadAt(b[:], ofset); err != nil { // pread linuxdaki sitem sağrısı // dosyanın ofseti baytından b kadar oku
		return "", false, err
	}
	uz := binary.LittleEndian.Uint32(b[8:12])
	crc := binary.LittleEndian.Uint32(b[12:16])
	metin := make([]byte, uz)
	if _, err := d.metinDosya.ReadAt(metin, ofset+baslikBoyu); err != nil { // neden ofset+ baslıkboyu sebeb ilk 16 bayt başlık kısmı metin onun arkasından geliyor
		return "", false, err
	}
	if crc32.ChecksumIEEE(metin) != crc { //kurtar düğüm açılırken crc kontrollü yapıyor getirde neden bir kez daha yapıyorr?? ----düğüm saatlerce açık olabilir ve b sonra bozulabilir  o  an okuduğumuz baytlar sağlam mı değil mi diye(disk arızası ,başka bir program dosyaya yazmış olabilir,yanlış konum okumuş olaibilir) o yüzden
		return "", false, errors.New("metin.dat kaydı bozuk (CRC tutmadı)")
	}
	return string(metin), true, nil
}

func (d *DiskDepo) Ara(sorgu []float32, k int) ([]vektor.Sonuc, error) {
	// 1. Eşlenmiş vektor.dat'ta en benzer k kaydı bul: id ve skor gelir, metin boş
	sonuc := d.vek.Tara(sorgu, k)

	// 2. Her sonucun metnini metin.dat'tan oku.
	// Burada d.mu alınmaz: Tara ve Getir kendi kilitlerini kendileri alır.
	for i := range sonuc {
		metin, bulundu, err := d.Getir(sonuc[i].ID)
		if err != nil {
			return nil, err // okuma hatası ya da CRC tutmadı
		}
		if !bulundu {
			return nil, fmt.Errorf("id %d vektor.dat'ta var, metin.dat'ta yok", sonuc[i].ID)
		}
		sonuc[i].Metin = metin
	}
	return sonuc, nil
}

func (d *DiskDepo) Sayi() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.harita)
}

func (d *DiskDepo) Kapat() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	// Önce eşlemeyi bırak (munmap, disk_ara.go), sonra dosyaları kapat
	eE := d.vek.Kapat()
	e1 := d.metinDosya.Close()
	e2 := d.vektorDosya.Close()
	// Üçü de denendi; hata varsa ilkini döndür
	if eE != nil {
		return eE
	}
	if e1 != nil {
		return e1
	}
	return e2
}
