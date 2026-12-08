// Ornamen SVG per tema (matriks 40 tema §3 kolom motif & §5.1).
// Satu pita ornamen = satu SVG garis vektor (viewBox 360x30) yang memakai
// warna aksen token tema lewat variabel CSS — ganti tema = ganti warna
// tanpa menggambar ulang, sama seperti karakter. Ornamen tampil sebagai
// mahkota cover (dan penutup) undangan; density token mengatur kehadiran
// & kekayaannya: none = tidak ada, light = motif tengah saja, full =
// motif tengah + pengulangan/pita sisi.
//
// Batch tema 1 menggambar 5 set adat jangkar (paes, suntiang, ulos,
// mega-mendung, kamboja) + floral & siger (dua set yang sudah bernama di
// token tema lama) + modern sebagai fallback generik. Set lain yang
// sudah dinamai matriks (songket, tapis, dst.) jatuh ke "modern" sampai
// set aslinya digambar menyusul — fallback yang aman & direncanakan
// (matriks §4.4/§5.1), bukan ornamen yang salah tema.
package render

import (
	"fmt"
	"html/template"
	"strings"
)

// OrnamentSets adalah set ornamen yang sudah digambar renderer.
var OrnamentSets = map[string]bool{
	"paes": true, "suntiang": true, "ulos": true, "mega-mendung": true,
	"kamboja": true, "floral": true, "siger": true, "modern": true,
}

// OrnamentSVG membangun pita ornamen untuk satu set + density token.
// Set tak dikenal digambar sebagai "modern" (garis + wajik) agar tidak
// ada tema yang tampil dengan ornamen rusak/kosong tak disengaja.
func OrnamentSVG(set, density string) template.HTML {
	if density == "none" {
		return ""
	}
	if !OrnamentSets[set] {
		set = "modern"
	}
	full := density == "full"
	body := ornamentMotif(set, full)
	if body == "" {
		body = ornamentMotif("modern", full)
	}
	return template.HTML(`<svg class="ornament" viewBox="0 0 360 30" width="320" height="27" role="img" aria-hidden="true" focusable="false">` + body + `</svg>`)
}

// ornamentMotif menggambar isi SVG satu set. full=false menggambar varian
// ringan (motif tengah, tanpa pita sisi/pengulangan).
func ornamentMotif(set string, full bool) string {
	switch set {
	case "paes":
		return ornamentPaes(full)
	case "suntiang":
		return ornamentSuntiang(full)
	case "ulos":
		return ornamentUlos(full)
	case "mega-mendung":
		return ornamentMegaMendung(full)
	case "kamboja":
		return ornamentKamboja(full)
	case "floral":
		return ornamentFloral(full)
	case "siger":
		return ornamentSiger(full)
	default:
		return ornamentModern(full)
	}
}

// ornamentSides menggambar garis sisi kiri-kanan menuju motif tengah
// (dipakai varian full beberapa set).
func ornamentSides(x1, x2 int) string {
	return fmt.Sprintf(`<path d="M8 15 L%d 15 M%d 15 L352 15" stroke="var(--c-accent)" stroke-width="1.4" opacity="0.65"/>`, x1, x2)
}

// ornamentPaes: kawung — kelopak tumpang tindih simetris + spiral ukiran
// keraton di sisi (matriks: "lengkung simetris garis emas + ukiran
// keraton (spiral kawung abstrak)").
func ornamentPaes(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(138, 222))
		// Spiral ukiran di kedua sisi.
		for _, cx := range []int{112, 248} {
			fmt.Fprintf(&b, `<path d="M%d 15 a7 7 0 1 1 7 7 a5 5 0 1 0 5 -5" fill="none" stroke="var(--c-accent)" stroke-width="1.5"/>`, cx-7)
		}
	}
	// Kawung tengah: dua elips bersilangan + titik jantung.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.7"><ellipse cx="180" cy="15" rx="15" ry="8.5"/><ellipse cx="180" cy="15" rx="8.5" ry="13"/></g><circle cx="180" cy="15" r="2.6" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentSuntiang: busur bertingkat di tengah + gonjong (atap lancip
// ganda rumah gadang) di sisi (matriks: "busur bersusun" & "gonjong
// sebagai pembagi").
func ornamentSuntiang(full bool) string {
	var b strings.Builder
	if full {
		// Gonjong: dua puncak lancip per sisi.
		for _, base := range []int{52, 268} {
			fmt.Fprintf(&b, `<path d="M%d 24 L%d 8 L%d 24 M%d 24 L%d 12 L%d 24" fill="none" stroke="var(--c-accent)" stroke-width="1.6"/>`,
				base, base+12, base+24, base+6, base+12, base+18)
		}
		b.WriteString(ornamentSides(96, 264))
	}
	// Busur suntiang bersusun 3 di tengah.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.8" stroke-linecap="round">`)
	for _, r := range []int{9, 15, 21} {
		fmt.Fprintf(&b, `<path d="M%d 23 A %d %d 0 0 1 %d 23"/>`, 180-r, r, r, 180+r)
	}
	b.WriteString(`</g><path d="M156 25 L204 25" stroke="var(--c-accent)" stroke-width="1.8"/>`)
	return b.String()
}

// ornamentUlos: pita zigzag tenun + wajik bintang sadum (matriks:
// "garis zigzag & bintang tenun ulos sebagai border & pembagi").
func ornamentUlos(full bool) string {
	from, to := 120, 240
	if full {
		from, to = 16, 344
	}
	var b strings.Builder
	// Zigzag dua baris saling berhadapan (gigi tenun).
	var top, bot strings.Builder
	for x := from; x <= to; x += 14 {
		yTop, yBot := 6, 24
		if ((x-from)/14)%2 == 1 {
			yTop, yBot = 13, 17
		}
		fmt.Fprintf(&top, "L%d %d ", x, yTop)
		fmt.Fprintf(&bot, "L%d %d ", x, yBot)
	}
	fmt.Fprintf(&b, `<path d="M%d 6 %s" fill="none" stroke="var(--c-accent)" stroke-width="1.7"/>`, from, top.String())
	fmt.Fprintf(&b, `<path d="M%d 24 %s" fill="none" stroke="var(--c-accent)" stroke-width="1.7"/>`, from, bot.String())
	// Wajik bintang di tengah.
	b.WriteString(`<path d="M180 4 L188 15 L180 26 L172 15 Z" fill="var(--c-accent)"/><circle cx="180" cy="15" r="2.2" fill="var(--c-accent-text)"/>`)
	return b.String()
}

// ornamentMegaMendung: kontur awan berlapis 3 nada (matriks: "garis
// kontur bertumpuk 3–4 nada biru di tepi cover & pembagi"). Nada dibuat
// dari warna aksen dengan opacity bertingkat.
func ornamentMegaMendung(full bool) string {
	from, to := 96, 264
	if full {
		from, to = 24, 336
	}
	row := func(y int, opacity float64) string {
		var p strings.Builder
		fmt.Fprintf(&p, `<path d="M%d %d `, from, y)
		for x := from; x < to; x += 24 {
			p.WriteString("a 12 8 0 0 1 24 0 ")
		}
		fmt.Fprintf(&p, `" fill="none" stroke="var(--c-accent)" stroke-width="1.7" opacity="%.2f"/>`, opacity)
		return p.String()
	}
	return row(6, 0.45) + row(14, 0.7) + row(22, 1.0)
}

// ornamentKamboja: bunga kamboja 5 kelopak + sulur patra melingkar di
// sisi (matriks: "bunga kamboja 5 kelopak + lengkung patra Bali").
func ornamentKamboja(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(120, 240))
		// Sulur patra: spiral kecil di kedua sisi.
		for _, cx := range []int{96, 264} {
			fmt.Fprintf(&b, `<path d="M%d 15 a6 6 0 1 1 6 6 a4 4 0 1 0 4 -4" fill="none" stroke="var(--c-accent)" stroke-width="1.5"/>`, cx-6)
		}
		b.WriteString(`<g transform="translate(-34 0)">` + kambojaBandFlower(180, 15) + `</g><g transform="translate(34 0)">` + kambojaBandFlower(180, 15) + `</g>`)
	}
	b.WriteString(kambojaBandFlower(180, 15))
	return b.String()
}

// kambojaBandFlower menggambar satu kamboja di pita ornamen (skala pita,
// pusat 180,15 dalam koordinat lokal sebelum transform).
func kambojaBandFlower(cx, cy int) string {
	var b strings.Builder
	b.WriteString(`<g fill="#FFF9F2" stroke="var(--c-accent)" stroke-width="0.9">`)
	for _, p := range [][2]int{{0, -7}, {7, -2}, {4, 6}, {-4, 6}, {-7, -2}} {
		fmt.Fprintf(&b, `<ellipse cx="%d" cy="%d" rx="3.4" ry="5"/>`, cx+p[0], cy+p[1])
	}
	b.WriteString(`</g>`)
	fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="2.4" fill="var(--c-accent)"/>`, cx, cy)
	return b.String()
}

// ornamentFloral: sulur bergelombang + daun + bunga kecil (set warisan
// Arunika — rangkaian bunga garis).
func ornamentFloral(full bool) string {
	from, to := 104, 256
	if full {
		from, to = 24, 336
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<path d="M%d 15 Q %d 5 %d 15 T %d 15" fill="none" stroke="var(--c-accent)" stroke-width="1.6"/>`,
		from, from+(to-from)/4, from+(to-from)/2, to)
	// Daun di sepanjang sulur.
	for _, x := range []int{from + (to-from)/4, from + (to-from)/2, from + 3*(to-from)/4} {
		fmt.Fprintf(&b, `<ellipse cx="%d" cy="9" rx="5" ry="2.6" fill="var(--c-accent)" opacity="0.75" transform="rotate(-24 %d 9)"/>`, x, x)
	}
	// Bunga kecil di tengah: 5 titik kelopak + jantung.
	b.WriteString(`<g fill="var(--c-accent)">`)
	for _, p := range [][2]int{{180, 8}, {187, 13}, {184, 21}, {176, 21}, {173, 13}} {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="2.6"/>`, p[0], p[1])
	}
	b.WriteString(`</g><circle cx="180" cy="15" r="2" fill="var(--c-accent-text)"/>`)
	return b.String()
}

// ornamentSiger: deret puncak siger kecil + titik kembang goyang
// (set warisan Siger Emas, disederhanakan ke pita).
func ornamentSiger(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(96, 264))
	}
	b.WriteString(`<path d="M132 24 L140 8 L147 20 L153 5 L159 20 L165 5 L171 20 L177 8 L183 20 L189 5 L195 20 L201 5 L207 20 L213 8 L220 24 Q176 16 132 24 Z" fill="var(--c-accent)" opacity="0.9"/>`)
	b.WriteString(`<g fill="var(--c-accent)"><circle cx="153" cy="3" r="1.8"/><circle cx="189" cy="3" r="1.8"/><circle cx="205" cy="3" r="1.8"/></g>`)
	return b.String()
}

// ornamentModern: garis — wajik — garis. Fallback generik semua set
// yang belum digambar; juga wajah tema minimal.
func ornamentModern(full bool) string {
	var b strings.Builder
	x1, x2 := 96, 264
	if full {
		x1, x2 = 32, 328
	}
	fmt.Fprintf(&b, `<path d="M8 15 L%d 15 M%d 15 L352 15" stroke="var(--c-accent)" stroke-width="1.5"/>`, x1, x2)
	b.WriteString(`<path d="M180 6 L189 15 L180 24 L171 15 Z" fill="none" stroke="var(--c-accent)" stroke-width="1.7"/><circle cx="180" cy="15" r="2.2" fill="var(--c-accent)"/>`)
	return b.String()
}
