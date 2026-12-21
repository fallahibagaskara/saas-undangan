# SaaS Undangan Digital — Monorepo `app/`

Kode platform SaaS undangan digital. Acuan yang mengikat (di folder induk
proyek `~/workspace/saas-undangan/`): **PRD-v2.md**,
**architecture/stack-proposal-v2.md**, **architecture/security-review-v2.md**.
Proyek undangan pribadi owner (`~/workspace/wedding-invitation/`) adalah proyek
TERPISAH dan tidak disentuh repo ini.

## Peta folder

```
app/
├── apps/
│   ├── landing/      # SvelteKit prerender (SSG) -> Cloudflare Pages. SATU-SATUNYA
│   │                 #   pemakai SvelteKit. (selesai — dibangun Bima 2026-12-07)
│   └── dashboard/    # Vite + Svelte 5 SPA -> file statis di VPS via Caddy,
│                     #   satu origin dengan API. (placeholder — dibangun Bima)
├── services/
│   └── api/          # Go: SATU binary, tiga mode (api | worker | migrate)
│       ├── cmd/server/        # entrypoint
│       ├── internal/          # config, db (pool + pola transaksi tenant),
│       │                      #   auth, httpapi (chi + huma), jobs (River), wa
│       └── db/                # migrations/ (goose), queries/ (sqlc), schema.sql (generate)
├── packages/
│   ├── schemas/      # JSON Schema bersama: config section + design token tema
│   └── themes/       # data tema: token + pemetaan varian (dikonsumsi renderer Go)
├── infra/            # docker-compose dev (PostgreSQL 16 saja) + init peran DB
└── docs/             # penunjuk dokumen proyek + runbook teknis (menyusul)
```

## Keputusan stack (ringkas, dari arsitektur v2)

| Area | Keputusan |
|---|---|
| Landing | SvelteKit prerender penuh → Cloudflare Pages |
| Dashboard | Vite + Svelte 5 SPA, satu origin dengan API (tanpa CORS) |
| Backend | Go — chi di atas `net/http` + **huma v2** (OpenAPI 3.1 dari struct) |
| Database | PostgreSQL 16 + **sqlc** + pgx/v5; migrasi **goose**; RLS aktif sebagai lapis kedua isolasi tenant |
| Job queue | **River** (di PostgreSQL — tanpa Redis) |
| Auth | Sesi DB opaque + cookie `__Host-` host-only; argon2id; OTP WhatsApp (provider BSP menyusul, stub dev tersedia) |
| Peran DB | Tiga peran terpisah: `saas_migrate` / `saas_api` / `saas_worker` |
| Pembayaran | Duitku POP — selesai (lihat `docs/duitku-activation.md`) |
| WA Blast | Backend selesai — kuota, antrean River, circuit breaker, STOP, suspensi otomatis (provider BSP + template Meta menyusul, lihat `docs/wa-blast-activation.md`) |
| QR check-in | Selesai — token QR per tamu, check-in idempoten via sesi owner atau PIN usher per undangan (halaman `/usher`, migrasi 00023) |
| Media | Cloudflare R2 (sprint berikutnya) |
| Halaman undangan | Render statis saat publish oleh renderer Go `html/template` (sprint berikutnya) |
| Panel Admin | API selesai 2026-12-08 — daftar/detail user, buka suspensi WA, audit log, statistik, refund/aktivasi manual empat mata; 2FA TOTP wajib (secret terenkripsi, sesi admin 8 jam). Frontend admin menyusul. |
| Staging | Siap dokumen — `infra/systemd/`, `infra/caddy/Caddyfile`, `infra/scripts/backup-postgres.sh`, `docs/deployment.md` (belum ada deploy; menunggu host VPS + domain dari owner) |

## Menjalankan dev

Prasyarat: Go ≥ 1.26 (sesuai `go.mod` di `services/api/`), Docker (untuk
PostgreSQL), `sqlc` (hanya untuk mengubah query).

```bash
# 1. Database
make db-up                       # PostgreSQL 16 + peran runtime dev

# 2. Env (salin contoh, nilai dev sudah terisi placeholder lokal)
cp services/api/.env.example services/api/.env
set -a; source services/api/.env; set +a

# 3. Migrasi (goose + River) — memakai kredensial saas_migrate
make migrate

# 4. API & worker (dua terminal)
make dev                         # http://localhost:8080 — /healthz /readyz /docs (OpenAPI)
make worker                      # River worker + job periodik health_ping
```

Verifikasi cepat:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
curl -X POST localhost:8080/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"tes@contoh.id","password":"kata-sandi-aman","display_name":"Tes"}'
```

## Perintah lain

| Perintah | Fungsi |
|---|---|
| `make build` | `go build ./...` |
| `make test` | unit test Go |
| `make lint` | `go vet ./...` |
| `make schema` | generate ulang `db/schema.sql` dari migrasi (untuk sqlc) |
| `make sqlc` | generate ulang kode query sqlc |
| `make openapi` | regenerasi snapshot kontrak `docs/openapi.json` (hanya perubahan API disengaja) |

## CI & gerbang keamanan (backlog C-1/C-2/C-3)

`.github/workflows/ci.yml` jalan di push/PR ke `main`: `go vet` + suite Go
penuh (termasuk flow test terhadap PostgreSQL 16 scratch), svelte-check +
build dashboard & landing. Dua gerbang khusus di suite API:

- **Snapshot OpenAPI** — spec tergenerate huma dibekukan di
  `docs/openapi.json`; test gagal bila kontrak berubah tanpa snapshot
  diperbarui (`make openapi`, commit diff-nya).
- **Gate anti-IDOR** — setiap operasi berparameter ID (path `{…}` atau
  `*_id` di body) wajib punya kasus serangan lintas-tenant di
  `services/api/internal/httpapi/idor_gate_test.go` (`idorCases()`);
  endpoint baru tanpa kasus membuat CI merah menyebut operationId-nya.

## Aturan keamanan yang sudah tertanam sejak fondasi

- Cookie sesi `__Host-` (Secure, HttpOnly, SameSite=Lax, Path=/, tanpa Domain);
  server **menolak request dengan cookie sesi duplikat** (anti cookie-tossing).
- Token sesi & token tamu disimpan **ter-hash** (SHA-256); password argon2id.
- OTP: hash HMAC-SHA256 ber-pepper, kegagalan **kumulatif per nomor** (kode
  baru tidak mereset jatah tebak), lockout progresif, batas kirim per jam.
- Endpoint tulis menolak field tak dikenal (validasi huma dari skema struct);
  body dibatasi per kelas endpoint; mutasi diperiksa `Origin` + `Content-Type`.
- Semua akses tabel tenant lewat pola transaksi tunggal yang memasang
  `SET LOCAL app.user_id` (RLS lapis kedua); kredensial migrasi tidak ada di
  env runtime.
- Payload job River hanya berisi ID — tidak ada OTP/token/data pribadi.
- **Respons error tidak memantulkan rahasia (QA-01):** `value` pada error
  validasi huma dilucuti untuk field sensitif (password/OTP/token/secret) dan
  untuk gema body yang memuat kunci sensitif — dipasang di satu titik
  (`huma.NewErrorWithContext`, `internal/httpapi/errors.go`).
- **Rate-limit login ganda:** per IP (middleware) **dan per akun**
  (`login_counters`: kunci progresif 10/20/30 gagal → 15 mnt/1 jam/24 jam,
  berlaku juga untuk email tak terdaftar agar tidak membocorkan akun).
- **Kebijakan password (QA-02):** min. 10 karakter + daftar blokir lokal
  terkurasi (`internal/auth/data/common-passwords.txt`, di-embed) + tolak
  pola mudah ditebak & password yang memuat email/nama akun. Cek dilakukan
  **offline** — jalur registrasi tidak memanggil API eksternal (PRD §5.2
  memang meminta offline; juga menghindari ketergantungan pihak ketiga dan
  potongan hash password tidak pernah meninggalkan server).
- **Verifikasi email & reset password (QA-02):** token sekali pakai 256-bit
  ter-hash di `account_tokens` (verifikasi 24 jam, reset 1 jam); token baru
  menghanguskan token lama sejenis; reset password **mencabut semua sesi**;
  respons request reset/resend selalu generik (anti enumerasi); OTP tidak
  pernah jadi faktor pemulihan akun.
- **Sesi bersamaan (QA-08 + OBS-02):** maks. **5 sesi aktif per user**; sesi terlama
  dicabut otomatis saat sesi baru diterbitkan melewati batas. Ganti password
  mencabut semua sesi *lain*; sesi yang sedang dipakai tetap hidup.
  **OBS-02 (fail-closed):** pembuatan sesi + penegakan batas berjalan dalam
  SATU transaksi dengan retry singkat (maks 3x); bila penegakan gagal,
  **tidak ada sesi yang diterbitkan** (login/register mengembalikan 500)
  — kegagalan penegakan tidak pernah diam-diam seperti sebelum perbaikan.
- **Audit log (QA-03):** kejadian auth (register, login sukses/gagal, logout,
  OTP request/verify, verifikasi email, reset & ganti password) ditulis ke
  `audit_logs` append-only dengan **rantai hash** SHA-256 atas JSON kanonik
  metadata; penulis memakai INSERT polos tanpa `RETURNING` (QA-06) dan
  kepala rantai terpisah (`audit_chain_head`) karena peran runtime tidak
  punya hak baca ke `audit_logs`.
- **RLS `payments` & `webhook_events` (QA-04, keputusan):** kedua tabel
  **dimasukkan** ke RLS (migrasi 00004). `payments` untuk peran `saas_api`
  memakai policy turunan lewat `orders` (pola `invitation_data`); peran
  `saas_worker` (callback/rekonsiliasi Duitku lintas tenant) memakai policy
  sistem khusus peran. `webhook_events`: `saas_api` hanya boleh INSERT
  (mencatat callback mentah) tanpa hak baca; worker yang membaca/memproses.
  Policy diikat ke peran DB, bukan setting aplikasi, agar jalur user tidak
  bisa mengaku sebagai sistem.
- **Stub dev tidak mencatat rahasia:** stub WA & email hanya mencatat awalan
  hash OTP/token (QA-07), dan keduanya ditolak config di `production`.
  Pengujian alur memakai provider penangkap di test
  (`internal/httpapi/flow_test.go`, env-gated `SAAS_TEST_DSN_*`).
- **RLS tabel layanan (OBS-01, migrasi 00005):** `account_tokens`,
  `login_counters`, `audit_chain_head` kini ber-RLS (policy `USING (true)`
  hanya untuk peran pemegang grant) sebagai lapis kedua bila grant keliru di
  masa depan. `audit_logs` sengaja tanpa RLS (append-only via grant INSERT
  saja — INSERT tanpa policy akan ditolak RLS).
- **Order & Pembayaran Duitku (PRD-v2 §5.3, sprint Duitku):**
  `GET /v1/packages` (publik), `POST /v1/orders`, `GET /v1/orders`,
  `GET /v1/orders/{id}` (pemilik saja — IDOR mengembalikan 404 seragam),
  `POST /v1/payments/callback` (form Duitku). Harga dihitung ulang server
  dari `packages`; snapshot paket dibekukan di order; state machine
  `draft → pending_payment → paid → fulfilled` (+ `expired`/`cancelled`/
  `refunded` manual). **Status akhir hanya dari re-query
  `transactionStatus`** — callback hanya pemicu. `SUCCESS` dibalas hanya
  setelah transaksi DB (ledger + transisi + fulfillment) ter-commit.
  Idempotensi tiga lapis: ledger `webhook_events` (kunci unik), kunci baris
  order (`FOR UPDATE`), index unik parsial satu pembayaran sukses per order.
  Job River `payment_reconcile` tiap 15 menit (batalkan draft basi,
  kedaluwarsakan order, re-query pending >10 menit). Pembayaran lunas untuk
  order yang sudah final **tidak** diaktivasi senyap — tercatat
  `payment.late_success` untuk refund/aktivasi manual ter-audit. Detail &
  checklist aktivasi sandbox: `docs/duitku-activation.md`. Flow test
  (server palsu Duitku, tanpa kredensial asli):
  `internal/httpapi/payments_flow_test.go` (env-gated
  `SAAS_TEST_DSN_MIGRATE/API/WORKER`).
