# Spot-check Perbaikan QA-ADMUI-01..03 — Verdict: LULUS

**QA:** Nadia · **Tanggal:** 2026-12-08 (dini hari) · **Kode tidak diubah.**

## Cara verifikasi (bukan mengulang klaim Bima)

Binary API segar dari source saat ini (`go build`), migrasi 00001→00013 dari
DB kosong ke scratch DB sendiri (`saas_undangan_spot_admui`, sudah dihapus),
worker River sendiri, dashboard build segar + preview :4175 (proxy ke API
:18092), harness jsdom buatan sendiri (baru, sementara di
`scripts/qa-spot/`, sudah dihapus). Akun QA baru `admin-spot2-qa@contoh.id`
(dipromosikan ke admin via SQL).

- **QA-ADMUI-01 — LULUS.** Setup TOTP di jsdom tanpa canvas (QR gagal
  deterministik: `HTMLCanvasElement's getContext() not implemented`): tidak
  ada error "Gagal memulai setup 2FA."; peringatan "Kode QR tidak bisa
  dirender di perangkat ini" tampil; secret + tautan otpauth tampil sebagai
  teks masing-masing dengan tombol Salin; form kode 6 digit tampil; kode
  TOTP dihitung dari secret yang tampil di DOM → setup selesai ("2FA
  aktif." + kode pemulihan) → "Lanjut ke Panel Admin" → panel terbuka
  dengan statistik. 12/12 cek fase 2 lulus.
- **QA-ADMUI-02 — LULUS.** Komentar header `UsersTab.svelte` kini menulis
  paginasi server-side "sudah ditegakkan di endpoint list admin (diperbaiki
  QA-ADM-01)" — frasa basi "mengabaikan limit/offset" sudah tidak ada.
- **QA-ADMUI-03 — LULUS.** Setelah disable 2FA (konfirmasi password) dan
  **tanpa reload**: pesan sukses "2FA dinonaktifkan." tetap terlihat di atas
  gerbang; gerbang setup TOTP tampil lagi; statistik admin dan tab
  Pengguna/Pengajuan/Audit Log tidak lagi tampil. Konfirmasi server-side:
  `totp.status.enabled=false` dan sesi baru tanpa 2FA → `GET
  /v1/admin/stats` **403**. 4/4 cek fase 3 lulus.

## Catatan proses (bukan cacat produk)

- Run pertama harness (akun `admin-spot-qa`) gagal di fase 3 karena limiter
  auth per IP (burst 5, isi ulang 1/6 dtk): `POST /v1/auth/totp/disable`
  dijawab **429** — terlihat di log API. Itu perilaku keamanan yang benar;
  UI menampilkan error 429 sebagaimana mestinya. Run ulang dengan akun baru
  + jeda antar panggilan auth (8–12 dtk) lulus penuh. Satu cek API terakhir
  di run ulang sempat 429 lagi (`totp/status` tepat setelah disable) —
  dikonfirmasi ulang setelah jeda 20 dtk: `enabled=false`, stats 403.
- `npm run check` 0 error 0 warning; `npm run build` bersih (JS 254,12 KB /
  gzip 81,61 KB). Tanpa error JS di semua alur.

## Kebersihan

Kode tidak diubah; PostgreSQL 5433 tidak dimatikan (sudah dipulihkan
Coordinator sebelum QA); scratch DB dihapus; API/worker/preview QA
dimatikan; skrip harness sementara dihapus; DB dev tidak disentuh.

## Verdict

**LULUS — sprint UI Panel Admin resmi ditutup.**
