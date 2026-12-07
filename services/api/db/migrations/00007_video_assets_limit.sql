-- +goose Up
-- Migrasi 00007 — kunci kuota video per paket (`video_assets`).
--   Seed 00005 memakai kunci `gallery_videos` (0/1/3) untuk kuota video;
--   sprint Invitations menetapkan kunci KANONIK `video_assets` (PRD-v2 §3,
--   design-references-and-motion §2B.3: T1 0, T2 1, T3 3 — video dihitung
--   terpisah dari kuota aset foto). Migrasi ini menambahkan kunci kanonik
--   dengan nilai yang sama dan MEMBIARKAN `gallery_videos` (kompatibilitas
--   baca mundur; kode server membaca `video_assets` dulu, fallback
--   `gallery_videos` bila kunci kanonik belum ada). Idempoten.
UPDATE packages
SET limits = jsonb_set(limits, '{video_assets}', COALESCE(limits -> 'gallery_videos', '0'::jsonb))
WHERE code IN ('tingkat-1', 'tingkat-2', 'tingkat-3')
  AND NOT (limits ? 'video_assets');

-- +goose Down
UPDATE packages
SET limits = limits - 'video_assets'
WHERE code IN ('tingkat-1', 'tingkat-2', 'tingkat-3');
