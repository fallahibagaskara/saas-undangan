# Panduan Instalasi Lokal (Laptop)

Panduan ini untuk menjalankan SaaS Undangan Digital **di laptop kamu sendiri**
(cek-cek dulu sebelum deploy ke VPS). Target utama **macOS**; catatan singkat
untuk Linux/Windows ada di tiap bagian yang relevan.

> Untuk deploy ke server, lihat `INSTALL.md` (panduan VPS) dan
> `docs/deployment.md`. Dokumen ini khusus lingkungan lokal/dev.

## Gambaran singkat

Ada 3 aplikasi + 1 database yang perlu jalan:

| Komponen | Teknologi | Port lokal |
|---|---|---|
| Database | PostgreSQL 16 via Docker **atau** DBngin (Mac) | `5432` (Docker) / sesuai DBngin |
| Backend API + Worker | Go (satu binary, 3 mode) | `18080` |
| Dashboard customer/admin | Vite + Svelte 5 (SPA) | `5173` (dev) / `4173` (preview) |
| Landing page | SvelteKit (SSG) | `5174` (dev, saran) / `4174` (preview) |

Urutan menyalakan: **Database → Migrasi → API → Worker → Dashboard/Landing**.

---

## 1. Prasyarat

Install sekali saja:

- **Git** — cek: `git --version`
- **Docker Desktop** (Mac/Windows) — cara paling gampang menjalankan
  PostgreSQL lokal; repo ini sudah menyediakan `infra/docker-compose.yml`.
  Cek: `docker --version` dan `docker compose version`.
  Di Linux bisa pakai Docker Engine + plugin Compose (tanpa Desktop).
  Alternatif khusus Mac: **DBngin** (`brew install --cask dbngin`) — bila
  database dijalankan pakai DBngin, Docker Desktop tidak wajib diinstall.
  Lihat jalur DBngin di bagian 3B.
- **Go 1.26** — versi mengikuti `services/api/go.mod` (`go 1.26.10`).
  Cek: `go version`
- **Node.js 22 LTS** — tidak ada field `engines` di `package.json`, tapi
  Vite 8 yang dipakai dashboard & landing mensyaratkan Node ≥ 20.19 atau
  ≥ 22.12; pakai 22 LTS agar aman. Cek: `node --version` dan `npm --version`

Di Mac, semuanya bisa lewat Homebrew:

```bash
brew install go node@22 git
brew install --cask docker   # lalu buka Docker Desktop sekali sampai ikonnya diam (running)
```

> **Windows:** jalankan semua langkah panduan ini di dalam **WSL2**
> (Ubuntu), bukan PowerShell/CMD biasa — perintahnya memakai shell Unix
> (`source`, `make`, dll.).

## 2. Clone repo

```bash
git clone https://github.com/fallahibagaskara/saas-undangan.git
cd saas-undangan
```

Semua perintah berikutnya dijalankan dari root repo ini (folder yang berisi
`Makefile`, `apps/`, `services/`, `infra/`), kecuali disebut lain.

## 3. Nyalakan database lokal

Ada **dua jalur** yang menghasilkan database yang persis sama (nama DB,
peran, dan password dev sama): **3A Docker** (bawaan repo) atau
**3B DBngin** (khusus Mac). **Pilih salah satu** — jangan jalankan keduanya
bersamaan.

### 3A. Jalur Docker

```bash
make db-up
# sama dengan: docker compose -f infra/docker-compose.yml up -d
```

Yang terjadi: container `saas-undangan-pg` (image `postgres:16`) jalan dengan
konfigurasi dev dari `infra/docker-compose.yml`:

- Port host: **5432** → container 5432
- Database: `saas_undangan`
- Superuser: `saas_migrate` / `dev-migrate-pass`
- Init script `infra/db/init/01-roles.sh` otomatis membuat dua peran runtime:
  `saas_api` / `dev-api-pass` dan `saas_worker` / `dev-worker-pass`
  (semua ini password **dev**, hanya untuk lokal)

Cek database siap (status harus `healthy`):

```bash
docker ps        # kolom STATUS untuk saas-undangan-pg menunjukkan (healthy)
docker exec saas-undangan-pg pg_isready -U saas_migrate -d saas_undangan
```

Matikan & reset:

```bash
make db-down                                        # berhenti, data tetap ada
docker compose -f infra/docker-compose.yml down -v  # berhenti + HAPUS semua data (reset total)
```

> Port 5432 bentrok? Berarti ada PostgreSQL lain di laptopmu (mis. dari
> Homebrew). Hentikan dulu (`brew services stop postgresql@16`) atau matikan
> aplikasi yang memakainya, lalu ulangi `make db-up`.

### 3B. Jalur DBngin (alternatif, khusus Mac)

DBngin menjalankan PostgreSQL asli di Mac tanpa Docker. Hasil akhirnya
harus sama persis dengan jalur Docker: database `saas_undangan`, superuser
`saas_migrate`, dan dua peran runtime — bedanya, di jalur ini kamu membuat
semuanya sendiri sekali di awal.

1. **Buat server baru.** Buka DBngin → tombol **+** → **PostgreSQL** →
   pilih versi **16** → **Create**. Setelah dibuat, klik **Start** dan
   tunggu statusnya menyala (running).
2. **Catat port-nya.** DBngin menampilkan port server itu di jendelanya
   (di detail server). Portnya **bisa bukan 5432** — catat angka persisnya;
   semua DSN di `.env` (bagian 4) harus memakai port ini.
3. **Buat database + peran.** Masuk sebagai superuser bawaan DBngin
   (`postgres`) lewat `psql`:

   ```bash
   psql -h 127.0.0.1 -p <PORT_DBNGIN> -U postgres
   ```

   Lalu tempel blok SQL ini (password disamakan dengan password dev
   Docker, supaya `.env` tidak perlu diubah selain port):

   ```sql
   CREATE ROLE saas_migrate LOGIN SUPERUSER PASSWORD 'dev-migrate-pass';
   CREATE ROLE saas_api LOGIN PASSWORD 'dev-api-pass';
   CREATE ROLE saas_worker LOGIN PASSWORD 'dev-worker-pass';
   CREATE DATABASE saas_undangan OWNER saas_migrate;
   ```

   Keluar dengan `\q`. Bila peran sudah pernah dibuat (error
   `role "..." already exists`), abaikan baris `CREATE ROLE` yang gagal —
   cukup pastikan passwordnya terpasang, mis.
   `ALTER ROLE saas_api PASSWORD 'dev-api-pass';` (dan setara untuk dua
   peran lain). Grants untuk peran-peran ini dipasang otomatis oleh
   migrasi aplikasi (migrasi 00003 juga membuat peran secara idempoten),
   jadi langkah ini aman diulang.
4. **Lanjut ke bagian 4** — satu-satunya penyesuaian: ganti port `5432`
   di ketiga DSN `.env` menjadi port DBngin dari langkah 2. Migrasi dan
   semua langkah setelahnya **sama persis** dengan jalur Docker.
5. **Berhenti / reset:** klik **Stop** di DBngin untuk berhenti (data
   tetap ada). Untuk reset total, hapus servernya dari DBngin lalu buat
   ulang dari langkah 1.

> `psql` tidak ditemukan? DBngin tidak membundel `psql` ke PATH. Install
> lewat Homebrew: `brew install libpq`, lalu pakai path penuhnya
> `/opt/homebrew/opt/libpq/bin/psql` (Mac Apple Silicon) atau tambahkan ke
> PATH: `export PATH="/opt/homebrew/opt/libpq/bin:$PATH"`.

## 4. Konfigurasi env backend

Salin contoh env:

```bash
cp services/api/.env.example services/api/.env
```

Lalu edit `services/api/.env`. Untuk lokal, yang **wajib disesuaikan** hanya
empat baris ini:

```bash
HTTP_ADDR=:18080
PUBLIC_BASE_URL=http://localhost:18080
OTP_PEPPER=isi-string-acak-bebas-minimal-32-karakter-untuk-lokal
SESSION_COOKIE_NAME=sid
```

Alasannya:

- `HTTP_ADDR` — contoh env bawaan memakai `:8080`, tetapi proxy dev
  dashboard mengarah ke `http://127.0.0.1:18080` secara default
  (`apps/dashboard/vite.config.ts`). Samakan di `:18080` supaya dashboard
  langsung tersambung tanpa konfigurasi tambahan.
- `PUBLIC_BASE_URL` — basis URL publik untuk tautan undangan (`/i/<slug>`);
  samakan dengan alamat API lokal.
- `OTP_PEPPER` — di `.env.example` masih placeholder; isi string acak apa
  pun (≥ 32 karakter disarankan). Di `APP_ENV=development` nilai kosong pun
  hanya memicu peringatan, tapi isi saja agar bersih.
- `SESSION_COOKIE_NAME=sid` — khusus lokal: nama polos tanpa prefiks
  `__Host-` membuat server dev menerbitkan cookie sesi **tanpa** atribut
  `Secure`, sehingga browser mau menyimpannya di `http://` polos (dengan
  `__Host-sid`, cookie `Secure` dibuang diam-diam oleh browser — Safari
  terutama — dan login memantul terus ke halaman login). Salinan
  `.env.example` terbaru sudah berisi nilai ini; `.env` lama dari salinan
  sebelumnya masih `__Host-sid`, jadi samakan lalu **restart API**. Mode
  ini hanya diizinkan di `APP_ENV=development` — staging/production tetap
  mewajibkan `__Host-sid` dan menolak start tanpanya.

Yang **boleh dibiarkan default** untuk lokal (sudah cocok dengan Docker di
langkah 3):

- `APP_ENV=development`
- Tiga DSN (`DATABASE_URL_API`, `DATABASE_URL_WORKER`,
  `DATABASE_URL_MIGRATE`) — sudah menunjuk ke `localhost:5432` dengan
  password dev yang sama seperti docker-compose. **Jalur DBngin:** ganti
  angka `5432` di ketiga DSN menjadi port yang diberikan DBngin (lihat
  bagian 3B); user, password, dan nama DB tetap sama.
- `WA_PROVIDER=stub` dan `MAIL_PROVIDER=stub` — mode stub hanya mencatat
  awalan hash ke log server (tidak benar-benar mengirim WA/email). Di
  lokal ini memang yang diinginkan. Konsekuensi jujurnya: **verifikasi
  email tidak bisa diselesaikan** selama stub (tokennya tidak pernah
  terkirim) — tapi itu **tidak menghalangi login**, karena login tidak
  mewajibkan email terverifikasi.
- `STORAGE_DRIVER=local` — media & snapshot disimpan ke
  `services/api/data/storage` (folder lokal, ter-ignore git).
- `ADMIN_TOTP_KEY` boleh **kosong** di dev: server membuat kunci ephemeral
  saat startup. Artinya setup 2FA admin **tidak bertahan restart** server
  (setelah API di-restart, setup TOTP harus diulang). Bila bosan mengulang,
  isi sekali dengan hasil `openssl rand -base64 32`.
- Semua variabel `DUITKU_*`, `R2_*`, `CF_*` boleh kosong (lihat bagian 7
  untuk konsekuensinya ke checkout).
- `TURNSTILE_SITE_KEY`/`TURNSTILE_SECRET_KEY` boleh **kosong** di lokal:
  gerbang anti-bot OTP/register (backlog B-2) nonaktif eksplisit
  (peringatan log saat startup) dan form dashboard tidak menampilkan
  widget. Di production keduanya wajib — server menolak start tanpanya.

### Penting: server tidak membaca file `.env` otomatis

Binary Go hanya membaca *environment variable* proses — tidak ada pemuat
`.env` di kode. Jadi **di setiap terminal** yang menjalankan perintah
backend, export dulu isi `.env` ke shell:

```bash
set -a; source services/api/.env; set +a
```

Jalankan perintah itu dari root repo, di terminal yang sama, sebelum
`make migrate` / `make dev` / `make worker`. Lupa langkah ini = server
jalan dengan konfigurasi default (port 8080, DSN kosong) dan biasanya
gagal tersambung ke database.

## 5. Migrasi + jalankan backend

Butuh **tiga terminal** untuk backend (migrasi sekali jalan, API dan worker
jalan terus). Di tiap terminal: `cd` ke root repo + export env seperti di
atas.

**Terminal 1 — migrasi (sekali, lalu selesai sendiri):**

```bash
set -a; source services/api/.env; set +a
make migrate
```

Ini menjalankan goose (21 migrasi aplikasi saat panduan ini ditulis) + migrasi River memakai
kredensial `saas_migrate`. Jalankan lagi setiap selesai `git pull` yang
membawa migrasi baru.

**Terminal 2 — API (jalan terus):**

```bash
set -a; source services/api/.env; set +a
make dev
```

**Terminal 3 — Worker (jalan terus):**

```bash
set -a; source services/api/.env; set +a
make worker
```

Worker **wajib** ikut jalan bila ingin mencoba WA Blast dan rekonsiliasi
pembayaran — job-job itu diproses worker (River), bukan API. Tanpa worker,
blast akan berhenti di status antre.

Cek API hidup:

```bash
curl http://localhost:18080/healthz   # {"status":"ok"} (atau serupa)
curl http://localhost:18080/readyz
curl http://localhost:18080/v1/packages   # daftar 3 paket dari seed
```

> Unduhan modul Go pertama kali bisa agak lama (`go run` mengambil
> dependensi dari internet). Itu normal, hanya sekali.

## 6. Jalankan dashboard & landing

**Terminal 4 — Dashboard:**

```bash
cd apps/dashboard
npm install        # hanya pertama kali / setelah package.json berubah
npm run dev        # http://localhost:5173
```

Dashboard dev memakai proxy Vite: request `/v1/*`, `/media/*`, `/i/*`
diteruskan ke API di `http://127.0.0.1:18080` (default
`VITE_API_TARGET` di `apps/dashboard/vite.config.ts`), jadi tidak ada
urusan CORS dan cookie sesi mengalir seperti produksi. Bila API-mu jalan
di port lain, buat `apps/dashboard/.env` berisi
`VITE_API_TARGET=http://127.0.0.1:<port>` lalu restart `npm run dev`.

Mode lain dashboard: `npm run build` lalu `npm run preview` →
http://localhost:4173.

**Terminal 5 — Landing (opsional, hanya halaman pemasaran statis):**

```bash
cd apps/landing
npm install
npm run dev -- --port 5174   # http://localhost:5174
```

Port dev bawaan SvelteKit juga 5173 — sama dengan dashboard — jadi contoh
di atas sengaja digeser ke 5174 agar bisa jalan bersamaan. Mode preview:
`npm run build` lalu `npm run preview` → http://localhost:4174. Landing
tidak memanggil API sama sekali (konten statis), jadi boleh dinyalakan
kapan saja, bahkan tanpa backend.

## 7. Cek-cek pertama (dan satu kejujuran soal pembayaran)

Buka **http://localhost:5173**, lalu:

1. **Daftar akun** dari halaman register dashboard (email + password).
   Setelah daftar, dashboard memang mengarahkan ke halaman verifikasi
   email — **abaikan saja** selama `MAIL_PROVIDER=stub`: tidak ada email
   yang terkirim (tokennya pun sengaja tidak dicatat stub ke log), dan
   verifikasi **tidak** menghalangi login.
2. **Login** — langsung bisa, tanpa verifikasi email (lihat catatan stub
   di bagian 4). Bila ingin akunnya ditandai terverifikasi juga (mis.
   untuk menguji status verifikasi), jalankan sekali:
   `docker exec -it saas-undangan-pg psql -U saas_migrate -d saas_undangan -c "UPDATE users SET email_verified_at = now() WHERE email = 'EMAIL_ANDA';"`
   (jalur DBngin: hubungkan `psql` ke port DBngin, SQL-nya sama).
3. **Lihat paket** di menu Paket — tiga paket (Tingkat 1/2/3,
   Rp149/299/449rb) tampil dari API.
4. **Klik Beli** — di sinilah kejujurannya: selama env `DUITKU_*` kosong,
   checkout **sengaja** menjawab **503 "pembayaran belum dikonfigurasi"**.
   Itu perilaku fail-closed yang benar, bukan bug: tanpa kredensial Duitku
   (bahkan sandbox) tidak ada order yang bisa dibuat lewat UI, dan undangan
   hanya lahir dari order yang lunas.

### Cara lokal menandai order sebagai lunas (khusus laptop, JANGAN di server)

Karena aktivasi manual di panel admin **tidak bisa** dipakai untuk ini —
kode hanya mengizinkannya untuk order berstatus `expired` yang
pembayarannya sudah `success` (kasus bayar-telat) — cara yang dipakai di
lokal adalah menyisipkan order `fulfilled` langsung lewat SQL, lalu
membuat undangannya lewat jalur resmi (tombol **Buat undangan** di
dashboard / endpoint `POST /v1/invitations`), supaya seluruh logika
pembuatan undangan tetap dijalankan kode, bukan SQL.

Masuk ke database lokal:

```bash
docker exec -it saas-undangan-pg psql -U saas_migrate -d saas_undangan
```

> **Pengguna DBngin:** ganti perintah di atas dengan koneksi langsung:
> `psql -h 127.0.0.1 -p <PORT_DBNGIN> -U saas_migrate -d saas_undangan`.
> SQL-nya sama persis.

Lalu jalankan (ganti email dengan email akunmu, dan pilih paket
`tingkat-1` / `tingkat-2` / `tingkat-3`):

```sql
INSERT INTO orders (public_code, user_id, package_id, package_snapshot,
                    amount_idr, status, paid_at, expires_at)
SELECT 'SU-LOKAL-0001', u.id, p.id,
       jsonb_build_object('code', p.code, 'name', p.name,
                          'price_idr', p.price_idr,
                          'strikethrough_price_idr', p.strikethrough_price_idr,
                          'limits', p.limits),
       p.price_idr, 'fulfilled', now(), now() + interval '1 day'
FROM users u, packages p
WHERE u.email = 'email-kamu@contoh.id' AND p.code = 'tingkat-2';

INSERT INTO payments (order_id, amount_idr, status, gateway_tx_id)
SELECT id, amount_idr, 'success', 'LOKAL-0001'
FROM orders WHERE public_code = 'SU-LOKAL-0001';
```

Keluar dengan `\q`. Setelah itu di dashboard: menu **Design** → order
lunas itu muncul sebagai bahan **Buat undangan** → buat undangannya, lalu
buka editor: isi data mempelai, susun section, unggah foto, publish, dan
buka tautan publiknya (`/i/<slug>`). Untuk order lokal berikutnya, ganti
`SU-LOKAL-0001` dan `LOKAL-0001` dengan nomor lain (keduanya harus unik).

Sekali lagi: resep SQL ini **hanya untuk laptop lokal**. Di server,
satu-satunya jalur lunas adalah pembayaran Duitku yang terverifikasi atau
aktivasi manual empat-mata untuk kasus bayar-telat.

## 8. Jadikan akunmu admin + setup 2FA

Promosikan akunmu lewat SQL (pola yang sama seperti `docs/deployment.md`
§9):

```bash
docker exec -it saas-undangan-pg psql -U saas_migrate -d saas_undangan \
  -c "UPDATE users SET role = 'admin' WHERE email = 'email-kamu@contoh.id';"
```

> **Pengguna DBngin:** jalankan SQL yang sama lewat koneksi langsung:
> `psql -h 127.0.0.1 -p <PORT_DBNGIN> -U saas_migrate -d saas_undangan -c "UPDATE users SET role = 'admin' WHERE email = 'email-kamu@contoh.id';"`.

Lalu **logout dan login lagi** di dashboard (role dibaca saat sesi dibuat),
buka menu **Admin**, dan ikuti gerbang setup TOTP di sana: pindai QR dengan
aplikasi authenticator, masukkan kode 6 digit, dan **simpan 10 kode
pemulihan** yang ditampilkan sekali. Tanpa 2FA selesai, semua route
`/v1/admin/*` menolak dengan 403 — itu disengaja. Ingat catatan bagian 4:
selama `ADMIN_TOTP_KEY` kosong, setup ini hilang setiap API di-restart.

Di panel admin kamu bisa melihat daftar user, audit log, statistik, dan
pengajuan refund/aktivasi. Untuk menyetujui pengajuan (empat mata) kamu
perlu **akun admin kedua** — pengaju tidak bisa menyetujui ajuannya
sendiri.

## 9. Checklist smoke test lokal

Centang satu-satu setelah semua menyala:

- [ ] `curl http://localhost:18080/healthz` dan `/readyz` menjawab 200
- [ ] `curl http://localhost:18080/v1/packages` menampilkan 3 paket
- [ ] Dashboard terbuka di http://localhost:5173, register + login berhasil
- [ ] Menu Paket tampil; klik Beli menjawab 503 (normal selama Duitku kosong)
- [ ] Order lokal dari bagian 7 muncul di Design, undangan berhasil dibuat
- [ ] Editor: ubah data → preview berubah → publish → `/i/<slug>` terbuka
- [ ] RSVP dari halaman publik tercatat; ucapan masuk antrean moderasi
- [ ] (Worker jalan) WA Blast uji terkirim via stub — cek log worker &
      status blast di dashboard berubah dari antre ke selesai
- [ ] Akun admin: menu Admin terbuka setelah setup TOTP, statistik tampil

## 10. Troubleshooting lokal

| Gejala | Penyebab & solusi |
|---|---|
| `Cannot connect to the Docker daemon` | Docker Desktop belum jalan. Buka aplikasinya, tunggu sampai statusnya running, ulangi. |
| Container PG gagal naik / port 5432 sudah dipakai | Ada PostgreSQL lain di laptop. Hentikan (`brew services stop postgresql@16`) atau ubah pemetaan port di `infra/docker-compose.yml` **dan** port di ketiga DSN `.env`. |
| `make migrate` / API gagal tersambung ke DB | Paling sering: env belum di-export (lihat kotak penting bagian 4), atau DB belum `healthy`. Cek `docker ps` dan isi `.env`. |
| Migrasi gagal soal password/role | Volume Docker lama menyimpan password dari konfigurasi sebelumnya (init script hanya jalan di volume kosong). Reset total: `docker compose -f infra/docker-compose.yml down -v`, lalu ulangi dari langkah 3. |
| (DBngin) Koneksi ke DB ditolak / timeout | Server DBngin belum jalan, atau port di `.env` salah. Buka DBngin, pastikan server PostgreSQL 16 berstatus running, dan samakan port di ketiga DSN `.env` dengan port yang ditampilkan DBngin. |
| (DBngin) `psql: command not found` | `psql` tidak ikut terinstall. `brew install libpq`, lalu pakai `/opt/homebrew/opt/libpq/bin/psql` atau tambahkan folder itu ke PATH (lihat catatan di bagian 3B). |
| (DBngin) Server gagal Start / port bentrok | Port yang dipakai DBngin sudah ditempati PostgreSQL lain. Hentikan yang lain dulu (mis. `brew services stop postgresql@16`, atau `make db-down` bila container Docker masih jalan), lalu Start lagi di DBngin. |
| API jalan di port 8080, dashboard tidak tersambung | `HTTP_ADDR` di `.env` belum diganti ke `:18080`, atau API di-restart sebelum `.env` diubah. Samakan port, atau set `VITE_API_TARGET` di `apps/dashboard/.env`. |
| Dashboard terbuka tapi semua request API gagal | API/worker mati, atau proxy Vite menunjuk target yang salah. Cek `curl http://localhost:18080/healthz`; ubah `VITE_API_TARGET` lalu **restart** `npm run dev` (env Vite dibaca saat start). |
| Daftar/login gagal 403 "origin tidak diizinkan" di dev | API mewajibkan header `Origin` se-host dengan `Host` untuk mutasi, sedangkan proxy Vite (`changeOrigin`) mengganti Host ke target API tapi Origin browser tetap `localhost:5173`. Sudah diperbaiki di `apps/dashboard/vite.config.ts` (proxy menyelaraskan header Origin ke target API). Pastikan memakai kode terbaru, lalu **restart** `npm run dev` / `npm run preview` karena konfigurasi proxy dibaca saat start. |
| Login berhasil (200) tapi browser memantul terus ke halaman login — cookie sesi tidak tersimpan | Cookie sesi diterbitkan dengan atribut `Secure` (nama `__Host-sid`), sedangkan lokal berjalan di `http://` polos — browser (Safari terutama) membuang cookie Secure di http diam-diam, jadi request berikutnya tanpa sesi (401) dan SPA memantul ke login. Perbaikan: set `SESSION_COOKIE_NAME=sid` di `.env` lokal (khusus `APP_ENV=development`; salinan `.env.example` terbaru sudah begitu), lalu **restart API**. |
| Login berputar-putar / langsung keluar lagi | Buka dashboard selalu lewat alamat yang sama: `http://localhost:5173` (cookie sesi bersifat host-only). Jangan campur `127.0.0.1` dan `localhost` di sesi yang sama. |
| Login ditolak 429 | Rate limit auth lokal (burst 5, isi ulang ±1 per 6 detik, plus kunci per akun setelah gagal beruntun). Tunggu 1–2 menit, jangan di-spam. |
| Blast berhenti di status antre | Worker tidak jalan. Nyalakan Terminal 3 (`make worker`, env ter-export). |
| Setelah restart API, admin diminta setup TOTP lagi | Itu perilaku dev bila `ADMIN_TOTP_KEY` kosong (kunci ephemeral). Isi `ADMIN_TOTP_KEY` di `.env` dengan `openssl rand -base64 32` agar persisten. |
| `go run` error versi Go / mengunduh toolchain | `go.mod` meminta Go 1.26.10. Pastikan `go version` ≥ 1.26; versi lebih lama akan mencoba mengunduh toolchain atau gagal. |
| Port 5173/18080 sudah dipakai proses lain | Cari & matikan prosesnya: `lsof -i :5173` (Mac/Linux), atau ganti port komponen terkait sekalian pasangannya (API ↔ `VITE_API_TARGET`). |

---

*Terakhir diverifikasi terhadap kode repo: Makefile, `infra/docker-compose.yml`,
`infra/db/init/01-roles.sh`, `services/api/.env.example`, `internal/config`,
`apps/dashboard/vite.config.ts`, dan `package.json` kedua app. Nilai jalur
DBngin (3B) disamakan persis dengan konfigurasi Docker di file-file itu.*
