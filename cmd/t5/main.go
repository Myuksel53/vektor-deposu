// t5 — T5 testi: 1.000.000 kayıtlık vektor.dat üzerinde VektorEsleme.Tara süresini ölçer.
//
// Dosyayı üretmek (uygulama/03-mmap-arama içinde):  ./ara uret /tmp/v.dat 1000000
// Çalıştırmak (repo kök klasöründe):                go run ./cmd/t5 /tmp/v.dat
package main

import (
	"fmt"
	"os"
	"time"

	"vektordeposu/dugum"
	"vektordeposu/vektor"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "kullanım: go run ./cmd/t5 <vektor.dat>")
		os.Exit(2)
	}

	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()

	// Sorgu: 12345 numaralı kaydın vektörü, biraz bozulmuş. Doğru çalışıyorsa
	// en üstte 12345 çıkmalı (skor ~1).
	b := make([]byte, vektor.Bayt)
	if _, err := f.ReadAt(b, 12345*(8+vektor.Bayt)+8); err != nil {
		panic(err)
	}
	// Coz, 1536 baytı 384 tane float32 sayıya çevirir. Bayt sayısı yanlışsa hata döner.
	sorgu, err := vektor.Coz(b)
	if err != nil {
		panic(err) // sorgu yoksa ölçüm anlamsız olur: burada dur ve nedenini yaz
	}
	for j := range sorgu {
		sorgu[j] += 0.001
	}

	e, err := dugum.YeniEsleme(f) // Merve'nin fonksiyonu: dosyayı mmap ile eşler
	if err != nil {
		panic(err)
	}
	defer e.Kapat()

	for tur := 1; tur <= 4; tur++ {
		basla := time.Now()
		sonuclar := e.Tara(sorgu, 10) // Merve'nin fonksiyonu: en yakın 10 kayıt
		sure := time.Since(basla)

		fmt.Printf("tur %d: %-14v ilk sonuç: id=%d skor=%.4f\n",
			tur, sure, sonuclar[0].ID, sonuclar[0].Skor)
	}
}
