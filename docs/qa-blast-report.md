# QA Sprint WA Blast + QR Check-in — Verdict: LULUS DENGAN CATATAN

**QA:** Nadia (independen) · **Tanggal:** 2026-12-08 00:01 WIB · **Kode:** tidak diubah
**Metode:** binary API segar dari source saat ini (`go build` bersih, `go vet` bersih,
`gofmt` bersih) + DB scratch sendiri (`saas_undangan_qa_blast`, dibuat & dihapus lagi)
+ Duitku palsu Python + harness HTTP Python buatan sendiri (`/tmp/qa-blast/spotcheck.py`,
`/tmp/qa-blast/list_check.py`) — bukan mengulang binary/harness Dimas.
`go test ./...` penuh dijalankan terhadap DB scratch saya (semua paket lulus,
`internal/httpapi` 44,8 dtk termasuk 4 flow test env-gated: auth, payments,
invitations, blast/QR).

## Yang terverifikasi sendiri

- **Migrasi 00001→00012 dari DB kosong bersih** ke v12 (binary `migrate` asli);
  seed paket 149/299/449rb + kuota blast 25/100/200.
- **Blast:** 4 tamu dipertimbangkan → 2 terkirim, 2 skipped (tanpa nomor + duplikat
  nomor) — skipped tidak makan kuota; status per pesan `sent` tepat 2 di DB,
  nomor terkirim A+B; finalisasi `done`.
- **STOP/opt-out:** opt-out B → blast berikutnya reserved=1, skipped=3; B tidak
  dikirim ulang (total provider 3 panggilan untuk 2 blast).
- **IDOR:** user lain GET detail blast → 404; POST blast ke undangan orang → 404;
  check-in dengan token undangan orang → 404.
- **QR check-in:** token 32 hex, payload memuat token; info `issued=true`;
  check-in pertama `already=false` + waktu terisi; check-in kedua idempoten
  (`already=true`, waktu sama); token salah → 404; regenerate → token baru
  berbeda, token lama mati (404); daftar check-in 1/4; DB hanya menyimpan
  hash SHA-256 token (bukan token mentah).
- **Gate paket:** QR di T1 → 403; blast EN di T1 → 403 (dual language).
- **Kuota + konkurensi:** 25 tamu T1, dua blast bersamaan → tepat 1 sukses (200)
  + 1 gagal (403); blast sukses final `done` dengan tepat 25 terkirim;
  blast berikutnya → 403 (kuota habis).
- **Circuit breaker:** cap harian tenant 4 (user sudah kirim 3) → blast 2 tamu
  dibuat (200) lalu final `partially_failed` (1 sent + 1 failed).
- **Suspensi:** enforcement terverifikasi independen — `wa_suspended_at` diset
  langsung di DB → blast berikutnya 403; dicabut → normal lagi. Pemicu
  otomatis (≥5 gagal & >50% → tersuspensi) terverifikasi lewat flow test repo
  yang saya jalankan ulang terhadap DB scratch saya (provider dipaksa gagal 6/6
  → blast `failed` + `wa_suspended_at` tercatat + blast berikutnya 403) —
  bukan lewat harness HTTP saya, karena stub LogStub tidak bisa dipaksa gagal
  dari luar.
- **Audit:** `wa.blast_created` ×4, `wa.opted_out` ×1 tercatat.
- **Log stub tidak bocor:** baris log `WA STUB` hanya memuat nomor + nama template
  + bahasa + jumlah parameter — nama tamu tidak muncul.
- **Fail-closed:** `WA_PROVIDER=bogus` → startup gagal ("belum didukung");
  `WA_PROVIDER=stub` di `APP_ENV=production` → startup gagal ("dilarang di
  production").
- **Endpoint daftar blast:** `GET .../blasts` → 200, 3 blast (terbaru dulu);
  tanpa sesi → 401.

## Temuan

- **QA-BLAST-01 (RENDAH):** `GET /v1/invitations/{id}/blasts` mengembalikan
  `total = len(items)` di halaman ini, bukan total keseluruhan blast undangan
  (`handlers.go`: `out.Body.Total = len(rows)`). Dashboard yang memaginasi
  akan salah menghitung halaman bila blast > limit. Saran: hitung total
  sebenarnya (query COUNT) atau dokumentasikan bahwa `total` adalah ukuran
  halaman.

## Tidak diuji

- BSP WhatsApp nyata + persetujuan template Meta (belum ada kredensial — gerbang
  pra-launch di `docs/wa-blast-activation.md`); webhook inbound STOP;
  uji beban blast besar; panel admin buka-suspensi (sprint Admin).

## Kebersihan

- Kode **tidak diubah**; PostgreSQL 16.9 di 127.0.0.1:5433 tidak dimatikan;
  DB `saas_undangan` / `saas_undangan_fix` tidak disentuh; DB scratch
  `saas_undangan_qa_blast` sudah dihapus; semua proses API/worker/fake QA
  dimatikan; tidak ada proses tersisa.
