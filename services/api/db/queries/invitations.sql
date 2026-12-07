-- Query undangan, data, section, versi (sprint Invitations, PRD-v2 §5.5–§5.6).
-- Semua akses tenant berjalan lewat db.WithTenantTx / WithTenantRead (konteks
-- RLS app.user_id); query bernama *System dipakai jalur sistem (fulfillment
-- Duitku, pool saas_worker) yang punya policy worker sendiri (00008).

-- ---------- Undangan ----------

-- name: CreateInvitation :one
INSERT INTO invitations (owner_id, package_id, order_id, slug, status, title, event_type, expires_at)
VALUES ($1, $2, $3, $4, 'draft', $5, 'wedding', $6)
RETURNING *;

-- name: GetInvitationByID :one
SELECT * FROM invitations WHERE id = $1;

-- name: GetInvitationBySlug :one
-- Dipakai penyaji publik (pool sistem): slug unik global; status diperiksa
-- aplikasi (hanya published yang tayang).
SELECT * FROM invitations WHERE slug = $1;

-- name: ListInvitationsByOwner :many
SELECT * FROM invitations WHERE owner_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: CountInvitationsByOwner :one
SELECT count(*) FROM invitations WHERE owner_id = $1;

-- name: UpdateInvitationMeta :one
-- Judul + slug (slug unik; pelanggaran unik -> 409 di handler). Status tidak
-- diubah di sini (transisi status punya query sendiri dengan guard).
UPDATE invitations SET title = $2, slug = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetInvitationStatus :execrows
-- Transisi status dengan guard status-lama di WHERE: tidak ada lompatan
-- status liar (draft->published, published->suspended, suspended->published,
-- published->draft, *->suspended lewat guard terpisah di Go).
UPDATE invitations SET status = $2, published_at = $3, updated_at = now()
WHERE id = $1 AND status = $4;

-- name: SetInvitationCurrentVersion :execrows
UPDATE invitations SET current_version = $2, updated_at = now()
WHERE id = $1 AND current_version < $2;

-- name: LinkOrderInvitation :execrows
-- Menautkan undangan hasil fulfillment ke order; guard invitation_id IS NULL
-- menjaga tepat-satu-undangan per order walau fulfillment dipanggil ulang.
UPDATE orders SET invitation_id = $2, updated_at = now()
WHERE id = $1 AND invitation_id IS NULL;

-- name: GetPackageByID :one
SELECT * FROM packages WHERE id = $1;

-- ---------- Data undangan ----------

-- name: UpsertInvitationData :one
INSERT INTO invitation_data (invitation_id, data)
VALUES ($1, $2)
ON CONFLICT (invitation_id) DO UPDATE SET data = $2, updated_at = now()
RETURNING *;

-- name: GetInvitationData :one
SELECT * FROM invitation_data WHERE invitation_id = $1;

-- ---------- Section ----------

-- name: ListSectionsByInvitation :many
SELECT * FROM invitation_sections WHERE invitation_id = $1 ORDER BY position;

-- name: DeleteSectionsByInvitation :exec
DELETE FROM invitation_sections WHERE invitation_id = $1;

-- name: InsertSection :one
INSERT INTO invitation_sections (invitation_id, type, variant, position, is_enabled, config)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- ---------- Versi snapshot ----------

-- name: CreateVersion :one
INSERT INTO invitation_versions (invitation_id, version, snapshot, created_by)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetVersion :one
SELECT * FROM invitation_versions WHERE invitation_id = $1 AND version = $2;

-- name: ListVersionsByInvitation :many
SELECT * FROM invitation_versions WHERE invitation_id = $1 ORDER BY version DESC LIMIT $2;

-- name: GetLatestVersion :one
SELECT * FROM invitation_versions WHERE invitation_id = $1 ORDER BY version DESC LIMIT 1;
