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
// token tema lama) + modern sebagai fallback generik. Batch tema 2
// melengkapi 27 set sisanya dari matriks §5.1 (songket, pinto-aceh,
// tapis, sulam, enggang, ondel, melati, anggrek, mawar, teratai, kamelia,
// flamboyan, bugenvil, dahlia, lavender, sakura, alamanda, ukiran, surat,
// kota, garis, bulan, geometri, merpati, cakram, mei-hua, kuas) — kini
// SEMUA set yang dirujuk token 40 tema tergambar asli; "modern" tinggal
// fallback pengaman untuk nama set asing di luar matriks.
package render

import (
	"fmt"
	"html/template"
	"math"
	"strings"
)

// OrnamentSets adalah set ornamen yang sudah digambar renderer —
// seluruh 34 set matriks §5.1 (batch 1: 7 set + modern; batch 2: 27 set).
var OrnamentSets = map[string]bool{
	"paes": true, "suntiang": true, "ulos": true, "mega-mendung": true,
	"kamboja": true, "floral": true, "siger": true, "modern": true,
	"songket": true, "pinto-aceh": true, "tapis": true, "sulam": true,
	"enggang": true, "ondel": true, "melati": true, "anggrek": true,
	"mawar": true, "teratai": true, "kamelia": true, "flamboyan": true,
	"bugenvil": true, "dahlia": true, "lavender": true, "sakura": true,
	"alamanda": true, "ukiran": true, "surat": true, "kota": true,
	"garis": true, "bulan": true, "geometri": true, "merpati": true,
	"cakram": true, "mei-hua": true, "kuas": true,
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

// OrnamentTileURI membangun data-URI SVG dari motif satu set ornamen
// untuk tekstur latar "motif" (diferensiasi tema v2, G5): pita ornamen
// diulang sebagai tile tipis di latar section. Berbeda dari OrnamentSVG
// (inline, memakai var(--c-accent) dari halaman), SVG di dalam url() CSS
// adalah dokumen terpisah yang TIDAK mewarisi variabel halaman — jadi
// SEMUA variabel warna motif diganti hex tema yang sebenarnya:
// var(--c-accent) → hexAccent dan var(--c-accent-text) → hexAccentText
// (detail kecil di set ulos/cakram/floral/sakura/surat; tanpa substitusi
// ini detailnya jatuh ke hitam bawaan SVG, temuan QA-T2-01). Hasilnya
// di-encode untuk url("..."). Kelompok motif dibungkus opacity rendah
// agar terbaca sebagai tekstur, bukan ornamen kedua. Set asing/kosong
// jatuh ke "modern" seperti OrnamentSVG; hex tak sah → "" (tanpa
// tekstur). Bila sesudah substitusi masih ada var(-- apa pun tersisa
// (motif masa depan memakai variabel baru), fungsi juga mengembalikan
// "" — tekstur hilang lebih aman daripada tekstur bocor variabel;
// invarian ini dikunci TestOrnamentTileURITanpaVariabelCSS.
func OrnamentTileURI(set, hexAccent, hexAccentText string) string {
	if !OrnamentSets[set] {
		set = "modern"
	}
	if !hexWarnaSah(hexAccent) || !hexWarnaSah(hexAccentText) {
		return ""
	}
	body := ornamentMotif(set, true)
	if body == "" {
		body = ornamentMotif("modern", true)
	}
	body = strings.ReplaceAll(body, "var(--c-accent-text)", hexAccentText)
	body = strings.ReplaceAll(body, "var(--c-accent)", hexAccent)
	if strings.Contains(body, "var(--") {
		return ""
	}
	svg := `<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 360 30'><g opacity='0.5'>` + body + `</g></svg>`
	enc := strings.NewReplacer(
		"%", "%25", "#", "%23", "<", "%3C", ">", "%3E", `"`, "%22",
	).Replace(svg)
	return `url("data:image/svg+xml,` + enc + `")`
}

// hexWarnaSah melaporkan apakah s berbentuk hex warna CSS "#RRGGBB".
func hexWarnaSah(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F') {
			return false
		}
	}
	return true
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
	case "songket":
		return ornamentSongket(full)
	case "pinto-aceh":
		return ornamentPintoAceh(full)
	case "tapis":
		return ornamentTapis(full)
	case "sulam":
		return ornamentSulam(full)
	case "enggang":
		return ornamentEnggang(full)
	case "ondel":
		return ornamentOndel(full)
	case "melati":
		return ornamentMelati(full)
	case "anggrek":
		return ornamentAnggrek(full)
	case "mawar":
		return ornamentMawar(full)
	case "teratai":
		return ornamentTeratai(full)
	case "kamelia":
		return ornamentKamelia(full)
	case "flamboyan":
		return ornamentFlamboyan(full)
	case "bugenvil":
		return ornamentBugenvil(full)
	case "dahlia":
		return ornamentDahlia(full)
	case "lavender":
		return ornamentLavender(full)
	case "sakura":
		return ornamentSakura(full)
	case "alamanda":
		return ornamentAlamanda(full)
	case "ukiran":
		return ornamentUkiran(full)
	case "surat":
		return ornamentSurat(full)
	case "kota":
		return ornamentKota(full)
	case "garis":
		return ornamentGaris(full)
	case "bulan":
		return ornamentBulan(full)
	case "geometri":
		return ornamentGeometri(full)
	case "merpati":
		return ornamentMerpati(full)
	case "cakram":
		return ornamentCakram(full)
	case "mei-hua":
		return ornamentMeiHua(full)
	case "kuas":
		return ornamentKuas(full)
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

// ---------- Batch tema 2: 27 set ornamen sisanya (matriks §5.1) ----------
// Semua digambar dari primitif garis yang sama gayanya dengan batch 1:
// pita 360x30, warna dari var(--c-accent), light = motif tengah saja,
// full = motif tengah + pengulangan/pita sisi.

// ornamentSongket: tumpal (segitiga berderet) + bunga tanjung di tengah
// (matriks: "motif tumpal + bunga tanjung garis emas khas songket").
func ornamentSongket(full bool) string {
	from, to := 132, 228
	if full {
		from, to = 16, 344
	}
	var b strings.Builder
	// Deret segitiga tumpal menghadap ke atas di sepanjang pita.
	var tri strings.Builder
	for x := from; x < to; x += 16 {
		fmt.Fprintf(&tri, "M%d 24 L%d 12 L%d 24 ", x, x+8, x+16)
	}
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="var(--c-accent)" stroke-width="1.6"/>`, tri.String())
	fmt.Fprintf(&b, `<path d="M%d 26 L%d 26" stroke="var(--c-accent)" stroke-width="1.4" opacity="0.65"/>`, from, to)
	// Bunga tanjung tengah: 4 kelopak runcing + jantung.
	b.WriteString(`<g fill="var(--c-accent)"><path d="M180 2 L183 11 L180 14 L177 11 Z"/><path d="M180 28 L183 19 L180 16 L177 19 Z"/><path d="M167 15 L176 12 L179 15 L176 18 Z"/><path d="M193 15 L184 12 L181 15 L184 18 Z"/></g><circle cx="180" cy="15" r="2.4" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentPintoAceh: sulur lengkung simetris + bulan sabit kecil di
// tengah atas (matriks: "sulur lengkung simetris Pinto Aceh + bulan
// sabit kecil, garis tunggal").
func ornamentPintoAceh(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(120, 240))
	}
	// Sulur simetris: gelombang keluar dari tengah + spiral ujung.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.6" stroke-linecap="round">`)
	b.WriteString(`<path d="M180 22 Q 150 8 128 18 Q 116 23 112 15"/><path d="M180 22 Q 210 8 232 18 Q 244 23 248 15"/>`)
	b.WriteString(`<path d="M112 15 a5 5 0 1 1 5 5 M248 15 a5 5 0 1 0 -5 5"/>`)
	b.WriteString(`</g>`)
	// Bulan sabit kecil di tengah atas + titik bintang.
	b.WriteString(`<path d="M186 4 A 8 8 0 1 0 186 14 A 6.5 6.5 0 1 1 186 4 Z" fill="var(--c-accent)"/><circle cx="180" cy="24" r="1.8" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentTapis: garis horizontal tapis + perahu jung disederhanakan di
// tengah (matriks: "garis horizontal tapis + motif perahu (jung) jadi
// pita geometris").
func ornamentTapis(full bool) string {
	from, to := 88, 272
	if full {
		from, to = 12, 348
	}
	var b strings.Builder
	// Tiga garis tenun horizontal; yang tengah terputus oleh perahu.
	fmt.Fprintf(&b, `<g stroke="var(--c-accent)" stroke-width="1.5"><path d="M%d 7 L%d 7 M%d 23 L%d 23" opacity="0.7"/><path d="M%d 15 L158 15 M202 15 L%d 15"/></g>`, from, to, from, to, from, to)
	// Jung: lambung lengkung + layar segitiga + tiang.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.7" stroke-linejoin="round"><path d="M162 21 L198 21 L190 27 L170 27 Z"/><path d="M180 20 L180 6"/><path d="M180 7 L192 19 L180 19 Z"/></g><circle cx="180" cy="3.4" r="1.7" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentSulam: sulur sulam berdaun (pucuk rebung lengkung) garis tipis
// (matriks: "sulur sulam berdaun garis tipis di sudut section").
func ornamentSulam(full bool) string {
	from, to := 116, 244
	if full {
		from, to = 24, 336
	}
	var b strings.Builder
	// Batang bergelombang halus + daun-daun kecil berselang.
	fmt.Fprintf(&b, `<path d="M%d 17 Q %d 8 %d 17 T %d 17" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`,
		from, from+(to-from)/4, from+(to-from)/2, to)
	for x := from + 14; x < to; x += 28 {
		fmt.Fprintf(&b, `<path d="M%d 15 Q %d 6 %d 8 Q %d 14 %d 15 Z" fill="var(--c-accent)" opacity="0.8"/>`, x, x+4, x+10, x+6, x+2)
	}
	// Pucuk rebung tengah: spiral tegak.
	b.WriteString(`<path d="M180 26 L180 16 a6 6 0 1 1 6 6 a4 4 0 1 0 -4 -4" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`)
	return b.String()
}

// ornamentEnggang: lengkung tanduk enggang simetris + batang garing
// (pohon kehidupan) di tengah (matriks: "lengkung tanduk enggang +
// batang garing disederhanakan jadi garis simetris tegas").
func ornamentEnggang(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(110, 250))
	}
	// Tanduk enggang: busur besar melengkung ke atas dari pangkal tengah,
	// ujungnya mengait ke dalam — digambar simetris kiri-kanan.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.9" stroke-linecap="round">`)
	b.WriteString(`<path d="M178 24 Q 128 26 118 10 Q 114 3 122 4 Q 128 5 127 11"/>`)
	b.WriteString(`<path d="M182 24 Q 232 26 242 10 Q 246 3 238 4 Q 232 5 233 11"/>`)
	b.WriteString(`</g>`)
	// Batang garing: batang tegak + cabang segitiga bertingkat.
	b.WriteString(`<g stroke="var(--c-accent)" stroke-width="1.8"><path d="M180 28 L180 8"/><path d="M180 13 L171 19 M180 13 L189 19 M180 19 L174 24 M180 19 L186 24"/></g><circle cx="180" cy="5" r="2.2" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentOndel: kembang kelapa (kipas hiasan kepala ondel-ondel) di
// tengah + gigi balang (segitiga berderet) di sisi (matriks: "kembang
// kelapa di atas cover + gigi balang sebagai pembagi ceria").
func ornamentOndel(full bool) string {
	var b strings.Builder
	if full {
		// Gigi balang: dua deret segitiga kecil di sisi kiri-kanan.
		for _, x := range []int{20, 44, 68, 268, 292, 316} {
			fmt.Fprintf(&b, `<path d="M%d 24 L%d 13 L%d 24 Z" fill="none" stroke="var(--c-accent)" stroke-width="1.5"/>`, x, x+9, x+18)
		}
		b.WriteString(ornamentSides(104, 256))
	}
	// Kembang kelapa: kipas garis-garis memancar dari pangkal bawah.
	b.WriteString(`<g stroke="var(--c-accent)" stroke-width="1.7" stroke-linecap="round">`)
	for _, dx := range []int{-26, -17, -8, 0, 8, 17, 26} {
		fmt.Fprintf(&b, `<path d="M180 26 L%d 6"/>`, 180+dx)
	}
	b.WriteString(`</g><path d="M168 26 Q180 20 192 26 L190 29 L170 29 Z" fill="var(--c-accent)"/>`)
	b.WriteString(`<g fill="var(--c-accent)"><circle cx="154" cy="5" r="1.9"/><circle cx="171" cy="3" r="1.9"/><circle cx="189" cy="3" r="1.9"/><circle cx="206" cy="5" r="1.9"/></g>`)
	return b.String()
}

// ornamentMelati: ronce melati — untai kuntum kecil berderet (matriks:
// "ronce melati vertikal, untai bunga kecil berderet"). Di pita: untaian
// titik kuntum menjuntai dari garis atas + bunga melati tengah.
func ornamentMelati(full bool) string {
	var b strings.Builder
	strand := func(x int, n int) {
		fmt.Fprintf(&b, `<path d="M%d 3 L%d %d" stroke="var(--c-accent)" stroke-width="0.9" opacity="0.6"/>`, x, x, 3+n*6)
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="2.5" fill="#FFFFFF" stroke="var(--c-accent)" stroke-width="0.9"/>`, x, 6+i*6)
		}
	}
	if full {
		fmt.Fprintf(&b, `<path d="M12 3 L348 3" stroke="var(--c-accent)" stroke-width="1" opacity="0.5"/>`)
		for _, x := range []int{52, 96, 264, 308} {
			strand(x, 3)
		}
		for _, x := range []int{140, 220} {
			strand(x, 2)
		}
	}
	// Bunga melati tengah: 5 kelopak putih + jantung aksen.
	b.WriteString(`<g fill="#FFFFFF" stroke="var(--c-accent)" stroke-width="1">`)
	for _, p := range [][2]int{{0, -6}, {6, -2}, {4, 5}, {-4, 5}, {-6, -2}} {
		fmt.Fprintf(&b, `<ellipse cx="%d" cy="%d" rx="3" ry="4.4"/>`, 180+p[0], 17+p[1])
	}
	b.WriteString(`</g><circle cx="180" cy="17" r="2.1" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentAnggrek: bunga anggrek bulan garis besar di tengah + tangkai
// lengkung berbunga kecil (matriks: "bunga anggrek bulan garis besar +
// tangkai lengkung sebagai pembagi").
func ornamentAnggrek(full bool) string {
	var b strings.Builder
	if full {
		// Tangkai lengkung keluar dari bunga ke dua sisi + kuntum kecil.
		b.WriteString(`<path d="M172 18 Q 110 2 62 12 M188 18 Q 250 2 298 12" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`)
		b.WriteString(`<g fill="var(--c-accent)"><circle cx="86" cy="6" r="2.6"/><circle cx="118" cy="4" r="2.2"/><circle cx="242" cy="4" r="2.2"/><circle cx="274" cy="6" r="2.6"/></g>`)
	}
	// Anggrek bulan: 3 kelopak atas lebar + 2 sayap + bibir (labellum).
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.7">`)
	b.WriteString(`<ellipse cx="168" cy="9" rx="6" ry="4" transform="rotate(-28 168 9)"/><ellipse cx="192" cy="9" rx="6" ry="4" transform="rotate(28 192 9)"/><ellipse cx="180" cy="7" rx="5" ry="4"/>`)
	b.WriteString(`<ellipse cx="169" cy="19" rx="6.4" ry="4.4" transform="rotate(24 169 19)"/><ellipse cx="191" cy="19" rx="6.4" ry="4.4" transform="rotate(-24 191 19)"/>`)
	b.WriteString(`</g><path d="M176 16 L184 16 L180 23 Z" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentMawar: mawar ukir (spiral konsentris) + daun berpasangan
// (matriks: "mawar ukir garis + daun berpasangan membingkai lengkung").
func ornamentMawar(full bool) string {
	var b strings.Builder
	rose := func(cx int) string {
		return fmt.Sprintf(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.6"><circle cx="%d" cy="14" r="9"/><path d="M%d 14 a5.5 5.5 0 1 1 5.5 5.5 a3.4 3.4 0 1 0 -3.4 -3.4"/></g>`, cx, cx-5)
	}
	if full {
		b.WriteString(ornamentSides(120, 240))
		// Daun berpasangan mengapit mawar tengah.
		for _, x := range []int{138, 204} {
			fmt.Fprintf(&b, `<path d="M%d 20 Q %d 10 %d 12 Q %d 19 %d 20 Z" fill="var(--c-accent)" opacity="0.8"/>`, x, x+8, x+17, x+9, x+2)
		}
		b.WriteString(`<g transform="translate(-104 3) scale(0.72)">` + rose(180) + `</g><g transform="translate(104 3) scale(0.72)">` + rose(180) + `</g>`)
	}
	b.WriteString(rose(180))
	return b.String()
}

// ornamentTeratai: teratai mekar + riak air konsentris (matriks:
// "teratai mekar + riak air garis lengkung konsentris").
func ornamentTeratai(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.3" opacity="0.65"><path d="M52 22 a10 6 0 0 1 20 0 M288 22 a10 6 0 0 1 20 0"/></g>`)
		b.WriteString(`<path d="M140 10 Q145 4 150 10 Q145 13 140 10 Z M210 10 Q215 4 220 10 Q215 13 210 10 Z" fill="var(--c-accent)" opacity="0.8"/>`)
	}
	// Teratai: kelopak tengah tegak + dua pasang kelopak menyamping.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.7" stroke-linejoin="round">`)
	b.WriteString(`<path d="M180 3 Q187 12 180 21 Q173 12 180 3 Z"/>`)
	b.WriteString(`<path d="M168 8 Q176 13 174 22 Q165 19 168 8 Z"/><path d="M192 8 Q184 13 186 22 Q195 19 192 8 Z"/>`)
	b.WriteString(`<path d="M158 14 Q168 17 170 24 Q160 24 158 14 Z"/><path d="M202 14 Q192 17 190 24 Q200 24 202 14 Z"/>`)
	b.WriteString(`</g>`)
	// Riak air: dua busur konsentris di bawah bunga.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.4" opacity="0.75"><path d="M158 26 a22 6 0 0 0 44 0"/><path d="M166 28.4 a14 4 0 0 0 28 0"/></g>`)
	return b.String()
}

// ornamentKamelia: kamelia berlapis di dalam bingkai oval tipis +
// kuncup di sisi (matriks: "kamelia berlapis garis halus + kuncup,
// dalam bingkai oval tipis").
func ornamentKamelia(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(126, 234))
		// Kuncup + daun di kedua sisi oval.
		for _, x := range []int{104, 244} {
			fmt.Fprintf(&b, `<path d="M%d 21 Q %d 10 %d 12 Q %d 20 %d 21 Z" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/><ellipse cx="%d" cy="10" rx="3.4" ry="5" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`, x, x+6, x+13, x+7, x+2, x+7)
		}
	}
	// Oval tipis + kamelia: dua lapis kelopak melingkar + jantung titik.
	b.WriteString(`<ellipse cx="180" cy="15" rx="26" ry="13.5" fill="none" stroke="var(--c-accent)" stroke-width="1.2" opacity="0.8"/>`)
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.5">`)
	for _, p := range [][2]int{{0, -7}, {6, -3}, {5, 5}, {-5, 5}, {-6, -3}} {
		fmt.Fprintf(&b, `<ellipse cx="%d" cy="%d" rx="4.4" ry="3.4"/>`, 180+p[0], 15+p[1])
	}
	b.WriteString(`</g><circle cx="180" cy="15" r="2.6" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentFlamboyan: payung bunga — gerombol bunga kecil rapat pada
// tangkai bercabang (matriks: "payung bunga flamboyan, gerombol bunga
// kecil rapat memenuhi sudut atas").
func ornamentFlamboyan(full bool) string {
	var b strings.Builder
	cluster := func(cx, cy int) string {
		var c strings.Builder
		for _, p := range [][2]int{{0, 0}, {-8, 3}, {8, 3}, {-5, -5}, {5, -5}, {0, 7}, {-11, -2}, {11, -2}} {
			fmt.Fprintf(&c, `<circle cx="%d" cy="%d" r="2.7" fill="var(--c-accent)" opacity="0.9"/>`, cx+p[0], cy+p[1])
		}
		return c.String()
	}
	if full {
		// Tangkai payung melengkung dari pangkal tengah ke tiga gerombol.
		b.WriteString(`<path d="M180 28 Q 120 20 84 12 M180 28 Q 180 16 180 10 M180 28 Q 240 20 276 12" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`)
		b.WriteString(cluster(84, 10))
		b.WriteString(cluster(276, 10))
	}
	b.WriteString(cluster(180, 11))
	return b.String()
}

// ornamentBugenvil: rambatan bugenvil — sulur menjuntai dengan gerombol
// braktea segitiga (matriks: "rambatan bugenvil bergerombol menjuntai
// dari tepi atas").
func ornamentBugenvil(full bool) string {
	var b strings.Builder
	bract := func(cx, cy int) string {
		return fmt.Sprintf(`<g fill="var(--c-accent)" opacity="0.9"><path d="M%d %d L%d %d L%d %d Z"/><path d="M%d %d L%d %d L%d %d Z" opacity="0.7"/></g>`,
			cx, cy-5, cx+5, cy+3, cx-5, cy+3, cx-4, cy+1, cx+1, cy-6, cx+6, cy+1)
	}
	if full {
		b.WriteString(`<path d="M16 4 Q 120 16 180 10 Q 250 3 344 10" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`)
		for _, x := range []int{52, 104, 256, 308} {
			b.WriteString(bract(x, 12))
		}
		for _, x := range []int{140, 220} {
			b.WriteString(bract(x, 16))
		}
	} else {
		b.WriteString(`<path d="M120 5 Q 180 13 240 5" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`)
		b.WriteString(bract(150, 13))
		b.WriteString(bract(210, 13))
	}
	b.WriteString(bract(180, 17))
	return b.String()
}

// ornamentDahlia: dahlia berlapis kelopak rapat memancar (matriks:
// "dahlia berlapis kelopak rapat sebagai ornamen pahlawan cover").
func ornamentDahlia(full bool) string {
	var b strings.Builder
	dahlia := func(cx, cy, r int) string {
		var d strings.Builder
		// Dua lapis kelopak runcing memancar dari jantung.
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4
			x := cx + int(float64(r)*math.Cos(ang))
			y := cy + int(float64(r)*math.Sin(ang)*0.62)
			fmt.Fprintf(&d, `<path d="M%d %d L%d %d L%d %d Z" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`,
				cx+int(float64(r)*0.42*math.Cos(ang+0.39)), cy+int(float64(r)*0.42*math.Sin(ang+0.39)*0.62), x, y,
				cx+int(float64(r)*0.42*math.Cos(ang-0.39)), cy+int(float64(r)*0.42*math.Sin(ang-0.39)*0.62))
		}
		fmt.Fprintf(&d, `<circle cx="%d" cy="%d" r="2.4" fill="var(--c-accent)"/>`, cx, cy)
		return d.String()
	}
	if full {
		b.WriteString(ornamentSides(128, 232))
		b.WriteString(`<g transform="translate(-118 4) scale(0.66)">` + dahlia(180, 15, 13) + `</g><g transform="translate(118 4) scale(0.66)">` + dahlia(180, 15, 13) + `</g>`)
	}
	b.WriteString(dahlia(180, 15, 13))
	return b.String()
}

// ornamentLavender: tangkai lavender tegak berderet — garis batang +
// titik kuntum bertumpuk di ujung (matriks: "tangkai lavender tegak
// berderet di tepi bawah").
func ornamentLavender(full bool) string {
	from, to, step := 156, 204, 16
	if full {
		from, to, step = 60, 300, 20
	}
	var b strings.Builder
	for x := from; x <= to; x += step {
		h := 12
		if x == 180 || (full && x == 180) {
			h = 15
		}
		fmt.Fprintf(&b, `<path d="M%d 28 L%d %d" stroke="var(--c-accent)" stroke-width="1.3"/>`, x, x, 28-h)
		// Kuntum: titik-titik berselang di sepanjang ujung tangkai.
		for i := 0; i < 4; i++ {
			side := 2
			if i%2 == 1 {
				side = -2
			}
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="2" fill="var(--c-accent)" opacity="0.9"/>`, x+side, 26-h+i*3)
		}
	}
	return b.String()
}

// ornamentSakura: ranting lengkung + kelopak sakura tersebar hemat
// (matriks: "kelopak sakura tersebar hemat + ranting lengkung di sudut").
func ornamentSakura(full bool) string {
	var b strings.Builder
	petal := func(cx, cy int, rot int) string {
		return fmt.Sprintf(`<path d="M%d %d Q %d %d %d %d Q %d %d %d %d Z" fill="var(--c-accent)" opacity="0.85" transform="rotate(%d %d %d)"/>`,
			cx, cy-5, cx+4, cy-2, cx+2, cy+4, cx, cy+2, cx-2, cy+4, rot, cx, cy)
	}
	// Ranting lengkung dari kiri ke tengah.
	b.WriteString(`<path d="M104 26 Q 150 8 196 12" fill="none" stroke="var(--c-accent)" stroke-width="1.6"/>`)
	b.WriteString(`<path d="M140 16 Q 146 10 154 9" fill="none" stroke="var(--c-accent)" stroke-width="1.2"/>`)
	// Bunga sakura utuh kecil di ranting: 5 kelopak melingkar.
	b.WriteString(`<g fill="var(--c-accent)">`)
	for _, p := range [][2]int{{118, 17}, {128, 13}, {131, 22}, {122, 26}, {114, 23}} {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="3"/>`, p[0], p[1])
	}
	b.WriteString(`</g><circle cx="122" cy="20" r="1.8" fill="var(--c-accent-text)"/>`)
	// Kelopak lepas tersebar.
	b.WriteString(petal(216, 10, 24))
	b.WriteString(petal(238, 20, -18))
	if full {
		b.WriteString(petal(268, 8, 40))
		b.WriteString(petal(292, 18, -32))
		b.WriteString(petal(84, 12, 12))
	}
	return b.String()
}

// ornamentAlamanda: bunga terompet alamanda + sulur melingkar (matriks:
// "bunga terompet alamanda garis + sulur melingkar mengikuti lengkung").
func ornamentAlamanda(full bool) string {
	var b strings.Builder
	trumpet := func(cx int) string {
		return fmt.Sprintf(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.6" stroke-linejoin="round"><path d="M%d 20 L%d 10 L%d 6 M%d 20 L%d 10 L%d 6 M%d 20 L%d 8" /><path d="M%d 6 Q %d 3 %d 6" /></g><path d="M%d 20 L%d 25" stroke="var(--c-accent)" stroke-width="1.6"/>`,
			cx, cx-3, cx-8, cx, cx+3, cx+8, cx, cx, cx-8, cx, cx+8, cx, cx+4)
	}
	if full {
		// Sulur melingkar menyambung dua bunga di sisi.
		b.WriteString(`<path d="M96 22 Q 138 6 168 18 M192 18 Q 222 6 264 22" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`)
		b.WriteString(`<path d="M96 22 a6 6 0 1 1 6 -6 M264 22 a6 6 0 1 0 -6 -6" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`)
		b.WriteString(`<g transform="translate(-84 2)">` + trumpet(180) + `</g><g transform="translate(84 2)">` + trumpet(180) + `</g>`)
	}
	b.WriteString(trumpet(180))
	return b.String()
}

// ornamentUkiran: bingkai lengkung dobel + ukiran bunga garis tipis
// (matriks: "bingkai lengkung dobel + ukiran bunga garis tipis; rasa
// undangan cetak lama" — dipakai Kala Rindu light & Puspa Kirana full).
func ornamentUkiran(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(118, 242))
		// Sulur ukiran kecil di kedua sisi busur.
		for _, cx := range []int{98, 262} {
			fmt.Fprintf(&b, `<path d="M%d 20 a6 6 0 1 1 6 6 a3.6 3.6 0 1 0 3.6 -3.6" fill="none" stroke="var(--c-accent)" stroke-width="1.3"/>`, cx-6)
		}
	}
	// Busur dobel konsentris + bunga kecil di puncak.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)"><path d="M138 25 A 42 17 0 0 1 222 25" stroke-width="1.6"/><path d="M146 25 A 34 12.5 0 0 1 214 25" stroke-width="1.1" opacity="0.75"/></g>`)
	b.WriteString(`<g fill="var(--c-accent)"><circle cx="180" cy="5.4" r="2.6"/><circle cx="173" cy="8" r="1.9"/><circle cx="187" cy="8" r="1.9"/></g>`)
	return b.String()
}

// ornamentSurat: bingkai surat dobel tipis + segel lilin di tengah
// (matriks: "bingkai surat dobel tipis + segel lilin (lingkaran aksen)
// di cover; editorial kertas gading").
func ornamentSurat(full bool) string {
	from, to := 108, 252
	if full {
		from, to = 28, 332
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<g stroke="var(--c-accent)"><path d="M%d 11 L158 11 M202 11 L%d 11 M%d 19 L158 19 M202 19 L%d 19" stroke-width="1.1" opacity="0.8"/></g>`, from, to, from, to)
	// Segel lilin: lingkaran aksen padat + bintang ukir accentText.
	b.WriteString(`<circle cx="180" cy="15" r="10" fill="var(--c-accent)"/><circle cx="180" cy="15" r="7.4" fill="none" stroke="var(--c-accent-text)" stroke-width="1" opacity="0.85"/>`)
	b.WriteString(`<path d="M180 10.6 L181.3 13.7 L184.4 13.8 L181.9 15.6 L182.8 18.6 L180 16.9 L177.2 18.6 L178.1 15.6 L175.6 13.8 L178.7 13.7 Z" fill="var(--c-accent-text)"/>`)
	return b.String()
}

// ornamentKota: grid blok kota abstrak — persegi bertingkat seperti
// skyline (matriks: "grid blok kota abstrak (persegi bertingkat) di
// panel belah; ruang kosong luas, tanpa script").
func ornamentKota(full bool) string {
	blocks := [][3]int{{156, 14, 10}, {168, 9, 15}, {186, 12, 12}, {200, 7, 17}}
	if full {
		blocks = [][3]int{{64, 16, 8}, {80, 11, 13}, {98, 18, 6}, {156, 14, 10}, {168, 9, 15}, {186, 12, 12}, {200, 7, 17}, {246, 15, 9}, {262, 10, 14}, {280, 17, 7}}
	}
	var b strings.Builder
	for _, bl := range blocks {
		x, top, w := bl[0], bl[1], bl[2]
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`, x, top, w, 24-top)
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="1.1" fill="var(--c-accent)"/>`, x+w/2, top+4)
	}
	b.WriteString(`<path d="M8 24 L352 24" stroke="var(--c-accent)" stroke-width="1.2" opacity="0.6"/>`)
	return b.String()
}

// ornamentGaris: dua garis sejajar tipis (diagonal kaca) + blok warna
// datar (matriks Teras Kaca: "garis diagonal kaca + blok warna datar;
// arsitektural & bersih". Ruang Hening memakai density none → kosong).
func ornamentGaris(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(`<path d="M24 24 L150 6 M36 26 L162 8" stroke="var(--c-accent)" stroke-width="1.3"/><path d="M198 22 L324 4 M210 24 L336 6" stroke="var(--c-accent)" stroke-width="1.3"/>`)
	} else {
		b.WriteString(`<path d="M118 22 L196 8 M130 24 L208 10" stroke="var(--c-accent)" stroke-width="1.3"/>`)
	}
	b.WriteString(`<rect x="168" y="11" width="24" height="9" fill="var(--c-accent)" opacity="0.85"/>`)
	return b.String()
}

// ornamentBulan: bulan sabit + bintang (matriks Larut Malam) — varian
// full (Fitri Kembali) menambah rantai ketupat anyaman di sisi.
func ornamentBulan(full bool) string {
	var b strings.Builder
	if full {
		// Rantai ketupat: wajik-wajik kecil berderet + garis anyaman.
		for _, x := range []int{36, 62, 88, 246, 272, 298} {
			fmt.Fprintf(&b, `<path d="M%d 8 L%d 15 L%d 22 L%d 15 Z" fill="none" stroke="var(--c-accent)" stroke-width="1.4"/>`, x, x+9, x, x-9)
		}
		b.WriteString(`<path d="M16 15 L136 15 M224 15 L344 15" stroke="var(--c-accent)" stroke-width="1" opacity="0.55"/>`)
	}
	// Bulan sabit + bintang empat sisi di tengah.
	b.WriteString(`<path d="M192 3 A 12.5 12.5 0 1 0 192 27 A 10 10 0 1 1 192 3 Z" fill="var(--c-accent)"/>`)
	b.WriteString(`<path d="M206 8 L207.8 12.2 L212 14 L207.8 15.8 L206 20 L204.2 15.8 L200 14 L204.2 12.2 Z" fill="var(--c-accent)"/>`)
	if !full {
		b.WriteString(`<g fill="var(--c-accent)"><circle cx="140" cy="9" r="1.5"/><circle cx="122" cy="19" r="1.2"/><circle cx="238" cy="21" r="1.3"/></g>`)
	}
	return b.String()
}

// ornamentGeometri: bintang geometris 8 sudut + lengkung mihrab
// (matriks Nur Cahaya); varian full (Taman Syukur) = roset rapat +
// lengkung kubah di sisi.
func ornamentGeometri(full bool) string {
	var b strings.Builder
	star := func(cx, cy, r int) string {
		return fmt.Sprintf(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.5"><rect x="%d" y="%d" width="%d" height="%d"/><rect x="%d" y="%d" width="%d" height="%d" transform="rotate(45 %d %d)"/></g><circle cx="%d" cy="%d" r="1.9" fill="var(--c-accent)"/>`,
			cx-r, cy-r, 2*r, 2*r, cx-r, cy-r, 2*r, 2*r, cx, cy, cx, cy)
	}
	if full {
		// Lengkung kubah (busur runcing) mengapit roset tengah.
		for _, cx := range []int{104, 256} {
			fmt.Fprintf(&b, `<path d="M%d 26 L%d 14 Q %d 4 %d 14 L%d 26" fill="none" stroke="var(--c-accent)" stroke-width="1.5"/>`, cx-13, cx-13, cx, cx+13, cx+13)
		}
		b.WriteString(ornamentSides(140, 220))
	}
	b.WriteString(star(180, 15, 10))
	// Lengkung mihrab kecil membingkai bintang dari bawah.
	b.WriteString(`<path d="M162 27 Q 180 20 198 27" fill="none" stroke="var(--c-accent)" stroke-width="1.3" opacity="0.8"/>`)
	return b.String()
}

// ornamentMerpati: merpati garis membawa ranting zaitun + lingkaran
// cahaya tipis (matriks: "merpati garis tunggal + ranting zaitun +
// lingkaran cahaya tipis"). Siluet merpati menyamping di tengah pita.
func ornamentMerpati(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(128, 232))
	}
	// Lingkaran cahaya tipis di belakang merpati.
	b.WriteString(`<circle cx="180" cy="15" r="13" fill="none" stroke="var(--c-accent)" stroke-width="1" opacity="0.55"/>`)
	// Badan merpati: satu garis lengkung badan-perut, sayap terangkat,
	// ekor menyebar, kepala + paruh kecil memegang ranting.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.7" stroke-linecap="round">`)
	b.WriteString(`<path d="M158 20 Q 168 26 184 24 Q 196 22 200 15"/>`) // perut → dada → leher
	b.WriteString(`<path d="M200 15 Q 204 10 208 11"/>`)                 // kepala
	b.WriteString(`<path d="M170 19 Q 172 6 184 4 Q 188 12 184 18"/>`)   // sayap terangkat
	b.WriteString(`<path d="M158 20 L146 14 M158 21 L148 22"/>`)         // ekor
	b.WriteString(`</g>`)
	b.WriteString(`<circle cx="203.4" cy="12.4" r="1" fill="var(--c-accent)"/>`)                                             // mata
	b.WriteString(`<path d="M208 12 L215 14 M212 10 L214 15 M209 15 L213 18" stroke="var(--c-accent)" stroke-width="1.2"/>`) // ranting zaitun di paruh
	return b.String()
}

// ornamentCakram: lingkaran alur piringan hitam konsentris + label
// aksen (matriks Piringan Hitam); varian light (Djakarta Tempo)
// mengecilkan cakram & menambah bintang poster tempo dulu.
func ornamentCakram(full bool) string {
	var b strings.Builder
	if full {
		b.WriteString(ornamentSides(120, 240))
		b.WriteString(`<g fill="none" stroke="var(--c-accent)"><circle cx="180" cy="15" r="13.5" stroke-width="1.5"/><circle cx="180" cy="15" r="10.5" stroke-width="0.9" opacity="0.75"/><circle cx="180" cy="15" r="7.5" stroke-width="0.9" opacity="0.55"/></g>`)
		b.WriteString(`<circle cx="180" cy="15" r="4.4" fill="var(--c-accent)"/><circle cx="180" cy="15" r="1.2" fill="var(--c-accent-text)"/>`)
		return b.String()
	}
	// Light: cakram kecil kiri-tengah + blok miring & bintang poster.
	b.WriteString(`<g fill="none" stroke="var(--c-accent)"><circle cx="156" cy="15" r="10" stroke-width="1.4"/><circle cx="156" cy="15" r="6.8" stroke-width="0.9" opacity="0.7"/></g><circle cx="156" cy="15" r="3.2" fill="var(--c-accent)"/>`)
	b.WriteString(`<path d="M186 22 L236 8" stroke="var(--c-accent)" stroke-width="2.2"/><path d="M190 26 L228 15" stroke="var(--c-accent)" stroke-width="1.1" opacity="0.7"/>`)
	b.WriteString(`<path d="M252 7 L253.6 11.4 L258 11.6 L254.6 14.4 L255.8 18.8 L252 16.2 L248.2 18.8 L249.4 14.4 L246 11.6 L250.4 11.4 Z" fill="var(--c-accent)"/>`)
	return b.String()
}

// ornamentMeiHua: bunga mei hua di ranting + lampion garis sederhana
// (matriks: "bunga mei hua di ranting sudut + lampion garis; merah-emas
// khas Imlek").
func ornamentMeiHua(full bool) string {
	var b strings.Builder
	blossom := func(cx, cy int) string {
		var s strings.Builder
		s.WriteString(`<g fill="none" stroke="var(--c-accent)" stroke-width="1.5">`)
		for _, p := range [][2]int{{0, -5}, {5, -2}, {3, 4}, {-3, 4}, {-5, -2}} {
			fmt.Fprintf(&s, `<circle cx="%d" cy="%d" r="3.4"/>`, cx+p[0], cy+p[1])
		}
		s.WriteString(`</g>`)
		fmt.Fprintf(&s, `<circle cx="%d" cy="%d" r="1.7" fill="var(--c-accent)"/>`, cx, cy)
		return s.String()
	}
	// Ranting diagonal melintasi pita.
	b.WriteString(`<path d="M96 27 Q 180 6 264 24" fill="none" stroke="var(--c-accent)" stroke-width="1.7"/>`)
	b.WriteString(`<path d="M150 15 Q 156 9 164 8" fill="none" stroke="var(--c-accent)" stroke-width="1.2"/>`)
	b.WriteString(blossom(128, 16))
	b.WriteString(blossom(196, 10))
	if full {
		b.WriteString(blossom(238, 19))
		// Lampion garis menggantung di kedua ujung.
		for _, x := range []int{52, 308} {
			fmt.Fprintf(&b, `<path d="M%d 2 L%d 6" stroke="var(--c-accent)" stroke-width="1.2"/><ellipse cx="%d" cy="13" rx="7" ry="6.4" fill="none" stroke="var(--c-accent)" stroke-width="1.5"/><path d="M%d 7 L%d 19 M%d 8.4 L%d 17.6 M%d 8.4 L%d 17.6" stroke="var(--c-accent)" stroke-width="0.8" opacity="0.7"/><path d="M%d 19.4 L%d 24 M%d 19.4 L%d 24 M%d 19.4 L%d 24" stroke="var(--c-accent)" stroke-width="1"/>`, x, x, x, x, x, x-3, x-3, x+3, x+3, x, x-3, x, x, x, x+3)
		}
	}
	return b.String()
}

// ornamentKuas: sapuan kuas — satu path organik tepi tak rata warna
// aksen (matriks: "sapuan kuas, bentuk organik tepi tak rata, satu path
// SVG, warna senja sebagai latar judul").
func ornamentKuas(full bool) string {
	var b strings.Builder
	// Sapuan utama: melebar di kiri, menipis bergerigi ke kanan.
	b.WriteString(`<path d="M96 13 Q 130 5 176 8 Q 226 11 262 14 Q 230 15 224 17 Q 246 18 258 20 Q 210 25 160 23 Q 116 21 96 17 Q 90 15 96 13 Z" fill="var(--c-accent)" opacity="0.88"/>`)
	if full {
		// Sapuan pendamping tipis + titik cipratan.
		b.WriteString(`<path d="M120 25 Q 170 21 226 24 Q 180 28 128 27 Q 118 26 120 25 Z" fill="var(--c-accent)" opacity="0.5"/>`)
		b.WriteString(`<g fill="var(--c-accent)"><circle cx="276" cy="12" r="1.8"/><circle cx="286" cy="17" r="1.3"/><circle cx="84" cy="10" r="1.4"/></g>`)
	}
	return b.String()
}
