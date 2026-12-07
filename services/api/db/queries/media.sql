-- Query media & tema (sprint Invitations, PRD-v2 §5.5–§5.6).
-- Kuota ditegakkan aplikasi dalam transaksi reservasi (bukan query ini).

-- ---------- Media ----------

-- name: CreateMediaAsset :one
-- ID dibuat pemanggil (server) agar kunci storage deterministik dari ID
-- yang sama dengan yang dikembalikan ke klien.
INSERT INTO media_assets (id, owner_id, invitation_id, storage_key, kind, content_type, size_bytes, status, reservation_expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'reserved', $8)
RETURNING *;

-- name: GetMediaAssetByID :one
SELECT * FROM media_assets WHERE id = $1;

-- name: GetMediaAssetByKey :one
SELECT * FROM media_assets WHERE storage_key = $1;

-- name: ListMediaAssetsByIDs :many
-- Dipakai validasi referensi aset di section (harus ready + milik undangan).
SELECT * FROM media_assets WHERE id = ANY($1::uuid[]);

-- name: ListMediaAssetsByInvitation :many
-- Pustaka media owner per undangan (QA-EDT-03): semua aset milik undangan
-- ini, terbaru dulu; RLS + owner di WHERE jalur aplikasi.
SELECT * FROM media_assets WHERE invitation_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: CountMediaAssetsByInvitation :one
-- Total keseluruhan aset satu undangan (dipakai paginasi daftar media;
-- QA-BLAST-01: pola yang sama dengan daftar blast — total harus jumlah
-- semua aset, bukan ukuran halaman).
SELECT count(*) FROM media_assets WHERE invitation_id = $1;

-- name: ConfirmMediaAsset :execrows
-- reserved/validating -> ready; guard status mencegah konfirmasi ganda dan
-- mencegah aset orang lain (owner_id di WHERE, RLS sebagai lapis kedua).
UPDATE media_assets SET status = 'ready', size_bytes = $3, content_type = $4, updated_at = now()
WHERE id = $1 AND owner_id = $2 AND status IN ('reserved', 'validating');

-- name: CountMediaByInvitationKind :one
-- Menghitung aset yang masih memakan kuota (reserved/validating/ready).
SELECT count(*) FROM media_assets
WHERE invitation_id = $1 AND kind = $2 AND status IN ('reserved', 'validating', 'ready');

-- name: ListExpiredReservations :many
-- Reservasi yang kedaluwarsa dan belum dikonfirmasi — untuk penyapu (sweeper).
SELECT * FROM media_assets
WHERE status = 'reserved' AND reservation_expires_at IS NOT NULL AND reservation_expires_at < now()
ORDER BY reservation_expires_at LIMIT $1;

-- name: MarkMediaOrphaned :execrows
UPDATE media_assets SET status = 'orphaned', updated_at = now()
WHERE id = $1 AND status = 'reserved';

-- name: DeleteMediaAsset :execrows
DELETE FROM media_assets WHERE id = $1 AND owner_id = $2;

-- ---------- Tema ----------

-- name: ListActiveThemes :many
SELECT * FROM themes WHERE is_active ORDER BY sort_order, slug;

-- name: GetThemeBySlug :one
SELECT * FROM themes WHERE slug = $1 AND is_active;

-- name: GetThemeByID :one
SELECT * FROM themes WHERE id = $1;
