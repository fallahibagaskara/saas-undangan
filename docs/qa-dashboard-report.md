# QA Dashboard SPA Customer — Laporan Nadia

**Tanggal:** 7 Des 2026 (±22:30 WIB)
**Ruang lingkup:** `apps/dashboard` (Vite + Svelte 5 SPA), API Go di `127.0.0.1:18080`, DB PostgreSQL `127.0.0.1:5433`
**Acuan:** PRD-v2 §5.4, `design-direction.md` (§1 kontras/tap, §3 dashboard & checklist), laporan Bima (README dashboard)
**Kode tidak diubah.** Akun uji yang dibuat: `qa-nadia-1796657372@example.test` (dev DB saja).

## Verdict: LULUS DENGAN CATATAN

Semua butir yang diuji lulus. Catatan yang tersisa semuanya rendah: satu soal kontras harga coret, dua selisih dokumen (jumlah langkah checklist & langkah "Rekening hadiah"), satu komentar kode yang tidak selaras dengan perilaku. Tidak ada yang menghalangi sprint berikutnya.

---

## 1. Build & type-check — LULUS

- `npm run build` bersih: `dist/assets/index-CYSaVu4l.js` 93,46 KB (gzip 33,19 KB), CSS 12,55 KB (gzip 3,17 KB).
- `npm run check` (svelte-check + tsc): **0 error, 0 warning**.

## 2. Alur auth live — LULUS

Diuji langsung dengan curl terhadap API yang sedang jalan (cookie jar terpisah):

| Langkah | Hasil |
|---|---|
| Register (`POST /v1/auth/register`) | 200, user dibuat, `Set-Cookie: __Host-sid=…; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax` — **tanpa atribut `Domain`** (host-only ✓), prefiks `__Host-` ✓ |
| `GET /v1/me` setelah register | 200, profil benar |
| `GET /v1/packages` | 200 — **3 paket live**: `tingkat-1`, `tingkat-2`, `tingkat-3` |
| `GET /v1/orders` | 200 — `orders: [], total: 0` |
| Logout (`POST /v1/auth/logout`) | 200 `{"ok":true}`, cookie sesi dihapus server |
| `GET /v1/me` setelah logout | **401** |
| `GET /v1/me` tanpa cookie | **401** |
| Login ulang | 200 + cookie baru, `/v1/me` 200 lagi |

**Token di localStorage:** tidak ada. Grep seluruh `src/` menemukan `localStorage` hanya di komentar `api.ts` ("TIDAK ADA token di localStorage"). Sesi hidup di cookie `__Host-` HttpOnly; store `session.ts` hanya menyimpan profil dari `/v1/me`.

## 3. Beranda — LULUS

Smoke test jsdom mode `authed` (akun `dashboard-qa@contoh.id`, tanpa error JS):

- Sapaan "Halo, QA Dashboard!" tampil; kartu "Belum ada paket aktif" + ajakan "Lihat paket" — jujur, user belum bayar tetap bisa menjelajah (sesuai PRD-v2 §5.4: draft sebelum bayar).
- 3 kartu statistik menampilkan **"Segera hadir"** dengan catatan "rilis sprint berikutnya" — **tanpa angka/statistik palsu**.
- Checklist "Persiapan undanganmu" **0 dari 5 langkah selesai**: langkah 1 "Pilih Paket" berstatus "Langkah berikutnya", langkah 2–5 "Buat Acara / Desain Undangan / Undang Tamu / Publish" berstatus **"Belum terhubung"** (bukan dicentang palsu, bukan disembunyikan), plus penjelasan bahwa status terhubung otomatis saat endpoint rilis.
- Progress bar `0/5` konsisten dengan jumlah langkah.

## 4. Halaman Paket — LULUS

Smoke test mode `authed /paket` (tanpa error JS) + API:

- 3 kartu paket lengkap dari `limits` API: Tingkat 1 Rp 149.000 (coret Rp 199.000), Tingkat 2 Rp 299.000 (coret Rp 399.000), Tingkat 3 Rp 449.000 (coret Rp 599.000), beserta fitur (WA Blast 25/100/200, galeri, E-Gift, QR Check-in, dual bahasa, live streaming, domain, dukungan prioritas).
- Riwayat pesanan: "Belum ada pesanan. Pesananmu akan tampil di sini." (konsisten dengan `GET /v1/orders` kosong).

## 5. Guard route — LULUS

- Tamu membuka langsung `#/paket` (smoke `guest /paket`): **diarahkan ke halaman login** ("Selamat datang kembali", "Lupa password", "Belum punya akun") — tanpa error JS, tanpa isi halaman terproteksi yang bocor.
- Tanpa kilatan: `App.svelte` menahan render di layar boot "Memuat dashboard…" sampai `loadSession()` selesai; guard `$effect` baru jalan setelah `ready`. Penegakan sesungguhnya tetap di server per panggilan API (diuji: `POST /v1/orders` tanpa sesi → 401).

## 6. Responsif & aksesibilitas — LULUS (spot-check kode)

- Layout: sidebar desktop ≥900px; bottom bar 6 menu di HP (`position: fixed`, `min-height: 56px`); tombol `.btn` `min-height: 44px`; nav desktop `min-height: 48px`. Navigasi 6 menu datar sesuai design-direction §3.
- `@media (prefers-reduced-motion: reduce)` ada di `app.css:300`.
- Kontras dihitung dari token (`app.css`): teks utama `#26221c` di `#faf6ef` **14,68:1**; teks muted `#5f574a` **6,61:1**; judul pinus `#1e4d3b` **8,94:1**; emas-teks `#8a6d33` **4,52:1**; putih di pinus **9,63:1**; danger `#a83226` **6,19:1**; sogan `#7a4a2b` **6,86:1** — semua ≥ 4,5:1 (AA). Emas terang `#c6a15b` (2,25:1) hanya dipakai untuk glif dekoratif ✦ dan garis aksen, bukan teks informasi.
- Catatan: `--ink-faint` dipakai harga coret — lihat N-01.

## 7. Beli paket tanpa konfigurasi Duitku — LULUS (konfigurasi, bukan bug UI)

- API: `POST /v1/orders` (authed, `package_code: tingkat-1`) → **503** `{"title":"Service Unavailable","detail":"pembayaran belum dikonfigurasi"}`. Instance API dev memang tidak punya env `DUITKU_*` sama sekali.
- UI (uji klik jsdom pada bundle build, akun authed, rute `#/paket`): klik "Pilih Tingkat 1" → pesan **"pembayaran belum dikonfigurasi" tampil di alert error**, halaman **tetap di `#/paket`**, **tanpa redirect** ke URL bayar, **tanpa error JS**. Tombol kembali normal setelah gagal (`buying` direset).
- Alur kode benar: redirect `window.location.href = out.payment_url` hanya terjadi bila server mengembalikan `payment_url`; bila error, pesan server ditampilkan apa adanya.

---

## Temuan

### N-01 (rendah) — Harga coret kontras di bawah AA
`.strike` di `PackageCard.svelte` memakai `--ink-faint` `#8a8172` → **3,57:1** di atas krem, di bawah 4,5:1 untuk teks 0,95rem. Harga coret adalah informasi harga yang bermakna, bukan hiasan.
**Saran:** pakai `--ink-muted` `#5f574a` (6,61:1) untuk `.strike`.

### N-02 (rendah) — Selisih dokumen: jumlah langkah checklist
PRD-v2 §5.4 menulis "Checklist onboarding terpandu **8 langkah** ala Viding", sedangkan `design-direction.md` §3 menulis **5 langkah** dan implementasi mengikuti design-direction (5 langkah). Pilihan 5 langkah adalah keputusan desain yang disengaja (antitesis To Do List Viding yang gemuk), jadi kemungkinan besar PRD yang perlu dikoreksi — bukan kode.
**Saran:** Laras/Coordinator selaraskan PRD-v2 §5.4 ke 5 langkah.

### N-03 (rendah) — Langkah "Rekening hadiah" tidak ada di checklist
`design-direction.md` §3 menetapkan 5 langkah: Acara → Tema & isi undangan → **Rekening hadiah** → Daftar tamu → Sebar. Dashboard memakai: Pilih Paket → Buat Acara → Desain Undangan → Undang Tamu → Publish — "Rekening hadiah" diganti "Pilih Paket" (dan halaman Hadiah masih placeholder karena endpoint belum ada).
**Saran:** Sinta/Laras putuskan — tambah langkah "Rekening hadiah" (menjadi 6 langkah, atau ganti "Pilih Paket") atau perbarui design-direction. Bukan blocker sprint ini.

### N-04 (rendah) — Komentar `session.ts` tidak selaras dengan perilaku
Komentar di `loadSession()` berbunyi "jangan pura-pura logout — biarkan halaman menampilkan error", tetapi blok `catch` tetap menyetel `sessionState` ke `'guest'` untuk **semua** error termasuk gangguan server non-401, sehingga saat boot gagal karena server error user dilempar ke `/masuk`. Perilakunya sendiri aman (graceful degradation), hanya komentarnya menyesatkan.
**Saran:** selaraskan — entah tampilkan status error di layar boot saat `/v1/me` gagal non-401, atau perbaiki komentarnya.

### N-05 (informasi) — `POST /v1/orders` dengan `package_code` tidak dikenal mengembalikan 503
Pemeriksaan konfigurasi pembayaran di server berjalan **sebelum** validasi paket, sehingga paket tak dikenal ikut mendapat 503 "pembayaran belum dikonfigurasi" (bukan 400/404). Setelah Duitku aktif, validasi paket akan berjalan dan mengembalikan kode yang benar. Bukan bug UI.
**Saran:** Dimas boleh membalik urutan (validasi paket dulu) bila mudah; bukan prioritas.

### N-06 (informasi) — Cakupan sprint: placeholder jujur, bukan temuan gagal
Halaman Acara / Design / Tamu / Hadiah masih placeholder "Segera hadir"; statistik Beranda & langkah checklist 2–5 belum terhubung karena endpoint-nya memang belum ada. Kriteria PRD-v2 §5.4 ("angka ringkasan dihitung dari data nyata") baru terpenuhi sebagian sampai endpoint itu rilis — sesuai rencana sprint, bukan regresi.
**Catatan probe:** smoke test `authed /paket` sempat menandai probe "Rp 149.000" sebagai GAGAL — penyebabnya artefak probe: `formatIDR` memakai `Intl.NumberFormat('id-ID')` yang menyisipkan **non-breaking space (U+00A0)** setelah "Rp". Harga tampil benar di render ("Rp 199.000 Rp 149.000"). Bukan bug.

---

## Yang terverifikasi di luar daftar tugas

- `POST /v1/orders` tanpa sesi → **401** (penegakan server).
- `npm run smoke` (3 mode: tamu, login+Beranda, login+Paket) berjalan tanpa error JS di semua mode.
- Bundle hasil `npm run build` yang diuji adalah build segar (hash sama dengan yang dipakai smoke test).
