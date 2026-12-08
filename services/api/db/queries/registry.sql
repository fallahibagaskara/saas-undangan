-- Query Gift Registry (migrasi 00014).
-- Owner: CRUD penuh lewat pool api + RLS konteks tenant.
-- Publik: baca + klaim lewat pool worker (policy sistem 00014);
-- klaim ATOMIK bersyarat claimed_at IS NULL — dua tamu balapan mengklaim
-- barang yang sama, tepat satu yang menang (execrows=1).

-- name: CreateGiftRegistryItem :one
INSERT INTO gift_registry_items (invitation_id, name, estimated_price, store_url, note, position)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListGiftRegistryItems :many
SELECT * FROM gift_registry_items
WHERE invitation_id = $1
ORDER BY position ASC, created_at ASC;

-- name: GetGiftRegistryItem :one
SELECT * FROM gift_registry_items WHERE id = $1;

-- name: UpdateGiftRegistryItem :one
UPDATE gift_registry_items
SET name = $2, estimated_price = $3, store_url = $4, note = $5, updated_at = now()
WHERE id = $1 AND invitation_id = $6
RETURNING *;

-- name: ClearGiftRegistryClaim :execrows
-- Owner melepas klaim tamu (barang kembali tersedia untuk tamu lain).
UPDATE gift_registry_items
SET claim_name = NULL, claimed_at = NULL, updated_at = now()
WHERE id = $1 AND invitation_id = $2;

-- name: DeleteGiftRegistryItem :execrows
DELETE FROM gift_registry_items WHERE id = $1 AND invitation_id = $2;

-- name: MaxGiftRegistryPosition :one
SELECT COALESCE(MAX(position), -1)::int AS max_position
FROM gift_registry_items WHERE invitation_id = $1;

-- name: ClaimGiftRegistryItem :execrows
-- Klaim publik: hanya berhasil bila item belum diklaim siapa pun.
UPDATE gift_registry_items
SET claim_name = $2, claimed_at = now(), updated_at = now()
WHERE id = $1 AND invitation_id = $3 AND claimed_at IS NULL;
