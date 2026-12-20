-- +goose Up
-- Migrasi 00023 — PIN usher untuk QR check-in (backlog gelombang 2).
--   Sebelumnya check-in hanya bisa lewat sesi owner; penerima tamu
--   (usher/panitia) terpaksa memakai perangkat/sesi owner. Sekarang owner
--   bisa membuat PIN acara per undangan; usher masuk dengan slug + PIN
--   dan mendapat sesi terbatas yang HANYA bisa check-in + melihat
--   kehadiran undangan itu (lihat internal/invitations/usher.go).
--   * usher_pins — satu PIN aktif per undangan. PIN mentah TIDAK PERNAH
--     disimpan: hanya hash argon2id (pola password). failed_attempts +
--     locked_until adalah lockout anti-brute-force di DB (akurat lintas
--     proses/IP, melengkapi limiter IP di lapisan HTTP).
--   * usher_sessions — sesi usher opaque: token acak 256-bit di klien,
--     SHA-256-nya di DB (pola sessions/account_tokens). Mengganti atau
--     menonaktifkan PIN menghapus semua baris sesi undangan itu, jadi
--     pencabutan berlaku seketika.
--   RLS mengikuti pola tabel tenant (00003/00014): owner lewat
--   invitations.owner_id (pool saas_api + konteks app.user_id); jalur
--   usher tanpa sesi owner memakai pool saas_worker dengan policy sistem
--   sempit per operasi. Tabel guests TIDAK diberi policy worker baru:
--   check-in usher tetap dieksekusi dalam konteks tenant owner setelah
--   sesi usher tervalidasi di lapisan layanan.

-- sqlc-schema:begin
CREATE TABLE usher_pins (
    invitation_id   uuid PRIMARY KEY REFERENCES invitations (id) ON DELETE CASCADE,
    pin_hash        text NOT NULL, -- argon2id PHC; PIN mentah tidak pernah disimpan
    version         int NOT NULL DEFAULT 1, -- naik tiap PIN diganti; sesi lama gugur
    failed_attempts int NOT NULL DEFAULT 0,
    locked_until    timestamptz, -- NULL = tidak terkunci
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE usher_sessions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    invitation_id uuid NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    token_hash    text NOT NULL UNIQUE, -- SHA-256 hex token opaque; token mentah tidak disimpan
    pin_version   int NOT NULL, -- harus sama dengan usher_pins.version agar sesi sah
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usher_sessions_invitation_idx ON usher_sessions (invitation_id);
CREATE INDEX usher_sessions_expires_idx ON usher_sessions (expires_at);
-- sqlc-schema:end

-- ---------- Kepemilikan + grants ----------
ALTER TABLE usher_pins OWNER TO saas_migrate;
ALTER TABLE usher_sessions OWNER TO saas_migrate;
-- Owner (pool api): kelola PIN + cabut sesi saat PIN diganti/dinonaktifkan.
-- Tanpa INSERT usher_sessions: sesi hanya diterbitkan jalur login usher.
GRANT SELECT, INSERT, UPDATE, DELETE ON usher_pins TO saas_api;
GRANT SELECT, DELETE ON usher_sessions TO saas_api;
-- Jalur usher (pool worker, tanpa konteks tenant): baca PIN + catat
-- kegagalan/lockout, terbitkan/baca/cabut sesi. Tanpa INSERT/DELETE PIN:
-- PIN hanya dibuat/dihapus owner.
GRANT SELECT, UPDATE ON usher_pins TO saas_worker;
GRANT SELECT, INSERT, DELETE ON usher_sessions TO saas_worker;

-- ---------- RLS ----------
ALTER TABLE usher_pins ENABLE ROW LEVEL SECURITY;
ALTER TABLE usher_sessions ENABLE ROW LEVEL SECURITY;

CREATE POLICY usher_pins_owner ON usher_pins
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY usher_sessions_owner ON usher_sessions
    USING (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM invitations i
                   WHERE i.id = invitation_id
                     AND i.owner_id = nullif(current_setting('app.user_id', true), '')::uuid));

-- Login usher terjadi sebelum identitas apa pun diketahui (slug + PIN):
-- resolusi PIN/sesi harus bisa membaca lintas tenant, penyaringan
-- (slug cocok, PIN cocok, sesi belum kedaluwarsa, undangan sama) adalah
-- tanggung jawab lapisan layanan — pola yang sama dengan policy sistem
-- penyaji publik (00011) dan gift registry (00014).
CREATE POLICY usher_pins_system_read ON usher_pins
    FOR SELECT TO saas_worker USING (true);
CREATE POLICY usher_pins_system_lockout ON usher_pins
    FOR UPDATE TO saas_worker USING (true) WITH CHECK (true);
CREATE POLICY usher_sessions_system_rw ON usher_sessions
    TO saas_worker USING (true) WITH CHECK (true);

-- +goose Down
DROP POLICY IF EXISTS usher_sessions_system_rw ON usher_sessions;
DROP POLICY IF EXISTS usher_pins_system_lockout ON usher_pins;
DROP POLICY IF EXISTS usher_pins_system_read ON usher_pins;
DROP POLICY IF EXISTS usher_sessions_owner ON usher_sessions;
DROP POLICY IF EXISTS usher_pins_owner ON usher_pins;
DROP TABLE IF EXISTS usher_sessions;
DROP TABLE IF EXISTS usher_pins;
