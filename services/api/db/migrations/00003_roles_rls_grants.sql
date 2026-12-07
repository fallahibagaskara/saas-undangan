-- +goose Up
-- Tiga peran DB terpisah (syarat Rizky security-review-v2 §1.3):
--   saas_migrate : pemilik skema; hanya dipakai mode `migrate`. Tidak ada di env runtime.
--   saas_api     : proses API. BUKAN pemilik tabel, tidak BYPASSRLS -> RLS berlaku penuh.
--   saas_worker  : proses worker. Juga terikat RLS; akses kredensial (password_hash,
--                  token sesi, kode OTP) TIDAK diberikan sama sekali.
-- Password peran diatur di luar migrasi (infra/db/init untuk dev; secret manager di prod).
-- Blok DO idempoten: peran yang sudah dibuat init-script dilewati.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saas_api') THEN
        CREATE ROLE saas_api LOGIN;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saas_worker') THEN
        CREATE ROLE saas_worker LOGIN;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'saas_migrate') THEN
        CREATE ROLE saas_migrate LOGIN;
    END IF;
END
$$;
-- +goose StatementEnd

-- Kepemilikan skema diserahkan ke saas_migrate bila migrasi dijalankan superuser (dev/CI).
-- Di produksi migrasi memang dijalankan sebagai saas_migrate sehingga blok ini no-op semantik.
-- (ALTER TABLE ... OWNER TO hanya menerima satu tabel per perintah — maka loop.)
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['users', 'sessions', 'otp_codes', 'otp_phone_counters',
        'packages', 'orders', 'payments', 'webhook_events', 'themes', 'templates',
        'invitations', 'invitation_data', 'invitation_sections', 'invitation_versions',
        'guests', 'rsvps', 'wishes', 'gifts', 'media_assets', 'domains', 'wa_blasts',
        'wa_blast_recipients', 'audit_logs']
    LOOP
        EXECUTE format('ALTER TABLE %I OWNER TO saas_migrate', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- ---------- Grants: saas_api ----------
GRANT SELECT, INSERT, UPDATE, DELETE ON
    users, sessions, otp_codes, otp_phone_counters, orders, payments, webhook_events,
    invitations, invitation_data, invitation_sections, invitation_versions, guests,
    rsvps, wishes, gifts, media_assets, domains, wa_blasts, wa_blast_recipients
    TO saas_api;
GRANT SELECT ON packages, themes, templates TO saas_api;
GRANT INSERT ON audit_logs TO saas_api; -- append-only: tanpa SELECT/UPDATE/DELETE
GRANT USAGE, SELECT ON SEQUENCE audit_logs_id_seq TO saas_api;

-- ---------- Grants: saas_worker ----------
-- Tanpa akses ke sessions & otp_codes; users hanya kolom non-kredensial.
GRANT SELECT (id, email, phone_e164, display_name, role, status, created_at)
    ON users TO saas_worker;
GRANT SELECT, INSERT, UPDATE ON
    orders, payments, invitations, invitation_data, invitation_sections,
    invitation_versions, guests, rsvps, wishes, gifts, media_assets, domains,
    wa_blasts, wa_blast_recipients TO saas_worker;
GRANT SELECT ON packages, themes, templates, webhook_events TO saas_worker;
GRANT INSERT ON webhook_events TO saas_worker; -- rekonsiliasi mencatat event yang ditemukan
GRANT INSERT ON audit_logs TO saas_worker;
GRANT USAGE, SELECT ON SEQUENCE audit_logs_id_seq TO saas_worker;

-- ---------- RLS: lapis kedua isolasi tenant ----------
-- Konteks tenant dipasang aplikasi per transaksi: SET LOCAL app.user_id = '<uuid user>'.
-- nullif(...,'')::uuid -> NULL bila konteks kosong -> semua perbandingan false -> DENY.
-- Tabel pra-auth (users, sessions, otp_codes, otp_phone_counters) SENGAJA tanpa RLS:
-- lookup login/sesi terjadi sebelum identitas diketahui; perlindungannya adalah jalur kode.
-- packages/themes/templates adalah katalog publik internal (read-only untuk api).

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_data ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_sections ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE guests ENABLE ROW LEVEL SECURITY;
ALTER TABLE rsvps ENABLE ROW LEVEL SECURITY;
ALTER TABLE wishes ENABLE ROW LEVEL SECURITY;
ALTER TABLE gifts ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE wa_blasts ENABLE ROW LEVEL SECURITY;
ALTER TABLE wa_blast_recipients ENABLE ROW LEVEL SECURITY;

CREATE POLICY orders_owner ON orders
    USING (user_id = nullif(current_setting('app.user_id', true), '')::uuid)
    WITH CHECK (user_id = nullif(current_setting('app.user_id', true), '')::uuid);

CREATE POLICY invitations_owner ON invitations
    USING (owner_id = nullif(current_setting('app.user_id', true), '')::uuid)
    WITH CHECK (owner_id = nullif(current_setting('app.user_id', true), '')::uuid);

CREATE POLICY invitation_data_owner ON invitation_data
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY invitation_sections_owner ON invitation_sections
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY invitation_versions_owner ON invitation_versions
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY guests_owner ON guests
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY rsvps_owner ON rsvps
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY wishes_owner ON wishes
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY gifts_owner ON gifts
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY media_assets_owner ON media_assets
    USING (owner_id = nullif(current_setting('app.user_id', true), '')::uuid)
    WITH CHECK (owner_id = nullif(current_setting('app.user_id', true), '')::uuid);

CREATE POLICY domains_owner ON domains
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY wa_blasts_owner ON wa_blasts
    USING (owner_id = nullif(current_setting('app.user_id', true), '')::uuid)
    WITH CHECK (owner_id = nullif(current_setting('app.user_id', true), '')::uuid);

CREATE POLICY wa_blast_recipients_owner ON wa_blast_recipients
    USING (EXISTS (SELECT 1 FROM wa_blasts b
                   WHERE b.id = blast_id
                     AND b.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM wa_blasts b
                   WHERE b.id = blast_id
                     AND b.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

-- audit_logs: tidak ada peran runtime yang boleh membaca/mengubah dari jalur ini.
REVOKE ALL ON audit_logs FROM PUBLIC;

-- +goose Down
DROP POLICY IF EXISTS wa_blast_recipients_owner ON wa_blast_recipients;
DROP POLICY IF EXISTS wa_blasts_owner ON wa_blasts;
DROP POLICY IF EXISTS domains_owner ON domains;
DROP POLICY IF EXISTS media_assets_owner ON media_assets;
DROP POLICY IF EXISTS gifts_owner ON gifts;
DROP POLICY IF EXISTS wishes_owner ON wishes;
DROP POLICY IF EXISTS rsvps_owner ON rsvps;
DROP POLICY IF EXISTS guests_owner ON guests;
DROP POLICY IF EXISTS invitation_versions_owner ON invitation_versions;
DROP POLICY IF EXISTS invitation_sections_owner ON invitation_sections;
DROP POLICY IF EXISTS invitation_data_owner ON invitation_data;
DROP POLICY IF EXISTS invitations_owner ON invitations;
DROP POLICY IF EXISTS orders_owner ON orders;
ALTER TABLE orders DISABLE ROW LEVEL SECURITY;
ALTER TABLE invitations DISABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_data DISABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_sections DISABLE ROW LEVEL SECURITY;
ALTER TABLE invitation_versions DISABLE ROW LEVEL SECURITY;
ALTER TABLE guests DISABLE ROW LEVEL SECURITY;
ALTER TABLE rsvps DISABLE ROW LEVEL SECURITY;
ALTER TABLE wishes DISABLE ROW LEVEL SECURITY;
ALTER TABLE gifts DISABLE ROW LEVEL SECURITY;
ALTER TABLE media_assets DISABLE ROW LEVEL SECURITY;
ALTER TABLE domains DISABLE ROW LEVEL SECURITY;
ALTER TABLE wa_blasts DISABLE ROW LEVEL SECURITY;
ALTER TABLE wa_blast_recipients DISABLE ROW LEVEL SECURITY;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM saas_api, saas_worker;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM saas_api, saas_worker;
-- Peran DB tidak di-drop oleh migrasi down (milik DBA).
