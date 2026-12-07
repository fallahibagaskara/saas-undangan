# QA Sprint Renderer + Invitations API + Media — Laporan Nadia

**Tanggal:** 2026-12-07 ~23:07 WIB
**Verdict: LULUS DENGAN CATATAN** (1 temuan rendah, tidak memblokir sprint editor)
**Kode tidak diubah.**

## Metode (semua diverifikasi sendiri)

- Binary **segar dibangun dari source saat ini** (`go build ./cmd/server`, Go 1.27.4; `go vet` bersih).
- **DB scratch sendiri** `saas_undangan_qar` (dibuat & dihapus lagi); migrasi dijalankan via binary mode `migrate`.
- **Fake Duitku + harness HTTP sendiri** (`/tmp/qa_renderer/` — replika semantik fake Go, bukan memakai harness Dimas): 58 cek HTTP+DB.
- **Worker River dijalankan terpisah** untuk menguji `media_sweep` ujung-ke-ujung (RunOnStart).
- Regresi: `go test ./...` penuh + 3 flow test env-gated (`TestInvitationsFlowEndToEnd`, `TestPaymentsFlowEndToEnd`, `TestAuthFlowEndToEnd`) terhadap DB scratch — **semua paket lulus** (httpapi 12,1 dtk).

## Yang terbukti berfungsi

| Area | Hasil |
|---|---|
| **1. Migrasi 00001→00011 dari DB kosong** | Bersih ke v11 (goose + River). Seed paket T1/T2/T3: galeri 50/100/null, **video_assets 0/1/3**; tema **Arunika + Siger Emas** ada. |
| **2. Order lunas → undangan otomatis** | `orders.invitation_id` tertaut, tepat 1 undangan per order, status awal `draft`. IDOR: user lain 404 + list kosong. |
| **3. Kuota sections/media** | Video T1 ditolak 403 (kuota 0); galeri T1: 50 reserve OK, ke-51 ditolak 403; video T2: pertama OK, kedua ditolak; section video/livestream di T1 ditolak 422; tipe section tak dikenal ditolak 422. Draft vs published: ubah data draft tidak mengubah snapshot publik sampai publish ulang (terbukti 2×). |
| **4. Publish/snapshot** | Publish v1 → `/i/:slug` 200 berisi nama + venue (snapshot 35.312 byte, sesuai klaim ~35 KB; memuat ornamen siger + URL media galeri); tanpa token `Cache-Control: public, max-age=300`; belum publish → 404. Suspend → snapshot & data publik 404; resume → 200. Ganti slug (dengan title) → slug lama 404, slug baru 200 berisi konten. |
| **5. RSVP & ucapan** | Dua kiriman nama sama (beda kapital/spasi) = **tepat 1 baris**, yang kedua menimpa (`declined`). Ucapan masuk Review (`is_hidden=true`, tidak tayang publik) → setelah moderasi tayang. **Nomor rekening tidak bocor** di endpoint publik. |
| **6. Media** | Reserve→upload→confirm `ready` OK. SVG ditolak 400, PDF ditolak 400, reserve 11 MB (>10 MB) ditolak 400. Upload isi bukan PNG (magic bytes salah) ditolak 400 saat upload; confirm sesudahnya 404 konsisten (staging tidak ada). **Sweep ujung-ke-ujung:** reservasi kedaluwarsa (di-expire via DB) → worker jalan → `media_sweep` log `dihapus:1` → status aset `orphaned`. |
| **7. XSS** | Payload `<script>alert("xss")</script>` di quote dan `<img src=x onerror=…>` di nama **tidak muncul mentah** di snapshot; muncul sebagai `&lt;script&gt;` (ter-escape). |
| **8. OG image** | `/i/:slug/og.png` = PNG valid **1200×630** (50.194 byte). |
| **9. Token tamu** | Token 32 hex (≥128-bit); snapshot bertoken terpersonalisasi + `Cache-Control: private, no-store` + `Referrer-Policy: no-referrer`; token salah → tanpa personalisasi. Token mentah **hanya sekali**: daftar tamu owner tidak memuat token sama sekali (bahkan `token_hash` pun tidak diekspos — DTO daftar tamu hanya id/nama/grup/tanggal). |
| **RLS** | Policy `saas_worker` ada di `invitation_versions`/`guests` (SELECT), `rsvps`/`wishes` (ALL), `media_assets` (ALL); policy tenant `saas_api` memakai peran `public` + konteks actor (sesuai desain fondasi) dan terbukti lewat IDOR 404 di semua jalur HTTP. |

## Temuan bernomor

- **QA-RND-01 (RENDAH) — PUT undangan full-replace: ganti slug saja gagal 422.**
  `PUT /v1/invitations/{id}` dengan body hanya `{"slug": ...}` ditolak 422 `expected required property title to be present` (validasi huma). Ganti slug **berfungsi** bila `title` ikut dikirim — slug lama 404, slug baru 200 (diverifikasi ulang manual). Bukan cacat slug; tapi kontraknya full-replace tanpa PATCH parsial. **Dampak:** editor dashboard (Bima) harus selalu mengirim `title` bersama perubahan meta, atau API perlu endpoint PATCH. Saran: dokumentasikan di OpenAPI/dokumen sprint editor; bila editor sudah mengasumsikan partial update, perbaiki di sprint editor, bukan di sini.

## Tidak diuji (di luar sprint / butuh kredensial)

- R2 live + purge Cloudflare sungguhan (tanpa kredensial; driver local teruji; purge CF tidak terpanggil tanpa token — fail-closed).
- Transkode video & poster otomatis (ffmpeg) — di luar sprint ini.
- Turnstile/CAPTCHA endpoint publik (gerbang pra-launch).
- Uji beban / konkurensi publish & RSVP (di luar sprint).

## Kebersihan

- Kode **tidak diubah**; PostgreSQL 16.9 di 127.0.0.1:5433 **tidak dimatikan**; DB `saas_undangan` / `saas_undangan_fix` tidak disentuh.
- DB scratch `saas_undangan_qar` sudah dihapus; proses API QA (:18081), worker QA, dan fake Duitku (:18099) sudah dimatikan dan port dibebaskan.
- Catatan lingkungan: entri `pguser` di `/etc/passwd` sempat hilang lagi (runtime restart) sehingga `postgres --single` gagal lookup uid 1000 — dibuat ulang manual; server utama tidak terganggu. Harness QA di `/tmp/qa_renderer/` (fake_duitku.py, qa.py, venv psycopg2).
