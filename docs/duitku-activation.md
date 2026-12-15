# Aktivasi Duitku — Sandbox & Produksi

> Dokumen ini menjelaskan cara mengaktifkan gateway Duitku pada SaaS
> Undangan Digital. **Tidak ada kredensial asli di dokumen ini.**
> Kredensial hanya lewat Secure Vault — jangan pernah ditempel di chat,
> file repo, screenshot, atau log.

## 1. Yang harus owner berikan (nanti, saat aktivasi)

Dari dashboard merchant Duitku (https://passport.duitku.com/merchant):

| Item | Keterangan |
|---|---|
| `DUITKU_MERCHANT_CODE` | Kode merchant, mis. `D1234` (tampil di dashboard merchant) |
| `DUITKU_API_KEY` | Merchant key / API key (rahasia — **hanya via Secure Vault**) |
| Akun sandbox | Duitku menyediakan kredensial sandbox terpisah dari produksi — minta keduanya bila tersedia; uji SELALU di sandbox dulu |

Yang **tidak** perlu diberikan owner: tidak ada file, tidak ada akses login
dashboard Duitku untuk Muse — cukup dua nilai di atas.

## 2. Env yang harus diisi

```bash
# Komentar selalu di baris sendiri: file env server dibaca systemd
# EnvironmentFile= yang tidak mengenal komentar sebaris — komentar di
# belakang nilai ikut jadi bagian nilai dan merusak URL/kredensial.
# DUITKU_MERCHANT_CODE dari dashboard merchant; API_KEY JANGAN commit.
DUITKU_MERCHANT_CODE=D1234
DUITKU_API_KEY=<dari Secure Vault>
# Sandbox:
DUITKU_BASE_URL=https://api-sandbox.duitku.com
# Produksi (ganti baris di atas saat naik):
# DUITKU_BASE_URL=https://api-prod.duitku.com
DUITKU_CALLBACK_URL=https://app.platform.id/v1/payments/callback
DUITKU_RETURN_URL=https://app.platform.id/paket
DATABASE_URL_WORKER=postgres://saas_worker:...@.../saas_undangan?sslmode=disable
```

Catatan:

- `DATABASE_URL_WORKER` **wajib** di proses `api` agar callback Duitku
  berfungsi: callback diproses sinkron dengan pool peran `saas_worker`
  (jalur sistem lintas tenant). Tanpa DSN ini callback membalas 503 dan
  Duitku akan mengulang tanpa hasil — order hanya bisa lunas lewat
  rekonsiliasi worker.
- `DUITKU_CALLBACK_URL` dan `DUITKU_RETURN_URL` harus didaftarkan di
  dashboard merchant Duitku (menu pengaturan API merchant).
- Bila `DUITKU_MERCHANT_CODE` diisi tanpa `DUITKU_API_KEY` (atau sebaliknya),
  proses **gagal boot** dengan pesan jelas — separuh kredensial lebih
  berbahaya daripada tidak ada kredensial.
- Mode `production` + `DUITKU_BASE_URL` sandbox hanya menimbulkan peringatan
  log (bukan gagal boot) — periksa peringatan itu sebelum membuka pembayaran.

## 3. Alur yang diimplementasikan (ringkas)

1. `POST /v1/orders` (user login) — harga dihitung ulang server dari
   `packages`; order `draft` + payment `initiated`; panggil POP
   `createInvoice` Duitku; order menjadi `pending_payment` (batas 24 jam)
   dan klien menerima `payment_url` Duitku.
2. User membayar di halaman Duitku (POP). Duitku memanggil
   `POST /v1/payments/callback` (form).
3. Callback: verifikasi signature MD5 konstan-waktu + `merchantCode` +
   nominal ketat → **re-query `transactionStatus`** (satu-satunya penentu
   akhir) → satu transaksi DB (ledger `webhook_events` + kunci baris order +
   transisi `paid` → `fulfilled`) → commit → balas `SUCCESS`.
   Callback duplikat/berlomba menghasilkan tepat satu fulfillment.
4. Job River `payment_reconcile` tiap 15 menit: batalkan draft basi (>24 jam),
   kedaluwarsakan order lewat batas bayar, re-query order `pending_payment`
   berumur >10 menit.

## 4. Verifikasi sebelum membuka pembayaran (checklist)

Jalankan dengan kredensial **sandbox** dan akun Duitku sandbox:

- [ ] `GET /v1/packages` menampilkan 3 tingkat (149rb/299rb/449rb).
- [ ] Buat order tiap tingkat → dapat `payment_url` Duitku sandbox.
- [ ] Bayar satu order via **QRIS** sandbox → order menjadi `fulfilled`
      (cek `GET /v1/orders/{id}`), tepat satu baris `payments` sukses.
- [ ] Bayar satu order via **VA** sandbox → `fulfilled` tepat satu kali.
- [ ] Bayar satu order via **e-wallet** sandbox → `fulfilled` tepat satu kali.
- [ ] Kirim ulang callback yang sama (replay) → tetap satu fulfillment,
      respons `SUCCESS`.
- [ ] Matikan worker 20 menit, bayar satu order, hidupkan worker →
      rekonsiliasi memenuhi order yang callback-nya hilang.
- [ ] Order yang tidak dibayar → `expired` setelah 24 jam (atau percepat
      dengan mengubah `expires_at` di DB sandbox lalu jalankan rekonsiliasi).
- [ ] Cek audit log: `order.created`, `order.payment_initiated`,
      `order.fulfilled` tercatat dengan rantai hash utuh.
- [ ] Cek log aplikasi: **tidak ada** `merchantKey`/signature utuh yang
      tercetak di log mana pun.

## 5. Kontrak API Duitku yang dipakai (untuk verifikasi ulang)

Sumber: dokumentasi publik Duitku + SDK PHP resmi (`duitkupg/duitku-php`),
diverifikasi 2026-12-07. **Verifikasi ulang skema ini terhadap sandbox
sebelum aktivasi produksi** — khususnya butir 5.4.

### 5.1 POP createInvoice

- `POST {base}/api/merchant/createInvoice` (JSON). Sandbox:
  `https://api-sandbox.duitku.com` — Produksi: `https://api-prod.duitku.com`.
- Header: `x-duitku-signature` = SHA256 hex
  (`merchantCode + timestampMs + apiKey`), `x-duitku-timestamp` (epoch
  milidetik), `x-duitku-merchantcode`.
- Respons sukses: `statusCode "00"`, `reference`, `paymentUrl` (https).

### 5.2 transactionStatus

- `POST {base}/api/merchant/transactionStatus` (JSON):
  `{merchantCode, merchantOrderId, signature}` dengan signature =
  MD5(`merchantCode + merchantOrderId + apiKey`).
- Respons: `statusCode`: `"00"` sukses | `"01"` pending |
  `"02"` gagal/dibatalkan/kedaluwarsa. Kode lain diperlakukan sebagai
  kegagalan re-query (order tidak berubah).

### 5.3 Callback

- `POST {callbackUrl}` form-urlencoded: `merchantCode`, `amount`,
  `merchantOrderId`, `paymentCode`, `resultCode`, `reference`, `signature`
  = MD5(`merchantCode + amount + merchantOrderId + apiKey`).
- `resultCode "00"` = sukses (tetap dikonfirmasi re-query).
- Balas HTTP 200 badan `SUCCESS` persis setelah commit.

### 5.4 Sinyal yang harus diverifikasi ulang saat aktivasi

- **Kemungkinan migrasi skema signature API v2 ke HMAC-SHA256** (sinyal dari
  SDK pihak ketiga, 2026): skema MD5 di atas adalah yang terdokumentasi
  di docs resmi Duitku + SDK PHP resmi saat implementasi ini ditulis.
  Bila sandbox menolak signature MD5 pada `transactionStatus`/callback,
  JANGAN melonggarkan verifikasi — laporkan ke Rizky (Security) dan ikuti
  skema yang terdokumentasi resmi saat itu.
- **Rate-limit `transactionStatus`**: Duitku membatasi pemanggilan status
  yang agresif. Rekonsiliasi kita dibatasi (maks 100 order/jalan, hanya
  order >10 menit, tiap 15 menit) — jangan menaikkan frekuensi tanpa
  memeriksa batas ini.

## 6. Bila terjadi masalah

| Gejala | Kemungkinan penyebab |
|---|---|
| Order dibuat tapi `payment_url` gagal | Kredensial salah / jam VPS meleset (signature POP berbasis timestamp — periksa NTP) / `DUITKU_BASE_URL` salah environment |
| Callback dibalas 400 terus | `merchantCode` tidak cocok / signature salah (kunci sandbox vs produksi tertukar) / nominal tidak cocok |
| Callback dibalas 502 terus | Re-query `transactionStatus` gagal (Duitku tidak terjangkau / kredensial salah) — order tetap pending; periksa log, lalu rekonsiliasi akan menyelesaikan |
| Order lunas di Duitku tapi tetap pending | Callback tidak sampai (URL callback belum terdaftar di dashboard / tidak dapat dijangkau publik) — rekonsiliasi 15 menit akan memenuhi; periksa juga pengecualian challenge Cloudflare untuk jalur callback |
| Pembayaran lunas untuk order kedaluwarsa | Tercatat sebagai `payment.late_success` di audit — **tidak** diaktivasi otomatis; butuh refund atau aktivasi manual ter-audit (alurnya di sprint admin; jangan aktivasi senyap) |

## 7. Bentuk data paket (kontrak `packages.limits`)

```json
{
  "wa_blast_quota": 25,
  "gallery_assets": 50,
  "gallery_videos": 0,
  "e_gift": true,
  "qr_checkin": false,
  "dual_language": false,
  "live_stream_embed": false,
  "custom_domain": false,
  "invitations": 1,
  "active_months": 12,
  "support_priority": false
}
```

`gallery_assets: null` = tanpa batas wajar; `active_months: null` =
selamanya. Seed awal di migrasi 00005 (Tingkat 1/2/3 = 149rb/299rb/449rb).

> [SELISIH SUMBER — galeri] PRD-v2 §3 menulis galeri Tingkat 2 = 100 aset
> dan Tingkat 3 = 200 aset; seed migrasi 00005 memakai 50 / 50 /
> tanpa-batas-wajar mengikuti brief sprint + addendum paritas Raka.
> Penyelarasan PRD menjadi tugas Laras/Coordinator.
