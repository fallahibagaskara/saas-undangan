# packages/themes — Data Tema

Data tema platform: design token (mengikuti
`../schemas/design-token.schema.json`) + pemetaan varian layout per section.
Dikonsumsi oleh renderer Go (services/api) dan katalog landing.

- Tema baru = entri data di sini + baris `themes`/`templates` di DB; tidak ada
  kode renderer baru per tema.
- Ornamen adat digambar sebagai SVG vektor sendiri (tanpa aset berlisensi
  tanpa persetujuan owner — PRD-v2 §9.1).
- Target rilis: 40 tema (lantai 25–30), termasuk adat Sunda/Jawa/Minang/
  Batak/Bali yang digarap serius. Diisi mulai sprint tema.
