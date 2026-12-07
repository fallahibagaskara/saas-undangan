# Laporan QA Fondasi — SaaS Undangan Digital

- **Penguji:** Nadia (QA/Reviewer, Tim Agent Internal)
- **Objek:** Fondasi monorepo + API Go di `~/workspace/saas-undangan/app/` (karya Dimas)
- **Acuan:** PRD-v2.md §5.2 (Auth) & kriteria operasional; architecture/security-review-v2.md
- **Tanggal uji:** 7 Desember 2026
- **Lokasi laporan:** `app/docs/qa-foundation-report.md` (dipilih karena folder `app/docs/` memang ada dan menjadi rumah runbook teknis repo)
- **Metode:** Semua klaim diverifikasi sendiri — build/test dijalankan ulang, migrasi dijalankan dari database kosong baru (`saas_undangan_qa`, dibuang setelah uji), RLS diuji langsung sebagai peran `saas_api`/`saas_worker`, dan auth diuji ujung ke ujung via HTTP terhadap binary hasil build lokal (port 18080, PostgreSQL 16 lokal sistem — Docker tidak tersedia di VM ini). **Tidak ada kode yang diubah oleh QA.**

## Verdict: **LULUS DENGAN CATATAN**

Tidak ada temuan kritis atau tinggi. Fondasi keamanan inti (RLS, pemisahan peran, cookie `__Host-`, OTP kumulatif) terbukti bekerja persis seperti dirancang. Catatan berupa 3 temuan sedang dan beberapa rendah/observasi di bawah — semuanya perbaikan untuk Dimas, tidak ada yang menghalangi lanjut ke sprint berikutnya selama QA-01 s.d. QA-03 dijadwalkan.

---

## 1. Hasil verifikasi per area

### 1.1 Build, vet, test — LULUS
- `go build ./...` → exit 0. `go vet ./...` → bersih, tanpa output.
- `go test ./...` → lulus; hanya paket `internal/auth` yang memiliki test (hashing password + token sesi). Paket lain belum punya test (wajar untuk fondasi, dicatat sebagai observasi cakupan).
- Toolchain yang dipakai: Go 1.27.4 dari `~/workspace/tools/`; go.mod menyatakan `go 1.26.10` (lihat QA-05).

### 1.2 Migrasi dari nol — LULUS
- Database bersih → `APP_MODE=migrate` menjalankan 3 migrasi goose (00001–00003) + migrasi River tanpa error; menjalankan ulang mode migrate bersifat idempoten ("no migrations to run").
- Hasil: 23 tabel aplikasi sesuai daftar arsitektur (users, sessions, otp_codes, otp_phone_counters, packages, orders, payments, webhook_events, themes, templates, invitations, invitation_data, invitation_sections, invitation_versions, guests, rsvps, wishes, gifts, media_assets, domains, wa_blasts, wa_blast_recipients, audit_logs) + 5 tabel River + `goose_db_version` = 29 tabel.
- RLS `ENABLE` terkonfirmasi pada tepat 13 tabel tenant yang dijanjikan (orders, invitations, invitation_data, invitation_sections, invitation_versions, guests, rsvps, wishes, gifts, media_assets, domains, wa_blasts, wa_blast_recipients).

### 1.3 Isolasi tenant / RLS — LULUS (diuji sebagai `saas_api` dengan data 2 tenant)
- Tanpa konteks `app.user_id`: SELECT ke invitations/orders/guests → **0 baris** semua.
- Konteks user A: hanya melihat 1 undangan, 1 order, 1 tamu miliknya.
- UPDATE antar-tenant (A mengubah undangan & tamu milik B): **0 baris berubah**.
- INSERT menyamar sebagai B oleh A: **ditolak** policy (`new row violates row-level security policy`); keadaan akhir data bersih terverifikasi.
- Pemisahan peran:
  - `saas_worker` membaca `sessions` → ditolak; membaca `users.password_hash` → ditolak; membaca `otp_codes` → ditolak; membaca kolom non-kredensial users (id, email, display_name) → diizinkan sesuai desain kolom.
  - `saas_api` membaca `audit_logs` → ditolak (append-only bekerja). INSERT polos ke audit_logs oleh api → berhasil; lihat QA-06 soal `RETURNING`.

### 1.4 Auth ujung ke ujung via HTTP — LULUS
- Register normal → 200, user berperan `customer`, sesi terbit.
- Register dengan field asing `role:"admin"` + `status:"active"` → **422 ditolak** ("unexpected property") — mass-assignment tertutup (tetapi lihat QA-01 soal isi respons errornya).
- Register email duplikat dengan kapital berbeda (`NADIA@QA.ID`) → **409** (indeks unik `lower(email)` ada).
- Login password salah → 401 generik; login benar → 200 + cookie.
- Cookie sesi terverifikasi dari header mentah: `__Host-sid`, `Path=/`, `Max-Age=2592000` (30 hari), `HttpOnly`, `Secure`, `SameSite=Lax`, **tanpa atribut Domain** (host-only) — sesuai syarat `__Host-`.
- Cookie sesi **duplikat** dalam satu request → **400 ditolak**.
- `/v1/me` tanpa sesi → 401; dengan sesi → 200 profil benar.
- Logout → sesi dicabut di server; cookie lama yang sama dipakai lagi ke `/v1/me` → **401**.
- POST dengan `Origin` asing → 403; `Content-Type` bukan JSON → 415 (pemeriksaan Origin/Content-Type bekerja).

### 1.5 OTP (provider stub) — LULUS
Diuji pada nomor uji dengan kode dibaca dari log stub:
- Minta kode → 200; minta lagi seketika → **429 cooldown** ("tunggu sebelum meminta kode baru", jeda 60 dtk).
- 5× kode salah → 401 setiap kali; penghitung per-kode mencapai 5 dan **kode yang benar pun sesudah itu ditolak** (kode hangus).
- Kegagalan kumulatif per nomor: total 10× gagal → **429 lockout** dan `locked_until` terpasang di DB (tingkat pertama 15 menit).
- Saat terkunci, minta kode baru → 429 (kunci tidak bisa dilewati dengan kode baru).
- Bukti kumulatif: setelah kunci dibuka paksa via DB (setup QA) dan kode baru diterbitkan, `failed_total` **tetap 10** (kode baru TIDAK mereset penghitung) dan 1× salah berikutnya **langsung mengunci lagi**.
- Batas kirim per jam: kirim ke-4 dalam jendela 1 jam → **429** ("batas pengiriman kode per jam tercapai", maks 3/jam).
- Kode benar pada nomor baru → 200 + sesi terbit, user terbuat, `phone_verified_at` terisi, kode terkonsumsi (`consumed_at`), dan `/v1/me` dengan sesi itu → 200.

### 1.6 Rate limit & header — LULUS
- Banjir login 10× cepat dari satu IP: 5 pertama diproses (401), ke-6 s.d. ke-10 → **429** (sesuai desain burst 5, isi ulang 1/6 dtk untuk `/v1/auth/*`).
- Semua respons `/v1/*` membawa `Cache-Control: no-store`; header keamanan hadir: CSP `default-src 'none'`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`.

### 1.7 Batas body — LULUS
- Payload ±40 KB ke `/v1/auth/register` (batas kelas auth 32 KiB) → **413**, server tetap sehat (`/healthz` 200 setelahnya).

### 1.8 Konsistensi dokumen & perangkat — LULUS DENGAN CATATAN
- Target Makefile `build`, `vet`, `lint`, `test` semua jalan nyata. `make migrate` setara mode migrate terverifikasi idempoten. Mode `worker` terverifikasi boot, job periodik `health_ping` tereksekusi, dan graceful shutdown bekerja.
- `make sqlc` diverifikasi di salinan folder (agar kode asli tidak tersentuh): `sqlc generate` menghasilkan keluaran **identik** dengan kode ter-commit — query & skema sinkron.
- Target `db-up`/`db-down` membutuhkan Docker yang tidak tersedia di VM ini; README memang menyatakan Docker sebagai prasyarat, jadi ini keterbatasan lingkungan uji, bukan cacat (QA memakai PostgreSQL 16 lokal sistem sebagai gantinya).
- `.env.example` memuat semua variabel yang dibaca config untuk menjalankan dev (DSN tiga peran, `OTP_PEPPER`, `WA_PROVIDER`, `SESSION_COOKIE_NAME`, dsb.) — lihat QA-09 untuk satu kekurangan kecil.
- Ketidakcocokan versi Go README vs go.mod: lihat QA-05.

---

## 2. Daftar temuan (untuk Dimas)

### QA-01 — Sedang — Respons error validasi memantulkan password mentah
- **Temuan:** Respons 422 dari huma menyertakan seluruh body yang dikirim pada `errors[].value`, **termasuk field `password` dalam teks polos**.
- **Reproduksi:** `POST /v1/auth/register` dengan body `{"email":"evil@qa.id","password":"kata-sandi-aman","display_name":"Evil","role":"admin"}` → respons memuat `"value": {…, "password": "kata-sandi-aman", …}` dua kali.
- **Risiko:** Password pengguna terpantul ke klien dan berpotensi terekam di log proksi, pelaporan error klien, atau riwayat browser — kredensial tidak boleh pernah muncul di respons.
- **Saran:** Matikan/lucuti `value` pada error validasi huma untuk endpoint auth (atau global), khususnya field sensitif (`password`, `code`).

### QA-02 — Sedang — Beberapa kriteria PRD §5.2 belum terimplementasi di fondasi
Bukan regresi (fondasi memang ramping), tetapi wajib tercatat agar tidak dianggap selesai:
- **Verifikasi email via link token** belum ada — register langsung menerbitkan sesi dan `email_verified_at` tidak pernah terisi, padahal PRD §5.1/§5.2 mensyaratkannya.
- **Reset password** belum ada endpoint-nya; query `RevokeAllUserSessions` sudah ada tetapi belum dipakai jalur mana pun (PRD: reset menginvalidasi semua sesi lain).
- **Rate-limit login per akun** belum ada — yang aktif baru per IP. PRD §5.2 meminta per akun + per IP; tanpa per akun, stuffing terdistribusi ke satu akun tidak tertahan.
- **Cek daftar password bocor umum (offline)** yang diminta PRD §5.2 belum ada (saat ini hanya panjang minimum 10 via validasi + argon2id).
- Sebagai pengingat terjadwal (bukan kegagalan fondasi): **2FA TOTP admin/support** dan **Turnstile sebelum OTP pertama** adalah syarat *sebelum launch* di PRD/Lampiran A dan belum ada — pastikan masuk backlog eksplisit sebelum provider WA nyata dipasang.

### QA-03 — Sedang — Belum ada penulisan audit log sama sekali
- **Temuan:** Tabel `audit_logs` lengkap dengan kolom rantai hash (`prev_hash`, `entry_hash`) dan grant INSERT untuk api/worker sudah benar, tetapi **tidak ada satu pun jalur kode yang menulis audit** — kejadian sensitif fondasi (register, login, logout, OTP) tidak tercatat.
- **Saran:** Tambahkan penulisan audit pada peristiwa auth sekarang (fondasi pola ber-`actor` sudah ada), sebelum fitur sensitif berikutnya (ganti rekening e-angpao dsb.) dibangun di atasnya.

### QA-04 — Rendah — `payments` & `webhook_events` di luar cakupan RLS
- Keduanya tidak termasuk 13 tabel ber-RLS; `saas_api` dapat membaca seluruh `payments` tanpa konteks tenant (payments memang tidak punya kolom user langsung — relasinya lewat `orders`). Ini lapis-pertahanan yang hilang untuk data finansial; pertimbangkan policy turunan lewat `orders` seperti pola `invitation_data`, atau dokumentasikan pengecualiannya secara eksplisit di migrasi.

### QA-05 — Rendah — Prasyarat versi Go di README tidak cocok dengan go.mod
- README menyatakan "Go ≥ 1.23", tetapi go.mod menyatakan `go 1.26.10` — kontributor dengan Go 1.23–1.25 akan gagal build. Samakan (tulis ≥ 1.26, atau turunkan arahan go.mod bila memang disengaja).

### QA-06 — Rendah — `INSERT … RETURNING` ke audit_logs pasti gagal untuk peran runtime
- Karena api/worker hanya punya INSERT (tanpa SELECT), `INSERT INTO audit_logs (...) RETURNING id` → `permission denied`. Desain append-only-nya sendiri benar; pastikan kode penulis audit (QA-03) memakai INSERT polos tanpa `RETURNING`, dan catat di runbook agar tidak jadi bug kejutan.

### QA-07 — Rendah — Stub WA menulis kode OTP polos ke log
- `wa.LogStub` mencatat kode OTP dalam teks polos ke log terstruktur. Ini by-design untuk dev dan config **menolak stub di production** (terverifikasi di `config.Load`), jadi risikonya terbatas — tetap dicatat agar tidak ada yang menyalin pola log ini ke provider nyata.

### QA-08 — Observasi — Sesi lama tidak dicabut saat login baru
- Setiap login menerbitkan sesi baru tanpa mencabut sesi sebelumnya (PRD §5.2 menyebut "rotasi saat login"). Sesi lama tetap sah sampai kedaluwarsa/dicabut. Dapat diterima untuk fondasi bila disadari; daftar sesi aktif + cabut per perangkat adalah pekerjaan lanjutan.

### QA-09 — Observasi — `.env.example` tidak memuat baris `DATABASE_URL`
- Config mendukung `DATABASE_URL` sebagai fallback dan komentar di `.env.example` menyebutkannya, tetapi baris contohnya tidak ada. Tambahkan satu baris berkomentar agar tidak membingungkan.

---

## 3. Yang secara eksplisit TIDAK diuji (di luar lingkup sprint fondasi)
Fitur produk (order/Duitku, editor, renderer undangan, WA blast nyata, R2) memang belum dibangun — bukan temuan. Uji beban dan uji penetrasi penuh juga bukan bagian QA fondasi ini.

## 4. Penutup
Fondasi ini kokoh di titik yang paling berbahaya bila salah: isolasi tenant berlapis, pemisahan kredensial DB, cookie anti-tossing, dan OTP anti-tebak semuanya terbukti dengan uji langsung, bukan klaim. Perbaiki QA-01 (pantulan password) secepatnya, jadwalkan QA-02 dan QA-03, dan fondasi siap menjadi landasan sprint pembayaran.

— Nadia, QA/Reviewer
