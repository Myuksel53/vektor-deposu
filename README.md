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
| T5 için 1.000.000 kayıtta arama süresi | `cmd/t5/main.go` |

### 1.1 Görev A: Dosya biçimleri ve yazma sırası (Üye 1)

> Bu bölümü Üye 1 yazacak: `metin.dat` ve `vektor.dat` biçimi, yazma sırası (metin → `fsync` → vektör → `fsync` → onay), aynı id ikinci kez gelince yazmadan dönülmesi (idempotent).

### 1.2 Çökmeden sonra iki dosyanın uzlaştırılması (Üye 1)

> Bu bölümü Üye 1 yazacak: açılışta CRC doğrulama, yarım kaydın `ftruncate` ile kesilmesi, iki dosyanın kayıt sayıları farklıysa ne yapıldığı.

### 1.3 `mmap` ile arama ve eşlemenin büyütülmesi (Üye 2)

> Bu bölümü Üye 2 yazacak: `vektor.dat`'ın `mmap` ile eşlenmesi, eşlemenin nasıl büyütüldüğü, `Ara` ile `Kaydet` aynı anda çalışırken kilitleme.

### 1.4 Shard haritası ve yerleşim (Üye 3)

- 1024 shard var. id, splitmix64 ile karıştırılıp shard'a eşlenir; böylece ardışık id'ler de dengeli dağılır.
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
| M1 | 1.000.000 vektörde `ASK 10`: `read` ile ve `mmap` ile, page fault sayıları | Üye 2 | yapılacak |
| M2 | Saniyedeki `Kaydet`: `fsync` ile ve `fsync` olmadan | Üye 1 | yapılacak |
| M3 | 1.000 `Kaydet` + 100 `Ara` sırasında `strace -c -f` | Üye 4 | bitti |
| M4 | *(Bonus)* 1, 3 ve 5 düğümle `ASK 10` süresi | Üye 3 | bitti |

### M1: read ve mmap ile arama (Üye 2)

> Bu bölümü Üye 2 yazacak.

### M2: fsync ile ve fsync olmadan Kaydet (Üye 1)

> Bu bölümü Üye 1 yazacak.

### M3: Kaydet ve Ara sırasında sistem çağrıları (Üye 4)

Makine: Intel i7-13620H (16 iş parçacığı), 15 GB bellek, Micron NVMe SSD (MTFDKCD512QFM), Ubuntu 24.04.5 (çekirdek 7.0), Linux üzerinde Docker 29.10 (Docker Desktop değil). Küme: 5 düğüm, `DEPO=disk`, `YERLESIM=shard`, R=2, `sahte-embedder`, sıfırdan kurulmuş.

Komut (3 tekrar, her tekrarda farklı `-ilk`: 1000000, 2000000, 3000000):

```bash
bash scripts/strace-dugum.sh 1 sh -c "yuk ekle -n 2500 -es 1 -ilk 1000000 && yuk sor -n 100 -k 10 -es 1"
```

R=2 ve 5 düğüm olduğu için bir düğüm ADD'lerin yaklaşık %40'ını alır. Bu yüzden 2.500 ADD gönderildi. dugum-1'e düşen `Kaydet` sayısı, komuttan önce ve sonra STATS'taki kayıt sayısının farkından bulundu: **1005, 1057 ve 1033**. ASK bütün düğümlere sorulduğu için 100 ASK, dugum-1'de 100 `Ara` demektir.

| Sistem çağrısı | 1. tekrar | 2. tekrar | 3. tekrar | Açıklama |
|---|---|---|---|---|
| `fsync` | 2010 | 2114 | 2066 | Her `Kaydet`'te tam 2 tane: önce `metin.dat`, sonra `vektor.dat` (1005 × 2, 1057 × 2, 1033 × 2) |
| `write` | 5428 | 5693 | 5555 | Her `Kaydet`'te 2 dosya yazması (2010 / 2114 / 2066); kalanı gRPC cevaplarının sokete yazılması |
| `pread64` | 2017 | 2018 | 2018 | Her `Ara` 10 sonuç döndürür; her sonucun metni `Getir` ile okunur, `Getir` 2 `pread` yapar (başlık + metin): 100 × 10 × 2 = 2.000. Kalan 17–18 çağrı ayrıca izlenmedi |
| `read` | 6752 (3334 hata) | 7069 (3489 hata) | 6904 (3417 hata) | Soketten okuma. Hatalar `EAGAIN`: Go soketi veri kalmayana kadar okur, sonra `epoll` ile bekler |
| `epoll_pwait` | 8419 | 8757 | 8515 | Go'nun ağ beklemesi (netpoller) |
| `futex` | 16082 | 16851 | 16438 | Go çalışma zamanında goroutine'lerin uyutulup uyandırılması, kilitler |
| `nanosleep` | 41915 | 43987 | 43797 | Go çalışma zamanının arka plan iş parçacığı (sysmon) ve kısa beklemeler |
| `mmap` | 27 | 1 | 1 | Yalnızca 1 tanesi bizim kodumuzdan: 1. tekrarın ilk `Kaydet`'inde `vektor.dat`'ın 64 MB'lık eşlemesi (`Buyut`). Kalanı Go çalışma zamanının (aşağıya bakınız) |
| **Toplam** | 83.111 | 86.915 | 85.680 | |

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
Makine: i7-12700H (20 iş parçacığı), WSL2 6.18 (3,8 GB bellek), Docker Desktop.
Komutlar: `yuk ekle -n (düğüm×2000) -es 8`, sonra 3 kez `yuk sor -n 100 -k 10`.

| Düğüm | Kayıt | ASK ort. (3 tekrar) | p95 (3 tekrar ort.) |
|---|---|---|---|
| 1 | 2000 | 1,16 ms | 1,54 ms |
| 3 | 6000 | 1,15 ms | 1,46 ms |
| 5 | 10000 | 1,69 ms | 2,07 ms |

Yorum: 1'den 3 düğüme veri 3 katına çıktığı halde süre değişmedi; scatter-gather beklentiyi karşıladı. 5 düğümde süre yaklaşık %46 arttı. Olası nedenler: koordinatör en yavaş düğümü bekler; bu veri boyutunda arama çok kısa olduğundan ağ ve birleştirme maliyeti öne çıkar; bütün düğümler aynı makinede kaynak paylaşır. Bu nedenler ayrıca ölçülmedi.

## 4. Test sonuçları

| # | Senaryo | Kim | Sonuç |
|---|---|---|---|
| T1 | R=2, 5 düğüm, 10.000 ADD | Üye 3 | GECTI |
| T2 | T1 sonrası 1 düğüm `kill -9` | Üye 4 | GECTI |
| T3 | ADD yükü sürerken 1 düğüm `kill -9`, sonra yeniden başlatma | Üye 1, Üye 4 | GECTI |
| T4 | 5.000 ADD sonrası koordinatör `kill -9`, yeniden başlatma | Üye 4 | GECTI |
| T5 | Tek düğüm, 1.000.000 vektör, `ASK 10` 2 sn'nin altında | Üye 2 | yapılacak |
| T6 | Laboratuvarda en az 4 makinede T1 + T2 | herkes | laboratuvarda |

### T1: Dağılım (Üye 3)

T1 (R=2, 5 düğüm, 10.000 ADD, 8 bağlantı, sahte-embedder): 10.000 OK, 41,12 sn, 243,2 ADD/sn.

| Düğüm | Kayıt | Ortalamadan sapma |
|---|---|---|
| 1 | 4084 | +%2,1 |
| 2 | 4132 | +%3,3 |
| 3 | 3703 | -%7,4 |
| 4 | 3938 | -%1,6 |
| 5 | 4143 | +%3,6 |

Ortalama = 10.000 × 2 / 5 = 4000. İzin verilen aralık 3200–4800. Bütün düğümler aralıkta, ölçüt sağlanıyor.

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

> Bu bölümü Üye 2 yazacak (`cmd/t5`).

## 5. İş bölümü

| Üye | Kod | Testler | Ölçümler | Dallar (PR) |
|---|---|---|---|---|
| 1 · Meryem Sena Yüksel | `dugum/disk.go`: dosya biçimleri, yazma sırası, `fsync`, idempotent kayıt, açılışta kurtarma (CRC, `ftruncate`); `dugum/disk_kurtar_test.go` | T3 (düğüm tarafı) | M2 | `yazma_kurtarma_uye1` (#1, #3), `kurtar-test-uye1` (#10) |
| 2 · Sefa Merve Öztürk | `dugum/disk_ara.go`: `mmap` ile arama, eşlemenin büyütülmesi, eşzamanlı `Ara`; `cmd/t5` | T5 | M1 | `arama-uye2` (#2), `arama-baglama-uye2` (#8), `arama-duzeltme-uye2` (#9) |
| 3 · Zehra Oğuz | `koordinator/shard_yerlesim.go`: shard haritası, R kopya, paralel `Kaydet`, yedek düğüm, GET'te kopya değiştirme, scatter-gather ASK | T1 ve dağılım hesabı | M4 | `shard-uye3` (#7), `readme-uye3` (#11) |
| 4 · Sümeyye Nur Kuşçuoğlu | `koordinator/katalog.go`: `katalog.log`, `fsync`, eşzamanlı ADD, koordinatör kurtarma; `scripts/cokme-testi.sh` | T2, T3, T4 | M3 | `katalog-uye4` (#4), `cokme-testi-uye4` (#5), `t4-uye4` (#6), `readme-uye4` |

Görevler GitHub Projects panosunda kartlarla takip edilmektedir: [Myuksel53 / Projects / 1](https://github.com/users/Myuksel53/projects/1).
