# QA Sprint Editor Block Dashboard — Laporan Nadia

**Tanggal:** 2026-12-07 ~23:15–23:40 WIB
**Verdict: TIDAK LULUS** — 1 temuan SEDANG (QA-EDT-01) wajib diperbaiki + spot-check sebelum sprint editor dinyatakan ditutup.
**Kode tidak diubah.**

## Cara verifikasi (independen, bukan mengulang klaim Bima)

- Binary API **segar dibangun dari source saat ini** (`go build`, `/tmp/qa_editor_api`), migrasi 00001→00011 dari DB kosong ke DB scratch sendiri (`saas_undangan_qa_editor`, sudah dihapus lagi), Duitku palsu + harness HTTP buatan sendiri (`/tmp/qa_editor/qa_api_flow.py`, `qa_idor.py`, `qa_rollback.py`).
- Dashboard: `npm run build` + `npm run check` diulang, lalu bundle build dimuat di jsdom melawan **preview server + API segar** (probe sendiri `/tmp/qa_editor/qa_dashboard.mjs`, `qa_editor_values.mjs`).
- PostgreSQL 16.9 di 127.0.0.1:5433 tidak dimatikan; DB `saas_undangan`/`saas_undangan_fix` tidak disentuh; semua proses QA dimatikan; skrip probe sementara di `apps/dashboard/scripts/` sudah dihapus.

## Yang lulus (ringkas)

- **Build & check bersih** — build 1,21 dtk, JS 166,72 KB / gzip 54,89 KB; `svelte-check` 0 error 0 warning.
- **Alur API 49/49 cek lulus** (harness + IDOR terpisah): register/login, order Tingkat 2 → callback palsu → fulfilled → undangan otomatis 1 draft; PATCH slug saja 200 + title dipertahankan (QA-RND-01 teratasi di binary segar), PATCH title kosong 422, slug terlarang 404 (konvensi), IDOR get/list/PATCH/PUT-data/tambah-tamu semua 404; PUT data valid 200, musicUrl http ditolak; media reserve→upload→confirm ready, SVG & 11 MB ditolak; sections default 9 → PUT 11 (galeri+karakter+cerita) 200, tipe asing ditolak; preview 200; publish v1; **snapshot == preview byte-per-byte**; OG PNG 1200×630; tamu + token ≥32 hex, token tidak terekspos di daftar owner, snapshot bertoken personalisasi + `private, no-store` + `no-referrer`, token salah tanpa personalisasi; RSVP anti-ganda tepat 1 baris (kedua menimpa); ucapan Review → moderasi → tayang; rekening tidak bocor; suspend 404 → resume 200; versions [2, 1].
- **Runtime dashboard (jsdom) 29/29 cek lulus** (setelah koreksi 2 artefak probe saya — lihat catatan): guest → login tanpa error JS; Beranda: paket aktif Tingkat 2, statistik nyata (1 tamu, RSVP Hadir 0 / Tidak hadir 1 — benar, RSVP saya "declined"), checklist **5/5** dengan alasan nyata, E-Angpao jujur "Segera hadir"; Design: chip Terbit + "Buka editor"; Editor: 5 tab, form terisi (nilai Sela/Dimas/venue di input), **iframe pratinjau `srcdoc` byte-identik dengan output preview API** (render Go asli — terbukti, bukan tiruan Svelte), ukuran HTML tampil; Tamu: tamu + RSVP + ucapan, semua data nyata; tanpa error JS di semua rute.
- **Validasi klien media (baca kode + penolakan server terbukti):** SVG ditolak dengan pesan jelas, batas foto 10 MB / video 100 MB / audio 10 MB ditampilkan, kuota "X dari Y terpakai" + dicegah sebelum kirim, server menegakkan final.
- **Fallback PATCH→PUT (baca kode + bukti Bima):** `updateInvitationMeta` mencoba PATCH dulu, fallback ke PUT full pada 404/405. PATCH terbukti hidup di server segar; fallback terbukti Bima di server lama.

## Temuan

### QA-EDT-01 (SEDANG) — Rollback versi gagal 400: data snapshot v1 tidak lolos validasi skema

**Reproduksi (2×, deterministik):**
1. Undangan terbit v1 (data: 2 acara — akad pakai `mapsUrl` https, resepsi tanpa `mapsUrl`; `musicUrl` tidak pernah diisi).
2. Ubah kutipan → publish v2 (200, snapshot v2 memuat kutipan baru — terbukti).
3. `POST /v1/invitations/{id}/versions/1/rollback` → **400**:
   `data undangan tidak valid: tidak lolos invitation-data.schema.json: ... at '/events/1/mapsUrl': '' does not match pattern '^https://' ... at '/musicUrl': '' does not match pattern '^https://'`
4. Snapshot publik tetap v2 (gagal atomik — tidak ada state setengah jalan; itu bagian baiknya).

**Akar (terbukti di DB):** snapshot v1 & v2 sama-sama menyimpan `musicUrl: ''` dan resepsi `mapsUrl: ''`. Skema `invitation-data.schema.json` menetapkan `pattern: ^https://` untuk kedua field — string kosong gagal pola. PUT /data menerima payload yang *menghilangkan* field opsional itu (pola hanya berlaku bila key ada), lalu penyimpanan menormalisasi field hilang menjadi `""`; publish berhasil (tidak memvalidasi ulang data tersimpan dengan cara yang sama); rollback memanggil `Rollback()` (`publish.go:461`) → `UpsertInvitationData`/`Publish` memvalidasi ulang data snapshot → 400.

**Dampak:** fitur rollback di tab Terbitkan (fitur keselamatan sprint ini) **rusak untuk praktis semua undangan** — undangan mana pun yang tidak pernah mengisi `musicUrl` (nyaris semua) atau punya acara tanpa `mapsUrl` (sangat umum) tidak bisa di-rollback; user mendapat error skema yang samar. Ini cacat kode API (sprint renderer), bukan cacat UI editor — UI memanggil endpoint dengan benar.

**Saran perbaikan (pilih satu, Dimas):**
- (a) Skema: izinkan string kosong untuk `musicUrl`/`mapsUrl` (mis. pola `^(https://.*)?$`); atau
- (b) Normalisasi: jangan simpan `""` untuk field URL opsional yang kosong (hilangkan key-nya saat simpan); atau
- (c) Rollback: jangan validasi ulang data snapshot yang sudah pernah terbit (data itu valid saat dipublish).
  Opsi (a) atau (b) lebih benar karena menutup inkonsistensi di semua jalur (bukan hanya rollback). Uji regresi: buat undangan tanpa `musicUrl` + acara tanpa `mapsUrl` → publish v1 → ubah → publish v2 → rollback v1 → 200 + snapshot kembali ke isi v1.

### QA-EDT-02 (RENDAH) — `GET /v1/themes` 404

Tema ditulis dari seed di UI (Arunika, Siger Emas). Bila tema baru ditambah di DB, dashboard tidak akan melihatnya sampai kode diubah. Endpoint daftar tema belum ada (sudah dicatat Bima di README).

### QA-EDT-03 (RENDAH) — `GET /v1/invitations/{id}/media` 404

Pustaka media hanya tahu aset perangkat ini (localStorage) + aset yang dirujuk section. Buka dashboard di perangkat lain → pustaka tampak kosong, padahal aset tetap aman di server. Endpoint daftar media per undangan belum ada (sudah dicatat Bima di README).

### QA-EDT-04 (RENDAH) — Tidak ada endpoint ambil-ulang tautan tamu

UI `/tamu` sendiri memperingatkan dengan jujur: tautan hilang → buat tamu baru dengan nama sama → "tamu akan tercatat ganda". Itu utang UX yang diketahui; endpoint re-issue token perlu ada sebelum launch (tamu ganda merusak hitungan RSVP).

### QA-EDT-05 (INFO) — `vite preview` mengikat `[::1]:4173` saja

Di lingkungan ini `http://127.0.0.1:4173` gagal koneksi (000); `http://localhost:4173` jalan. `scripts/smoke-test.mjs` memakai BASE `127.0.0.1:4173` — probe itu tidak akan jalan di sini tanpa `--host` atau BASE localhost.

### QA-EDT-06 (INFO) — Unggah media lewat klik UI belum diuji di browser sungguhan

jsdom tidak bisa file picker. Alur API + validasi klien terverifikasi (di atas); klik-unggah end-to-end di browser tetap perlu dicek manual sekali sebelum launch.

## Catatan (bukan temuan)

- 4 cek "gagal" pada run pertama harness saya murni artefak limiter auth: register+login cepat berturut-turut kena **429** (perilaku keamanan yang benar), user2 tanpa sesi → 401. Setelah jeda, kelima cek IDOR lulus. Bukan cacat produk.
- 2 cek "gagal" probe dashboard saya adalah artefak probe: daftar Design menampilkan judul undangan default "Undangan Pernikahan" (bukan "Sela & Dimas" — saya tidak pernah set title kustom), dan nama mempelai ada di *nilai input* form, bukan textContent. Keduanya terkonfirmasi bukan cacat.
- Beli paket tetap 503 "pembayaran belum dikonfigurasi" (env Duitku kosong di API dev) — konfigurasi, bukan bug; menunggu kredensial sandbox via Secure Vault.
- Judul undangan default "Undangan Pernikahan" di daftar Design — bisa diubah di tab Terbitkan; bukan cacat, tapi daftar akan lebih berguna bila menampilkan nama mempelai (pertimbangan Bima, bukan blocker).

## Yang tidak diuji

R2 live + purge Cloudflare (tanpa kredensial), transkode video, Turnstile, uji beban, klik-unggah media di browser sungguhan, endpoint yang belum ada (tema, daftar media, ambil-ulang tautan, hadiah/e-angpao, QR check-in, impor spreadsheet, WA Blast).
