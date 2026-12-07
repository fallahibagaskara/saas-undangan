-- Query QR check-in (PRD-v2 §5.7, sprint WA/QR).
-- Token QR terpisah dari token undangan (kolom guests.qr_token_hash,
-- 00012): bisa dicabut/diganti tanpa mengubah tautan undangan tamu.
-- Check-in diputuskan lewat sesi owner (dashboard scanner) — BUKAN endpoint
-- publik anonim; semua query di bawah berjalan dengan konteks tenant RLS.

-- name: UpdateGuestQRTokenHash :execrows
-- Ganti hash token QR tamu (generate / regenerate): token lama langsung
-- tidak berlaku karena hash-nya tertimpa; guard invitation_id mencegah
-- penukaran token lintas undangan.
UPDATE guests SET qr_token_hash = $2, updated_at = now()
WHERE id = $1 AND invitation_id = $3;

-- name: GetGuestByQRTokenHash :one
-- Resolusi token QR mentah -> tamu (hash SHA-256 dicari di DB). Unik global
-- via guests_qr_token_uidx.
SELECT * FROM guests WHERE qr_token_hash = $1;

-- name: MarkGuestCheckedIn :one
-- Tandai hadir: hanya bila belum check-in (guard checked_in_at IS NULL).
-- Mengembalikan baris bila berhasil; pgx.ErrNoRows bila sudah check-in
-- (service lalu mengambil baris lama — idempoten, bukan error).
UPDATE guests SET checked_in_at = now(), updated_at = now()
WHERE id = $1 AND checked_in_at IS NULL
RETURNING *;

-- name: ListCheckedInGuests :many
SELECT * FROM guests
WHERE invitation_id = $1 AND checked_in_at IS NOT NULL
ORDER BY checked_in_at DESC LIMIT $2 OFFSET $3;

-- name: CountCheckedInByInvitation :one
SELECT count(*) FROM guests
WHERE invitation_id = $1 AND checked_in_at IS NOT NULL;
