-- +goose Up
-- Migrasi 00012 — WA Blast + QR check-in (PRD-v2 §5.7–§5.8, sprint WA/QR).
--   Tabel fondasi wa_blasts / wa_blast_recipients SUDAH ADA sejak 00002
--   (beserta policy tenant 00003); migrasi ini MELENGKAPI kolom yang
--   dibutuhkan sprint ini, bukan membuat tabel baru:
--     wa_blasts: kategori + bahasa template, total & skipped_count,
--       completed_at (status & quota_reserved & sent/failed_count sudah ada).
--     wa_blast_recipients: attempts (status queued/sent/delivered/failed/
--       opted_out sudah ada; 'skipped' tidak dipakai — tamu tanpa nomor /
--       opt-out TIDAK dimasukkan sebagai recipient, dihitung skipped_count
--       di blast; kuota hanya dihitung dari recipient yang dibuat).
--   Baru: wa_opt_outs (STOP global per nomor), users.wa_suspended_at
--   (suspensi otomatis tenant bila tingkat gagal melewati ambang),
--   guests.qr_token_hash (token QR terpisah dari token undangan).
--   Check-in memakai kolom guests.checked_in_at yang sudah ada (00002).
--   Worker (saas_worker) butuh policy USING (true) di wa_blasts /
--   wa_blast_recipients untuk pengiriman job River (grant DML sudah ada
--   di 00003); users sengaja tanpa RLS (00003 §71) sehingga suspensi
--   cukup grant UPDATE kolom.

-- sqlc-schema:begin
ALTER TABLE wa_blasts
  ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT 'invitation'
    CHECK (category IN ('invitation', 'rsvp_reminder', 'event_reminder', 'qr_code')),
  ADD COLUMN IF NOT EXISTS language text NOT NULL DEFAULT 'id'
    CHECK (language IN ('id', 'en')),
  ADD COLUMN IF NOT EXISTS total int NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS skipped_count int NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS completed_at timestamptz;

ALTER TABLE wa_blast_recipients
  ADD COLUMN IF NOT EXISTS attempts int NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS wa_opt_outs (
    phone_e164 text PRIMARY KEY,
    reason     text NOT NULL DEFAULT 'stop',
    created_at timestamptz NOT NULL DEFAULT now()
);
-- sqlc-schema:end
ALTER TABLE wa_opt_outs OWNER TO saas_migrate;
ALTER TABLE wa_opt_outs ENABLE ROW LEVEL SECURITY;
-- UPDATE ikut diberikan: INSERT ... ON CONFLICT DO UPDATE (upsert idempoten
-- opt-out) membutuhkan hak UPDATE di Postgres, bukan hanya INSERT.
GRANT SELECT, INSERT, UPDATE ON wa_opt_outs TO saas_api, saas_worker;
-- Opt-out bersifat global per nomor (tidak terikat tenant): jalur API boleh
-- membaca/mencatatnya, jalur worker membacanya sebelum kirim. Nomor telepon
-- saja yang tersimpan — tanpa nama atau isi pesan.
CREATE POLICY wa_opt_outs_api ON wa_opt_outs TO saas_api
    USING (true) WITH CHECK (true);
CREATE POLICY wa_opt_outs_system_worker ON wa_opt_outs TO saas_worker
    USING (true) WITH CHECK (true);

-- sqlc-schema:begin
ALTER TABLE users ADD COLUMN IF NOT EXISTS wa_suspended_at timestamptz;

ALTER TABLE guests ADD COLUMN IF NOT EXISTS qr_token_hash text;
CREATE UNIQUE INDEX IF NOT EXISTS guests_qr_token_uidx
    ON guests (qr_token_hash) WHERE qr_token_hash IS NOT NULL;
-- sqlc-schema:end
-- Worker butuh UPDATE kolom ini (suspensi) DAN SELECT kolom ini (WHERE
-- wa_suspended_at IS NULL di SetUserWASuspended; daftar SELECT worker di
-- 00003 tidak memuat kolom baru ini).
GRANT UPDATE (wa_suspended_at) ON users TO saas_worker;
GRANT SELECT (wa_suspended_at) ON users TO saas_worker;

CREATE POLICY wa_blasts_system_worker ON wa_blasts TO saas_worker
    USING (true) WITH CHECK (true);
CREATE POLICY wa_blast_recipients_system_worker ON wa_blast_recipients TO saas_worker
    USING (true) WITH CHECK (true);

-- Status 'partially_failed' untuk blast yang sebagian terkirim (fondasi
-- 00002 hanya mengenal queued/sending/done/failed/suspended; tanpa status
-- ini blast campuran akan salah tercatat 'done' walau ada yang gagal).
ALTER TABLE wa_blasts DROP CONSTRAINT IF EXISTS wa_blasts_status_check;
ALTER TABLE wa_blasts ADD CONSTRAINT wa_blasts_status_check
    CHECK (status IN ('queued', 'sending', 'done', 'failed', 'suspended', 'partially_failed'));

-- +goose Down
ALTER TABLE wa_blasts DROP CONSTRAINT IF EXISTS wa_blasts_status_check;
ALTER TABLE wa_blasts ADD CONSTRAINT wa_blasts_status_check
    CHECK (status IN ('queued', 'sending', 'done', 'failed', 'suspended'));
DROP POLICY IF EXISTS wa_blast_recipients_system_worker ON wa_blast_recipients;
DROP POLICY IF EXISTS wa_blasts_system_worker ON wa_blasts;
DROP INDEX IF EXISTS guests_qr_token_uidx;
ALTER TABLE guests DROP COLUMN IF EXISTS qr_token_hash;
REVOKE UPDATE (wa_suspended_at) ON users FROM saas_worker;
REVOKE SELECT (wa_suspended_at) ON users FROM saas_worker;
ALTER TABLE users DROP COLUMN IF EXISTS wa_suspended_at;
DROP POLICY IF EXISTS wa_opt_outs_system_worker ON wa_opt_outs;
DROP POLICY IF EXISTS wa_opt_outs_api ON wa_opt_outs;
DROP TABLE IF EXISTS wa_opt_outs;
ALTER TABLE wa_blast_recipients DROP COLUMN IF EXISTS attempts;
ALTER TABLE wa_blasts
  DROP COLUMN IF EXISTS completed_at,
  DROP COLUMN IF EXISTS skipped_count,
  DROP COLUMN IF EXISTS total,
  DROP COLUMN IF EXISTS language,
  DROP COLUMN IF EXISTS category;
