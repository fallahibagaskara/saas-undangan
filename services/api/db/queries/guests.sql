-- Query tamu, RSVP, ucapan (sprint Invitations, PRD-v2 §5.7).
-- Anti-duplikat RSVP ditegakkan UNIQUE (invitation_id, normalized_name) +
-- upsert di bawah (proyek riset: satu entri per nama ternormalisasi).
-- Ucapan baru SELALU masuk Review (is_hidden=true); owner mempublish.

-- ---------- Tamu ----------

-- name: CreateGuest :one
-- variant_id opsional (Split Invitation): impor CSV kolom `varian`
-- menetapkannya; pembuatan manual membiarkannya NULL (basis).
INSERT INTO guests (invitation_id, name, normalized_name, phone_e164, group_label, token_hash, variant_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetGuestByTokenHash :one
-- Dipakai personalisasi publik (pool sistem): token mentah tidak pernah
-- disimpan; yang dicari hash-nya. Unik global via guests_token_uidx.
SELECT * FROM guests WHERE token_hash = $1;

-- name: GetGuestByID :one
SELECT * FROM guests WHERE id = $1;

-- name: UpdateGuestTokenHash :execrows
-- Ganti hash token tamu (re-issue tautan, QA-EDT-04): token lama langsung
-- tidak berlaku karena hash-nya tertimpa; guard invitation_id mencegah
-- penukaran token lintas undangan.
UPDATE guests SET token_hash = $2, updated_at = now()
WHERE id = $1 AND invitation_id = $3;

-- name: ListGuestsByInvitation :many
SELECT * FROM guests WHERE invitation_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: ListGuestNormalizedNames :many
-- Kunci anti-duplikat untuk impor CSV: nama ternormalisasi yang sudah ada.
SELECT normalized_name FROM guests WHERE invitation_id = $1;

-- name: CountGuestsByInvitation :one
SELECT count(*) FROM guests WHERE invitation_id = $1;

-- ---------- RSVP ----------

-- name: UpsertRSVP :one
-- INSERT ... ON CONFLICT: kirim ulang dengan nama sama menimpa entri lama
-- (edit RSVP), bukan menambah baris. guest_id boleh NULL (tamu tanpa token).
INSERT INTO rsvps (invitation_id, guest_id, name, normalized_name, attendance, guest_count)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (invitation_id, normalized_name) DO UPDATE
  SET guest_id = EXCLUDED.guest_id,
      attendance = EXCLUDED.attendance,
      guest_count = EXCLUDED.guest_count,
      updated_at = now()
RETURNING *;

-- name: ListRSVPsByInvitation :many
SELECT * FROM rsvps WHERE invitation_id = $1 ORDER BY updated_at DESC LIMIT $2 OFFSET $3;

-- name: CountRSVPsByInvitation :one
SELECT count(*) FROM rsvps WHERE invitation_id = $1;

-- ---------- Ucapan ----------

-- name: CreateWish :one
INSERT INTO wishes (invitation_id, guest_id, name, message, has_link, is_hidden)
VALUES ($1, $2, $3, $4, $5, true)
RETURNING *;

-- name: ListWishesPublic :many
-- Hanya ucapan yang sudah dipublish owner (is_hidden=false), terbaru dulu.
SELECT * FROM wishes WHERE invitation_id = $1 AND NOT is_hidden ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: ListWishesByInvitation :many
-- Semua ucapan incl. antrean Review — untuk owner.
SELECT * FROM wishes WHERE invitation_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3;

-- name: SetWishHidden :execrows
UPDATE wishes SET is_hidden = $2 WHERE id = $1 AND invitation_id = $3;

-- name: GetWishByID :one
SELECT * FROM wishes WHERE id = $1;
