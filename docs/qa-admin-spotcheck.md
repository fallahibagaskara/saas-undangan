# Spot-check Perbaikan QA-ADM-01 & QA-ADM-02 — Laporan Nadia

**Verdict: LULUS — sprint Panel Admin resmi ditutup.**

Semua diverifikasi sendiri dengan binary segar dari source saat ini + DB
scratch sendiri + harness HTTP Python buatan sendiri (bukan mengulang klaim
Dimas). Kode tidak diubah.

## Yang diverifikasi

- **Binary segar** dibangun dari source (`go build ./cmd/server`, go1.27.4);
  migrasi 00001→00013 dari DB kosong bersih ke goose v13 (seed paket
  149/299/449rb, tabel `admin_order_actions` & `admin_recovery_codes` ada).
- **Harness sendiri** (`/tmp/spot_adm/spotcheck.py`, urllib + TOTP murni
  Python): 5 user terdaftar (2 admin, 3 customer), promosi admin via SQL,
  alur TOTP penuh (login → `totp_setup_required` → setup → verify-setup
  10 kode pemulihan → login ulang → `totp_required` → route admin 403
  sebelum verify → verify 200), lalu 21 cek paginasi — **21/21 lulus**
  pada DB bersih (run pertama 17/21: 4 "gagal" murni artefak harness —
  DB masih berisi 5 user dari run sebelumnya yang terputus di tengah,
  sehingga total users 10 bukan 5; setelah DB dibuat ulang dari nol,
  run bersih 21/21).
- **Koroborasi:** `TestAdminFlowEndToEnd` repo PASS di DB scratch kedua
  (termasuk regresi paginasi §10 yang baru).

## QA-ADM-01 — LULUS

`limit`/`offset` kini dihormati di ketiga endpoint list admin
(`Limit`/`Offset` dideklarasikan sejajar, struct tertanam `paginationInput`
sudah tidak ada):

| Endpoint | limit=1 | limit=2 | offset=1 | total |
|---|---|---|---|---|
| `GET /v1/admin/users` | 1 item, total 5 | 2 item, total 5 | 1 item berbeda | benar |
| `GET /v1/admin/audit-logs` | 1 item, total 10 | 2 item | 1 item berbeda | benar |
| `GET /v1/admin/order-actions` | 1 item, total 2 | 2 item | 1 item berbeda | benar |

Order-actions diuji lewat endpoint asli: 2 order dibuat (SQL) +
`POST .../request-action` refund ×2 sebagai admin A (200), lalu
paginasi list terbukti benar. Default tanpa parameter juga benar
(users: 5 item / total 5; offset=4: 1 item terakhir).

## QA-ADM-02 — LULUS

- `docs/deployment.md` §9 kini memandu setup TOTP **lewat API** dengan
  contoh curl lengkap (login → `POST /v1/auth/totp/setup` →
  `POST /v1/auth/totp/verify-setup` → `POST /v1/auth/totp/verify`),
  dan menyatakan eksplisit "belum ada UI admin/TOTP di dashboard —
  endpoint-nya lengkap; begitu UI admin dibangun, langkah ini pindah ke
  Pengaturan/Keamanan di dashboard". Path dan body contoh cocok dengan
  endpoint yang saya uji sendiri di spot-check ini.
- `infra/scripts/backup-postgres.sh` baris 37 kini merujuk
  "docs/deployment.md §8 dan §12" — benar: §8 adalah Backup (salinan
  off-site dibahas di sana) dan §12 mencatat salinan off-site otomatis
  sebagai item yang belum ada.

## Kebersihan

Kode tidak diubah; PostgreSQL 5433 tidak dimatikan; DB dev
`saas_undangan`/`saas_undangan_fix` tidak disentuh (masih ada, sehat);
kedua DB scratch (`saas_undangan_spot_adm`, `saas_undangan_spot_adm2`)
sudah dihapus; server API QA (:18086) dimatikan dan port tertutup;
API dev :18080 tetap jalan (healthz 200). Harness spot-check tersimpan
di `/tmp/spot_adm/` (ephemeral).
