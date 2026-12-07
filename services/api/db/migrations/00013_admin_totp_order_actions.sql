-- +goose Up
-- Migrasi 00013 — Panel Admin minimal + 2FA TOTP (sprint Admin, PRD-v2 §5.2,
-- security-review-v2 syarat v1 #6, backlog B-1 + four-eyes refund/aktivasi manual):
--   * sessions.twofa_at — kapan 2FA diselesaikan untuk sesi ini (NULL =
--     sesi password-only; admin/support tidak boleh memakai route admin
--     sebelum kolom ini terisi).
--   * users.totp_verified_at — kapan TOTP diaktifkan (NULL = belum aktif;
--     totp_secret terenkripsi AES-256-GCM, kunci dari env ADMIN_TOTP_KEY —
--     TIDAK PERNAH plaintext di DB).
--   * admin_recovery_codes — kode pemulihan sekali pakai ter-hash (SHA-256).
--   * admin_order_actions — pengajuan refund / aktivasi manual dengan
--     four-eyes: pengaju != penyetuju, eksekusi dalam transaksi yang sama.
--   * GRANT SELECT audit_logs ke saas_worker — daftar audit admin dibaca
--     lewat pool sistem (peran worker); saas_api tetap tanpa SELECT
--     (append-only, QA-06). Rantai hash tetap menjadi bukti anti-utak-atik.

-- sqlc-schema:begin
ALTER TABLE sessions ADD COLUMN twofa_at timestamptz;
ALTER TABLE users ADD COLUMN totp_verified_at timestamptz;

-- Kode pemulihan TOTP sekali pakai: hanya hash SHA-256 yang disimpan
-- (pola token sesi); kode mentah hanya tampil sekali saat dibuat.
CREATE TABLE admin_recovery_codes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  text NOT NULL UNIQUE,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_recovery_codes_user_idx ON admin_recovery_codes (user_id, used_at);

-- Aksi admin atas order yang butuh empat mata (refund / aktivasi manual).
-- status: pending -> executed (disetujui + dieksekusi atomik) atau rejected.
-- approved_by wajib berbeda dari requested_by (ditegakkan di lapisan layanan,
-- bukan CHECK — CHECK tidak bisa membandingkan dua kolom antar-baris user
-- dengan semantik "berbeda" yang butuh konteks sesi; lihat service admin).
CREATE TABLE admin_order_actions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind           text NOT NULL CHECK (kind IN ('refund', 'manual_activate')),
    order_id       uuid NOT NULL REFERENCES orders (id),
    requested_by   uuid NOT NULL REFERENCES users (id),
    reason         text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    status         text NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'executed', 'rejected')),
    approved_by    uuid REFERENCES users (id),
    decided_at     timestamptz,
    execution_note text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_order_actions_status_idx ON admin_order_actions (status, created_at DESC);
CREATE INDEX admin_order_actions_order_idx ON admin_order_actions (order_id, created_at DESC);
-- Paling banyak SATU pengajuan pending per order + jenis — pengajuan ganda
-- (dua admin mengajukan refund yang sama) ditolak di level DB.
CREATE UNIQUE INDEX admin_order_actions_pending_one_uidx
ON admin_order_actions (order_id, kind) WHERE status = 'pending';
-- sqlc-schema:end

-- ---------- Grants ----------
-- TOTP & kode pemulihan: jalur auth memakai pool API (saas_api).
GRANT SELECT, INSERT, UPDATE, DELETE ON admin_recovery_codes TO saas_api;
-- Aksi order admin: jalur admin memakai pool sistem (saas_worker).
GRANT SELECT, INSERT, UPDATE ON admin_order_actions TO saas_worker;
-- Daftar audit admin: dibaca lewat pool sistem saja (QA-06 dipertahankan
-- untuk saas_api — runtime customer tetap tidak bisa membaca audit_logs).
GRANT SELECT ON audit_logs TO saas_worker;
-- Buka suspensi WA (ClearUserWASuspended) menyentuh updated_at juga —
-- 00012 hanya memberi UPDATE (wa_suspended_at) ke worker, jadi kolom
-- updated_at ditambahkan di sini (tanpa ini: 42501).
GRANT UPDATE (wa_suspended_at, updated_at) ON users TO saas_worker;

-- +goose Down
REVOKE UPDATE (wa_suspended_at, updated_at) ON users FROM saas_worker;
REVOKE SELECT ON audit_logs FROM saas_worker;
REVOKE SELECT, INSERT, UPDATE ON admin_order_actions FROM saas_worker;
REVOKE SELECT, INSERT, UPDATE, DELETE ON admin_recovery_codes FROM saas_api;
DROP TABLE IF EXISTS admin_order_actions;
DROP TABLE IF EXISTS admin_recovery_codes;
ALTER TABLE users DROP COLUMN IF EXISTS totp_verified_at;
ALTER TABLE sessions DROP COLUMN IF EXISTS twofa_at;
