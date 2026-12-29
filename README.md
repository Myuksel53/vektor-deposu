# Dağıtık Vektör Deposu — Şablon

Sistem Programlama 2026–2027 dönem ödevinin şablon reposudur. Ödevin bütün
ayrıntıları (mimari, görevler, testler, puanlama, takvim) ödev metninde
anlatılmaktadır. Bu dosyada yalnızca şablonun nasıl çalıştırıldığı yer almaktadır.

### 📄 [Ödev metni için tıklayınız](odev/ODEV-METNI.md)

- [Ödevin akışı: bir cümle sisteme nasıl girer, bir soru nasıl cevaplanır?](odev/ODEV-AKISI.md)
- [Uygulama: ödevdeki sistem çağrılarının C ve Go örnekleri](uygulama/README.md)

Şablon ilk günden uçtan uca çalışmaktadır: küme kurulmakta, masallar yüklenmekte,
sorular anlamca aranmakta ve dil modeli cevap üretmektedir. Ancak kayıtlar yalnızca
bellekte ve tek kopya tutulmaktadır; bir düğüm `kill -9` ile öldürüldüğünde kayıtlar
kaybolmaktadır. Bu eksikleri gidermek sizin görevinizdir.

## Repo nasıl kullanılmalıdır?

- Bu repo, grubun **yalnızca bir üyesi** tarafından fork'lanmalıdır (sağ üstteki
  **Fork** düğmesi). Diğer üyeler bu fork'a collaborator olarak eklenmeli
  (Settings → Collaborators) ve bütün grup aynı fork üzerinde çalışmalıdır.
- Biten ödev, fork'un `main` dalına **push** edilmeli ya da dallardan pull request
  açılarak fork'un içinde **merge** edilmelidir. Şablon repoya
  (`Omu-Ceng-Research/vektor-deposu`) pull request açılmamalıdır.
- Teslim, fork'un `main` dalına konan `v1.0` etiketiyle, en geç **3 Ocak 2027 Pazar 23.59**
  yapılmaktadır (ayrıntılar: [ödev metni, 11.1](odev/ODEV-METNI.md#111-teslim)).
- 3 ve 4 kişilik gruplar için önerilen iş bölümü ve haftalık plan
  [ödev metninin 10. bölümünde](odev/ODEV-METNI.md#10-çalışma-takvimi-ve-iş-bölümü) verilmektedir.

```bash
git clone https://github.com/<fork-sahibi>/vektor-deposu
cd vektor-deposu
# ... çalışma ...
git push origin main
git tag v1.0 && git push origin v1.0      # teslim
```

## İçindekiler

| Bileşen | Dosya | Durum |
|---|---|---|
| Küme üyeliği: katılım, kalp atışı, CANLI/OLU | `koordinator/kume.go`, `dugum/uyelik.go` | hazır |
| gRPC arayüzü ve üretilmiş kodu | `proto/kume.proto`, `kumepb/` | hazır |
| Düğümler arası mesaj (Selam) | `dugum/sunucu.go`, `dugum/uyelik.go` | hazır |
| İstemci protokolü (ADD, GET, ASK, ANSWER, STATS, QUIT) | `koordinator/protokol.go`, `koordinator/sunucu.go` | hazır |
| Embedding modeli (çocuk process, pipe) | `koordinator/embedder.go`, `cmd/sahte-embedder` | hazır |
| Dil modeli ile cevap üretme | `koordinator/uretici.go` | hazır |
| Tek komutla çalıştırma | `docker-compose.yml`, `Dockerfile`, `.env` | hazır |
| Ölçüm ve test araçları (`yuk`, `onbellek`, `strace-dugum.sh`) | `cmd/yuk`, `cmd/onbellek`, `scripts/strace-dugum.sh` | hazır |
| **Görev A:** sistem çağrılarıyla diske yazma | `dugum/disk.go` | **★ sizin** |
| **Görev B:** shard koordinasyonu, katalog | `koordinator/yerlesim.go` | **★ sizin** |
| Çökme testi scripti | `scripts/cokme-testi.sh` | **★ sizin** |
| Geçici yerine-koyucular | `dugum/bellek.go`, `koordinator/basit_yerlesim.go` | hazır, sonra kullanılmayacak |

## 1. Gereksinimler

- Docker Desktop (Windows, macOS) ya da Docker Engine (Linux)
- `go-baslangic` reposundaki ortam. İmajlar ilk çalıştırmada kendiliğinden
  indirilmektedir (toplam ~2,5 GB, bir kez).
- Docker Desktop'ta en az 4 GB bellek ayrılmış olmalıdır (Settings → Resources).

## 2. Tek komutla çalıştırma

Repo klasöründe:

```bash
docker compose up --build
```

1 koordinatör (gerçek embedding modeliyle), 5 depolama düğümü ve dil modeli
başlamaktadır. Düğümler kendiliğinden kümeye katılmakta ve birbirlerine selam
göndermektedir. Durdurmak için Ctrl+C'ye basınız.

Arka planda çalıştırmak ve günlükleri izlemek için:

```bash
docker compose up --build -d
docker compose logs -f koordinator
docker compose logs -f dugum
```

## 3. Masalınızı yükleme ve soru sorma

Grubunuza verilen `grup-NN.txt` dosyasını `veri/` klasörüne kopyalayınız. Sonra:

```bash
docker compose exec koordinator bash /kod/scripts/yukle.sh /kod/veri/grup-NN.txt
docker compose exec koordinator bash /kod/scripts/sor.sh "ASK 3 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh "ANSWER 5 Kahramanın atının adı neydi?"
docker compose exec koordinator bash /kod/scripts/sor.sh STATS
```

Masalınız gelene kadar `veri/ornek-masal.txt` dosyası kullanılabilir; örnek
sorular ve beklenen cevaplar `veri/ornek-sorular.txt` dosyasındadır.
Bütün soruları tek seferde sormak ve beklenen cevabın bulunup bulunmadığını görmek için:

```bash
docker compose exec koordinator yuk soru-testi /kod/veri/ornek-sorular.txt          # yalnızca ASK
docker compose exec koordinator yuk soru-testi -answer /kod/veri/ornek-sorular.txt  # ANSWER da (yavaş)
```

Hazır `BellekDepo` ile 25 sorunun 21'inde doğru cümle ilk 5 sonuç içinde gelmektedir. Kendi
kodunuzla da aynı sonuç alınmalıdır. Kendi masalınız için aynı biçimde (`soru<TAB>beklenen`)
bir soru dosyası yazabilirsiniz.

Komutları elle yazmak için koordinatöre bağlanınız:

```bash
docker compose exec koordinator nc localhost 7000
```

Embedding modelinin metinleri nasıl sayılara çevirdiğini kümeden bağımsız görmek için:

```bash
docker compose exec koordinator vektorle /kod/veri/ornek-masal.txt
docker compose exec koordinator vektorle -sor "Değerli eşyayı kim çaldı?" /kod/veri/ornek-masal.txt
```

## 4. Kümeyle oynama

| Amaç | Komut |
|---|---|
| Düğüm sayısını 8 yapmak | `docker compose up -d --scale dugum=8` |
| 3. düğümü `kill -9` ile öldürmek | `docker kill -s KILL vektor-deposu-dugum-3` |
| 3. düğümü yeniden başlatmak | `docker start vektor-deposu-dugum-3` |
| Koordinatörü öldürmek | `docker kill -s KILL vektor-deposu-koordinator-1` |
| Embedder'ı öldürmek | `docker compose exec koordinator pkill -9 -f model-embedder` |
| 3. düğümün sistem çağrılarını izlemek | `docker compose exec --index 3 dugum sh -c 'strace -f -p $(pidof dugum)'` |
| 3. düğümün veri klasörüne bakmak | `docker compose exec --index 3 dugum ls -l /veri/dugum-3` |
| Kümeyi durdurmak (veriler kalır) | `docker compose down` |
| Kümeyi verileriyle birlikte silmek | `docker compose down -v` |

### 4.1 Ölçüm araçları

Ölçümler (ödev metni, bölüm 8) için şu araçlar hazır verilmektedir. Yük ölçümlerinde
`.env` dosyasında `EMBEDDER=sahte-embedder` kullanınız; gerçek model cümle başına 30–100 ms
harcadığı için sizin kodunuzun süresini gölgelemektedir.

| Amaç | Komut | Ölçüm |
|---|---|---|
| 10.000 ADD gönderip saniyedeki ADD sayısını ve gecikmeyi ölçmek | `docker compose exec koordinator yuk ekle -n 10000 -es 8` | M2 |
| 100 ASK gönderip gecikme dağılımını ölçmek | `docker compose exec koordinator yuk sor -n 100 -k 10` | M1, M4 |
| Bir düğümün sistem çağrılarını bir komut süresince saymak | `bash scripts/strace-dugum.sh 1 yuk ekle -n 1000 -es 1` | M3 |
| Bir dosyanın yüzde kaçının sayfa önbelleğinde olduğunu görmek | `docker compose exec --index 1 dugum onbellek durum /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir dosyayı önbellekten atmak (soğuk önbellek; root gerekmez) | `docker compose exec --index 1 dugum onbellek bosalt /veri/dugum-1/vektor.dat` | M1, M5 |
| Bir komutun süresini, CPU zamanını ve page fault sayılarını görmek | `/usr/bin/time -v <komut>` | M1, M5 |

- `yuk ekle` her seferinde aynı cümleleri üretmektedir (`-tohum`); id'ler `-ilk` ile verilmektedir. Aynı id ikinci kez gönderilirse `ERROR VAR` alınmaktadır.
- `yuk` bilgisayarınızdan da çalıştırılabilmektedir: `go run ./cmd/yuk -adres 127.0.0.1:7000 sor -n 100`.
- `onbellek bosalt`, `posix_fadvise(POSIX_FADV_DONTNEED)` ile yalnızca verilen dosyanın sayfalarını atmaktadır; `echo 3 > /proc/sys/vm/drop_caches` gibi bütün sistemi etkilememekte ve Docker Desktop'ta da çalışmaktadır. Ardından `onbellek durum` ile %0'a indiği doğrulanmalıdır.
- `strace-dugum.sh` çıktısı `strace-dugum-<no>.txt` dosyasına da yazılmaktadır. R=2 ve 5 düğümde her kayıt yalnızca 2 düğüme gittiği için seçilen düğüm isteklerin bir kısmını görmektedir.

## 5. Ayarlar

`.env` (docker compose kendiliğinden okumaktadır):

| Değişken | Değerler |
|---|---|
| `DUGUM_SAYISI` | düğüm sayısı (varsayılan 5) |
| `DEPO` | `bellek` (hazır) · `disk` (Görev A) |
| `EMBEDDER` | `model-embedder` (gerçek model) · `sahte-embedder` (testler, hızlı ve deterministik) |

`kume.conf` (koordinatör):

| Değişken | Değerler |
|---|---|
| `KOPYA` | her kaydın kaç düğümde saklanacağı, R (varsayılan 2) |
| `YERLESIM` | `basit` (hazır) · `shard` (Görev B) |

Ayar değiştirildikten sonra `docker compose up --build -d` komutunu tekrar çalıştırınız.

## 6. Geliştirme döngüsü

Kodu değiştirdikten sonra yalnızca şu komut yeterlidir; değişen imajlar yeniden
derlenmekte ve değişen konteynerler yeniden başlatılmaktadır:

```bash
docker compose up --build -d
```

Docker Compose olmadan, process'ler hâlinde (strace ve `kill -9` denemeleri için
en kolay yol) `go-baslangic` ortamının içinde:

```bash
bash scripts/yerel-kume.sh 3 disk        # 1 koordinatör + 3 düğüm, sahte-embedder ile
kill -9 $(cat veri/log/dugum-2.pid)
strace -f -e trace=write,fsync -p $(cat veri/log/dugum-1.pid)
bash scripts/yerel-kume.sh durdur
```

## 7. Grupta çok makineli çalıştırma

Gruplar 3–4 kişiden oluşmaktadır; sistem en az iki makinede çalıştırılmaktadır.
Makineler iki türe ayrılmaktadır:

| Makine | Sayı | Çalışan | Script |
|---|---|---|---|
| Dil modeli makinesi | 1 | llama.cpp sunucusu (port 8081) | `scripts/dil-modeli.sh` |
| Küme makineleri | en az 1 | koordinatör (yalnızca birinde, port 7000/7001) ve düğümler (port 7101–7109) | `scripts/kume-makinesi.sh` |

**Her grup dil modelini kendi bilgisayarlarından birinde çalıştırmaktadır;** bölüm
tarafından ortak bir dil modeli sunucusu verilmemektedir. Ekran kartı
gerekmemektedir: Qwen3.5-4B (`orta`) yalnızca işlemciyle de çalışmaktadır (dizüstü
bir işlemcide bir cevap yaklaşık 10–30 saniye). **Dil modeli makinesi olarak belleği
en fazla olan (en az 8 GB) bilgisayarı seçiniz.** Grupta NVIDIA ekran kartlı bir
bilgisayar varsa o seçilip 9B modeli (`buyuk --gpu`) kullanılabilmektedir. Grup
sayısına göre dağılım şöyledir:

| Grup | Dil modeli makinesi | Küme makineleri |
|---|---|---|
| 3 kişi | A | B: koordinatör ve düğümler; C: düğümler |
| 4 kişi | A | B: koordinatör ve düğümler; C ve D: düğümler |

Dil modeli makinesi de isterse düğüm çalıştırabilmektedir (düğümler az bellek
kullanmaktadır). Bütün makineler aynı ağda olmalı ve güvenlik duvarı ilgili
portlara izin vermelidir.

### 7.1 Dil modeli makinesi

```bash
bash scripts/dil-modeli.sh kucuk         # Qwen3.5-0.8B, indirme yok, ~1,5 GB RAM
bash scripts/dil-modeli.sh orta          # Qwen3.5-4B, ~3 GB bir kez indirilir, ~4 GB RAM (önerilen)
bash scripts/dil-modeli.sh buyuk --gpu   # Qwen3.5-9B, ~5,7 GB, NVIDIA ekran kartıyla
```

Script modeli indirmekte (SHA-256 ile doğrulamaktadır), sunucuyu başlatmakta,
bir deneme sorusu göndermekte ve koordinatör makinesinde çalıştırılacak komutu
basmaktadır. Sunucu arka planda çalışmaya devam etmektedir:

```bash
bash scripts/dil-modeli.sh dene          # bir soru gönderip süresini ölçer
docker logs -f vektor-dil-modeli         # günlükler
bash scripts/dil-modeli.sh durdur
```

### 7.2 Küme makineleri

Koordinatör makinesinde (dil modeli 10.0.0.7'de çalışıyorsa):

```bash
bash scripts/kume-makinesi.sh koordinator 10.0.0.7
```

Her düğüm **ayrı bir terminalde** başlatılmaktadır; koordinatör makinesi de
düğüm çalıştırabilmektedir. Koordinatörün IP'si 10.0.0.5 ise:

```bash
bash scripts/kume-makinesi.sh dugum 10.0.0.5 1     # 1. terminal
bash scripts/kume-makinesi.sh dugum 10.0.0.5 2     # 2. terminal
```

Düğümün adı makinenin IP'sinin son sayısından ve düğüm numarasından
oluşmaktadır: 10.0.0.12 makinesindeki 2. düğüm `dugum-122` adını almakta ve
7102 portunu dinlemektedir. Aynı komut tekrar çalıştırıldığında düğüm aynı
kimlikle ve aynı veri klasörüyle kümeye geri dönmektedir.

| Amaç | Komut |
|---|---|
| Düğümü `kill -9` ile öldürmek | `docker kill -s KILL dugum-122` |
| Düğümü düzgünce durdurmak | düğümün terminalinde Ctrl+C |
| Düğümün sistem çağrılarını izlemek | `docker exec dugum-122 sh -c 'strace -f -p $(pidof dugum)'` |
| Bu makinedeki kümeyi durdurmak | `bash scripts/kume-makinesi.sh durdur` |

Depo türü `.env` dosyasındaki `DEPO` değişkeninden alınmaktadır. IP
kendiliğinden bulunamazsa (Windows/WSL'de) `ipconfig` ile bakılan adres
verilmelidir:

```bash
IP=10.0.0.12 bash scripts/kume-makinesi.sh dugum 10.0.0.5 1
```

Tek başına geliştirme yaparken (dil modeli makinesine erişim yokken) koordinatör
`yok` ile başlatılabilmektedir; o durumda ANSWER dışındaki bütün komutlar
çalışmaktadır:

```bash
bash scripts/kume-makinesi.sh koordinator yok
```

## 8. gRPC kodunun yeniden üretilmesi

`proto/kume.proto` değiştirilirse `kumepb/` yeniden üretilmelidir. `protoc`,
`protoc-gen-go` ve `protoc-gen-go-grpc` kurulu bir ortamda:

```bash
protoc --go_out=. --go_opt=module=vektordeposu --go-grpc_out=. --go-grpc_opt=module=vektordeposu proto/kume.proto
```

Değişikliğin gerekçesi README'nize yazılmalıdır.

## Görev B: Shard tasarımı ve T1 sonucu

- 1024 shard var. id, splitmix64 ile karıştırılıp shard'a eşlenir; böylece ardışık id'ler de dengeli dağılır.
- Her shard için canlı düğümler rendezvous hashing ile sıralanır, ilk R=2 düğüm seçilir. Bir düğüm ölünce sıradaki devreye girer.

T1 (R=2, 5 düğüm, 10.000 ADD, 8 bağlantı, sahte-embedder): 10.000 OK, 41,12 sn, 243,2 ADD/sn.

| Düğüm | Kayıt | Ortalamadan sapma |
|---|---|---|
| 1 | 4084 | +%2,1 |
| 2 | 4132 | +%3,3 |
| 3 | 3703 | -%7,4 |
| 4 | 3938 | -%1,6 |
| 5 | 4143 | +%3,6 |

Ortalama = 10.000 × 2 / 5 = 4000. İzin verilen aralık 3200–4800. Bütün düğümler aralıkta, ölçüt sağlanıyor.

### Okuma ve arama (GET, ASK)

- GET: katalogdan kaydın kopyaları bulunur. Önce canlı düğümler denenir (1 sn), biri cevap vermezse diğer kopyaya geçilir.
- ASK: bütün canlı düğümlere paralel sorulur (2 sn). Cevap vermeyen atlanır, tekrar eden ve katalogda olmayan id'ler elenir, en iyi k sonuç döner (scatter-gather).
- Kaydet zaman aşımı 3 sn'dir. Yeterli onay gelmezse sıradaki yedek düğüm denenir.
- Sınırlama: ölen düğümdeki kayıtlar yeniden kopyalanmaz, tek kopya kalır.

### M4: ASK 10 süresi ve düğüm sayısı

Ayarlar: KOPYA=1, DEPO=disk, sahte-embedder, düğüm başına yaklaşık 2000 kayıt.
Makine: i7-12700H (20 iş parçacığı), WSL2 6.18 (3,8 GB bellek), Docker Desktop.
Komutlar: `yuk ekle -n (düğüm×2000) -es 8`, sonra 3 kez `yuk sor -n 100 -k 10`.

| Düğüm | Kayıt | ASK ort. (3 tekrar) | p95 (3 tekrar ort.) |
|---|---|---|---|
| 1 | 2000 | 1,16 ms | 1,54 ms |
| 3 | 6000 | 1,15 ms | 1,46 ms |
| 5 | 10000 | 1,69 ms | 2,07 ms |

Yorum: 1'den 3 düğüme veri 3 katına çıktığı halde süre değişmedi; scatter-gather beklentiyi karşıladı. 5 düğümde süre yaklaşık %46 arttı. Olası nedenler: koordinatör en yavaş düğümü bekler; bu veri boyutunda arama çok kısa olduğundan ağ ve birleştirme maliyeti öne çıkar; bütün düğümler aynı makinede kaynak paylaşır. Bu nedenler ayrıca ölçülmedi.

## Görev B: Katalog ve koordinatör kurtarması (Üye 4)

Kod: `koordinator/katalog.go`, test: `koordinator/katalog_test.go`.

### katalog.log biçimi

Dosya yalnızca sona ekleme ile yazılır (`O_APPEND`). Her kayıt bir id'nin hangi düğümlerde saklandığını tutar. Bütün sayılar little-endian'dır:

```
[id: uint64][adet: uint32][crc32: uint32][düğüm id: uint32 × adet]      (16 + 4 × adet bayt)
```

- `adet`, kaydın kaç düğümde olduğudur (R=2 için 2, kayıt 24 bayt).
- `crc32`, kendisi dışındaki bütün baytların IEEE CRC32 değeridir (ilk 12 bayt + düğüm listesi).
- Okurken `adet` 1–64 aralığında değilse kayıt bozuk sayılır. Böylece bozuk bir başlık "3 milyar düğüm" gibi bir sayıyla dosyanın dışını okutamaz.

### ADD sırasında katalog

1. `Ayir(id)`: id katalogda ya da şu an eklenmekte olanlar (`bekleyen`) arasındaysa `ErrVar` döner. İkisi tek kilit altında kontrol edildiği için aynı id ile aynı anda gelen iki ADD'den yalnızca biri geçer.
2. R düğümden onay gelmezse `Iptal(id)` ile ayrılan id serbest bırakılır, id tekrar eklenebilir.
3. `Kesinlestir(id, düğümler)`: kayıt dosyaya yazılır, ardından `fsync` yapılır. Ancak bundan sonra kayıt bellekteki haritaya girer ve istemciye `OK` döner. `write` ya da `fsync` hata verirse dosya son sağlam boya (`Truncate`) geri kesilir, yarım kayıt kalmaz.

Katalog bellekte de bir harita (`id → düğümler`) olarak tutulur. GET ve ASK diski okumaz, yalnızca haritaya bakar.

### Koordinatör açılışı (kill -9 sonrası)

1. `katalog.log` baştan okunur. Her kaydın `adet` değeri, tam olup olmadığı ve CRC'si kontrol edilir, sağlam kayıtlar haritaya yüklenir.
2. İlk bozuk ya da yarım kayıtta durulur, dosya son sağlam kaydın bittiği yerden `ftruncate` ile kesilir ve `fsync` yapılır. Yarım kalan kayıt istemciye hiç `OK` denmemiş bir ADD'dir, çünkü `OK` yalnızca `fsync`'ten sonra dönülür.
3. Her açılışta klasör de `fsync` edilir. Böylece dosya ilk kez oluşturulduysa adı da diskte kalıcı olur.

Shard haritası ayrıca diske yazılmaz. Haritanın "hangi düğümler" kısmı, rendezvous hashing ile canlı düğüm listesinden her seferinde aynı biçimde hesaplanır. Her kaydın gerçekte hangi düğümlere yazıldığı ise katalogda saklanır. Bu yüzden koordinatör yeniden açıldığında katalogu okuması yeterlidir. Düğüm listesi değişse bile eski kayıtlar katalogdaki düğümlerden okunur.

Katalogda olmayan bir id (ör. düğüme yazılmış ama `OK` almamış yarım bir ADD) hiçbir cevapta görünmez: GET katalogda yoksa `NOT_FOUND` döner, ASK düğümlerden gelen sonuçlardan katalogda olmayanları atar.

Birim testleri (`go test ./koordinator`):

- `TestKatalogKurtarma`: sonuna yarım kayıt eklenmiş katalog yeniden açılınca sağlam kayıtlar duruyor, yarım kayıt kesiliyor.
- `TestKatalogEszamanli`: aynı id'yi 100 goroutine aynı anda ayırmaya çalışınca yalnızca biri başarılı oluyor.

## Test sonuçları: T2, T3, T4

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

Ortalama 10.000 × 2 / 5 = 4.000, izin verilen aralık 3.200–4.800. Bütün düğümler aralıkta.

T2'de ASK sonuçları, aynı kümenin çökmeden önceki sonuçlarıyla karşılaştırılır. Kopyalardan biri her zaman canlı kaldığı için 4 düğüm kalsa da en iyi 10 sonuç değişmez.

## M3: Kaydet ve Ara sırasında sistem çağrıları

Makine: Intel i7-13620H (16 iş parçacığı), 15 GB bellek, Micron NVMe SSD, Ubuntu 24.04.3 (çekirdek 7.0), Linux üzerinde Docker 28.5 (Docker Desktop değil).

Komut (3 tekrar, her tekrarda farklı `-ilk`):

```bash
bash scripts/strace-dugum.sh 1 sh -c "yuk ekle -n 2500 -es 1 -ilk 3000000 && yuk sor -n 100 -k 10 -es 1"
```

R=2 ve 5 düğüm olduğu için bir düğüm ADD'lerin yaklaşık %40'ını alır. Bu yüzden 2.500 ADD gönderildi; dugum-1'e düşen `Kaydet` sayısı STATS'taki kayıt sayısının artışından bulundu: 1030, 1020 ve 1010. ASK bütün düğümlere sorulduğu için 100 ASK, dugum-1'de 100 `Ara` demektir.

| Sistem çağrısı | 1. tekrar | 2. tekrar | 3. tekrar | Açıklama |
|---|---|---|---|---|
| `fsync` | 2066 | 2040 | 2020 | Her `Kaydet`'te 2 tane: önce `metin.dat`, sonra `vektor.dat` (1030 × 2 = 2060) |
| `write` | 5554 | 5480 | 5433 | Her `Kaydet`'te 2 dosya yazması (~2.060); kalanı gRPC cevaplarının sokete yazılması |
| `pread64` | 2017 | 2018 | 2018 | Her `Ara` 10 sonuç döndürür; her sonucun metni `Getir` ile okunur, `Getir` 2 `pread` yapar (başlık + metin): 100 × 10 × 2 = 2.000 |
| `read` | 6906 (3416 hata) | 6815 (3374 hata) | 6761 (3347 hata) | Soketten okuma. Hatalar `EAGAIN`: Go soketi veri kalmayana kadar okur, sonra `epoll` ile bekler |
| `epoll_pwait` | 8556 | 8446 | 8451 | Go'nun ağ beklemesi (netpoller) |
| `futex` | 16342 | 16010 | 15737 | Go çalışma zamanında goroutine'lerin uyutulup uyandırılması, kilitler |
| `nanosleep` | 43228 | 42586 | 41086 | Go çalışma zamanının arka plan iş parçacığı (sysmon) ve kısa beklemeler |
| `mmap` | 1 | 3 | 0 | 1. tekrardaki, `vektor.dat` eşlemesinin 64 MB'a büyütülmesi (`Buyut`). Sonraki kayıtlar bu alana sığdığı için yeni `mmap` gerekmedi |
| **Toplam** | 85.033 | 83.727 | 81.837 | |

Aynı ölçümde: ortalama 156 ADD/sn (153,6 / 158,0 / 156,9), ADD gecikmesi ortalama ~6,4 ms.

Yorum:

- `fsync` sayısı `Kaydet` sayısının tam 2 katıdır. Bu, 5.2'deki yazma sırasının (metin → `fsync` → vektör → `fsync` → onay) her kayıtta uygulandığını gösterir. ADD hızını da bu iki `fsync` sınırlar.
- **Vektör taraması için hiç sistem çağrısı yoktur.** `vektor.dat` `mmap` ile eşlendiği için 100 `Ara`'nın her biri bütün vektörleri doğrudan bellekten okur. Sayfa önbellekte değilse bu bir page fault olarak çekirdeğe gider; `strace` page fault'ları göstermez. `Ara` sırasında görünen tek disk çağrısı metinleri okuyan `pread64`'tür.
- Çağrıların çoğu (`futex`, `nanosleep`, `epoll_pwait`, `read`) ödevin kodundan değil, Go çalışma zamanından ve gRPC'den gelir.
