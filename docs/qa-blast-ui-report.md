# QA Sprint UI Dashboard WA Blast + QR Check-in — Laporan Nadia

**Tanggal:** 2026-12-08 ~00:36 WIB
**Verdict: LULUS DENGAN CATATAN** (1 temuan rendah, tidak ada blocker)

## Metode (verifikasi sendiri, bukan mengulang klaim Bima)

- Binary API **segar dari source saat ini** (`go build` ulang), migrasi 00001→00012
  ke DB scratch sendiri (`saas_undangan_qa_blastui`, sudah dihapus), fake Duitku
  Python sendiri di :18099, API :18083 + worker River, dashboard build segar
  (`npm run build` + `npm run check`) disajikan lewat `vite preview` :4174
  dengan `VITE_API_TARGET` ke API saya.
- Harness setup + UI (jsdom, bundle build) **ditulis baru oleh saya**
  (`/tmp/qa-blastui/` — setup.py, ui-verify.mjs): 2 akun QA sendiri
  (Tingkat 2 + Tingkat 1), order lunas via callback palsu, undangan otomatis,
  4 tamu T2 (2 nomor valid, 1 duplikat, 1 tanpa nomor), 1 tamu T1, RSVP Budi
  via endpoint publik, 1 rekening amplop di data undangan.
- **Build & check bersih:** `npm run build` sukses (JS 221,95 KB / gzip
  73,71 KB), `npm run check` 0 error 0 warning.
- **Total probe UI: 63/63 lulus** (setelah artefak probe diperbaiki, lihat
  catatan) + **18/18 cek API setup** + **regresi editor 8/8**.

## Yang terverifikasi

### 1. WA Blast (T2) — 27/27
- Kuota tampil dari data nyata: **100 / 100**, paket Tingkat 2.
- Estimasi penerima sesuai aturan server: segmen Semua = **2 tamu**
  (2 nomor valid, 1 tanpa nomor, 1 duplikat); Belum RSVP = 2 (Ani + Cici;
  Budi sudah RSVP); Belum check-in = 2.
- Pratinjau template memakai nama tamu + mempelai + tanggal nyata
  ("Halo Cici Lestari, Sela & Dimas mengundangmu…", 20 Juni 2026) dan nama
  template `undangan_invitation`; EN tampil di T2 ("Hi Cici Lestari…").
  **Isi 8 template di `blast.ts` byte-identik dengan `templates.go` server.**
- Peringatan mode uji (stub) tampil. Konfirmasi 2 langkah berfungsi.
- Kirim blast → riwayat bertambah, setelah worker proses: **2 terkirim,
  0 gagal, 2 dilewati**, status Selesai; kuota jadi **98 / 100**.
- Detail blast menampilkan nomor Budi + Ani dengan status per penerima.
- Opt-out Ani via UI tercatat; **efek server-side terverifikasi terpisah:**
  blast berikutnya hanya kirim 1 (Budi), dilewati 3 (Ani opt-out + duplikat
  + tanpa nomor). Opt-out bersifat global per nomor (terbukti saat harness
  memakai ulang nomor yang sama — lihat catatan).
- Tanpa error JS.

### 2. QR Check-in (T2) — 17/17
- Ringkasan **0 / 4 sudah check-in**, daftar 4 tamu, tombol Buat QR.
- Modal QR: **SVG data URL** (tajam, tanpa Canvas API), payload
  `…/checkin?t=<32 hex>`, peringatan sekali tampil.
- Check-in manual (tempel payload) → "Budi Santoso berhasil check-in",
  hitungan **1 / 4**; pindaian kedua idempoten ("sudah check-in sebelumnya").
- Regenerate QR → payload baru; **token lama mati (404)**; token baru valid
  (`already_checked_in=true`).
- "Salin tautan undangan" (reissue) → tautan baru tampil sekali +
  peringatan token sekali tampil; tamu tetap 1 (tidak ganda).
- Tanpa error JS.

### 3. E-Angpao / Hadiah — 6/6 + Beranda 3/3
- Kartu Beranda: **"1 rekening amplop terdaftar"** (data nyata, bukan
  placeholder). Halaman Hadiah: rekening **BCA 1234567890 a.n. Sela Ayu
  Lestari** + tombol Salin; Gift Registry jujur **"Segera hadir"**.
- Tanpa error JS.

### 4. Gate paket Tingkat 1 — 8/8
- Blast: opsi **EN disabled** + hint "Bahasa Inggris terkunci"; kuota
  **25 / 25** tampil.
- QR: kartu terkunci "Fitur ini tidak termasuk paket Tingkat 1. QR check-in
  tersedia mulai Tingkat 2…"; **tidak ada tombol Buat QR**.
- Tanpa error JS.

### 5. Perubahan server aditif sprint ini + regresi
- `GET /v1/invitations/{id}/guests` mengembalikan **`phone`** (E.164);
  `GET /v1/packages` mengembalikan **`id`** paket — keduanya terverifikasi
  live. Field lama tidak hilang (paket: code/name/price_idr/limits lengkap
  incl. `wa_blast_quota: 100` T2; tamu: id/name/phone/created_at).
- Guard route: tamu tanpa sesi diarahkan ke login (2/2).
- Regresi editor: 5 tab (Data/Section/Tamu/Media/Terbitkan) + pratinjau Go
  ("Ukuran HTML") tampil; data mempelai/venue/rekening ada di nilai form
  (brideName=Sela, groomName=Dimas, venue, holder rekening); tanpa error JS.
  (Satu probe awal "gagal" murni artefak: nama ada di nilai input, bukan
  textContent — sama seperti catatan QA editor sebelumnya.)

## Temuan

### QA-BLASTUI-01 (RENDAH, satu-satunya) — Alert "Blast dibuat" menampilkan angka saat pembuatan
- **Bukti:** `POST /v1/invitations/{id}/blast` mengembalikan blast dengan
  status `queued`, `sent_count: 0` (worker memproses asinkron ~1 detik
  kemudian). UI menampilkan angka itu apa adanya:
  **"Blast dibuat: 0 terkirim, 0 gagal, 2 dilewati · status Antre."**
  Pengguna yang baru mengirim melihat "0 terkirim" yang terbaca seperti
  gagal. Angka benar baru muncul setelah menekan Segarkan riwayat; alert
  itu sendiri tidak pernah diperbarui (`lastResult` statis).
- **Dampak:** rendah — tidak ada data hilang, kuota tercatat benar
  (98/100), riwayat setelah refresh benar. Murni kebingungan sesaat.
- **Saran:** ubah teks alert menjadi "Blast dibuat dan sedang diproses —
  segarkan riwayat untuk melihat hasil", atau poll status blast sampai
  `done`/`partially_failed` lalu perbarui angka alert.

## Tidak diuji (di luar sprint / menunggu prasyarat)
- Klik-unggah media di browser sungguhan (jsdom tidak bisa file picker) —
  alur API + validasi klien sudah terverifikasi di sprint sebelumnya.
- BSP WhatsApp nyata + persetujuan template Meta (masih stub; panel sudah
  memperingatkan ini).
- Beli paket end-to-end → redirect Duitku (API dev tanpa env `DUITKU_*` →
  503 "pembayaran belum dikonfigurasi"; konfigurasi, bukan bug UI).

## Catatan harness (bukan cacat produk)
- Template pratinjau memakai tamu pertama yang punya nomor **dalam urutan
  daftar API** (Cici), bukan Budi — perilaku benar; ekspektasi awal saya
  yang salah.
- Segmen "Belum RSVP" = 2 tamu (Ani + Cici): Cici dihitung layak karena
  duplikasi nomor hanya dihitung di dalam segmen; Budi tidak ada di segmen
  itu. Konsisten dengan server.
- Opt-out bersifat **global per nomor**: harness saya yang memakai ulang
  nomor yang sama antar run ikut ter-opt-out dari run sebelumnya. Setup
  diperbaiki memakai nomor unik per run; efeknya sekaligus membuktikan
  opt-out persisten dan global.
- Beberapa "gagal" awal murni artefak probe (race baca riwayat sebelum
  refresh, `window.confirm` vs `confirm()` global di jsdom, multi-dom
  dalam satu proses Node) — semuanya diperbaiki di harness, bukan di produk.

## Kebersihan
- Kode **tidak diubah** (skrip harness sementara di `scripts/` sudah
  dihapus — hanya `smoke-test.mjs` + `smoke-blast-qr.mjs` yang tersisa).
- PostgreSQL 5433 tidak dimatikan; DB `saas_undangan` /
  `saas_undangan_fix` / `saas_undangan_admin` tidak disentuh; DB scratch
  dihapus; semua proses QA (API :18083, worker, fake Duitku :18099,
  preview :4174) dimatikan; API dev :18080 tetap jalan (healthz 200).
