-- +goose Up
-- Migrasi 00020 — Diferensiasi tema v2, gelombang 2 (G2/G3 dari
-- research/theme-differentiation-v2.md §7.1–7.2): token `layout` kini
-- BENAR-BENAR dikonsumsi renderer sebagai struktur cover, dan token
-- baru `motion.signature` memberi gerak tanda tangan per tema.
--
-- layout per keluarga (nilai enum yang ada: lengkung | penuh | belah |
-- gelap — pemetaan §7.2 laporan diterjemahkan ke enum ini):
--   Adat     -> lengkung (bingkai gapura/gapura ornamen; §7.2 "bingkai")
--   Floral   -> penuh    (foto-dominan, teks di lembar bawah)
--   Klasik   -> lengkung (bingkai letterpress)          [sudah sesuai]
--   Spiritual-> lengkung (lengkung mihrab §7.2)
--   Brush    -> belah    (belah asimetris §7.2)
--   Modern/Retro/Seasonal mempertahankan campuran per-tema yang sudah
--   dipilih matriks (belah/penuh/gelap) — khususnya `gelap` TIDAK
--   diubah: larut-malam & piringan-hitam memang tema palet gelap.
-- Hanya slug yang nilainya berubah yang disentuh di bagian layout.
--
-- motion.signature per keluarga (gerak mengikuti sifat motif — pola
-- hdirin yang dikutip laporan §3.3/§7.1):
--   Adat     -> tersingkap-diagonal (parang tersingkap diagonal),
--               KECUALI ulos-hangoluan -> geser-samping (tenun ulos
--               masuk dari samping) dan enggang-dayak -> denyut
--               (enggang/tifa berdenyut)
--   Floral   -> kelopak   (kelopak naik/jatuh lembut)
--   Modern   -> geser-tegas
--   Klasik   -> tirai     (tersingkap lambat seperti tirai)
--   Retro    -> putar     (sapuan jarum/putar mekanis)
--   Spiritual-> hening    (pudar murni paling pelan)
--   Seasonal -> kelopak   (jatuh sesuai musim)
--   Brush    -> geser-samping (sapuan kuas)
-- Nilai digabung ke JSON token yang ada (jsonb_set) — warna, font,
-- radius, ornamen, dan token struktural gelombang 1 TIDAK berubah.
-- Tema di luar 40 slug ini tidak disentuh; token tanpa layout/signature
-- dirender persis seperti sebelum gelombang 2 (struktur cover warisan,
-- reveal bawaan).

-- Layout: Adat yang belum lengkung -> lengkung.
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"lengkung"')
WHERE slug IN ('suntiang-gadang', 'ulos-hangoluan', 'mega-mendung', 'kamboja-bali', 'tapis-lampung', 'enggang-dayak', 'ondel-betawi');

-- Layout: Floral yang belum penuh -> penuh.
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"penuh"')
WHERE slug IN ('melati-putih', 'mawar-gading', 'kamelia-putih', 'alamanda');

-- Layout: Spiritual damai-sejahtera -> lengkung; Brush -> belah.
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"lengkung"')
WHERE slug IN ('damai-sejahtera');
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"belah"')
WHERE slug IN ('lukis-senja');

-- Gerak tanda tangan: Adat (tersingkap-diagonal; dua pengecualian
-- mengikuti sifat motifnya masing-masing).
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"tersingkap-diagonal"}')
WHERE slug IN ('paes-ageng', 'suntiang-gadang', 'mega-mendung', 'kamboja-bali', 'songket-palembang', 'pinto-aceh', 'tapis-lampung', 'sulam-melayu', 'ondel-betawi', 'siger-emas');
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"geser-samping"}')
WHERE slug IN ('ulos-hangoluan');
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"denyut"}')
WHERE slug IN ('enggang-dayak');

-- Floral + Seasonal -> kelopak.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"kelopak"}')
WHERE slug IN ('sekar-arum', 'melati-putih', 'anggrek-bulan', 'mawar-gading', 'teratai-danau', 'kamelia-putih', 'flamboyan', 'bugenvil', 'dahlia-merah', 'lavender-pagi', 'sakura-senja', 'alamanda', 'mei-hua', 'fitri-kembali');

-- Modern -> geser-tegas.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"geser-tegas"}')
WHERE slug IN ('senja-kota', 'ruang-hening', 'larut-malam', 'teras-kaca', 'arunika');

-- Klasik -> tirai.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"tirai"}')
WHERE slug IN ('kala-rindu', 'puspa-kirana', 'surat-gading');

-- Retro -> putar.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"putar"}')
WHERE slug IN ('djakarta-tempo', 'piringan-hitam');

-- Spiritual -> hening.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"hening"}')
WHERE slug IN ('nur-cahaya', 'damai-sejahtera', 'taman-syukur');

-- Brush -> geser-samping.
UPDATE themes SET tokens = jsonb_set(tokens, '{motion}', '{"signature":"geser-samping"}')
WHERE slug IN ('lukis-senja');

-- +goose Down
-- Cabut token motion dari seluruh 40 tema dan kembalikan layout slug
-- yang diubah gelombang ini ke nilai matriks asalnya (00009/00015).
UPDATE themes SET tokens = tokens - 'motion'
WHERE slug IN ('paes-ageng', 'suntiang-gadang', 'ulos-hangoluan', 'mega-mendung', 'kamboja-bali', 'songket-palembang', 'pinto-aceh', 'tapis-lampung', 'sulam-melayu', 'enggang-dayak', 'ondel-betawi', 'siger-emas', 'sekar-arum', 'melati-putih', 'anggrek-bulan', 'mawar-gading', 'teratai-danau', 'kamelia-putih', 'flamboyan', 'bugenvil', 'dahlia-merah', 'lavender-pagi', 'sakura-senja', 'alamanda', 'kala-rindu', 'puspa-kirana', 'surat-gading', 'senja-kota', 'ruang-hening', 'larut-malam', 'teras-kaca', 'arunika', 'nur-cahaya', 'damai-sejahtera', 'taman-syukur', 'djakarta-tempo', 'piringan-hitam', 'mei-hua', 'fitri-kembali', 'lukis-senja');
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"penuh"')
WHERE slug IN ('suntiang-gadang', 'mega-mendung', 'kamboja-bali', 'ondel-betawi', 'damai-sejahtera');
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"belah"')
WHERE slug IN ('ulos-hangoluan', 'tapis-lampung', 'enggang-dayak');
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"lengkung"')
WHERE slug IN ('melati-putih', 'mawar-gading', 'kamelia-putih', 'alamanda');
UPDATE themes SET tokens = jsonb_set(tokens, '{layout}', '"penuh"')
WHERE slug IN ('lukis-senja');
