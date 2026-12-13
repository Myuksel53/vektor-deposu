package koordinator

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// Yarım satır kalmış bir defter yeniden açılınca sağlam kayıtlar durmalı.
func TestKatalogKurtarma(t *testing.T) {
	klasor := t.TempDir()
	k, err := KatalogAc(klasor)
	if err != nil {
		t.Fatal(err)
	}
	k.Ayir(16)
	if err := k.Kesinlestir(16, []uint32{2, 5}); err != nil {
		t.Fatal(err)
	}
	k.dosya.Write(katalogKaydi(17, []uint32{1, 3})[:20]) // yarım satır
	k.dosya.Close()

	k, err = KatalogAc(klasor) // yeniden açılış
	if err != nil {
		t.Fatal(err)
	}
	if d, var16 := k.Bul(16); !var16 || d[0] != 2 || d[1] != 5 {
		t.Fatalf("16 kayboldu: %v", d)
	}
	if _, var17 := k.Bul(17); var17 {
		t.Fatal("yarım kayıt 17 görünmemeliydi")
	}
	if b, _ := os.ReadFile(filepath.Join(klasor, "katalog.log")); len(b) != 24 {
		t.Fatalf("dosya 24 bayt olmalıydı: %d", len(b))
	}
}

// Aynı id'yi 100 istek aynı anda isterse yalnızca biri almalı.
func TestKatalogEszamanli(t *testing.T) {
	k, err := KatalogAc(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var alan atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if k.Ayir(16) {
				alan.Add(1)
			}
		})
	}
	wg.Wait()
	if alan.Load() != 1 {
		t.Fatalf("1 istek almalıydı: %d", alan.Load())
	}
}
