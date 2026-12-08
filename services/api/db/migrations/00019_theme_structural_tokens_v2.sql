-- +goose Up
-- Migrasi 00019 — Diferensiasi tema v2, gelombang 1 (G1/G4/G5/G6 dari
-- research/theme-differentiation-v2.md §7.2–7.3): token struktural baru
-- untuk seluruh 40 tema, dikelompokkan per KELUARGA sesuai tabel §7.2
-- laporan itu:
--   ornament.placement — cover | header | pembagi | penuh        (G1)
--   photo.shape        — lengkung | oval | kotak | polaroid |
--                        lingkaran | bingkai-ganda               (G4)
--   rhythm             — polos | selang | panel                   (G5)
--   texture            — none | motif | kertas                    (G5)
--   type.scale         — editorial | klasik | mungil              (G6)
-- Nilai digabung ke JSON token yang ada (jsonb_set per jalur) — warna,
-- font, layout, radius, set & density ornamen tema TIDAK berubah.
-- Token `layout` SENGAJA tidak diubah di gelombang ini: varian struktur
-- cover adalah pekerjaan renderer G2 (gelombang 2); sampai itu hidup,
-- materi publik tidak lagi mengklaim varian layout (lihat landing).
-- Tema tanpa baris padanan (slug di luar 40) tidak disentuh; renderer
-- memberi default aman (perilaku lama) untuk token tanpa field baru.

-- Adat (12): ornamen penuh jadi pembagi motif, foto lengkung, ritme
-- panel di atas tekstur motif tenun/batik tipis, huruf klasik.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"penuh"'),
  '{photo}', '{"shape":"lengkung"}'),
  '{rhythm}', '"panel"'),
  '{texture}', '"motif"'),
  '{type}', '{"scale":"klasik"}')
WHERE slug IN ('paes-ageng', 'suntiang-gadang', 'ulos-hangoluan', 'mega-mendung', 'kamboja-bali', 'songket-palembang', 'pinto-aceh', 'tapis-lampung', 'sulam-melayu', 'enggang-dayak', 'ondel-betawi', 'siger-emas');

-- Floral (12): ornamen bunga di tiap kepala section, foto lengkung,
-- ritme selang lembut, tanpa tekstur, huruf klasik.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"header"'),
  '{photo}', '{"shape":"lengkung"}'),
  '{rhythm}', '"selang"'),
  '{texture}', '"none"'),
  '{type}', '{"scale":"klasik"}')
WHERE slug IN ('sekar-arum', 'melati-putih', 'anggrek-bulan', 'mawar-gading', 'teratai-danau', 'kamelia-putih', 'flamboyan', 'bugenvil', 'dahlia-merah', 'lavender-pagi', 'sakura-senja', 'alamanda');

-- Modern (5): ornamen hanya di cover, foto kotak tegas, ritme panel
-- terang-gelap editorial, tanpa tekstur, huruf editorial besar.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"cover"'),
  '{photo}', '{"shape":"kotak"}'),
  '{rhythm}', '"panel"'),
  '{texture}', '"none"'),
  '{type}', '{"scale":"editorial"}')
WHERE slug IN ('senja-kota', 'ruang-hening', 'larut-malam', 'teras-kaca', 'arunika');

-- Klasik (3): ornamen sebagai pembagi ala letterpress, foto bingkai
-- ganda, ritme polos di atas tekstur kertas, huruf klasik.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"pembagi"'),
  '{photo}', '{"shape":"bingkai-ganda"}'),
  '{rhythm}', '"polos"'),
  '{texture}', '"kertas"'),
  '{type}', '{"scale":"klasik"}')
WHERE slug IN ('kala-rindu', 'puspa-kirana', 'surat-gading');

-- Retro (2): ornamen pembagi bergaya garis cetak, foto polaroid, ritme
-- panel di atas tekstur kertas, huruf editorial display.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"pembagi"'),
  '{photo}', '{"shape":"polaroid"}'),
  '{rhythm}', '"panel"'),
  '{texture}', '"kertas"'),
  '{type}', '{"scale":"editorial"}')
WHERE slug IN ('djakarta-tempo', 'piringan-hitam');

-- Spiritual (3): ornamen roset tipis di kepala section, foto lengkung,
-- ritme polos tenang, tekstur motif sangat tipis, huruf mungil rapi.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"header"'),
  '{photo}', '{"shape":"lengkung"}'),
  '{rhythm}', '"polos"'),
  '{texture}', '"motif"'),
  '{type}', '{"scale":"mungil"}')
WHERE slug IN ('nur-cahaya', 'damai-sejahtera', 'taman-syukur');

-- Seasonal (2): ornamen musiman penuh, foto lengkung, ritme selang,
-- tanpa tekstur, huruf klasik.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"penuh"'),
  '{photo}', '{"shape":"lengkung"}'),
  '{rhythm}', '"selang"'),
  '{texture}', '"none"'),
  '{type}', '{"scale":"klasik"}')
WHERE slug IN ('mei-hua', 'fitri-kembali');

-- Brush (1): ornamen pembagi berupa sapuan, foto polaroid, ritme polos
-- di atas tekstur kertas kuat, huruf klasik.
UPDATE themes SET tokens = jsonb_set(jsonb_set(jsonb_set(jsonb_set(jsonb_set(
  tokens,
  '{ornament,placement}', '"pembagi"'),
  '{photo}', '{"shape":"polaroid"}'),
  '{rhythm}', '"polos"'),
  '{texture}', '"kertas"'),
  '{type}', '{"scale":"klasik"}')
WHERE slug IN ('lukis-senja');

-- +goose Down
-- Cabut kembali kelima field struktural v2 dari token 40 tema; field
-- lama (warna/font/layout/ornament.set/ornament.density/radius) utuh.
UPDATE themes SET tokens = tokens - 'photo' - 'rhythm' - 'texture' - 'type'
WHERE slug IN ('paes-ageng', 'suntiang-gadang', 'ulos-hangoluan', 'mega-mendung', 'kamboja-bali', 'songket-palembang', 'pinto-aceh', 'tapis-lampung', 'sulam-melayu', 'enggang-dayak', 'ondel-betawi', 'siger-emas', 'sekar-arum', 'melati-putih', 'anggrek-bulan', 'mawar-gading', 'teratai-danau', 'kamelia-putih', 'flamboyan', 'bugenvil', 'dahlia-merah', 'lavender-pagi', 'sakura-senja', 'alamanda', 'kala-rindu', 'puspa-kirana', 'surat-gading', 'senja-kota', 'ruang-hening', 'larut-malam', 'teras-kaca', 'arunika', 'nur-cahaya', 'damai-sejahtera', 'taman-syukur', 'djakarta-tempo', 'piringan-hitam', 'mei-hua', 'fitri-kembali', 'lukis-senja');
UPDATE themes SET tokens = jsonb_set(tokens, '{ornament}', (tokens->'ornament') - 'placement')
WHERE slug IN ('paes-ageng', 'suntiang-gadang', 'ulos-hangoluan', 'mega-mendung', 'kamboja-bali', 'songket-palembang', 'pinto-aceh', 'tapis-lampung', 'sulam-melayu', 'enggang-dayak', 'ondel-betawi', 'siger-emas', 'sekar-arum', 'melati-putih', 'anggrek-bulan', 'mawar-gading', 'teratai-danau', 'kamelia-putih', 'flamboyan', 'bugenvil', 'dahlia-merah', 'lavender-pagi', 'sakura-senja', 'alamanda', 'kala-rindu', 'puspa-kirana', 'surat-gading', 'senja-kota', 'ruang-hening', 'larut-malam', 'teras-kaca', 'arunika', 'nur-cahaya', 'damai-sejahtera', 'taman-syukur', 'djakarta-tempo', 'piringan-hitam', 'mei-hua', 'fitri-kembali', 'lukis-senja');
