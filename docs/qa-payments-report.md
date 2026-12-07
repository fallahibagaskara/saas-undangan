# QA Sprint Order & Pembayaran Duitku — Laporan Verifikasi Mandiri

- **QA:** Nadia (QA/Reviewer)
- **Tanggal:** 7 Des 2026
- **Ruang lingkup:** PRD-v2 §5.3 + Lampiran A (aturan Duitku), security-review-v2 §3, laporan sprint Dimas (diringkas Coordinator), migrasi 00005, OBS-01/OBS-02
- **Kode diuji:** `~/workspace/saas-undangan/app/` (tidak ada kode yang diubah; seluruh pengujian memakai binary asli hasil `go build`, DB scratch, dan Duitku palsu harness QA di `/tmp/qatool/`)
- **Lingkungan:** Go 1.27.4, PostgreSQL 16.9 di 127.0.0.1:5433 (tetap jalan; tidak dimatikan), DB scratch `saas_undangan_qa_mig` & `saas_undangan_pay_qa` (dibuat & dihapus kembali setelah pengujian)

## Verdict: LULUS DENGAN CATATAN

Seluruh kriteria selesai PRD-v2 §5.3 yang dapat diuji tanpa kredensial Duitku asli **terbukti berfungsi** lewat verifikasi mandiri (bukan mengulang klaim sprint):
migrasi bersih dari kosong, flow test end-to-end PASS, idempotensi termasuk race 10× paralel, penolakan signature/nominal/format, re-query sebagai satu-satunya penentu status, fail-closed tanpa kredensial/pool worker, anti-IDOR seragam 404, dan RLS OBS-01 + fail-closed sesi OBS-02.

Satu temuan **sedang** yang wajib diperbaiki sebelum customer pertama (QA-PAY-01): callback yang re-query-nya masih pending menandai event sebagai sudah diproses, sehingga callback sukses identik berikutnya ditelan sebagai duplikat dan aktivasi hanya bergantung pada rekonsiliasi. Tidak ada kehilangan uang atau aktivasi ganda — tapi ada skenario penundaan aktivasi yang nyata dan dapat direproduksi. Dua temuan sedang lainnya sudah didokumentasikan sebelumnya (selisih galeri). Detail di bawah.

---

## 1. Yang diverifikasi sendiri (metode & hasil)

### 1.1 Migrasi 00005 dari DB kosong → v5 bersih — LULUS

- Perintah: binary asli mode `migrate` (`APP_MODE=migrate`) terhadap DB kosong `saas_undangan_qa_mig`.
- Hasil: goose naik 00001→00005 tanpa error; `goose_db_version` = 0–5 semua `is_applied=true`; migrasi River selesai.
- Seed paket terbaca dari DB: `tingkat-1` Rp 149.000 / `tingkat-2` Rp 299.000 / `tingkat-3` Rp 449.000; coret 199/399/599rb; `wa_blast_quota` 25/100/200; `active_months` 12/12/NULL (selamanya) — **cocok PRD-v2 §3**.
- RLS aktif di `account_tokens`, `login_counters`, `audit_chain_head`, `orders`; policy `orders_system_worker` (saas_worker) ada; index unik `payments_success_per_order_uidx` ada.

### 1.2 Flow test env-gated dari nol — PASS

- Perintah: `go test ./internal/httpapi/ -run TestPaymentsFlowEndToEnd -count=1` dengan tiga DSN peran ke DB kosong `saas_undangan_pay_qa`.
- Hasil: **PASS (8,83 dtk)**. Mencakup: seed paket, buat order → POP → `pending_payment`, IDOR antar-user, callback valid/duplikat/race 10× paralel, signature & nominal & format desimal salah, re-query gagal (502, tanpa ledger, retry pulih → fulfilled), re-query 02 → payment failed, re-query 01 padahal resultCode 00 → tidak fulfill, rekonsiliasi (fulfill + expire), late success (tetap `expired`, audit `payment.late_success`), dan OBS-01 (RLS).
- Suite penuh: `go test ./...` PASS, `go build ./...` + `go vet ./...` bersih.

### 1.3 Uji HTTP spot dengan binary asli + Duitku palsu — LULUS

Server asli dijalankan di 127.0.0.1:18099 (DSN api + worker, kredensial Duitku uji `DTEST`, base URL ke Duitku palsu Python milik QA yang meniru kontrak POP/status/signature). Semua hasil di bawah adalah observasi langsung via curl/Python, bukan dari test Dimas:

| # | Uji | Harapan | Hasil |
|---|---|---|---|
| H-1 | `GET /v1/packages` | 3 paket, harga seed | ✅ 149/299/449rb |
| H-2 | Buat order dengan field `amount_idr: 1`, `price_idr: 1` di body | Ditolak / harga server | ✅ **422 `unexpected property`** (huma menolak field tak dikenal); order bersih berikutnya `amount_idr: 149000` dari server |
| H-3 | `GET /v1/orders/{id}` tanpa auth | 401 | ✅ 401 `belum login` |
| H-4 | IDOR: user2 GET order user1; list user2 | 404 seragam; list kosong | ✅ 404 `order tidak ditemukan`; list total 0, tidak memuat order user1 |
| H-5 | `POST /v1/orders` dengan `Origin: https://evil.example` | 403 | ✅ 403 |
| H-6 | Callback signature salah (`000…0`) | 400, order tetap pending | ✅ 400 |
| H-7 | Callback nominal salah (149001, signature sah) | 400 | ✅ 400 |
| H-8 | Callback amount desimal `149000.00` (signature sah atas string itu) | 400 | ✅ 400 |
| H-9 | Callback resultCode 00 tapi re-query status 01 | 200, order **tetap pending** | ✅ 200 `SUCCESS`, status `pending_payment` (badan callback bukan bukti bayar) |
| H-10 | Callback valid (re-query 00) | 200, fulfilled tepat 1× | ✅ 200, `fulfilled`/`success`, tepat 1 payment sukses |
| H-11 | Callback duplikat identik | 200, tetap 1 fulfillment | ✅ 200, tetap 1 |
| H-12 | Callback valid + header `Origin` jahat | Lolos originCheck (pengecualian), diproses via signature | ✅ 200 (pengecualian bekerja sebagaimana dirancang) |
| H-13 | Re-query gagal (fake 500) | 502, order pending, **tanpa baris ledger** | ✅ 502; ledger 0 baris; retry setelah pulih → 200 fulfilled |
| H-14 | Body callback >64 KiB | Ditolak sebelum diproses | ✅ 400 `form tidak dapat di-parse` |
| H-15 | `GET /v1/payments/callback` | 405 | ✅ 405 |

Audit tercatat untuk penolakan: `payment.callback.signature_failed` ×4, `payment.callback.amount_mismatch` ×3 pada DB uji. `merchantKey` uji **tidak muncul** di log API (`grep` log: bersih).

### 1.4 OBS-01 — RLS tabel layanan — LULUS (uji spot langsung)

| Peran | `account_tokens` | `login_counters` | `audit_chain_head` | `orders` |
|---|---|---|---|---|
| `saas_api` | ✅ SELECT ok (4 baris) | — | — | — |
| `saas_worker` | ❌ `permission denied` (42501) | ❌ `permission denied` (42501) | ✅ SELECT ok | ✅ SELECT ok |

Catatan: penolakan worker di sini ditegakkan GRANT (tidak ada grant SELECT), dengan RLS sebagai lapis kedua (tidak ada policy untuk worker) — sesuai desain migrasi 00005.

### 1.5 OBS-02 — Fail-closed sesi — LULUS (uji yang ada)

- `TestIssueSessionFailClosedOnDBDown` + `TestIssueSessionRequiresPool` dijalankan ulang: **PASS**.
- Baca kode: pembuatan sesi + penegakan batas 5 sesi dalam satu transaksi, maks 3 percobaan; gagal total → 500 tanpa cookie. Tidak diuji dengan mematikan DB sungguhan (terlalu berisiko untuk cluster bersama); test unit yang ada sudah mensimulasikan DB mati dan lulus.

### 1.6 Pengecualian `originCheck` untuk callback — LULUS (sempit)

- Kode: pengecualian hanya bila `r.URL.Path == "/v1/payments/callback"` (persis).
- Uji HTTP: `POST /v1/orders` form-urlencoded → **415**; `POST /v1/payments/callbackx` → **415**; `POST /v1/payments/callback/` → **415** (ditolak `originCheck` sebelum routing — bukan 404 — membuktikan jalur mirip tidak lolos pengecualian).
- Callback tanpa kredensial Duitku → **503**; callback dengan Duitku tapi tanpa pool worker → **503**; create order tanpa Duitku → **503**; `GET /v1/packages` tetap 200 di instans tanpa Duitku (katalog publik tidak ikut mati).

---

## 2. Temuan

### QA-PAY-01 — SEDANG — Callback sukses ditelan sebagai duplikat bila callback sebelumnya re-query-nya pending

**Reproduksi (dilakukan 2×, konsisten):**
1. Buat order tingkat-1 (`SU-20261207-2e2c922d3e4e`, Rp 149.000).
2. Kirim callback sah (`resultCode=00`, `reference=REF-<pub>`, signature benar) saat `transactionStatus` masih mengembalikan `01` (pending).
   → Respons 200 `SUCCESS`; order tetap `pending_payment`; ledger mencatat event `REF-<pub>:00` sebagai **processed**.
3. Setelah status Duitku menjadi `00`, kirim callback **identik** (reference & resultCode sama, signature sah).
   → Respons 200 `SUCCESS`, **tetapi order tetap `pending_payment`** — `InsertWebhookEvent` mengembalikan duplikat kunci event (`reference:resultCode`), jalur `OutcomeDuplicate` langsung kembali tanpa re-query.
4. Buktinya di DB: hanya ada 1 baris ledger `REF-<pub>:00` (`processed=true`); order baru `fulfilled` setelah callback dengan **reference berbeda** (`REF2-<pub>`) dikirim — tepat 1 payment sukses.

**Dampak:** bila ada jeda konsistensi sesaat antara callback Duitku dan API `transactionStatus`-nya (resultCode 00 sudah terkirim, status API masih 01), callback sukses berikutnya tidak akan pernah mengaktivasi order — satu-satunya jalan aktivasi adalah rekonsiliasi River (order >10 menit + jalan 15 menit ≈ tunda sampai ~25 menit; bila River mati, tertunda tanpa batas). Duitku tidak akan mengulang karena kita sudah membalas `SUCCESS`. Tidak ada kehilangan uang dan tidak ada aktivasi ganda; ini keterlambatan aktivasi, bukan kehilangan pembayaran.

**Perbaikan yang disarankan (pilih satu, murah):** (a) kunci ledger menyertakan hasil re-query (`reference:resultCode:statusCode`), atau (b) outcome `pending` dari re-query **tidak** menandai event sebagai processed secara terminal — izinkan pemrosesan ulang event yang sama bila outcome sebelumnya bukan final, atau (c) pada `OutcomeDuplicate`, re-query ulang bila order masih `pending_payment` dan event terakhirnya ber-outcome pending. Tambahkan kasus uji regresi: callback 00 → re-query 01 → callback 00 (reference sama) → re-query 00 → harus `fulfilled`.

### QA-PAY-02 — SEDANG (sudah didokumentasikan; bukan temuan baru) — Selisih galeri seed vs PRD-v2 §3

Seed 00005: galeri `50 / 50 / null` (tanpa batas wajar). PRD-v2 §3: `50 / 100 / 200` aset (+1/3 video). Selisih ini sudah dicatat di `docs/backlog.md` ("[SELISIH SUMBER — galeri]") dan mengikuti brief sprint + addendum Raka. **Tetap harus diselaraskan Laras/Coordinator sebelum launch** karena PRD adalah sumber kebenaran harga/fitur yang dilihat owner; sistem saat ini menegakkan angka brief, bukan angka PRD. Bukan cacat kode — cacat keselarasan dokumen.

### QA-PAY-03 — RENDAH — Payment gagal final tidak mengakhiri order

Callback dengan re-query `02` (gagal/dibatalkan/kedaluwarsa) menandai payment `failed`, tetapi order **tetap `pending_payment`** sampai kedaluwarsa 24 jam oleh rekonsiliasi. State machine PRD punya cabang `cancelled`, tetapi tidak ada transisi ke sana dari kegagalan bayar final. Dampak: riwayat order user menampilkan `pending` untuk transaksi yang sudah pasti gagal (membingungkan; user mungkin menunggu). Saran: transisi order → `cancelled` saat re-query final `02` (dengan audit `payment.failed`), atau dokumentasikan eksplisit bahwa `pending` sampai 24 jam adalah perilaku yang diinginkan.

### QA-PAY-04 — RENDAH — Order draft tertinggal bila CreateInvoice gagal

Bila `CreateInvoice` Duitku gagal (network/5xx), order tetap `draft` + payment `initiated`; tidak ada pembatalan langsung — draft dibersihkan job kedaluwarsa setelah 24 jam. Dampak kecil: order draft menumpuk di riwayat user. Saran (opsional): batalkan order dalam transaksi yang sama saat POP gagal, atau sembunyikan `draft` dari `ListOrders`.

### QA-PAY-05 — RENDAH — Deteksi unique-violation via substring pesan error

`isUniqueViolation` (`service.go`) mendeteksi pelanggaran unik dengan `strings.Contains(err.Error(), "23505")` — bergantung pada format pesan pgx, bukan kode SQLSTATE terstruktur (`pgconn.PgError.Code`). Hanya dipakai untuk retry `public_code` bentrok; dampak terbatas pada jalur yang sangat jarang. Saran: periksa `*pgconn.PgError` dan `Code == "23505"`.

### QA-PAY-06 — CATATAN (dokumen, bukan kode) — Selisih harga add-on "Dibuatkan Admin"

PRD-v2 §3 menulis Rp 100.000; addendum eksplorasi Viding (Raka) menaikkan menjadi Rp 149.000. Kode belum mengimplementasikan add-on, jadi tidak ada yang salah di sistem — hanya perlu diselaraskan di PRD sebelum add-on dibangun.

---

## 3. Yang TIDAK diuji (di luar jangkauan sprint ini)

- **Duitku sandbox asli** (kredensial belum ada): seluruh pengujian memakai Duitku palsu yang meniru kontrak dari dokumentasi + SDK resmi. Aktivasi sandbox wajib memverifikasi ulang kontrak (MD5 vs HMAC-SHA256 v2 — lihat `docs/duitku-activation.md`) sebelum customer pertama; ini gerbang pra-launch, bukan kegagalan sprint.
- **Provider WA / email nyata** (stub): di luar sprint ini.
- **Beban/konkurensi di luar race 10×**: tidak ada uji beban; rate-limit callback mengandalkan limiter umum 20/dtk + proteksi Cloudflare di production (belum ada).
- **River worker sebagai proses terpisah**: rekonsiliasi diuji lewat pemanggilan `Reconcile` langsung, bukan lewat worker River yang berjalan.

## 4. Ringkasan cek kriteria PRD-v2 §5.3

| Kriteria | Hasil |
|---|---|
| Pembayaran sandbox 4 keluarga metode mengaktifkan tepat 1× meski callback berulang/berlomba | ✅ (via fake Duitku; 4 keluarga metode adalah variasi Duitku, bukan jalur kode berbeda) |
| Callback signature salah / nominal tidak cocok ditolak, tercatat, ter-alarm | ✅ ditolak + tercatat di audit; alarm adalah gerbang operasional (belum ada sistem alarm) |
| Status order tidak dapat dibaca pihak tak terautentikasi | ✅ 401 tanpa auth; 404 seragam lintas user |
| Order tak terbayar `expired` setelah 24 jam | ✅ via rekonsiliasi (diuji dengan memundurkan `expires_at`) |
| Tidak ada jalur aktivasi selain transisi `paid` dari re-query/rekonsiliasi | ✅ (dengan catatan QA-PAY-01) |

---

*Catatan QA: seluruh pengujian di atas dijalankan terhadap DB scratch dan instance lokal yang sudah dimatikan & dihapus setelah pengujian. PostgreSQL 16.9 di 127.0.0.1:5433 tidak disentuh konfigurasinya dan tetap berjalan; DB `saas_undangan` (smoke) dan `saas_undangan_fix` tidak disentuh.*
