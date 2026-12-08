-- +goose Up
-- Migrasi 00016 — Tautan personal per-tamu di WA Blast (gelombang 1.5).
--   Masalah: worker tidak bisa merekonstruksi tautan personal tamu karena
--   token mentah tamu TIDAK PERNAH disimpan (hanya hash di guests.token_hash).
--   Solusi (pola token QR 00012 + enkripsi secret TOTP):
--     * Token tautan TERPISAH per recipient blast: acak >=128-bit, dibuat
--       di proses API saat blast dibuat. Bukan token undangan utama tamu —
--       menerbitkan/mencabutnya tidak mengganggu tautan yang dibagikan
--       owner secara manual.
--     * guest_link_tokens menyimpan HANYA hash SHA-256 token + masa berlaku
--       + penanda cabut; inilah tabel resolusi untuk ?t= di penyaji publik.
--     * wa_blast_recipients.link_token_enc menyimpan token mentah
--       TERENKRIPSI AES-256-GCM (base64 nonce||ciphertext, pola
--       totp.EncryptSecret) dengan kunci WA_LINK_ENC_KEY — worker
--       mendekripsinya saat menyusun pesan. Kebocoran DB saja tidak
--       menghasilkan tautan yang bisa dipakai (perlu kunci server).
--   Kedaluwarsa token: <= masa aktif undangan (invitations.expires_at),
--   dibatasi maksimum 90 hari. Pencabutan: owner me-reissue token utama
--   tamu -> semua token tautan tamu itu dicabut (revoked_at), dan baris
--   terhapus berantai bila tamu/undangan dihapus (ON DELETE CASCADE).

-- sqlc-schema:begin
ALTER TABLE wa_blast_recipients ADD COLUMN IF NOT EXISTS link_token_enc text;

CREATE TABLE guest_link_tokens (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    guest_id      uuid NOT NULL REFERENCES guests (id) ON DELETE CASCADE,
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    blast_id      uuid REFERENCES wa_blasts (id) ON DELETE CASCADE,
    purpose       text NOT NULL DEFAULT 'blast' CHECK (purpose IN ('blast')),
    token_hash    text NOT NULL UNIQUE, -- SHA-256 hex; token mentah tidak pernah disimpan di tabel ini
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX guest_link_tokens_guest_idx ON guest_link_tokens (guest_id, created_at DESC);
CREATE INDEX guest_link_tokens_inv_idx ON guest_link_tokens (invitation_id, created_at DESC);
-- sqlc-schema:end

-- ---------- Kepemilikan + grants ----------
ALTER TABLE guest_link_tokens OWNER TO saas_migrate;
-- Jalur API (tenant): buat token saat blast dibuat + cabut saat reissue.
GRANT SELECT, INSERT, UPDATE ON guest_link_tokens TO saas_api;
-- Jalur publik/worker: resolusi token -> tamu saja (baca).
GRANT SELECT ON guest_link_tokens TO saas_worker;

-- ---------- RLS ----------
ALTER TABLE guest_link_tokens ENABLE ROW LEVEL SECURITY;

-- Owner hanya melihat/membuat/mencabut token untuk undangannya sendiri
-- (pola gift_registry_items_owner 00014).
CREATE POLICY guest_link_tokens_owner ON guest_link_tokens
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

-- Penyaji publik berjalan TANPA konteks tenant (pool saas_worker):
-- resolusi hash -> tamu untuk undangan published (status disaring di
-- lapisan layanan, pola gift_registry_items_system_read 00014).
CREATE POLICY guest_link_tokens_system_read ON guest_link_tokens
    FOR SELECT TO saas_worker USING (true);

-- +goose Down
DROP POLICY IF EXISTS guest_link_tokens_system_read ON guest_link_tokens;
DROP POLICY IF EXISTS guest_link_tokens_owner ON guest_link_tokens;
ALTER TABLE guest_link_tokens DISABLE ROW LEVEL SECURITY;
REVOKE ALL ON guest_link_tokens FROM saas_api, saas_worker;
DROP TABLE IF EXISTS guest_link_tokens;
ALTER TABLE wa_blast_recipients DROP COLUMN IF EXISTS link_token_enc;
