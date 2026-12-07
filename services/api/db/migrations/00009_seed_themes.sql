-- +goose Up
-- Migrasi 00009 — seed dua tema awal untuk renderer (sprint Invitations).
--   Token divalidasi design-token.schema.json (packages/schemas): warna hex,
--   font dari daftar terkurasi, layout/radius enum. 40 tema adalah pekerjaan
--   Sinta/Bima berikutnya — renderer bersifat data-driven, tema baru cukup
--   INSERT baris + token, tanpa perubahan kode renderer.
--   Arunika = tema modern (jangkar palet pinus/emas brand).
--   Siger Emas = tema adat Sunda (set busana warisan proyek riset).
--   Idempoten: ON CONFLICT (slug) DO NOTHING (token tidak ditimpa bila tema
--   sudah dikurasi manual di DB).

INSERT INTO themes (slug, name, category, tokens, is_premium, sort_order)
VALUES
    ('arunika', 'Arunika', 'modern',
     '{"colors":{"bg":"#FBF7F0","surface":"#FFFFFF","text":"#24382E","accent":"#C6A15B","muted":"#7A6F63","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"penuh","ornament":{"set":"floral","density":"light"},"radius":"soft"}'::jsonb,
     false, 1),
    ('siger-emas', 'Siger Emas', 'adat',
     '{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","ornament":{"set":"siger","density":"full"},"radius":"soft"}'::jsonb,
     false, 2)
ON CONFLICT (slug) DO NOTHING;

-- +goose Down
-- Tema yang sudah dipakai undangan (via invitation_data.theme_slug) tidak
-- punya FK, jadi down di bawah ini aman; hapus hanya baris seed.
DELETE FROM themes WHERE slug IN ('arunika', 'siger-emas');
