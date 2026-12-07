-- +goose Up
-- Migrasi 00008 — kebijakan RLS sistem untuk fulfillment undangan.
--   Jalur callback Duitku / rekonsiliasi (peran saas_worker, pool sistem)
--   membuat undangan saat order lunas (fulfillment) di dalam transaksi yang
--   sama dengan aktivasi order — lihat internal/invitations.CreateFromOrderTx.
--   Tanpa policy ini, RLS menolak INSERT worker ke tabel undangan (policy
--   owner hanya berlaku untuk saas_api + konteks app.user_id).
--   Pola yang sama dengan orders_system_worker (00005): policy USING (true)
--   khusus untuk peran worker; grant kolom sudah ada di 00003 (worker boleh
--   SELECT/INSERT/UPDATE invitations, invitation_data, invitation_sections).
--   Worker TIDAK diberi policy ke invitation_versions (publish ditulis proses
--   API), guests/rsvps/wishes (jalur publik memakai pool API + konteks
--   tenant / jalur sistem terpisah bila dibutuhkan nanti).

CREATE POLICY invitations_system_worker ON invitations TO saas_worker
    USING (true) WITH CHECK (true);

CREATE POLICY invitation_data_system_worker ON invitation_data TO saas_worker
    USING (true) WITH CHECK (true);

CREATE POLICY invitation_sections_system_worker ON invitation_sections TO saas_worker
    USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS invitation_sections_system_worker ON invitation_sections;
DROP POLICY IF EXISTS invitation_data_system_worker ON invitation_data;
DROP POLICY IF EXISTS invitations_system_worker ON invitations;
