-- Query token tautan personal (migrasi 00016, WA Blast gelombang 1.5).
-- Tabel guest_link_tokens menyimpan HANYA hash SHA-256 token tautan
-- terpisah per tamu (bukan token undangan utama). Token mentah hidup
-- terenkripsi di wa_blast_recipients.link_token_enc dan di pesan WA yang
-- terkirim — tidak pernah di tabel ini.

-- name: CreateGuestLinkToken :one
-- Catat hash token tautan baru untuk satu tamu (dibuat saat blast dibuat).
INSERT INTO guest_link_tokens (guest_id, invitation_id, blast_id, purpose, token_hash, expires_at)
VALUES ($1, $2, $3, 'blast', $4, $5)
RETURNING *;

-- name: GetGuestByLinkTokenHash :one
-- Resolusi publik (pool sistem): token tautan -> tamu. Token yang sudah
-- dicabut / kedaluwarsa TIDAK resolusi (pemanggil memperlakukannya sama
-- seperti token tidak dikenal — tamu umum, tanpa oracle).
SELECT g.* FROM guest_link_tokens t
JOIN guests g ON g.id = t.guest_id
WHERE t.token_hash = $1 AND t.revoked_at IS NULL AND t.expires_at > now();

-- name: RevokeGuestLinkTokens :execrows
-- Cabut semua token tautan aktif seorang tamu (dipakai saat owner
-- me-reissue token undangan utama tamu: merotasi tautan tamu harus
-- mematikan SEMUA tautan personal yang beredar untuk tamu itu).
UPDATE guest_link_tokens SET revoked_at = now()
WHERE guest_id = $1 AND revoked_at IS NULL;
