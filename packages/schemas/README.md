# packages/schemas — JSON Schema bersama

Satu sumber kebenaran untuk bentuk data yang dipakai lintas bahasa:

| File | Untuk |
|---|---|
| `section-config.schema.json` | Kerangka `config` setiap section undangan (divalidasi Go `santhosh-tekuri/jsonschema` sebelum disimpan; dashboard memakai skema yang sama via ajv untuk validasi form ringan — keputusan akhir selalu server). |
| `invitation-data.schema.json` | Data faktual undangan (`invitation_data.data`): mempelai, acara, rekening, musik, preset gerak, string per-bahasa. |
| `design-token.schema.json` | Design token tema (warna, font, ornamen, radius) — nilai token tetap lolos allowlist per-field di server (Rizky security-review-v2 §4/§6). |
| `section-<type>.schema.json` | Skema ketat per tipe section/block: `cover`, `couple`, `events`, `gallery`, `story`, `rsvp`, `wishes`, `gift`, `closing`, `livestream`, `video`, `character`, `mixed-gallery`. Kuota paket (aset galeri, video, karakter) TIDAK ditegakkan skema — ditegakkan server saat simpan (kuota adalah data paket). |

Aturan main:

- File di folder ini adalah KONTRAK. Mengubah skema = mengubah kontrak API
  editor; perubahan yang melemahkan validasi (enum melebar, required hilang,
  maksimum naik) harus terlihat jelas di review (prinsip snapshot OpenAPI,
  Rizky v2 §1.1, berlaku juga di sini).
- Skema per-tipe section (cover, couple, events, dst.) ditambahkan sebagai
  file tersendiri di sprint editor, dirujuk dari `section-config.schema.json`.
