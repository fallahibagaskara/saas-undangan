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

// CharacterAttires adalah set busana yang digambar renderer v1.
// Set adat lain (jawa/minang/batak/bali) dipetakan ke "siger" sementara —
// / Bima/Sinta menggambar set aslinya di sprint tema; pemetaan ini eksplisit
// agar tidak ada tema yang tampil tanpa busana.
func CharacterAttire(themeSlug string) string {
	switch themeSlug {
	case "siger-emas":
		return "siger"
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
// attire: siger|modern
// size: kecil|sedang|besar
// Semua string di sini KONSTANTA internal — tidak ada input user yang
// masuk ke SVG (Rizky v2 §6: SVG platform buatan sendiri, ter-sanitasi).
func CharacterSVG(pose, attire, size string) template.HTML {
	if !CharacterPoses[pose] {
		pose = "berdua"
	}
	if attire != "siger" && attire != "modern" {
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

// groomSVG menggambar pengantin pria (kiri). Lengan adalah garis tebal
// dengan transform-origin bahu (CSS: transform-box fill-box).
func groomSVG(attire string) string {
	var b strings.Builder
	b.WriteString(`<g class="groom">`)
	// Badan beskap/jas.
	b.WriteString(`<path class="char-body" d="M52 86 L98 86 L104 196 L46 196 Z" fill="var(--c-ink)"/>`)
	b.WriteString(`<path d="M75 86 L75 196" stroke="var(--c-accent)" stroke-width="2" opacity="0.7"/>`)
	// Keris (siger) di pinggang.
	if attire == "siger" {
		b.WriteString(`<g class="char-keris"><path d="M96 150 L112 168 L108 172 L94 156 Z" fill="var(--c-accent)"/><circle cx="95" cy="151" r="3" fill="var(--c-accent)"/></g>`)
	}
	// Lengan kiri (luar) & kanan (dalam).
	b.WriteString(`<g class="arm arm-l"><path d="M56 92 L50 148" stroke="var(--c-ink)" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="50" cy="150" r="5" fill="#EBC49A"/></g>`)
	b.WriteString(`<g class="arm arm-r"><path d="M94 92 L100 148" stroke="var(--c-ink)" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="100" cy="150" r="5" fill="#EBC49A"/></g>`)
	// Kepala + iket/rambut.
	b.WriteString(`<g class="head"><circle cx="75" cy="58" r="17" fill="#EBC49A"/>`)
	b.WriteString(`<circle cx="69" cy="56" r="1.8" fill="#3B2413"/><circle cx="81" cy="56" r="1.8" fill="#3B2413"/>`)
	b.WriteString(`<path d="M68 64 Q75 68 82 64" stroke="#B4552D" stroke-width="1.6" fill="none" stroke-linecap="round"/>`)
	if attire == "siger" {
		// Iket: pita kepala + simpul tengah.
		b.WriteString(`<path d="M58 52 Q75 40 92 52 L92 46 Q75 34 58 46 Z" fill="var(--c-accent)"/><circle cx="75" cy="42" r="3" fill="var(--c-accent-text)"/>`)
	} else {
		b.WriteString(`<path d="M58 54 Q60 38 75 38 Q90 38 92 54 Q84 46 75 46 Q66 46 58 54 Z" fill="#3B2413"/>`)
	}
	b.WriteString(`</g></g>`)
	return b.String()
}

// brideSVG menggambar pengantin wanita (kanan).
func brideSVG(attire string) string {
	var b strings.Builder
	b.WriteString(`<g class="bride">`)
	// Gaun/kebaya.
	b.WriteString(`<path class="char-body" d="M124 84 L166 84 L178 198 L112 198 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="2"/>`)
	b.WriteString(`<path d="M124 84 L166 84 L170 130 L120 130 Z" fill="var(--c-accent)" opacity="0.25"/>`)
	// Ronce melati (siger): rantai bunga di sisi kiri gaun.
	if attire == "siger" {
		b.WriteString(`<g class="char-ronce" fill="#FFF9F2" stroke="var(--c-accent)" stroke-width="0.8">`)
		for i, y := range []int{96, 112, 128, 144, 160} {
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="4"/>`, 120-i, y)
		}
		b.WriteString(`</g>`)
	}
	// Lengan kiri (dalam) & kanan (luar).
	b.WriteString(`<g class="arm arm-l"><path d="M128 90 L122 146" stroke="var(--c-surface)" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="122" cy="148" r="5" fill="#EBC49A"/></g>`)
	b.WriteString(`<g class="arm arm-r"><path d="M162 90 L168 146" stroke="var(--c-surface)" stroke-width="10" stroke-linecap="round" fill="none"/><circle cx="168" cy="148" r="5" fill="#EBC49A"/></g>`)
	// Kepala.
	b.WriteString(`<g class="head"><circle cx="145" cy="56" r="16" fill="#EBC49A"/>`)
	b.WriteString(`<circle cx="139" cy="54" r="1.8" fill="#3B2413"/><circle cx="151" cy="54" r="1.8" fill="#3B2413"/>`)
	b.WriteString(`<path d="M138 62 Q145 66 152 62" stroke="#B4552D" stroke-width="1.6" fill="none" stroke-linecap="round"/>`)
	if attire == "siger" {
		// Siger 7 puncak + kembang goyang.
		b.WriteString(`<g class="char-siger" fill="var(--c-accent)">`)
		b.WriteString(`<path d="M128 48 L132 22 L137 44 L141 16 L145 44 L149 16 L153 44 L158 22 L162 48 Q145 38 128 48 Z"/>`)
		for _, x := range []int{132, 141, 149, 158} {
			fmt.Fprintf(&b, `<circle class="char-goyang" cx="%d" cy="14" r="2.4"/>`, x)
		}
		b.WriteString(`</g>`)
	} else {
		// Sanggul + veil tipis.
		b.WriteString(`<circle cx="145" cy="38" r="8" fill="#3B2413"/>`)
		b.WriteString(`<path d="M130 44 Q145 30 160 44 L160 90 Q145 76 130 90 Z" fill="var(--c-surface)" opacity="0.45"/>`)
	}
	b.WriteString(`</g></g>`)
	return b.String()
}
