-- +goose Up
-- Migrasi 00005 — sprint Order & Pembayaran Duitku:
--   OBS-01 (Nadia, qa-foundation-spotcheck.md): RLS untuk tabel layanan
--     account_tokens, login_counters, audit_chain_head.
--   Kebijakan sistem untuk saas_worker pada orders (dibutuhkan jalur callback
--     Duitku sinkron + rekonsiliasi River yang memproses order lintas tenant
--     tanpa sesi user).
--   Seed paket SEMENTARA (PRD-v2 §3; angka dapat diubah owner pasca-development
--     tanpa mengubah kode — kuota adalah data limit per paket di server).
--
-- Catatan OBS-01: ketiga tabel layanan ini HANYA diakses jalur service (bukan
-- konteks tenant user), jadi policy-nya USING (true) untuk peran yang memegang
-- grant. Nilai RLS di sini adalah lapis kedua: peran lain — termasuk peran
-- yang keliru diberi grant di masa depan — tetap DITOLAK karena tidak ada
-- policy untuknya. audit_logs sengaja TIDAK diberi RLS (append-only via
-- grant INSERT saja; INSERT tanpa policy akan ditolak RLS, jadi pengecualian
-- ini didokumentasikan eksplisit di sini, bukan dilupakan).

-- ---------- OBS-01: RLS tabel layanan ----------

ALTER TABLE account_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY account_tokens_api ON account_tokens TO saas_api
    USING (true) WITH CHECK (true);

ALTER TABLE login_counters ENABLE ROW LEVEL SECURITY;
CREATE POLICY login_counters_api ON login_counters TO saas_api
    USING (true) WITH CHECK (true);

ALTER TABLE audit_chain_head ENABLE ROW LEVEL SECURITY;
CREATE POLICY audit_chain_head_runtime ON audit_chain_head TO saas_api, saas_worker
    USING (true) WITH CHECK (true);

-- ---------- Kebijakan sistem worker untuk orders ----------
-- Peran saas_api tetap terikat policy orders_owner (butuh app.user_id).
-- Peran saas_worker memproses order lintas tenant tanpa sesi user (callback
-- Duitku + rekonsiliasi); policy ini adalah satu-satunya jalur sistem ke
-- orders, dan grant kolom kredensial worker tetap tidak berubah (00003).

CREATE POLICY orders_system_worker ON orders TO saas_worker
    USING (true) WITH CHECK (true);

-- ---------- Constraint unik fulfillment per order ----------
-- Paling banyak SATU pembayaran berstatus success per order — penegak level
-- DB di samping guard status di query + kunci baris order (Rizky §3,
-- arsitektur v2 §5.4). Dua callback yang berlomba tidak bisa menghasilkan
-- dua fulfillment walau logika aplikasi gagal.
CREATE UNIQUE INDEX payments_success_per_order_uidx ON payments (order_id)
WHERE status = 'success';

-- ---------- Seed paket SEMENTARA (PRD-v2 §3) ----------
-- Bentuk limits (jsonb) — kontrak didokumentasikan di docs/duitku-activation.md
-- dan dipakai server untuk menegakkan kuota:
--   wa_blast_quota (int), gallery_assets (int|null = tanpa batas wajar),
--   gallery_videos (int), e_gift (bool), qr_checkin (bool),
--   dual_language (bool), live_stream_embed (bool), custom_domain (bool),
--   invitations (int), active_months (int|null = selamanya),
--   support_priority (bool).
-- [SELISIH SUMBER — galeri] PRD-v2 §3 menulis galeri Tingkat 2 = 100 aset dan
-- Tingkat 3 = 200 aset; brief sprint ini (dan addendum paritas Raka:
-- Tingkat 3 -> tanpa batas wajar) menetapkan 50 / 50 / tanpa-batas-wajar.
-- Seed ini mengikuti BRIEF SPRINT; PRD perlu diselaraskan Laras/Coordinator.

INSERT INTO packages (code, name, price_idr, strikethrough_price_idr, limits, sort_order)
VALUES
    ('tingkat-1', 'Tingkat 1', 149000, 199000,
     '{"wa_blast_quota":25,"gallery_assets":50,"gallery_videos":0,"e_gift":true,"qr_checkin":false,"dual_language":false,"live_stream_embed":false,"custom_domain":false,"invitations":1,"active_months":12,"support_priority":false}'::jsonb, 1),
    ('tingkat-2', 'Tingkat 2', 299000, 399000,
     '{"wa_blast_quota":100,"gallery_assets":50,"gallery_videos":1,"e_gift":true,"qr_checkin":true,"dual_language":true,"live_stream_embed":true,"custom_domain":false,"invitations":1,"active_months":12,"support_priority":false}'::jsonb, 2),
    ('tingkat-3', 'Tingkat 3', 449000, 599000,
     '{"wa_blast_quota":200,"gallery_assets":null,"gallery_videos":3,"e_gift":true,"qr_checkin":true,"dual_language":true,"live_stream_embed":true,"custom_domain":true,"invitations":2,"active_months":null,"support_priority":true}'::jsonb, 3)
ON CONFLICT (code) DO NOTHING;

-- +goose Down
DELETE FROM packages
WHERE code IN ('tingkat-1', 'tingkat-2', 'tingkat-3')
  AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.package_id = packages.id);
DROP INDEX IF EXISTS payments_success_per_order_uidx;
DROP POLICY IF EXISTS orders_system_worker ON orders;
DROP POLICY IF EXISTS audit_chain_head_runtime ON audit_chain_head;
DROP POLICY IF EXISTS login_counters_api ON login_counters;
DROP POLICY IF EXISTS account_tokens_api ON account_tokens;
ALTER TABLE audit_chain_head DISABLE ROW LEVEL SECURITY;
ALTER TABLE login_counters DISABLE ROW LEVEL SECURITY;
ALTER TABLE account_tokens DISABLE ROW LEVEL SECURITY;
