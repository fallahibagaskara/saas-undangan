-- +goose Up
-- Migrasi 00011 — kebijakan RLS sistem untuk penyaji publik undangan.
--   Penyaji publik (/i/:slug, RSVP, ucapan) berjalan di pool saas_worker
--   TANPA konteks tenant (tamu tidak login). Ia butuh akses sempit:
--     invitation_versions : SELECT saja (snapshot versi aktif untuk
--                           dirender/disajikan; versi TIDAK pernah ditulis
--                           jalur publik)
--     guests              : SELECT saja (resolusi token tamu -> nama)
--     rsvps               : SELECT + INSERT + UPDATE (upsert anti-ganda)
--     wishes              : SELECT + INSERT (ucapan masuk Review)
--   Penulisan versions/guests tetap hanya lewat pool api berkonteks tenant.
--   Pola sama dengan invitations_system_worker (00008).

CREATE POLICY invitation_versions_system_read ON invitation_versions
    FOR SELECT TO saas_worker USING (true);

CREATE POLICY guests_system_read ON guests
    FOR SELECT TO saas_worker USING (true);

CREATE POLICY rsvps_system_rw ON rsvps TO saas_worker
    USING (true) WITH CHECK (true);

CREATE POLICY wishes_system_rw ON wishes TO saas_worker
    USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS wishes_system_rw ON wishes;
DROP POLICY IF EXISTS rsvps_system_rw ON rsvps;
DROP POLICY IF EXISTS guests_system_read ON guests;
DROP POLICY IF EXISTS invitation_versions_system_read ON invitation_versions;
