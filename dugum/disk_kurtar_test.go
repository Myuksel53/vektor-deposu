package dugum

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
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

