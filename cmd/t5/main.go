// t5 — T5 testi: 1.000.000 kayıtlık vektor.dat üzerinde VektorEsleme.Tara süresini ölçer.
//
// Dosyayı üretmek (uygulama/03-mmap-arama içinde):  ./ara uret /tmp/v.dat 1000000
// Çalıştırmak (repo kök klasöründe):                go run ./cmd/t5 /tmp/v.dat
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"time"

	"vektordeposu/dugum"
	"vektordeposu/vektor"
)

const (
	kayitBoyu = 8 + vektor.Bayt // vektor.dat'ta bir kayıt: id (8) + vektör (1536) = 1544 bayt
	sira      = 12345           // sorgu, dosyanın bu sıradaki kaydından üretilir (0'dan sayılır)
	sinir     = 2 * time.Second // T5'in süre sınırı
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

	// Dosyada kaç kayıt var? Sorgu için seçilen kayıt dosyada yoksa anlaşılır bir hatayla dur.
	bilgi, err := f.Stat()
	if err != nil {
		panic(err)
	}
	adet := bilgi.Size() / kayitBoyu
	if adet <= sira {
		fmt.Fprintf(os.Stderr, "dosyada %d kayıt var, en az %d kayıt gerekir\n", adet, sira+1)
		os.Exit(2)
	}

	// Sorgu: seçilen kaydın vektörü, biraz bozulmuş. Doğru çalışıyorsa en üstte o kaydın
	// id'si çıkmalı (skor ~1). Beklenen id dosyadan okunur, çünkü id'ler bazı dosyalarda
	// 0'dan (ara uret), bazılarında 1'den (t5-yukle) başlar.
	kayit := make([]byte, kayitBoyu)
	if _, err := f.ReadAt(kayit, sira*kayitBoyu); err != nil {
		panic(err)
	}
	beklenen := binary.LittleEndian.Uint64(kayit[:8])
	// Coz, 1536 baytı 384 tane float32 sayıya çevirir. Bayt sayısı yanlışsa hata döner.
	sorgu, err := vektor.Coz(kayit[8:])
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

	fmt.Printf("%d kayıt, beklenen id: %d\n", adet, beklenen)
	dogru := true            // her turda beklenen id ilk sırada mı?
	var toplam time.Duration // 2., 3. ve 4. turların toplam süresi
	for tur := 1; tur <= 4; tur++ {
		basla := time.Now()
		sonuclar := e.Tara(sorgu, 10) // Merve'nin fonksiyonu: en yakın 10 kayıt
		sure := time.Since(basla)

		fmt.Printf("tur %d: %-14v ilk sonuç: id=%d skor=%.4f\n",
			tur, sure, sonuclar[0].ID, sonuclar[0].Skor)

		if sonuclar[0].ID != beklenen {
			dogru = false
		}
		if tur > 1 { // ilk turda sayfalar programa yeni eşlenir (page fault), ortalamaya katılmaz
			toplam += sure
		}
	}

	ortalama := toplam / 3
	fmt.Printf("ortalama (tur 2-4): %v\n", ortalama.Round(time.Millisecond))
	if !dogru || ortalama >= sinir {
		fmt.Println("KALDI")
		e.Kapat() // os.Exit, defer'leri çalıştırmaz
		os.Exit(1)
	}
	fmt.Println("GECTI")
}
