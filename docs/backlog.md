# Backlog Pra-Launch — Syarat yang Belum Dibangun (Eksplisit)

Dokumen ini adalah daftar utang keamanan/produk yang **disadari dan
dijadwalkan**, dirangkum dari tindak lanjut QA fondasi
(`qa-foundation-report.md`, QA-02) dan syarat `architecture/security-review-v2.md`
+ Lampiran A PRD-v2. Item di sini **menghalangi launch** sampai selesai &
terverifikasi — bukan catatan pinggiran.

## 0. Selesai sprint Duitku (2026-12-07)

- **OBS-01 — RLS `account_tokens`, `login_counters`, `audit_chain_head`** —
  SELESAI (migrasi 00005). Dibuktikan flow test pembayaran (server palsu
  Duitku): api baca token & kepala rantai; worker tidak baca token; worker
  baca kepala rantai & order lintas tenant.
- **OBS-02 — Kegagalan `RevokeExcessSessions` tidak boleh diam-diam** —
  SELESAI dengan pilihan **fail-closed + retry singkat**: pembuatan sesi +
  penegakan batas maks 5 sesi dalam satu transaksi, maks 3 percobaan;
  kegagalan total → login/register mengembalikan 500 tanpa cookie. Test
  `internal/auth/session_failclosed_test.go` PASS (DB mati → gagal cepat,
  tanpa sesi terbit).
- **Sprint Order & Pembayaran Duitku (PRD-v2 §5.3)** — SELESAI, terverifikasi
  tanpa kredensial asli: unit test signature Duitku + flow test end-to-end
  `internal/httpapi/payments_flow_test.go` PASS (callback valid/duplikat/
  race 10× paralel, signature & nominal salah, re-query gagal/sukses/
  pending, rekonsiliasi, late success, RLS OBS-01). Suite penuh PASS
  (`go test ./...`), `go vet` bersih, migrasi 00005 juga diterapkan ke DB
  smoke `saas_undangan` (v5) dan server live terverifikasi (`/healthz`,
  `/readyz`, `/v1/packages` = 3 paket seed).

## 0c. Selesai sprint Panel Admin + 2FA TOTP (2026-12-08)

- **Panel Admin minimal (PRD-v2 §5.2)** — SELESAI, terverifikasi flow test
  `internal/httpapi/admin_flow_test.go` PASS + suite penuh PASS; migrasi
  00013 diterapkan ke DB dev `saas_undangan` (v13), reversibilitas
  down-to-12 → up-13 terverifikasi. Endpoint: daftar/detail user, buka
  suspensi WA, daftar audit log, statistik platform — semua lewat pool
  sistem (saas_worker) + gate peran (baca: admin/support; mutasi: admin
  saja) + 2FA. **Refund / aktivasi manual empat mata** — pengaju tidak
  boleh menyetujui sendiri (403), pengajuan ganda pending ditolak index
  unik, eksekusi atomik dalam transaksi yang sama dengan penanda executed;
  refund menangguhkan undangan terbit; aktivasi manual untuk late success
  (order expired + pembayaran sukses → fulfilled + undangan dibuat).
- **2FA TOTP admin/support (B-1)** — SELESAI: secret terenkripsi
  AES-256-GCM (kunci `ADMIN_TOTP_KEY`, fail-closed), setup + verify-setup
  (10 kode pemulihan sekali pakai ter-hash), verify langkah kedua login,
  disable dengan re-auth password (mencabut sesi lain + menghapus penanda
  2FA sesi ini), sesi admin 8 jam (vs customer 30 hari). Kegagalan
  verifikasi memakai penghitung login per akun (lockout progresif).
- **Kesiapan staging** — SELESAI (dokumen saja, belum deploy):
  `infra/systemd/` (saas-api, saas-worker, saas-backup + timer),
  `infra/caddy/Caddyfile`, `infra/scripts/backup-postgres.sh`,
  `docs/deployment.md` (deploy dari nol + daftar input owner).

## 0d. Batch penutup Split Invitation (2026-12-08)

- **Data teks inti PER VARIAN (migrasi 00018)** — SELESAI: kolom
  `invitation_variants.data_override` (JSONB) menyimpan timpaan subset
  teks `invitation_data` — `brideName`, `brideFullName`, `brideParents`,
  `groomName`, `groomFullName`, `groomParents`, `quote`, `quoteSource`,
  `closingText`, dan `en.{quote,closingText}`. Endpoint owner
  `GET/PUT /v1/invitations/{id}/variants/{variantId}/data`; snapshot
  varian = basis + timpaan (digabung lalu divalidasi penuh dengan skema
  yang sama); pratinjau, publish, penyajian publik HTML, dan data publik
  per tamu (`/v1/public/{slug}?t=`) semuanya memakai hasil gabungan itu.
  Operasi varian TIDAK PERNAH menulis `invitation_data` basis; varian
  tanpa timpaan memakai data basis apa adanya. **Batasan yang disengaja:**
  field struktural (`events`, `accounts`, `themeSlug`, `motionPreset`,
  `musicUrl`) tidak bisa ditimpa per varian — fakta acara & tampilan
  tetap satu untuk semua segmen; yang dibedakan per segmen adalah teks
  sapaan/cover/mempelai/penutup, sesuai kebutuhan segmentasi yang umum.
- **Impor CSV kolom `varian`** — SELESAI: kolom opsional berisi KUNCI
  varian; baris dengan kunci tak dikenal dilaporkan gagal per baris
  (tamu tidak dibuat, baris lain tetap masuk); templat CSV dashboard
  memuat kolom itu sebagai opsional.
- **OG image PER VARIAN** — SELESAI: publish merender OG dari snapshot
  varian ke `invitations/{id}/v{versi}-{key}-og.png` (+ snapshot JSON
  varian berversi di storage); HTML varian menunjuk
  `/i/{slug}/og.png?v={key}`; penyaji publik melayaninya dengan fallback
  render dari snapshot JSON versi yang sama, lalu OG basis.
- **Rollback versi yang memulihkan section + data varian — BATASAN YANG
  DISENGAJA, TIDAK dikerjakan.** Alasan: `invitation_versions` hanya
  menyimpan snapshot JSON BASIS; section varian
  (`invitation_variant_sections`) dan timpaan data varian
  (`data_override`) adalah keadaan draft terkini tanpa riwayat versi,
  jadi keadaan varian "pada versi N" tidak pernah tercatat dan tidak
  bisa dipulihkan dengan benar. Memaksakan pemulihan dari artefak
  storage berversi (HTML/JSON/OG varian per versi memang disimpan)
  hanya memulihkan HASIL RENDER, bukan keadaan draft yang bisa diedit —
  mencampurnya dengan pemulihan basis berisiko mengacak model
  versioning yang sudah terverifikasi QA. Perilaku saat ini (dinilai
  aman & jujur): rollback memulihkan data + section BASIS ke versi yang
  dipilih lalu publish ulang; varian dirender dari keadaan terkininya
  pada publish itu. Implementasi yang aman di masa depan membutuhkan
  skema versioning per varian (snapshot varian dicatat per versi di DB
  + pemulihan transaksional bersama basis) — pekerjaan skema tersendiri,
  bukan tambalan.
- **Isolasi test `TestBlastQRFlowEndToEnd`** — DIPERBAIKI: semua nomor
  telepon tamu kini unik per run (state `wa_opt_outs` global tidak lagi
  bocor antar run); test lulus dua kali berturut-turut di DB yang sama
  tanpa melemahkan asersi apa pun.

## 0b. Selesai sprint WA Blast + QR Check-in (2026-12-07)

- **WA Blast backend (PRD-v2 §5.8)** — SELESAI, terverifikasi tanpa
  provider nyata: 4 kategori template × ID/EN, kuota paket ditegakkan
  atomik (25/100/200; dua blast bersamaan tidak bisa sama-sama melewati
  batas — dibuktikan flow test), antrean River per pesan (payload job
  hanya ID), circuit breaker harian per tenant + global, STOP/opt-out
  dihormati (pembuatan + pengiriman), suspensi otomatis tenant (≥5 gagal
  dan tingkat gagal >50% — finalisasi + suspensi satu transaksi).
  Flow test `internal/httpapi/blast_flow_test.go` PASS; suite penuh PASS;
  migrasi 00012 diterapkan ke DB dev `saas_undangan` (v12); smoke binary
  asli (`/healthz`, `/readyz`, `/v1/packages`, endpoint blast/check-in
  401 tanpa sesi).
- **QR check-in dasar (PRD-v2 §5.7)** — SELESAI: token QR terpisah per
  tamu (≥128-bit, hash SHA-256, regenerate mencabut token lama), check-in
  idempoten lewat sesi owner (pindaian kedua mengembalikan waktu pertama),
  gate fitur paket (T1 ditolak 403), IDOR 404 seragam, daftar kehadiran +
  hitungan. Keputusan auth saat itu: **sesi owner saja** — PIN acara
  khusus usher gelombang 2 (selesai 2026-12-20, lihat §0g).
- **Yang masih menunggu provider nyata (lihat
  `docs/wa-blast-activation.md`):** pilihan BSP (riset Raka), persetujuan
  4 template Meta, implementasi `wa.Provider` BSP, webhook inbound STOP.
  Panel admin untuk membuka suspensi **SELESAI sprint Admin 2026-12-08**
  (`POST /v1/admin/users/{id}/wa-unsuspend`). Tautan pesan saat ini URL
  publik undangan (bukan personal bertoken) — batasan yang didokumentasikan.

## 0e. Selesai Turnstile OTP + register + circuit breaker OTP (2026-12-17)

- **Turnstile B-2 (OTP + register)** — SELESAI, terverifikasi test
  siteverify palsu (`internal/turnstile`) + flow test ujung-ke-ujung
  (`internal/httpapi/turnstile_flow_test.go`): tanpa token sah OTP
  tidak terkirim & akun tidak dibuat (403), action/hostname salah
  ditolak, siteverify 500/timeout fail-closed (503), secret tidak
  bocor ke respons. Keputusan "selalu di OTP request" dicatat di
  baris B-2. Config: `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET_KEY`
  wajib berpasangan; production menolak kosong/setengah/kunci uji
  Cloudflare; development boleh kosong = nonaktif eksplisit
  (peringatan log). Hostname yang diharapkan dari
  `TURNSTILE_HOSTNAMES` atau host `PUBLIC_BASE_URL`/
  `MAIL_LINK_BASE_URL` — tidak pernah dari client. Dashboard: widget
  di form register + halaman OTP baru `/masuk-otp` (sebelumnya
  dashboard tidak punya UI OTP sama sekali), site key build-time
  `VITE_TURNSTILE_SITE_KEY`, widget di-reset setelah submit/gagal.
  Dashboard tidak punya CSP (Caddy hanya nosniff/referrer) sehingga
  tidak ada pelonggaran CSP yang dibutuhkan di sana.
- **Circuit breaker biaya OTP global** — SELESAI: maks kode OTP per
  24 jam semua nomor (`OTP_DAILY_GLOBAL_CAP`, default 1000),
  ditegakkan atomik-ish di query penerbitan
  (`CreateOTPCodeIfUnderGlobalCap`, indeks migrasi 00022); cap
  tercapai = 429 tanpa kode diterbitkan/dikirim + audit
  `auth.otp.global_cap`.
- **Sisa B-2 yang disengaja (saat itu):** Turnstile RSVP/ucapan
  publik — ditutup 2026-12-19, lihat §0f.

## 0f. Selesai Turnstile RSVP + ucapan publik — B-2 tuntas (2026-12-19)

- **Turnstile POST RSVP + ucapan publik** — SELESAI, terverifikasi
  flow test siteverify palsu
  (`internal/httpapi/public_turnstile_flow_test.go`): token sah lolos
  RSVP+ucapan dan tercatat, tanpa token/action salah/hostname salah
  403 dan tidak tercatat, siteverify 500/timeout fail-closed 503,
  mode nonaktif eksplisit (dev) tetap jalan tanpa token, secret tidak
  bocor ke respons mana pun. Action terpisah `public_rsvp` /
  `public_wish`; verifikasi server fail-closed persis pola
  OTP/register.
- **Desain iframe origin platform:** widget TIDAK dirender di hostname
  tamu. Halaman widget disajikan server dari origin platform
  (turunan `PUBLIC_BASE_URL`, `GET /v1/public/turnstile-widget`) dan
  disisipkan snapshot sebagai iframe; token dikirim via postMessage
  dan snapshot memvalidasi `event.origin` == origin platform dari
  konfigurasi server. Satu hostname terdaftar di widget Cloudflare
  (`app.<domain>`) melayani subdomain tenant DAN custom domain masa
  depan, karena hostname yang dicek Turnstile adalah hostname dokumen
  tempat widget dirender; hostname siteverify token publik selalu
  host platform yang sudah ada di allowlist verifier. Config menolak
  start bila Turnstile aktif tapi `PUBLIC_BASE_URL` kosong/tidak
  valid, host-nya di luar `TURNSTILE_HOSTNAMES`, atau bukan https di
  production.
- **Site key tidak dibakar ke snapshot:** skrip snapshot mengambil
  konfigurasi dinamis same-origin
  (`GET /v1/public/turnstile-config`: enabled + origin platform + URL
  widget absolut per action) lalu menyisipkan iframe. Rotasi kunci
  tidak mewajibkan publish ulang. Token sekali pakai; widget di-reset
  setelah setiap percobaan submit. Tombol submit menunggu token bila
  gerbang aktif; pesan gagal dwibahasa ID/EN; wadah widget responsif
  (iframe maks lebar form, tidak overflow layar sempit). Preview
  editor (srcdoc) melewati widget agar tidak terblokir — hanya UI
  preview, POST nyata tetap diverifikasi server. Bila konfigurasi
  gagal diambil di halaman publik nyata, submit ditahan dengan pesan
  coba lagi (bukan POST tokenless yang pasti 403); klien tidak bisa
  membedakan server nonaktif-dengan-konfigurasi-rusak dari server
  mewajibkan token, jadi yang aman adalah menahan.
- **CSP:** halaman widget ber-CSP ketat sendiri (script/frame/connect/
  img hanya `challenges.cloudflare.com` + inline seperlunya) dengan
  `frame-ancestors 'self' https:` (+ http localhost dev) dan tanpa
  X-Frame-Options, agar undangan custom domain bisa embed.
  Trade-off jujur: situs lain pun bisa embed dan memanen token, tapi
  tiap token tetap harus dipecahkan Turnstile dan sekali pakai —
  gesekan anti-bot massal, bukan bukti kemanusiaan; limiter
  per-(undangan, IP) tetap berlaku. CSP `/i/*` frame-src kini
  `'self'` + origin platform dinamis dari konfigurasi + youtube-
  nocookie (origin kosong/dev = `'self'` + youtube); audit CSP di
  `middleware.go` dan uji silang snapshot di `csp_flow_test.go`
  diperbarui termasuk iframe widget yang disisipkan JS.
- **Snapshot lama pra-fitur:** POST tanpa token dan DITOLAK bila
  Turnstile aktif. Diterima: produk belum launch publik, belum ada
  undangan pelanggan nyata; undangan lama cukup publish ulang. Tidak
  ada jalur bypass tokenless per-undangan (bisa dilewati penyerang).
- **Klaim gift-registry menyusul (2026-12-20):** sisa jujur di luar
  scope §0f itu ditutup — `POST /v1/public/{slug}/gift-registry/
  {itemID}/claim` kini ber-Turnstile action `public_gift_claim`
  (fail-closed 403/503 persis RSVP/ucapan, widget iframe origin
  platform yang sama di section hadiah, tombol klaim menunggu token,
  reset setelah submit) di belakang limiter per-(undangan, IP)
  10/menit yang sama. Snapshot lama pra-fitur POST klaim tanpa token
  dan ditolak bila Turnstile aktif — sama seperti RSVP/ucapan, cukup
  publish ulang sekali. Terbukti flow test siteverify palsu yang
  sama: tanpa token/action salah/hostname salah 403 dan barang tidak
  tertandai, token sah 200, klaim ganda token sah tetap 409,
  siteverify 500/timeout 503 tidak tercatat, mode nonaktif dev tetap
  jalan tanpa token. Dengan ini tidak ada lagi POST publik tanpa
  autentikasi yang hanya ber-limiter.

## 0g. Selesai PIN usher QR check-in (2026-12-20)

- **PIN usher (gelombang 2, migrasi 00023)** — SELESAI: owner membuat/
  mengganti/menonaktifkan PIN acara per undangan dari panel Check-in
  (gate paket `qr_checkin` sama seperti token QR); usher/panitia masuk
  di halaman publik `/usher?slug=<slug>` dengan slug + PIN, tanpa akun
  owner. Keputusan desain:
  - PIN dibuat server, 8 karakter dari alfabet 31 simbol tanpa karakter
    ambigu (0/O/1/I/L), tampil sekali sebagai `XXXX-XXXX`, tersimpan
    hanya hash argon2id. PIN numerik 6 digit ditolak (ruang 1e6 terlalu
    kecil untuk slug publik); 31^8 ≈ 8,5e11 dipasangkan lockout DB
    5 gagal → kunci 15 menit per undangan (akurat lintas IP/proses,
    sukses mereset penghitung) + limiter IP kelas auth di
    `POST /v1/usher/login`.
  - Sesi usher opaque 256-bit (Bearer, SHA-256 di DB) umur 12 jam,
    terikat `pin_version`: ganti/nonaktifkan PIN menggugurkan semua
    sesi lama seketika. Endpoint usher tidak menerima ID undangan —
    undangan diturunkan dari sesi, IDOR lintas undangan mustahil
    struktural; token usher ditolak di semua endpoint owner dan cookie
    owner tidak membuka endpoint usher.
  - Check-in/daftar kehadiran usher bermuara ke jalur tenant owner yang
    sama setelah sesi tervalidasi; tabel `guests` tidak diberi policy
    worker baru, RLS tidak dilonggarkan. Kegagalan login seragam 401
    (slug tidak ada/PIN belum dibuat/salah/terkunci/paket/suspended)
    dengan verifikasi argon2id dummy anti-oracle timing.
  - Terbukti flow test `internal/httpapi/usher_flow_test.go` (DB scratch
    `saas_undangan_usher`): buat PIN → login → check-in idempoten →
    isolasi QR undangan lain 404 → ganti PIN membunuh sesi+PIN lama →
    lockout 5 gagal + reset setelah sukses + ganti PIN membuka kunci →
    nonaktifkan membunuh sesi+login → gate T1 403 → limiter IP 429;
    migrasi down-to-22 → up-23 bersih; unit PIN/Bearer; suite Go penuh
    + `go vet`; dashboard `npm run check` 0 error + `npm run build`.
  - Sisa jujur: lockout per-undangan bisa dipakai penyerang untuk
    mengunci login usher sah 15 menit (mitigasi: owner ganti PIN,
    lockout langsung reset; status owner menampilkan `locked_until`);
    belum ada pemindai kamera QR di halaman usher (tempel token/tautan
    seperti panel owner — pemindai barcode fisik tetap bekerja sebagai
    keyboard); aplikasi Usher native tetap gelombang berikutnya.

## 1. Gerbang pra-launch (WAJIB sebelum customer pertama)

| # | Item | Sumber | Catatan |
|---|------|--------|---------|
| B-1 | **2FA TOTP wajib untuk peran `admin` & `support`** + sesi admin jauh lebih pendek dari sesi customer | PRD-v2 §5.2 & Lampiran A (syarat v1 #6); QA-02 | **SELESAI sprint Admin 2026-12-08** (lihat §0c): enrol/verify/disable TOTP, kode pemulihan sekali pakai ter-hash, audit enrol/verify/gagal, sesi admin 8 jam, route admin menolak tanpa 2FA. |
| B-2 | **Turnstile (atau CAPTCHA setara) sebelum OTP pertama** dari perangkat/IP baru + circuit breaker biaya OTP global | security-review-v2 syarat baru #12 & syarat v1 #5; QA-02 | **SELESAI PENUH (OTP + register 2026-12-17 §0e; RSVP + ucapan publik 2026-12-19 §0f)** — keputusan: Turnstile **selalu** pada setiap OTP request (action `otp_request`), bukan hanya OTP pertama dari perangkat/IP baru (lebih kuat; tanpa pelacakan perangkat yang rapuh), + register (action `register`). Verifikasi server-side lengkap (secret, `success`, hostname dari konfigurasi, action; token sekali pakai; fail-closed 403/503), wajib di production (config menolak start tanpa kunci/kunci uji), circuit breaker biaya OTP global terpasang (`OTP_DAILY_GLOBAL_CAP`, default 1000/24 jam). **SELESAI PENUH 2026-12-19 (lihat §0f):** Turnstile pada POST RSVP + ucapan publik terpasang (action `public_rsvp`/`public_wish`, fail-closed 403/503) dengan desain iframe origin platform — widget dirender di halaman yang disajikan server dari origin `PUBLIC_BASE_URL` dan disisipkan snapshot sebagai iframe + postMessage tervalidasi origin, sehingga hostname tamu/custom domain tidak perlu dienumerasi ke widget Cloudflare; site key tidak dibakar ke snapshot (konfigurasi dinamis same-origin), rotasi kunci tanpa publish ulang. Snapshot lama pra-fitur POST tokenless dan ditolak bila Turnstile aktif (diterima: belum launch publik, cukup publish ulang; tanpa bypass tokenless). Klaim gift-registry menyusul ber-Turnstile 2026-12-20 (action `public_gift_claim`) — lihat §0f. |
| B-3 | **Provider WA nyata** menggantikan stub | PRD-v2 §5.2 | **SELESAI di kode (2026-12-16):** `WA_PROVIDER=meta` = WhatsApp Cloud API resmi Meta langsung (tanpa BSP perantara) — OTP template AUTHENTICATION copy-code, blast template berparameter, token hanya di header Authorization, config fail-closed bila `WA_META_*` tidak lengkap. Tersisa aktivasi owner: WhatsApp Business Account + nomor, persetujuan template Meta, webhook inbound STOP (lihat `docs/wa-blast-activation.md`). Kode OTP tidak pernah dicatat (pola QA-07). |
| B-4 | **Provider email nyata** menggantikan stub log | QA-02 | **SELESAI di kode (2026-12-15):** `MAIL_PROVIDER=smtp` = SMTP generik (STARTTLS/TLS terverifikasi sertifikat, AUTH hanya setelah TLS, anti header-injection, tautan verifikasi/reset ke origin dashboard); config fail-closed bila SMTP tidak lengkap / `SMTP_TLS=none` di production. Tersisa aktivasi owner: kredensial SMTP provider pilihan. Token tetap hanya ter-hash di server. |

## 2. Gerbang CI (WAJIB ada sebelum sprint fitur tenant meluas)

| # | Item | Sumber | Catatan |
|---|------|--------|---------|
| C-1 | **Snapshot skema OpenAPI sebagai gerbang CI** | security-review-v2 §1.1 & syarat baru #6 | **SELESAI 2026-12-21:** spec tergenerate huma dibekukan di `docs/openapi.json` (ternormalisasi deterministik: kunci terurut, angka apa adanya); `TestOpenAPISnapshotMatchesGolden` gagal bila spec berubah tanpa snapshot diperbarui — drift kontrak selalu tampil sebagai diff yang disadari di review. Regenerasi sadar satu perintah dari root repo: `make openapi`, lalu commit diff-nya. Handler snapshot dirakit tanpa DB tetapi dengan layanan Blast terdaftar persis proses API production, agar operasi blast tidak hilang senyap dari kontrak. |
| C-2 | **Uji IDOR/isolasi tenant sebagai gerbang CI** | security-review-v2 syarat v1 #2 (tetap berlaku) | **SELESAI 2026-12-21:** `internal/httpapi/idor_gate_test.go` dua lapis. (1) `TestIDORGateCoverage` (tanpa DB) menginventarisasi semua operasi dari spec OpenAPI: operasi berparameter path `{…}` atau body berproperti `*_id`/`*_ids` WAJIB berkasus lintas-tenant — endpoint baru tanpa kasus = CI merah menyebut operationId-nya (allowlist beralasan hanya untuk bukan sumber daya tenant; saat ini kosong, endpoint admin pun berkasus 403). (2) `TestIDORGateCrossTenant` (DB scratch) menjalankan serangan tenant B login sah ke sumber daya A untuk 54 operasi wajib + upload media chi + kasus ekstra (daftar B bersih, admin tanpa ID 403, token usher A tidak membuka tamu/endpoint lain, referensi body varian/guest lintas-tenant): penolakan persis 404 seragam (403 gerbang peran admin; 400 upload chi "aset tidak ditemukan"), body tanpa penanda data A, data A utuh sesudahnya. Menambah endpoint ber-ID: tambah satu entri `idorCases()`. Hasil perdana: TIDAK ada IDOR nyata ditemukan. |
| C-3 | **Uji regresi keamanan auth di CI** | QA fondasi | **SELESAI 2026-12-21:** `.github/workflows/ci.yml` (push/PR ke `main`, concurrency cancel-in-progress, izin `contents: read`) — job API menjalankan `go vet` + suite Go penuh termasuk SEMUA flow test env-gated terhadap service PostgreSQL 16 scratch (trust auth khusus CI, peran runtime dibuat migrasi 00003), job dashboard + landing `npm ci` + svelte-check + build. Run perdana suite satu DB menangkap race nyata circuit breaker blast (check-then-send dua worker paralel melampaui cap harian tenant) — diperbaiki advisory lock per owner di `SendMessage` (cap global masih bisa terlampaui sebatas tenant yang mengirim bersamaan persis di batas). Sisa jujur: hijau CI sungguhan baru terbukti setelah push (token push mungkin butuh izin Workflows); suite tidak idempoten penuh di DB yang sama (hitungan provider blast + anggaran snapshot budget rapuh rerun) — CI selalu DB segar. |

## 3. Item terkait yang sudah diputuskan / berjalan

- **Audit log berantai hash** — SUDAH dibangun (QA-03). Yang tersisa sebelum
  launch: **salinan keluar berkala** (ekspor rantai ke penyimpanan di luar
  VPS) sesuai syarat v1 #6, agar rantai tidak hanya utuh di satu mesin.
- **Four-eyes untuk refund di atas ambang** — **SELESAI sprint Admin
  2026-12-08** (lihat §0c): pengajuan refund/aktivasi manual + persetujuan
  admin kedua (wajib 2FA) + eksekusi atomik ter-audit; aktivasi manual dari
  late success adalah jalan keluar untuk pembayaran lunas yang masuk
  setelah order kedaluwarsa. Catatan: ambang nominal refund (four-eyes
  hanya di atas ambang tertentu vs semua refund) belum diputuskan owner —
  saat ini SEMUA refund/aktivasi manual memakai four-eyes (paling aman).
- **Migrasi HMAC-SHA256 Duitku (waspada):** SDK pihak ketiga (bukan resmi)
  mengklaim API v2 Duitku beralih dari MD5 ke HMAC-SHA256 (Apr 2026); docs
  resmi + SDK PHP resmi masih MD5. Implementasi memakai MD5; aktivasi
  sandbox WAJIB memverifikasi ulang kontrak ini (`docs/duitku-activation.md`).
- **[SELISIH SUMBER — SELESAI (QA-PAY-02, 7 Des 2026, perbaikan QA sprint
  Duitku)]:** galeri T2/T3 — PRD-v2 §3 (baris 64) menyebut 50 / 100+1 video /
  tanpa batas wajar+3 video; seed kini 50/100/null setelah migrasi 00006
  (T2: 50→100). GET /v1/packages terverifikasi mengembalikan nilai yang
  sama. Entri lama (seed 00005 mengikuti brief 50/50/null) sudah tidak
  berlaku; bila PRD berubah lagi, seed harus ikut via migrasi baru.
- **Kunci fufillment `orders.invitation_id`** (penautan undangan saat order
  lunas) sengaja ditunda ke sprint publish/renderer.
- **Re-auth + notifikasi untuk ganti rekening e-angpao** — masuk sprint
  amplop digital; pola audit & sesi dari fondasi ini menjadi prasyaratnya.
- **Daftar sesi aktif + cabut per perangkat di dashboard** — peningkatan UX
  dari kebijakan sesi QA-08 (batas 5 sesi, cabut terlama otomatis); API
  fondasi sudah punya query pencabutan yang dibutuhkan.

---
*Diperbarui: 21 Des 2026 (gerbang CI C-1/C-2/C-3 selesai: snapshot
OpenAPI + gate anti-IDOR + workflow GitHub Actions; sebelumnya 20 Des 2026 Turnstile klaim gift-registry selesai,
menutup sisa jujur §0f; sebelumnya 19 Des 2026 Turnstile RSVP +
ucapan publik §0f — B-2 tuntas penuh. Sebelumnya 17 Des 2026: Turnstile B-2 OTP + register +
circuit breaker biaya OTP global §0e; B-3 provider WA Meta dan B-4
SMTP generik selesai di kode). Item selesai wajib dicoret dari
dokumen ini pada perubahan yang sama dengan implementasinya.*
