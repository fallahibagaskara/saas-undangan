# packages/schemas — JSON Schema bersama

Satu sumber kebenaran untuk bentuk data yang dipakai lintas bahasa:

| File | Untuk |
|---|---|
| `section-config.schema.json` | Kerangka `config` setiap section undangan (divalidasi Go `santhosh-tekuri/jsonschema` sebelum disimpan; dashboard memakai skema yang sama via ajv untuk validasi form ringan — keputusan akhir selalu server). |
| `invitation-data.schema.json` | Data faktual undangan (`invitation_data.data`): mempelai, acara, rekening, musik, preset gerak, string per-bahasa. |
| `design-token.schema.json` | Design token tema (warna, font, ornamen, radius) — nilai token tetap lolos allowlist per-field di server (Rizky security-review-v2 §4/§6). |
| `section-<type>.schema.json` | Skema ketat per tipe section/block: `cover`, `couple`, `events`, `gallery`, `story`, `rsvp`, `wishes`, `gift`, `closing`, `livestream`, `video`, `character`, `mixed-gallery`, `bebas`. Kuota paket (aset galeri, video, karakter) TIDAK ditegakkan skema — ditegakkan server saat simpan (kuota adalah data paket). |

Aturan main:

- File di folder ini adalah KONTRAK. Mengubah skema = mengubah kontrak API
  editor; perubahan yang melemahkan validasi (enum melebar, required hilang,
  maksimum naik) harus terlihat jelas di review (prinsip snapshot OpenAPI,
  Rizky v2 §1.1, berlaku juga di sini).
- Skema per-tipe section (cover, couple, events, dst.) ditambahkan sebagai
  file tersendiri di sprint editor, dirujuk dari `section-config.schema.json`.

Fase A editor — "Atur Tampilan" (design/editor-evolution.md §3):

- **`display`** — objek tampilan bersama (align/spacing/titleSize/accent/
  surface/ornament, semua enum) didefinisikan SEKALI di
  `section-config.schema.json` (`$defs.display`) dan dirujuk `$ref` oleh
  ke-13 skema `section-<type>`. Tidak ada nilai mentah: bukan hex, bukan
  px, bukan CSS dari pengguna.
- **`eyebrow`/`heading`** — timpaan teks judul section (maks 40/80 char)
  di 11 tipe berjudul (semua kecuali cover & character).
- **Swatch tema tinggal di design token** (`design-token.schema.json` →
  `swatches`, slot tetap `aksen`/`sogan`/`redup`, nilai hex). Itu katalog
  server, bukan data pengguna: kontras tiap swatch diuji ≥4,5:1 saat tema
  dibuat. `display.accent` pengguna hanya membawa KUNCI (`tema` = aksen
  bawaan tema, selalu sah). Validasi rujukannya dua lapis: skema membatasi
  kunci ke enum, lalu `validateSectionList` (server) memuat token tema
  undangan dan MENOLAK kunci yang tidak didefinisikan `swatches` tema itu
  (`validate.DesignToken.AccentSwatchDefined`).
- **Enum per-tipe §3.3** — cover `charSize`/`valign`, couple `layout`
  (+`berdampingan`) & `order`, gallery `columns`/`ratio`, events
  `style`, story `linePosition`. Seluruhnya SUDAH dikonsumsi renderer
  (`internal/render`: kelas/var per enum dari peta tetap + helper
  ber-allowlist `cfgEnum`/`cfgInt`/`DispClasses`/`DispStyle`) dan
  dikunci test render + test skema — tidak ada nilai skema tanpa
  konsumsi (pelajaran token fiktif diferensiasi tema v2).

Fase B editor — "Block Bebas" (design/editor-evolution.md §4):

- **`section-bebas.schema.json`** — tipe section ke-14: bidang berasio
  (`ratio` 4:5/3:4/1:1/16:10) + `surface`, berisi `elements` (maks 12)
  berposisi **persen relatif** (`x`/`y`/`w` 0–100; layer = urutan array;
  `hidden` = tampil/sembunyi). Lima `kind` elemen dibedakan `oneOf`
  ketat (`additionalProperties:false` per kind): `teks` (teks polos
  ≤300, size/font/align enum, `color` = kunci warna token/swatch —
  bukan hex), `gambar` (`assetId` UUID; kepemilikan+ready ditegakkan
  server), `stiker` (tepat satu dari `set` — enum 35 set ornamen
  renderer, dikunci sinkron oleh test — atau `pose` karakter; skala
  lewat `size` enum, bukan `w`), `tombol` (`url` pola `^https://`
  sama seperti tautan lain), `pemisah` (style garis/ornamen/titik).
- **Yang hanya ditegakkan server** (bukan skema): geometri rinci
  (`x+w≤100`, `y≤95`, lebar ≥10, tombol ≥30 dan tidak tumpang-tindih
  elemen non-dekorasi), kuota maks 6 bidang/undangan, stiker pose
  karakter ikut kuota karakter (maks 3), rujukan swatch warna elemen
  teks — semuanya di `invitations.validateSectionList`/`validateBebasSections`,
  satu pintu yang sama dengan 13 tipe lain (varian Split mewarisi).
