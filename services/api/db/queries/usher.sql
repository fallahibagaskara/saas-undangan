-- Query PIN + sesi usher QR check-in (migrasi 00023, backlog gelombang 2).
-- Dua jalur akses:
--   owner  — pool saas_api + konteks tenant RLS (kelola PIN, cabut sesi).
--   usher  — pool saas_worker tanpa konteks tenant (login slug+PIN,
--            resolusi sesi); penyaringan undangan/PIN/versi/kedaluwarsa
--            ditegakkan lapisan layanan (internal/invitations/usher.go).

-- name: GetUsherPinByInvitation :one
SELECT * FROM usher_pins WHERE invitation_id = $1;

-- name: UpsertUsherPin :one
-- Buat/ganti PIN: hash baru, version naik (sesi usher lama langsung
-- gugur karena pin_version tidak lagi cocok), lockout direset.
INSERT INTO usher_pins (invitation_id, pin_hash)
VALUES ($1, $2)
ON CONFLICT (invitation_id) DO UPDATE
SET pin_hash = EXCLUDED.pin_hash,
    version = usher_pins.version + 1,
    failed_attempts = 0,
    locked_until = NULL,
    updated_at = now()
RETURNING *;

-- name: DeleteUsherPin :execrows
-- Nonaktifkan PIN. Sesi ikut mati: resolusi sesi mewajibkan baris PIN
-- ada dengan version cocok (dan owner juga menghapus baris sesi).
DELETE FROM usher_pins WHERE invitation_id = $1;

-- name: RecordUsherPinFailure :one
-- Catat satu kegagalan login secara atomik; mencapai ambang -> kunci
-- selama lock_seconds. Guard pin_hash: kegagalan terhadap PIN lama yang
-- sudah diganti owner di tengah jalan tidak mengunci PIN baru.
UPDATE usher_pins
SET failed_attempts = failed_attempts + 1,
    locked_until = CASE
        WHEN failed_attempts + 1 >= sqlc.arg(threshold)::int
        THEN now() + make_interval(secs => sqlc.arg(lock_seconds)::int)
        ELSE locked_until
    END,
    updated_at = now()
WHERE invitation_id = sqlc.arg(invitation_id)
  AND pin_hash = sqlc.arg(pin_hash)
RETURNING *;

-- name: ResetUsherPinFailures :exec
-- Login berhasil: nolkan penghitung kegagalan (guard pin_hash sama
-- seperti RecordUsherPinFailure agar tidak menyentuh PIN baru).
UPDATE usher_pins
SET failed_attempts = 0, locked_until = NULL, updated_at = now()
WHERE invitation_id = $1 AND pin_hash = $2;

-- name: CreateUsherSession :one
INSERT INTO usher_sessions (invitation_id, token_hash, pin_version, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUsherSessionByTokenHash :one
SELECT * FROM usher_sessions WHERE token_hash = $1;

-- name: DeleteUsherSessionByTokenHash :execrows
-- Logout usher: cabut sesi sendiri.
DELETE FROM usher_sessions WHERE token_hash = $1;

-- name: DeleteUsherSessionsByInvitation :exec
-- Pencabutan massal saat PIN diganti/dinonaktifkan (jalur owner).
DELETE FROM usher_sessions WHERE invitation_id = $1;

-- name: DeleteExpiredUsherSessions :exec
-- Pembersihan oportunistik sesi kedaluwarsa undangan ini (saat login).
DELETE FROM usher_sessions WHERE invitation_id = $1 AND expires_at <= now();

-- name: CountActiveUsherSessions :one
SELECT count(*) FROM usher_sessions
WHERE invitation_id = $1 AND expires_at > now();
