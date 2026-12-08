-- +goose Up
-- Migrasi 00017 — Split Invitation: varian segmen undangan (fondasi).
--   Satu undangan dapat memiliki beberapa VARIAN (mis. "keluarga" dan
--   "teman") dengan susunan section berbeda, memakai model blok yang sama.
--   Keputusan desain:
--     * invitation_sections (basis) TIDAK diubah — varian menyimpan
--       salinan section PENUH miliknya sendiri di
--       invitation_variant_sections (struktur cermin invitation_sections),
--       diinisialisasi dengan menyalin section basis saat varian dibuat.
--       Mengedit varian tidak pernah mengubah basis, dan sebaliknya.
--     * Tamu ditetapkan ke satu varian lewat guests.variant_id
--       (ON DELETE SET NULL: menghapus varian mengembalikan tamu ke basis).
--       Tautan personal tamu (?t=) adalah jalur masuk segmen: penyaji
--       publik menyajikan snapshot varian tamu itu (dirender saat publish
--       ke invitations/{id}/v{versi}-{key}.html); tanpa token / tanpa
--       penetapan varian, yang tayang adalah basis.
--     * Maksimum satu varian default per undangan (partial unique index)
--       — penanda varian utama untuk pemilih di editor; penayangan publik
--       tetap berbasis penetapan per tamu, bukan default.

-- sqlc-schema:begin
CREATE TABLE invitation_variants (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    key           text NOT NULL, -- kunci segmen: ^[a-z0-9-]{2,30}$ (divalidasi aplikasi)
    name          text NOT NULL, -- label tampil, mis. "Keluarga", "Teman Kantor"
    is_default    boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invitation_id, key)
);
CREATE UNIQUE INDEX invitation_variants_one_default_uidx
    ON invitation_variants (invitation_id) WHERE is_default;
CREATE INDEX invitation_variants_inv_idx ON invitation_variants (invitation_id, created_at);

CREATE TABLE invitation_variant_sections (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    variant_id    uuid NOT NULL REFERENCES invitation_variants (id) ON DELETE CASCADE,
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    type          text NOT NULL,
    variant       text NOT NULL DEFAULT 'default',
    position      int NOT NULL,
    is_enabled    boolean NOT NULL DEFAULT true,
    config        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (variant_id, position)
);
CREATE INDEX invitation_variant_sections_var_idx ON invitation_variant_sections (variant_id, position);

ALTER TABLE guests ADD COLUMN IF NOT EXISTS variant_id uuid REFERENCES invitation_variants (id) ON DELETE SET NULL;
CREATE INDEX guests_variant_idx ON guests (variant_id) WHERE variant_id IS NOT NULL;
-- sqlc-schema:end

-- ---------- Kepemilikan + grants ----------
ALTER TABLE invitation_variants OWNER TO saas_migrate;
ALTER TABLE invitation_variant_sections OWNER TO saas_migrate;
GRANT SELECT, INSERT, UPDATE, DELETE ON invitation_variants TO saas_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON invitation_variant_sections TO saas_api;
-- Penyaji publik (pool worker) hanya membaca varian untuk menentukan
-- snapshot mana yang disajikan ke tamu bertoken.
GRANT SELECT ON invitation_variants TO saas_worker;

-- ---------- RLS ----------
ALTER TABLE invitation_variants ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_variant_sections ENABLE ROW LEVEL SECURITY;

CREATE POLICY invitation_variants_owner ON invitation_variants
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY invitation_variant_sections_owner ON invitation_variant_sections
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY invitation_variants_system_read ON invitation_variants
    FOR SELECT TO saas_worker USING (true);

-- +goose Down
DROP POLICY IF EXISTS invitation_variants_system_read ON invitation_variants;
DROP POLICY IF EXISTS invitation_variant_sections_owner ON invitation_variant_sections;
DROP POLICY IF EXISTS invitation_variants_owner ON invitation_variants;
ALTER TABLE invitation_variant_sections DISABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_variants DISABLE ROW LEVEL SECURITY;
REVOKE ALL ON invitation_variants, invitation_variant_sections FROM saas_api, saas_worker;
DROP INDEX IF EXISTS guests_variant_idx;
ALTER TABLE guests DROP COLUMN IF EXISTS variant_id;
DROP TABLE IF EXISTS invitation_variant_sections;
DROP TABLE IF EXISTS invitation_variants;
