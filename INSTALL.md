# Panduan Instalasi — SaaS Undangan Digital

Panduan langkah demi langkah untuk memasang platform ini dari nol di VPS
sampai aplikasi jalan dan bisa dipakai. Ditulis untuk owner yang deploy
sendiri. Dokumen teknis pendamping: `app/docs/deployment.md` (resep deploy
rinci) dan dokumen aktivasi per layanan di `app/docs/`.

---

## 0. Gambaran sistem (biar tidak bingung)

Repo `app/` adalah satu monorepo berisi **tiga aplikasi + satu binary**:

| Komponen | Teknologi | Hasil build | Jalan di |
|---|---|---|---|
| `apps/landing` | SvelteKit (prerender/SSG, tanpa JS klien) | Folder `build/` (HTML statis) | Cloudflare Pages (domain apex) |
| `apps/dashboard` | Vite + Svelte 5 (SPA, **bukan** SvelteKit) | Folder `dist/` (file statis) | VPS, disajikan Caddy di `app.<domain>` |
| `services/api` | Go (chi + huma, PostgreSQL, antrean River) | **Satu binary** `server` | VPS, di belakang Caddy |
| `packages/` | JSON Schema + token tema bersama | — (dipakai bersama) | — |

Binary Go yang sama berjalan dalam **tiga mode** (diatur `APP_MODE`):

- `api` — melayani REST API, halaman undangan publik `/i/<slug>`, dan media.
- `worker` — memproses antrean: rekonsiliasi pembayaran Duitku, kirim WA
  Blast, sapu media kedaluwarsa. **Wajib jalan** — tanpa worker, pembayaran
  tidak terekonsiliasi dan blast tidak terkirim.
- `migrate` — menjalankan migrasi database (goose; 21 migrasi saat panduan ini ditulis) lalu keluar.

Satu origin: Caddy menerima semua request di `app.<domain>` — `/v1/*`,
`/i/*`, `/media/*` diteruskan ke Go `:8080`, sisanya disajikan dari file
statis dashboard. Tidak ada CORS, sesi memakai cookie `__Host-sid`.

---

## 1. Prasyarat VPS

- **OS:** Ubuntu 24.04 LTS.
- **Spesifikasi minimum:** 2 vCPU, RAM 2 GB, SSD 20 GB.
  Disarankan RAM 4 GB bila build Go + npm dilakukan di VPS yang sama.
- **Akses:** user dengan sudo.
- **Domain:** satu domain yang DNS-nya bisa kamu atur (idealnya di
  Cloudflare). Dalam panduan ini ditulis `<domain>` — ganti dengan domain
  finalmu, mis. `platform.id` → `app.platform.id`.

### 1.1 Pasang software dasar

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y curl git ufw fail2ban
sudo timedatectl set-timezone Asia/Jakarta
```

### 1.2 PostgreSQL 16

```bash
sudo apt install -y postgresql-16
sudo systemctl enable --now postgresql
psql --version   # harus 16.x
```

Bila paket `postgresql-16` tidak ditemukan, tambahkan repo resmi PGDG dulu:

```bash
sudo apt install -y postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh
sudo apt update && sudo apt install -y postgresql-16
```

### 1.3 Go (untuk build backend)

`go.mod` mensyaratkan Go 1.26.10 (tarball lebih lama dari itu memicu unduh toolchain otomatis saat build, atau gagal bila offline). Pasang dari tarball resmi:

```bash
curl -LO https://go.dev/dl/go1.26.10.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.26.10.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile && source ~/.profile
go version   # 1.26.x
```

> Pakai rilis 1.26.x **terbaru** dari https://go.dev/dl/ — ganti nama file
> di perintah di atas sesuai rilisnya.

### 1.4 Node.js 22 (untuk build dashboard & landing)

Vite 8 butuh Node ≥ 22.12 (atau 20.19+). Pakai Node 22 LTS via NodeSource:

```bash
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install -y nodejs
node --version   # v22.x
npm --version
```

### 1.5 Caddy (reverse proxy + TLS otomatis)

```bash
sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
sudo apt update && sudo apt install -y caddy
caddy version
```

### 1.6 Firewall & user aplikasi

```bash
sudo ufw allow 22/tcp && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp
sudo ufw --force enable
sudo useradd -m -s /bin/bash saas
sudo mkdir -p /opt/saas-undangan/bin /opt/saas-undangan/data /opt/saas-undangan/scripts \
  /opt/saas-undangan/dashboard /etc/saas-undangan /var/backups/saas-undangan
sudo chown -R saas:saas /opt/saas-undangan /var/backups/saas-undangan
# Folder env: grup saas boleh masuk (750), user lain tidak sama sekali.
# 700 milik root akan mengunci migrasi manual (§5.4) yang jalan sebagai
# user saas dan harus membaca api.env — systemd sendiri membaca
# EnvironmentFile sebagai root, jadi unit tidak terpengaruh.
sudo chown root:saas /etc/saas-undangan
sudo chmod 750 /etc/saas-undangan
```

---

## 2. Ambil kode

```bash
sudo -u saas git clone <url-repo-github> /opt/saas-undangan/src/app
cd /opt/saas-undangan/src/app
```

> Root repo GitHub adalah folder `app/` ini sendiri (di dalamnya langsung
> ada `services/`, `apps/`, `infra/`, `docs/`). Semua path di panduan ini
> mengasumsikan clone ditaruh di `/opt/saas-undangan/src/app` seperti di
> atas — sesuaikan bila kamu menaruhnya di tempat lain.

---

## 3. Setup database

Aplikasi memakai **satu database** dengan **tiga peran terpisah** (isolasi
hak akses — peran API tidak bisa menulis data lintas tenant, dsb.) plus
satu peran khusus backup.

Buat password acak untuk tiap peran dan **simpan di password manager**:

```bash
openssl rand -hex 24   # jalankan 4x, catat untuk migrate/api/worker/backup
```

> **Pakai `-hex`, jangan `-base64`, untuk password database.** Password
> ini ditempel mentah ke DSN berbentuk URL
> (`postgres://saas_api:<pass>@127.0.0.1:5432/...`), dan hasil base64
> bisa mengandung karakter `/` yang di dalam URL berarti awal path —
> DSN-nya langsung rusak dan server gagal start dengan error
> menyesatkan `invalid port` (terbukti di parser pgx). Peluangnya
> besar: ±40% per password, jadi dari 4 password hampir pasti ada yang
> kena. Hasil `-hex` (48 karakter 0-9a-f) selalu aman di URL. Bila
> password dari password manager mengandung `/`, `@`, `:`, `?`, atau
> `#`, password itu wajib di-percent-encode dulu sebelum masuk DSN.

Lalu buat database + peran:

```bash
sudo -u postgres psql <<'SQL'
CREATE ROLE saas_migrate LOGIN PASSWORD '<password-migrate>';
-- Database WAJIB dimiliki saas_migrate: migrasi pertama membuat ekstensi
-- pgcrypto + tabel di skema public, dan PostgreSQL 15+ menolak keduanya
-- untuk peran bukan pemilik database (permission denied 42501).
CREATE DATABASE saas_undangan OWNER saas_migrate;
CREATE ROLE saas_api     LOGIN PASSWORD '<password-api>';
CREATE ROLE saas_worker  LOGIN PASSWORD '<password-worker>';
CREATE ROLE saas_backup  LOGIN PASSWORD '<password-backup>';
SQL
```

Grant & Row Level Security antar-peran diatur otomatis oleh migrasi
(00003 dst.) saat langkah migrasi dijalankan — tidak perlu grant manual,
kecuali peran backup (langkah 8).

---

## 4. Konfigurasi environment

Semua konfigurasi server dibaca dari **environment variable** (kode tidak
membaca file `.env` sendiri — di production file env dimuat oleh systemd).
Sumber kebenaran daftar variabel: `app/services/api/.env.example` (sudah
diaudit terhadap `internal/config/config.go`).

> **Format file env di server:** file ini dibaca systemd
> (`EnvironmentFile=`), yang **tidak mengenal komentar sebaris** —
> `APP_ENV=production # catatan` membuat nilainya ikut berisi komentar,
> sehingga tidak lagi persis `production` dan pemeriksaan keamanan
> production bisa terlewati diam-diam (server sekarang menolak `APP_ENV`
> di luar `development|staging|production`, jadi kesalahan ini gagal
> keras saat start). Tulis komentar selalu di baris sendiri, jangan di
> belakang nilai.

```bash
sudo cp /opt/saas-undangan/src/app/services/api/.env.example /etc/saas-undangan/api.env
# 640 root:saas (bukan 600): user saas harus bisa membaca file ini saat
# migrasi manual (§5.4/§11.1); user lain tetap tidak bisa membaca.
sudo chmod 640 /etc/saas-undangan/api.env
sudo chown root:saas /etc/saas-undangan/api.env
sudo nano /etc/saas-undangan/api.env
```

Buat nilai rahasia dengan perintah ini (jangan mengarang sendiri):

```bash
openssl rand -base64 32   # ADMIN_TOTP_KEY (harus persis format ini)
openssl rand -base64 32   # WA_LINK_ENC_KEY (kunci terpisah, format sama)
openssl rand -hex 32      # OTP_PEPPER (hasilnya 64 karakter, ≥ 32 terpenuhi)
```

### 4.1 Penjelasan setiap variabel

**Wajib selalu diisi:**

| Variabel | Isi | Keterangan |
|---|---|---|
| `APP_MODE` | `api` | Mode proses. Di server mode dipaksa oleh unit systemd masing-masing (`api`/`worker` di `ExecStart`), jadi nilai di file ini tidak menentukan mode unit; migrasi dijalankan manual dengan `migrate`. |
| `APP_ENV` | `staging` / `production` | `production` menyalakan semua pemeriksaan keamanan (server **menolak start** bila syarat tak terpenuhi). Pakai `staging` untuk uji pertama. |
| `HTTP_ADDR` | `:8080` | Alamat dengar API. Caddy meneruskan ke sini. |
| `DATABASE_URL_API` | `postgres://saas_api:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable` | DSN peran API. |
| `DATABASE_URL_WORKER` | sama, user `saas_worker` | DSN peran worker. **Wajib diisi juga di proses API** — callback Duitku diproses sinkron memakai pool ini; kosong = callback balas 503. |
| `DATABASE_URL_MIGRATE` | sama, user `saas_migrate` | DSN peran migrasi. |
| `OTP_PEPPER` | hasil `openssl rand -hex 32` | Kunci HMAC untuk hash kode OTP. Production: wajib ≥ 32 karakter. |
| `PUBLIC_BASE_URL` | `https://app.<domain>` | Basis URL publik (tanpa `/` di akhir) untuk tautan undangan & purge cache. |

**Wajib di production (`APP_ENV=production`):**

| Variabel | Isi | Keterangan |
|---|---|---|
| `ADMIN_TOTP_KEY` | hasil `openssl rand -base64 32` | Kunci enkripsi secret 2FA admin. Tanpa ini server production menolak start. **Jangan diganti setelah ada admin yang setup 2FA** — secret lama tidak bisa dibuka lagi. |
| `WA_LINK_ENC_KEY` | hasil `openssl rand -base64 32` (kunci terpisah dari `ADMIN_TOTP_KEY`) | Kunci AES-256-GCM untuk token tautan personal WA Blast yang disimpan terenkripsi. Tanpa ini server production menolak start. **Jangan diganti setelah ada blast bertautan personal** — token lama tidak bisa dibuka lagi. |
| `WA_PROVIDER` | `meta` | `stub` (default) hanya mencatat OTP ke log — **ditolak di production**. `meta` = WhatsApp Cloud API resmi Meta (langsung, tanpa BSP perantara; wajib `WA_META_PHONE_NUMBER_ID` + `WA_META_ACCESS_TOKEN`, opsional `WA_META_API_VERSION` default `v26.0`, `WA_OTP_TEMPLATE` default `undangan_otp`, `WA_OTP_LANGUAGE` default `id`); nilai lain ditolak startup. Template OTP (AUTHENTICATION copy-code) + 4 template blast wajib disetujui Meta dulu — lihat §13. |
| `MAIL_PROVIDER` | nama provider email | `stub` hanya mencatat email ke log — **ditolak di production**. `smtp` = SMTP generik (wajib `SMTP_HOST`/`SMTP_FROM`, `SMTP_TLS=starttls|tls`, tautan dari `MAIL_LINK_BASE_URL`/`PUBLIC_BASE_URL`); nilai lain ditolak startup. |
| `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET_KEY` | kunci widget Turnstile dari dashboard Cloudflare | Gerbang anti-bot backlog B-2 pada OTP request (selalu), register, dan POST RSVP + ucapan publik (action `public_rsvp`/`public_wish`), diverifikasi server-side (success + hostname + action, fail-closed). Keduanya wajib di production — kosong/setengah/kunci uji Cloudflare (`1x000...`) ditolak startup. Buat widget: dashboard Cloudflare → Turnstile → Add widget, daftarkan hostname platform (`app.<domain>`) — satu hostname itu cukup untuk semua undangan, termasuk subdomain tenant/custom domain, karena widget RSVP/ucapan dirender server di iframe origin platform (`PUBLIC_BASE_URL`), bukan di hostname tamu. Salin site key + secret key. Site key yang sama wajib ditanam ke build dashboard sebagai `VITE_TURNSTILE_SITE_KEY` (§5.2) untuk form OTP/register; snapshot undangan mengambilnya dinamis dari server (rotasi kunci tidak mewajibkan publish ulang, tapi undangan terbit sebelum fitur ini wajib publish ulang sekali agar form-nya memuat widget). Hostname yang diterima server diturunkan dari `PUBLIC_BASE_URL`/`MAIL_LINK_BASE_URL`; `TURNSTILE_HOSTNAMES` (pisah koma) hanya untuk menimpa daftar itu dan wajib tetap memuat host `PUBLIC_BASE_URL` (server menolak start bila tidak). |

**Pembayaran Duitku — boleh kosong dulu:**

| Variabel | Keterangan |
|---|---|
| `DUITKU_MERCHANT_CODE` | Kode merchant dari dashboard Duitku. |
| `DUITKU_API_KEY` | API key / merchantKey Duitku. Rahasia — hanya di env server. |
| `DUITKU_BASE_URL` | Default sandbox `https://api-sandbox.duitku.com`; production `https://api-prod.duitku.com`. |
| `DUITKU_CALLBACK_URL` | `https://app.<domain>/v1/payments/callback` |
| `DUITKU_RETURN_URL` | `https://app.<domain>/paket` |

> Kedua `DUITKU_MERCHANT_CODE` + `DUITKU_API_KEY` harus diisi bersamaan
> atau keduanya kosong. Kosong = pembayaran nonaktif secara aman:
> buat order balas **503 "pembayaran belum dikonfigurasi"** (bukan error
> rusak). Panduan aktivasi: `app/docs/duitku-activation.md`.

**Storage media — boleh `local` dulu:**

| Variabel | Keterangan |
|---|---|
| `STORAGE_DRIVER` | `local` (file di disk VPS) atau `r2` (Cloudflare R2). |
| `STORAGE_LOCAL_DIR` | Default `./data/storage` (relatif ke WorkingDirectory systemd → `/opt/saas-undangan/data/storage`). |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET` | Kredensial R2, hanya bila `STORAGE_DRIVER=r2`. Panduan: `app/docs/r2-activation.md`. |
| `R2_PUBLIC_BASE` | URL publik aset R2 (custom domain) bila ada. |
| `CF_API_TOKEN`, `CF_ZONE_ID` | Token Cloudflare khusus Cache Purge satu zone — agar publish/suspend undangan langsung menginvalidasi cache edge. Kosong = purge dilewati (hanya log). |

**Opsional (ada default aman):**

| Variabel | Default | Keterangan |
|---|---|---|
| `SESSION_COOKIE_NAME` | `__Host-sid` | Wajib berawalan `__Host-` di staging/production — server menolak start tanpanya. **Perhatian:** salinan `.env.example` berisi `sid` (khusus development lokal); ubah jadi `__Host-sid` di file env server. |
| `ADMIN_SESSION_TTL` | `8h` | Umur sesi admin/support (customer tetap 30 hari, dari kode). |
| `LOG_LEVEL` | `info` | `debug` \| `info` \| `warn` \| `error`. |
| `WA_BLAST_DAILY_TENANT_CAP` | `0` | Batas kirim WA Blast harian per tenant; `0` = jumlah kuota paket owner. |
| `WA_BLAST_DAILY_GLOBAL_CAP` | `0` | Batas global harian; `0` = 5000. Circuit breaker biaya. |
| `OTP_DAILY_GLOBAL_CAP` | `0` | Circuit breaker biaya OTP global (B-2): maks kode OTP per 24 jam semua nomor; `0` = 1000. |
| `TURNSTILE_HOSTNAMES` | — | Hostname yang diterima siteverify (pisah koma); kosong = host `PUBLIC_BASE_URL` + `MAIL_LINK_BASE_URL`. Bila diisi wajib memuat host `PUBLIC_BASE_URL` (widget RSVP/ucapan dirender di origin platform). |
| `RATE_LIMIT_AUTH_PER_SEC` | `0.1667` | Rate limit per IP untuk `/v1/auth/*` (1 req / 6 dtk). |
| `RATE_LIMIT_AUTH_BURST` | `5` | Burst rate limit auth. Naikkan hanya untuk uji otomatis. |
| `DATABASE_URL` | — | DSN fallback tunggal bila DSN per-peran tidak diisi. Untuk production pakai DSN per-peran. |

> **Dashboard & landing tidak punya env runtime.** Dashboard hasil build
> adalah file statis satu origin dengan API. Env front-end hanya dua,
> keduanya di `apps/dashboard/.env.example`: `VITE_API_TARGET` (proxy
> pengembangan lokal saja) dan `VITE_TURNSTILE_SITE_KEY` (site key
> publik Turnstile, **ditanam saat build** — wajib diisi pada build
> production, §5.2; menggantinya = build ulang). Landing tidak membaca
> env sama sekali (domain masih placeholder `platform.id` di
> `apps/landing/src/lib/data.ts` — ganti sebelum launch).

### 4.2 Contoh isi minimal — staging (uji pertama)

```ini
APP_MODE=api
APP_ENV=staging
HTTP_ADDR=:8080
DATABASE_URL_API=postgres://saas_api:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
DATABASE_URL_WORKER=postgres://saas_worker:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
DATABASE_URL_MIGRATE=postgres://saas_migrate:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
OTP_PEPPER=<hasil-openssl-rand-hex-32>
SESSION_COOKIE_NAME=__Host-sid
PUBLIC_BASE_URL=https://app.<domain>
STORAGE_DRIVER=local
```

Di `staging`, `WA_PROVIDER=stub` & `MAIL_PROVIDER=stub` **diizinkan**
(OTP/email hanya tercatat di log sebagai awalan hash),
`ADMIN_TOTP_KEY` yang kosong akan diganti kunci ephemeral (2FA tidak
bertahan restart), dan `WA_LINK_ENC_KEY` yang kosong memakai kunci
turunan konstanta dev (token tautan blast staging bisa dibuka siapa pun
yang membaca repo — jangan pakai untuk data nyata). Begitu pindah ke
`production`, keempatnya wajib nyata — server menolak start bila tidak.
Satu yang wajib sejak staging: `SESSION_COOKIE_NAME=__Host-sid` (nilai
`sid` dari `.env.example` hanya untuk development lokal).

---

## 5. Build & migrasi

> **Semua build di bab ini jalan sebagai user `saas`, bukan user sudo
> biasa.** Sejak §1.6 seluruh `/opt/saas-undangan` dimiliki `saas` dan
> repo di §2 di-clone sebagai `saas`, jadi user sudo biasa tidak bisa
> menulis ke mana pun yang dibutuhkan build: binary ke
> `/opt/saas-undangan/bin/`, `node_modules/` di dalam repo, dan hasil
> dashboard ke `/opt/saas-undangan/dashboard/` — semuanya
> `Permission denied`. Opsi `-H` membuat cache Go/npm masuk ke home
> `saas` (bukan home user sudo), dan `PATH` Go disebut eksplisit
> karena §1.3 hanya menambahkannya ke `~/.profile` user sudo.

### 5.1 Build backend (satu binary untuk tiga mode)

```bash
sudo -H -u saas bash -c 'export PATH=$PATH:/usr/local/go/bin; \
  cd /opt/saas-undangan/src/app/services/api && \
  go build -o /opt/saas-undangan/bin/server ./cmd/server'
```

### 5.2 Build dashboard

Build production WAJIB menyertakan `VITE_TURNSTILE_SITE_KEY` (site key
publik yang sama dengan `TURNSTILE_SITE_KEY` di api.env) — tanpa itu
widget Turnstile tidak tampil di form OTP/register dan server menolak
keduanya dengan 403:

```bash
sudo -H -u saas bash -c 'cd /opt/saas-undangan/src/app/apps/dashboard && \
  npm ci && VITE_TURNSTILE_SITE_KEY=<site-key-publik> npm run build && \
  cp -r dist/* /opt/saas-undangan/dashboard/'
```

### 5.3 Build landing (untuk Cloudflare Pages — lihat langkah 7.3)

```bash
sudo -H -u saas bash -c 'cd /opt/saas-undangan/src/app/apps/landing && \
  npm ci && npm run build'   # hasil di folder build/
```

### 5.4 Migrasi database

```bash
# Migrasi jalan sebagai user saas (satu-satunya non-root yang boleh
# membaca api.env — folder 750 + file 640 root:saas, lihat §1.6/§4).
# JANGAN source api.env sebagai user sudo biasa: izinnya ditolak
# (Permission denied), shell tetap lanjut tanpa env, dan migrasi
# berjalan tanpa DSN lalu gagal konek ke database default.
sudo -u saas bash -c 'set -a; . /etc/saas-undangan/api.env; set +a; \
  APP_MODE=migrate exec /opt/saas-undangan/bin/server'
```

Berhasil bila log menunjukkan migrasi sampai versi terakhir (21 saat panduan ini ditulis) dan proses keluar
dengan sendirinya. Ulangi langkah ini setiap rilis yang membawa migrasi
baru (aman dijalankan berulang — yang sudah diterapkan dilewati).

### 5.5 Rapikan kepemilikan

```bash
sudo chown -R saas:saas /opt/saas-undangan
```

---

## 6. Jalankan dengan systemd

```bash
sudo cp /opt/saas-undangan/src/app/infra/systemd/saas-api.service \
        /opt/saas-undangan/src/app/infra/systemd/saas-worker.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now saas-api saas-worker
```

Cek status & log:

```bash
systemctl status saas-api saas-worker
journalctl -u saas-api -f          # log API (Ctrl+C untuk berhenti)
journalctl -u saas-worker -n 50    # 50 baris log worker terakhir
curl -s http://127.0.0.1:8080/healthz   # {"status":"ok"}
curl -s http://127.0.0.1:8080/readyz    # {"status":"ready"}
```

Kedua unit membaca env yang sama (`/etc/saas-undangan/api.env`), tetapi
mode masing-masing dipaksa di `ExecStart` unit (`APP_MODE=api` /
`APP_MODE=worker`) — bukan lewat `Environment=`, karena systemd
menetapkan `EnvironmentFile=` menimpa `Environment=`, sehingga cara lama
membuat unit worker diam-diam jalan sebagai API kedua. Restart setelah
ubah env:

```bash
sudo systemctl restart saas-api saas-worker
```

---

## 7. DNS, domain & Caddy

### 7.1 DNS

| Record | Tipe | Nilai | Keterangan |
|---|---|---|---|
| `app.<domain>` | A | IP VPS | Dashboard + API. Bila DNS di Cloudflare, set **DNS only** (awan abu-abu) agar Caddy bisa menerbitkan sertifikat Let's Encrypt sendiri. |
| `<domain>` (apex) | — | Cloudflare Pages | Landing terhubung lewat dashboard Cloudflare Pages (custom domain), bukan record manual. |
| `*.<domain>` | — | (persiapan) | Wildcard untuk subdomain undangan. **Belum wajib**: saat ini undangan tersaji di path `https://app.<domain>/i/<slug>`. Siapkan wildcard di Cloudflare bila nanti undangan pindah ke subdomain per-undangan. |

### 7.2 Caddy di VPS

```bash
sudo cp /opt/saas-undangan/src/app/infra/caddy/Caddyfile /etc/caddy/Caddyfile
sudo nano /etc/caddy/Caddyfile   # ganti app.platform.id -> app.<domain> milikmu
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

Caddy otomatis mengurus sertifikat TLS (Let's Encrypt) dan redirect
HTTP → HTTPS. Log akses tertulis di `/var/log/caddy/app-access.log`.

### 7.3 Landing di Cloudflare Pages

1. Di dashboard Cloudflare → Workers & Pages → Create → Pages → Upload
   assets (atau hubungkan repo GitHub nanti).
2. Upload isi folder `apps/landing/build/` hasil langkah 5.3.
3. Tambahkan custom domain apex `<domain>` di proyek Pages tersebut.

---

## 8. Backup harian

```bash
# Ganti <pass> di bawah dengan password saas_backup dari langkah 3 —
# heredoc ini menulis apa adanya, placeholder yang tertinggal membuat
# backup gagal autentikasi tiap malam.
sudo tee /etc/saas-undangan/backup.env >/dev/null <<'EOF'
BACKUP_DATABASE_URL=postgres://saas_backup:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
BACKUP_DIR=/var/backups/saas-undangan
BACKUP_RETENTION_DAYS=7
EOF
sudo chmod 600 /etc/saas-undangan/backup.env

# Beri peran backup akses baca-penuh (sekali, setelah migrasi pertama).
# WAJIB dua-duanya: pg_read_all_data (SELECT semua tabel/view/sequence,
# termasuk yang dibuat migrasi berikutnya) + BYPASSRLS. SELECT saja TIDAK
# cukup: banyak tabel memakai Row Level Security, dan pg_dump secara
# default menolak (error "query would be affected by row-level security
# policy") bila peran backup tidak bisa melewati RLS — backup gagal total.
sudo -u postgres psql -d saas_undangan -c "ALTER ROLE saas_backup BYPASSRLS; GRANT pg_read_all_data TO saas_backup;"

sudo cp /opt/saas-undangan/src/app/infra/scripts/backup-postgres.sh /opt/saas-undangan/scripts/
sudo chmod +x /opt/saas-undangan/scripts/backup-postgres.sh
sudo cp /opt/saas-undangan/src/app/infra/systemd/saas-backup.service \
        /opt/saas-undangan/src/app/infra/systemd/saas-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now saas-backup.timer
sudo systemctl start saas-backup.service        # uji satu kali jalan
ls -lh /var/backups/saas-undangan/               # harus ada file .dump
```

> Backup ini masih berada **di dalam VPS yang sama**. Atur salinan keluar
> (rsync/rclone ke penyimpananmu) secara terpisah — backup satu mesin
> bukan backup.

---

## 9. Akun admin pertama + 2FA

Tidak ada endpoint promosi admin (disengaja). Alurnya:

1. Daftar akun biasa lewat dashboard (`https://app.<domain>` → Daftar)
   dengan email yang akan jadi admin.
2. Promosikan langsung di database:

```bash
sudo -u postgres psql -d saas_undangan -c \
  "UPDATE users SET role = 'admin' WHERE email = 'email-kamu@contoh.id';"
```

3. Login lagi, buka **Panel Admin** di dashboard, lalu aktifkan 2FA TOTP
   dari tab Keamanan (scan QR ke aplikasi authenticator, simpan 10 kode
   pemulihan di tempat aman). Jalur API juga tersedia — lihat
   `app/docs/deployment.md` §9.

Tanpa 2FA aktif, semua route `/v1/admin/*` menolak dengan 403, dan sesi
admin hanya berumur 8 jam.

---

## 10. Verifikasi akhir (checklist smoke test)

Jalankan berurutan; semua harus lulus sebelum dinyatakan jalan:

```bash
curl -s https://app.<domain>/healthz                       # {"status":"ok"}
curl -s https://app.<domain>/readyz                        # {"status":"ready"}
curl -s https://app.<domain>/v1/packages                   # 3 paket (149/299/449rb)
curl -s https://app.<domain>/v1/admin/stats -o /dev/null -w "%{http_code}\n"   # 401 (tanpa sesi)
curl -s https://app.<domain>/i/contoh -o /dev/null -w "%{http_code}\n"         # 404 (slug belum ada)
```

Lalu uji manual lewat browser:

- [ ] Buka `https://app.<domain>` → halaman login dashboard tampil.
- [ ] Daftar akun baru → login berhasil. Catatan: selama
      `MAIL_PROVIDER=stub`, email verifikasi/reset **tidak terkirim** dan
      tokennya sengaja tidak ditulis utuh ke log (hanya awalan hash) —
      jadi verifikasi email belum bisa diselesaikan di staging. Itu
      batasan stub yang disengaja, bukan bug; pasang provider email nyata
      untuk mengaktifkannya.
- [ ] Login → Beranda tampil, checklist onboarding 0/5.
- [ ] Menu Paket → 3 paket tampil. Klik Beli →
      - staging tanpa Duitku: muncul error **503 "pembayaran belum
        dikonfigurasi"** — ini **benar** (fail-closed), bukan bug.
      - dengan Duitku sandbox terisi: diarahkan ke halaman bayar Duitku.
- [ ] Selesaikan pembayaran sandbox → order lunas → undangan draft
      otomatis dibuat.
- [ ] Buka Design → isi data contoh → Publish.
- [ ] Buka `https://app.<domain>/i/<slug>` tanpa login → undangan tampil.
- [ ] Kirim RSVP dari halaman undangan → muncul di dashboard (Tamu).
- [ ] Login sebagai admin → Panel Admin terbuka setelah verifikasi TOTP.

---

## 11. Update & rollback

### 11.1 Update ke versi terbaru

```bash
# Semua sebagai user saas (pemilik /opt/saas-undangan + repo, lihat §5):
# sebagai user sudo biasa, git menolak repo milik user lain
# ("detected dubious ownership") dan build/salin kena Permission denied.
sudo -H -u saas bash -c 'export PATH=$PATH:/usr/local/go/bin; \
  cd /opt/saas-undangan/src/app && git pull && \
  cp /opt/saas-undangan/bin/server /opt/saas-undangan/bin/server.prev && \
  cd services/api && go build -o /opt/saas-undangan/bin/server ./cmd/server && \
  cd ../../apps/dashboard && npm ci && VITE_TURNSTILE_SITE_KEY=<site-key-publik> npm run build && \
  cp -r dist/* /opt/saas-undangan/dashboard/'

# Migrasi jalan sebagai user saas (satu-satunya non-root yang boleh
# membaca api.env — folder 750 + file 640 root:saas, lihat §1.6/§4).
# JANGAN source api.env sebagai user sudo biasa: izinnya ditolak
# (Permission denied), shell tetap lanjut tanpa env, dan migrasi
# berjalan tanpa DSN lalu gagal konek ke database default.
sudo -u saas bash -c 'set -a; . /etc/saas-undangan/api.env; set +a; \
  APP_MODE=migrate exec /opt/saas-undangan/bin/server'

sudo systemctl restart saas-api saas-worker
curl -s http://127.0.0.1:8080/readyz                  # pastikan "ready"
```

Landing: build ulang `apps/landing` lalu upload ulang ke Cloudflare Pages.

### 11.2 Rollback

**Kode saja** (paling sering cukup):

```bash
sudo -u saas cp /opt/saas-undangan/bin/server.prev /opt/saas-undangan/bin/server
sudo systemctl restart saas-api saas-worker
# atau dari git (sebagai saas, pemilik repo):
sudo -H -u saas bash -c 'cd /opt/saas-undangan/src/app && git log --oneline -5'
sudo -H -u saas bash -c 'cd /opt/saas-undangan/src/app && \
  git checkout <commit-sebelumnya> -- .'   # lalu build ulang (11.1)
```

**Database:** binary `server` hanya menyediakan migrasi naik
(`APP_MODE=migrate`) — tidak ada mode turun dan panduan ini tidak
memasang CLI goose, jadi penurunan versi skema bukan jalur yang
didukung di sini (dan tidak aman bila migrasi sudah membawa data yang
tidak bisa kembali, mis. constraint yang menyempit). Jalur paling aman
untuk data adalah restore dump. Restore jalan **sebagai user saas**:
file dump berizin 600 milik saas, jadi user sudo biasa kena
`Permission denied` membacanya.

```bash
sudo systemctl stop saas-api saas-worker
sudo -u saas pg_restore -d "postgres://saas_migrate:<pass>@127.0.0.1:5432/saas_undangan" -c \
  /var/backups/saas-undangan/<file-terbaru>.dump
sudo systemctl start saas-api saas-worker
```

Uji restore di staging secara berkala — backup yang belum pernah
di-restore dianggap tidak ada.

---

## 12. Troubleshooting

| Gejala | Penyebab paling mungkin | Solusi |
|---|---|---|
| Server menolak start, log menyebut `ADMIN_TOTP_KEY` / `WA_LINK_ENC_KEY` / `SESSION_COOKIE_NAME` / `OTP_PEPPER` / `stub dilarang di production` | Pemeriksaan production bekerja sebagaimana mestinya | Isi variabel yang disebut di `/etc/saas-undangan/api.env` (lihat §4), atau turunkan `APP_ENV=staging` untuk uji. |
| Server menolak start, log menyebut `WA_PROVIDER "..." belum didukung` / `MAIL_PROVIDER "..." belum didukung` | Nilai provider tidak dikenal — WA hanya `stub\|meta`, email hanya `stub\|smtp` (fail-closed, bukan diam-diam jatuh ke stub) | Isi `WA_PROVIDER=meta` + `WA_META_PHONE_NUMBER_ID`/`WA_META_ACCESS_TOKEN` dan `MAIL_PROVIDER=smtp` + `SMTP_*` (§4/§13), atau `stub` untuk staging saja. |
| `connection refused` ke database / readyz gagal | PostgreSQL mati, atau DSN salah password/peran | `systemctl status postgresql`; uji `psql "<DSN>" -c 'select 1'` per peran; cek `journalctl -u saas-api`. |
| Server gagal start, log menyebut `cannot parse ... invalid port` padahal port DSN benar | Password database mengandung `/` (mis. hasil `openssl rand -base64`) yang ditempel mentah ke DSN URL — `/` memotong URL sebelum host | Ganti password peran itu dengan hasil `openssl rand -hex 24` (di database + `api.env`/`backup.env`), atau percent-encode passwordnya di DSN (§3). |
| Buat order balas **503 "pembayaran belum dikonfigurasi"** | `DUITKU_MERCHANT_CODE`/`DUITKU_API_KEY` kosong | Memang fail-closed. Isi kredensial (sandbox dulu) — `app/docs/duitku-activation.md`. |
| Callback Duitku balas 503 | `DATABASE_URL_WORKER` kosong di env proses API | Isi DSN worker di `api.env`, restart `saas-api`. |
| Caddy balas 502 | Proses Go mati / belum jalan | `systemctl status saas-api`; `journalctl -u saas-api -n 50`. |
| Sertifikat TLS tidak terbit | Record `app` masih di-proxy Cloudflare (awan oranye) atau port 80/443 tertutup | Set record ke DNS only; cek `sudo ufw status`. |
| Blast tidak terkirim / pembayaran tidak terekonsiliasi | Worker mati | `systemctl status saas-worker` — worker wajib jalan selalu. |
| OTP / email verifikasi tidak sampai | Provider masih `stub` | Memang begitu: stub hanya mencatat awalan hash ke log (`journalctl -u saas-api`), token utuh sengaja tidak dicatat. Verifikasi email/OTP baru berfungsi setelah provider nyata dipasang (wajib di production). |
| Media/undangan 404 setelah publish | `STORAGE_DRIVER=r2` tapi kredensial R2 belum lengkap, atau `PUBLIC_BASE_URL` salah | Cek env storage (§4); panduan `app/docs/r2-activation.md`. |
| `permission denied` menulis `/opt/saas-undangan/data` | Kepemilikan folder berubah (mis. build sebagai root) | `sudo chown -R saas:saas /opt/saas-undangan`. |
| Login beruntun kena 429 saat pengujian | Rate limit auth (1 req/6 dtk, burst 5) bekerja | Tunggu beberapa detik; untuk uji otomatis saja naikkan `RATE_LIMIT_AUTH_*`. |
| Port 8080 sudah dipakai | Ada proses lain di `:8080` | `sudo ss -ltnp \| grep 8080`; ganti `HTTP_ADDR` atau matikan prosesnya. |
| Migrasi langsung mati dengan `ADMIN_TOTP_KEY wajib diisi di production` (atau `OTP_PEPPER` / `WA_LINK_ENC_KEY` / `stub dilarang`) padahal cuma mau migrasi | Migrasi dijalankan dengan hanya `APP_MODE`/`APP_ENV`/DSN; validasi production di config berlaku untuk **semua** mode termasuk `migrate`, jadi proses ditolak sebelum menyentuh database | Source `api.env` penuh sebagai `saas` seperti §5.4 — jangan rakit env migrasi sendiri. |
| `Permission denied` saat `. /etc/saas-undangan/api.env`, lalu migrasi gagal konek | api.env disource sebagai user sudo biasa; folder env 750 + file 640 `root:saas` hanya mengizinkan root & user saas | Jalankan migrasi sebagai saas: `sudo -u saas bash -c 'set -a; . /etc/saas-undangan/api.env; set +a; APP_MODE=migrate exec /opt/saas-undangan/bin/server'` (§5.4). |
| `Permission denied` saat `go build`/`npm ci`/`cp -r dist/*`, atau `git pull` menolak `detected dubious ownership` | Build/update dijalankan sebagai user sudo biasa, padahal `/opt/saas-undangan` + repo dimiliki user `saas` (§1.6/§2) | Jalankan build, `git pull`, dan salin hasil sebagai `saas`: `sudo -H -u saas bash -c '...'` (§5/§11.1). |
| `saas-worker` crash-loop `address already in use`, atau log menyebut `APP_ENV tidak dikenal` | Unit worker lama (mode lewat `Environment=`, kalah dari file env) jalan sebagai API kedua; atau ada komentar sebaris di belakang nilai `api.env` | Ambil unit terbaru dari repo (`ExecStart` memaksa `APP_MODE`), `daemon-reload`, restart; hapus komentar sebaris di `api.env` (komentar di baris sendiri). |

---

## 13. Yang masih stub / belum aktif

Fitur berikut **sengaja fail-closed** (menolak secara aman, bukan
berjalan setengah-setengah) sampai kredensialnya kamu isi:

| Fitur | Keadaan sekarang | Cara mengaktifkan |
|---|---|---|
| Pembayaran Duitku | Order balas 503; callback 503 | Isi `DUITKU_*` (sandbox → produksi). `app/docs/duitku-activation.md` |
| Media di R2 | Default `STORAGE_DRIVER=local` (disk VPS) | Set `r2` + kredensial R2. `app/docs/r2-activation.md` |
| WA Blast & OTP WhatsApp | `WA_PROVIDER=meta` (WhatsApp Cloud API resmi Meta) sudah terimplementasi; `stub` hanya log dan **ditolak di production**. Dari sisi kode `APP_ENV=production` kini bisa start dengan `meta`+`smtp` | Buat WhatsApp Business Account + nomor terdaftar, setujui template OTP AUTHENTICATION copy-code + 4 template blast, isi `WA_META_*`. Turnstile (baris bawah) wajib terisi kuncinya sebelum dipasang ke publik. `app/docs/wa-blast-activation.md` |
| Email verifikasi & reset | `MAIL_PROVIDER=smtp` + kredensial SMTP provider pilihan (implementasi SMTP generik sudah ada; `stub` hanya log dan ditolak di production) | Isi env SMTP dari provider email pilihan. |
| Purge cache Cloudflare | Dilewati (log) bila token kosong | Isi `CF_API_TOKEN` + `CF_ZONE_ID`. |
| Turnstile OTP, register, RSVP & ucapan publik | Terpasang di kode (backlog B-2 tuntas): verifikasi server-side fail-closed, wajib di production; tanpa kunci server menolak start. Widget RSVP/ucapan dirender di iframe origin platform sehingga satu hostname widget melayani semua undangan/custom domain | Buat widget di dashboard Cloudflare (hostname `app.<domain>` saja), isi `TURNSTILE_SITE_KEY` + `TURNSTILE_SECRET_KEY` di api.env dan `VITE_TURNSTILE_SITE_KEY` saat build dashboard (§5.2). Undangan yang terbit sebelum fitur ini wajib publish ulang sekali. Sisa jujur di luar B-2: klaim gift-registry hanya dilindungi limiter per-IP — lihat `app/docs/backlog.md` §0f. |

Urutan aktivasi yang disarankan: Duitku sandbox → R2 → email → WhatsApp
(terakhir, karena persetujuan template Meta memakan waktu paling lama).

---

## 14. Menjalankan lokal (pengembangan, opsional)

Di mesin dev, cukup PostgreSQL via Docker + dua perintah. Panduan lokal
lengkap (termasuk macOS tanpa Docker) ada di `LOCAL-INSTALL.md`; ringkasnya,
dari **root repo** (folder yang langsung berisi `services/`, `apps/`,
`infra/` — hasil clone repo ini, namanya tergantung folder clone-mu):

```bash
docker compose -f infra/docker-compose.yml up -d   # PostgreSQL 16 (peran dev otomatis)
cp services/api/.env.example services/api/.env     # JANGAN commit .env
# Samakan port API dengan proxy dashboard: vite.config.ts mem-proxy ke
# 127.0.0.1:18080 secara default, sedangkan .env.example memakai :8080 —
# tanpa penyamaan ini dashboard dev tidak bisa menjangkau API.
sed -i.bak 's/^HTTP_ADDR=:8080/HTTP_ADDR=:18080/; s#^PUBLIC_BASE_URL=http://localhost:8080#PUBLIC_BASE_URL=http://localhost:18080#' services/api/.env
set -a; . services/api/.env; set +a
make migrate && make dev                            # API di :18080 (mode api)
# terminal lain: make worker
cd apps/dashboard && npm ci && npm run dev          # dashboard di :5173 (proxy ke API :18080)
```

Selamat deploy. Bila ada langkah yang tidak cocok dengan keadaan VPS-mu,
catat bedanya dan perbarui dokumen ini — panduan yang akurat lebih
berharga daripada panduan yang lengkap tapi basi.
