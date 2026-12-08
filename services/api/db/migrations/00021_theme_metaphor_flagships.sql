-- +goose Up
-- Migrasi 00021 — Tema unggulan bermetafora obyek (diferensiasi tema
-- v2 G9 dari research/theme-differentiation-v2.md §6/§7): TIGA tema
-- katalog menjadi tema konsep dengan gramar obyeknya sendiri, ditandai
-- token baru `metaphor` (enum skema design-token: piringan | amplop |
-- paspor). Renderer menggambar obyek ritual cover + sentuhan section
-- dari token ini (render/metaphor.go + blok CSS data-metaphor di
-- invitation.tmpl) — bukan renderer terpisah, bukan tipe section baru.
-- Tema lain TIDAK disentuh; token tanpa metaphor dirender persis
-- seperti sebelumnya.
--
-- Pilihan tema (satu per metafora):
--   piringan -> piringan-hitam (Retro, premium): namanya memang
--     piringan hitam; set ornamennya `cakram` (cakram konsentris +
--     label oranye retro per matriks tema §37) dan paletnya gelap
--     sinematik — cakram vinyl adalah identitas tema ini sejak awal.
--   amplop -> surat-gading (Klasik, premium): namanya "Surat"; matriks
--     tema §28 memang mendeskripsikannya "bingkai surat dobel tipis +
--     segel lilin di cover"; set ornamennya `surat` yang motifnya
--     sudah memuat segel lilin; tipografi Cormorant Garamond + Lora
--     adalah rasa surat kertas. (Kala Rindu ornamennya ukiran kayu,
--     Puspa Kirana floral-klasik — keduanya bukan surat.)
--   paspor -> senja-kota (Modern): tema kota & perjalanan (set
--     ornamen `kota`, panel belah); tipografi Jost/Inter tegas seperti
--     dokumen perjalanan. (Ruang Hening terlalu minimal — density
--     ornamen none; Larut Malam sudah gelap moody seperti Piringan;
--     Teras Kaca arsitektural, bukan perjalanan.)
-- Nilai digabung ke JSON token yang ada (jsonb_set) — semua token
-- lain (warna, font, layout, gerak tanda tangan, token struktural
-- gelombang 1-2) TIDAK berubah.

UPDATE themes SET tokens = jsonb_set(tokens, '{metaphor}', '"piringan"')
WHERE slug IN ('piringan-hitam');
UPDATE themes SET tokens = jsonb_set(tokens, '{metaphor}', '"amplop"')
WHERE slug IN ('surat-gading');
UPDATE themes SET tokens = jsonb_set(tokens, '{metaphor}', '"paspor"')
WHERE slug IN ('senja-kota');

-- +goose Down
-- Cabut token metaphor dari ketiga tema unggulan; token lain utuh.
UPDATE themes SET tokens = tokens - 'metaphor'
WHERE slug IN ('piringan-hitam', 'surat-gading', 'senja-kota');
