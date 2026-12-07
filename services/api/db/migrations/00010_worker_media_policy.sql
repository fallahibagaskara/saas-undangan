-- +goose Up
-- Migrasi 00010 — kebijakan RLS sistem untuk penyapu media.
--   Job media_sweep (River, pool saas_worker) membaca reservasi kedaluwarsa
--   dan menandainya orphaned. Tanpa policy ini RLS menolak SELECT/UPDATE
--   worker ke media_assets (policy owner hanya untuk saas_api + konteks
--   app.user_id). Pola sama dengan orders_system_worker (00005) dan
--   invitations_system_worker (00008).

CREATE POLICY media_assets_system_worker ON media_assets TO saas_worker
    USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS media_assets_system_worker ON media_assets;
