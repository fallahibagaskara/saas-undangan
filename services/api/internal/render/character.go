// Karakter animasi SVG (design-references-and-motion §2A).
// Satu komposisi pasangan = satu SVG berlapis dengan grup bernama tetap;
// pose dipilih lewat atribut data-pose dan digerakkan CSS di halaman
// (hanya transform/opacity — compositor-only). Warna memakai variabel CSS
// dari token tema (--c-accent, --c-ink, --c-surface) sehingga ganti tema =
// ganti warna karakter tanpa menggambar ulang. SVG ini murni dekoratif
// (aria-hidden) dan TIDAK membawa informasi (nama/tanggal selalu teks HTML).
package render

import (
	"fmt"
	"html/template"
	"strings"
)

// CharacterPoses adalah pose yang dikenal renderer.
var CharacterPoses = map[string]bool{
	"sapa": true, "sembah": true, "berdua": true, "tunjuk": true,
	"berjalan": true, "beri": true, "senyum": true, "dadah": true,
}

// CharacterAttires adalah set busana yang digambar renderer.
// Batch tema 1 (matriks 40 tema §5.2 + dokumen gerak §2A.4): enam set baru
// — paes, suntiang, ulos, bali, muslim, klasik-eropa — di atas rig & pose
// yang sama dengan siger/modern. Tema adat lain yang belum punya set
// sendiri (songket, tapis, enggang, ondel, mega-mendung) memakai "modern"
// sebagai fallback aman sampai set-nya digambar menyusul (matriks §6.4).
var CharacterAttires = map[string]bool{
	"siger": true, "modern": true,
	"paes": true, "suntiang": true, "ulos": true, "bali": true,
	"muslim": true, "klasik-eropa": true,
}

// CharacterAttire memetakan slug tema ke set busana karakternya.
func CharacterAttire(themeSlug string) string {
	switch themeSlug {
	case "siger-emas":
		return "siger"
	case "paes-ageng":
		return "paes"
	case "suntiang-gadang":
		return "suntiang"
	case "ulos-hangoluan":
		return "ulos"
	case "kamboja-bali":
		return "bali"
	case "pinto-aceh", "sulam-melayu", "sekar-arum", "melati-putih",
		"nur-cahaya", "taman-syukur", "fitri-kembali":
		return "muslim"
	case "mawar-gading", "kamelia-putih", "kala-rindu", "puspa-kirana",
		"surat-gading":
		return "klasik-eropa"
	default:
		return "modern"
	}
}

// CharacterSizePx memetakan ukuran editor (kecil/sedang/besar) ke tinggi px.
func CharacterSizePx(size string) int {
	switch size {
	case "kecil":
		return 96
	case "besar":
		return 208
	default:
		return 144
	}
}

// CharacterSVG membangun satu komposisi pasangan animasi.
// pose: sapa|sembah|berdua|tunjuk|berjalan|beri|senyum|dadah
// attire: siger|modern|paes|suntiang|ulos|bali|muslim|klasik-eropa
// size: kecil|sedang|besar
// Semua string di sini KONSTANTA internal — tidak ada input user yang
// masuk ke SVG (Rizky v2 §6: SVG platform buatan sendiri, ter-sanitasi).
func CharacterSVG(pose, attire, size string) template.HTML {
	if !CharacterPoses[pose] {
		pose = "berdua"
	}
	if !CharacterAttires[attire] {
		attire = "modern"
	}
	h := CharacterSizePx(size)

	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="char" data-pose="%s" data-attire="%s" width="220" height="260" viewBox="0 0 220 260" role="img" aria-hidden="true" style="height:%dpx;width:auto">`, pose, attire, h)
	b.WriteString(`<g class="char-shadow"><ellipse cx="110" cy="248" rx="72" ry="8" fill="var(--c-muted)" opacity="0.25"/></g>`)
	b.WriteString(groomSVG(attire))
	b.WriteString(brideSVG(attire))
	// Telapak sembah & amplop: hanya tampil pada pose terkait (CSS).
	b.WriteString(`<g class="char-palms"><ellipse cx="104" cy="128" rx="7" ry="11" fill="#EBC49A"/><ellipse cx="116" cy="128" rx="7" ry="11" fill="#EBC49A"/></g>`)
	b.WriteString(`<g class="char-envelope"><rect x="98" y="118" width="24" height="16" rx="2" fill="var(--c-accent)"/><path d="M98 120 L110 130 L122 120" fill="none" stroke="var(--c-accent-text)" stroke-width="1.5"/></g>`)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// groomBodyFill adalah warna badan pengantin pria per set busana.
// paes = beskap hitam beludru & suntiang = baju kurung marun (dokumen
// gerak §2A.4); set lain memakai tinta token seperti sebelumnya.
func groomBodyFill(attire string) string {
	switch attire {
	case "paes":
		return "#171310"
	case "suntiang":
		return "#7A2230"
	default:
		return "var(--c-ink)"
	}
}

// groomSVG menggambar pengantin pria (kiri). Lengan adalah garis tebal
// dengan transform-origin bahu (CSS: transform-box fill-box).
func groomSVG(attire string) string {
	fill := groomBodyFill(attire)
	var b strings.Builder
	b.WriteString(`<g class="groom">`)
	// Ekor jas (klasik-eropa) digambar di belakang badan.
	if attire == "klasik-eropa" {
		b.WriteString(`<path d="M50 190 L64 190 L60 226 L48 226 Z" fill="var(--c-ink)"/><path d="M86 190 L100 190 L102 226 L90 226 Z" fill="var(--c-ink)"/>`)
	}
	// Badan beskap/jas.
	fmt.Fprintf(&b, `<path class="char-body" d="M52 86 L98 86 L104 196 L46 196 Z" fill="%s"/>`, fill)
	b.WriteString(`<path d="M75 86 L75 196" stroke="var(--c-accent)" stroke-width="2" opacity="0.7"/>`)
	switch attire {
	case "paes":
		// Kancing emas prada di garis tengah beskap.
		b.WriteString(`<g fill="var(--c-accent)"><circle cx="75" cy="112" r="2.2"/><circle cx="75" cy="134" r="2.2"/><circle cx="75" cy="156" r="2.2"/></g>`)
	case "muslim":
		// Kemeja putih di balik jas koko.
		b.WriteString(`<path d="M68 86 L82 86 L75 106 Z" fill="#FFF9F2"/>`)
	case "klasik-eropa":
		// Kemeja putih + dasi kupu-kupu.
		b.WriteString(`<path d="M67 86 L83 86 L75 112 Z" fill="#FFF9F2"/><path d="M75 92 L67 87 L67 97 Z M75 92 L83 87 L83 97 Z" fill="#26221A"/><circle cx="75" cy="92" r="2" fill="#26221A"/>`)
	case "ulos":
		// Selempang ulos diagonal: pita aksen + garis tenun.
		b.WriteString(`<g class="char-ulos"><path d="M56 92 L70 92 L102 182 L88 186 Z" fill="var(--c-accent)"/><path d="M61 94 L95 180 M67 94 L100 178" stroke="#FFF9F2" stroke-width="1.6"/><path d="M64 120 L84 116 L90 132 L72 136 Z" fill="none" stroke="var(--c-accent-text)" stroke-width="1.4"/></g>`)
	}
	// Keris di pinggang (siger, paes, bali).
	if attire == "siger" || attire == "paes" || attire == "bali" {
		b.WriteString(`<g class="char-keris"><path d="M96 150 L112 168 L108 172 L94 156 Z" fill="var(--c-accent)"/><circle cx="95" cy="151" r="3" fill="var(--c-accent)"/></g>`)
	}
	// Lengan kiri (luar) & kanan (dalam) mengikuti warna badan.
	fmt.Fprintf(&b, `<g class="arm arm-l"><path d="M56 92 L50 148" stroke="%s" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="50" cy="150" r="5" fill="#EBC49A"/></g>`, fill)
	fmt.Fprintf(&b, `<g class="arm arm-r"><path d="M94 92 L100 148" stroke="%s" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="100" cy="150" r="5" fill="#EBC49A"/></g>`, fill)
	// Kepala + penutup kepala per busana.
	b.WriteString(`<g class="head"><circle cx="75" cy="58" r="17" fill="#EBC49A"/>`)
	b.WriteString(`<circle cx="69" cy="56" r="1.8" fill="#3B2413"/><circle cx="81" cy="56" r="1.8" fill="#3B2413"/>`)
	b.WriteString(`<path d="M68 64 Q75 68 82 64" stroke="#B4552D" stroke-width="1.6" fill="none" stroke-linecap="round"/>`)
	switch attire {
	case "siger":
		// Iket: pita kepala + simpul tengah.
		b.WriteString(`<path d="M58 52 Q75 40 92 52 L92 46 Q75 34 58 46 Z" fill="var(--c-accent)"/><circle cx="75" cy="42" r="3" fill="var(--c-accent-text)"/>`)
	case "paes":
		// Blangkon: lilitan kain gelap + mondolan (tonjolan belakang).
		b.WriteString(`<path d="M57 54 Q56 36 75 36 Q94 36 93 54 Q84 45 75 45 Q66 45 57 54 Z" fill="#241B14"/><ellipse cx="58" cy="46" rx="5" ry="8" fill="#241B14"/><path d="M60 44 Q75 36 90 44" stroke="var(--c-accent)" stroke-width="1.6" fill="none"/>`)
	case "suntiang":
		// Saluak: ikat kepala lipat marun dengan ujung tegak.
		b.WriteString(`<path d="M58 54 Q58 38 72 36 L90 30 L88 44 Q94 46 92 54 Q75 45 58 54 Z" fill="#7A2230"/><path d="M60 47 Q75 40 90 47" stroke="var(--c-accent)" stroke-width="1.8" fill="none"/>`)
	case "ulos":
		// Ikat kepala ulos: pita aksen bergaris + puncak tengah.
		b.WriteString(`<path d="M58 52 Q75 40 92 52 L92 45 Q75 33 58 45 Z" fill="var(--c-accent)"/><path d="M61 47 Q75 38 89 47" stroke="#FFF9F2" stroke-width="1.6" fill="none"/><path d="M75 33 L70 44 L80 44 Z" fill="var(--c-accent)"/>`)
	case "bali":
		// Udeng: lilitan kain terang + lipatan depan; kamboja kecil di sisi.
		b.WriteString(`<path d="M58 53 Q59 37 75 37 Q91 37 92 53 Q84 45 75 45 Q66 45 58 53 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.4"/><path d="M75 36 L69 47 L81 47 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.2"/>`)
		b.WriteString(kambojaFlower(91, 40, 0.55))
	case "muslim":
		// Peci hitam.
		b.WriteString(`<path d="M59 51 Q60 33 75 33 Q90 33 91 51 Q75 43 59 51 Z" fill="#26221A"/>`)
	default:
		b.WriteString(`<path d="M58 54 Q60 38 75 38 Q90 38 92 54 Q84 46 75 46 Q66 46 58 54 Z" fill="#3B2413"/>`)
	}
	b.WriteString(`</g></g>`)
	return b.String()
}

// kambojaFlower menggambar bunga kamboja (frangipani) 5 kelopak kecil di
// titik (cx, cy) dengan skala s — dipakai set busana bali & ornamen
// kamboja. Kelopak putih krem, jantung aksen tema.
func kambojaFlower(cx, cy int, s float64) string {
	var b strings.Builder
	b.WriteString(`<g class="char-kamboja" fill="#FFF9F2" stroke="var(--c-accent)" stroke-width="0.8">`)
	for _, p := range [][2]float64{{0, -6}, {5.7, -1.9}, {3.5, 4.9}, {-3.5, 4.9}, {-5.7, -1.9}} {
		fmt.Fprintf(&b, `<ellipse cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f"/>`,
			float64(cx)+p[0]*s, float64(cy)+p[1]*s, 3.2*s, 4.6*s)
	}
	b.WriteString(`</g>`)
	fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%.1f" fill="var(--c-accent)"/>`, cx, cy, 2.2*s)
	return b.String()
}

// brideBodyFill adalah warna gaun/kebaya pengantin wanita per set busana.
// paes = dodot gelap beludru & suntiang = baju kurung marun (§2A.4); set
// lain memakai surface token seperti sebelumnya.
func brideBodyFill(attire string) string {
	switch attire {
	case "paes":
		return "#241B14"
	case "suntiang":
		return "#7A2230"
	default:
		return "var(--c-surface)"
	}
}

// brideSVG menggambar pengantin wanita (kanan).
func brideSVG(attire string) string {
	fill := brideBodyFill(attire)
	var b strings.Builder
	b.WriteString(`<g class="bride">`)
	// Gaun/kebaya.
	fmt.Fprintf(&b, `<path class="char-body" d="M124 84 L166 84 L178 198 L112 198 Z" fill="%s" stroke="var(--c-accent)" stroke-width="2"/>`, fill)
	b.WriteString(`<path d="M124 84 L166 84 L170 130 L120 130 Z" fill="var(--c-accent)" opacity="0.25"/>`)
	switch attire {
	case "siger":
		// Ronce melati: rantai bunga di sisi kiri gaun.
		b.WriteString(`<g class="char-ronce" fill="#FFF9F2" stroke="var(--c-accent)" stroke-width="0.8">`)
		for i, y := range []int{96, 112, 128, 144, 160} {
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="4"/>`, 120-i, y)
		}
		b.WriteString(`</g>`)
	case "paes":
		// Garis prada emas + sabuk dodot di pinggang.
		b.WriteString(`<path d="M145 88 L145 196" stroke="var(--c-accent)" stroke-width="2" opacity="0.8"/><path d="M121 132 L169 132" stroke="var(--c-accent)" stroke-width="4" opacity="0.85"/>`)
	case "suntiang":
		// Salempang emas diagonal menyeberang badan.
		b.WriteString(`<path d="M128 88 L141 88 L172 188 L158 192 Z" fill="var(--c-accent)" opacity="0.9"/><path d="M131 92 L161 186" stroke="var(--c-accent-text)" stroke-width="1.4" opacity="0.7"/>`)
	case "ulos":
		// Selempang ulos diagonal: pita aksen + garis tenun + kotak gorga.
		b.WriteString(`<g class="char-ulos"><path d="M126 90 L140 90 L172 184 L158 188 Z" fill="var(--c-accent)"/><path d="M131 92 L163 182 M137 92 L168 180" stroke="#FFF9F2" stroke-width="1.6"/><path d="M138 118 L158 113 L164 129 L146 134 Z" fill="none" stroke="var(--c-accent-text)" stroke-width="1.4"/></g>`)
	case "bali":
		// Anteng (pita dada) + garis kamen di bawah.
		b.WriteString(`<path d="M122 106 L168 106 L170 122 L120 122 Z" fill="var(--c-accent)" opacity="0.85"/><path d="M116 168 L174 168 M114 182 L176 182" stroke="var(--c-accent)" stroke-width="2" opacity="0.7"/>`)
	case "klasik-eropa":
		// Renda garis leher: deret lengkung kecil di tepi atas gaun.
		b.WriteString(`<g fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1">`)
		for _, x := range []int{128, 137, 146, 155, 164} {
			fmt.Fprintf(&b, `<circle cx="%d" cy="86" r="3.4"/>`, x)
		}
		b.WriteString(`</g>`)
	case "muslim":
		// Tepi gaun tertutup: garis aksen halus di leher & hem.
		b.WriteString(`<path d="M126 92 Q145 100 164 92" stroke="var(--c-accent)" stroke-width="1.8" fill="none"/><path d="M114 188 L176 188" stroke="var(--c-accent)" stroke-width="2" opacity="0.6"/>`)
	}
	// Lengan kiri (dalam) & kanan (luar) mengikuti warna gaun.
	fmt.Fprintf(&b, `<g class="arm arm-l"><path d="M128 90 L122 146" stroke="%s" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="122" cy="148" r="5" fill="#EBC49A"/></g>`, fill)
	fmt.Fprintf(&b, `<g class="arm arm-r"><path d="M162 90 L168 146" stroke="%s" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="168" cy="148" r="5" fill="#EBC49A"/></g>`, fill)
	// Kepala.
	b.WriteString(`<g class="head"><circle cx="145" cy="56" r="16" fill="#EBC49A"/>`)
	b.WriteString(`<circle cx="139" cy="54" r="1.8" fill="#3B2413"/><circle cx="151" cy="54" r="1.8" fill="#3B2413"/>`)
	b.WriteString(`<path d="M138 62 Q145 66 152 62" stroke="#B4552D" stroke-width="1.6" fill="none" stroke-linecap="round"/>`)
	switch attire {
	case "siger":
		// Siger 7 puncak + kembang goyang.
		b.WriteString(`<g class="char-siger" fill="var(--c-accent)">`)
		b.WriteString(`<path d="M128 48 L132 22 L137 44 L141 16 L145 44 L149 16 L153 44 L158 22 L162 48 Q145 38 128 48 Z"/>`)
		for _, x := range []int{132, 141, 149, 158} {
			fmt.Fprintf(&b, `<circle class="char-goyang" cx="%d" cy="14" r="2.4"/>`, x)
		}
		b.WriteString(`</g>`)
	case "paes":
		// Sanggul + cunduk mentul bergoyang + paes (lukisan dahi berlekuk).
		b.WriteString(`<ellipse cx="145" cy="35" rx="11" ry="7" fill="#171310"/>`)
		b.WriteString(`<g stroke="var(--c-accent)" stroke-width="1.4"><path d="M138 30 L134 15 M145 28 L145 11 M152 30 L156 15"/></g><g fill="var(--c-accent)"><circle class="char-goyang" cx="134" cy="13" r="2.6"/><circle class="char-goyang" cx="145" cy="9" r="2.6"/><circle class="char-goyang" cx="156" cy="13" r="2.6"/></g>`)
		b.WriteString(`<path d="M129 51 Q130 38 145 38 Q160 38 161 51 Q156 44 152 51 Q149 43 145 51 Q141 43 138 51 Q134 44 129 51 Z" fill="#171310"/>`)
	case "suntiang":
		// Suntiang: kipas busur emas bertingkat 5 di atas kepala.
		b.WriteString(`<g class="char-suntiang" fill="none" stroke="var(--c-accent)" stroke-width="2.6" stroke-linecap="round">`)
		for _, r := range []int{13, 20, 27, 34, 41} {
			fmt.Fprintf(&b, `<path d="M%d 46 A %d %d 0 0 1 %d 46"/>`, 145-r, r, r, 145+r)
		}
		b.WriteString(`</g><g fill="var(--c-accent)">`)
		for _, p := range [][2]int{{145, 3}, {118, 16}, {172, 16}, {104, 44}, {186, 44}} {
			fmt.Fprintf(&b, `<circle class="char-goyang" cx="%d" cy="%d" r="2.4"/>`, p[0], p[1])
		}
		b.WriteString(`</g>`)
	case "ulos":
		// Pita kepala ulos + hiasan tengah.
		b.WriteString(`<path d="M129 50 Q145 39 161 50 L161 43 Q145 32 129 43 Z" fill="var(--c-accent)"/><path d="M132 45 Q145 37 158 45" stroke="#FFF9F2" stroke-width="1.5" fill="none"/><path d="M145 34 L141 43 L149 43 Z" fill="var(--c-accent)"/>`)
	case "bali":
		// Gelung tinggi + bunga kamboja di sisi.
		b.WriteString(`<circle cx="145" cy="36" r="9" fill="#2A2320"/><circle cx="145" cy="27" r="5.5" fill="#2A2320"/><path d="M137 36 Q145 30 153 36" stroke="var(--c-accent)" stroke-width="1.4" fill="none"/>`)
		b.WriteString(kambojaFlower(162, 33, 0.7))
	case "muslim":
		// Hijab draperi: membingkai wajah, jatuh ke bahu menutup rambut.
		b.WriteString(`<path d="M145 27 C123 27 117 46 119 65 L113 102 L131 95 L131 63 C131 48 137 41 145 41 C153 41 159 48 159 63 L159 95 L177 102 L171 65 C173 46 167 27 145 27 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.6"/><path d="M133 55 C133 46 138 40 145 40 C152 40 157 46 157 55" fill="none" stroke="var(--c-accent)" stroke-width="1.4" opacity="0.7"/>`)
	case "klasik-eropa":
		// Sanggul + tiara kecil + veil lebih panjang.
		b.WriteString(`<circle cx="145" cy="38" r="8" fill="#3B2413"/>`)
		b.WriteString(`<path d="M132 41 Q145 29 158 41" fill="none" stroke="var(--c-accent)" stroke-width="1.6"/><g fill="var(--c-accent)"><circle cx="138" cy="34" r="1.8"/><circle cx="145" cy="31" r="2.2"/><circle cx="152" cy="34" r="1.8"/></g>`)
		b.WriteString(`<path d="M129 44 Q145 28 161 44 L163 118 Q145 100 127 118 Z" fill="var(--c-surface)" opacity="0.4"/>`)
	default:
		// Sanggul + veil tipis.
		b.WriteString(`<circle cx="145" cy="38" r="8" fill="#3B2413"/>`)
		b.WriteString(`<path d="M130 44 Q145 30 160 44 L160 90 Q145 76 130 90 Z" fill="var(--c-surface)" opacity="0.45"/>`)
	}
	b.WriteString(`</g></g>`)
	return b.String()
}
