# Aktivasi WA Blast — Meta Cloud API & Persetujuan Template

> Dokumen ini menjelaskan cara mengaktifkan pengiriman WhatsApp nyata pada
> SaaS Undangan Digital. **Tidak ada kredensial asli di dokumen ini.**
> Kredensial hanya lewat Secure Vault — jangan pernah ditempel di chat,
> file repo, screenshot, atau log.

## 0. Status saat ini (2026-12-16)

Backend WA Blast + QR check-in **sudah selesai dan terverifikasi** tanpa
provider nyata (migrasi 00012, flow test
`internal/httpapi/blast_flow_test.go` PASS):

- 4 kategori template (invitation, rsvp_reminder, event_reminder, qr_code)
  × ID/EN, kuota paket ditegakkan atomik (25/100/200), antrean River per
  pesan, circuit breaker harian, STOP/opt-out, suspensi otomatis tenant.
- QR check-in: token QR terpisah per tamu, check-in idempoten lewat sesi
  owner atau sesi usher PIN acara (migrasi 00023, backlog §0g), gate
  fitur paket (Tingkat 2+).

Provider nyata **sudah ada di kode**: `WA_PROVIDER=meta` =
WhatsApp Cloud API resmi Meta langsung (tanpa BSP perantara),
`internal/wa/meta.go` — OTP lewat template AUTHENTICATION copy-code,
blast lewat template di `templates.go`, terbukti test server Graph
API palsu. Yang **belum** ada tinggal sisi akun: WhatsApp Business
Account + nomor terdaftar + persetujuan template Meta. Tanpa
kredensial itu pengiriman berjalan lewat `wa.LogStub` (mencatat
template + nomor tujuan saja, tidak mengirim apa pun) dan
**dilarang naik ke production** — `config.Load` menolak
`WA_PROVIDER=stub` di production, `WA_PROVIDER=meta` yang tidak
lengkap juga menolak start (fail-closed).

## 1. Yang harus diputuskan owner (sebelum aktivasi)

| Item | Keterangan |
|---|---|
| Jalur Meta langsung | Kode memakai Cloud API resmi Meta (`WA_PROVIDER=meta`), jadi tidak ada BSP perantara yang harus dipilih/dibayar di atas tarif Meta. Biaya per pesan mengikuti tarif kategori Meta (authentication/utility/marketing, per negara penerima) — janji blast tidak dicetak di materi penjualan sebelum template disetujui. BSP tetap bisa ditambah belakangan sebagai provider lain bila dibutuhkan. |
| Nomor WhatsApp Business | WhatsApp Business Account + nomor pengirim terdaftar di Meta + verifikasi nama tampilan bisnis; access token system user permanen. |
| Template disetujui | 4 nama template yang diajukan (lihat §3) harus disetujui Meta **sebelum** pengiriman nyata pertama. Proses persetujuan di luar kendali kita — mulai paling awal. |

## 2. Nama template yang diajukan

Nama-nama ini sudah dipakai kode (`internal/wa/templates.go`) dan harus
didaftarkan dengan isi yang sama persis ke Meta:

| Kategori | Nama template | Parameter body (berurutan) |
|---|---|---|
| Kirim Undangan | `undangan_invitation` | nama tamu, nama mempelai, tanggal acara, tautan undangan |
| Pengingat RSVP | `undangan_rsvp_reminder` | sama |
| Pengingat Acara | `undangan_event_reminder` | sama |
| Kirim Kode QR | `undangan_qr_code` | sama |

Bahasa: `id` (default) dan `en` (butuh paket dual language, Tingkat 2+).
Isi lengkap ada di `internal/wa/templates.go` — jangan ubah wording tanpa
mengajukan ulang template ke Meta.

## 3. Env yang harus diisi (saat provider nyata dipasang)

```bash
# Komentar selalu di baris sendiri: file env server dibaca systemd
# EnvironmentFile= yang tidak mengenal komentar sebaris.
WA_PROVIDER=meta
# ID nomor pengirim + access token system user dari Meta (rahasia):
WA_META_PHONE_NUMBER_ID=<digit-id-nomor-pengirim-meta>
WA_META_ACCESS_TOKEN=<token-system-user-meta>
# Opsional (default di kode):
# WA_META_API_VERSION=v26.0
# WA_OTP_TEMPLATE=undangan_otp
# WA_OTP_LANGUAGE=id
# 0 = jumlah kuota paket semua undangan owner:
WA_BLAST_DAILY_TENANT_CAP=0
# Batas kirim harian global (pembatas biaya):
WA_BLAST_DAILY_GLOBAL_CAP=5000
```

Catatan:

- `DATABASE_URL_WORKER` **wajib** di proses `api` agar pembuatan blast
  yang gagal enqueue tetap bisa difinalisasi; worker River sendiri
  memakai pool `saas_worker` sebagai pool sistem.
- Batas harian tenant default = jumlah kuota paket owner — tenant tidak
  bisa mengirim lebih dalam sehari daripada total kuotanya. Batas global
  default 5000/hari melindungi dari tagihan tak terduga bila banyak tenant
  aktif bersamaan.
- Suspensi otomatis (≥5 gagal dan tingkat gagal >50% dalam satu blast)
  hanya bisa dibuka lewat panel admin (dashboard `/admin` → tab
  Pengguna → Buka Suspensi WA) — bukan lewat API customer.

## 4. Batasan yang disengaja di rilis awal (baca sebelum demo ke customer)

1. **Tautan di pesan adalah tautan PERSONAL per tamu** (`/i/<slug>?t=…`,
   gelombang 1.5, migrasi 00016). Skemanya TIDAK melemahkan model token
   utama: saat blast dibuat, server menerbitkan **token tautan terpisah**
   per penerima (128-bit acak, format sama seperti token tamu) —
   hash SHA-256-nya disimpan di `guest_link_tokens` untuk resolusi,
   mentahnya disimpan **terenkripsi AES-256-GCM** di
   `wa_blast_recipients.link_token_enc` (kunci env `WA_LINK_ENC_KEY`,
   wajib di production) dan hanya dibuka worker saat menyusun pesan.
   Token tautan berlaku paling lama 90 hari atau sampai undangan kedaluwarsa,
   dan **ikut dicabut bila token utama tamu di-reissue**. Bila dekripsi
   gagal, worker jatuh ke tautan publik (pengiriman tidak pernah gagal
   karena tautan). Blast yang dibuat sebelum fitur ini tetap memakai
   tautan publik.
2. **STOP masuk lewat `wa_opt_outs`** — endpoint owner
   `POST /v1/wa/opt-out` dan (nanti) webhook inbound Meta.
   Webhook inbound belum dibangun; webhook itu yang akan mencatat
   STOP otomatis dari balasan tamu.
3. **Check-in lewat sesi owner atau PIN usher** — PIN acara per undangan
   selesai 2026-12-20 (migrasi 00023, halaman `/usher`, backlog §0g);
   aplikasi Usher native tetap gelombang berikutnya.
4. **Tidak ada pengiriman ulang otomatis** di luar retry River
   (maks 3 percobaan per pesan). Pesan yang gagal final tercatat di detail
   blast; owner bisa membuat blast baru untuk penerima yang gagal (kuota
   tetap dihitung dari recipient yang dibuat).

## 5. Checklist pra-launch blast nyata

- [ ] WhatsApp Business Account + nomor terverifikasi + token system user
- [ ] Template OTP AUTHENTICATION copy-code (`undangan_otp`) + 4 template
      blast disetujui Meta (ID + EN bila dual language dijual)
- [x] Implementasi `wa.Provider` Meta Cloud API ditulis +
      `WA_PROVIDER=meta` diterima `main.go` (2026-12-16)
- [ ] Uji sandbox: blast ke nomor uji sendiri, semua kategori, STOP
      dibalas -> tidak menerima blast berikutnya
- [ ] Webhook inbound STOP terpasang + terverifikasi
- [ ] Batas harian tenant/global disetujui owner (biaya)
- [ ] Panel admin bisa membuka suspensi tenant
- [x] Turnstile di OTP request + register + RSVP/ucapan/klaim gift-registry publik
      (gerbang B-2 tuntas) terpasang di kode + wajib di production
      (OTP/register 2026-12-17, RSVP/ucapan 2026-12-19, klaim gift-registry 2026-12-20); kunci widget
      Cloudflare diisi owner saat aktivasi
