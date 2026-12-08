package render

import (
	"strconv"
	"strings"
)

// Anggaran ukuran snapshot HTML publish: 100 KB (design §6 butir 7).
// Ditegakkan di jalur publish (invitations.Publish) — BUKAN di
// RenderHTML, karena pratinjau & fallback penyajian harus tetap bisa
// merender draft apa pun; yang dilarang adalah MEMBEKUKAN snapshot
// raksasa sebagai versi terbitan.
const MaxSnapshotBytes = 100 * 1024

// ---------- Dedup SVG ornamen per snapshot (QA-BEBAS-01) ----------
//
// Satu set ornamen "full" bisa ±4,6 KB (lavender). Tanpa dedup, config
// SAH terburuk — 6 bidang bebas × 12 stiker — menyisipkan salinan SVG
// yang sama puluhan kali dan snapshot jebol 3-4x anggaran (bukti QA:
// 235.710 byte untuk komposisi padat stiker; test render lama lolos
// hanya karena campurannya ringan). dedupOrnamentSVG memindai HTML
// hasil render: blok `<svg class="ornament">…</svg>` yang muncul >= 2x
// ditulis SATU kali sebagai grup `<defs>` di awal <body>, dan tiap
// kemunculan menjadi akar svg yang sama + `<use href="#orn-dedup-N"/>`.
//
// Kenapa aman untuk ornamen (dan SENGAJA tidak diterapkan ke karakter):
//   - CSS halaman hanya mengatur AKAR .ornament (lebar/margin/variabel
//     --c-accent); isi motif membawa atribut presentasinya sendiri.
//     Variabel CSS & currentColor terwarisi MELEWATI <use> dari elemen
//     pemakai — jadi ornamen di section beraksen beda (display.accent
//     Fase A) tetap mewarnai dirinya dari konteks section-nya, persis
//     seperti salinan inline.
//   - Karakter TIDAK didedup: CSS pose adalah selector turunan
//     (.char[data-pose=...] .char-palms, .arm, ...) + JS mengamati
//     elemen .char — struktur klon <use> berisiko mengubah perilaku
//     animasi pose. Lagipula stiker karakter sudah dibatasi kuota
//     server (maks 3 karakter per undangan), jadi bukan vektor jebol.
//
// Mekanisme ini menyatu untuk SEMUA pemakaian ornamen (cover, kepala &
// pembagi section Fase A gelombang 1, penutup, pemisah ornamen, stiker
// bebas) karena semuanya lewat OrnamentSVG dengan tag akar yang sama
// persis dan tanpa <svg> bersarang di dalam motif.

const ornamentOpenTag = `<svg class="ornament"`

// dedupOrnamentSVG mengembalikan html dengan blok ornamen berulang
// ter-dedup. Tanpa blok berulang, html dikembalikan apa adanya.
func dedupOrnamentSVG(html string) string {
	type block struct {
		start, end  int
		full, inner string
	}
	var blocks []block
	for i := 0; ; {
		j := strings.Index(html[i:], ornamentOpenTag)
		if j < 0 {
			break
		}
		start := i + j
		gt := strings.IndexByte(html[start:], '>')
		if gt < 0 {
			break
		}
		innerStart := start + gt + 1
		rel := strings.Index(html[innerStart:], "</svg>")
		if rel < 0 {
			break
		}
		end := innerStart + rel + len("</svg>")
		blocks = append(blocks, block{start, end, html[start:end], html[innerStart : innerStart+rel]})
		i = end
	}
	counts := make(map[string]int)
	for _, b := range blocks {
		counts[b.full]++
	}
	ids := make(map[string]string)
	var defs strings.Builder
	for _, b := range blocks {
		if counts[b.full] < 2 {
			continue
		}
		if _, ok := ids[b.full]; ok {
			continue
		}
		id := "orn-dedup-" + strconv.Itoa(len(ids)+1)
		ids[b.full] = id
		defs.WriteString(`<g id="` + id + `">`)
		defs.WriteString(b.inner)
		defs.WriteString(`</g>`)
	}
	if len(ids) == 0 {
		return html
	}
	// Titik sisip defs: tepat sesudah tag <body...>. Tanpa <body> yang
	// jelas, JANGAN dedup sama sekali (mengembalikan html asli) —
	// <use> tanpa <defs> akan mengosongkan ornamen.
	bi := strings.Index(html, "<body>")
	bodyEnd := -1
	if bi >= 0 {
		bodyEnd = bi + len("<body>")
	} else if bi = strings.Index(html, "<body"); bi >= 0 {
		if gt := strings.IndexByte(html[bi:], '>'); gt >= 0 {
			bodyEnd = bi + gt + 1
		}
	}
	if bodyEnd < 0 {
		return html
	}
	var out strings.Builder
	out.Grow(len(html))
	pos := 0
	// Defs disisipkan sebagai potongan pada posisi bodyEnd: tulis
	// dokumen dalam urutan — teks sebelum bodyEnd, blok defs, lalu
	// sisanya dengan blok duplikat diganti <use>.
	writeThrough := func(upto int) {
		// Tulis html[pos:upto] sambil mengganti blok duplikat yang
		// seluruhnya berada sebelum upto.
		for _, b := range blocks {
			if b.start < pos {
				continue
			}
			if b.end > upto {
				break
			}
			id, dup := ids[b.full]
			if !dup {
				continue
			}
			out.WriteString(html[pos:b.start])
			gt := strings.IndexByte(b.full, '>')
			out.WriteString(b.full[:gt+1])
			out.WriteString(`<use href="#` + id + `"/>`)
			out.WriteString(`</svg>`)
			pos = b.end
		}
		if pos < upto {
			out.WriteString(html[pos:upto])
			pos = upto
		}
	}
	writeThrough(bodyEnd)
	out.WriteString(`<svg width="0" height="0" style="position:absolute" aria-hidden="true" focusable="false"><defs>`)
	out.WriteString(defs.String())
	out.WriteString(`</defs></svg>`)
	writeThrough(len(html))
	return out.String()
}
