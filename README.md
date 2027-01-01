## Görev A: Yazma ve kurtarma (Üye 1)

### Dosya biçimi ve `Kaydet` sırası (A1)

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

**Neden idempotent?** Koordinatör zaman aşımında aynı kaydı yeniden gönderebilir ya da çökmeden sonra yeniden kopyalama aynı `id`'yi tekrar yollayabilir. Harita kaydı yalnızca iki `fsync` bittikten sonra eklendiği için, yarım kalmış bir `Kaydet`'in `id`'si haritada yoktur ve yeniden gönderildiğinde baştan yazılır; tam bitmiş bir `Kaydet` tekrar gelirse yazılmaz. Kayıt iki kez yazılmaz.

**Eşzamanlılık.** `Kaydet` ve `Ara` aynı anda çalışabilir; `sync.RWMutex` ile `Kaydet` yazma kilidini, `Getir` okuma kilidini alır. Kilit olmasaydı iki eşzamanlı `Kaydet` aynı `id`'yi iki kez yazabilir ve harita konumları dosyadakiyle uyuşmazdı.

### Çökme sonrası kurtarma (A2)

Düğüm `kill -9` ile ölürse bir `Kaydet` iki dosyanın arasında yarım kalmış olabilir. Açılışta `kurtar()` (`dugum/disk.go`) şunları yapar:

1. `metin.dat` baştan taranır; her kaydın başlığı okunur, metnin CRC'si hesaplanıp başlıktaki ile karşılaştırılır. Başlık yarımsa, uzunluk `0` ya da `16 MiB`'den büyükse (bozuk başlık), metin dosyanın ortasında bitiyorsa ya da CRC tutmuyorsa tarama **orada durur**. O noktadan sonrası, sağlam görünse bile, güvenilmez sayılır.
2. `vektor.dat` boyunu `1544`'e böleriz; sondaki yarım kayıt sayılmaz.
3. **İki dosyada ortak olan kayıt sayısı** `n = min(sağlam metin kaydı, tam vektör kaydı)` olur. Her iki dosya da bu `n` kayda göre `Truncate` ile kesilir ve `fsync` edilir. Kesilen bayt sayısı düğüm günlüğüne yazılır.
4. `id → konum` haritası ilk `n` kayıttan kurulur ve `mmap` eşlemesi kesme işleminden **sonra** yapılır; aksi halde yarım bir kayıt, eşlemenin kayıt sayısını yanlış hesaplatırdı.

**Kayıt sayıları farklı çıkarsa ne yapıyoruz ve neden?** `Kaydet` önce `metin.dat`'a, sonra `vektor.dat`'a yazdığı için iki dosyada ortak olan kayıtlar baştaki `n` tanesidir. Fazlası, istemciye henüz `OK` denmemiş, yarım kalmış bir `Kaydet`'tir. Bu kaydı atmak veri kaybı değildir: istemci `OK` almadığı için yeniden gönderir, `id` haritada olmadığı için kayıt baştan yazılır. Fazlayı tutmaya çalışmak ise vektörü ya da metni eksik bir kaydı canlı bırakır ve `Ara` ile `Getir` birbirini doğrulayamaz.

**Bilinen sınır: dosyanın ortasındaki bozuk metin kaydı.** Yukarıdaki "veri kaybı değildir" açıklaması yalnızca çökme sırasında yarım kalan son kayıt için geçerlidir. `metin.dat`'ın ortasındaki bir kayıtta CRC tutmazsa (örneğin disk bozulması) tarama orada durur; o kayıt ve sonrasındakiler, istemciye `OK` denmiş olsalar bile, iki dosyadan da kesilir. Bu düğüm o kayıtları kaybeder; kayıtlar yalnızca başka düğümlerdeki kopyalarda (`R=2`) kalır.

**Bilinen sınır.** `vektor.dat` kayıtlarında CRC yoktur; kurtarma vektör için yalnızca dosya boyuna ve metin kayıt sayısına bakar. Bu yüzden vektör dosyasının ortasındaki bir bayt bozulması kurtarmada fark edilmez.

### Test sonuçları: T3, düğüm tarafı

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

### M2: Saniyedeki `Kaydet` sayısı (`fsync`'li ve `fsync`'siz)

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

**Sahte embedder ile gerçek model arasındaki fark.** Gerçek model, metnin anlamına göre 384 sayılık bir vektör üretir; anlamca yakın metinlerin vektörleri birbirine yakındır, bu yüzden `ASK` anlamlı sonuç verir. Sahte embedder ise metnin anlamına bakmaz: vektör, metnin baytlarından türetilen sahte bir sayı dizisidir. Aynı metin aynı vektörü verir, ama anlamca yakın metinlerin vektörleri yakın olmaz; `ASK` sonuçları bu yüzden anlamlı değildir. Sahte embedder `Kaydet` ve çökme davranışını denemek için yeterlidir, arama kalitesini denemek için değildir.

**Sahte embedder vektörü nasıl üretiyor?** Ödev şablonundaki örnek (`uygulama/04-pipe-cocuk/cocuk.c`) şöyle çalışır: önce metnin baytlarından FNV-1a hash'i hesaplanır; sonra bu hash'ten doğrusal eşleşmeli bir üreteçle (`h = h*1103515245 + 12345`) 384 sayı üretilir ve her biri yaklaşık −0,5 ile +0,5 aralığına getirilir; 384 × 4 = 1536 bayt stdout'a yazılır. Kümede çalışan `sahte-embedder` programı şablonun taban imajıyla geldiği için kaynak kodunu inceleyemedik; yukarıdaki yöntemin aynısını kullandığını doğrulamadık.

**Yorum.**

*Fark neden bu kadar?* `fsync`'li sürümde her `Kaydet`, `metin.dat` ve `vektor.dat` için iki `fsync` bekler; istemciye cevap ancak veri depolama aygıtına yazıldıktan sonra döner. `fsync`'siz sürümde `write` verinin yalnızca işletim sisteminin sayfa önbelleğine girmesini bekler, bu çok daha kısa sürer. Gecikmenin ortalamada 4,90 ms'den 2,64 ms'ye düşmesi, aradaki farkın yaklaşık 2,3 ms olduğunu gösterir.

*Fark neden "onlarca kat" değil?* Ölçüm yalnızca `fsync`'i değil, bütün küme yolunu ölçer: koordinatörün embedding çağrısı, shard seçimi, `R=2` kopyaya gRPC ile yazma ve katalogdaki `fsync` her iki sürümde de aynı süreyi tüketir. Ayrıca Docker Desktop'ta düğümlerin dosyaları bir Linux sanal makinesinin disk katmanındadır; bu katmanın `fsync`'i gerçek SSD'ye ne kadar ilettiğini bu ölçümle doğrulamadık. Doğrudan Linux üzerinde (Docker Engine) fark farklı çıkabilir. Bu yüzden sayılar bu makine ve bu kurulum için geçerlidir.

*Koordinatörün seri çalışması.* Koordinatör embedder'a istekleri tek bir pipe üzerinden sırayla gönderir (`koordinator/embedder.go`: "tek model, tek pipe çifti", `sync.Mutex`). Bu nedenle `fsync`'siz sürümdeki yaklaşık 3000 ADD/sn, düğüm yazımıyla değil, koordinatörün seri çalışmasıyla da sınırlı olabilir. Bunu ayrıca ölçmedik; bir varsayımdır.

*`fsync`'siz sürüm neden kabul edilemez?* `Kaydet`, istemciye `OK` döndüğünde "bu kayıt kalıcıdır" demiş olur. `fsync` olmadan `OK` döndüğünde veri hâlâ sayfa önbelleğindedir. Bu aşamada elektrik kesilirse ya da çekirdek çökerse kayıt diske hiç inmemiş olabilir; istemci ise kaydın alındığını sanmaktadır. Veri kaybı sessizdir. İkinci sorun yazma sırasıdır: tasarımımız önce `metin.dat`, sonra `vektor.dat` yazılması ve her adımdan sonra `fsync` ile sıranın sabitlenmesi üzerine kuruludur (kurtarma `n = min(metin kaydı, vektör kaydı)` kuralıyla bu sıraya güvenir). `fsync` yoksa işletim sistemi sayfaları diske istediği sırayla yazabilir; çökme sonrasında `vektor.dat` dosyası `metin.dat`'tan daha uzun, ama içinde yazılmamış (sıfırlarla dolu) bölgeler bulunan bir durumda kalabilir. `vektor.dat` kayıtlarında CRC yoktur; kurtarma yalnızca dosya boyuna ve `metin.dat`'taki kayıt sayısına bakar, bu yüzden böyle bozuk bir vektör kaydını fark edemez ve arama sonuçlarını sessizce bozar. Hız kazancı (yaklaşık 1,85 kat), bu güvenceyi kaybetmeyi haklı çıkarmaz.
