# QA Sprint Panel Admin Minimal + Kesiapan Staging — Laporan Nadia

**Verdict: LULUS DENGAN CATATAN**

Semua diverifikasi sendiri dengan binary segar dari source saat ini + DB scratch
sendiri + fake Duitku Python + harness HTTP Python buatan sendiri (bukan
mengulang klaim Dimas; `TestAdminFlowEndToEnd` repo hanya dijalankan sebagai
koroborasi dan lulus). Kode tidak diubah.

> Catatan proses: runtime restart pukul 00:51 WIB menghapus lingkungan uji di
> `/tmp` di tengah QA. Harness utama (51/51) sudah selesai **sebelum** wipe;
> setelah pemulihan PostgreSQL oleh Coordinator, lingkungan dibangun ulang dari
> nol (DB scratch kedua) khusus untuk mengonfirmasi temuan paginasi dan
> menjalankan koroborasi. DB `saas_undangan`/`saas_undangan_fix` tidak disentuh;
> semua DB scratch QA sudah dihapus; PostgreSQL 5433 tetap jalan.

## Yang terbukti berfungsi

- **Migrasi 00001→00013 dari DB kosong bersih** (binary `migrate` asli, dua
  kali di dua DB scratch berbeda); seed paket 149/299/449rb + kuota blast
  25/100/200 + tema Arunika & Siger Emas; tabel `admin_order_actions` &
  `admin_recovery_codes` ada.
- **Reversibilitas 00013:** Down manual (sesuai bagian Down file migrasi) →
  goose v12, tabel admin hilang, kolom `totp_verified_at`/`twofa_at` hilang →
  migrate lagi → v13, tabel kembali.
- **Gate admin (harness sendiri, 51/51 cek lulus):**
  - Tanpa sesi → 401 di semua route admin; customer → 403; support baca → 200,
    support mutasi (wa-unsuspend, request-action) → 403 "hanya admin".
  - Daftar user: pencarian `q` bekerja, **tidak ada `password_hash`** di respons;
    detail user benar (email, `orders_total`); user tak ada → 404; id bukan
    UUID → 400; statistik platform bekerja.
- **2FA TOTP (alur penuh, kode dari pyotp terhadap secret asli):**
  - Login admin tanpa TOTP → `totp_setup_required=true`; route admin → 403
    dengan pesan menyebut 2FA.
  - Setup → `otpauth_url` valid; verify-setup kode salah → 401, kode benar →
    200 + **10 kode pemulihan**; secret di DB **terenkripsi** (bukan plaintext).
  - Login baru → `totp_required=true`; sesi password-only → 403; verify kode
    salah → 401, benar → 200; **sesi admin ≤ 8 jam** (dicek `expires_at` di DB).
  - Kode pemulihan: pakai pertama → 200, status menunjukkan 9 tersisa, pakai
    kedua kali → 401.
  - Disable: password salah → 401, benar → 200; sesi langsung kehilangan akses
    admin (403); setup ulang dari sesi yang sama bekerja.
  - Customer mencoba `/totp/setup` → 403 "hanya admin/support".
- **Empat mata refund:** A ajukan → pending; pengajuan ganda pending → 409;
  A menyetujui sendiri → **403**; B menyetujui → executed, order `refunded`,
  payment `refunded`, undangan terbit → `suspended`; decide kedua → 409.
- **Empat mata aktivasi manual (late success):** order expired + pembayaran
  sukses → A ajukan → B menolak → order tetap `expired`; A ajukan lagi → B
  menyetujui → order `fulfilled`; daftar aksi `status=executed` ≥ 2; audit
  `admin.order_action.executed` ≥ 2.
- **Unsuspend WA:** tidak tersuspensi → 409; tersuspensi → 200; kedua kali →
  409; audit `admin.wa.unsuspended` tercatat.
- **Fail-closed production (3 kasus, server menolak start):** tanpa
  `ADMIN_TOTP_KEY` → error eksplisit; dengan kunci valid tapi `WA_PROVIDER=stub`
  → ditolak; `MAIL_PROVIDER=stub` → ditolak.
- **Staging (review dokumen, bukan deploy):** `docs/deployment.md` lengkap dan
  konsisten dengan kode (nama env, aturan fail-closed, kewajiban worker,
  promosi admin via SQL, peran backup). Unit systemd konsisten (user `saas`,
  `APP_MODE=worker` override, hardening, batas memori). Caddyfile satu origin
  dengan urutan `handle` yang benar (API/undangan/media sebelum fallback SPA).
  Skrip backup: `pg_dump -Fc`, retensi, verifikasi `pg_restore -l`, tidak
  mencatat DSN.

## Temuan bernomor

- **QA-ADM-01 (RENDAH) — `limit`/`offset` diabaikan di SEMUA endpoint list
  admin.** `GET /v1/admin/users`, `/v1/admin/audit-logs`, dan
  `/v1/admin/order-actions` selalu mengembalikan 20 baris pertama apa pun nilai
  `limit`/`offset` (total keseluruhan tetap benar). Reproduksi 2× di dua DB
  berbeda: DB pertama — users `limit=1` → 17 item (total 17), audit-logs
  `limit=1` → 20 item (total 89); DB kedua — users `limit=1`/`limit=2&offset=2`
  → tetap 6/6, audit-logs `limit=1` → 9/9. Filter `q` bekerja normal, jadi
  query string memang ter-parse — akar masalahnya: ketiga input memakai struct
  tertanam `paginationInput` (`internal/admin/handlers.go`), dan field dari
  struct tertanam itu tidak ter-bind oleh huma (bandingkan endpoint lain —
  orders/invitations/blast — yang mendeklarasikan `Limit` sejajar dan
  paginasinya terbukti bekerja di sprint sebelumnya). Dampak: admin tidak bisa
  melihat data di luar 20 baris pertama lewat list (pencarian `q` masih bisa
  menemukan user tertentu); tidak ada kebocoran data dan total benar. Saran:
  deklarasikan `Limit`/`Offset` sejajar di ketiga input (atau perbaiki binding
  struct tertanam) + uji regresi `limit=1` → 1 item.
- **QA-ADM-02 (RENDAH, dokumen) — §9 deployment.md mendahului UI.** Dokumen
  memandu admin "login di dashboard → buka Pengaturan/Keamanan → setup TOTP
  (scan QR)", tetapi belum ada UI admin/TOTP di dashboard (endpoint API-nya
  lengkap dan terverifikasi; Dimas sendiri mencatat frontend admin belum
  dibangun). Sampai UI ada, setup TOTP admin pertama hanya bisa lewat API.
  Terkait kecil: komentar di `backup-postgres.sh` merujuk "deployment.md §9"
  untuk salinan off-site, padahal isinya ada di §8 dan §12.

## Tidak diuji (di luar sprint)

Deploy nyata ke VPS (menunggu host + domain owner), `caddy validate` dengan
biner Caddy asli (tidak ada di VM — tercantum di deployment.md §7), provider
WA/email nyata, Duitku sandbox asli, uji beban.

## Kebersihan

Kode tidak diubah; PostgreSQL 5433 tidak dimatikan; DB dev tidak disentuh;
semua proses QA (API :18084, proxy TLS :18443, fake Duitku :18099) dimatikan
dan port dibebaskan; DB scratch (`saas_undangan_qa_admin`,
`saas_undangan_qa_admin2`, `saas_undangan_admin`) dihapus.
