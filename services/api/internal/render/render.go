package render

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

// Renderer merender Snapshot menjadi HTML mandiri.
type Renderer struct {
	tmpl *template.Template
}

// NewRenderer mengompilasi template undangan sekali (gagal start bila
// template rusak — fail-closed di boot, bukan saat publish pertama).
func NewRenderer() (*Renderer, error) {
	t, err := template.New("invitation").Funcs(template.FuncMap{
		"char":         CharacterSVG,
		"charAttire":   CharacterAttire,
		"charSize":     CharacterSizePx,
		"ornament":     OrnamentSVG,
		"dateLong":     DateLong,
		"cfgStr":       cfgStr,
		"cfgBool":      cfgBool,
		"cfgList":      cfgList,
		"inList":       inList,
		"assetURL":     assetURL,
		"assetKind":    assetKind,
		"youtubeEmbed": youtubeEmbedURL,
		"calDate":      calDate,
		"add":          func(a, b int) int { return a + b },
		"upper":        strings.ToUpper,
	}).ParseFS(templateFS, "templates/*.tmpl")
	if err != nil {
		return nil, fmt.Errorf("kompilasi template undangan: %w", err)
	}
	return &Renderer{tmpl: t}, nil
}

// RenderHTML merender snapshot menjadi HTML lengkap. Mengembalikan HTML,
// ukuran byte, dan durasi render (untuk pengukuran target <100 KB & <1 dtk).
func (r *Renderer) RenderHTML(s *Snapshot) (string, int, time.Duration, error) {
	start := time.Now()
	if s.Lang == "" {
		s.Lang = "id"
	}
	if s.Assets == nil {
		s.Assets = map[string]AssetView{}
	}
	view := &renderView{Snapshot: s}
	var buf bytes.Buffer
	if err := r.tmpl.ExecuteTemplate(&buf, "page", view); err != nil {
		return "", 0, 0, fmt.Errorf("render undangan %s: %w", s.Slug, err)
	}
	html := buf.String()
	return html, len(html), time.Since(start), nil
}

// renderView membungkus Snapshot dengan helper yang dipakai template.
type renderView struct {
	*Snapshot
}

// HasCover melaporkan apakah snapshot punya section cover yang aktif.
// Dipakai template untuk mode "terkunci": gulir dikunci dan cover menjadi
// tirai layar-penuh sampai tamu menekan tombol "Buka Undangan" (sesuai
// design-references-and-motion.md — momen Buka Undangan adalah satu-satunya
// transisi besar undangan).
func (v *renderView) HasCover() bool {
	for _, s := range v.Sections {
		if s.Type == "cover" && s.Enabled {
			return true
		}
	}
	return false
}

// AssetURL mengembalikan URL publik satu aset ("" bila aset tidak ada di
// peta — section harus fallback ke ornamen, bukan URL rusak).
func (v *renderView) AssetURL(assetID string) string {
	a, ok := v.Assets[assetID]
	if !ok || a.StorageKey == "" {
		return ""
	}
	return "/media/" + a.StorageKey
}

// OGImageURL mengembalikan URL absolut gambar OG undangan. Snapshot
// varian segmen menunjuk OG per variannya sendiri lewat ?v={key}
// (penyaji publik melayani berkas OG varian versi aktif; kunci varian
// bukan rahasia — ia label segmen seperti "keluarga").
func (v *renderView) OGImageURL() string {
	base := strings.TrimSuffix(v.BaseURL, "/")
	u := "/i/" + v.Slug + "/og.png"
	if base != "" {
		u = base + u
	}
	if v.VariantKey != "" {
		u += "?v=" + url.QueryEscape(v.VariantKey)
	}
	return u
}

// PageURL mengembalikan URL absolut halaman undangan.
func (v *renderView) PageURL() string {
	base := strings.TrimSuffix(v.BaseURL, "/")
	if base == "" {
		return "/i/" + v.Slug
	}
	return base + "/i/" + v.Slug
}

// fontStacks memetakan nama font terkurasi (validate.curatedFonts) ke
// font-family stack CSS lengkap. Nama di luar peta ini TIDAK PERNAH
// diinterpolasi mentah ke CSS — ia jatuh ke stack bawaan (anti injeksi CSS
// lewat token; token sendiri sudah divalidasi allowlist saat disimpan).
var fontStacks = map[string]string{
	"Fraunces":           `"Fraunces",Georgia,serif`,
	"Cormorant Garamond": `"Cormorant Garamond",Georgia,serif`,
	"Playfair Display":   `"Playfair Display",Georgia,serif`,
	"Lora":               `"Lora",Georgia,serif`,
	"Great Vibes":        `"Great Vibes",cursive`,
	"Plus Jakarta Sans":  `"Plus Jakarta Sans",system-ui,-apple-system,sans-serif`,
	"Inter":              `"Inter",system-ui,-apple-system,sans-serif`,
	"Jost":               `"Jost","Plus Jakarta Sans",system-ui,sans-serif`,
}

// EffectiveFonts mengembalikan stack font efektif dari token tema
// (fonts.display/body/script) sebagai template.CSS agar template bisa
// memakainya tanpa escaping. Fallback aman untuk tema/snapshot lama:
// display = Fraunces, body = Plus Jakarta Sans (tampilan sebelum token
// font dikonsumsi), script mengikuti display bila kosong — sama seperti
// default ParseDesignToken.
func (v *renderView) EffectiveFonts() map[string]template.CSS {
	stack := func(name, fallback string) template.CSS {
		if s, ok := fontStacks[name]; ok {
			return template.CSS(s)
		}
		return template.CSS(fontStacks[fallback])
	}
	display := stack(v.Token.Fonts.Display, "Fraunces")
	script := display
	if v.Token.Fonts.Script != "" {
		script = stack(v.Token.Fonts.Script, "Fraunces")
	}
	return map[string]template.CSS{
		"display": display,
		"body":    stack(v.Token.Fonts.Body, "Plus Jakarta Sans"),
		"script":  script,
	}
}

// radiusScales memetakan token radius ke skala border-radius CSS.
// "soft" adalah tampilan persis sebelum token radius dikonsumsi
// (frame 18 / kartu 16 / media 12 / input 12 / foto 16) agar tema lama
// tidak berubah tampang. Tombol pill (999px) & lingkaran (50%) tidak
// ikut skala — bentuknya semantik, bukan dekorasi tema.
var radiusScales = map[string]map[string]template.CSS{
	"sharp": {"frame": "6px", "card": "6px", "media": "4px", "input": "6px", "photo": "6px"},
	"soft":  {"frame": "18px", "card": "16px", "media": "12px", "input": "12px", "photo": "16px"},
	"round": {"frame": "28px", "card": "24px", "media": "18px", "input": "16px", "photo": "20px"},
}

// RadiusScale mengembalikan skala radius efektif dari token tema.
// Nilai kosong/asing jatuh ke "soft" (ParseDesignToken juga men-default
// radius kosong ke "soft" saat token disimpan).
func (v *renderView) RadiusScale() map[string]template.CSS {
	if s, ok := radiusScales[v.Token.Radius]; ok {
		return s
	}
	return radiusScales["soft"]
}

// EffectiveColors mengembalikan warna efektif dengan aturan layout gelap:
// layout "gelap" membalik bg/teks agar tetap terbaca (bukan sekadar token).
func (v *renderView) EffectiveColors() map[string]string {
	c := v.Token.Colors
	out := map[string]string{
		"bg": c.Bg, "surface": c.Surface, "text": c.Text,
		"accent": c.Accent, "muted": c.Muted, "accentText": c.AccentText,
	}
	if v.Token.Layout == "gelap" {
		out["bg"] = "#1E2A26"
		out["surface"] = "#2A3833"
		out["text"] = "#FAF6EF"
		out["muted"] = "#B9AFA2"
	}
	return out
}

// ---------- helper template ----------

func cfgStr(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	if v, ok := cfg[key].(string); ok {
		return v
	}
	return ""
}

func cfgBool(cfg map[string]any, key string) bool {
	if cfg == nil {
		return false
	}
	if v, ok := cfg[key].(bool); ok {
		return v
	}
	return false
}

func cfgList(cfg map[string]any, key string) []any {
	if cfg == nil {
		return nil
	}
	if v, ok := cfg[key].([]any); ok {
		return v
	}
	return nil
}

// inList melaporkan apakah string ada di daftar (untuk filter jenis acara).
func inList(list []any, s string) bool {
	for _, v := range list {
		if str, ok := v.(string); ok && str == s {
			return true
		}
	}
	return false
}

// calDate mengubah tanggal YYYY-MM-DD menjadi YYYYMMDD untuk parameter
// Google Calendar (dates=YYYYMMDDT000000/...).
func calDate(iso string) string {
	return strings.ReplaceAll(iso, "-", "")
}

func assetURL(v *renderView, assetID string) string { return v.AssetURL(assetID) }

func assetKind(v *renderView, assetID string) string {
	if a, ok := v.Assets[assetID]; ok {
		return a.Kind
	}
	return ""
}

// youtubeEmbedURL mengubah URL YouTube menjadi URL embed — hanya host yang
// di-allowlist (youtube.com, www.youtube.com, youtu.be, youtube-nocookie).
// URL lain mengembalikan "" (section tidak merender embed).
func youtubeEmbedURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Host)
	var id string
	switch host {
	case "www.youtube.com", "youtube.com", "www.youtube-nocookie.com", "youtube-nocookie.com":
		if strings.HasPrefix(u.Path, "/watch") {
			id = u.Query().Get("v")
		} else if strings.HasPrefix(u.Path, "/live/") || strings.HasPrefix(u.Path, "/shorts/") || strings.HasPrefix(u.Path, "/embed/") {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) == 2 {
				id = parts[1]
			}
		}
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	default:
		return ""
	}
	if id == "" || strings.ContainsAny(id, "/?&#") {
		return ""
	}
	return "https://www.youtube-nocookie.com/embed/" + id
}
