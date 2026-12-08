package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// QA-BEBAS-01: dedup SVG ornamen per snapshot (dedup.go). Blok ornamen
// identik yang muncul >= 2x ditulis sekali di <defs>; tiap kemunculan
// menjadi akar svg yang sama + <use>. Test ini mengunci strukturnya:
// jumlah akar ornamen tidak berubah, tiap <use> punya <g> tujuannya,
// dan motif utuh hanya ada satu salinan.

var useRefRe = regexp.MustCompile(`<use href="#(orn-dedup-\d+)"/>`)

func TestDedupOrnamenBerulang(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	// Token placement penuh: ornamen kepala + pembagi di sepanjang
	// halaman -> belasan kemunculan set yang sama (light & full).
	tok, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans","script":"Great Vibes"},"layout":"lengkung","ornament":{"set":"siger","density":"full","placement":"penuh"},"photo":{"shape":"lengkung"},"rhythm":"panel","texture":"motif","type":{"scale":"klasik"},"radius":"soft"}`))
	if err != nil {
		t.Fatalf("ParseDesignToken: %v", err)
	}
	s := testSnapshot()
	s.Token = tok
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}

	roots := strings.Count(html, `<svg class="ornament"`)
	if roots < 12 {
		t.Fatalf("akar ornamen = %d, harap >= 12 pada placement penuh (akar tidak boleh hilang oleh dedup)", roots)
	}
	refs := useRefRe.FindAllStringSubmatch(html, -1)
	if len(refs) < 10 {
		t.Fatalf("referensi <use> dedup = %d, harap >= 10", len(refs))
	}
	for _, m := range refs {
		if !strings.Contains(html, `<g id="`+m[1]+`">`) {
			t.Errorf("<use> menunjuk #%s tanpa <g> tujuan di defs", m[1])
		}
	}
	if !strings.Contains(html, "<defs>") {
		t.Error("blok <defs> dedup tidak ada")
	}
	// Motif siger full utuh hanya SATU salinan (di defs) walau dipakai
	// cover, pembagi, dan penutup berkali-kali.
	full := string(OrnamentSVG("siger", "full"))
	inner := strings.TrimSuffix(strings.TrimPrefix(full,
		`<svg class="ornament" viewBox="0 0 360 30" width="320" height="27" role="img" aria-hidden="true" focusable="false">`), "</svg>")
	if n := strings.Count(html, inner); n != 1 {
		t.Errorf("motif siger full muncul %d kali, harap tepat 1", n)
	}
}

func TestDedupOrnamenTanpaDuplikatNoop(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	// Density none: tidak ada ornamen sama sekali -> tidak ada defs.
	tok, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","ornament":{"set":"siger","density":"none"},"radius":"soft"}`))
	if err != nil {
		t.Fatalf("ParseDesignToken: %v", err)
	}
	s := testSnapshot()
	s.Token = tok
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(html, "orn-dedup") {
		t.Error("density none tidak boleh menghasilkan artefak dedup")
	}

	// Satu kemunculan saja (cover tunggal): tetap inline, tanpa defs.
	s2 := testSnapshot()
	s2.Sections = s2.Sections[:1] // hanya cover
	html2, _, _, err := r.RenderHTML(s2)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(html2, "orn-dedup") {
		t.Error("satu kemunculan ornamen tidak boleh di-dedup")
	}
	if !strings.Contains(html2, string(OrnamentSVG("modern", "full"))) && !strings.Contains(html2, `class="ornament"`) {
		t.Error("cover tunggal harus tetap memuat ornamen inline")
	}
}

func TestDedupKarakterTidakIkut(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	// Dua bidang dengan stiker pose karakter yang sama persis:
	// karakter SENGAJA tidak di-dedup (CSS pose = selector turunan +
	// JS mengamati .char) — kedua salinan harus utuh.
	band := Section{Type: "bebas", Variant: "default", Enabled: true, Config: map[string]any{
		"ratio": "potret",
		"elements": []any{
			map[string]any{"kind": "stiker", "x": 30.0, "y": 10.0, "pose": "berdua", "size": "kecil"},
		},
	}}
	s := testSnapshot()
	s.Sections = []Section{band, band}
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if n := strings.Count(html, `<svg class="char"`); n != 2 {
		t.Errorf("svg karakter = %d, harap 2 salinan utuh (tidak di-dedup)", n)
	}
	if strings.Contains(html, "orn-dedup") {
		t.Error("tidak ada ornamen berulang di snapshot ini — dedup tidak boleh aktif")
	}
}
