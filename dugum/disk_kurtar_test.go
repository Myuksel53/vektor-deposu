package dugum

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"vektordeposu/vektor"
)

// dosyaBoyu, klasördeki dosyanın şu anki boyunu bayt olarak döndürür.
func dosyaBoyu(t *testing.T, klasor, ad string) int64 {
	t.Helper()
	st, err := os.Stat(filepath.Join(klasor, ad))
	if err != nil {
		t.Fatal(err)
	}
	return st.Size()
}

// TestKurtarTemizAcilis, düzgün kapatılmış bir deponun yeniden açılışında kurtar'ın
// hiçbir şeyi kesmediğini, haritayı doğru kurduğunu ve açılıştan sonra yazmanın
// kaldığı yerden devam ettiğini sınar.
func TestKurtarTemizAcilis(t *testing.T) {
	klasor := t.TempDir() // test bitince kendiliğinden silinir

	// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for id := uint64(1); id <= 5; id++ { //geçiçi klasörde 5 kayıt yazacak
		if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil { // test bitince depoyu kapat(metin ve verktor dosyalarını kapatır)
		t.Fatal(err)
	}

	metinOnce := dosyaBoyu(t, klasor, "metin.dat") // boylarını kaydedioyr
	vektorOnce := dosyaBoyu(t, klasor, "vektor.dat")
	if vektorOnce != 5*vektorKayitBoyu {
		t.Fatalf("vektor.dat boyu %d, %d bekleniyordu", vektorOnce, 5*vektorKayitBoyu)
	} //kapatılmış haldeki boyları not alıyor Fatalf ????

		//1) iki dosyanın boyu aynı mı (kesilme var mı o na bakacak)
		//2 )SAyi() 5 mi yani harita doğru kurulmuş mu
		//3) 5 kaydın  metni Geitr ile dopru mu
		// 4) yen ibr kayıt yazınca doğru yere gidip okuyor mu ,eski kayıt bozuluyro mu 

	// 2. Aç: kurtar çalışır aşşaığıda test edilenler var 

	d2, err := AcDiskDepo(klasor) // yeniden açar d2 depo nesnesi,dosyalar diskde oldu için d2 bütün kayıtları okur ve haritayı yeniden kurar
	if err != nil {
		t.Fatal(err) // yarıda kesilise 
	}
	defer d2.Kapat() //defer bu fonk bittiğinde çalıştır demek

	// 3. Kontroller
	// 3a. Hiçbir şey kesilmemeli: iki dosyanın boyu aynı kalmalı
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce { //yenşiden açılıştaki boy
		t.Errorf("metin.dat boyu değişti: önce %d, sonra %d", metinOnce, s)
	}
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != vektorOnce {
		t.Errorf("vektor.dat boyu değişti: önce %d, sonra %d", vektorOnce, s)
	}
//FATLF testi dururdur,erorf hatayı kaydeder testi sürdür

	// 3b. Harita 5 kaydı da bilmeli
	if d2.Sayi() != 5 {
		t.Fatalf("Sayi() = %d, 5 bekleniyordu", d2.Sayi())
	}

	// 3c. Her kaydın metni Getir ile doğru okunmalı,her kaydın metin.dat'ta doğru ofsette durduğunu ve CRC'nin tuttuğunu gösterir
	//harita saysıı doğru ama ofsetler farklıysa  burası yakalar
	for id := uint64(1); id <= 5; id++ {
		metin, bulundu, err := d2.Getir(id)
		if err != nil {
			t.Fatalf("Getir(%d): %v", id, err) // getir(3)  metin.dat kaydı bozuk(crv tutmadı) testi duraracak
		}
		if !bulundu || metin != fmt.Sprintf("metin-%d", id) { // beklenen metni üretiyor
			t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
		}//!bulundu: kayıt haritada yok, yani kurtar onu haritaya koymamış.
		// metin != "metin-N": kayıt var ama metni yanlış (yanlış ofsetten okunmuş olabilir).
	}

	// 3d. Açılıştan sonra yeni kayıt doğru ofsetten başlamalı (metinBoyu doğru kurulmuş mu)
	if err := d2.Kaydet(6, "metin-6", testVektoru(6)); err != nil {
		t.Fatal(err)
	}
	metin, bulundu, err := d2.Getir(6)
	if err != nil || !bulundu || metin != "metin-6" {
		t.Errorf("yeni kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
	}
	if d2.Sayi() != 6 {
		t.Errorf("Sayi() = %d, 6 bekleniyordu", d2.Sayi())
	}
	// eski kayıt, yeni yazmadan sonra da bozulmamış olmalı
	if metin, _, _ := d2.Getir(1); metin != "metin-1" {
		t.Errorf("Getir(1) yeni yazmadan sonra bozuldu: %q", metin)
	}
}

// TestKurtarYarimMetinKaydi, metin.dat'a yazma sırasında kill -9 ile ölen bir düğümü taklit eder:
// dosyanın sonunda başlığı tam ama metni kesik bir kayıt vardır. kurtar bu yarım kaydı
// kesmeli, önceki 5 sağlam kaydı korumalı ve yazmaya kaldığı yerden devam etmelidir.
func TestKurtarYarimMetinKaydi(t *testing.T) {
	klasor := t.TempDir()

	// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for id := uint64(1); id <= 5; id++ {
		if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	metinOnce := dosyaBoyu(t, klasor, "metin.dat") // sağlam 5 kaydın boyu
	vektorOnce := dosyaBoyu(t, klasor, "vektor.dat")

	// 2. Yarım kayıt ekle: başlık tam (16 bayt), "20 bayt metin geliyor" diyor,
	// ama dosyada yalnızca 5 bayt metin var (write'ın ortasında ölünmüş gibi)
	f, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	var baslik [baslikBoyu]byte
	binary.LittleEndian.PutUint64(baslik[0:8], 6)            // id
	binary.LittleEndian.PutUint32(baslik[8:12], 20)          // uzunluk: 20 bayt metin gelecek
	binary.LittleEndian.PutUint32(baslik[12:16], 0x12345678) // crc (metin eksik, önemli değil)
	yarim := append(baslik[:], []byte("yarim")...)           // yalnızca 5 bayt metin
	if _, err := f.Write(yarim); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce+int64(len(yarim)) {
		t.Fatalf("hazırlık hatası: metin.dat boyu %d, %d bekleniyordu", s, metinOnce+int64(len(yarim)))
	}

	// 3. Aç: kurtar yarım kaydı bulup kesmeli
	d2, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Kapat()

	// 4. Kontroller
	// 4a. metin.dat yarım kaydın eklenmesinden önceki boya dönmüş olmalı
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce {
		t.Errorf("metin.dat boyu %d, yarım kayıt kesilince %d bekleniyordu", s, metinOnce)
	}
	// 4b. vektor.dat'a dokunulmamış olmalı (zaten 5 tam kayıt vardı)
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != vektorOnce {
		t.Errorf("vektor.dat boyu değişti: önce %d, sonra %d", vektorOnce, s)
	}
	// 4c. Harita yalnızca 5 sağlam kaydı bilmeli
	if d2.Sayi() != 5 {
		t.Fatalf("Sayi() = %d, 5 bekleniyordu", d2.Sayi())
	}
	// 4d. 5 sağlam kayıt okunabilmeli
	for id := uint64(1); id <= 5; id++ {
		metin, bulundu, err := d2.Getir(id)
		if err != nil {
			t.Fatalf("Getir(%d): %v", id, err)
		}
		if !bulundu || metin != fmt.Sprintf("metin-%d", id) {
			t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
		}
	}
	// 4e. Yarım kayıt (id 6) yok sayılmış olmalı
	if _, bulundu, _ := d2.Getir(6); bulundu {
		t.Error("yarım kaydın id'si (6) haritada olmamalıydı")
	}
	// 4f. Açılıştan sonra id 6 normal şekilde yazılabilmeli ve okunabilmeli
	if err := d2.Kaydet(6, "metin-6", testVektoru(6)); err != nil {
		t.Fatal(err)
	}
	if metin, bulundu, err := d2.Getir(6); err != nil || !bulundu || metin != "metin-6" {
		t.Errorf("yeni kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
	}
}

// TestKurtarMetinFazlaVektorEksik, Kaydet'in metin.dat'a yazıp vektor.dat'a yazamadan
// öldüğü durumu taklit eder (yazma sırası: metin → fsync → vektör → fsync). Bu kayıt için
// istemciye OK denmemiştir. kurtar iki dosyanın ortak kısmını (n = min) tutmalı,
// fazla metin kaydını kesmelidir.
func TestKurtarMetinFazlaVektorEksik(t *testing.T) {
	klasor := t.TempDir()

	// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for id := uint64(1); id <= 5; id++ {
		if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	vektorOnce := dosyaBoyu(t, klasor, "vektor.dat")
	if vektorOnce != 5*vektorKayitBoyu {
		t.Fatalf("vektor.dat boyu %d, %d bekleniyordu", vektorOnce, 5*vektorKayitBoyu)
	}

	// 2. 5. kaydın vektörünü sil: vektor.dat'ın son 1544 baytını kes.
	// Artık metin.dat'ta 5, vektor.dat'ta 4 kayıt var.
	if err := os.Truncate(filepath.Join(klasor, "vektor.dat"), vektorOnce-vektorKayitBoyu); err != nil {
		t.Fatal(err)
	}

	// 3. Aç: kurtar fazla metin kaydını kesmeli
	d2, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Kapat()

	// 4. Kontroller
	// 4a. metin.dat 4 kayıt boyunda olmalı (5. kayıt kesildi). "metin-1".."metin-5" aynı
	// uzunlukta olduğu için her kaydın boyu: başlık + 7 bayt metin
	kayitMetinBoyu := int64(baslikBoyu + len("metin-1"))
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != 4*kayitMetinBoyu {
		t.Errorf("metin.dat boyu %d, 4 kayıt için %d bekleniyordu", s, 4*kayitMetinBoyu)
	}
	// 4b. vektor.dat zaten 4 tam kayıttı, aynen kalmalı
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != 4*vektorKayitBoyu {
		t.Errorf("vektor.dat boyu %d, %d bekleniyordu", s, 4*vektorKayitBoyu)
	}
	// 4c. Harita 4 kaydı bilmeli
	if d2.Sayi() != 4 {
		t.Fatalf("Sayi() = %d, 4 bekleniyordu", d2.Sayi())
	}
	// 4d. İlk 4 kayıt okunabilmeli
	for id := uint64(1); id <= 4; id++ {
		metin, bulundu, err := d2.Getir(id)
		if err != nil {
			t.Fatalf("Getir(%d): %v", id, err)
		}
		if !bulundu || metin != fmt.Sprintf("metin-%d", id) {
			t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
		}
	}
	// 4e. 5. kayıt (vektörü olmayan) yok sayılmış olmalı
	if _, bulundu, _ := d2.Getir(5); bulundu {
		t.Error("vektörü olmayan 5. kayıt haritada olmamalıydı")
	}
	// 4f. Koordinatör aynı id'yi tekrar gönderirse (zaman aşımı sonrası yeniden deneme)
	// yeniden yazılabilmeli ve iki dosya yeniden eşit olmalı
	if err := d2.Kaydet(5, "metin-5", testVektoru(5)); err != nil {
		t.Fatal(err)
	}
	if metin, bulundu, err := d2.Getir(5); err != nil || !bulundu || metin != "metin-5" {
		t.Errorf("yeniden yazılan kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
	}
	if d2.Sayi() != 5 {
		t.Errorf("Sayi() = %d, 5 bekleniyordu", d2.Sayi())
	}
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != 5*vektorKayitBoyu {
		t.Errorf("yeniden yazmadan sonra vektor.dat boyu %d, %d bekleniyordu", s, 5*vektorKayitBoyu)
	}
}

// TestKurtarYarimVektorKaydi, vektor.dat'a yazma sırasında ölen bir düğümü taklit eder:
// metin.dat tam (5 kayıt), vektor.dat'ın sonunda ise 1544 bayttan kısa yarım bir kayıt var.
// kurtar yarım vektörü kesmeli; eşleme (mmap) yarım kaydı hiç görmemelidir.
func TestKurtarYarimVektorKaydi(t *testing.T) {
	klasor := t.TempDir()

	// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for id := uint64(1); id <= 5; id++ {
		if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	metinOnce := dosyaBoyu(t, klasor, "metin.dat")
	vektorOnce := dosyaBoyu(t, klasor, "vektor.dat")

	// 2. Yarım vektör kaydı ekle: kaydın yalnızca ilk yarısı (772 bayt) yazılmış gibi.
	// İlk 8 bayt id (6), kalanı vektörün başlangıcı.
	yarim := make([]byte, vektorKayitBoyu/2)
	binary.LittleEndian.PutUint64(yarim[0:8], 6)
	f, err := os.OpenFile(filepath.Join(klasor, "vektor.dat"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(yarim); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != vektorOnce+int64(len(yarim)) {
		t.Fatalf("hazırlık hatası: vektor.dat boyu %d, %d bekleniyordu", s, vektorOnce+int64(len(yarim)))
	}

	// 3. Aç: kurtar yarım vektörü kesmeli
	d2, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Kapat()

	// 4. Kontroller
	// 4a. vektor.dat yarım kayıt eklenmeden önceki boya dönmüş olmalı (5 tam kayıt)
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != vektorOnce {
		t.Errorf("vektor.dat boyu %d, yarım kayıt kesilince %d bekleniyordu", s, vektorOnce)
	}
	// 4b. metin.dat'a dokunulmamış olmalı (5 kaydın hepsi sağlam)
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce {
		t.Errorf("metin.dat boyu değişti: önce %d, sonra %d", metinOnce, s)
	}
	// 4c. Harita 5 kaydı bilmeli ve hepsi okunabilmeli
	if d2.Sayi() != 5 {
		t.Fatalf("Sayi() = %d, 5 bekleniyordu", d2.Sayi())
	}
	for id := uint64(1); id <= 5; id++ {
		metin, bulundu, err := d2.Getir(id)
		if err != nil {
			t.Fatalf("Getir(%d): %v", id, err)
		}
		if !bulundu || metin != fmt.Sprintf("metin-%d", id) {
			t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
		}
	}
	// 4d. Eşleme yarım kaydı görmemeli: k büyük de olsa Ara yalnızca 5 sonuç döndürmeli
	sorgu := make([]float32, vektor.Boyut)
	for i := range sorgu {
		sorgu[i] = 1
	}
	sonuc, err := d2.Ara(sorgu, 10)
	if err != nil {
		t.Fatalf("Ara: %v", err)
	}
	if len(sonuc) != 5 {
		t.Errorf("Ara %d sonuç döndürdü, 5 bekleniyordu (yarım vektör görünmemeli)", len(sonuc))
	}
	// 4e. Açılıştan sonra yazma kaldığı yerden devam etmeli: id 6 normal yazılıp okunmalı
	if err := d2.Kaydet(6, "metin-6", testVektoru(6)); err != nil {
		t.Fatal(err)
	}
	if metin, bulundu, err := d2.Getir(6); err != nil || !bulundu || metin != "metin-6" {
		t.Errorf("yeni kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
	}
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != 6*vektorKayitBoyu {
		t.Errorf("yeni kayıttan sonra vektor.dat boyu %d, %d bekleniyordu", s, 6*vektorKayitBoyu)
	}
}

// TestKurtarCRCBozuk, metin.dat'ın ortasındaki bir kaydın bozulduğu durumu sınar (disk arızası,
// bit çürümesi). kurtar dosyayı baştan tarar ve CRC'si tutmayan ilk kayıtta durur; o kayıttan
// sonrası, sağlam olsa bile, kesilir. Çünkü bozuk kaydın uzunluğuna güvenilemez: sonraki
// kaydın nerede başladığı bilinmez. Bu tek kopyalı düğümde veri kaybıdır; kümede R=2 ile
// aynı kayıtlar başka düğümde de durduğu için sistem düzeyinde kayıp olmaz.
func TestKurtarCRCBozuk(t *testing.T) {
	klasor := t.TempDir()

	// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for id := uint64(1); id <= 5; id++ {
		if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	metinOnce := dosyaBoyu(t, klasor, "metin.dat")

	// 2. 3. kaydın metninin ilk baytını boz. Her kayıt başlık + 7 bayt metin ("metin-N").
	// 3. kayıt, 2 kaydın hemen arkasında başlar; metni 16 bayt başlıktan sonra gelir.
	kayitMetinBoyu := int64(baslikBoyu + len("metin-1"))
	bozukOfset := 2*kayitMetinBoyu + baslikBoyu
	f, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], bozukOfset); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 0xFF // bütün bitleri çevir: CRC mutlaka tutmaz
	if _, err := f.WriteAt(b[:], bozukOfset); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce {
		t.Fatalf("hazırlık hatası: bozma dosya boyunu değiştirdi (%d, %d)", s, metinOnce)
	}

	// 3. Aç: kurtar 3. kayıtta durup oradan sonrasını kesmeli
	d2, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Kapat()

	// 4. Kontroller
	// 4a. metin.dat yalnızca ilk 2 sağlam kaydı tutmalı
	if s := dosyaBoyu(t, klasor, "metin.dat"); s != 2*kayitMetinBoyu {
		t.Errorf("metin.dat boyu %d, 2 kayıt için %d bekleniyordu", s, 2*kayitMetinBoyu)
	}
	// 4b. vektor.dat da aynı 2 kayda eşitlenmeli
	if s := dosyaBoyu(t, klasor, "vektor.dat"); s != 2*vektorKayitBoyu {
		t.Errorf("vektor.dat boyu %d, %d bekleniyordu", s, 2*vektorKayitBoyu)
	}
	// 4c. Harita 2 kaydı bilmeli; 1 ve 2 okunabilmeli
	if d2.Sayi() != 2 {
		t.Fatalf("Sayi() = %d, 2 bekleniyordu", d2.Sayi())
	}
	for id := uint64(1); id <= 2; id++ {
		metin, bulundu, err := d2.Getir(id)
		if err != nil {
			t.Fatalf("Getir(%d): %v", id, err)
		}
		if !bulundu || metin != fmt.Sprintf("metin-%d", id) {
			t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
		}
	}
	// 4d. Bozuk kayıt (3) ve ondan sonraki sağlam kayıtlar (4, 5) yok sayılmış olmalı
	for id := uint64(3); id <= 5; id++ {
		if _, bulundu, _ := d2.Getir(id); bulundu {
			t.Errorf("id %d haritada olmamalıydı (bozuk kayıttan sonrası kesilir)", id)
		}
	}
	// 4e. Eşleme (mmap) yalnızca 2 kaydı görmeli
	sorgu := make([]float32, vektor.Boyut)
	for i := range sorgu {
		sorgu[i] = 1
	}
	sonuc, err := d2.Ara(sorgu, 10)
	if err != nil {
		t.Fatalf("Ara: %v", err)
	}
	if len(sonuc) != 2 {
		t.Errorf("Ara %d sonuç döndürdü, 2 bekleniyordu", len(sonuc))
	}
	// 4f. Kesilen id'ler yeniden yazılabilmeli (koordinatör yeniden dener)
	if err := d2.Kaydet(3, "metin-3", testVektoru(3)); err != nil {
		t.Fatal(err)
	}
	if metin, bulundu, err := d2.Getir(3); err != nil || !bulundu || metin != "metin-3" {
		t.Errorf("yeniden yazılan kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
	}
	if d2.Sayi() != 3 {
		t.Errorf("Sayi() = %d, 3 bekleniyordu", d2.Sayi())
	}
}

// TestKurtarSacmaUzunluk, başlıktaki uzunluk alanının geçersiz olduğu durumu sınar: 0 (boş metin
// kaydedilmez) ve enFazlaMetin'den büyük (16 MB). Bu alan bozuk bir başlığın işaretidir.
// Korumanın amacı, bozuk uzunluğa güvenip gigabaytlarca bellek ayırmamaktır (make([]byte, uz)).
// kurtar bu başlıkta durup kesmeli; önceki sağlam kayıtlar korunmalıdır.
func TestKurtarSacmaUzunluk(t *testing.T) {
	durumlar := []struct {
		ad string
		uz uint32
	}{
		{"uzunluk 0", 0},
		{"uzunluk enFazlaMetin+1", enFazlaMetin + 1},
	}
	for _, c := range durumlar {
		t.Run(c.ad, func(t *testing.T) {
			klasor := t.TempDir()

			// 1. Hazırlık: 5 kayıt yaz ve depoyu düzgünce kapat
			d, err := AcDiskDepo(klasor)
			if err != nil {
				t.Fatal(err)
			}
			for id := uint64(1); id <= 5; id++ {
				if err := d.Kaydet(id, fmt.Sprintf("metin-%d", id), testVektoru(float32(id))); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Kapat(); err != nil {
				t.Fatal(err)
			}
			metinOnce := dosyaBoyu(t, klasor, "metin.dat")
			vektorOnce := dosyaBoyu(t, klasor, "vektor.dat")

			// 2. Sonuna geçersiz uzunluklu bir başlık ekle (16 bayt, arkasında metin yok)
			f, err := os.OpenFile(filepath.Join(klasor, "metin.dat"), os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				t.Fatal(err)
			}
			var baslik [baslikBoyu]byte
			binary.LittleEndian.PutUint64(baslik[0:8], 6)
			binary.LittleEndian.PutUint32(baslik[8:12], c.uz)
			binary.LittleEndian.PutUint32(baslik[12:16], 0)
			if _, err := f.Write(baslik[:]); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}

			// 3. Aç: kurtar bu başlıkta durup kesmeli
			d2, err := AcDiskDepo(klasor)
			if err != nil {
				t.Fatal(err)
			}
			defer d2.Kapat()

			// 4. Kontroller
			if s := dosyaBoyu(t, klasor, "metin.dat"); s != metinOnce {
				t.Errorf("metin.dat boyu %d, geçersiz başlık kesilince %d bekleniyordu", s, metinOnce)
			}
			if s := dosyaBoyu(t, klasor, "vektor.dat"); s != vektorOnce {
				t.Errorf("vektor.dat boyu değişti: önce %d, sonra %d", vektorOnce, s)
			}
			if d2.Sayi() != 5 {
				t.Fatalf("Sayi() = %d, 5 bekleniyordu", d2.Sayi())
			}
			for id := uint64(1); id <= 5; id++ {
				metin, bulundu, err := d2.Getir(id)
				if err != nil {
					t.Fatalf("Getir(%d): %v", id, err)
				}
				if !bulundu || metin != fmt.Sprintf("metin-%d", id) {
					t.Errorf("Getir(%d) = %q, %v; metin-%d, true bekleniyordu", id, metin, bulundu, id)
				}
			}
			if _, bulundu, _ := d2.Getir(6); bulundu {
				t.Error("geçersiz başlığın id'si (6) haritada olmamalıydı")
			}
			// Açılıştan sonra id 6 normal yazılabilmeli
			if err := d2.Kaydet(6, "metin-6", testVektoru(6)); err != nil {
				t.Fatal(err)
			}
			if metin, bulundu, err := d2.Getir(6); err != nil || !bulundu || metin != "metin-6" {
				t.Errorf("yeni kayıt okunamadı: %q, %v, %v", metin, bulundu, err)
			}
		})
	}
}

