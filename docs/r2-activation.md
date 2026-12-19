# Aktivasi Cloudflare R2 + Purge Cache — Produksi

> Dokumen ini menjelaskan cara mengaktifkan storage Cloudflare R2 dan
> purge cache edge untuk SaaS Undangan Digital. **Tidak ada kredensial
> asli di dokumen ini.** Kredensial hanya lewat Secure Vault — jangan
> pernah ditempel di chat, file repo, screenshot, atau log.
>
> Status saat dokumen ini ditulis: kode SUDAH mendukung R2 penuh
> (SigV4 hand-written, presigned PUT, reservasi kuota). Dev berjalan
> dengan driver `local`. Yang kurang hanya kredensial & bucket di
> akun Cloudflare owner — aktivasi = isi env + restart, tanpa ubah kode.

## 1. Yang harus owner siapkan (nanti, saat aktivasi)

Di dashboard Cloudflare (akun resmi platform):

| Item | Keterangan |
|---|---|
| Bucket R2 | Buat bucket, mis. `saas-undangan-media` (R2 → Create bucket) |
| API Token R2 | R2 → Manage R2 API Tokens → buat token **Object Read & Write**, dibatasi ke bucket di atas saja |
| `R2_ACCOUNT_ID` | ID akun Cloudflare (tampil di halaman R2 / Workers) |
| `R2_ACCESS_KEY_ID` | Dari token R2 yang dibuat (rahasia — **hanya via Secure Vault**) |
| `R2_SECRET_ACCESS_KEY` | Dari token R2 yang dibuat (rahasia — **hanya via Secure Vault**; hanya tampil SEKALI saat pembuatan) |
| Metode pembayaran di file | Aktivasi R2 mewajibkan payment method terdaftar di akun Cloudflare, walau tetap di free tier (10 GB-month + 1M Class A + 10M Class B/bulan). Keputusan billing tetap di owner. |
| (Opsional) Domain media publik | Custom domain untuk bucket, mis. `media.<domain-platform>` → isi `R2_PUBLIC_BASE`. Tanpa ini, berkas media disajikan lewat endpoint API `/media/*`. |
| API Token purge | Buat token terpisah, scope **Zone → Cache Purge** pada zone domain platform saja → `CF_API_TOKEN` |
| `CF_ZONE_ID` | Zone ID domain platform (halaman Overview domain di Cloudflare) |

Yang **tidak** perlu diberikan owner: akses login dashboard Cloudflare
untuk Muse — cukup nilai-nilai di atas lewat Secure Vault.

## 2. Env yang harus diisi

```bash
# Komentar selalu di baris sendiri: file env server dibaca systemd
# EnvironmentFile= yang tidak mengenal komentar sebaris — komentar di
# belakang nilai ikut jadi bagian nilai dan merusak URL.
STORAGE_DRIVER=r2
R2_ACCOUNT_ID=<dari dashboard>
R2_ACCESS_KEY_ID=<via Secure Vault>
R2_SECRET_ACCESS_KEY=<via Secure Vault>
R2_BUCKET=saas-undangan-media
# Opsional, hanya bila custom domain media dipasang:
R2_PUBLIC_BASE=https://media.<domain-platform>
# CF_API_TOKEN scope Cache Purge satu zone saja:
CF_API_TOKEN=<via Secure Vault>
CF_ZONE_ID=<dari dashboard>
# Basis URL /i/:slug + purge — host app (dashboard+API di VPS), BUKAN
# apex (apex adalah landing di Cloudflare Pages; tautan undangan ke
# apex akan 404):
PUBLIC_BASE_URL=https://app.<domain-platform>
```

Perilaku fail-closed yang sudah dibangun:

- `STORAGE_DRIVER=r2` tetapi salah satu env R2 kosong → server menolak
  merakit storage (endpoint media & publish nonaktif, auth/payments tetap
  jalan) dan mencatat error keras di log. Tidak ada fallback diam-diam
  ke disk lokal di production.
- `CF_API_TOKEN`/`CF_ZONE_ID` kosong → purge menjadi no-op yang dicatat
  sebagai peringatan. Publish tetap jalan (snapshot di storage adalah
  sumber kebenaran; Cache-Control publik dibatasi `max-age=300`). Di
  production kedua env ini WAJIB diisi agar suspend/ganti slug langsung
  menginvalidasi edge (temuan Rizky).

## 3. Yang disimpan di R2

| Pola kunci | Isi |
|---|---|
| `staging/<asset-id>` | Upload mentah menunggu konfirmasi (dihapus job `media_sweep` ≤24 jam bila tak tervalidasi) |
| `media/<asset-id>.<ext>` | Media final milik undangan (foto galeri, video, musik) |
| `invitations/<id>/v<n>.html` | Snapshot HTML hasil publish versi n |
| `invitations/<id>/v<n>-og.png` | OG image 1200×630 versi n |

Kuota free tier R2 menampung ±600–1.300 undangan pada 50 foto/undangan;
pemakaian ditekan oleh kuota paket per akun (galeri 50/100/tanpa batas
wajar, video 0/1/3) + reservasi server sebelum presigned diterbitkan.

## 4. Checklist verifikasi setelah aktivasi

1. `APP_MODE=api` start → log tidak memuat error storage.
2. Upload satu foto dari dashboard → objek `media/...` muncul di bucket.
3. Publish undangan → objek `invitations/<id>/v1.html` + `v1-og.png` ada.
4. Buka `/i/<slug>` → 200; suspend → purge tercatat di log
   ("purge cloudflare berhasil") dan halaman menjadi 404.
5. Upload tanpa confirm → setelah ≤24 jam objek `staging/...` hilang
   (job `media_sweep` di worker).

## 5. Belum dibangun (di luar aktivasi R2)

- **Pipeline transkode video & ekstraksi poster** (rendisi design
  §2B.3: cover ≤6MB, story ≤25MB, poster otomatis) — butuh ffmpeg di
  worker; saat ini video disimpan apa adanya dan poster wajib diunggah
  manual (publish menolak section video tanpa poster).
- **Cloudflare for SaaS / subdomain per undangan** — sprint ini memakai
  path `/i/:slug`; subdomain dinamis menyusul sprint domain.
- **Turnstile pada klaim gift-registry** — di luar scope B-2 yang
  sudah tuntas (OTP + register + RSVP + ucapan publik ber-Turnstile
  sejak 2026-12-19); klaim saat ini hanya limiter per-(undangan, IP)
  + moderasi ucapan untuk ucapan. Lihat `docs/backlog.md` §0f.
