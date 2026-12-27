package dugum

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"testing"

	"vektordeposu/vektor"
)

// testVektoru, bütün sayıları x olan bir vektörün diskteki bayt hâlini üretir.
func testVektoru(x float32) []byte {
	b := make([]byte, vektor.Bayt)
	for i := 0; i < len(b); i += 4 {
		binary.LittleEndian.PutUint32(b[i:], math.Float32bits(x))
	}
	return b
}

// TestDiskDepoAra, Ara'nın DiskDepo üzerinden doğru id ve metni bulduğunu,
// Kaydet ile aynı anda çalışabildiğini ve yeniden açılışta aynı sonucu verdiğini sınar.
func TestDiskDepoAra(t *testing.T) {
	klasor := t.TempDir() // test bitince kendiliğinden silinir
	d, err := AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}

	// Sorgunun bütün sayıları 1: skor = 384 * x, yani en büyük id en benzer kayıttır
	sorgu := make([]float32, vektor.Bayt/4)
	for i := range sorgu {
		sorgu[i] = 1
	}

	// 1. Boş depoda arama hata vermemeli, boş sonuç dönmeli
	if s, err := d.Ara(sorgu, 3); err != nil || len(s) != 0 {
		t.Fatalf("boş depo: sonuç %v, hata %v", s, err)
	}

	// 2. Bir goroutine 300 kayıt eklerken diğeri sürekli arasın
	const n = 300
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 1; i <= n; i++ {
			if err := d.Kaydet(uint64(i), fmt.Sprintf("metin-%d", i), testVektoru(float32(i))); err != nil {
				t.Error(err)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			s, err := d.Ara(sorgu, 3)
			if err != nil {
				t.Error(err)
			}
			for _, x := range s {
				if x.Metin != fmt.Sprintf("metin-%d", x.ID) {
					t.Errorf("id %d için yanlış metin: %q", x.ID, x.Metin)
				}
			}
		}
	}()
	wg.Wait()

	// 3. En benzer üç kayıt 300, 299, 298 olmalı
	kontrol := func(d *DiskDepo) {
		s, err := d.Ara(sorgu, 3)
		if err != nil || len(s) != 3 {
			t.Fatalf("sonuç %v, hata %v", s, err)
		}
		for i, x := range s {
			id := uint64(n - i)
			if x.ID != id || x.Metin != fmt.Sprintf("metin-%d", id) {
				t.Errorf("%d. sonuç: id=%d metin=%q, beklenen id=%d", i+1, x.ID, x.Metin, id)
			}
		}
	}
	kontrol(d)

	// 4. Kapatıp yeniden açınca aynı sonuç gelmeli
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	d, err = AcDiskDepo(klasor)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	kontrol(d)
}

// Geçersiz girdide Tara çökmemeli, boş dönmeli.
func TestTaraGecersizGirdi(t *testing.T) {
	e := &VektorEsleme{esleme: make([]byte, kayitBoyu), adet: 1}
	if s := e.Tara(make([]float32, vektor.Boyut), 0); s != nil {
		t.Fatalf("k=0: boş sonuç bekleniyordu, %v geldi", s)
	}
	if s := e.Tara(make([]float32, 3), 5); s != nil {
		t.Fatalf("kısa sorgu: boş sonuç bekleniyordu, %v geldi", s)
	}
}
