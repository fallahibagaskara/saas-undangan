-- +goose Up
-- Migrasi 00004 — tindak lanjut QA fondasi (Nadia, qa-foundation-report.md):
--   QA-02: tabel token akun (verifikasi email & reset password) + penghitung
--          gagal login per akun (rate-limit per akun, PRD-v2 §5.2).
--   QA-03: tabel kepala rantai hash audit_logs (penulisan audit butuh membaca
--          hash terakhir TANPA hak SELECT ke audit_logs — append-only utuh).
--   QA-04: payments & webhook_events DIMASUKKAN ke cakupan RLS (keputusan &
--          alasan di bawah dan di docs/backlog.md + README).
-- Blok DDL murni untuk sqlc ditandai -- sqlc-schema:begin/end (lihat
-- scripts/extract-schema.sh).

-- sqlc-schema:begin
-- Token akun sekali pakai: verifikasi email (24 jam) & reset password (1 jam).
-- Token mentah TIDAK pernah disimpan — hanya SHA-256 hex (pola sesi).
CREATE TABLE account_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('email_verify', 'password_reset')),
    token_hash  text NOT NULL UNIQUE, -- SHA-256 hex dari token 256-bit
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_tokens_user_idx ON account_tokens (user_id, purpose, created_at DESC);

-- Penghitung kegagalan login PER AKUN (kunci: email ternormalisasi, berlaku
-- juga untuk email yang tidak terdaftar agar perilaku kunci tidak membocorkan
-- keberadaan akun). Melengkapi rate-limit per IP di middleware (PRD-v2 §5.2).
CREATE TABLE login_counters (
    email_lower  text PRIMARY KEY, -- lower(email) persis seperti dikirim klien
    failed_total int NOT NULL DEFAULT 0, -- kegagalan berurutan; sukses mereset
    locked_until timestamptz,
    last_failed_at timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Kepala rantai hash audit: satu baris (id=1). Penulis audit membaca baris ini
-- FOR UPDATE di dalam transaksi yang sama dengan INSERT audit_logs, sehingga
-- rantai tidak bercabang walau ada penulis bersamaan — tanpa perlu SELECT ke
-- audit_logs (yang memang tidak diberikan ke peran runtime, QA-06).
CREATE TABLE audit_chain_head (
    id              int PRIMARY KEY CHECK (id = 1),
    last_entry_hash text NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now()
);
-- sqlc-schema:end

INSERT INTO audit_chain_head (id, last_entry_hash) VALUES (1, 'GENESIS');

-- ---------- Grants untuk tabel baru ----------
GRANT SELECT, INSERT, UPDATE ON account_tokens TO saas_api;
GRANT SELECT, INSERT, UPDATE ON login_counters TO saas_api;
GRANT SELECT, UPDATE ON audit_chain_head TO saas_api, saas_worker;

-- ---------- QA-04: RLS untuk payments & webhook_events ----------
-- Keputusan: KEDUA tabel dimasukkan ke RLS dengan policy yang sadar peran.
--
-- payments: baris hanya bermakna lewat orders (payments.order_id -> orders).
--   - saas_api (jalur user): policy turunan lewat orders persis pola
--     invitation_data — API hanya melihat pembayaran milik user pada konteks
--     app.user_id; tanpa konteks = 0 baris.
--   - saas_worker (callback/rekonsiliasi Duitku): memproses pembayaran lintas
--     tenant TANPA sesi user, jadi diberi policy sistem khusus peran worker.
--     Worker tetap tidak punya akses ke kredensial apa pun (grant kolom users
--     di 00003 tidak berubah).
-- webhook_events: ledger idempotensi gateway; isinya payload callback.
--   - saas_api: hanya boleh INSERT (endpoint callback mencatat event mentah),
--     TANPA policy SELECT/UPDATE/DELETE -> tidak bisa membaca ledger sama
--     sekali dari jalur API.
--   - saas_worker: policy sistem penuh (membaca & menandai processed_at saat
--     memproses/rekonsiliasi).
-- Policy diikat ke peran (TO <role>) supaya konteks aplikasi tidak bisa
-- "mengaku" sebagai sistem: setting app.* apa pun tidak membuka policy worker
-- untuk peran api.

ALTER TABLE payments ENABLE ROW LEVEL SECURITY;

CREATE POLICY payments_owner_api ON payments TO saas_api
    USING (EXISTS (SELECT 1 FROM orders o
                   WHERE o.id = order_id
                     AND o.user_id = nullif(current_setting('app.user_id', true), '')::uuid))
    WITH CHECK (EXISTS (SELECT 1 FROM orders o
                   WHERE o.id = order_id
                     AND o.user_id = nullif(current_setting('app.user_id', true), '')::uuid));

CREATE POLICY payments_system_worker ON payments TO saas_worker
    USING (true) WITH CHECK (true);

ALTER TABLE webhook_events ENABLE ROW LEVEL SECURITY;

CREATE POLICY webhook_insert_api ON webhook_events
    FOR INSERT TO saas_api WITH CHECK (true);

CREATE POLICY webhook_system_worker ON webhook_events TO saas_worker
    USING (true) WITH CHECK (true);

-- Worker perlu menandai event selesai diproses; API kehilangan UPDATE/DELETE
-- ledger (RLS saja sudah menolak, grant dipersempit agar niatnya eksplisit).
GRANT UPDATE ON webhook_events TO saas_worker;
REVOKE UPDATE, DELETE ON webhook_events FROM saas_api;

-- +goose Down
REVOKE ALL ON account_tokens FROM saas_api;
REVOKE ALL ON login_counters FROM saas_api;
REVOKE ALL ON audit_chain_head FROM saas_api, saas_worker;
DROP POLICY IF EXISTS webhook_system_worker ON webhook_events;
DROP POLICY IF EXISTS webhook_insert_api ON webhook_events;
DROP POLICY IF EXISTS payments_system_worker ON payments;
DROP POLICY IF EXISTS payments_owner_api ON payments;
ALTER TABLE webhook_events DISABLE ROW LEVEL SECURITY;
ALTER TABLE payments DISABLE ROW LEVEL SECURITY;
GRANT UPDATE, DELETE ON webhook_events TO saas_api;
REVOKE UPDATE ON webhook_events FROM saas_worker;
DROP TABLE IF EXISTS audit_chain_head;
DROP TABLE IF EXISTS login_counters;
DROP TABLE IF EXISTS account_tokens;
