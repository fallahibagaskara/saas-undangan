# Panduan Deploy — SaaS Undangan Digital (VPS)

Deploy staging/production dari nol. **Tidak ada deploy yang dilakukan dari
dokumen ini** — dokumen ini adalah resep; eksekusi dilakukan saat VPS &
domain tersedia. Semua kredensial ASLI hanya lewat Secure Vault / env server,
tidak pernah ditulis di repo.

## 0. Input yang menunggu owner (blocker deploy)

| # | Input | Keterangan |
|---|-------|------------|
| 1 | **Host VPS + akses SSH** | Alamat IP/hostname, user sudo, dan cara login (key SSH). OS: Ubuntu 24.04 LTS. |
| 2 | **Domain platform final** | Nama domain (dipakai: `app.<domain>` untuk dashboard+API, apex untuk landing Pages, dan sebagai display name WhatsApp). Saat ini placeholder `platform.id`. |
| 3 | **Kredensial Duitku** | Sandbox dulu (merchant code + API key via Secure Vault), lalu produksi. Lihat `docs/duitku-activation.md`. |
| 4 | **Cloudflare R2** | Account ID + access key + secret + bucket; aktivasi R2 mewajibkan payment method di akun Cloudflare (keputusan billing owner). Lihat `docs/r2-activation.md`. |
| 5 | **WhatsApp Business (Meta)** | WhatsApp Business Account + nomor terdaftar + access token system user; template OTP + blast harus disetujui Meta dulu. Provider di kode: `WA_PROVIDER=meta` (Cloud API resmi, tanpa BSP perantara). Lihat `docs/wa-blast-activation.md`. |
| 6 | **Provider email** | SMTP/API key untuk email verifikasi & reset. Email sudah bisa lewat **SMTP generik** (`TURNSTILE_SITE_KEY=<site-key-publik-cloudflare>
TURNSTILE_SECRET_KEY=<secret-key-cloudflare>
MAIL_PROVIDER=smtp` + `SMTP_*`) dan WA lewat **Meta Cloud API** (`WA_PROVIDER=meta` + `WA_META_*`) — dari sisi kode `APP_ENV=production` kini bisa start; yang menahan launch publik tinggal kredensial/template disetujui + kunci Turnstile (kode B-2 terpasang, wajib di production). |
| 7 | **ADMIN_TOTP_KEY** | Kunci enkripsi secret TOTP admin: `openssl rand -base64 32`. Tanpa ini server production menolak start. |
| 8 | **WA_LINK_ENC_KEY** | Kunci enkripsi token tautan personal WA Blast: `openssl rand -base64 32` (kunci terpisah dari ADMIN_TOTP_KEY). Tanpa ini server production menolak start. |

Tanpa butir 1–2 deploy tidak bisa dimulai; butir 3–6 bisa menyusul (fitur
terkait fail-closed sampai kredensial diisi — pembayaran 503, media local,
blast stub ditolak di production).

## 1. Siapkan VPS (Ubuntu 24.04)

Blok perintah tanpa `sudo` di dokumen ini mengasumsikan shell **root**
(login root atau `sudo -i` dulu) — sebagai user sudo biasa perintah
`apt`/`useradd`/`mkdir /opt/...` di bawah semuanya ditolak izin.
Prasyarat Go + Node untuk build §3 tidak diulang di sini: ikuti
`INSTALL.md` §1.3 (Go) dan §1.4 (Node 22) lebih dulu, atau build di
mesin lain lalu salin binary + `dist/`.

```bash
# Sebagai root:
apt update && apt upgrade -y
apt install -y postgresql-16 curl git ufw fail2ban
timedatectl set-timezone Asia/Jakarta
useradd -m -s /bin/bash saas
ufw allow 22/tcp && ufw allow 80/tcp && ufw allow 443/tcp && ufw --force enable
mkdir -p /opt/saas-undangan/bin /opt/saas-undangan/data /opt/saas-undangan/scripts \
  /opt/saas-undangan/dashboard /etc/saas-undangan /var/backups/saas-undangan
chown -R saas:saas /opt/saas-undangan /var/backups/saas-undangan
# 750 root:saas (bukan 700 root): migrasi manual jalan sebagai user saas
# dan harus bisa membaca api.env; systemd membaca EnvironmentFile
# sebagai root sehingga unit tidak terpengaruh.
chown root:saas /etc/saas-undangan
chmod 750 /etc/saas-undangan
```

## 2. PostgreSQL 16 + tiga peran

```sql
-- Sebagai postgres (sudo -u postgres psql):
CREATE ROLE saas_migrate LOGIN PASSWORD '<acak-kuat>';
-- Database WAJIB dimiliki saas_migrate: migrasi pertama membuat ekstensi
-- pgcrypto + tabel di skema public; PostgreSQL 15+ menolak keduanya untuk
-- peran bukan pemilik database (permission denied 42501) — terbukti uji
-- lokal 2026-12-12 mengikuti panduan ini apa adanya.
CREATE DATABASE saas_undangan OWNER saas_migrate;
CREATE ROLE saas_api LOGIN PASSWORD '<acak-kuat>';
CREATE ROLE saas_worker LOGIN PASSWORD '<acak-kuat>';
-- Peran backup (baca-penuh + BYPASSRLS — untuk pg_dump harian):
CREATE ROLE saas_backup LOGIN PASSWORD '<acak-kuat>';
-- saas_migrate adalah pemilik skema (menjalankan migrasi goose).
-- Password JANGAN ditulis di dokumen — simpan di password manager owner.
-- Buat password dengan `openssl rand -hex 24`, BUKAN `-base64`: password
-- ditempel mentah ke DSN URL (postgres://user:<pass>@host/...), dan '/'
-- dari base64 memotong URL sehingga pgx gagal parse ("invalid port")
-- — ±40% peluang per password. Password non-hex yang mengandung
-- / @ : ? # wajib di-percent-encode sebelum masuk DSN.
```

Peran runtime dihubungkan ke database oleh migrasi 00003 (grant + RLS).
`saas_backup` diberi `pg_read_all_data` + `BYPASSRLS` setelah migrasi pertama jalan (lihat §5; SELECT saja gagal di tabel ber-RLS).

## 3. Ambil kode + build

```bash
# Clone dulu (langkah ini dulu hilang dari panduan ini — semua path
# relatif app/... di bawahnya mengasumsikan folder yang tidak pernah
# dibuat, dan cd kedua di blok build lama pasti gagal karena cd pertama
# sudah pindah ke app/services/api). Root repo GitHub adalah folder app/
# itu sendiri; taruh clone persis seperti INSTALL.md §2:
sudo -u saas git clone <url-repo-github> /opt/saas-undangan/src/app
# Build WAJIB sebagai user saas pemilik repo + /opt/saas-undangan
# (sama seperti INSTALL.md §5). Sebagai root pun gagal: `go build` di
# repo milik user lain ditolak git ("error obtaining VCS status:
# detected dubious ownership") saat stamping versi; sebagai user sudo
# biasa, go build/npm ci/cp dist/* semuanya Permission denied.
# Opsi -H: cache Go/npm masuk home saas. PATH Go eksplisit karena
# INSTALL.md §1.3 hanya menambahkannya ke ~/.profile user sudo.
# Semua path ABSOLUT — aman dijalankan dari direktori mana pun.
sudo -H -u saas bash -c 'export PATH=$PATH:/usr/local/go/bin; \
  cd /opt/saas-undangan/src/app/services/api && \
  go build -o /opt/saas-undangan/bin/server ./cmd/server'
# Dashboard (Vite):
sudo -H -u saas bash -c 'cd /opt/saas-undangan/src/app/apps/dashboard && \
  npm ci && VITE_TURNSTILE_SITE_KEY=<site-key-publik> npm run build && cp -r dist/* /opt/saas-undangan/dashboard/'
# Landing (SvelteKit) TIDAK dibangun di VPS — deploy ke Cloudflare Pages
# (lihat apps/landing/README.md). Apex domain diarahkan ke Pages.
chown -R saas:saas /opt/saas-undangan
```

## 4. File env — `/etc/saas-undangan/api.env` (0640, root:saas)

Salin dari `services/api/.env.example` lalu isi, lalu `chown root:saas` +
`chmod 640` (bukan 600 — user saas harus bisa membacanya saat migrasi
manual; user lain tetap terkunci). Yang wajib di production:

```
APP_MODE=api
APP_ENV=production
HTTP_ADDR=:8080
DATABASE_URL_API=postgres://saas_api:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
DATABASE_URL_WORKER=postgres://saas_worker:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
DATABASE_URL_MIGRATE=postgres://saas_migrate:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
OTP_PEPPER=<acak-min-32-karakter>
ADMIN_TOTP_KEY=<base64-32-byte>
WA_LINK_ENC_KEY=<base64-32-byte>
SESSION_COOKIE_NAME=__Host-sid
ADMIN_SESSION_TTL=8h
WA_PROVIDER=meta
WA_META_PHONE_NUMBER_ID=<digit-id-nomor-pengirim-meta>
WA_META_ACCESS_TOKEN=<redacted>
MAIL_PROVIDER=smtp
SMTP_HOST=<host-smtp-provider>
SMTP_PORT=587
SMTP_USERNAME=<username-smtp>
SMTP_PASSWORD=<redacted>
SMTP_FROM=Undangan Digital <noreply@app.<domain>>
SMTP_TLS=starttls
STORAGE_DRIVER=r2
R2_ACCOUNT_ID=...
R2_ACCESS_KEY_ID=...
R2_SECRET_ACCESS_KEY=...
R2_BUCKET=...
# Purge cache Cloudflare:
CF_API_TOKEN=...
CF_ZONE_ID=...
PUBLIC_BASE_URL=https://app.<domain>
# Duitku: sandbox dulu; DUITKU_BASE_URL wajib diganti ke api-prod saat
# naik produksi (default kode adalah sandbox — tanpa baris ini pembayaran
# production diam-diam tetap menembak sandbox, hanya peringatan log):
DUITKU_MERCHANT_CODE=...
DUITKU_API_KEY=...
DUITKU_BASE_URL=https://api-sandbox.duitku.com
DUITKU_CALLBACK_URL=https://app.<domain>/v1/payments/callback
DUITKU_RETURN_URL=https://app.<domain>/paket
```

Catatan format file ini (dibaca systemd `EnvironmentFile=`): **jangan tulis
komentar sebaris di belakang nilai** — systemd tidak mengenalnya, komentar
ikut jadi bagian nilai (mis. `APP_ENV=production # ...` membuat APP_ENV
tidak persis `production` dan cek production terlewati). Komentar selalu
di baris sendiri. Kunci dibuat dengan `openssl rand -base64 32` (dua kunci
terpisah); `SESSION_COOKIE_NAME` wajib diganti dari `sid` bawaan
`.env.example`; `OTP_PEPPER` placeholder `.env.example` sengaja pendek
agar production menolaknya — buat dengan `openssl rand -hex 32`;
`WA_PROVIDER=meta` adalah WhatsApp Cloud API resmi Meta (langsung,
tanpa BSP perantara): wajib `WA_META_PHONE_NUMBER_ID` +
`WA_META_ACCESS_TOKEN` (server menolak start bila tidak lengkap),
opsional `WA_META_API_VERSION` (default `v26.0`), `WA_OTP_TEMPLATE`
(default `undangan_otp`, template AUTHENTICATION copy-code yang
disetujui Meta), `WA_OTP_LANGUAGE` (default `id`). Email nyata lewat
`MAIL_PROVIDER=smtp` + `SMTP_*` di atas (+ `MAIL_LINK_BASE_URL` bila
origin dashboard beda dari `PUBLIC_BASE_URL`); `STORAGE_DRIVER=local`
hanya dev. Turnstile (backlog B-2, tuntas: OTP request + register +
POST RSVP/ucapan publik) wajib di production: buat widget di
dashboard Cloudflare dengan hostname `app.<domain>` saja — widget
RSVP/ucapan dirender server di iframe origin platform
(`PUBLIC_BASE_URL`), jadi subdomain tenant/custom domain tidak perlu
didaftarkan satu per satu — isi `TURNSTILE_SITE_KEY` +
`TURNSTILE_SECRET_KEY` di atas, dan tanam site key yang sama ke build
dashboard sebagai `VITE_TURNSTILE_SITE_KEY` (build-time; tanpa itu
form OTP/register tidak menampilkan widget dan server membalas 403;
snapshot undangan mengambil site key dinamis dari server). Hostname
yang diterima siteverify diturunkan dari
`PUBLIC_BASE_URL`/`MAIL_LINK_BASE_URL` — `TURNSTILE_HOSTNAMES` (pisah
koma) hanya untuk menimpa daftar itu dan wajib tetap memuat host
`PUBLIC_BASE_URL`; server menolak start bila Turnstile aktif tapi
`PUBLIC_BASE_URL` kosong/bukan https di production/host-nya di luar
allowlist.
`OTP_DAILY_GLOBAL_CAP` opsional (circuit breaker biaya OTP global,
default 1000 kode/24 jam). Untuk uji staging tanpa kredensial nyata, keduanya boleh
`stub` (OTP/email hanya tercatat sebagai awalan hash di log).

Config menolak start di production bila: `OTP_PEPPER` < 32 karakter,
`ADMIN_TOTP_KEY` kosong/tidak valid, `WA_LINK_ENC_KEY` kosong/tidak valid,
`WA_PROVIDER=stub`, `MAIL_PROVIDER=stub`, `TURNSTILE_SITE_KEY`/
`TURNSTILE_SECRET_KEY` kosong/setengah/berisi kunci uji Cloudflare,
`SESSION_COOKIE_NAME` tidak berawalan `__Host-` (berlaku juga di
staging), atau pool sistem memakai peran yang sama dengan pool API.

## 5. Migrasi

```bash
# Sekali saja (dan setiap rilis yang membawa migrasi baru).
# WAJIB source api.env PENUH sebagai user saas (sama seperti INSTALL.md
# §5.4) — JANGAN jalankan dengan hanya APP_MODE/APP_ENV/DSN: config.Load
# memvalidasi syarat production untuk SEMUA mode termasuk migrate, jadi
# perintah tiga-variabel itu mati sebelum menyentuh database dengan
# "ADMIN_TOTP_KEY wajib diisi di production" (lalu beruntun OTP_PEPPER,
# WA_LINK_ENC_KEY, WA_PROVIDER/MAIL_PROVIDER stub). User saas adalah
# satu-satunya non-root yang boleh membaca api.env (750 + 640 root:saas).
sudo -u saas bash -c 'set -a; . /etc/saas-undangan/api.env; set +a; \
  APP_MODE=migrate exec /opt/saas-undangan/bin/server'
# Lalu beri akses baca-penuh ke peran backup (sekali setelah migrasi
# pertama). WAJIB dua-duanya: pg_read_all_data (SELECT semua
# tabel/view/sequence, termasuk dari migrasi berikutnya) + BYPASSRLS.
# SELECT saja tidak cukup: tabel ber-RLS membuat pg_dump error
# ("query would be affected by row-level security policy") dan backup
# gagal total bila peran backup tidak bisa melewati RLS.
sudo -u postgres psql -d saas_undangan -c \
  "ALTER ROLE saas_backup BYPASSRLS; GRANT pg_read_all_data TO saas_backup;"
```

## 6. systemd — API + worker

```bash
cp /opt/saas-undangan/src/app/infra/systemd/saas-api.service /opt/saas-undangan/src/app/infra/systemd/saas-worker.service /etc/systemd/system/
cp /opt/saas-undangan/src/app/infra/scripts/backup-postgres.sh /opt/saas-undangan/scripts/
chmod +x /opt/saas-undangan/scripts/backup-postgres.sh
systemctl daemon-reload
systemctl enable --now saas-api saas-worker
systemctl status saas-api saas-worker
```

Catatan: mode tiap unit dipaksa di `ExecStart` (`/usr/bin/env APP_MODE=...`),
BUKAN lewat `Environment=` — systemd menetapkan `EnvironmentFile=` menimpa
`Environment=`, jadi `Environment=APP_MODE=worker` akan kalah dari
`APP_MODE=api` di file env bersama dan unit worker jalan sebagai API kedua
(crash-loop port :8080), worker River tidak pernah hidup. Worker WAJIB
jalan — tanpa worker, job River (rekonsiliasi Duitku, wa_send, media_sweep)
tidak diproses.

## 7. Caddy (TLS otomatis)

```bash
apt install -y debian-keyring debian-archive-keyring apt-transport-https
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | tee /etc/apt/sources.list.d/caddy-stable.list
apt update && apt install -y caddy
cp /opt/saas-undangan/src/app/infra/caddy/Caddyfile /etc/caddy/Caddyfile
# Ganti app.platform.id dengan app.<domain> final, lalu:
caddy validate --config /etc/caddy/Caddyfile
systemctl reload caddy
```

**Routing dashboard = URL bersih (History API).** Dashboard tidak lagi
memakai URL hash (`/#/...`): rute seperti `/acara` dan `/design/<id>`
adalah path server sungguhan. Karena itu blok fallback SPA di Caddyfile
(`try_files {path} /index.html` pada handle terakhir) bersifat **wajib** —
tanpanya refresh/deep-link ke rute dashboard akan 404. Urutan blok
`handle` juga wajib dipertahankan: `/healthz`, `/readyz`, `/v1/*`, `/i/*`, `/media/*` diproksi
ke Go **lebih dulu**, baru sisanya jatuh ke fallback SPA, agar undangan
publik dan API tidak tertelan fallback. Caddyfile di repo sudah berpola
begitu; cukup jalankan `caddy validate` di VPS (biner Caddy tidak tersedia
di VM pengembangan).

## 8. Backup

```bash
# Buat /etc/saas-undangan/backup.env (ganti <pass> password saas_backup
# dari §2). chmod 600 WAJIB dieksekusi, bukan hanya dicatat: file ini
# berisi password database, dan tanpa chmod ia lahir 644 terbaca semua
# user. systemd membaca EnvironmentFile sebagai root, jadi 600 root
# tidak menghalangi unit backup (User=saas).
tee /etc/saas-undangan/backup.env >/dev/null <<'EOF'
BACKUP_DATABASE_URL=postgres://saas_backup:<pass>@127.0.0.1:5432/saas_undangan?sslmode=disable
BACKUP_DIR=/var/backups/saas-undangan
BACKUP_RETENTION_DAYS=7
EOF
chmod 600 /etc/saas-undangan/backup.env
cp /opt/saas-undangan/src/app/infra/systemd/saas-backup.service /opt/saas-undangan/src/app/infra/systemd/saas-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now saas-backup.timer
systemctl start saas-backup.service   # uji satu jalan; cek /var/log via journalctl
journalctl -u saas-backup.service -n 20
```

**Salinan keluar (off-site) wajib diatur terpisah** — backup yang hanya ada
di VPS bukan backup. Opsi: `rsync` berkala ke mesin owner / rclone ke R2
bucket terpisah. Belum otomatis di repo ini (keputusan owner).

## 9. Akun admin pertama + 2FA

Promosi dilakukan langsung di DB oleh owner/ops (tidak ada endpoint promosi
— sengaja, agar tidak ada jalur self-promotion). Akunnya harus sudah
terdaftar dulu lewat dashboard:

```bash
sudo -u postgres psql -d saas_undangan -c \
  "UPDATE users SET role = 'admin' WHERE email = 'admin@<domain>';"
```

Lalu admin login ulang dan mengaktifkan TOTP dari dashboard
(**Panel Admin → tab Keamanan**; UI-nya sudah ada). Jalur API di bawah
tetap tersedia sebagai alternatif:

```bash
# Login dulu (simpan cookie sesi):
curl -s -c cookies.txt -H 'Content-Type: application/json' \
  -d '{"email":"admin@<domain>","password":"<password>"}' \
  https://app.<domain>/v1/auth/login
# Setup: respons berisi secret + otpauth_url (scan QR di aplikasi
# authenticator, mis. Google Authenticator / Aegis):
curl -s -b cookies.txt -H 'Content-Type: application/json' -d '{}' \
  https://app.<domain>/v1/auth/totp/setup
# Verifikasi setup dengan kode 6 digit dari aplikasi (respons berisi
# 10 kode pemulihan — SIMPAN di tempat aman, sekali pakai):
curl -s -b cookies.txt -H 'Content-Type: application/json' \
  -d '{"code":"123456"}' https://app.<domain>/v1/auth/totp/verify-setup
# Login berikutnya: setelah login password, verifikasi kode TOTP:
curl -s -b cookies.txt -H 'Content-Type: application/json' \
  -d '{"code":"123456"}' https://app.<domain>/v1/auth/totp/verify
```

Tanpa 2FA, route `/v1/admin/*` menolak dengan 403. Sesi admin hanya 8 jam
(`ADMIN_SESSION_TTL`).

## 10. Smoke test pasca-deploy

```bash
curl -s https://app.<domain>/healthz            # {"status":"ok"}
curl -s https://app.<domain>/readyz             # {"status":"ready"}
curl -s https://app.<domain>/v1/packages | head -c 200   # 3 paket
curl -s https://app.<domain>/v1/admin/stats -o /dev/null -w "%{http_code}\n"  # 401 tanpa sesi
# Alur penuh: daftar -> beli paket (sandbox Duitku) -> undangan terbit -> /i/<slug> 200
```

## 11. Rollback rilis

- **Kode:** hentikan unit, kembalikan binary sebelumnya, start ulang.
  Binary `server` hanya menyediakan migrasi **naik** (`APP_MODE=migrate`);
  tidak ada mode turun dan panduan ini tidak memasang CLI goose —
  penurunan versi skema bukan jalur yang didukung di sini. Bila migrasi
  baru bermasalah, jalur amannya restore dump (di bawah), bukan
  mengarang perintah `goose down` tanpa membaca bagian Down tiap
  migrasi (data yang sudah menyempit tidak bisa kembali).
- **Data:** restore dari dump terbaru **sebagai user saas** (file dump
  600 milik saas — user lain, termasuk user sudo biasa, kena Permission
  denied membacanya) dengan DSN peran migrasi (`-d saas_undangan` polos
  memakai peer auth dan gagal: tidak ada peran DB bernama root/saas):

```bash
systemctl stop saas-api saas-worker
sudo -u saas pg_restore -d "postgres://saas_migrate:<pass>@127.0.0.1:5432/saas_undangan" -c \
  /var/backups/saas-undangan/<file-terbaru>.dump
systemctl start saas-api saas-worker
```

  (Uji restore berkala di staging — backup yang belum pernah di-restore
  dianggap tidak ada.)

## 12. Yang belum ada di repo ini (dicatat, bukan dikerjakan diam-diam)

- CI/CD otomatis (deploy masih manual mengikuti langkah di atas).
- Salinan backup off-site otomatis (§8).
- Pemantauan/alerting (log JSONL systemd + Caddy; alerting menyusul).
- Turnstile pada klaim gift-registry (di luar scope B-2 yang sudah
  tuntas untuk OTP + register + RSVP + ucapan publik, 2026-12-19 —
  klaim saat ini hanya dilindungi limiter per-(undangan, IP); lihat
  `docs/backlog.md` §0f).
