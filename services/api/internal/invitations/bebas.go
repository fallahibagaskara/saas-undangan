package invitations

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// ---------- Fase B editor: block Bebas (design/editor-evolution.md §4) ----------
//
// Satu tipe section baru `bebas`: bidang berasio tetap berisi maks 12
// elemen berposisi PERSEN relatif di dalam bidangnya; urutan array =
// layer. Bentuk dijaga JSON Schema (packages/schemas/section-bebas);
// file ini menegakkan aturan yang tidak bisa dinyatakan skema:
// geometri rinci, tombol tidak tertutup elemen non-dekorasi, rujukan
// swatch warna elemen teks, dan statistik kuota (aset & karakter) untuk
// validateSectionList. Semua fungsi di sini MURNI (tanpa DB) agar bisa
// diuji langsung, mengikuti pola checkDisplayAccents.

// Kuota block bebas (design §4.5 — angka awal, bisa ditinjau).
const (
	maxBandPerInvitation = 6  // bidang bebas per undangan
	maxBandElements      = 12 // elemen per bidang (juga maxItems skema)
)

// Lebar bidang nominal untuk estimasi geometri: kolom tamu maks 560px
// dikurangi padding .wrap 2x20px. Estimasi tinggi elemen hanya dipakai
// aturan tumpang-tindih tombol — pendekatan konservatif yang
// didokumentasikan, BUKAN janji piksel render (vonis visual tetap
// pratinjau renderer sungguhan).
const bandNominalWidthPx = 520.0

// bandHeightPx mengembalikan tinggi bidang nominal per rasio.
// Kunci harus sama dengan peta rasio renderer (render.bandRatios);
// ratio kosong/asing = potret (bawaan renderer).
func bandHeightPx(ratio string) float64 {
	switch ratio {
	case "tinggi": // 4:5
		return bandNominalWidthPx * 5 / 4
	case "kotak": // 1:1
		return bandNominalWidthPx
	case "lebar": // 16:10
		return bandNominalWidthPx * 10 / 16
	default: // potret 3:4
		return bandNominalWidthPx * 4 / 3
	}
}

// bandElement adalah satu elemen block bebas hasil parse config
// (config sudah lolos JSON Schema — parse di sini defensif, bukan
// validasi bentuk utama).
type bandElement struct {
	Kind   string
	X, Y   float64
	W      float64 // hanya kind ber-lebar (teks/gambar/tombol/pemisah)
	HasW   bool
	Hidden bool

	Text  string // teks
	Size  string // teks & stiker
	Font  string // teks
	Align string // teks
	Color string // teks (kunci warna, bukan hex)
	Bold  bool   // teks

	AssetID string // gambar
	Radius  string // gambar
	Border  string // gambar

	Set  string // stiker ornamen
	Pose string // stiker karakter

	Label    string // tombol
	URL      string // tombol
	BtnStyle string // tombol (penuh|garis)

	SepStyle string // pemisah (garis|ornamen|titik)
}

// bandConfig adalah bentuk config section bebas yang relevan untuk
// validasi & statistik server.
type bandConfig struct {
	Ratio    string
	Elements []bandElement
}

// parseBandConfig mengurai config section bebas. Error hanya untuk
// JSON rusak / bentuk menyimpang jauh; ketepatan nilai adalah urusan
// skema + validateBebasSections.
func parseBandConfig(cfg json.RawMessage) (bandConfig, error) {
	var raw struct {
		Ratio    string `json:"ratio"`
		Elements []struct {
			Kind    string  `json:"kind"`
			X       float64 `json:"x"`
			Y       float64 `json:"y"`
			W       float64 `json:"w"`
			Hidden  bool    `json:"hidden"`
			Text    string  `json:"text"`
			Size    string  `json:"size"`
			Font    string  `json:"font"`
			Align   string  `json:"align"`
			Color   string  `json:"color"`
			Bold    bool    `json:"bold"`
			AssetID string  `json:"assetId"`
			Radius  string  `json:"radius"`
			Border  string  `json:"border"`
			Set     string  `json:"set"`
			Pose    string  `json:"pose"`
			Label   string  `json:"label"`
			URL     string  `json:"url"`
			Style   string  `json:"style"`
		} `json:"elements"`
	}
	if len(cfg) == 0 {
		cfg = json.RawMessage("{}")
	}
	if err := json.Unmarshal(cfg, &raw); err != nil {
		return bandConfig{}, fmt.Errorf("config bebas bukan JSON valid: %w", err)
	}
	out := bandConfig{Ratio: raw.Ratio, Elements: make([]bandElement, 0, len(raw.Elements))}
	for _, e := range raw.Elements {
		el := bandElement{
			Kind: e.Kind, X: e.X, Y: e.Y, W: e.W, Hidden: e.Hidden,
			Text: e.Text, Size: e.Size, Font: e.Font, Align: e.Align,
			Color: e.Color, Bold: e.Bold, AssetID: e.AssetID,
			Radius: e.Radius, Border: e.Border, Set: e.Set, Pose: e.Pose,
			Label: e.Label, URL: e.URL,
		}
		switch e.Kind {
		case "teks", "gambar", "tombol", "pemisah":
			el.HasW = true
		}
		if e.Kind == "tombol" {
			el.BtnStyle = e.Style
		}
		if e.Kind == "pemisah" {
			el.SepStyle = e.Style
		}
		out.Elements = append(out.Elements, el)
	}
	return out, nil
}

// stickerWidthPct adalah lebar efektif stiker ornamen per size enum
// (persen lebar bidang) — peta yang sama dipakai renderer.
func stickerWidthPct(size string) float64 {
	switch size {
	case "kecil":
		return 30
	case "besar":
		return 85
	default: // sedang
		return 55
	}
}

// effWidthPct mengembalikan lebar efektif elemen dalam persen lebar
// bidang (stiker tidak membawa w: lebarnya dari size enum).
func (el bandElement) effWidthPct() float64 {
	if el.Kind == "stiker" {
		if el.Pose != "" {
			return float64(render.CharacterSizePx(el.Size)) * (220.0 / 260.0) / bandNominalWidthPx * 100
		}
		return stickerWidthPct(el.Size)
	}
	return el.W
}

// estHeightPx mengembalikan estimasi tinggi elemen (px nominal) untuk
// aturan tumpang-tindih. Teks: baris diestimasi dari panjang teks &
// lebar (tinggi elemen teks mengalir alami di render — inilah satu-
// satunya cara memeriksanya sebelum render).
func (el bandElement) estHeightPx() float64 {
	wPx := el.effWidthPct() / 100 * bandNominalWidthPx
	switch el.Kind {
	case "teks":
		var cplFactor, linePx float64
		switch el.Size {
		case "kecil":
			cplFactor, linePx = 1.25, 20
		case "besar":
			cplFactor, linePx = 0.72, 34
		case "raksasa":
			cplFactor, linePx = 0.45, 48
		default: // normal
			cplFactor, linePx = 1.0, 26
		}
		cpl := math.Max(4, wPx/8.4*cplFactor)
		lines := math.Ceil(float64(len([]rune(el.Text))) / cpl)
		if lines < 1 {
			lines = 1
		}
		return lines * linePx
	case "gambar":
		if el.Radius == "lingkaran" {
			return wPx
		}
		return wPx * 1.25 // rasio galeri 4:5
	case "tombol":
		return 48
	case "stiker":
		if el.Pose != "" {
			return float64(render.CharacterSizePx(el.Size))
		}
		return wPx * 30 / 360 // rasio pita ornamen OrnamentSVG
	case "pemisah":
		return 14
	}
	return 0
}

// bandBox adalah kotak elemen dalam persen bidang: [x0,y0]-[x1,y1].
type bandBox struct{ x0, y0, x1, y1 float64 }

func (el bandElement) box(bandH float64) bandBox {
	return bandBox{
		x0: el.X, y0: el.Y,
		x1: el.X + el.effWidthPct(),
		y1: el.Y + el.estHeightPx()/bandH*100,
	}
}

func (b bandBox) overlaps(o bandBox) bool {
	const eps = 0.01
	return b.x0 < o.x1-eps && o.x0 < b.x1-eps && b.y0 < o.y1-eps && o.y0 < b.y1-eps
}

// isDecorative melaporkan apakah elemen murni dekorasi (stiker &
// pemisah): boleh menimpa elemen lain dan dirender pointer-events:none,
// jadi tidak pernah menghalangi klik tamu.
func (el bandElement) isDecorative() bool {
	return el.Kind == "stiker" || el.Kind == "pemisah"
}

// validateBebasSections menegakkan aturan block bebas untuk SEMUA
// section bebas dalam daftar (aktif maupun tidak — data tersimpan
// harus sah, pola yang sama seperti checkDisplayAccents):
//   - maks 12 elemen per bidang;
//   - geometri: x >= 0; elemen ber-lebar w >= 10 dan x+w <= 100;
//     stiker x + lebar efektif <= 100; y dalam 0..95;
//   - tombol: w >= 30 dan kotaknya tidak tumpang-tindih elemen
//     NON-DEKORASI lain yang tampil (dekorasi — stiker/pemisah — dan
//     elemen tersembunyi dikecualikan);
//   - warna teks berkunci swatch (sogan/redup) wajib didefinisikan
//     tema undangan (aturan rujukan yang sama seperti display.accent).
func validateBebasSections(sections []SectionInput, tok validate.DesignToken, themeSlug string) error {
	for si, sec := range sections {
		if sec.Type != "bebas" {
			continue
		}
		bc, err := parseBandConfig(sec.Config)
		if err != nil {
			return fmt.Errorf("section bebas ke-%d: %w", si+1, err)
		}
		if len(bc.Elements) > maxBandElements {
			return fmt.Errorf("section bebas ke-%d: elemen %d melebihi maksimal %d per bidang", si+1, len(bc.Elements), maxBandElements)
		}
		bandH := bandHeightPx(bc.Ratio)
		for ei, el := range bc.Elements {
			where := fmt.Sprintf("section bebas ke-%d elemen %s ke-%d", si+1, el.Kind, ei+1)
			if el.X < 0 || el.Y < 0 || el.Y > 95 {
				return fmt.Errorf("%s: posisi keluar bidang (x %.4g, y %.4g; y harus 0-95)", where, el.X, el.Y)
			}
			if el.HasW {
				if el.W < 10 {
					return fmt.Errorf("%s: lebar %.4g di bawah minimum 10%%", where, el.W)
				}
				if el.X+el.W > 100 {
					return fmt.Errorf("%s: x+lebar %.4g melebihi bidang (100%%)", where, el.X+el.W)
				}
			} else if el.X+el.effWidthPct() > 100 {
				return fmt.Errorf("%s: stiker keluar bidang (x %.4g + lebar efektif %.4g > 100%%)", where, el.X, el.effWidthPct())
			}
			if el.Kind == "teks" && (el.Color == "sogan" || el.Color == "redup") {
				if !tok.AccentSwatchDefined(el.Color) {
					return fmt.Errorf("%s: warna teks %q tidak didefinisikan tema %q — tema ini tidak punya swatch %q; pakai kunci warna token dasar atau tema yang mendefinisikannya",
						where, el.Color, themeSlug, el.Color)
				}
			}
		}
		// Aturan tombol: tidak tertutup elemen non-dekorasi lain.
		for ei, el := range bc.Elements {
			if el.Kind != "tombol" || el.Hidden {
				continue
			}
			if el.W < 30 {
				return fmt.Errorf("section bebas ke-%d elemen tombol ke-%d: lebar %.4g di bawah minimum 30%% (target sentuh tamu)", si+1, ei+1, el.W)
			}
			btnBox := el.box(bandH)
			for oi, other := range bc.Elements {
				if oi == ei || other.Hidden || other.isDecorative() {
					continue
				}
				if btnBox.overlaps(other.box(bandH)) {
					return fmt.Errorf("section bebas ke-%d: tombol ke-%d tumpang-tindih dengan elemen %s ke-%d — tombol harus selalu bisa diklik tamu; geser salah satunya",
						si+1, ei+1, other.Kind, oi+1)
				}
			}
		}
	}
	return nil
}

// bebasStats mengumpulkan statistik satu section bebas AKTIF untuk
// kuota validateSectionList: asset id elemen gambar (kepemilikan &
// status ready dicek pemanggil lewat checkAssetsReady) dan jumlah
// stiker pose karakter (ikut kuota karakter undangan).
func bebasStats(cfg json.RawMessage) (assetIDs []string, stickerChars int, err error) {
	bc, err := parseBandConfig(cfg)
	if err != nil {
		return nil, 0, err
	}
	for _, el := range bc.Elements {
		switch {
		case el.Kind == "gambar" && el.AssetID != "":
			assetIDs = append(assetIDs, el.AssetID)
		case el.Kind == "stiker" && el.Pose != "":
			stickerChars++
		}
	}
	return assetIDs, stickerChars, nil
}
