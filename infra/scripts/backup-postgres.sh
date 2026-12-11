#!/usr/bin/env bash
# Backup harian PostgreSQL SaaS Undangan (pg_dump format custom, terkompresi).
#
# Dipanggil systemd saas-backup.service (timer 03:00). Env dibaca dari
# /etc/saas-undangan/backup.env:
#   BACKUP_DATABASE_URL — DSN peran backup (WAJIB pg_read_all_data +
#                          BYPASSRLS — SELECT saja gagal di tabel ber-RLS;
#                          JANGAN pakai
#                          peran saas_api/saas_worker — keduanya tidak punya
#                          SELECT ke semua tabel).
#   BACKUP_DIR          — direktori tujuan (default /var/backups/saas-undangan)
#   BACKUP_RETENTION_DAYS — retensi file (default 7)
#
# TIDAK mencetak DSN atau isi database ke log/stdout.
set -euo pipefail

BACKUP_DIR="${BACKUP_DIR:-/var/backups/saas-undangan}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
: "${BACKUP_DATABASE_URL:?BACKUP_DATABASE_URL belum diisi di backup.env}"

mkdir -p "$BACKUP_DIR"
STAMP="$(date +%F-%H%M)"
FILE="$BACKUP_DIR/saas_undangan-$STAMP.dump"

# pg_dump format custom (-Fc): terkompresi + bisa restore per-tabel.
pg_dump -Fc -d "$BACKUP_DATABASE_URL" -f "$FILE"
chmod 600 "$FILE"
echo "backup tersimpan: $FILE ($(du -h "$FILE" | cut -f1))"

# Retensi: hapus dump lebih tua dari N hari.
find "$BACKUP_DIR" -name 'saas_undangan-*.dump' -type f -mtime +"$RETENTION_DAYS" -delete

# Verifikasi cepat: dump bisa dibaca header-nya (bukan sekadar file kosong).
pg_restore -l "$FILE" > /dev/null
echo "backup terverifikasi (daftar isi dapat dibaca), retensi ${RETENTION_DAYS} hari"

# CATATAN: backup ini masih DI DALAM VPS. Salinan keluar (off-site) WAJIB
# diatur terpisah (rsync/rclone ke penyimpanan owner) — lihat
# docs/deployment.md §8 dan §12. Backup yang hanya ada di satu mesin bukan backup.
