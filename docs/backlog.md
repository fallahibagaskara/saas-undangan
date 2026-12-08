# Backlog Pra-Launch — Syarat yang Belum Dibangun (Eksplisit)

Dokumen ini adalah daftar utang keamanan/produk yang **disadari dan
dijadwalkan**, dirangkum dari tindak lanjut QA fondasi
(`qa-foundation-report.md`, QA-02) dan syarat `architecture/security-review-v2.md`
+ Lampiran A PRD-v2. Item di sini **menghalangi launch** sampai selesai &
terverifikasi — bukan catatan pinggiran.

## 0. Selesai sprint Duitku (2026-12-07)

- **OBS-01 — RLS `account_tokens`, `login_counters`, `audit_chain_head`** —
  SELESAI (migrasi 00005). Dibuktikan flow test pembayaran (server palsu
  Duitku): api baca token & kepala rantai; worker tidak baca token; worker
  baca kepala rantai & order lintas tenant.
- **OBS-02 — Kegagalan `RevokeExcessSessions` tidak boleh diam-diam** —
  SELESAI dengan pilihan **fail-closed + retry singkat**: pembuatan sesi +
  penegakan batas maks 5 sesi dalam satu transaksi, maks 3 percobaan;
  kegagalan total → login/register mengembalikan 500 tanpa cookie. Test
  `internal/auth/session_failclosed_test.go` PASS (DB mati → gagal cepat,
  tanpa sesi terbit).
- **Sprint Order & Pembayaran Duitku (PRD-v2 §5.3)** — SELESAI, terverifikasi
  tanpa kredensial asli: unit test signature Duitku + flow test end-to-end
  `internal/httpapi/payments_flow_test.go` PASS (callback valid/duplikat/
  race 10× paralel, signature & nominal salah, re-query gagal/sukses/
  pending, rekonsiliasi, late success, RLS OBS-01). Suite penuh PASS
  (`go test ./...`), `go vet` bersih, migrasi 00005 juga diterapkan ke DB
  smoke `saas_undangan` (v5) dan server live terverifikasi (`/healthz`,
  `/readyz`, `/v1/packages` = 3 paket seed).

## 0c. Selesai sprint Panel Admin + 2FA TOTP (2026-12-08)

- **Panel Admin minimal (PRD-v2 §5.2)** — SELESAI, terverifikasi flow test
  `internal/httpapi/admin_flow_test.go` PASS + suite penuh PASS; migrasi
  00013 diterapkan ke DB dev `saas_undangan` (v13), reversibilitas
  down-to-12 → up-13 terverifikasi. Endpoint: daftar/detail user, buka
  suspensi WA, daftar audit log, statistik platform — semua lewat pool
  sistem (saas_worker) + gate peran (baca: admin/support; mutasi: admin
  saja) + 2FA. **Refund / aktivasi manual empat mata** — pengaju tidak
  boleh menyetujui sendiri (403), pengajuan ganda pending ditolak index
  unik, eksekusi atomik dalam transaksi yang sama dengan penanda executed;
  refund menangguhkan undangan terbit; aktivasi manual untuk late success
  (order expired + pembayaran sukses → fulfilled + undangan dibuat).
- **2FA TOTP admin/support (B-1)** — SELESAI: secret terenkripsi
  AES-256-GCM (kunci `ADMIN_TOTP_KEY`, fail-closed), setup + verify-setup
  (10 kode pemulihan sekali pakai ter-hash), verify langkah kedua login,
  disable dengan re-auth password (mencabut sesi lain + menghapus penanda
  2FA sesi ini), sesi admin 8 jam (vs customer 30 hari). Kegagalan
  verifikasi memakai penghitung login per akun (lockout progresif).
- **Kesiapan staging** — SELESAI (dokumen saja, belum deploy):
  `infra/systemd/` (saas-api, saas-worker, saas-backup + timer),
  `infra/caddy/Caddyfile`, `infra/scripts/backup-postgres.sh`,
  `docs/deployment.md` (deploy dari nol + daftar input owner).

## 0d. Batch penutup Split Invitation (2026-12-08)

- **Data teks inti PER VARIAN (migrasi 00018)** — SELESAI: kolom
  `invitation_variants.data_override` (JSONB) menyimpan timpaan subset
  teks `invitation_data` — `brideName`, `brideFullName`, `brideParents`,
  `groomName`, `groomFullName`, `groomParents`, `quote`, `quoteSource`,
  `closingText`, dan `en.{quote,closingText}`. Endpoint owner
  `GET/PUT /v1/invitations/{id}/variants/{variantId}/data`; snapshot
  varian = basis + timpaan (digabung lalu divalidasi penuh dengan skema
  yang sama); pratinjau, publish, penyajian publik HTML, dan data publik
  per tamu (`/v1/public/{slug}?t=`) semuanya memakai hasil gabungan itu.
  Operasi varian TIDAK PERNAH menulis `invitation_data` basis; varian
  tanpa timpaan memakai data basis apa adanya. **Batasan yang disengaja:**
  field struktural (`events`, `accounts`, `themeSlug`, `motionPreset`,
  `musicUrl`) tidak bisa ditimpa per varian — fakta acara & tampilan
  tetap satu untuk semua segmen; yang dibedakan per segmen adalah teks
  sapaan/cover/mempelai/penutup, sesuai kebutuhan segmentasi yang umum.
- **Impor CSV kolom `varian`** — SELESAI: kolom opsional berisi KUNCI
  varian; baris dengan kunci tak dikenal dilaporkan gagal per baris
  (tamu tidak dibuat, baris lain tetap masuk); templat CSV dashboard
  memuat kolom itu sebagai opsional.
- **OG image PER VARIAN** — SELESAI: publish merender OG dari snapshot
  varian ke `invitations/{id}/v{versi}-{key}-og.png` (+ snapshot JSON
  varian berversi di storage); HTML varian menunjuk
  `/i/{slug}/og.png?v={key}`; penyaji publik melayaninya dengan fallback
  render dari snapshot JSON versi yang sama, lalu OG basis.
- **Rollback versi yang memulihkan section + data varian — BATASAN YANG
  DISENGAJA, TIDAK dikerjakan.** Alasan: `invitation_versions` hanya
  menyimpan snapshot JSON BASIS; section varian
  (`invitation_variant_sections`) dan timpaan data varian
  (`data_override`) adalah keadaan draft terkini tanpa riwayat versi,
  jadi keadaan varian "pada versi N" tidak pernah tercatat dan tidak
  bisa dipulihkan dengan benar. Memaksakan pemulihan dari artefak
  storage berversi (HTML/JSON/OG varian per versi memang disimpan)
  hanya memulihkan HASIL RENDER, bukan keadaan draft yang bisa diedit —
  mencampurnya dengan pemulihan basis berisiko mengacak model
  versioning yang sudah terverifikasi QA. Perilaku saat ini (dinilai
  aman & jujur): rollback memulihkan data + section BASIS ke versi yang
  dipilih lalu publish ulang; varian dirender dari keadaan terkininya
  pada publish itu. Implementasi yang aman di masa depan membutuhkan
  skema versioning per varian (snapshot varian dicatat per versi di DB
  + pemulihan transaksional bersama basis) — pekerjaan skema tersendiri,
  bukan tambalan.
- **Isolasi test `TestBlastQRFlowEndToEnd`** — DIPERBAIKI: semua nomor
  telepon tamu kini unik per run (state `wa_opt_outs` global tidak lagi
  bocor antar run); test lulus dua kali berturut-turut di DB yang sama
  tanpa melemahkan asersi apa pun.

## 0b. Selesai sprint WA Blast + QR Check-in (2026-12-07)

- **WA Blast backend (PRD-v2 §5.8)** — SELESAI, terverifikasi tanpa
  provider nyata: 4 kategori template × ID/EN, kuota paket ditegakkan
  atomik (25/100/200; dua blast bersamaan tidak bisa sama-sama melewati
  batas — dibuktikan flow test), antrean River per pesan (payload job
  hanya ID), circuit breaker harian per tenant + global, STOP/opt-out
  dihormati (pembuatan + pengiriman), suspensi otomatis tenant (≥5 gagal
  dan tingkat gagal >50% — finalisasi + suspensi satu transaksi).
  Flow test `internal/httpapi/blast_flow_test.go` PASS; suite penuh PASS;
  migrasi 00012 diterapkan ke DB dev `saas_undangan` (v12); smoke binary
  asli (`/healthz`, `/readyz`, `/v1/packages`, endpoint blast/check-in
  401 tanpa sesi).
- **QR check-in dasar (PRD-v2 §5.7)** — SELESAI: token QR terpisah per
  tamu (≥128-bit, hash SHA-256, regenerate mencabut token lama), check-in
  idempoten lewat sesi owner (pindaian kedua mengembalikan waktu pertama),
  gate fitur paket (T1 ditolak 403), IDOR 404 seragam, daftar kehadiran +
  hitungan. Keputusan auth: **sesi owner saja** — PIN acara khusus usher
  adalah gelombang 2 bersama Usher App.
- **Yang masih menunggu provider nyata (lihat
  `docs/wa-blast-activation.md`):** pilihan BSP (riset Raka), persetujuan
  4 template Meta, implementasi `wa.Provider` BSP, webhook inbound STOP.
  Panel admin untuk membuka suspensi **SELESAI sprint Admin 2026-12-08**
  (`POST /v1/admin/users/{id}/wa-unsuspend`). Tautan pesan saat ini URL
  publik undangan (bukan personal bertoken) — batasan yang didokumentasikan.

## 1. Gerbang pra-launch (WAJIB sebelum customer pertama)

| # | Item | Sumber | Catatan |
|---|------|--------|---------|
| B-1 | **2FA TOTP wajib untuk peran `admin` & `support`** + sesi admin jauh lebih pendek dari sesi customer | PRD-v2 §5.2 & Lampiran A (syarat v1 #6); QA-02 | **SELESAI sprint Admin 2026-12-08** (lihat §0c): enrol/verify/disable TOTP, kode pemulihan sekali pakai ter-hash, audit enrol/verify/gagal, sesi admin 8 jam, route admin menolak tanpa 2FA. |
| B-2 | **Turnstile (atau CAPTCHA setara) sebelum OTP pertama** dari perangkat/IP baru + circuit breaker biaya OTP global | security-review-v2 syarat baru #12 & syarat v1 #5; QA-02 | Verifikasi Turnstile wajib server-side lengkap (secret, `success`, hostname, action; token sekali pakai) dan tidak pernah menjadi kontrol tunggal untuk tindakan berbiaya. Harus selesai **sebelum provider WA nyata dipasang** — stub tidak boleh naik ke production (sudah dijaga config). |
| B-3 | **Provider WA nyata (BSP resmi)** menggantikan stub | PRD-v2 §5.2 | Backend blast sudah selesai (sprint WA/QR 2026-12-07, lihat §0b + `docs/wa-blast-activation.md`); tersisa: pilihan BSP (riset Raka), persetujuan 4 template Meta, implementasi `wa.Provider` BSP, webhook inbound STOP. Panel admin buka suspensi sudah selesai sprint Admin 2026-12-08 (lihat §0c). Kode OTP tidak pernah dicatat (pola QA-07 berlaku untuk provider nyata). |
| B-4 | **Provider email nyata** menggantikan stub log | QA-02 | Link verifikasi/reset memakai domain produksi; token tetap hanya ter-hash di server. |

## 2. Gerbang CI (WAJIB ada sebelum sprint fitur tenant meluas)

| # | Item | Sumber | Catatan |
|---|------|--------|---------|
| C-1 | **Snapshot skema OpenAPI sebagai gerbang CI** | security-review-v2 §1.1 & syarat baru #6 | Skema OpenAPI tergenerate huma disimpan sebagai snapshot di repo; CI gagal bila diff skema melemahkan validasi (enum melebar, `required` hilang, maksimum naik, field sensitif berubah) tanpa review eksplisit. Drift skema = drift keamanan karena dashboard men-generate klien dari skema yang sama. |
| C-2 | **Uji IDOR/isolasi tenant sebagai gerbang CI** | security-review-v2 syarat v1 #2 (tetap berlaku) | Suite uji otomatis dua-tenant (pola uji manual QA fondasi §1.3) dijalankan CI untuk setiap endpoint tenant baru: tanpa konteks = 0 baris, lintas tenant = ditolak RLS, INSERT menyamar = ditolak policy. Endpoint tenant baru tidak boleh merge tanpa kasus uji ini. |
| C-3 | **Uji regresi keamanan auth di CI** | QA fondasi | `internal/httpapi/flow_test.go` (alur verifikasi email, reset, lockout per akun, batas sesi, rantai audit) dijalankan terhadap PostgreSQL scratch di CI. Saat ini env-gated (`SAAS_TEST_DSN_*`) dan dijalankan manual. |

## 3. Item terkait yang sudah diputuskan / berjalan

- **Audit log berantai hash** — SUDAH dibangun (QA-03). Yang tersisa sebelum
  launch: **salinan keluar berkala** (ekspor rantai ke penyimpanan di luar
  VPS) sesuai syarat v1 #6, agar rantai tidak hanya utuh di satu mesin.
- **Four-eyes untuk refund di atas ambang** — **SELESAI sprint Admin
  2026-12-08** (lihat §0c): pengajuan refund/aktivasi manual + persetujuan
  admin kedua (wajib 2FA) + eksekusi atomik ter-audit; aktivasi manual dari
  late success adalah jalan keluar untuk pembayaran lunas yang masuk
  setelah order kedaluwarsa. Catatan: ambang nominal refund (four-eyes
  hanya di atas ambang tertentu vs semua refund) belum diputuskan owner —
  saat ini SEMUA refund/aktivasi manual memakai four-eyes (paling aman).
- **Migrasi HMAC-SHA256 Duitku (waspada):** SDK pihak ketiga (bukan resmi)
  mengklaim API v2 Duitku beralih dari MD5 ke HMAC-SHA256 (Apr 2026); docs
  resmi + SDK PHP resmi masih MD5. Implementasi memakai MD5; aktivasi
  sandbox WAJIB memverifikasi ulang kontrak ini (`docs/duitku-activation.md`).
- **[SELISIH SUMBER — SELESAI (QA-PAY-02, 7 Des 2026, perbaikan QA sprint
  Duitku)]:** galeri T2/T3 — PRD-v2 §3 (baris 64) menyebut 50 / 100+1 video /
  tanpa batas wajar+3 video; seed kini 50/100/null setelah migrasi 00006
  (T2: 50→100). GET /v1/packages terverifikasi mengembalikan nilai yang
  sama. Entri lama (seed 00005 mengikuti brief 50/50/null) sudah tidak
  berlaku; bila PRD berubah lagi, seed harus ikut via migrasi baru.
- **Kunci fufillment `orders.invitation_id`** (penautan undangan saat order
  lunas) sengaja ditunda ke sprint publish/renderer.
- **Re-auth + notifikasi untuk ganti rekening e-angpao** — masuk sprint
  amplop digital; pola audit & sesi dari fondasi ini menjadi prasyaratnya.
- **Daftar sesi aktif + cabut per perangkat di dashboard** — peningkatan UX
  dari kebijakan sesi QA-08 (batas 5 sesi, cabut terlama otomatis); API
  fondasi sudah punya query pencabutan yang dibutuhkan.

---
*Diperbarui: 8 Des 2026 (Dimas, batch penutup Split Invitation: data per
varian, impor CSV kolom varian, OG per varian selesai; rollback varian
didokumentasikan sebagai batasan yang disengaja di §0d). Item selesai
wajib dicoret dari dokumen ini pada perubahan yang sama dengan
implementasinya.*
