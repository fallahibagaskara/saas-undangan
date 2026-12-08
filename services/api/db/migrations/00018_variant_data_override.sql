-- +goose Up
-- Migrasi 00018 — Split Invitation (penutup): timpaan DATA TEKS per varian.
--   invitation_data tetap milik BASIS dan tidak pernah diubah operasi
--   varian. Sebuah varian boleh menyimpan TIMPAAN (override) subset teks
--   inti di invitation_variants.data_override (JSONB, default {}):
--   nama panggilan/lengkap mempelai, orang tua, kutipan + sumbernya,
--   teks penutup, dan blok en {quote, closingText}. Saat snapshot varian
--   dirakit, timpaan digabung DI ATAS data basis (basis menang untuk
--   field yang tidak ditimpa); hasil gabungan divalidasi penuh dengan
--   skema invitation-data yang sama sebelum dirender. Field struktural
--   (events, accounts, themeSlug, motionPreset, musicUrl) SENGAJA tidak
--   bisa ditimpa — fakta acara & tampilan tetap satu untuk semua segmen.

-- sqlc-schema:begin
ALTER TABLE invitation_variants ADD COLUMN data_override jsonb NOT NULL DEFAULT '{}'::jsonb;
-- sqlc-schema:end

-- +goose Down
ALTER TABLE invitation_variants DROP COLUMN IF EXISTS data_override;
