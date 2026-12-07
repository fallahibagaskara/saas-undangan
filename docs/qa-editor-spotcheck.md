# Spot-check Perbaikan QA-EDT-01..04 — Laporan Nadia

**Tanggal:** 2026-12-07 ~23:30–23:40 WIB
**Verdict: LULUS — sprint editor resmi ditutup.**
**Kode tidak diubah.**

## Cara verifikasi (independen, bukan mengulang klaim Dimas)

- Binary API **segar dibangun dari source saat ini** (`go build`, `/tmp/spotcheck_edt/api`), migrasi 00001→00011 dari DB kosong ke DB scratch sendiri (`saas_undangan_spot_edt`, sudah dihapus lagi), Duitku palsu + harness HTTP baru buatan sendiri (`/tmp/spotcheck_edt/spotcheck.py`, 34 cek).
- **34/34 cek lulus.** Koroborasi: `go test ./...` penuh terhadap DB scratch kedua (`saas_undangan_spot_edt2`, sudah dihapus) — semua paket lulus, termasuk 3 flow test env-gated (auth, payments, invitations).
- PostgreSQL 16.9 di 127.0.0.1:5433 tidak dimatikan; DB `saas_undangan`/`saas_undangan_fix` tidak disentuh; proses API/fake QA sudah dimatikan; port dibebaskan.

## QA-EDT-01 (SEDANG, blocker rollback) — LULUS

Reproduksi persis skenario laporan QA editor, dari nol:
- Undangan v1 terbit **tanpa `musicUrl` + acara resepsi tanpa `mapsUrl`** → publish v1 200, snapshot memuat kutipan v1.
- `PUT /data` dengan `musicUrl: ""` dan `mapsUrl: ""` (resepsi) eksplisit → **200**; `GET /data` membuktikan key kosong **hilang** (bukan tersimpan `""`), sementara `mapsUrl` akad https dipertahankan.
- `musicUrl` http tetap **ditolak** — normalisasi tidak melemahkan validasi.
- Ubah kutipan → publish v2 200 (snapshot memuat kutipan v2) → `POST .../versions/1/rollback` → **200**; snapshot pasca-rollback kembali ke kutipan v1 (kutipan v2 hilang); daftar versions [1, 2, 3] — rollback tercatat sebagai versi baru, bukan menimpa.

## QA-EDT-02 (rendah) — LULUS

- `GET /v1/themes` (authed) → 200, memuat Arunika & Siger Emas; tanpa sesi → 401.

## QA-EDT-03 (rendah) — LULUS

- Media reserve → upload → confirm `ready` → `GET /v1/invitations/{id}/media` memuat aset tadi; user lain → 404.

## QA-EDT-04 (rendah) — LULUS

- Buat tamu → token lama mempersonalisasi snapshot → `POST .../guests/{id}/reissue` → 200 + token baru (berbeda) → token lama **mati** (snapshot tanpa personalisasi) → token baru mempersonalisasi → daftar tamu & hitungan DB tetap **1** (tidak ganda) → reissue oleh user lain → 404.

## Catatan (bukan temuan)

- 8 cek "gagal" pada run pertama harness saya murni artefak probe: (a) form callback kehilangan field `amount`/`reference` dan memakai nama field order yang salah (`merchant_order_id` vs `public_code`); (b) payload reserve media memakai field `kind`/`filename` yang tidak ada di kontrak dan membaca `id` padahal respons memakai `asset_id`; (c) id tamu dibaca dari respons create padahal ada di daftar tamu. Setelah harness diperbaiki, **34/34 lulus**. Bukan cacat produk.
- `go test ./...` lulus penuh — tanpa regresi sprint lama.

## Yang tidak diuji (tetap di luar sprint ini)

R2 live + purge Cloudflare (tanpa kredensial), transkode video, Turnstile, uji beban, klik-unggah media di browser sungguhan.
