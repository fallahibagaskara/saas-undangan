#!/usr/bin/env bash
# Menghasilkan db/schema.sql (snapshot DDL untuk sqlc) dari migrasi goose.
# - Migrasi skema murni (00001 ekstensi, 00002 tabel): seluruh bagian Up.
# - Migrasi campuran (00004 dst.): hanya blok bertanda
#   "-- sqlc-schema:begin" s.d. "-- sqlc-schema:end" (DDL CREATE TABLE/INDEX).
# Migrasi 00003 (peran/RLS/grants) tidak dikenal parser sqlc dan tidak
# memengaruhi bentuk tabel, jadi tidak diekstrak.
# Jalankan lewat: make schema
set -euo pipefail
cd "$(dirname "$0")/.."

OUT=db/schema.sql
{
    echo "-- FILE TERGENERATE oleh scripts/extract-schema.sh dari db/migrations/."
    echo "-- JANGAN EDIT MANUAL. Sumber kebenaran skema adalah file migrasi goose."
    echo
    for f in db/migrations/00001_*.sql db/migrations/00002_*.sql; do
        awk '/-- \+goose Up/{flag=1; next} /-- \+goose Down/{flag=0} flag' "$f"
        echo
    done
    # Semua migrasi 00004+ : hanya blok bertanda -- sqlc-schema:begin/end
    # (DDL CREATE/ALTER TABLE/INDEX). 00003 (peran/RLS/grants) sengaja tidak
    # diekstrak — tidak dikenal parser sqlc.
    for f in db/migrations/0000[4-9]_*.sql db/migrations/0001[0-9]_*.sql db/migrations/0002[0-9]_*.sql; do
        [ -e "$f" ] || continue
        awk '/-- sqlc-schema:begin/{flag=1; next} /-- sqlc-schema:end/{flag=0} flag' "$f"
        echo
    done
} > "$OUT"
echo "schema ditulis ke $OUT"
