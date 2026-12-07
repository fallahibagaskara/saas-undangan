// Komposer OG image 1200x630 (PRD-v2 §5.6) memakai fogleman/gg dengan font
// OFL ter-embed (Fraunces + Plus Jakarta Sans). OG dibekukan saat publish —
// crawler WhatsApp tidak menjalankan JS, jadi gambar & meta lengkap di HTML
// adalah syarat keras. Video/karakter tidak masuk OG; frame memakai nama +
// tanggal + ornamen token tema.
package render

import (
	"bytes"
	"embed"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
)

//go:embed fonts/*.ttf
var fontFS embed.FS

var (
	fontDisplay []byte
	fontBody    []byte
)

func init() {
	// Font dibaca sekali saat package dimuat; gagal baca = OG gagal dengan
	// error jelas (bukan gambar tanpa teks).
	fontDisplay, _ = fontFS.ReadFile("fonts/Fraunces.ttf")
	fontBody, _ = fontFS.ReadFile("fonts/PlusJakartaSans.ttf")
}

// parseHexColor mengubah "#RRGGBB" menjadi color.RGBA.
func parseHexColor(hexStr string) (color.RGBA, error) {
	hexStr = strings.TrimPrefix(hexStr, "#")
	if len(hexStr) != 6 {
		return color.RGBA{}, fmt.Errorf("warna %q bukan #RRGGBB", hexStr)
	}
	n, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return color.RGBA{}, err
	}
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, nil
}

func loadFace(data []byte, size float64) (font.Face, error) {
	f, err := truetype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	return truetype.NewFace(f, &truetype.Options{Size: size, DPI: 72}), nil
}

// RenderOG merender gambar PNG 1200x630 untuk snapshot.
func RenderOG(s *Snapshot) ([]byte, error) {
	if len(fontDisplay) == 0 || len(fontBody) == 0 {
		return nil, fmt.Errorf("font OG tidak tersedia (embed fonts/*.ttf)")
	}
	bg, err := parseHexColor(s.Token.Colors.Bg)
	if err != nil {
		return nil, err
	}
	accent, err := parseHexColor(s.Token.Colors.Accent)
	if err != nil {
		return nil, err
	}
	text, err := parseHexColor(s.Token.Colors.Text)
	if err != nil {
		return nil, err
	}
	muted, err := parseHexColor(s.Token.Colors.Muted)
	if err != nil {
		muted = text
	}

	const W, H = 1200, 630
	dc := gg.NewContext(W, H)
	dc.SetColor(bg)
	dc.Clear()

	// Bingkai ornamen: garis ganda aksen.
	dc.SetColor(accent)
	dc.SetLineWidth(3)
	dc.DrawRectangle(28, 28, W-56, H-56)
	dc.Stroke()
	dc.SetLineWidth(1)
	dc.DrawRectangle(40, 40, W-80, H-56)
	dc.Stroke()
	// Berlian kecil di tengah atas & bawah.
	for _, y := range []float64{28, H - 28} {
		dc.DrawRegularPolygon(4, W/2, y, 10, 0)
		dc.Fill()
	}

	// Eyebrow.
	faceBody, err := loadFace(fontBody, 30)
	if err != nil {
		return nil, err
	}
	dc.SetFontFace(faceBody)
	dc.SetColor(muted)
	dc.DrawStringAnchored("UNDANGAN PERNIKAHAN", W/2, 120, 0.5, 0.5)

	// Nama mempelai (display font, dua baris bila panjang).
	faceDisplay, err := loadFace(fontDisplay, 96)
	if err != nil {
		return nil, err
	}
	dc.SetFontFace(faceDisplay)
	dc.SetColor(text)
	names := s.CoupleNames()
	if w, _ := dc.MeasureString(names); w > 1000 {
		// Bagi di "&" agar muat.
		parts := strings.SplitN(names, "&", 2)
		if len(parts) == 2 {
			dc.DrawStringAnchored(strings.TrimSpace(parts[0])+" &", W/2, 250, 0.5, 0.5)
			dc.DrawStringAnchored(strings.TrimSpace(parts[1]), W/2, 350, 0.5, 0.5)
		} else {
			dc.DrawStringAnchored(names, W/2, 300, 0.5, 0.5)
		}
	} else {
		dc.DrawStringAnchored(names, W/2, 300, 0.5, 0.5)
	}

	// Garis pemisah + tanggal/venue.
	dc.SetColor(accent)
	dc.SetLineWidth(2)
	dc.DrawLine(W/2-90, 420, W/2+90, 420)
	dc.Stroke()

	dc.SetFontFace(faceBody)
	dc.SetColor(muted)
	line := ""
	if ev := s.PrimaryEvent(); ev != nil {
		line = DateLong(ev.Date)
		if ev.Venue != "" {
			line += "  ·  " + ev.Venue
		}
	}
	if line == "" {
		line = "Save the Date"
	}
	// Potong bila terlalu panjang.
	if w, _ := dc.MeasureString(line); w > 1000 {
		for len(line) > 0 {
			line = line[:len(line)-1]
			if w2, _ := dc.MeasureString(line + "…"); w2 <= 1000 {
				line += "…"
				break
			}
		}
	}
	dc.DrawStringAnchored(line, W/2, 480, 0.5, 0.5)

	var buf bytes.Buffer
	if err := dc.EncodePNG(&buf); err != nil {
		return nil, fmt.Errorf("encode OG PNG: %w", err)
	}
	return buf.Bytes(), nil
}
