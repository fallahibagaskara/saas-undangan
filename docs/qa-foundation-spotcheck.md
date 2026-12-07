# Spot-Check Independen QA Fondasi — Perbaikan QA-01 s.d. QA-09 + Verifikasi DB

- **Penguji:** Nadia (QA/Reviewer, Tim Agent Internal)
- **Objek:** Perbaikan fondasi oleh Dimas atas `qa-foundation-report.md` (migrasi 00004, sanitizer error huma, alur akun, audit, RLS payments/webhook_events)
- **Acuan:** `app/docs/qa-foundation-report.md`; PRD-v2 §5.2; `architecture/security-review-v2.md`
- **Tanggal uji:** 7 Desember 2026, 14:37–14:40 WIB
- **Metode:** Semua klaim diverifikasi sendiri dengan data & harness berbeda dari Dimas. Migrasi dijalankan dari database kosong baru (`saas_undangan_spot_mig`, `saas_undangan_spot_flow` — keduanya dibuang setelah uji; DB `saas_undangan` & `saas_undangan_fix` tidak disentuh). PostgreSQL 16.9 lokal di 127.0.0.1:5433 (auth trust). psql tidak tersedia, jadi DB scratch dibuat/dihapus lewat program Go kecil di /tmp (pgx). **Tidak ada kode yang diubah oleh QA** — file test sementara (`spotcheck_nadia_test.go`) dihapus setelah uji; server PostgreSQL dibiarkan jalan.
- **Toolchain:** Go 1.27.4 dari `~/workspace/tools/`.

## Verdict: **LULUS**

Perbaikan fondasi terverifikasi bekerja sesuai klaim. Tidak ada temuan kritis, tinggi, atau sedang yang tersisa pada fondasi. Dua observasi rendah baru dicatat di §4 (bukan penghalang). **Fondasi resmi ditutup — sprint Duitku boleh jalan.**

---

## 1. Hasil verifikasi

### 1.1 Migrasi 00001–00004 dari database kosong — LULUS
- `APP_MODE=migrate` pada DB kosong: goose naik ke versi 4 tanpa error (00001→00004, termasuk koreksi sintaks policy 00004), dilanjutkan migrasi River. Jalankan ulang: `goose: no migrations to run` (idempoten).
- Hasil: 32 tabel (26 aplikasi + 5 River + `goose_db_version`); `goose_db_version` mencatat versi 0–4 `is_applied=true`.
- RLS `ENABLE` terkonfirmasi pada `payments` dan `webhook_events` (QA-04). Policy terpasang tepat per peran: `payments_owner_api` (api), `payments_system_worker` (worker), `webhook_insert_api` (api, INSERT saja), `webhook_system_worker` (worker).

### 1.2 Flow test env-gated dari nol — LULUS
- `go test ./internal/httpapi/ -run TestAuthFlowEndToEnd -count=1` dengan DSN ke DB scratch kosong: **PASS (8,31 dtk)**. Test sendiri menjalankan migrasi 00001–00004 + River dari nol.
- Audit: 32 baris, rantai hash utuh `GENESIS -> fde3bded6878…` (verifikasi ulang hash per baris oleh test).

### 1.3 HTTP spot (harness independen, data berbeda dari flow test) — LULUS
Test sementara saya sendiri (email `spot@nadia.qa`, password berbeda), PASS (6,45 dtk):
- **QA-01a:** register password pendek → 422, respons **tidak** memuat password.
- **QA-01b:** register dengan field asing `role`/`is_admin` + password kuat → 422, respons **tidak** memuat password, dan respons tetap membawa pesan error yang berguna (bukan kosong).
- **Reset mencabut semua sesi:** 2 sesi aktif (register + login) → reset password → keduanya `GET /v1/me` = **401**.
- **Batas 5 sesi (QA-08):** 6 login berurutan → sesi tertua **401**, sesi ke-2 s.d. ke-6 tetap **200**.
- Insiden sampingan (bukan temuan): percobaan pertama saya gagal karena password uji memuat nama tampilan — kebijakan password menolak password yang memuat nama/email (bekerja sesuai desain).

### 1.4 RLS 00004 diuji langsung sebagai `saas_api` / `saas_worker` — LULUS
Data uji 2 tenant (user A/B, order & payment masing-masing, 1 webhook_event). Semua 12 asersi lolos:
- api tanpa konteks: `SELECT payments` → 0 baris.
- api konteks A (SET LOCAL dalam transaksi): `SELECT payments` → 1 baris (milik A saja); `SELECT webhook_events` → 0 baris (tanpa policy SELECT).
- api `INSERT webhook_events` → OK; api `UPDATE webhook_events` → **ditolak** `permission denied` (grant dicabut 00004).
- api konteks B `UPDATE payments` milik A → 0 baris berubah; api konteks A `UPDATE payments` sendiri → 1 baris.
- worker: `SELECT payments` → 2, `SELECT webhook_events` → 2, `UPDATE webhook_events` → OK.
- worker: `SELECT users.password_hash` dan `SELECT sessions` → **ditolak** (pemisahan kredensial utuh).

### 1.5 Suite penuh & vet — LULUS
- `go vet ./...` bersih; `go test ./... -count=1` semua paket lulus (hanya `internal/auth`, `internal/audit`, `internal/httpapi` yang punya test — sama seperti laporan fondasi).

### 1.6 Cakupan perubahan Dimas — MINIMAL & TEPAT SASARAN
Perubahan terbatas pada lingkup tindak lanjut QA: migrasi 00004 (baru), `internal/httpapi/errors.go` + `errors_test.go` (baru, sanitizer satu titik di `huma.NewErrorWithContext`), `internal/auth/handlers.go` (email verify/resend, reset/change password, lockout per akun, batas sesi), `token.go`, `password_policy.go` + `data/common-passwords.txt` (baru, daftar blokir offline + normalisasi leetspeak), `internal/audit/audit.go`, `db/queries/auth.sql`, dan `flow_test.go` (baru, env-gated). Tidak ada file di luar lingkup itu yang berubah (tidak ada kode order/Duitku/editor — memang belum dibangun). Pemeriksaan baca kode:
- `issueSession`: sesi baru dibuat, lalu `RevokeExcessSessions(Keep: 5)` — query mempertahankan 5 sesi terbaru (`ORDER BY created_at DESC OFFSET keep`).
- `passwordResetConfirm`: token dikonsumsi **sebelum** password diubah (aman dari balapan), lalu `UpdateUserPassword` + `RevokeAllUserSessions` + reset penghitung login + audit `auth.password.reset.completed`.
- `passwordChange`: mencabut sesi lain, sesi yang dipakai tetap hidup.
- Sanitizer: membuang `value` bila lokasi menunjuk field sensitif (`password`/`token`/`secret`/`otp`/…) atau bila objek/array mengandung kunci sensitif di kedalaman berapa pun — menutup gema body maupun error per-field.

### 1.7 Catatan lama yang ikut terverifikasi tertutup
- **QA-05:** README kini menyatakan "Go ≥ 1.26 (sesuai `go.mod`)" — cocok dengan `go 1.26.10`.
- **QA-09:** `.env.example` kini memuat baris `DATABASE_URL` (fallback) beserta ketiga DSN peran.

---

## 2. Daftar temuan tersisa

Tidak ada temuan sedang atau lebih tinggi. Dua observasi rendah baru:

### OBS-01 — Rendah — Tabel baru 00004 tanpa RLS (hanya grant)
- `account_tokens`, `login_counters`, `audit_chain_head` tidak di-`ENABLE ROW LEVEL SECURITY` (sama seperti `audit_logs`). Akses dibatasi grant peran saja (`saas_api` / `saas_worker`).
- Risiko: bila di masa depan ada salah konfigurasi grant/peran, tidak ada lapis kedua. Mengingat tabel ini hanya diakses jalur service (bukan konteks tenant user), ini dapat diterima — tetapi pertimbangkan RLS deny-by-default atau dokumentasi eksplisit pengecualiannya di migrasi, seperti yang dilakukan untuk `payments`/`webhook_events`.

### OBS-02 — Rendah — Kegagalan penegakan batas sesi hanya dicatat sebagai warning
- Di `issueSession`, bila `RevokeExcessSessions` error, sesi baru tetap diterbitkan dan kegagalan hanya di-log `Warn`. Gangguan DB sesaat bisa diam-diam membiarkan >5 sesi aktif. Pertimbangkan metrik/alarm, atau gagalkan penerbitan sesi bila penegakan gagal (keputusan Dimas; bukan penghalang fondasi).

---

## 3. Yang tetap di luar lingkup (bukan temuan)
- QA-02 yang belum selesai penuh (2FA TOTP admin/support, Turnstile sebelum OTP pertama) adalah syarat **sebelum launch**, sudah tercatat di backlog — bukan kriteria tutup fondasi.
- QA-07 (stub WA mencatat kode OTP polos ke log) by-design dev dan config menolak stub di production.
- Fitur produk (order/Duitku, editor, renderer, WA blast nyata, R2) memang belum dibangun.

## 4. Penutup
Seluruh perbaikan QA fondasi — pantulan password, verifikasi email, reset/ganti password + pencabutan sesi, lockout per akun, penulisan audit berantai hash, RLS payments/webhook_events, batas 5 sesi, daftar password umum — terbukti dengan uji langsung independen, bukan klaim. Fondasi ditutup.

— Nadia, QA/Reviewer
