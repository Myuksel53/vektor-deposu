#!/usr/bin/env bash
# Çökme testleri: ödev metnindeki T2, T3 ve T4 senaryolarını otomatik çalıştırır, her biri için GECTI ya da KALDI basar.
#
# Kullanım (repo klasöründe):
#
#   bash scripts/cokme-testi.sh            # T2, T3 ve T4
#   bash scripts/cokme-testi.sh t2         # yalnızca T2
#   bash scripts/cokme-testi.sh t3         # yalnızca T3
#   bash scripts/cokme-testi.sh t4         # yalnızca T4
#   bash scripts/cokme-testi.sh t6         # çok makineli küme (laboratuvar): T1 ve T2
#
# DİKKAT: Her test kümeyi verileriyle birlikte silip (docker compose down -v)
# sahte-embedder ile sıfırdan kurar. Depo türü .env'deki DEPO'dan, yerleşim
# kume.conf'taki YERLESIM'den alınır.
#
# t6 kümeyi kurmaz ve SİLMEZ: koordinatörün çalıştığı makinede, kümeyi
# scripts/kume-makinesi.sh ile kurduktan sonra çalıştırılır. Kümenin boş
# olması gerekir. Script T2'de bir düğümün başka bir makinede elle öldürülmesini
# bekler (docker kill -s KILL dugum-XY). MAKINE_EN_AZ=4 (en az kaç farklı makine).
#
# Ayarlanabilenler: N2=10000 (T2 kayıt sayısı), N3=20000 (T3 kayıt sayısı),
#                   N4=5000 (T4 kayıt sayısı),
#                   KURBAN=3 (T2'de öldürülecek düğüm; T3'te rastgele seçilir)


set -euo pipefail  #bir komut hata verirse dur, sessizce devam etme
cd "$(dirname "$0")/.." # script nereden çalıştırılırsa çalıştırılsın repo klasörüne geçer

N2=${N2:-10000} # N2 verilmediyse 10000 olsun (N2=2000 bash scripts/cokme-testi.sh yazarak küçük sayıyla deneyebiliriz)
N3=${N3:-20000}
N4=${N4:-5000}
KURBAN=${KURBAN:-3}
SORGU_SAYISI=20
CIKTI=$(mktemp -d /tmp/cokme-testi.XXXX) # ara dosyalar için /tmp altında yeni bir klasör açar. Test kalınca içine bakıp nedenini görebiliriz

# ---------------------------------------------------------------- yardımcılar

# gonder: Komutları koordinatöre gönderir, cevapları basar
#   cat: Gelen komutları olduğu gibi aktarır, sonuna QUIT ekler.
#   docker compose exec -T koordinator nc ...: Koordinatörün içinde nc ile 7000 portuna bağlanır.
#   grep -v '^BYE$': Sondaki BYE satırını atar.
gonder() {
    { cat; echo QUIT; } | docker compose exec -T koordinator nc -N 127.0.0.1 7000 | grep -v '^BYE$' || true
}

stats() { echo STATS | gonder; } # STATS gönderir

# cumle: id'den her seferinde aynı cümleyi üretir (testler tekrarlanabilir olsun).
# Çıktı: "id<TAB>metin" satırları.
cumleler() { # ilk son
    awk -v ilk="$1" -v son="$2" 'BEGIN {
        split("Draven Edric Aldo Mira Emmet Selin Toran Lera Kaan Nora Vela Orin", ad, " ")
        split("taş kuleye|eski köprüye|kasaba meydanına|karanlık ormana|nehir kıyısına|dağ köyüne|kale surlarına", yer, "|")
        split("koştu|gizlice girdi|at sürdü|şarkı söyledi|hazineyi taşıdı|ateş yaktı|mektup bıraktı|nöbet tuttu", is, "|")
        for (i = ilk; i <= son; i++)
            printf "%d\tKayıt %d: %s %s %s.\n", i, i, ad[i % 12 + 1], yer[i % 7 + 1], is[i % 8 + 1]
    }'
}

# sabit_sorgular: T2'de çökmeden önce ve sonra sorulan 20 ASK 10 sorgusu. (Hep aynı 20 soruyu üretir)
sabit_sorgular() {
    for j in $(seq 1 "$SORGU_SAYISI"); do
        cumleler "$((j * 37))" "$((j * 37))" | awk -F'\t' '{ print "ASK 10 " $2 }'
    done
}

# ask_sonuclari: "RESULTS 10 5/5" satırındaki "5/5" kısmını atar; çökmeden sonra
# "4/4" olacağı için karşılaştırmaya yalnızca bulunan kayıtlar girer.
ask_sonuclari() { sabit_sorgular | gonder | sed -E 's|^(RESULTS [0-9]+) [0-9]+/[0-9]+$|\1|'; }

# kume_kur: kümeyi sıfırdan kurar ve bütün düğümlerin CANLI olmasını bekler.
kume_kur() {
    echo "  küme sıfırdan kuruluyor (sahte-embedder)..."
    docker compose down -v --remove-orphans >/dev/null 2>&1 || true
    EMBEDDER=sahte-embedder docker compose up -d --build koordinator dugum >/dev/null 2>&1
    hepsi_canli_bekle
}

# hepsi_canli_bekle: bütün düğümler STATS'ta CANLI görünene kadar bekler (en çok 60 sn).
hepsi_canli_bekle() {
    local beklenen
    beklenen=$(docker compose ps -q dugum | wc -l)
    for _ in $(seq 1 60); do
        if [[ $(stats | grep -c ' CANLI ') -eq $beklenen ]]; then
            echo "  $beklenen düğüm CANLI"
            return 0
        fi
        sleep 1
    done
    echo "  HATA: düğümler 60 saniyede CANLI olmadı" >&2
    stats >&2
    return 1
}

# durum_bekle: düğümün STATS'ta istenen duruma (CANLI/OLU) geçmesini bekler.
durum_bekle() { # no durum
    for _ in $(seq 1 30); do
        stats | grep -q "^DUGUM $1 .* $2 " && return 0
        sleep 1
    done
    echo "  HATA: dugum-$1 30 saniyede $2 olmadı" >&2
    return 1
}

# get_dogrula: "id<TAB>metin" dosyasındaki her id'yi GET ile okur ve metni karşılaştırır.
# Okunamayan id'leri $CIKTI/okunamayan.txt dosyasına yazar, sayısını basar.
get_dogrula() { # dosya
    cut -f1 "$1" | sed 's/^/GET /' | gonder >"$CIKTI/get-cevap.txt"
    paste "$1" "$CIKTI/get-cevap.txt" | # paste iki dosyayı yan yana koyar
        awk -F'\t' '$3 != "TEXT " $2 { print $1 }' >"$CIKTI/okunamayan.txt" # awk, satır satır "beklenen metin ile gelen metin aynı mı?" diye bakar, farklı olanların ID'lerini okunamayan.txt'ye yazar.
    wc -l <"$CIKTI/okunamayan.txt"
}

ilk_idler() { head -5 "$1" | tr '\n' ' '; }

sonuc() { # test açıklama kaldı_nedeni
    if [[ -z $3 ]]; then
        echo "$1 ($2): GECTI"
    else
        echo "$1 ($2): KALDI  ($3)"
    fi
} # GECTI ya da KALDI basar

# ---------------------------------------------------------------- T2

t2() {
    echo "T2: $N2 kayıt, dugum-$KURBAN kill -9, sonra bütün GET'ler ve $SORGU_SAYISI ASK"
    kume_kur
    local neden=""

    cumleler 1 "$N2" >"$CIKTI/t2-kayitlar.txt"
    awk -F'\t' '{ print "ADD " $1 " " $2 }' "$CIKTI/t2-kayitlar.txt" | gonder >"$CIKTI/t2-add.txt"
    local ok
    ok=$(grep -c '^OK$' "$CIKTI/t2-add.txt" || true)
    echo "  ADD: $ok / $N2 OK"
    [[ $ok -eq $N2 ]] || neden="$((N2 - ok)) ADD OK almadı"
    sleep 3 # düğümler kayıt sayılarını kalp atışıyla (2 sn'de bir) bildirir
    stats | sed 's/^/  /'

    ask_sonuclari >"$CIKTI/t2-ask-once.txt"
    # ASK hiç çalışmıyorsa "önce boş, sonra boş: aynı" deyip yanlışlıkla GECTI vermeyelim.
    local dolu_ask
    dolu_ask=$(grep -c '^RESULTS 10$' "$CIKTI/t2-ask-once.txt" || true)
    if [[ $dolu_ask -lt $SORGU_SAYISI ]]; then
        echo "  ASK: $SORGU_SAYISI sorgunun yalnızca $dolu_ask tanesi 10 sonuç döndürdü (çökmeden önce)"
        [[ -n $neden ]] || neden="ASK çökmeden önce de sonuç döndürmüyor ($dolu_ask / $SORGU_SAYISI)"
    fi

    echo "  dugum-$KURBAN kill -9"
    docker kill -s KILL "vektor-deposu-dugum-$KURBAN" >/dev/null
    durum_bekle "$KURBAN" OLU #6 saniye ses gelmezse OLU sayarız

    local okunamayan
    okunamayan=$(get_dogrula "$CIKTI/t2-kayitlar.txt")
    echo "  GET: $((N2 - okunamayan)) / $N2 doğru metin"
    if [[ $okunamayan -gt 0 && -z $neden ]]; then
        neden="$okunamayan id okunamadı: $(ilk_idler "$CIKTI/okunamayan.txt")..."
    fi

    ask_sonuclari >"$CIKTI/t2-ask-sonra.txt"
    if ! diff -q "$CIKTI/t2-ask-once.txt" "$CIKTI/t2-ask-sonra.txt" >/dev/null; then
        echo "  ASK: sonuçlar çökmeden öncekiyle AYNI DEĞİL (diff $CIKTI/t2-ask-*.txt)"
        [[ -n $neden ]] || neden="ASK sonuçları değişti"
    else
        echo "  ASK: $SORGU_SAYISI sorgunun sonuçları çökmeden öncekiyle aynı"
    fi

    docker start "vektor-deposu-dugum-$KURBAN" >/dev/null # kümeyi sağlam bırak
    T2_SONUC=$(sonuc T2 "1 düğüm kill -9, $N2 GET + $SORGU_SAYISI ASK" "$neden")
}

# ---------------------------------------------------------------- T3

t3() {
    kume_kur
    local dugum_sayisi kurban
    dugum_sayisi=$(docker compose ps -q dugum | wc -l)
    kurban=$((RANDOM % dugum_sayisi + 1))
    echo "T3: $N3 ADD sürerken dugum-$kurban kill -9, sonra yeniden başlatma"
    local neden=""

    cumleler 1 "$N3" >"$CIKTI/t3-kayitlar.txt"
    awk -F'\t' '{ print "ADD " $1 " " $2 }' "$CIKTI/t3-kayitlar.txt" | gonder >"$CIKTI/t3-add.txt" &
    local yukleyici=$!

    sleep 2
    if ! kill -0 "$yukleyici" 2>/dev/null; then
        neden="ADD yükü düğüm öldürülmeden bitti; N3'ü büyütün"
    fi
    echo "  dugum-$kurban kill -9 (yük sürüyor)"
    docker kill -s KILL "vektor-deposu-dugum-$kurban" >/dev/null
    sleep 3
    echo "  dugum-$kurban yeniden başlatılıyor"
    docker start "vektor-deposu-dugum-$kurban" >/dev/null
    wait "$yukleyici"

    # Her ADD tek satır cevap verir: n. cevap n. kaydındır.
    paste "$CIKTI/t3-kayitlar.txt" "$CIKTI/t3-add.txt" |
        awk -F'\t' '$3 == "OK" { print $1 "\t" $2 }' >"$CIKTI/t3-ok.txt"
    local ok
    ok=$(wc -l <"$CIKTI/t3-ok.txt")
    echo "  ADD: $ok / $N3 OK aldı (kalanı düğüm ölüyken reddedildi)"

    if ! durum_bekle "$kurban" CANLI; then
        [[ -n $neden ]] || neden="dugum-$kurban yeniden başlatılınca kümeye dönmedi"
    fi
    if docker logs "vektor-deposu-dugum-$kurban" 2>&1 | grep -q -E '^panic|fatal error'; then
        echo "  dugum-$kurban günlüğünde panic var: docker logs vektor-deposu-dugum-$kurban"
        [[ -n $neden ]] || neden="dugum-$kurban kurtarmada çöktü"
    fi

    local okunamayan
    okunamayan=$(get_dogrula "$CIKTI/t3-ok.txt")
    echo "  GET: OK almış $ok id'nin $((ok - okunamayan)) tanesi okunabildi"
    if [[ $okunamayan -gt 0 && -z $neden ]]; then
        neden="OK almış $okunamayan id okunamadı: $(ilk_idler "$CIKTI/okunamayan.txt")..."
    fi
    T3_SONUC=$(sonuc T3 "yük altında kill -9 ve yeniden başlatma" "$neden")
}

# ---------------------------------------------------------------- T4
# Koordinatör bayıltılır. Ayılınca katalog.log'dan her kaydın yerini
# hatırlamalı ve yeni kayıtları kaldığı yerden almalıdır.

t4() {
    echo "T4: $N4 kayıt, koordinatör kill -9 ve yeniden başlatma, sonra GET'ler ve yeni ADD'ler"
    kume_kur
    local neden=""

    # 1. Kayıtları ekle
    cumleler 1 "$N4" >"$CIKTI/t4-kayitlar.txt"
    awk -F'\t' '{ print "ADD " $1 " " $2 }' "$CIKTI/t4-kayitlar.txt" | gonder >"$CIKTI/t4-add.txt"
    local ok
    ok=$(grep -c '^OK$' "$CIKTI/t4-add.txt" || true)
    echo "  ADD: $ok / $N4 OK"
    [[ $ok -eq $N4 ]] || neden="$((N4 - ok)) ADD OK almadı"

    # 2. Koordinatörü öldür ve yeniden başlat
    echo "  koordinatör kill -9"
    docker kill -s KILL vektor-deposu-koordinator-1 >/dev/null
    echo "  koordinatör yeniden başlatılıyor"
    docker start vektor-deposu-koordinator-1 >/dev/null
    if ! hepsi_canli_bekle; then
        [[ -n $neden ]] || neden="koordinatör yeniden başlayınca düğümler kümeye dönmedi"
    fi

    # 3. Koordinatör kayıt sayısını hatırlıyor mu?
    local toplam
    toplam=$(stats | awk '$1 == "TOPLAM" { print $2 }')
    echo "  STATS: TOPLAM ${toplam:-?} (beklenen $N4)"
    if [[ ${toplam:-0} -ne $N4 && -z $neden ]]; then
        neden="koordinatör yeniden başlayınca TOPLAM ${toplam:-?} oldu, $N4 olmalıydı"
    fi

    # 4. Eski kayıtların hepsi okunabiliyor mu?
    local okunamayan
    okunamayan=$(get_dogrula "$CIKTI/t4-kayitlar.txt")
    echo "  GET: $((N4 - okunamayan)) / $N4 doğru metin"
    if [[ $okunamayan -gt 0 && -z $neden ]]; then
        neden="$okunamayan id okunamadı: $(ilk_idler "$CIKTI/okunamayan.txt")..."
    fi

    # 5. Yeni ADD'ler devam ediyor mu? Eski bir id ikinci kez eklenmemeli (ERROR VAR).
    cumleler "$((N4 + 1))" "$((N4 + 100))" >"$CIKTI/t4-yeni.txt"
    local yeni_ok
    yeni_ok=$(awk -F'\t' '{ print "ADD " $1 " " $2 }' "$CIKTI/t4-yeni.txt" | gonder | grep -c '^OK$' || true)
    echo "  yeni ADD: $yeni_ok / 100 OK"
    [[ $yeni_ok -eq 100 || -n $neden ]] || neden="yeniden başlatmadan sonra $((100 - yeni_ok)) yeni ADD OK almadı"

    local tekrar
    tekrar=$(cumleler 1 1 | awk -F'\t' '{ print "ADD " $1 " " $2 }' | gonder)
    echo "  eski id 1 tekrar eklenince: $tekrar (beklenen ERROR VAR)"
    [[ $tekrar == "ERROR VAR" || -n $neden ]] || neden="id 1 ikinci kez eklenebildi (katalog unutulmuş)"

    T4_SONUC=$(sonuc T4 "koordinatör kill -9 ve yeniden başlatma, $N4 GET + yeni ADD" "$neden")
}

# ---------------------------------------------------------------- T6
# Laboratuvar: düğümler farklı makinelerde. Küme kurulmaz, silinmez; bu
# makinedeki koordinatör kullanılır. Önce T1 (ADD ve dağılım), sonra T2:
# kurban düğüm başka bir makinede elle öldürülür, script bunu STATS'tan anlar.

t6() {
    local makine_en_az=${MAKINE_EN_AZ:-4}
    echo "T6: çok makineli küme, T1 ($N2 ADD ve dağılım) ve T2 (1 düğüm kill -9, GET + ASK)"

    # 0. Küme hazır mı? Kurmayız, yalnızca kontrol ederiz.
    if ! docker compose ps --status running -q koordinator 2>/dev/null | grep -q .; then
        echo "  HATA: bu makinede koordinatör çalışmıyor." >&2
        echo "        Önce: EMBEDDER=sahte-embedder bash scripts/kume-makinesi.sh koordinator <dil-modeli-IP|yok>" >&2
        exit 2
    fi
    stats >"$CIKTI/t6-stats-bas.txt"
    sed 's/^/  /' "$CIKTI/t6-stats-bas.txt"
    local canli toplam makine
    canli=$(grep -c ' CANLI ' "$CIKTI/t6-stats-bas.txt" || true)
    toplam=$(awk '$1 == "TOPLAM" { print $2 }' "$CIKTI/t6-stats-bas.txt")
    makine=$(awk '$1 == "DUGUM" && $4 == "CANLI" { sub(/:[0-9]+$/, "", $3); print $3 }' "$CIKTI/t6-stats-bas.txt" | sort -u | wc -l)
    if [[ $canli -lt 2 ]]; then
        echo "  HATA: en az 2 CANLI düğüm gerekir ($canli var)" >&2; exit 2
    fi
    if [[ ${toplam:-0} -ne 0 ]]; then
        echo "  HATA: küme boş değil (TOPLAM $toplam). Her makinede önce:" >&2
        echo "        bash scripts/kume-makinesi.sh durdur && docker compose down -v" >&2
        exit 2
    fi
    if awk '$1 == "DUGUM" && $3 ~ /^127\./ { bulundu = 1 } END { exit !bulundu }' "$CIKTI/t6-stats-bas.txt"; then
        echo "  UYARI: 127.0.0.1 ile katılmış düğüm var; koordinatör ona ulaşamaz. O düğümü yeniden başlatın." >&2
    fi
    echo "  $canli düğüm CANLI, $makine farklı makinede"

    # 1. T1: kayıtları ekle, dağılıma bak
    local neden1="" neden2=""
    [[ $makine -ge $makine_en_az ]] || neden1="düğümler $makine makinede, en az $makine_en_az olmalı"
    cumleler 1 "$N2" >"$CIKTI/t6-kayitlar.txt"
    awk -F'\t' '{ print "ADD " $1 " " $2 }' "$CIKTI/t6-kayitlar.txt" | gonder >"$CIKTI/t6-add.txt"
    local ok
    ok=$(grep -c '^OK$' "$CIKTI/t6-add.txt" || true)
    echo "  ADD: $ok / $N2 OK"
    [[ $ok -eq $N2 || -n $neden1 ]] || neden1="$((N2 - ok)) ADD OK almadı"
    sleep 3 # düğümler kayıt sayılarını kalp atışıyla (2 sn'de bir) bildirir
    stats >"$CIKTI/t6-stats-t1.txt"

    # Dağılım: ortalama = N × KOPYA / düğüm sayısı, her düğüm ortalamanın ±%20'sinde olmalı
    local kopya disari
    kopya=$(sed -n 's/^KOPYA=//p' kume.conf | tail -1)
    kopya=${kopya:-2}
    echo "  Dağılım (ortalama $N2 × $kopya / $canli, izin verilen ±%20):"
    awk -v n="$N2" -v r="$kopya" -v d="$canli" '
        $1 == "DUGUM" && $4 == "CANLI" {
            ort = n * r / d; s = ($5 - ort) / ort * 100
            printf "    dugum-%-5s %-21s %6d kayıt  %+6.1f%%%s\n", $2, $3, $5, s, (s < -20 || s > 20) ? "  ARALIK DIŞI" : ""
        }' "$CIKTI/t6-stats-t1.txt"
    disari=$(awk -v n="$N2" -v r="$kopya" -v d="$canli" '
        $1 == "DUGUM" && $4 == "CANLI" { ort = n * r / d; s = ($5 - ort) / ort * 100; if (s < -20 || s > 20) x++ }
        END { print x + 0 }' "$CIKTI/t6-stats-t1.txt")
    [[ $disari -eq 0 || -n $neden1 ]] || neden1="$disari düğüm ±%20 aralığının dışında"
    T1_SONUC=$(sonuc "T6/T1" "$canli düğüm, $makine makine, $N2 ADD ve dağılım" "$neden1")

    # 2. T2: çökmeden önce ASK
    ask_sonuclari >"$CIKTI/t6-ask-once.txt"
    local dolu_ask
    dolu_ask=$(grep -c '^RESULTS 10$' "$CIKTI/t6-ask-once.txt" || true)
    if [[ $dolu_ask -lt $SORGU_SAYISI ]]; then
        echo "  ASK: $SORGU_SAYISI sorgunun yalnızca $dolu_ask tanesi 10 sonuç döndürdü (çökmeden önce)"
        neden2="ASK çökmeden önce de sonuç döndürmüyor ($dolu_ask / $SORGU_SAYISI)"
    fi

    # 3. Kurban başka bir makinede elle öldürülür; biz OLU olmasını bekleriz
    local olu_once
    olu_once=$(stats | grep -c ' OLU ' || true)
    echo
    echo "  >>> Şimdi BAŞKA bir makinede bir düğümü öldürün:  docker kill -s KILL dugum-<ad>"
    echo "  >>> Canlı düğümler: $(awk '$1 == "DUGUM" && $4 == "CANLI" { printf "dugum-%s ", $2 }' "$CIKTI/t6-stats-t1.txt")"
    echo "  >>> Script düğümün OLU olmasını bekliyor (en çok 5 dakika)..."
    local kurban=""
    for _ in $(seq 1 300); do
        if [[ $(stats | tee "$CIKTI/t6-stats-son.txt" | grep -c ' OLU ' || true) -gt $olu_once ]]; then
            kurban=$(awk '$1 == "DUGUM" && $4 == "OLU" { print $2 }' "$CIKTI/t6-stats-son.txt" | tail -1)
            break
        fi
        sleep 1
    done
    if [[ -z $kurban ]]; then
        echo "  HATA: 5 dakikada hiçbir düğüm OLU olmadı" >&2
        T2_SONUC=$(sonuc "T6/T2" "1 düğüm kill -9" "hiçbir düğüm öldürülmedi")
        return
    fi
    echo "  dugum-$kurban OLU"

    # 4. Bütün GET'ler ve aynı ASK'lar
    local okunamayan
    okunamayan=$(get_dogrula "$CIKTI/t6-kayitlar.txt")
    echo "  GET: $((N2 - okunamayan)) / $N2 doğru metin"
    if [[ $okunamayan -gt 0 && -z $neden2 ]]; then
        neden2="$okunamayan id okunamadı: $(ilk_idler "$CIKTI/okunamayan.txt")..."
    fi
    ask_sonuclari >"$CIKTI/t6-ask-sonra.txt"
    if ! diff -q "$CIKTI/t6-ask-once.txt" "$CIKTI/t6-ask-sonra.txt" >/dev/null; then
        echo "  ASK: sonuçlar çökmeden öncekiyle AYNI DEĞİL (diff $CIKTI/t6-ask-*.txt)"
        [[ -n $neden2 ]] || neden2="ASK sonuçları değişti"
    else
        echo "  ASK: $SORGU_SAYISI sorgunun sonuçları çökmeden öncekiyle aynı"
    fi
    T2_SONUC=$(sonuc "T6/T2" "dugum-$kurban kill -9, $N2 GET + $SORGU_SAYISI ASK" "$neden2")
}

# ---------------------------------------------------------------- ana akış

T1_SONUC="" T2_SONUC="" T3_SONUC="" T4_SONUC=""
case ${1:-hepsi} in
t2) t2 ;;
t3) t3 ;;
t4) t4 ;;
t6) t6 ;;
hepsi) t2; echo; t3; echo; t4 ;;
*) echo "kullanım: bash scripts/cokme-testi.sh [t2|t3|t4|t6|hepsi]" >&2; exit 2 ;;
esac

echo
echo "================ SONUÇ ================"
[[ -z $T1_SONUC ]] || echo "$T1_SONUC"
[[ -z $T2_SONUC ]] || echo "$T2_SONUC"
[[ -z $T3_SONUC ]] || echo "$T3_SONUC"
[[ -z $T4_SONUC ]] || echo "$T4_SONUC"
echo "Ara dosyalar: $CIKTI"
grep -q KALDI <<<"$T1_SONUC$T2_SONUC$T3_SONUC$T4_SONUC" && exit 1 || exit 0
