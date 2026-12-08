-- Query varian segmen undangan / Split Invitation (migrasi 00017).
-- Varian menyimpan salinan section penuh (invitation_variant_sections);
-- section basis (invitation_sections) tidak pernah disentuh query di sini.

-- ---------- Varian ----------

-- name: CreateInvitationVariant :one
INSERT INTO invitation_variants (invitation_id, key, name, is_default)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListInvitationVariants :many
SELECT * FROM invitation_variants WHERE invitation_id = $1 ORDER BY created_at, key;

-- name: GetInvitationVariant :one
SELECT * FROM invitation_variants WHERE id = $1;

-- name: GetInvitationVariantByKey :one
SELECT * FROM invitation_variants WHERE invitation_id = $1 AND key = $2;

-- name: UpdateInvitationVariant :one
UPDATE invitation_variants SET name = $2, is_default = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ClearDefaultVariant :execrows
-- Lepas penanda default dari semua varian lain satu undangan (dipakai
-- dalam transaksi yang sama sebelum menetapkan default baru — partial
-- unique index invitation_variants_one_default_uidx menegakkan sisanya).
UPDATE invitation_variants SET is_default = false, updated_at = now()
WHERE invitation_id = $1 AND is_default AND id <> $2;

-- name: UpdateInvitationVariantDataOverride :one
-- Simpan timpaan data teks inti milik varian (migrasi 00018). Kolom ini
-- milik baris varian — invitation_data basis tidak pernah disentuh.
UPDATE invitation_variants SET data_override = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteInvitationVariant :execrows
-- Tamu yang menunjuk varian ini kembali ke basis lewat FK ON DELETE SET NULL.
DELETE FROM invitation_variants WHERE id = $1 AND invitation_id = $2;

-- name: CountGuestsByVariant :one
SELECT count(*) FROM guests WHERE variant_id = $1;

-- ---------- Section varian ----------

-- name: ListVariantSections :many
SELECT * FROM invitation_variant_sections WHERE variant_id = $1 ORDER BY position;

-- name: DeleteVariantSections :execrows
DELETE FROM invitation_variant_sections WHERE variant_id = $1;

-- name: InsertVariantSection :one
INSERT INTO invitation_variant_sections (variant_id, invitation_id, type, variant, position, is_enabled, config)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- ---------- Penetapan tamu ----------

-- name: SetGuestVariant :execrows
-- Tetapkan (atau kosongkan, variant_id NULL) varian seorang tamu; guard
-- invitation_id mencegah penetapan lintas undangan.
UPDATE guests SET variant_id = $2, updated_at = now()
WHERE id = $1 AND invitation_id = $3;
