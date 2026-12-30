// t5-yukle — T5 testi için N kayıtlı, tek düğümlü bir kümenin veri dosyalarını üretir.
//
// Kaydet her kayıtta 2 fsync yaptığı için 1.000.000 ADD çok uzun sürer. Bu program
// dosyaları aynı biçimde ama topluca yazar ve fsync'i en sonda dosya başına bir kez yapar.
// Yalnızca test verisi hazırlar: küme KAPALIYKEN, boş bir klasöre çalıştırılır.
//
// Çalıştırmak (sahte-embedder PATH'te olmalı):  t5-yukle /tmp/t5 1000000
//
// Ürettikleri:
//
//	<klasör>/dugum-1/metin.dat          [id][uzunluk][crc32][metin]
//	<klasör>/dugum-1/vektor.dat         [id][384 × float32]
//	<klasör>/koordinator/katalog.log    [id][adet=1][crc32][düğüm=1]
package main

import (
	"bufio"           // NewWriterSize
	"encoding/binary" // LittleEndian
	"fmt"             // Printf, Sprintf
	"hash/crc32"      // ChecksumIEEE, Update
	"log"             // Fatal
	"os"              // OpenFile, MkdirAll, Args
	"path/filepath"   // Join
	"strconv"         // Atoi
	"time"            // Now, Since

	"vektordeposu/koordinator" // YeniEmbedder
)

// Cümle üretmek için kelime listeleri. Her cümle: kişi + yer + iş + numara.
var (
	kisiler = []string{"Draven", "Alaric", "Corwen", "Emmet", "Avella", "Aldren", "Edric"}
	isler   = []string{"kuleye çıktı", "atını sattı", "hazineyi buldu", "ormanda kayboldu", "köprüyü onardı"}
	yerler  = []string{"kasabada", "vadide", "sarayda", "limanda", "dağın eteğinde", "eski değirmende"}
)

// cumle, i numaralı kaydın metnini üretir. Aynı i her zaman aynı cümleyi verir;
// sonundaki numara cümleleri birbirinden farklı yapar.
//
// i%len(liste), i'nin liste boyuna bölümünden kalandır: sonuç hep listenin içinde
// kalır ve liste bitince başa döner. Örnek, i = 210: 210%7=0 → Draven,
// 210%6=0 → kasabada, 210%5=0 → kuleye çıktı.
func cumle(i int) string {
	return fmt.Sprintf("%s %s %s, kayıt %d.",
		kisiler[i%len(kisiler)], yerler[i%len(yerler)], isler[i%len(isler)], i)
}

// dosya, tamponlu yazılan bir çıktı dosyasıdır.
// Tampon, bellekteki bekleme alanıdır: küçük parçalar önce orada birikir, dolunca
// hepsi tek write ile dosyaya gider. Böylece milyonlarca küçük write yapılmaz.
type dosya struct {
	f *os.File      // açık dosyanın kendisi
	w *bufio.Writer // f'nin önündeki tampon
}

// yeniDosya dosyayı oluşturur. O_EXCL: dosya zaten varsa hata verir, böylece
// yanlış klasör verilirse var olan bir deponun üstüne yazılmaz.
func yeniDosya(klasor, ad string) *dosya {
	kontrol(os.MkdirAll(klasor, 0o755)) // klasör yoksa oluştur
	// O_WRONLY: yalnızca yaz, O_CREATE: yoksa oluştur, O_EXCL: varsa hata ver
	f, err := os.OpenFile(filepath.Join(klasor, ad), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	kontrol(err)
	return &dosya{f, bufio.NewWriterSize(f, 1<<20)} // 1 MB dolunca tek write yapılır
}

// yaz, baytları tampona ekler; tampon dolduysa bufio dosyaya kendisi yazar.
func (d *dosya) yaz(b []byte) {
	_, err := d.w.Write(b)
	kontrol(err)
}

// bitir, tamponda kalanı yazar, diske zorlar ve dosyayı kapatır.
func (d *dosya) bitir() {
	kontrol(d.w.Flush()) // tamponda kalan → çekirdeğe (write)
	kontrol(d.f.Sync())  // çekirdekteki → diske (fsync)
	kontrol(d.f.Close()) // dosyayı kapat
}

// kontrol, hata varsa yazdırıp programı durdurur. Yarım kalan veri işe yaramaz:
// klasör silinip program baştan çalıştırılır.
func kontrol(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	// 1. ADIM: komut satırını oku. os.Args[0] programın adı, [1] klasör, [2] kayıt sayısı.
	if len(os.Args) != 3 {
		log.Fatal("kullanım: t5-yukle <boş klasör> <kayıt sayısı>")
	}
	klasor := os.Args[1]
	n, err := strconv.Atoi(os.Args[2]) // "1000000" yazısını sayıya çevirir
	if err != nil || n < 1 {
		log.Fatalf("geçersiz kayıt sayısı: %s", os.Args[2])
	}

	// Üç dosyadan biri bile varsa hiçbir şey oluşturmadan dur.
	for _, yol := range []string{"dugum-1/metin.dat", "dugum-1/vektor.dat", "koordinator/katalog.log"} {
		if _, err := os.Stat(filepath.Join(klasor, yol)); err == nil {
			log.Fatalf("%s zaten var; boş bir klasör veriniz", filepath.Join(klasor, yol))
		} else if !os.IsNotExist(err) { // "dosya yok" dışındaki hatalar (ör. izin)
			log.Fatal(err)
		}
	}

	// 2. ADIM: embedder'ı başlat (ayrı bir process, onunla pipe üzerinden konuşulur).
	// Vektörler ödevin embedder'ından alınır; ASK de aynısını kullandığı için
	// bir cümle aynen sorulduğunda kendi kaydı ilk sırada çıkmalıdır.
	emb, err := koordinator.YeniEmbedder("sahte-embedder")
	kontrol(err)
	defer emb.Kapat() // main bitince embedder'ı da kapat

	// 3. ADIM: üç dosyayı oluştur. İlk ikisi düğümün, katalog.log koordinatörün.
	metinD := yeniDosya(filepath.Join(klasor, "dugum-1"), "metin.dat")
	vektorD := yeniDosya(filepath.Join(klasor, "dugum-1"), "vektor.dat")
	katalogD := yeniDosya(filepath.Join(klasor, "koordinator"), "katalog.log")

	// 4. ADIM: her kayıt için cümle üret, vektöre çevir, üç dosyaya yaz.
	le := binary.LittleEndian // sayının küçük baytı önce yazılır; okuyan kodlar da böyle bekler
	basla := time.Now()
	for i := 1; i <= n; i++ {
		id := uint64(i) // dosyalarda id 8 bayttır
		metin := []byte(cumle(i))
		v, err := emb.Vektor(string(metin)) // 384 sayı × 4 bayt = 1536 bayt döner
		kontrol(err)

		// metin.dat: 16 baytlık başlık + metin
		//   bayt 0-7: id   8-11: metnin uzunluğu   12-15: crc32   16'dan sonra: metin
		// crc32 metnin kontrol sayısıdır; kurtar bununla kaydın sağlam olduğunu anlar.
		var b [16]byte
		le.PutUint64(b[0:], id)
		le.PutUint32(b[8:], uint32(len(metin)))
		le.PutUint32(b[12:], crc32.ChecksumIEEE(metin))
		metinD.yaz(b[:])
		metinD.yaz(metin)

		// vektor.dat: id + 1536 bayt = 1544 bayt. Her kayıt aynı boyda olduğu için
		// Tara, i. kaydı doğrudan i × 1544 konumunda bulur.
		vektorD.yaz(b[:8]) // id, yukarıdaki başlığın ilk 8 baytında hazır
		vektorD.yaz(v)

		// katalog.log: "bu id yalnızca 1 numaralı düğümde" bilgisi. Katalogda olmayan
		// id'yi koordinatör ASK cevabından atar, bu yüzden bu dosya da gereklidir.
		//   bayt 0-7: id   8-11: kaç düğümde   12-15: crc32   16-19: düğüm id
		// CRC kendisini (12-15) içeremez: önce 0-11, ardından 16-19 hesaba katılır.
		var k [20]byte
		le.PutUint64(k[0:], id)
		le.PutUint32(k[8:], 1)  // adet: tek düğüm (KOPYA=1)
		le.PutUint32(k[16:], 1) // düğüm id
		le.PutUint32(k[12:], crc32.Update(crc32.ChecksumIEEE(k[:12]), crc32.IEEETable, k[16:]))
		katalogD.yaz(k[:])
	}

	// 5. ADIM: tamponları boşalt, fsync yap, kapat. Kaydet'ten farkı: fsync her
	// kayıtta değil, dosya başına bir kez yapılır; yükleme bu yüzden hızlıdır.
	metinD.bitir()
	vektorD.bitir()
	katalogD.bitir()
	fmt.Printf("%d kayıt %v içinde yazıldı: %s\n", n, time.Since(basla).Round(time.Millisecond), klasor)
}
