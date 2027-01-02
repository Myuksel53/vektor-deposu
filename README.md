# Dağıtık Vektör Deposu

Sistem Programlama 2026–2027 dönem ödevi · Ondokuz Mayıs Üniversitesi, Bilgisayar Mühendisliği

Metinleri anlamlarına göre arayabilen, birden fazla makineye dağılmış ve makine çökmelerine dayanıklı bir depo. İstemci depoya cümleler ekler (`ADD`), sonra anlamca en yakın cümleleri sorar (`ASK`). Kayıtlar düğümlerde sistem çağrılarıyla diske yazılır (Görev A), koordinatör kayıtları shard'lara bölüp her shard'ı R düğümde saklar (Görev B).

| Üye | Ad | Sorumluluk |
|---|---|---|
| 1 | Meryem Sena Yüksel | Görev A: yazma ve kurtarma |
| 2 | Sefa Merve Öztürk | Görev A: arama |
| 3 | Zehra Oğuz | Görev B: dağıtım ve sorgu |
| 4 | Sümeyye Nur Kuşçuoğlu | Görev B: katalog ve test |

- [Ödev metni](odev/ODEV-METNI.md)
- [Ödevin akışı: bir cümle sisteme nasıl girer, bir soru nasıl cevaplanır?](odev/ODEV-AKISI.md)

## İçindekiler

1. [Mimari ve tasarım kararları](#1-mimari-ve-tasarım-kararları)
2. [Kurulum ve çalıştırma](#2-kurulum-ve-çalıştırma)
3. [Ölçümler](#3-ölçümler)
4. [Test sonuçları](#4-test-sonuçları)
5. [İş bölümü](#5-iş-bölümü)

## 1. Mimari ve tasarım kararları

Sistem bir koordinatörden ve birden fazla depolama düğümünden oluşur. İstemci koordinatöre TCP üzerinden (port 7000) metin komutları gönderir. Koordinatör metni embedder çocuk process'ine pipe ile gönderip 384 boyutlu vektörünü alır, kaydı gRPC ile düğümlere yazar ve soruları düğümlere dağıtıp sonuçları birleştirir.

| Bileşen | Dosya |
|---|---|
| Düğümün diske yazan deposu (`DiskDepo`) | `dugum/disk.go` |
| `vektor.dat`'ın `mmap` ile eşlenmesi ve aranması | `dugum/disk_ara.go` |
| Shard yerleşimi (`ShardYerlesim`) | `koordinator/shard_yerlesim.go` |
| Kalıcı katalog (`katalog.log`) | `koordinator/katalog.go` |
| Çökme testleri (T2, T3, T4) | `scripts/cokme-testi.sh` |
| T5: 1.000.000 kaydın üretilmesi ve arama süresi | `cmd/t5-yukle`, `cmd/t5` |

### 1.1 Görev A: Dosya biçimleri ve yazma sırası (Üye 1)

Her düğüm kayıtları veri klasöründeki iki dosyada tutar; ikisine de yalnızca sona ekleme yapılır (`O_APPEND`):

- `metin.dat`: `[id: uint64][uzunluk: uint32][crc32: uint32][metin]`, 16 bayt başlık ve ardından metin.
- `vektor.dat`: `[id: uint64][384 × float32]`, her kayıt sabit **1544 bayt**.

Sayılar küçük-endian'dır; `crc32`, metin baytlarının IEEE CRC32 değeridir.

`Kaydet` şu sırayı izler (`dugum/disk.go`):

1. Aynı `id` zaten varsa hiçbir şey yazmadan `nil` döner (idempotent).
2. `metin.dat` sonuna tek `write` ile eklenir, ardından `fsync`.
3. `vektor.dat` sonuna eklenir, ardından `fsync`.
4. Ancak bundan sonra `id → konum` haritasına eklenir ve `nil` dönülür; `mmap` eşlemesine yeni kayıt sayısı bildirilir.

**Tek bir `Kaydet`'in sistem çağrıları.** Yazma sırası `strace` ile gösterilmiştir. Geçici bir küme (2 düğüm, `R=2`, `DEPO=disk`, `YERLESIM=shard`, `sahte-embedder`; Docker Desktop, macOS) kurulmuş, `dugum-1` izlenirken tek bir `ADD` gönderilmiştir:

```bash
docker compose exec --index 1 dugum sh -c 'strace -f -tt -y -e trace=write,fsync -p $(pidof dugum)'
# başka bir terminalde
docker compose exec koordinator bash /kod/scripts/sor.sh "ADD 1 Draven kuşağı çaldı."
```

Çıktının `Kaydet` kısmı (öncesindeki ve sonrasındaki soket yazmaları çıkarılmıştır):

```
13    18:57:55.274992 write(4</veri/dugum-1/metin.dat>, "\1\0\0\0\0\0\0\0\31\0\0\0,P\232:Draven ku\305\237a\304\237\304\261"..., 41 <unfinished ...>
11    18:57:55.275048 <... write resumed>) = 39
13    18:57:55.275309 <... write resumed>) = 41
13    18:57:55.275335 fsync(4</veri/dugum-1/metin.dat>) = 0
13    18:57:55.276315 write(7</veri/dugum-1/vektor.dat>, "\1\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0\0"..., 1544) = 1544
13    18:57:55.276381 fsync(7</veri/dugum-1/vektor.dat>) = 0
13    18:57:55.277261 write(12<socket:[4545]>, "\0\0\16\1\4\0\0\0\1\210_\213\35u\320b\r&=LMed\0\0\5\0\0\0\0\0\1"..., 70) = 70
```

Sıra: `metin.dat`'a 41 bayt (16 bayt başlık + 25 bayt metin) → `fsync` → `vektor.dat`'a 1544 bayt → `fsync` → sokete 70 baytlık yazma (gRPC cevabı). Cevap iki `fsync` de `0` döndükten sonra yazılmaktadır. `<unfinished ...>` ve `<... write resumed>` satırları, aynı anda başka bir iş parçacığının soket yazması araya girdiği için `strace`'in bir çağrıyı iki satıra bölmesidir.

**Neden bu sıra?** İstemciye `OK` denmesi, kaydın iki dosyada da diske indiği anlamına gelmelidir. Metin önce yazıldığı için çökme sonrası iki dosyadan yalnızca `metin.dat`'ın fazla olması beklenir; bu durum kurtarmada çözülür (aşağıda). Sıra tersine olsaydı `vektor.dat`'ta metni olmayan vektör kalırdı ve `Ara` sonuçta metin bulamazdı. `fsync` her adımdan sonra çağrılır; yoksa işletim sistemi sayfaları diske istediği sırayla yazabilir ve bu sıra güvencesi kalmaz (bkz. M2).

**Neden idempotent?** Koordinatör zaman aşımında aynı kaydı yeniden gönderebilir. Harita kaydı yalnızca iki `fsync` bittikten sonra eklendiği için, yarım kalmış bir `Kaydet`'in `id`'si haritada yoktur ve yeniden gönderildiğinde baştan yazılır; tam bitmiş bir `Kaydet` tekrar gelirse yazılmaz. Kayıt iki kez yazılmaz.

**Eşzamanlılık.** Depo `sync.RWMutex` (`d.mu`) ile korunur. `Kaydet` ve `Kapat` yazma kilidi, `Getir` ve `Sayi` okuma kilidi alır.

- **`Kaydet` ile `Kaydet`:** Yazma kilidi, `id` kontrolünden haritaya eklemeye kadar (iki `fsync` dahil) tutulur; kayıtlar sırayla yazılır. Kilit olmasaydı aynı `id` iki kez yazılabilir ve haritadaki konumlar dosyadakiyle uyuşmazdı.
- **`Kaydet` ile `Getir`:** `Getir`, süren `Kaydet` bitene kadar bekler. Birden fazla `Getir` aynı anda çalışabilir.
- **`Kaydet` ile `Ara`:** `Ara`, `d.mu`'yu baştan sona tutmaz. Vektör taraması eşlemenin kendi kilidiyle (`disk_ara.go`) yapılır, bu yüzden tarama sürerken `Kaydet` diske yazabilir. Ancak yeni kaydı aramaya açan `Buyut`, süren taramaların bitmesini bekler; `Kaydet` bu sırada `d.mu`'yu tuttuğu için `Getir` de bekler. `Ara`, bulduğu kayıtların metnini tarama bittikten sonra `Getir` ile okur.

Kilitler birbirini kilitlemez (deadlock olmaz): `Kaydet` önce `d.mu`'yu, sonra eşleme kilidini alır; `Ara` ise `d.mu`'yu istemeden önce eşleme kilidini bırakmış olur.

### 1.2 Çökmeden sonra iki dosyanın uzlaştırılması (Üye 1)

Düğüm `kill -9` ile ölürse bir `Kaydet` iki dosyanın arasında yarım kalmış olabilir. Açılışta `kurtar()` (`dugum/disk.go`) şunları yapar:

1. `metin.dat` baştan taranır; her kaydın başlığı okunur, metnin CRC'si hesaplanıp başlıktaki ile karşılaştırılır. Başlık yarımsa, uzunluk `0` ya da `16 MiB`'den büyükse (bozuk başlık), metin dosyanın ortasında bitiyorsa ya da CRC tutmuyorsa tarama **orada durur**. O noktadan sonrası, sağlam görünse bile, güvenilmez sayılır.
2. `vektor.dat` boyunu `1544`'e böleriz; sondaki yarım kayıt sayılmaz.
3. **İki dosyada ortak olan kayıt sayısı** `n = min(sağlam metin kaydı, tam vektör kaydı)` olur. Her iki dosya da bu `n` kayda göre `Truncate` ile kesilir ve `fsync` edilir. Kesilen bayt sayısı düğüm günlüğüne yazılır.
4. `id → konum` haritası ilk `n` kayıttan kurulur ve `mmap` eşlemesi kesme işleminden **sonra** yapılır; aksi halde yarım bir kayıt, eşlemenin kayıt sayısını yanlış hesaplatırdı.

**Kayıt sayıları farklı çıkarsa ne yapıyoruz ve neden?** `Kaydet` önce `metin.dat`'a, sonra `vektor.dat`'a yazdığı için iki dosyada ortak olan kayıtlar baştaki `n` tanesidir. Fazlası, istemciye henüz `OK` denmemiş, yarım kalmış bir `Kaydet`'tir. Bu kaydı atmak veri kaybı değildir: istemci `OK` almadığı için yeniden gönderir, `id` haritada olmadığı için kayıt baştan yazılır. Fazlayı tutmaya çalışmak ise vektörü ya da metni eksik bir kaydı canlı bırakır ve `Ara` ile `Getir` birbirini doğrulayamaz.

**Bilinen sınır: dosyanın ortasındaki bozuk metin kaydı.** Yukarıdaki "veri kaybı değildir" açıklaması yalnızca çökme sırasında yarım kalan son kayıt için geçerlidir. `metin.dat`'ın ortasındaki bir kayıtta CRC tutmazsa (örneğin disk bozulması) tarama orada durur; o kayıt ve sonrasındakiler, istemciye `OK` denmiş olsalar bile, iki dosyadan da kesilir. Bu düğüm o kayıtları kaybeder; kayıtlar yalnızca başka düğümlerdeki kopyalarda (`R=2`) kalır.

**Bilinen sınır.** `vektor.dat` kayıtlarında CRC yoktur; kurtarma vektör için yalnızca dosya boyuna ve metin kayıt sayısına bakar. Bu yüzden vektör dosyasının ortasındaki bir bayt bozulması kurtarmada fark edilmez.

### 1.3 `mmap` ile arama ve eşlemenin büyütülmesi (Üye 2)

Kod: `dugum/disk_ara.go`, test: `dugum/disk_ara_test.go`.

Her düğüm, vektörleri `vektor.dat` dosyasında 1544 baytlık sabit boyutlu kayıtlar hâlinde tutar (8 bayt id, 384 × `float32` vektör). `ASK` geldiğinde düğüm bu dosyadaki bütün vektörleri sorguyla karşılaştırır ve en yakın `k` kaydı döndürür. Bu işi `dugum/disk_ara.go` yapar.

| Fonksiyon | Görevi | Kilit |
|---|---|---|
| `YeniEsleme` | Düğüm açılırken, kurtarma bittikten sonra dosyayı eşler | yok |
| `Tara` | Bütün kayıtları tarar, en yüksek puanlı `k` kaydı döndürür | okuma |
| `Buyut` | Yeni kaydı aramaya açar, gerekirse eşlemeyi büyütür | yazma |
| `Kapat` | Eşlemeyi kaldırır (`munmap`) | yazma |

#### Arama

`vektor.dat`, `mmap` ile belleğe eşlenir ve doğrudan oradan okunur. Puan, sorgu ile kaydın iç çarpımıdır; vektörler birim uzunlukta olduğu için kosinüs benzerliğine eşittir. Puanlar eşitse küçük id önce gelir.

`Tara` yalnızca id ve puan üretir. Metinleri `DiskDepo.Ara`, `metin.dat`'tan okur. Böylece 1.000.000 kayıt taransa da yalnızca `k` metin okunur.

#### Eşlemenin büyütülmesi

Eşleme dolduğunda boyu iki katına çıkarılır; en küçük boy 64 MB'tır. Boş bir depodan 1.000.000 kayda 6 `mmap` çağrısıyla ulaşılır. Her kayıtta yeniden eşlemek 1.000.000 çağrı gerektirirdi.

- Önce yeni eşleme açılır, sonra eskisi kaldırılır. Yeni `mmap` hata verirse eski eşleme kullanılmaya devam eder.
- Eşleme dosyadan büyük olabilir. Dosya sonunu aşan sayfalara erişmek `SIGBUS` üretir. Bu yüzden `Tara` yalnızca `adet` kadar kaydı okur; `adet`, iki `fsync` tamamlandıktan sonra artırılır.

#### Eşzamanlılık

Eşleme `sync.RWMutex` ile korunur. Aramalar okuma kilidi alır ve aynı anda çalışabilir. `Buyut` ve `Kapat` yazma kilidi alır ve süren aramaların bitmesini bekler; böylece okunmakta olan bölge kaldırılamaz. `Buyut` beklerken gelen yeni aramalar da onun arkasında sıraya girer.

`DiskDepo.Ara`, deponun `d.mu` kilidini kendisi almaz; `Tara` ve `Getir` kendi kilitlerini alır. `Ara` da `d.mu`'yu alsaydı aynı okuma kilidi iç içe iki kez alınırdı. Araya yazma kilidi bekleyen bir `Kaydet` girdiğinde ikisi birbirini bekler ve düğüm kilitlenirdi (deadlock).

#### Farklı işlemcilerde aynı puan

İç çarpımda her çarpma `float32(x * sorgu[j])` biçiminde ayrıca yuvarlanır. Bu, aynı kaydın her makinede aynı puanı almasını sağlar. Gereksinim T6 denemesinde ortaya çıkmıştır (bkz. [T6](#t6-dört-makineli-deneme)).

#### Aramanın bilinen sınırları

- Bütün kayıtlar tarandığı için arama süresi kayıt sayısıyla doğru orantılı artar.
- `Kaydet`, süren aramanın bitmesini bekler. Bu süre 1.000.000 kayıtta yaklaşık 0,3 saniyedir.
- `Buyut` hata verirse kayıt diskte durur ancak bir sonraki başarılı `Buyut`'a ya da düğümün yeniden açılmasına kadar aramada görünmez.

### 1.4 Shard haritası ve yerleşim (Üye 3)

- 1024 shard var. id, splitmix64 ile karıştırılıp shard'a eşlenir; böylece ardışık id'ler de dengeli dağılır.
- Shard sayısı düğüm sayısından çok büyük seçildi; bu, yükü dengeli dağıtarak T1'deki ±%20 ölçütünü sağlamayı kolaylaştırır.
- Sonradan katılan düğüm, sıralamada ilk R'ye girdiği shard'ların yeni kayıtlarını alır; eski kayıtlar taşınmaz.
- Her shard için canlı düğümler rendezvous hashing ile sıralanır, ilk R=2 düğüm seçilir. Bir düğüm ölünce sıradaki devreye girer.

### 1.5 Okuma ve arama: GET, ASK (Üye 3)

- GET: katalogdan kaydın kopyaları bulunur. Önce canlı düğümler denenir (1 sn), biri cevap vermezse diğer kopyaya geçilir.
- ASK: bütün canlı düğümlere paralel sorulur (2 sn). Cevap vermeyen atlanır, tekrar eden ve katalogda olmayan id'ler elenir, en iyi k sonuç döner (scatter-gather).
- Kaydet zaman aşımı 3 sn'dir. Yeterli onay gelmezse sıradaki yedek düğüm denenir.
- Sınırlama: ölen düğümdeki kayıtlar yeniden kopyalanmaz, tek kopya kalır.

### 1.6 Katalog biçimi ve koordinatör kurtarması (Üye 4)

Kod: `koordinator/katalog.go`, test: `koordinator/katalog_test.go`.

#### katalog.log biçimi

Dosya yalnızca sona ekleme ile yazılır (`O_APPEND`). Her kayıt bir id'nin hangi düğümlerde saklandığını tutar. Bütün sayılar little-endian'dır:

```
[id: uint64][adet: uint32][crc32: uint32][düğüm id: uint32 × adet]      (16 + 4 × adet bayt)
```

- `adet`, kaydın kaç düğümde olduğudur (R=2 için 2, kayıt 24 bayt).
- `crc32`, kendisi dışındaki bütün baytların IEEE CRC32 değeridir (ilk 12 bayt + düğüm listesi).
- Okurken `adet` 1–64 aralığında değilse kayıt bozuk sayılır. Böylece bozuk bir başlık "3 milyar düğüm" gibi bir sayıyla dosyanın dışını okutamaz.

#### ADD sırasında katalog

1. `Ayir(id)`: id katalogda ya da şu an eklenmekte olanlar (`bekleyen`) arasındaysa `ErrVar` döner. İkisi tek kilit altında kontrol edildiği için aynı id ile aynı anda gelen iki ADD'den yalnızca biri geçer.
2. R düğümden onay gelmezse `Iptal(id)` ile ayrılan id serbest bırakılır, id tekrar eklenebilir.
3. `Kesinlestir(id, düğümler)`: kayıt dosyaya yazılır, ardından `fsync` yapılır. Ancak bundan sonra kayıt bellekteki haritaya girer ve istemciye `OK` döner. `write` ya da `fsync` hata verirse dosya son sağlam boya (`Truncate`) geri kesilir, yarım kayıt kalmaz.

Katalog bellekte de bir harita (`id → düğümler`) olarak tutulur. GET ve ASK diski okumaz, yalnızca haritaya bakar.

#### Koordinatör açılışı (kill -9 sonrası)

1. `katalog.log` baştan okunur. Her kaydın `adet` değeri, tam olup olmadığı ve CRC'si kontrol edilir, sağlam kayıtlar haritaya yüklenir.
2. İlk bozuk ya da yarım kayıtta durulur, dosya son sağlam kaydın bittiği yerden `ftruncate` ile kesilir ve `fsync` yapılır. Yarım kalan kayıt istemciye hiç `OK` denmemiş bir ADD'dir, çünkü `OK` yalnızca `fsync`'ten sonra dönülür.
3. Her açılışta klasör de `fsync` edilir. Böylece dosya ilk kez oluşturulduysa adı da diskte kalıcı olur.

Shard haritası ayrıca diske yazılmaz. Haritanın "hangi düğümler" kısmı, rendezvous hashing ile canlı düğüm listesinden her seferinde aynı biçimde hesaplanır. Her kaydın gerçekte hangi düğümlere yazıldığı ise katalogda saklanır. Bu yüzden koordinatör yeniden açıldığında katalogu okuması yeterlidir. Düğüm listesi değişse bile eski kayıtlar katalogdaki düğümlerden okunur.

Katalogda olmayan bir id (ör. düğüme yazılmış ama `OK` almamış yarım bir ADD) hiçbir cevapta görünmez: GET katalogda yoksa `NOT_FOUND` döner, ASK düğümlerden gelen sonuçlardan katalogda olmayanları atar.

#### Neden bu tasarım?

- **CRC bütün kaydı korur.** Yalnızca düğüm listesini değil, id'yi ve `adet`'i de kapsar. Böylece başlığı bozulmuş bir kayıt yanlış bir id'yi kataloğa sokamaz.
- **İlk bozuk kayıtta durulur.** Kayıt uzunluğu `adet`'ten hesaplandığı için bozuk bir kayıttan sonra nerede yeni kaydın başladığı güvenle bilinemez. Kesmeden devam etmek, arkasına eklenecek sağlam kayıtların da bir sonraki açılışta okunamamasına yol açardı.
- **Haritaya `fsync`'ten sonra eklenir.** Kayıt bellekteki haritaya önce girseydi, GET ve ASK henüz kalıcı olmayan bir kaydı gösterebilirdi; çökme olursa bu kayıt kaybolurdu.
- **İki ayrı kilit vardır.** `yazMu` dosyaya yazmayı, `mu` iki haritayı korur. `fsync` milisaniyeler sürdüğü için yazma sırasında yalnızca `yazMu` tutulur; GET, ASK ve STATS bu sırada `mu` ile haritayı okumaya devam eder.

#### Bilinen sınırlar

- `katalog.log` yalnızca büyür, sıkıştırılmaz. 24 baytlık kayıtla 1.000.000 kayıt yaklaşık 24 MB'tır ve açılışta tek seferde okunur.
- Her ADD kendi `fsync`'ini yapar; eşzamanlı ADD'lerin tek `fsync`'te toplanması (grup commit, bonus) yapılmadı.
- R onay toplanamayan bir ADD'nin bazı düğümlere yazdığı kayıt orada kalır. Katalogda olmadığı için hiçbir cevapta görünmez, yalnızca yer kaplar.

#### Birim testleri

`TestKatalogKurtarma`: sonuna yarım kayıt eklenmiş katalog yeniden açılınca sağlam kayıtlar duruyor, yarım kayıt kesiliyor.
`TestKatalogEszamanli`: aynı id'yi 100 goroutine aynı anda ayırmaya çalışınca yalnızca biri başarılı oluyor.

```bash
docker run --rm -v "$PWD":/kod:ro -w /kod vektor-deposu-dugum go test -race -v -run Katalog ./koordinator
```

```
=== RUN   TestKatalogKurtarma
katalog: sondaki 20 bozuk bayt kesiliyor
--- PASS: TestKatalogKurtarma
=== RUN   TestKatalogEszamanli
--- PASS: TestKatalogEszamanli
PASS
```

## 2. Kurulum ve çalıştırma

Gereksinimler: Docker Desktop (Windows, macOS) ya da Docker Engine (Linux). Docker Desktop'ta en az 4 GB bellek ayrılmış olmalıdır.

### 2.1 Ayarlar

| Dosya | Ayar | Değer |
|---|---|---|
| `.env` | `DEPO` | `disk` (Görev A) |
| `.env` | `DUGUM_SAYISI` | düğüm sayısı (varsayılan 5) |
| `.env` | `EMBEDDER` | `model-embedder` (gerçek model) · `sahte-embedder` (testler ve ölçümler) |
| `kume.conf` | `YERLESIM` | `shard` (Görev B) |
| `kume.conf` | `KOPYA` | her kaydın kaç düğümde saklanacağı, R (2) |

Ayar değiştirildikten sonra `docker compose up --build -d` tekrar çalıştırılır.

### 2.2 Tek makinede çalıştırma

```bash
docker compose up --build -d
docker compose exec koordinator bash /kod/scripts/yukle.sh /kod/veri/ornek-masal.txt
docker compose exec koordinator bash /kod/scripts/sor.sh "ASK 3 Değerli eşyayı kim çaldı?"
docker compose exec koordinator bash /kod/scripts/sor.sh STATS
```

Elle komut yazmak için: `docker compose exec koordinator nc localhost 7000`. Kümeyi verileriyle silmek için: `docker compose down -v`.

### 2.3 Testleri çalıştırma

```bash
bash scripts/cokme-testi.sh            # T2, T3, T4 (kümeyi verileriyle silip sıfırdan kurar)
bash scripts/cokme-testi.sh t4         # yalnızca biri: t2, t3 ya da t4
docker compose build dugum             # birim testleri için imaj (bilgisayarda Go gerekmez)
docker run --rm -v "$PWD":/kod:ro -w /kod vektor-deposu-dugum go test -race ./...
```

Çökme testleri depo türünü `.env`'deki `DEPO`'dan, yerleşimi `kume.conf`'taki `YERLESIM`'den alır. Bu README'deki sonuçlar `DEPO=disk` ve `YERLESIM=shard` ile alınmıştır.

### 2.4 Çok makineli çalıştırma (T6)

Bir makine dil modelini, diğerleri koordinatörü ve düğümleri çalıştırır:

```bash
bash scripts/dil-modeli.sh orta                              # dil modeli makinesi
bash scripts/kume-makinesi.sh koordinator <dil-modeli-IP>    # koordinatör makinesi
bash scripts/kume-makinesi.sh dugum <koordinator-IP> 1       # her düğüm ayrı terminalde
```

## 3. Ölçümler

| # | Ölçüm | Kim | Durum |
|---|---|---|---|
| M1 | 1.000.000 vektörde `ASK 10`: `read` ile ve `mmap` ile, page fault sayıları | Üye 2 | bitti |
| M2 | Saniyedeki `Kaydet`: `fsync` ile ve `fsync` olmadan | Üye 1 | bitti |
| M3 | 1.000 `Kaydet` + 100 `Ara` sırasında `strace -c -f` | Üye 4 | bitti |
| M4 | *(Bonus)* 1, 3 ve 5 düğümle `ASK 10` süresi | Üye 3 | bitti |
| M5 | *(Bonus)* (b) `madvise` ipuçları, (c) `read`+`write` ile `sendfile` | Üye 2 | bitti |

### M1: read ve mmap ile arama (Üye 2)

**Makine:** Intel Core i7-13620H, 16 GB RAM, SOLIDIGM SSDPFINW512GZL 512 GB NVMe SSD, Ubuntu 22.04.5 (çekirdek 6.8.0), Docker'sız Linux.

**Veri:** 1.000.000 vektör, 1544 MB. Her ölçüm 5 kez tekrarlanmıştır.

Düğümde yalnızca `mmap` ile arama bulunduğu için karşılaştırma, iki yöntemi de içeren hazır `uygulama/03-mmap-arama/ara.c` programıyla yapılmıştır. Programın bir kopyasında sonuç sayısı (`K`) 10 yapılmış, M5 (b) için `MADV_WILLNEED` satırı eklenmiştir. Düğümdeki gerçek `ASK 10` süresi [T5](#t5-1000000-vektörde-arama-üye-2) bölümünde verilmiştir. Page fault sayıları `getrusage` ile ölçülmüştür.

```bash
sed -E -e 's/^(#define K +)[0-9]+/\110/' \
  -e '/if \(seq\) madvise/a if (strcmp(argv[argc-1], "willneed") == 0) madvise(m, st.st_size, MADV_WILLNEED);' \
  uygulama/03-mmap-arama/ara.c > /tmp/ara10.c
gcc -O2 -o /tmp/ara10 /tmp/ara10.c -lm
/tmp/ara10 uret /tmp/v.dat 1000000
/tmp/ara10 read /tmp/v.dat            # sıcak önbellek (mmap için: mmap)
/tmp/ara10 read /tmp/v.dat soguk      # soğuk önbellek
```

| Yöntem | Önbellek | 5 tekrar (sn) | Ortalama | Minor fault | Major fault |
|---|---|---|---|---|---|
| `read` | sıcak | 0,792 · 0,811 · 0,805 · 0,801 · 0,834 | **0,809 sn** | 376.967 | 0 |
| `mmap` | sıcak | 0,356 · 0,342 · 0,342 · 0,342 · 0,352 | **0,347 sn** | 23.573 | 0 |
| `read` | soğuk | 1,196 · 1,190 · 1,197 · 1,215 · 1,214 | **1,202 sn** | 376.966 | 0 |
| `mmap` | soğuk | 0,817 · 0,849 · 0,840 · 0,832 · 0,825 | **0,833 sn** | 23.573 | 2 |

**Yorum**

- **Sıcak önbellek:** Veri iki durumda da RAM'dedir. `read` veriyi ayrıca programın belleğine kopyalar, `mmap` yerinde okur. Fark, bu kopyadan ve kopya için ayrılan yeni bellekten gelir.
- **Minor fault:** `read` için ayrılan 1,5 GB'lık yeni bellek yaklaşık 377 bin sayfadır ve her sayfa bir fault üretir. `mmap`'te çekirdek her fault'ta komşu 16 sayfayı birden eşler (fault-around); sayı bu yüzden 16 kat azdır.
- **Soğuk önbellek:** Veri diskten geldiği için iki yöntem de yavaşlar. `mmap` yine %31 daha kısa sürer.
- **Major fault:** Dosya sırayla okunduğu için çekirdek sonraki sayfaları önceden getirir (readahead). Bu yüzden soğukta yalnızca 2 major fault görülür.

### M2: fsync ile ve fsync olmadan Kaydet (Üye 1)

**Ne ölçüldü?** 5 düğümlü kümeye (`R=2`, `DEPO=disk`, `YERLESIM=shard`) 8 eşzamanlı bağlantıyla 10.000 `ADD` gönderilmiş, saniyedeki `ADD` sayısı ve gecikme `yuk` aracıyla ölçülmüştür. Her `ADD`, iki düğümde `DiskDepo.Kaydet` çalıştırır. Ölçüm tek bir `Kaydet` çağrısını değil, koordinatör ve gRPC dahil bütün yazma yolunu kapsar.

**Makine:** Apple M3 (8 çekirdek), 8 GB RAM, SSD (Apple Fabric), macOS 27.0.1, **Docker Desktop (macOS üzerinde Linux sanal makinesi)**. Doğrudan Linux değildir. Disk bilgisi `diskutil info /` çıktısındandır:

![Disk bilgisi: Apple Fabric, SSD](docs/m2-makine-disk.png)

**Komutlar** (her sürüm için ayrı proje adıyla, kümeler sırayla çalıştırılmıştır):

```bash
export DEPO=disk EMBEDDER=sahte-embedder
docker compose -p m2fsyncli up --build -d koordinator dugum     # fsync'siz sürümde -p m2fsyncsiz
sleep 15
for i in 1 2 3; do
  docker compose -p m2fsyncli exec -T koordinator yuk ekle -n 10000 -es 8 -ilk $((i*10000000))
done
docker compose -p m2fsyncli down -v
```

**`fsync`'siz sürüm nasıl elde edildi?** Teslim edilen koda dokunulmadı. Repo dışında geçici bir kopyada `dugum/disk.go` içindeki `ekle()` fonksiyonunun son satırı `return f.Sync()` yerine `return nil` yapılmış, kümesi ayrı proje adıyla derlenmiştir. Koordinatördeki `katalog.log` `fsync`'i bu kopyada da durmaktadır; yalnızca düğümün `metin.dat` ve `vektor.dat` yazımındaki `fsync` kaldırılmıştır. Teslim edilen kodda `fsync` vardır.

**Sonuçlar** (3 tekrar, her tekrarda farklı id aralığı):

| Tekrar | `fsync`'li (ADD/sn) | `fsync`'siz (ADD/sn) |
|---|---|---|
| 1 | 1654,2 | 3015,4 |
| 2 | 1570,2 | 3000,7 |
| 3 | 1670,1 | 3054,8 |
| **Ortalama** | **1631,5** | **3023,6** |

| | `fsync`'li | `fsync`'siz |
|---|---|---|
| Ortalama gecikme (ms) | 4,90 | 2,64 |
| p99 gecikme (ms) | 10,52 | 3,96 |

`fsync`'siz sürüm yaklaşık **1,85 kat** hızlıdır. `fsync`'li ölçüm ayrıca bir kez daha tekrarlanmış (1637,1 / 1819,8 / 1640,8 ADD/sn, ortalama 1699,2) ve ilk sonuca yakın çıkmıştır; ölçüm tekrarlanabilirdir. Bütün isteklerde cevap `OK` olmuştur (30.000/30.000).

Ham çıktılar:

![fsync'li ölçüm çıktısı](docs/m2-fsyncli.png)

![fsync'siz ölçüm çıktısı](docs/m2-fsyncsiz.png)

**Neden `sahte-embedder` kullanıldı?** M2, `fsync` maliyetini ölçmektedir. Gerçek modelde (`model-embedder`) her `ADD` için vektör hesaplanır ve bu süre ölçüme karışırdı. Sahte embedder vektörü neredeyse anında ürettiği için ölçülen süre büyük ölçüde disk yazımından gelir. Ayrıca gerçek model ayrı ve büyük bir imaj ile çok bellek gerektirir; sahte embedder ile test 8 GB RAM'li makinede de hızlı başlar. `.env` dosyası da sahte embedder'ı testler için önermektedir.

**Sahte embedder ile gerçek model arasındaki fark.** Gerçek model, metnin anlamına göre vektör üretir. Sahte embedder (`cmd/sahte-embedder/main.go`) ise metni küçük harfe çevirip karakter üçlülerini (ör. "ist", "sta", "tan") hash'ler, bunları 384 boyuta dağıtır ve vektörü birim uzunluğa getirir. Aynı metin aynı vektörü verir; benzer harfli metinler yakın vektörler alır, ama anlam hesaba katılmaz. Bu yüzden `Kaydet` ve çökme davranışını denemek için yeterlidir, arama kalitesini denemek için değildir.

**Yorum.**

*Fark neden bu kadar?* `fsync`'li sürümde her `Kaydet`, `metin.dat` ve `vektor.dat` için iki `fsync` bekler; istemciye cevap ancak veri depolama aygıtına yazıldıktan sonra döner. `fsync`'siz sürümde `write` verinin yalnızca işletim sisteminin sayfa önbelleğine girmesini bekler, bu çok daha kısa sürer. Gecikmenin ortalamada 4,90 ms'den 2,64 ms'ye düşmesi, aradaki farkın yaklaşık 2,3 ms olduğunu gösterir.

*Fark neden "onlarca kat" değil?* Ölçüm yalnızca `fsync`'i değil, bütün küme yolunu ölçer: koordinatörün embedding çağrısı, shard seçimi, `R=2` kopyaya gRPC ile yazma ve katalogdaki `fsync` her iki sürümde de aynı süreyi tüketir. Ayrıca Docker Desktop'ta düğümlerin dosyaları bir Linux sanal makinesinin disk katmanındadır; bu katmanın `fsync`'i gerçek SSD'ye ne kadar ilettiğini bu ölçümle doğrulamadık. Doğrudan Linux üzerinde (Docker Engine) fark farklı çıkabilir. Bu yüzden sayılar bu makine ve bu kurulum için geçerlidir.

*Koordinatörün seri çalışması.* Koordinatör embedder'a istekleri tek bir pipe üzerinden sırayla gönderir (`koordinator/embedder.go`: "tek model, tek pipe çifti", `sync.Mutex`). Bu nedenle `fsync`'siz sürümdeki yaklaşık 3000 ADD/sn, düğüm yazımıyla değil, koordinatörün seri çalışmasıyla da sınırlı olabilir. Bunu ayrıca ölçmedik; bir varsayımdır.

*`fsync`'siz sürüm neden kabul edilemez?* `Kaydet`, istemciye `OK` döndüğünde "bu kayıt kalıcıdır" demiş olur. `fsync` olmadan `OK` döndüğünde veri hâlâ sayfa önbelleğindedir. Bu aşamada elektrik kesilirse ya da çekirdek çökerse kayıt diske hiç inmemiş olabilir; istemci ise kaydın alındığını sanmaktadır. Veri kaybı sessizdir. İkinci sorun yazma sırasıdır: tasarımımız önce `metin.dat`, sonra `vektor.dat` yazılması ve her adımdan sonra `fsync` ile sıranın sabitlenmesi üzerine kuruludur (kurtarma `n = min(metin kaydı, vektör kaydı)` kuralıyla bu sıraya güvenir). `fsync` yoksa işletim sistemi sayfaları diske istediği sırayla yazabilir; çökme sonrasında `vektor.dat` dosyası `metin.dat`'tan daha uzun, ama içinde yazılmamış (sıfırlarla dolu) bölgeler bulunan bir durumda kalabilir. `vektor.dat` kayıtlarında CRC yoktur; kurtarma yalnızca dosya boyuna ve `metin.dat`'taki kayıt sayısına bakar, bu yüzden böyle bozuk bir vektör kaydını fark edemez ve arama sonuçlarını sessizce bozar. Hız kazancı (yaklaşık 1,85 kat), bu güvenceyi kaybetmeyi haklı çıkarmaz.

### M3: Kaydet ve Ara sırasında sistem çağrıları (Üye 4)

Makine: Intel i7-13620H (16 iş parçacığı), 15 GB bellek, Micron NVMe SSD (MTFDKCD512QFM), Ubuntu 24.04.5 (çekirdek 7.0), Linux üzerinde Docker 29.10 (Docker Desktop değil). Küme: 5 düğüm, `DEPO=disk`, `YERLESIM=shard`, R=2, `sahte-embedder`, sıfırdan kurulmuş.

Komut (3 tekrar, her tekrarda farklı `-ilk`: 1000000, 2000000, 3000000):

```bash
bash scripts/strace-dugum.sh 1 sh -c "yuk ekle -n 2500 -es 1 -ilk 1000000 && yuk sor -n 100 -k 10 -es 1"
```

R=2 ve 5 düğüm olduğu için bir düğüm ADD'lerin yaklaşık %40'ını alır. Bu yüzden 2.500 ADD gönderildi. dugum-1'e düşen `Kaydet` sayısı, komuttan önce ve sonra STATS'taki kayıt sayısının farkından bulundu: **1005, 1057 ve 1033** (ortalama 1032). ASK bütün düğümlere sorulduğu için 100 ASK, dugum-1'de 100 `Ara` demektir.

| Sistem çağrısı | 1. tekrar | 2. tekrar | 3. tekrar | Ortalama | Açıklama |
|---|---|---|---|---|---|
| `fsync` | 2010 | 2114 | 2066 | **2063** | Her `Kaydet`'te tam 2 tane: önce `metin.dat`, sonra `vektor.dat` (1005 × 2, 1057 × 2, 1033 × 2) |
| `write` | 5428 | 5693 | 5555 | **5559** | Her `Kaydet`'te 2 dosya yazması (2010 / 2114 / 2066); kalanı gRPC cevaplarının sokete yazılması |
| `pread64` | 2017 | 2018 | 2018 | **2018** | Her `Ara` 10 sonuç döndürür; her sonucun metni `Getir` ile okunur, `Getir` 2 `pread` yapar (başlık + metin): 100 × 10 × 2 = 2.000. Kalan 17–18 çağrı ayrıca izlenmedi |
| `read` | 6752 (3334 hata) | 7069 (3489 hata) | 6904 (3417 hata) | **6908 (3413 hata)** | Soketten okuma. Hatalar `EAGAIN`: Go soketi veri kalmayana kadar okur, sonra `epoll` ile bekler |
| `epoll_pwait` | 8419 | 8757 | 8515 | **8564** | Go'nun ağ beklemesi (netpoller) |
| `futex` | 16082 | 16851 | 16438 | **16457** | Go çalışma zamanında goroutine'lerin uyutulup uyandırılması, kilitler |
| `nanosleep` | 41915 | 43987 | 43797 | **43233** | Go çalışma zamanının arka plan iş parçacığı (sysmon) ve kısa beklemeler |
| `mmap` | 27 | 1 | 1 | **9,7** | Yalnızca 1 tanesi bizim kodumuzdan: 1. tekrarın ilk `Kaydet`'inde `vektor.dat`'ın 64 MB'lık eşlemesi (`Buyut`). Kalanı Go çalışma zamanının (aşağıya bakınız) |
| **Toplam** | 83.111 | 86.915 | 85.680 | **85.235** | |

Aynı ölçümde: ortalama 151,4 ADD/sn (152,4 / 150,7 / 151,0), ADD gecikmesi ortalama 6,6 ms.

**`mmap` çağrıları neden ayrıca izlendi?** `strace -c` yalnızca sayı verir. Hangi `mmap`'in bizim kodumuzdan geldiğini görmek için küme sıfırdan kurulup aynı komut `strace -f -e trace=mmap,munmap -p $(pidof dugum)` ile tekrar çalıştırıldı. 25 `mmap`'ten yalnızca biri bir dosyayı eşliyordu:

```
mmap(NULL, 67108864, PROT_READ, MAP_SHARED, 7, 0)      ← fd 7 = /veri/dugum-1/vektor.dat
```

Kalan 24'ü dosyasız (`MAP_ANONYMOUS`) ayırmalardı: yeni iş parçacıklarının 8 MB'lık yığınları (`MAP_STACK`, 3 tane), heap için 64–128 MB'lık adres alanı rezervasyonları (`PROT_NONE`) ve küçük ayırmalar. Bunlar Go çalışma zamanının ilk yük altında büyümesidir; 2. ve 3. tekrarda çalışma zamanı ısındığı için yalnızca 1'er `mmap` görüldü. Eşleme 64 MB olduğu ve ~3.000 kayıt (4,6 MB) buna sığdığı için ölçüm boyunca `Buyut` yeniden `mmap` yapmadı.

Yorum:

- `fsync` sayısı `Kaydet` sayısının tam 2 katıdır. Bu, yazma sırasının (metin → `fsync` → vektör → `fsync` → onay) her kayıtta uygulandığını gösterir. ADD hızını da bu iki `fsync` sınırlar: `fsync` çağrı başına ortalama ~0,3 ms sürmüştür.
- **Vektör taraması için hiç sistem çağrısı yoktur.** `vektor.dat` `mmap` ile eşlendiği için 100 `Ara`'nın her biri bütün vektörleri doğrudan bellekten okur. Sayfa önbellekte değilse bu bir page fault olarak çekirdeğe gider; `strace` page fault'ları göstermez. `Ara` sırasında görünen tek disk çağrısı metinleri okuyan `pread64`'tür.
- Çağrıların çoğu (`futex`, `nanosleep`, `epoll_pwait`, `read`) ödevin kodundan değil, Go çalışma zamanından ve gRPC'den gelir. `futex` sayıca `nanosleep`'ten sonra 2. sıradadır, ama `strace -c`'deki sürenin yaklaşık %80'i (%79,6–81,4) `futex`'tedir: bunlar iş parçacıklarının iş beklerken uyuduğu süredir, CPU harcanan süre değildir.
- Üç tekrarın sayıları birbirine yakındır. Farkın çoğu, dugum-1'e düşen `Kaydet` sayısının tekrardan tekrara değişmesinden (1005, 1057, 1033) gelir: `fsync` ve dosya `write` sayıları bu farkla birebir değişir, `pread64` ise sabit kalır çünkü `Ara` sayısı her tekrarda 100'dür.

**Ölçüm sırasında görülen bir şablon sorunu.** Bir denemede dugum-1 kümeye `127.0.0.1:7100` adresiyle katıldı ve hiç kayıt almadı. Düğüm açılırken kendi IP'sini koordinatöre UDP ile "bağlanarak" bulmaktadır (`cmd/dugum/main.go`, `kendiAdresim`). Koordinatörün adı o an Docker DNS'inde henüz çözülemiyorsa düğüm sessizce `127.0.0.1`'i ilan eder. Kalp atışı gönderdiği için STATS'ta `CANLI` görünür, ama koordinatör ona ulaşamaz ve kayıtları yedek düğümlere yazar. Bu yüzden ölçümden önce STATS'ta bütün düğümlerin `172.18.0.x` adresinde olduğu kontrol edildi; `127.0.0.1` görülürse küme yeniden başlatıldı.

### M4: ASK 10 süresi ve düğüm sayısı (Üye 3)

Ayarlar: KOPYA=1, DEPO=disk, sahte-embedder, düğüm başına yaklaşık 2000 kayıt.
Makine: i7-12700H (20 iş parçacığı), WSL2 6.18 (3,8 GB bellek), Docker Desktop, Disk: CT1000P3PSSD8 (SSD).
Komutlar: `yuk ekle -n (düğüm×2000) -es 8`, sonra 3 kez `yuk sor -n 100 -k 10`.

| Düğüm | Kayıt | ASK ort. (3 tekrar) | p95 (3 tekrar ort.) |
|---|---|---|---|
| 1 | 2000 | 1,16 ms | 1,54 ms |
| 3 | 6000 | 1,15 ms | 1,46 ms |
| 5 | 10000 | 1,69 ms | 2,07 ms |

Yorum: 1'den 3 düğüme veri 3 katına çıktığı halde süre değişmedi; scatter-gather beklentiyi karşıladı. 5 düğümde süre yaklaşık %46 arttı. Olası nedenler: koordinatör en yavaş düğümü bekler; bu veri boyutunda arama çok kısa olduğundan ağ ve birleştirme maliyeti öne çıkar; bütün düğümler aynı makinede kaynak paylaşır. Bu nedenler ayrıca ölçülmedi.

### M5: madvise ve sendfile (Üye 2)

Bonus ölçümlerden (b) ve (c) yapılmıştır. Makine ve veri M1 ile aynıdır, her ölçüm 5 kez tekrarlanmıştır.

#### (b) `mmap` aramasında `madvise`

M1 ile aynı oturumda, M1'de hazırlanan programla ölçülmüştür.

```bash
/tmp/ara10 mmap /tmp/v.dat [soguk] [seq | willneed]
```

| Önbellek | İpucu | 5 tekrar (sn) | Ortalama | Major fault |
|---|---|---|---|---|
| sıcak | yok | 0,356 · 0,342 · 0,342 · 0,342 · 0,352 | **0,347 sn** | 0 |
| sıcak | `MADV_SEQUENTIAL` | 0,347 · 0,336 · 0,342 · 0,342 · 0,335 | **0,340 sn** | 0 |
| sıcak | `MADV_WILLNEED` | 0,339 · 0,341 · 0,335 · 0,350 · 0,342 | **0,341 sn** | 0 |
| soğuk | yok | 0,817 · 0,849 · 0,840 · 0,832 · 0,825 | **0,833 sn** | 2 |
| soğuk | `MADV_SEQUENTIAL` | 0,832 · 0,837 · 0,824 · 0,819 · 0,834 | **0,829 sn** | 3 |
| soğuk | `MADV_WILLNEED` | 0,830 · 0,818 · 0,822 · 0,836 · 0,820 | **0,825 sn** | 2 |

**Yorum:** Ortalamalar arasındaki fark, tekrarlar arasındaki oynamadan küçüktür. Sıcakta veri zaten RAM'dedir. Soğukta dosya baştan sona okunduğu için çekirdek önden okumayı kendiliğinden yapar. Bu nedenle `disk_ara.go`'da `madvise` kullanılmamıştır.

#### (c) `read`+`write` ve `sendfile`

`vektor.dat`, hazır `uygulama/05-sifir-kopya/kopya.c` programıyla ham TCP üzerinden başka bir process'e gönderilmiştir. Alıcı aynı makinededir (127.0.0.1), dosya önbellektedir.

```bash
gcc -O2 -o /tmp/kopya uygulama/05-sifir-kopya/kopya.c
/tmp/kopya readwrite /tmp/v.dat
/tmp/kopya sendfile /tmp/v.dat
strace -c -e trace=read,write,sendfile /tmp/kopya readwrite /tmp/v.dat
strace -c -e trace=read,write,sendfile /tmp/kopya sendfile /tmp/v.dat
```

| Yöntem | 5 tekrar (sn) | Ortalama | Çekirdek CPU | Sistem çağrısı |
|---|---|---|---|---|
| `read`+`write` | 0,324 · 0,327 · 0,314 · 0,325 · 0,326 | **0,323 sn** | 0,319 sn | 23.562 `read`, 23.561 `write` |
| `sendfile` | 0,199 · 0,186 · 0,187 · 0,187 · 0,181 | **0,188 sn** | 0,054 sn | 1 `sendfile` |

**Yorum:** `read`+`write` veriyi önce programın belleğine, oradan sokete kopyalar. `sendfile`'da veri programa hiç uğramaz; gönderenin çekirdek CPU süresi yaklaşık 6 kat azalır. Toplam süre aynı oranda azalmaz, çünkü alıcı veriyi iki yöntemde de kendi belleğine kopyalar.

### Dil modeli karşılaştırması: küçük ve orta model (Üye 3)

Aynı 25 soru (`veri/ornek-sorular.txt`, `veri/ornek-masal.txt`) iki modelle sorulmuştur. Ayarlar: `model-embedder`, `DEPO=disk`, `YERLESIM=shard`, R=2, 5 düğüm. Makine: i7-12700H, WSL2, Docker Desktop, yalnızca işlemci.

    docker compose exec -T koordinator yuk soru-testi -answer /kod/veri/ornek-sorular.txt

| | Küçük (Qwen3.5-0.8B) | Orta (Qwen3.5-4B) |
|---|---|---|
| ASK (kanıt ilk 5'te) | 21 / 25 | 21 / 25 |
| ANSWER (doğru) | 16 / 25 | 20 / 25 |
| Kanıt bulunan 21 soruda doğru | 16 | 20 |
| 25 sorunun toplam süresi | 29 sn | 2m20.508s |
| WSL belleği | 4 GB | 10 GB |

**Yorum**

- ASK iki denemede de aynıdır, çünkü aramayı dil modeli değil embedding modeli yapar.
- Kanıt cümlesi ilk 5'te olmayan 4 soruyu iki model de cevaplayamamıştır. Orta model çoğunda bilginin bağlamda olmadığını belirtirken küçük model ilgisiz bir cümleyle cevap vermiştir.
- Orta model, küçük modelin yanlış yaptığı çıkarım ve toplama sorularını doğru cevaplamıştır. İki model de yaş sorusunda yanılmıştır.
- WSL 4 GB iken orta model saniyede 0,4 token'a düşmüş, sunucu bir kez yeniden başlamış ve istekler `ERROR URETICI` dönmüştür. Bellek 10 GB yapılınca hata kalmamıştır. O ilk deneme tabloya alınmamıştır.
- Her model bir kez çalıştırılmıştır.

## 4. Test sonuçları

| # | Senaryo | Kim | Sonuç |
|---|---|---|---|
| T1 | R=2, 5 düğüm, 10.000 ADD | Üye 3 | GECTI |
| T2 | T1 sonrası 1 düğüm `kill -9` | Üye 4 | GECTI |
| T3 | ADD yükü sürerken 1 düğüm `kill -9`, sonra yeniden başlatma | Üye 1, Üye 4 | GECTI |
| T4 | 5.000 ADD sonrası koordinatör `kill -9`, yeniden başlatma | Üye 4 | GECTI |
| T5 | Tek düğüm, 1.000.000 vektör, `ASK 10` 2 sn'nin altında | Üye 2 | GECTI (ortalama 0,31 sn) |
| T6 | Laboratuvarda en az 4 makinede T1 + T2 | herkes | provada GECTI (2. deneme) |

### T1: Dağılım (Üye 3)

T1 (R=2, 5 düğüm, 10.000 ADD, 8 bağlantı, sahte-embedder): 10.000 OK, 56,03 sn, 178,5 ADD/sn.

| Düğüm | Kayıt | Ortalamadan sapma |
|---|---|---|
| 1 | 4084 | +%2,1 |
| 2 | 4132 | +%3,3 |
| 3 | 3703 | -%7,4 |
| 4 | 3938 | -%1,6 |
| 5 | 4143 | +%3,6 |

Ortalama = 10.000 × 2 / 5 = 4000. İzin verilen aralık 3200–4800. Bütün düğümler aralıkta, ölçüt sağlanıyor.

T1 sonrası `STATS` çıktısı:

```
DUGUM 1 172.18.0.8:7100 CANLI 4084
DUGUM 2 172.18.0.3:7100 CANLI 4132
DUGUM 3 172.18.0.7:7100 CANLI 3703
DUGUM 4 172.18.0.6:7100 CANLI 3938
DUGUM 5 172.18.0.4:7100 CANLI 4143
TOPLAM 10000
```

### T3: düğüm tarafı kurtarma testleri (Üye 1)

`kill -9` taklit edilmiştir: depo kapatılır, dosyalar elle çökme sonrası durumlara getirilir ve depo yeniden açılır (`dugum/disk_kurtar_test.go`). Komut: `go test -race -v -run TestKurtar ./dugum`. Hepsi geçmiştir:

| Test | Kurulan durum | Beklenen |
|---|---|---|
| `TestKurtarTemizAcilis` | Düğüm düzgün kapanmış | Hiçbir şey kesilmez, bütün kayıtlar okunur |
| `TestKurtarYarimMetinKaydi` | `metin.dat` sonuna tam başlık ama kesik metin eklendi | Yarım kayıt kesilir, öncekiler korunur |
| `TestKurtarMetinFazlaVektorEksik` | `vektor.dat`'tan son 1544 bayt silindi | Metin fazla; son metin kaydı da kesilir (`n = min`) |
| `TestKurtarYarimVektorKaydi` | `vektor.dat` sonuna yarım kayıt eklendi | Yarım vektör kaydı kesilir |
| `TestKurtarCRCBozuk` | Bir metin kaydının baytı bozuldu | Tarama orada durur, bozuk kayıt ve sonrası kesilir |
| `TestKurtarSacmaUzunluk` | Başlıktaki uzunluk `0` ve `16 MiB + 1` | İki alt testte de kayıt kesilir, düğüm çökmez |

Çıktı:

```
--- PASS: TestKurtarTemizAcilis
--- PASS: TestKurtarYarimMetinKaydi
--- PASS: TestKurtarMetinFazlaVektorEksik
--- PASS: TestKurtarYarimVektorKaydi
--- PASS: TestKurtarCRCBozuk
--- PASS: TestKurtarSacmaUzunluk
PASS
ok  	vektordeposu/dugum	2.299s
```

Bu testler yalnızca düğümün dosya düzeyindeki kurtarmasını sınar. Gerçek `kill -9` ile küme üzerinde yapılan çökme testlerinin (T2, T3, T4) sonuçları [T2, T3, T4: Çökme testleri](#t2-t3-t4-çökme-testleri-üye-4) bölümündedir.

### T2, T3, T4: Çökme testleri (Üye 4)

Komut: `bash scripts/cokme-testi.sh`. Script her testte kümeyi verileriyle silip (`docker compose down -v`) `sahte-embedder` ile sıfırdan kurar ve her test için `GECTI` ya da `KALDI` basar. Ayarlar: `DEPO=disk`, `YERLESIM=shard`, `KOPYA=2`, 5 düğüm.

| Test | Ne yapılıyor | Sonuç |
|---|---|---|
| T2 | 10.000 ADD, ardından dugum-3 `kill -9`. Sonra 10.000 GET ve 20 sabit `ASK 10` | **GECTI**: 10.000 / 10.000 GET doğru metin; 20 sorgunun sonuçları çökmeden öncekiyle aynı |
| T3 | 20.000 ADD sürerken dugum-5 `kill -9`, 3 sn sonra yeniden başlatma | **GECTI**: `OK` almış 20.000 id'nin 20.000'i GET ile okunabildi; düğüm günlüğünde panic yok |
| T4 | 5.000 ADD, ardından koordinatör `kill -9` ve yeniden başlatma | **GECTI**: STATS `TOPLAM 5000`; 5.000 / 5.000 GET doğru metin; 100 yeni ADD `OK`; eski bir id tekrar eklenince `ERROR VAR` |

T2'de çökmeden önceki dağılım (STATS):

```
DUGUM 1 172.18.0.2:7100 CANLI 4236
DUGUM 2 172.18.0.6:7100 CANLI 4024
DUGUM 3 172.18.0.5:7100 CANLI 3737
DUGUM 4 172.18.0.4:7100 CANLI 3897
DUGUM 5 172.18.0.7:7100 CANLI 4106
TOPLAM 10000
```

Bu dağılım da T1'deki ölçüte uyar (aralık 3.200–4.800).

T2'de ASK sonuçları, aynı kümenin çökmeden önceki sonuçlarıyla karşılaştırılır. Her kaydın bir kopyası canlı kaldığı için 4 düğüm kalsa da en iyi 10 sonuç değişmez. Script ayrıca çökmeden önce 20 sorgunun hepsinin 10 sonuç döndürdüğünü kontrol eder; ASK hiç çalışmasaydı "boş = boş" diye yanlışlıkla `GECTI` verilmez.

T3'te istemciye `OK` dönmemiş ADD'ler sayılmaz: söz verilmeyen kayıtların kaybolması hata değildir. Bu çalıştırmada düğüm 3 saniye kapalı kalmasına rağmen 20.000 ADD'nin hepsi `OK` aldı, çünkü ölü düğümün yerine yedek düğüm seçildi (`shard_yerlesim.go`).

T4 doğrudan katalogu sınar. Aynı test `YERLESIM=basit` ile (katalog yalnızca bellekte) `KALDI` verir: koordinatör yeniden başlayınca `TOPLAM 0` olur, 5.000 kaydın hiçbiri bulunamaz ve eski id 1 ikinci kez `OK` alır.

### T5: 1.000.000 vektörde arama (Üye 2)

`ADD` her kayıtta `fsync` beklediği için veri `cmd/t5-yukle` ile topluca hazırlanmıştır. Ayarlar: `DEPO=disk`, `YERLESIM=shard`, `KOPYA=1`, `sahte-embedder`, sıcak önbellek. Ölçüm, M1'deki makinede Docker olmadan yapılmıştır.

```bash
go build -o /tmp/t5bin/ ./cmd/...
export PATH=/tmp/t5bin:$PATH          # her terminalde
t5-yukle /tmp/t5veri 1000000          # veri hazır olmadan diğerleri açılmamalıdır

# 1. terminal
KOPYA=1 VERI=/tmp/t5veri/koordinator koordinator -conf kume.conf
# 2. terminal
dugum -ad dugum-1 -dinle 127.0.0.1:7101 -veri /tmp/t5veri/dugum-1 -depo disk
# 3. terminal
yuk sor -n 20 -k 10                   # ASK 10 süresi
t5 /tmp/t5veri/dugum-1/vektor.dat     # yalnızca Tara süresi
```

| Tekrar | `ASK 10` sayısı | Ortalama | En uzun |
|---|---|---|---|
| 1 | 20 | 310 ms | 373 ms |
| 2 | 20 | 309 ms | 329 ms |
| 3 | 20 | 318 ms | 497 ms |
| 4 | 20 | 315 ms | 353 ms |

Ortalama 0,31 saniye, en uzun istek 0,50 saniyedir; ikisi de 2 saniyelik sınırın altındadır. Yalnızca `Tara`'yı ölçen `cmd/t5` ortalama 292 ms vermiştir. İki değerin yakınlığı, sürenin neredeyse tamamının taramada geçtiğini gösterir.

Şekil 1, `Tara`'daki `float32` düzeltmesinden sonra alınan 4. tekrarı gösterir. Puanın 1'i biraz aşmasının nedeni, `cmd/t5`'in sorgu vektörünü bilerek biraz değiştirmesidir; sıralamayı etkilemez.

![Şekil 1. T5 çıktısı](docs/uye2/t5.png)

*Şekil 1. T5: koordinatör (sol), düğüm (orta), ölçüm (sağ)*

**Birim testleri:** `go test -race ./dugum` geçmektedir. `disk_ara_test.go` şunları sınar: boş depoda arama, kayıt eklenirken eşzamanlı arama, depo yeniden açıldığında aynı sonuç ve geçersiz girdi.

### T6: dört makineli deneme

Laboratuvar demosundan önceki prova 31 Aralık 2026'da yapılmış, aynı ağdaki dört makinenin her birinde bir düğüm çalıştırılmıştır.

| Kontrol | 1. deneme | 2. deneme |
|---|---|---|
| 10.000 `ADD` | tamamı `OK` | tamamı `OK` |
| Dağılım (sınır ±%20) | en çok %3,8 sapma | en çok %3,8 sapma |
| Düğüm öldükten sonra 10.000 `GET` | tamamı doğru | tamamı doğru |
| 20 `ASK 10` | **7'si farklı** | tamamı aynı |
| Sonuç | T1 GECTI, T2 **KALDI** | T1 GECTI, T2 **GECTI** |

![Şekil 2. T6, 1. deneme](docs/uye2/t6-kaldi.jpeg)

*Şekil 2. T6, birinci deneme: T2 kaldı, `ASK` sonuçları değişti*

**Hatanın nedeni:** Aynı sorgu, açık kalan üç düğüme ayrı ayrı gönderilmiştir. İki düğümde birden bulunan 1.916 sonucun 345'inde puan son basamakta farklı çıkmıştır. Örneğin 8773 numaralı kaydın puanı Mac'te 0,878309846, koordinatör makinesinde 0,878309906'dır.

Makinelerden biri ARM işlemcili bir Mac'tir. Go, ARM'de çarpma ve toplamayı tek komutta (FMA) birleştirebilir; bu durumda iki yerine bir yuvarlama yapılır. Mac'ten gelen 2.000 puanın tamamı FMA'lı hesapla, diğer iki makineden gelen puanların tamamı ayrı yuvarlanan hesapla birebir aynı çıkmıştır. Düğüm öldüğünde bazı kayıtlar başka bir makinedeki kopyadan okunmuş, puanları çok yakın olan kayıtlar yer değiştirmiştir.

**Çözüm:** Çarpım ayrıca yuvarlanmıştır:

```go
skor += float32(x * sorgu[j])   // önceki hâli: skor += x * sorgu[j]
```

İkinci denemede 20 sorgunun tamamı aynı sonucu vermiştir. Hata tek makinede görülmez, çünkü bütün düğümler aynı işlemcide çalışır.

![Şekil 3. T6, 2. deneme](docs/uye2/t6-gecti.jpeg)

*Şekil 3. T6, ikinci deneme: T1 ve T2 geçti*

**T1–T4 tekrarı:** `Tara` değiştiği için bu testler Üye 2'nin makinesinde yeniden çalıştırılmıştır. T2, T3 ve T4 `GECTI` sonucunu vermiştir. T1, T2'nin ilk aşamasından okunmuştur: 10.000 `ADD`'in tamamı `OK` almış, düğümlere 3.737 ile 4.236 arasında kayıt düşmüştür (izin verilen aralık 3.200–4.800).

![Şekil 4. T2, T3 ve T4 çıktısı](docs/uye2/t2-t3-t4.png)

*Şekil 4. T2, T3 ve T4 çıktısı*

## 5. İş bölümü

| Üye | Kod | Testler | Ölçümler | Dallar (PR) |
|---|---|---|---|---|
| 1 · Meryem Sena Yüksel | `dugum/disk.go`: dosya biçimleri, yazma sırası, `fsync`, idempotent kayıt, açılışta kurtarma (CRC, `ftruncate`); `dugum/disk_kurtar_test.go` | T3 (düğüm tarafı) | M2 | `yazma_kurtarma_uye1` (#1, #3), `kurtar-test-uye1` (#10) |
| 2 · Sefa Merve Öztürk | `dugum/disk_ara.go`: `mmap` ile arama, eşlemenin büyütülmesi, eşzamanlı `Ara`; `dugum/disk_ara_test.go`; `cmd/t5`, `cmd/t5-yukle` | T5 | M1, M5 (b, c) | `arama-uye2` (#2), `arama-baglama-uye2` (#8), `arama-duzeltme-uye2` (#9), `t5-uye2` (#12), `puan-duzeltme-uye2` (#16), `readme-uye2` |
| 3 · Zehra Oğuz | `koordinator/shard_yerlesim.go`: shard haritası, R kopya, paralel `Kaydet`, yedek düğüm, GET'te kopya değiştirme, scatter-gather ASK | T1 ve dağılım hesabı | M4 | `shard-uye3` (#7), `readme-uye3` (#11) |
| 4 · Sümeyye Nur Kuşçuoğlu | `koordinator/katalog.go`: `katalog.log`, `fsync`, eşzamanlı ADD, koordinatör kurtarma; `scripts/cokme-testi.sh` | T2, T3, T4 | M3 | `katalog-uye4` (#4), `cokme-testi-uye4` (#5), `t4-uye4` (#6), `readme-uye4` |

Görevler GitHub Projects panosunda kartlarla takip edilmektedir: [Myuksel53 / Projects / 1](https://github.com/users/Myuksel53/projects/1).
