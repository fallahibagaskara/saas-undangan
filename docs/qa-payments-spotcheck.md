# Spotcheck Perbaikan QA-PAY-01..05 — Sprint Order & Pembayaran Duitku

- **QA:** Nadia (QA/Reviewer)
- **Tanggal:** 7 Des 2026
- **Ruang lingkup:** verifikasi mandiri perbaikan atas temuan `docs/qa-payments-report.md`
  (QA-PAY-01..05) + QA-PAY-02 (migrasi 00006)
- **Kode diuji:** `~/workspace/saas-undangan/app/` — binary **dibangun ulang segar**
  dari source saat ini (`go build ./cmd/server`, 7 Des 2026 15:18 WIB);
  binary lama `/tmp/qatool/saas-api-fix` **tidak** dipakai. Kode tidak diubah.
- **Lingkungan:** Go 1.26.10, PostgreSQL 16.9 di 127.0.0.1:5433 (tetap jalan;
  tidak dimatikan, tidak diubah konfigurasinya), DB scratch
  `saas_undangan_spot2` (HTTP spotcheck) & `saas_undangan_spot3` (suite regresi)
  — keduanya **dibuat & dihapus kembali** setelah pengujian. DB
  `saas_undangan` dan `saas_undangan_fix` tidak disentuh.
- **Harness:** fake Duitku + skrip spotcheck milik QA sendiri di
  `/tmp/spotcheck_nadia/` (fake_duitku.py, spotcheck.py, helper DB dbq) —
  ditulis ulang, bukan memakai ulang harness Dimas/QA lama. Fake Duitku
  meniru kontrak POP + transactionStatus dan mendukung kegagalan
  createInvoice (QA-PAY-04).

## Verdict: LULUS — sprint Duitku resmi ditutup

Seluruh perbaikan QA-PAY-01..05 **terbukti berfungsi lewat reproduksi
mandiri** (HTTP terhadap binary asli + pengecekan langsung isi DB, bukan
mengulang klaim sprint dan bukan hanya membaca kode). Tidak ada temuan
tersisa yang menghalangi penutupan sprint. Satu catatan dokumen minor
(QA-PAY-02 video) di bawah — bukan cacat kode, bukan blocker.

---

## 1. Yang direproduksi sendiri (metode & hasil)

### 1.1 QA-PAY-01 — callback sukses yang re-query-nya sempat pending — LULUS

Skenario persis laporan QA (order tingkat-1 Rp 149.000), dijalankan lewat
HTTP terhadap binary segar + fake Duitku, dengan verifikasi isi DB:

| Langkah | Hasil observasi |
|---|---|
| Callback 00 saat `transactionStatus` = 01 | 200 `SUCCESS`; order tetap `pending_payment`; ledger mencatat kunci `REF:00:01` (1 baris) |
| Callback **identik** setelah status menjadi 00 | 200 `SUCCESS`; order **`fulfilled` lewat callback**; tepat 1 payment `success`; ledger 2 baris (`REF:00:01` + `REF:00:00`); audit `order.fulfilled` tepat 1 |
| Callback ketiga identik (re-query tetap 00) | 200 `SUCCESS`; tetap 1 payment sukses; ledger tetap 2 baris — dedup tetap bekerja |

Bukti fulfillment berasal dari callback, bukan rekonsiliasi: log API
menunjukkan urutan outcome `pending → processed → duplicate`, **0 baris
log rekonsiliasi** (worker River tidak dijalankan dalam mode API ini),
dan kunci ledger yang tercatat adalah kunci callback (`REF:00:00`),
bukan kunci `reconcile:`.

### 1.2 QA-PAY-03 — kegagalan bayar final mengakhiri order — LULUS

- Callback dengan re-query `02` → order **`cancelled`**, payment **`failed`**,
  audit `payment.failed` tepat 1 dan `order.cancelled` tepat 1.
- Late success setelahnya (re-query 00 + callback 00) → order **tetap
  `cancelled`**, payment tetap `failed` (bukan `success`), audit
  `payment.late_success` tepat 1. Tidak ada aktivasi senyap.

### 1.3 QA-PAY-04 — CreateInvoice gagal, tidak ada draft menggantung — LULUS

- Fake Duitku dipaksa gagal `createInvoice` (500) → `POST /v1/orders`
  membalas **502** `gagal membuat transaksi pembayaran`.
- DB: order gagal POP berstatus **`cancelled`**, payment-nya **`failed`**,
  audit `order.cancelled` tepat 1 (alasan kompensasi tercatat).
- `SELECT` langsung: **0 order `draft`** untuk user tersebut; `GET /v1/orders`
  juga tidak menampilkan draft.

### 1.4 QA-PAY-05 — deteksi unique-violation via kode SQLSTATE — LULUS (baca kode)

`isUniqueViolation` (`services/api/internal/payments/service.go:869-875`)
kini memakai `errors.As(err, &pgErr)` + `pgErr.Code == "23505"` (menembus
pembungkus `fmt.Errorf %w`). `grep` seluruh `services/`:
satu-satunya kemunculan string `23505` adalah kode itu sendiri dan
komentarnya — **tidak ada lagi** deteksi via substring pesan error.
Satu-satunya pemanggil adalah retry bentrok `public_code` (baris 239).

### 1.5 QA-PAY-02 — galeri seed (migrasi 00006) — LULUS

Migrasi dari DB kosong naik bersih 00001→00006 (termasuk
`00006_fix_tier2_gallery_assets.sql`). Seed terverifikasi lewat DB dan
`GET /v1/packages`: harga 149/299/449rb; `gallery_assets` **50 / 100 /
null** (tanpa batas) — sesuai resolusi yang didokumentasikan di
`docs/backlog.md`. Index unik `payments_success_per_order_uidx` ada.

### 1.6 Koroborasi: suite regresi Dimas terhadap source saat ini — PASS

`go test ./internal/httpapi/ -run TestPaymentsFlowEndToEnd -count=1`
terhadap DB scratch kosong `saas_undangan_spot3`: **PASS (9,51 dtk)** —
mencakup race 10× paralel, penolakan signature/nominal, re-query gagal
(502 tanpa ledger), rekonsiliasi, kedaluwarsa, dan OBS-01.

### 1.7 Kebersihan log

`merchantKey` uji **tidak muncul** di log API (grep: 0 kemunculan) selama
seluruh spotcheck.

---

## 2. Catatan tersisa (bukan blocker)

### QA-PAY-02-sisa — CATATAN (dokumen) — batas video tidak ter-encode di seed

PRD-v2 §3 menyebut galeri `50 / 100+1 video / tanpa batas wajar+3 video`,
tetapi seed hanya mengisi `gallery_assets` (50/100/null); kunci
`video_assets` bernilai NULL di semua tingkat. **Bukan cacat sprint ini:**
`grep` menunjukkan tidak ada kode (di luar migrasi) yang membaca kunci
limit galeri/video — penegakan limit adalah urusan sprint galeri/publish
berikutnya, dan `docs/backlog.md` sudah mendokumentasikan resolusi
QA-PAY-02 sebagai galeri saja. Perlu diselaraskan Laras/Coordinator saat
fitur galeri/video dibangun (tambahkan kunci limit video ke seed via
migrasi baru, atau perbaiki redaksi PRD).

---

## 3. Yang TIDAK diuji (tetap di luar jangkauan, sama seperti laporan QA)

- Duitku sandbox asli (kredensial belum ada): gerbang pra-launch
  `docs/duitku-activation.md` tetap berlaku — verifikasi ulang kontrak
  MD5 vs HMAC-SHA256 v2 sebelum customer pertama.
- Provider WA / email nyata (stub), beban di luar race 10×, worker River
  sebagai proses terpisah.
- QA-PAY-06 (selisih harga add-on "Dibuatkan Admin" 100rb vs 149rb) dan
  QA-PAY-02-sisa di atas adalah urusan dokumen, bukan kode.

---

*Catatan QA: seluruh pengujian memakai DB scratch yang sudah dihapus dan
instance lokal yang sudah dimatikan setelah pengujian. PostgreSQL 16.9 di
127.0.0.1:5433 tidak disentuh konfigurasinya dan tetap berjalan.*
