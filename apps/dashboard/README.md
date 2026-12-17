# apps/dashboard — Dashboard Customer (Vite + Svelte 5 SPA)

Dashboard customer SaaS Undangan Digital. Dibangun Bima (Front-End) —
fondasi UI, editor block, landing terpisah (SvelteKit), lalu **WA Blast +
QR Check-in** (sprint ini).

## Keputusan yang mengikat (arsitektur v2 §2, PRD-v2 §5.4)

- **Vite + Svelte 5 SPA — BUKAN SvelteKit.** Dashboard tidak butuh SEO.
- Disajikan sebagai file statis oleh Caddy di VPS pada **host yang sama dengan
  API** (`app.<domain-platform>`): Caddy mengarahkan `/v1/*` ke Go dan sisanya
  ke SPA dengan fallback `index.html`. Satu origin = tanpa CORS, cookie sesi
  mengalir alami.
- **Tidak ada token di localStorage.** Sesi hidup di cookie `__Host-`
  host-only yang disetel API (HttpOnly) — dashboard tidak pernah melihat token.
  Guard route di `App.svelte` hanya menyembunyikan halaman; penegakan
  sesungguhnya ada di server per panggilan API.
- Klien API ditulis tangan dari OpenAPI server (`/openapi.json`) — lihat
  `src/lib/api.ts` + `src/lib/types.ts`. Rencana: generate via
  `openapi-typescript` agar kontrak tidak drift dari kode Go.
- Pratinjau undangan di editor = **render sungguhan dari renderer Go** dalam
  bingkai HP (endpoint preview draft terautentikasi). Dilarang membuat renderer
  kedua di TypeScript — pelajaran proyek riset: preview dan produksi tidak
  boleh drift.
- Navigasi maksimal 6 menu datar (Beranda, Acara, Design, Tamu, Hadiah,
  Pengaturan) — antitesis dashboard Viding yang gemuk (design-direction.md).
  Transaksi/invoice masuk Pengaturan → Pembayaran (halaman Paket & Pesanan).
- Routing: **router History API internal** (`src/lib/router.ts` +
  `src/lib/Router.svelte`) — URL bersih tanpa `#` (`/masuk`, `/acara`,
  `/design/<id>`). Permukaan API-nya meniru svelte-spa-router lama (store
  `location`/`querystring`, `push()`, action `link`, `wrap()`), jadi
  halaman tidak berubah logika. Refresh/deep-link aman karena server
  menyajikan fallback `index.html` (Vite dev/preview bawaan; Caddy di
  produksi — blok `/v1/*`, `/i/*`, `/media/*` tetap diproksi ke Go lebih
  dulu). URL hash lama (`/#/tamu`) dialihkan sekali ke path bersihnya
  saat router dimuat. `wrap()` dipakai untuk membungkus halaman
  terproteksi dengan `ShellPage`; guard sesi via `$effect` lokasi di
  `App.svelte`. `ShellPage` meneruskan `params` router ke halaman (wajib
  untuk rute dinamis `/design/:id` — tanpanya `id` undefined dan API
  menjawab "validation failed"; bug ini sempat lolos lalu diperbaiki di
  sprint Editor).
- Brand: Hijau Pinus `#1E4D3B`, Emas Sampanye `#C6A15B`, Krem Gading
  `#FAF6EF`, Sogan `#7A4A2B`; font Plus Jakarta Sans (UI) + Fraunces
  (display) — saat ini via Google Fonts `<link>` (produksi: self-host WOFF2
  subset, sesuai design-direction §1.3). Kontras teks AA, tap target ≥44px,
  `prefers-reduced-motion` dihormati.
- Editor block (sprint Editor): pratinjau = render Go asli via
  `POST /v1/invitations/{id}/preview` di iframe `srcdoc` (bukan renderer
  kedua). Meta undangan: `PATCH /v1/invitations/{id}` (QA-RND-01), fallback
  otomatis ke `PUT` full (title+slug) bila server menjawab 404/405.
- WA Blast + QR Check-in (sprint ini): panel Blast & Check-in di halaman
  Tamu (sub-tab). Template blast disalin dari
  `services/api/internal/wa/templates.go` ke `src/lib/blast.ts` HANYA untuk
  pratinjau — sumber kebenaran tetap server; bila template server berubah,
  samakan file itu. Estimasi penerima meniru aturan server (nomor E.164,
  tanpa duplikat); opt-out tidak bisa diperiksa dari klien (tidak ada
  endpoint daftar opt-out) — angka final selalu dari respons server.
  QR dirender sebagai **SVG** (bukan canvas — tajam saat dicetak dan tidak
  butuh Canvas API). Token QR mentah hanya tampil sekali saat dibuat, sama
  seperti token undangan; bila modal ditutup, QR hanya bisa ditampilkan lagi
  dengan membuat QR baru (token lama langsung mati).
- Pemetaan paket undangan memakai `invitation.package_id` → `GET
  /v1/packages` (field `id` ditambahkan ke DTO paket oleh sprint ini —
  sebelumnya hanya `code`; order seed QA lama tidak membawa `package_code`
  di snapshot-nya sehingga pemetaan lewat order gagal). Fallback ke
  `order.package_code` bila undangan tanpa `package_id`.
- Daftar tamu (`GET /v1/invitations/{id}/guests`) kini mengembalikan field
  `phone` (E.164, ditambahkan sprint ini) — tanpanya estimasi penerima blast
  tidak bisa dihitung dari data tamu. Pustaka media dicatat di localStorage
  per undangan (metadata aset, BUKAN token); kuota final ditegakkan server
  saat reservasi.

## Struktur

```
src/
├── App.svelte            # router + guard sesi (cek /v1/me sebelum render)
├── main.ts
├── app.css               # design token + komponen dasar (btn/card/chip/field)
├── lib/
│   ├── api.ts            # klien fetch (credentials:'include')
│   ├── types.ts          # DTO dari OpenAPI
│   ├── format.ts         # IDR, tanggal id-ID, label status order
│   ├── session.ts        # store user + loadSession (tanpa token)
│   ├── sections.ts       # katalog 13 tipe section + tema + preset gerak
│   ├── blast.ts          # katalog template WA + estimasi penerima (cermin templates.go)
│   ├── media.ts          # pustaka media (localStorage metadata) + unggah
│   └── components/
│       ├── Shell.svelte        # sidebar desktop + bottom bar HP + topbar
│       ├── ShellPage.svelte    # pembungkus halaman terproteksi (+teruskan params)
│       ├── AuthLayout.svelte   # bingkai halaman auth
│       ├── Checklist.svelte    # checklist onboarding 5 langkah
│       ├── PackageCard.svelte  # kartu paket (fitur dari limits API)
│       ├── AssetThumb.svelte   # thumbnail aset (tebak ekstensi bila perlu)
│       ├── MediaPicker.svelte  # pemilih aset + unggah (kuota pra-cek)
│       ├── SectionForm.svelte  # form konfigurasi satu section (dari katalog)
│       ├── GuestManager.svelte # tamu + RSVP + moderasi ucapan + ambil-ulang tautan
│       ├── BlastPanel.svelte   # komposer WA Blast + riwayat + opt-out
│       ├── CheckinPanel.svelte # QR per tamu + daftar kehadiran + check-in manual
│       └── PlaceholderPage.svelte
├── routes/
│   ├── Login/Register/ForgotPassword/ResetPassword/VerifyEmail
│   ├── Home.svelte       # Beranda: paket aktif, statistik nyata, checklist
│   ├── Packages.svelte   # Paket & Pesanan (beli -> redirect Duitku POP)
│   ├── Events.svelte     # placeholder jujur (Acara dikelola di editor Design)
│   ├── Design.svelte     # Daftar undangan + buat dari order lunas
│   ├── Editor.svelte     # Editor block: Data/Section/Tamu/Media/Terbitkan + pratinjau Go
│   ├── Guests.svelte     # Pilih undangan -> sub-tab Tamu / WA Blast / QR Check-in
│   ├── Gifts.svelte      # Rekening amplop nyata + Gift Registry (segera hadir)
│   ├── Settings.svelte   # profil, ganti password, pembayaran, keluar
│   └── NotFound.svelte
scripts/smoke-test.mjs    # uji render runtime (jsdom + bundle build)
  # mode: guest | authed | editor [route] — editor memakai akun editor-qa
scripts/smoke-blast-qr.mjs # uji render panel Blast + QR (klik sub-tab, tanpa kirim)
```

## Menjalankan

```bash
npm install
npm run dev        # Vite :5173, proxy /v1/* -> API 127.0.0.1:18080
npm run build      # -> dist/ (production: VITE_TURNSTILE_SITE_KEY=<site-key> npm run build)

# Turnstile (backlog B-2): widget di form OTP (/masuk-otp) & register.
# Site key publik ditanam saat build lewat VITE_TURNSTILE_SITE_KEY;
# kosong (dev lokal) = widget tidak tampil. Server production menolak
# OTP/register tanpa token yang lolos verifikasi server-side.
npm run preview    # sajikan dist/ di :4173 (proxy /v1/* tetap aktif)
npm run check      # svelte-check + tsc (0 error)
npm run smoke      # uji render: tamu, login+Beranda, login+Paket
```

API dev harus jalan dulu (`make dev` dari `app/` — port 18080, DB 5433).
`VITE_API_TARGET` mengubah target proxy bila API di port lain.

## Yang terverifikasi (sprint Editor, 7 Des 2026)

- `npm run build` bersih; `npm run check` 0 error 0 warning; bundle JS
  166,7 KB (gzip 54,9 KB).
- Alur API live via curl (akun `editor-qa@contoh.id`, undangan QA
  `sela-dimas-qa2`, sudah terbit v1): isi data (Siger Emas, 2 acara, 1
  rekening) → media reserve→upload→confirm (`ready`) → sections 11 (galeri
  berisi aset + karakter sembah + cerita) → preview 38.825 byte memuat nama/
  venue/cerita → publish v1 (OG 50.194 byte) → snapshot publik 200 → tamu +
  token personalisasi → RSVP anti-ganda (nama sama = 1 baris, nilai kedua
  menimpa) → ucapan Review (tidak tayang) → moderasi → tayang → PATCH meta
  405 (belum rilis — fallback PUT full terbukti: slug jadi `sela-dimas-qa2`)
  → suspend 404 → resume 200.
- Render runtime (jsdom, 0 error JS): `/design` (daftar + chip Terbit),
  `/design/:id` (5 tab + form data + pratinjau "Ukuran HTML: 37.9 KB"),
  iframe pratinjau `srcdoc` 38.800 byte memuat nama/venue/cerita (render Go
  asli, bukan tiruan), `/tamu` (tamu + RSVP + ucapan moderasi — semua data
  nyata). Regresi: mode guest → login; mode authed → Beranda tetap lolos.
- Beranda kini terhubung ke data nyata: statistik tamu/RSVP + checklist
  5 langkah dari undangan (bukan "Segera hadir" lagi, kecuali E-Angpao yang
  memang belum punya endpoint pencatatan).

## Yang terverifikasi (sprint WA Blast + QR Check-in, 7 Des 2026)

- `npm run build` bersih; `npm run check` 0 error 0 warning; bundle JS
  221,8 KB (gzip 73,6 KB — naik karena pustaka QR + panel Blast/Check-in).
- Alur API live via curl (akun `editor-qa@contoh.id`, undangan
  `sela-dimas-qa2`): daftar tamu kini memuat `phone` (+6281234567890,
  +6281299998888); blast kategori undangan → 2 terkirim (stub, diproses
  worker), 1 dilewati (tanpa nomor); QR generate → check-in → check-in ulang
  idempoten (`already=true`); daftar check-in 1/3.
- Render runtime (jsdom, 0 error JS): `smoke-blast-qr.mjs` 12/12 probe —
  tab WA Blast (kuota, estimasi "2 tamu", pratinjau template, riwayat,
  opt-out) + tab QR Check-in (kehadiran 1/3, check-in manual, daftar QR).
- Alur interaktif (jsdom, sekali jalan — tiap jalan membuat blast baru):
  klik "Periksa & kirim" → konfirmasi → "Ya, kirim" → alert sukses +
  riwayat bertambah; "Buat QR baru" → modal SVG (data URL) + payload
  `/checkin?t=…`; tempel payload di check-in manual → "berhasil check-in",
  hitungan naik 1/3 → 2/3.
- Beranda: kartu E-Angpao kini menampilkan jumlah rekening amplop nyata
  (bukan "Segera hadir"); halaman Hadiah menampilkan rekening dari data
  undangan + tombol salin.
- Dua perubahan server aditif oleh sprint ini (tanpa migrasi):
  `GET /v1/invitations/{id}/guests` mengembalikan `phone`, dan
  `GET /v1/packages` mengembalikan `id` paket. Keduanya terverifikasi
  `go build` + `go vet` bersih; tes flow `go test ./internal/httpapi/`
  (auth, payments, invitations, blast/QR) dijalankan di DB scratch.
- Catatan lingkungan: `vite preview` mengikat `[::1]:4173` saja (QA-EDT-05)
  — smoke memakai `127.0.0.1:4173`, jadi preview harus dijalankan dengan
  `--host 127.0.0.1`. Probe harga "Rp 149.000" memakai NBSP (U+00A0) dari
  `Intl.NumberFormat`, bukan spasi biasa.

## Panel Admin (sprint Admin, 7–8 Des 2026)

Rute `/admin` — hanya peran admin/support (menu "Admin" muncul di sidebar &
bottom bar hanya untuk peran itu; guard `App.svelte` + halaman Admin sendiri
mengarahkan customer biasa pulang; penegakan sesungguhnya di server).

- **Gerbang 2FA (`TotpGate.svelte`)**: route `/v1/admin/*` menolak sesi yang
  belum menyelesaikan TOTP (403), jadi halaman Admin menyelesaikan langkah
  kedua dulu — setup (QR otpauth + secret + kode pemulihan sekali tampil)
  bila TOTP belum aktif, atau verifikasi kode 6 digit / kode pemulihan bila
  sudah aktif. QR dirender dari `otpauth_url` server (pustaka `qrcode`).
- **Statistik** (`GET /v1/admin/stats`): pengguna, order lunas, undangan
  terbit, pesan blast terkirim, pengajuan menunggu.
- **Pengguna**: cari + paginasi (`limit`/`offset`), detail (order, undangan,
  blast), buka suspensi WA (konfirmasi, `POST .../wa-unsuspend`), ajukan aksi
  order refund/aktivasi manual dari detail order.
- **Pengajuan (empat mata)**: daftar + filter status; tombol Putuskan
  dinonaktifkan untuk pengajuan sendiri dengan penjelasan (pengaju tidak bisa
  menyetujui sendiri — server 403); setujui/tolak + catatan opsional.
- **Audit Log**: filter action/actor + paginasi.
- **Keamanan**: status TOTP (aktif, sisa kode pemulihan) + nonaktifkan dengan
  re-auth password (mencabut sesi lain, menutup route admin sampai setup
  ulang).
- **Smoke test**: `scripts/smoke-admin.mjs` — mode `guest` (→ login),
  `customer` (→ Beranda, tanpa menu Admin), `gate` (alur setup 2FA),
  `admin` (statistik + daftar pengguna, 9/9 probe), `admin-tabs`
  (Pengajuan/Audit Log/Keamanan interaktif), `admin-detail` (detail pengguna).
  Prasyarat: `/tmp/admin-smoke.json` (akun `admin-smoke@contoh.id`, dibuat
  `admin_smoke_setup.py` di `/tmp` — secret TOTP + cookie sesi). Semua mode
  0 error JS.
- **Akun admin QA (DB dev `saas_undangan`)**: tidak ada endpoint promosi —
  buat akun via register lalu promosikan lewat SQL:
  `UPDATE users SET role='admin' WHERE email='...@contoh.id';`
  (support: `role='support'`). Akun QA: `admin-a/b/c/d@contoh.id`,
  `admin-smoke@contoh.id`, `support@contoh.id` (password lihat skrip setup di
  `/tmp/admin_qa_setup*.py` — akun dev saja, bukan produksi).
- **Catatan dev TOTP**: tanpa `ADMIN_TOTP_KEY`, server memakai kunci ephemeral
  — setup 2FA tidak bertahan restart API. Untuk verifikasi lintas restart,
  jalankan API dengan `ADMIN_TOTP_KEY` tetap (base64 32 byte).
- **QA-ADM-01 (paginasi list admin) tidak lagi terreproduksi** pada source
  saat ini: `limit`/`offset` diuji langsung (`users`/`audit-logs`/
  `order-actions`, offset=1 mengembalikan baris berbeda) dan berfungsi —
  kemungkinan sudah diperbaiki Dimas di sprint Admin; UI paginasi mengirim
  `limit`/`offset` dengan benar.
- **Catatan data QA**: alur empat mata diuji end-to-end di API — refund order
  `SU-QA-EDITOR-1` disetujui admin kedua → order `refunded`, undangan
  `sela-dimas-qa2` tersuspensi (terbukti di audit log). Undangan itu kemudian
  di-resume lagi via API agar fixture smoke editor (`Terbit`) tetap hijau —
  ordernya tetap `refunded` (keadaan QA, bukan produksi).

## URL bersih — migrasi dari hash routing (8 Des 2026)

- Router `svelte-spa-router` (hash) diganti router History API internal;
  dependensi `svelte-spa-router` dilepas dari `package.json`.
- `npm run check` 0 error 0 warning; `npm run build` bersih.
- Fallback SPA dibuktikan via curl untuk **semua** rute (15 pola termasuk
  `/design/<id>` dan rute ngawur) di Vite dev **dan** `vite preview`:
  semua 200 + `index.html`. Lewat proxy preview yang sama: `/v1/me` →
  401 JSON dari API, `/i/sela-dimas-qa2` → 200 HTML undangan render Go
  (38.825 byte, bukan index.html), `/media/<acak>` → 404 dari Go —
  fallback tidak menelan API/undangan/media.
- Runtime jsdom (0 error JS): smoke `guest` (→ login), `authed` Beranda +
  `/paket`, `editor` `/design`, `/design/<id>` (deep-link langsung, 5 tab
  + pratinjau), `/tamu`, dan panel Blast/QR — semua probe hijau.
- Uji navigasi khusus: deep-link `/acara` (authed) tampil; klik menu
  sidebar → `pushState` ke `/design` tanpa muat ulang; tombol back
  (popstate) kembali ke `/acara`; guest deep-link `/acara` dipantulkan
  guard ke `/masuk` (URL ikut berubah); customer membuka `/admin`
  dipantulkan ke `/`; URL lama `/#/tamu` dialihkan ke `/tamu` dan halaman
  Tamu tampil.
- Caddyfile produksi: pola sudah benar (proxy dulu, fallback terakhir) —
  hanya ditambah komentar penegas + catatan di `docs/deployment.md`;
  `caddy validate` tetap langkah di VPS (biner Caddy tidak ada di VM dev).

## Yang BELUM teruji live / belum tersedia

- **Buat order (`POST /v1/orders`) mengembalikan 503
  "pembayaran belum dikonfigurasi"** pada instance API dev yang sedang jalan —
  proses API itu tidak punya env `DUITKU_*` sama sekali. Jalur UI-nya sudah
  benar (tombol Beli → `POST /v1/orders` → redirect `payment_url` bila ada;
  bila 503, pesan server ditampilkan dan tidak ada redirect). Uji end-to-end
  beli → redirect Duitku menunggu kredensial sandbox Duitku dimasukkan ke env
  API (aktivasi via Secure Vault, lihat `docs/duitku-activation.md`).
- **Endpoint yang belum ada di API** (UI menampilkan catatan jujur, tanpa
  angka palsu):
  - Pencatatan hadiah/e-angpao masuk + Gift Registry (halaman Hadiah hanya
    menampilkan rekening; rekap hadiah tercatat belum ada endpoint).
  - Impor spreadsheet tamu.
  - Usher App / PIN usher (gelombang 2 — check-in saat ini memakai sesi
    owner di perangkat yang sama).
- WA Blast berjalan lewat **stub** sampai template Meta disetujui dan provider
  BSP dipilih (lihat `docs/wa-blast-activation.md` + riset Raka
  `research/wa-provider.md`) — panel sudah menampilkan peringatan ini.
  Tautan di pesan blast adalah URL publik undangan (`/i/<slug>`), BUKAN
  tautan personal bertoken (batasan backend yang disengaja — gelombang 1.5).
- Login OTP WhatsApp belum dibuat UI-nya (endpoint ada; provider BSP belum
  dipilih — lihat PRD-v2 §9). Login saat ini email + password.
- Unggah media lewat UI (XHR multipart / PUT presigned) belum diuji
  klik-per-klik di browser — alur yang sama terverifikasi di level API
  (reserve→upload→confirm) dan lewat helper `uploadMedia` yang dipakai
  MediaPicker + tab Media; uji klik browser menunggu QA Nadia.
