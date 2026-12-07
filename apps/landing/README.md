# apps/landing — Landing Page (SvelteKit, prerender)

**Status: dibangun (sprint landing, 2026-12-07).** Satu-satunya pemakai SvelteKit
di platform — dan hanya untuk landing. Dashboard BUKAN SvelteKit; halaman
undangan BUKAN SvelteKit.

## Keputusan yang mengikat (stack-proposal-v2 §1.7, PRD-v2 §5.1)

- **Prerender penuh (SSG) + `csr: false`** — seluruh konten utama adalah HTML
  statis; metadata SEO & Open Graph lengkap di HTML awal, **tanpa ketergantungan
  JS**. Tidak ada bundle JS klien yang dimuat. Interaksi (FAQ, menu HP) memakai
  `<details>` dan checkbox hack (CSS murni).
- Deploy sebagai situs statis di **Cloudflare Pages** (zone yang sama dengan
  wildcard subdomain undangan).
- Katalog tema publik dibaca dari data tema terpublish (`packages/themes/`) —
  di landing ini diwakili `src/lib/data.ts` (2 tema nyata dari seed migrasi
  00009: Arunika & Siger Emas; 10 nama lain berstatus "dalam produksi", tanpa
  gambar). Bila katalog tema terisi, ganti sumber data ke `packages/themes/`
  — jangan hardcode tema baru di komponen.
- Harga & isi paket = data paket aktif dari PRD-v2 §3 — **SEMENTARA** (harga
  final diputuskan owner setelah development selesai). Jangan sajikan angka di
  sini sebagai "harga final".
- Landing tidak berbicara ke API selain tautan CTA daftar (`app.platform.id`).

## Rute

| Rute | Isi |
|---|---|
| `/` | Hero, kategori, pratinjau tema, fitur inti, pembeda, harga ringkas, cara kerja, FAQ singkat, CTA |
| `/harga` | 3 paket lengkap + perbandingan vs Viding + add-on |
| `/tema` | 2 tema jadi (pratinjau token asli) + 10 tema dalam produksi |
| `/fitur` | Semua fitur + label status jujur + yang sengaja belum setara |
| `/faq` | 8 FAQ (accordion `<details>`) |
| `/tentang` | Posisi produk, ketentuan, privasi |

## Placeholder yang harus diganti sebelum launch

- **Domain:** `platform.id` (canonical, OG, sitemap, robots) — domain final
  diputuskan owner (PRD-v2 §9). Cari `platform.id` di repo ini.
- **CTA dashboard:** `https://app.platform.id/daftar` & `/masuk` — host dashboard
  satu origin dengan API.
- **Nomor WA admin:** belum ada — FAQ & footer menulis "nomor admin menyusul
  saat peluncuran".
- **Nama platform:** "Undangan Digital" adalah nama kerja, bukan nama final.

## Font

Self-host WOFF2 subset latin di `static/fonts/` (Plus Jakarta Sans 400–800,
Fraunces 600/700 — OFL). Preload hanya 3 file kritis di `src/app.html`.
Tidak ada font dari CDN saat runtime.

## Perintah

```bash
npm install
npm run check   # svelte-check, harus 0 error
npm run build   # vite build -> build/ (HTML statis per rute)
npm run preview # sajikan hasil build di :4174
```

## Verifikasi saat serah terima (2026-12-07)

- `npm run check`: **0 error, 0 warning**.
- `npm run build`: bersih; **6 halaman HTML statis** di `build/` (24/12/16/8/8/8 KB).
- HTML hasil build **tanpa JavaScript executable** — satu-satunya tag `<script>`
  adalah 2 blok JSON-LD (`application/ld+json`, di `/` dan `/harga`); folder
  `build/_app/` hanya berisi CSS 12 KB. FAQ & menu HP bekerja tanpa JS
  (`<details>` + checkbox hack).
- Tiap halaman tepat **1× `<h1>`**, `lang="id"`, canonical + OG + Twitter card +
  JSON-LD terisi; `robots.txt`, `sitemap.xml`, `og-image.png` (1200×630, 31 KB),
  dan font WOFF2 tersaji 200 dari server preview; rute tak dikenal 404.
- Transfer awal home: HTML 24 KB + CSS 12 KB + 3 font preload 60 KB ≈ 96 KB
  (target ≤350 KB, design-direction §2.3).
- Lighthouse mobile: **belum diukur** — tidak ada Chrome di VM ini. Ukur sebelum
  klaim kecepatan apa pun di halaman (design-direction §2.3). Klaim yang tayang
  memakai angka terukur dari renderer: snapshot undangan 39 KB (flow test
  sprint renderer).
