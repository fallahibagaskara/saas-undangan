-- +goose Up
-- Migrasi 00006 — koreksi seed paket Tingkat 2 (gallery_assets):
--   00005 men-seed gallery_assets Tingkat 2 = 50, padahal sumber terverifikasi
--   (addendum Raka K7 & C2: Tingkat 2 = 100 aset = 2x Intimate Viding yang 50;
--   Tingkat 3 = tanpa batas / null) menetapkan 100. T1 = 50 dan T3 = null
--   sudah benar di 00005 dan tidak diubah di sini.
--   Idempoten: hanya menyentuh baris yang masih bernilai 50, aman diulang.
--   00005 TIDAK diedit (sudah diterapkan) — koreksi dilakukan di sini.
--   Data koreksi: PRD-v2 §3 dan addendum paritas Raka.

-- Catatan: tabel packages tidak punya kolom tier (00002); tier diidentifikasi
-- lewat code = 'tingkat-2' (seed 00005). Pola di bawah setara dengan yang
-- diminta seed koreksi, disesuaikan ke skema nyata.
UPDATE packages
SET limits = jsonb_set(limits, '{gallery_assets}', '100'::jsonb)
WHERE code = 'tingkat-2'
  AND (limits ->> 'gallery_assets')::int = 50;

-- +goose Down
UPDATE packages
SET limits = jsonb_set(limits, '{gallery_assets}', '50'::jsonb)
WHERE code = 'tingkat-2'
  AND (limits ->> 'gallery_assets')::int = 100;
