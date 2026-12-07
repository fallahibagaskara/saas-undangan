# QA Sprint UI Panel Admin Dashboard — Verdict: LULUS DENGAN CATATAN

**QA:** Nadia · **Tanggal:** 2026-12-08 (dini hari) · **Kode tidak diubah.**

## Cara verifikasi (bukan mengulang klaim Bima)

Laporan akhir Bima hilang karena restart runtime, jadi verifikasi dilakukan dari
kode + perilaku langsung:

- Binary API segar dari source saat ini (`go build`), migrasi 00001→00013 dari
  DB kosong ke scratch DB sendiri (`saas_undangan_qa_admui`, sudah dihapus),
  fake Duitku Python buatan sendiri, worker River sendiri, dashboard build segar
  + preview di :4173 dengan proxy ke API :18090.
- Data uji nyata: 29 user, 3 order lunas (Tingkat 2, via callback palsu),
  2 undangan terbit, 3 tamu, blast stub done 3/3 terkirim, 1 pengajuan refund
  pending, 1 user tersuspensi WA.
- Harness UI jsdom buatan sendiri (mengikuti pola `scripts/smoke-test.mjs` repo,
  sementara di `scripts/qa-admui/`, sudah dihapus): login via API + cookie
  manual (cookie `__Host-sid` Secure tidak dikirim urllib/jsdom lewat http
  polos — perilaku benar), TOTP dihitung dari secret di Node.
- Koroborasi: `go test ./...` penuh di scratch DB kedua — **semua paket lulus**
  (httpapi 55,7 dtk, termasuk 5 flow test env-gated).

## Hasil per item

1. **Build & check bersih** — `npm run check` 0 error 0 warning; `npm run build`
   bersih (JS 253,08 KB / gzip 81,39 KB, hash bundle sama dengan build Bima).
2. **Guard** — tamu buka `/` → halaman login; customer buka `/admin` →
   dialihkan ke Beranda (tanpa kilatan Panel Admin, tanpa kartu "Tidak ada
   akses"); admin/support masuk. Tanpa error JS.
3. **Statistik** — angka persis dari data nyata: 29 Pengguna, 3 Order lunas,
   2 Undangan terbit, 3 Pesan blast terkirim, 1 Pengajuan menunggu. Setelah
   refund dieksekusi, statistik ikut berubah nyata (2 lunas, 1 terbit,
   0 pengajuan) — bukan angka statis.
4. **Daftar user** — cari `customer-qa` → "Menampilkan 1 dari 1 pengguna";
   paginasi halaman 1 → "20 dari 29", halaman 2 → "9 dari 29" (**perbaikan
   QA-ADM-01 terbukti lewat UI**). Detail tampilkan order (label Indonesia
   "Aktif" untuk fulfilled), undangan, blast; **buka suspensi WA** (konfirmasi
   2 langkah) → pesan sukses + status berubah Aktif + tercatat di audit log
   (`admin.wa.unsuspended`, ditemukan lewat filter Audit Log).
5. **Audit log** — filter action + paginasi bekerja; entri unsuspend ditemukan.
6. **Pengajuan empat mata** — pengajuan refund pending tampil; sebagai pengaju
   (admin-qa) tombol Putuskan **tidak ada**, tampil penjelasan "Ini
   pengajuanmu — kamu tidak bisa menyetujuinya sendiri (empat mata)".
   Sebagai admin lain (admin2-qa): tombol Putuskan ada → "Ya, setujui &
   eksekusi" → pesan sukses; efek server-side terverifikasi di DB: order
   `refunded`, payment `refunded`, undangan `suspended`, action `executed`,
   audit `admin.order_action.requested` + `admin.order_action.executed`.
7. **TOTP** — alur verify lewat UI lulus untuk support (setup via API dulu,
   lihat QA-ADMUI-01) dan admin (secret dari API): kode 6 digit → Panel Admin
   terbuka. **Disable via tab Keamanan** lulus: konfirmasi password → pesan
   sukses; setelah reload, gerbang setup TOTP muncul lagi dan data admin lama
   tidak tampil; via API: `totp.status.enabled=false`, sesi baru tanpa 2FA →
   `GET /v1/admin/stats` **403**.
8. **Regresi** — Beranda customer tampilkan data nyata (paket Tingkat 2
   Rp 299.000, 4 tamu, checklist 4/5); tanpa error JS di semua alur.
9. **Gate peran server-side** — support baca 200, mutasi 403 (unsuspend +
   request-action); customer 403; anonim 401.

## Temuan

- **QA-ADMUI-01 (RENDAH) — Setup TOTP via UI gagal total bila render QR gagal.**
  `TotpGate.startSetup()` memanggil `QRCode.toDataURL()` di dalam blok try
  yang sama dengan pengambilan secret; bila render QR gagal, error ditangkap
  dan UI menampilkan "Gagal memulai setup 2FA." — padahal secret sudah
  didapat dari server, dan template hanya menampilkan secret di cabang
  `{:else if setupQr}`, sehingga pengguna tidak bisa melanjutkan setup sama
  sekali. Reproduksi deterministik di jsdom (tanpa canvas):
  `HTMLCanvasElement's getContext() not implemented`. Di browser sungguhan
  canvas ada sehingga alur normal jalan, tetapi setup 2FA — alur keamanan
  kritis — tidak boleh punya satu titik gagal seperti ini. Saran: tampilkan
  secret + input kode begitu `setupSecret` terisi (QR opsional, dengan
  catatan bila QR gagal), atau bungkus `toDataURL` dalam try terpisah.
  Verifikasi setup TOTP tetap tercakup lewat API (setup + verify-setup +
  kode pemulihan lulus); alur verify lewat UI lulus.
- **QA-ADMUI-02 (RENDAH, dokumen) — Komentar basi di `UsersTab.svelte`.**
  Komentar header masih menulis "Server mengabaikan limit/offset di endpoint
  list admin (QA-ADM-01)" — padahal QA-ADM-01 sudah diperbaiki dan paginasi
  terbukti bekerja lewat UI (halaman 2 → 9 dari 29). Perbarui komentarnya.
- **QA-ADMUI-03 (RENDAH) — Setelah disable 2FA, tab admin tetap menampilkan
  data yang sudah dimuat sampai reload.** Pesan sukses menyatakan "Panel Admin
  tertutup sampai kamu mengaktifkan 2FA lagi", tetapi `Admin.svelte` tidak
  me-reset `verified` sehingga statistik + tab-tab tetap terlihat (dengan
  data yang sudah dimuat di sesi ini) sampai halaman dimuat ulang. Server
  tetap menegakkan 403 pada panggilan API baru, jadi tidak ada kebocoran
  data — hanya klaim UI yang tidak langsung benar. Saran: setelah disable
  berhasil, set `verified=false` (atau arahkan ulang ke gerbang) agar panel
  langsung tertutup.

## Catatan proses (bukan cacat produk)

- Verifikasi admin2 sempat gagal 1× pada langkah verify TOTP, lalu lulus
  penuh saat diulang dan pada run debug yang identik. Kemungkinan besar
  interferensi rate limiter auth antar-proses QA yang berjalan berurutan
  (login + verify beruntun dari IP yang sama). Bukan cacat produk.
- Dua probe awal gagal karena artefak harness (timing muat Beranda 3,5 dtk;
  label status Indonesia "Aktif" bukan "fulfilled") — probe diperbaiki,
  produk benar.
- Server API dev :18080 sudah mati sebelum QA dimulai (restart runtime) dan
  **tidak** dinyalakan ulang — QA memakai binary segar + scratch DB sendiri
  di :18090. DB dev `saas_undangan` tidak disentuh.

## Tidak diuji

Deploy VPS nyata, `caddy validate` dengan biner asli, provider WA/email
nyata, Duitku sandbox asli, klik-unggah media di browser sungguhan
(jsdom tak bisa file picker).

## Kebersihan

Kode tidak diubah; PostgreSQL 5433 tidak dimatikan (sudah dipulihkan
Coordinator sebelum QA); kedua scratch DB dihapus; API/worker/fake
Duitku/preview QA dimatikan; skrip harness sementara dihapus dari
`scripts/qa-admui/`; DB dev tidak disentuh.
