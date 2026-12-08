-- +goose Up
-- Migrasi 00014 — Gift Registry (daftar keinginan hadiah) + klaim tamu.
--   * gift_registry_items — barang yang diinginkan mempelai per undangan:
--     nama, harga perkiraan (bigint rupiah, NULL = tidak ditampilkan),
--     tautan toko opsional, catatan. Klaim tamu dicatat sebagai kolom
--     (claim_name + claimed_at): satu barang hanya bisa diklaim SATU tamu
--     (klaim atomik bersyarat claimed_at IS NULL di lapisan query).
--   * Privasi: claim_name adalah data pribadi tamu — TIDAK PERNAH keluar
--     di endpoint publik (publik hanya melihat status claimed boolean);
--     hanya owner yang melihat siapa yang mengklaim.
--   * RLS mengikuti pola tabel tenant lain (00003): owner lewat
--     invitations.owner_id; jalur publik memakai pool saas_worker dengan
--     policy sistem sempit (SELECT + UPDATE klaim saja, pola 00011).

-- sqlc-schema:begin
CREATE TABLE gift_registry_items (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id   uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    name            text NOT NULL,
    estimated_price bigint, -- rupiah; NULL = harga tidak ditampilkan
    store_url       text NOT NULL DEFAULT '',
    note            text NOT NULL DEFAULT '',
    position        int NOT NULL DEFAULT 0,
    claim_name      text, -- nama tamu pengklaim; NULL = belum diklaim. HANYA untuk owner.
    claimed_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gift_registry_items_inv_idx ON gift_registry_items (invitation_id, position, created_at);
-- sqlc-schema:end

-- ---------- Kepemilikan + grants ----------
ALTER TABLE gift_registry_items OWNER TO saas_migrate;
GRANT SELECT, INSERT, UPDATE, DELETE ON gift_registry_items TO saas_api;
-- Jalur publik (pool worker): baca daftar + tulis klaim. Tanpa INSERT/DELETE.
GRANT SELECT, UPDATE ON gift_registry_items TO saas_worker;

-- ---------- RLS ----------
ALTER TABLE gift_registry_items ENABLE ROW LEVEL SECURITY;

CREATE POLICY gift_registry_items_owner ON gift_registry_items
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

-- Penyaji publik berjalan TANPA konteks tenant: baca daftar registry
-- undangan published (penyaringan status dilakukan lapisan layanan) dan
-- atomik mengklaim item yang belum diklaim.
CREATE POLICY gift_registry_items_system_read ON gift_registry_items
    FOR SELECT TO saas_worker USING (true);

CREATE POLICY gift_registry_items_system_claim ON gift_registry_items
    FOR UPDATE TO saas_worker USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS gift_registry_items_system_claim ON gift_registry_items;
DROP POLICY IF EXISTS gift_registry_items_system_read ON gift_registry_items;
DROP POLICY IF EXISTS gift_registry_items_owner ON gift_registry_items;
ALTER TABLE gift_registry_items DISABLE ROW LEVEL SECURITY;
REVOKE ALL ON gift_registry_items FROM saas_api, saas_worker;
DROP TABLE IF EXISTS gift_registry_items;
