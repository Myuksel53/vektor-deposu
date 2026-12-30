## Görev A: Yazma ve kurtarma (Üye 1)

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
