package render

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/url"
	"strconv"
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
		"cfgEnum":      cfgEnum,
		"cfgInt":       cfgInt,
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
	// Dedup SVG ornamen berulang (QA-BEBAS-01): satu set ornamen yang
	// sama ditulis sekali di <defs>, kemunculan lain menjadi <use> —
	// menjaga anggaran snapshot MaxSnapshotBytes untuk config sah
	// padat stiker. Lihat dedup.go untuk batas keamanannya.
	html := dedupOrnamentSVG(buf.String())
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

// ---------- Sumbu struktural diferensiasi tema v2 (G1/G4/G5/G6) ----------
//
// Token struktural dari laporan theme-differentiation-v2 §7.1: tema tidak
// lagi berbeda hanya di warna. Semua metode di bawah membaca nilai yang
// SUDAH divalidasi enum oleh skema + diberi default aman oleh
// ParseDesignToken; nilai asing (snapshot rusak) jatuh ke default lama
// yang sama, tidak pernah diinterpolasi mentah ke HTML/CSS.

// CoverLayout mengembalikan varian STRUKTUR cover tema (G2) yang
// benar-benar dirender cabang template: penuh | belah | lengkung.
// Nilai lain — termasuk "gelap", kosong, dan nilai asing — mengembalikan
// "" = struktur cover warisan persis seperti sebelum G2: "gelap" tetap
// berarti pembalikan palet sinematik di EffectiveColors (perilakunya
// tidak berubah), dan token tanpa layout tidak pernah diam-diam
// berpindah struktur (ParseDesignToken sengaja tidak memberi default
// layout). Nilai token tidak pernah diinterpolasi mentah: yang keluar
// dari sini hanya satu dari tiga string tetap di atas.
func (v *renderView) CoverLayout() string {
	switch v.Token.Layout {
	case "penuh", "belah", "lengkung":
		return v.Token.Layout
	}
	return ""
}

// MotionSignature mengembalikan gerak tanda tangan tema (G3): kelas
// animasi masuk khas yang diturunkan dari sifat motif/keluarga tema
// (pola hdirin — gerak mengikuti sifat motifnya). "" = tanpa tanda
// tangan (reveal bawaan). Tanda tangan adalah TOKEN TEMA; preset gerak
// per-undangan tetap menimpa di CSS: data-motion="hening" dan
// prefers-reduced-motion mematikan seluruh animasi termasuk tanda
// tangan (aturan penimpa sengaja diletakkan SESUDAH blok tanda tangan
// di template dengan spesifisitas setara).
func (v *renderView) MotionSignature() string {
	switch v.Token.Motion.Signature {
	case "tirai", "tersingkap-diagonal", "geser-samping", "denyut",
		"kelopak", "putar", "geser-tegas", "hening":
		return v.Token.Motion.Signature
	}
	return ""
}

// OrnamentPlacement mengembalikan penempatan ornamen tema (G1):
// cover | header | pembagi | penuh.
func (v *renderView) OrnamentPlacement() string {
	switch v.Token.Ornament.Placement {
	case "header", "pembagi", "penuh":
		return v.Token.Ornament.Placement
	}
	return "cover"
}

// PhotoShape mengembalikan bentuk bingkai foto tema (G4), atau "" untuk
// perlakuan foto lama (radius token, tanpa kelas bentuk).
func (v *renderView) PhotoShape() string {
	switch v.Token.Photo.Shape {
	case "lengkung", "oval", "kotak", "polaroid", "lingkaran", "bingkai-ganda":
		return v.Token.Photo.Shape
	}
	return ""
}

// Rhythm mengembalikan ritme latar antar-section tema (G5):
// polos | selang | panel.
func (v *renderView) Rhythm() string {
	switch v.Token.Rhythm {
	case "selang", "panel":
		return v.Token.Rhythm
	}
	return "polos"
}

// Texture mengembalikan tekstur latar tema (G5): none | motif | kertas.
func (v *renderView) Texture() string {
	switch v.Token.Texture {
	case "motif", "kertas":
		return v.Token.Texture
	}
	return "none"
}

// TypeScale mengembalikan skala tipografi tema (G6):
// editorial | klasik | mungil.
func (v *renderView) TypeScale() string {
	switch v.Token.Type.Scale {
	case "editorial", "mungil":
		return v.Token.Type.Scale
	}
	return "klasik"
}

// typeScales memetakan token type.scale ke ukuran huruf CSS. "klasik"
// adalah ukuran persis template sebelum token skala dikonsumsi (cover 44 /
// script cover 52 / h2 30 / nama mempelai 34 / nama penutup 32) agar tema
// lama tidak berubah tampang — pola yang sama seperti radiusScales.
var typeScales = map[string]map[string]template.CSS{
	"editorial": {"cover": "60px", "script": "70px", "h2": "38px", "name": "42px", "closing": "38px"},
	"klasik":    {"cover": "44px", "script": "52px", "h2": "30px", "name": "34px", "closing": "32px"},
	"mungil":    {"cover": "36px", "script": "42px", "h2": "24px", "name": "28px", "closing": "26px"},
}

// TypeScaleVars mengembalikan variabel ukuran huruf efektif tema.
func (v *renderView) TypeScaleVars() map[string]template.CSS {
	if s, ok := typeScales[v.TypeScale()]; ok {
		return s
	}
	return typeScales["klasik"]
}

// TextureMotifURI mengembalikan nilai CSS background-image (data-URI
// tile motif ornamen tema) untuk tekstur "motif", sebagai template.CSS
// agar tidak ter-escape. Tekstur lain / density none / set kosong → "".
func (v *renderView) TextureMotifURI() template.CSS {
	if v.Texture() != "motif" || v.Token.Ornament.Density == "none" || v.Token.Ornament.Set == "" {
		return ""
	}
	colors := v.EffectiveColors()
	return template.CSS(OrnamentTileURI(v.Token.Ornament.Set, colors["accent"], colors["accentText"]))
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

// cfgEnum membaca nilai string config dan menegakkan allowlist di sisi
// renderer (lapis kedua di atas JSON Schema — snapshot rusak/tua tidak
// pernah menginterpolasi nilai asing ke HTML/CSS). Nilai di luar
// allowlist jatuh ke def.
func cfgEnum(cfg map[string]any, key, def string, allowed ...string) string {
	v := cfgStr(cfg, key)
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

// cfgInt membaca nilai angka config (JSON number tiba sebagai float64).
// 0 bila tidak ada / bukan angka.
func cfgInt(cfg map[string]any, key string) int {
	if cfg == nil {
		return 0
	}
	switch n := cfg[key].(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// ---------- Fase A editor: objek display per section ----------
//
// Konsumsi renderer untuk properti `display` (design/editor-evolution.md
// §3.1) + eyebrow/heading (§3.2) + enum per-tipe (§3.3). Semua nilai
// sudah divalidasi skema + rujukan swatch di invitations.validateSectionList
// saat disimpan; helper di sini tetap ber-allowlist (snapshot adalah data
// tersimpan — renderer tidak percaya buta). Prinsip regresi: section
// TANPA display (dan tanpa enum §3.3) menghasilkan markup persis seperti
// sebelum Fase A — kelas/gaya hanya ditambahkan bila pengguna mengeset
// nilainya, dan nilai bawaan (tengah/normal/dasar/warisan) tidak
// menghasilkan kelas apa pun.

// displayOf mengekstrak objek display dari config section (nil bila
// tidak ada / bentuknya rusak).
func displayOf(cfg map[string]any) map[string]any {
	if cfg == nil {
		return nil
	}
	if d, ok := cfg["display"].(map[string]any); ok {
		return d
	}
	return nil
}

// displayEnum membaca satu field enum dari objek display ber-allowlist.
func displayEnum(cfg map[string]any, key string, allowed ...string) string {
	d := displayOf(cfg)
	if d == nil {
		return ""
	}
	v, _ := d[key].(string)
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return ""
}

// displayClasses memetakan display ke kelas CSS template (string diawali
// spasi, siap disisipkan ke atribut class section; "" = tanpa display /
// semua bawaan). Kelas-kelas ini dipasangkan aturan di invitation.tmpl
// blok "Fase A".
var displayClasses = []struct {
	key, value, class string
}{
	{"align", "kiri", "al-kiri"},
	{"align", "tengah", "al-tengah"},
	{"align", "kanan", "al-kanan"},
	{"spacing", "rapat", "sp-rapat"},
	{"spacing", "longgar", "sp-longgar"},
	{"titleSize", "kecil", "sz-kecil"},
	{"titleSize", "besar", "sz-besar"},
	{"surface", "kartu", "sf-kartu"},
	{"surface", "aksen-lembut", "sf-aksen"},
}

// DispClasses mengembalikan kelas display untuk satu section.
func (v *renderView) DispClasses(s Section) string {
	var b strings.Builder
	for _, m := range displayClasses {
		if displayEnum(s.Config, m.key, m.value) == m.value {
			b.WriteString(" ")
			b.WriteString(m.class)
		}
	}
	return b.String()
}

// DispStyle mengembalikan deklarasi variabel CSS per-section untuk
// atribut style (template.CSS agar lolos konteks style template), atau
// "" bila section tidak menimpa aksen. --sec-accent adalah SATU-SATUNYA
// nilai warna per-section: hex-nya dipilih di sini dari token tema
// (colors.accent untuk "tema", swatches tema untuk kunci lain) — string
// pengguna tidak pernah masuk CSS. Kunci swatch yang tidak terdefinisi /
// hex rusak (snapshot lama, tema berganti) jatuh ke aksen tema: simpan
// sudah menolaknya, renderer memilih tidak patah.
func (v *renderView) DispStyle(s Section) template.CSS {
	key := displayEnum(s.Config, "accent", "aksen", "sogan", "redup")
	if key == "" {
		return ""
	}
	hex := v.Token.Swatches[key]
	if !hexWarnaSah(hex) {
		hex = v.EffectiveColors()["accent"]
	}
	if !hexWarnaSah(hex) {
		return ""
	}
	return template.CSS("--sec-accent:" + hex)
}

// ornamentOverride membaca display.ornament satu section:
// penuh | ringan | sembunyi | "" (warisan tema).
func ornamentOverride(cfg map[string]any) string {
	return displayEnum(cfg, "ornament", "penuh", "ringan", "sembunyi")
}

// HeadOrnDensity mengembalikan density ornamen KEPALA untuk section ini
// ("" = tidak ada ornamen kepala). Warisan tema: placement header/penuh
// → versi ringan (perilaku gelombang tema v2). Timpaan per section:
// penuh/ringan memaksa ornamen kepala tampil dengan density itu walau
// placement tema hanya cover/pembagi; sembunyi meniadakannya walau
// placement tema memintanya.
func (v *renderView) HeadOrnDensity(s Section) string {
	switch ornamentOverride(s.Config) {
	case "sembunyi":
		return ""
	case "penuh":
		return "full"
	case "ringan":
		return "light"
	}
	switch v.OrnamentPlacement() {
	case "header", "penuh":
		return "light"
	}
	return ""
}

// ShowDivOrn melaporkan apakah ornamen PEMBAGI mendahului section ini.
// Keputusan render dipisah dari density-nya (DivOrnDensity) karena
// density tema boleh "" — perilaku lama tetap menggambar div pembagi
// (kosong) selama placement tema pembagi/penuh; hanya timpaan
// "sembunyi" yang meniadakannya.
func (v *renderView) ShowDivOrn(s Section) bool {
	switch v.OrnamentPlacement() {
	case "pembagi", "penuh":
	default:
		return false
	}
	return ornamentOverride(s.Config) != "sembunyi"
}

// DivOrnDensity mengembalikan density ornamen PEMBAGI yang mendahului
// section ini (dipakai bila ShowDivOrn true). Warisan = density tema.
func (v *renderView) DivOrnDensity(s Section) string {
	switch v.OrnamentPlacement() {
	case "pembagi", "penuh":
	default:
		return ""
	}
	switch ornamentOverride(s.Config) {
	case "sembunyi":
		return ""
	case "penuh":
		return "full"
	case "ringan":
		return "light"
	}
	return v.Token.Ornament.Density
}

// OwnOrnDensity mengembalikan density ornamen MILIK section itu sendiri
// (cover & penutup menggambar ornamennya langsung, bukan lewat
// kepala/pembagi). Warisan = density tema persis seperti sebelum Fase A.
func (v *renderView) OwnOrnDensity(s Section) string {
	switch ornamentOverride(s.Config) {
	case "sembunyi":
		return "none"
	case "penuh":
		return "full"
	case "ringan":
		return "light"
	}
	return v.Token.Ornament.Density
}

// ---------- Fase B editor: block Bebas (design/editor-evolution.md §4) ----------
//
// Section `bebas` dirender sebagai bidang berasio tetap (kelas rb-*)
// berisi elemen berposisi ABSOLUT PERSEN terhadap bidang. Template
// tidak menyentuh angka mentah config: BandElements menyiapkan struct
// siap pakai — posisi diformat fungsi Go dari angka yang DIJEPIT ke
// rentang sah (pctFmt), URL tombol hanya lolos bila https, aset gambar
// hanya dari peta snapshot (URL /media/), stiker dari pustaka server
// (OrnamentSVG/CharacterSVG). Teks tetap teks polos yang ter-escape
// html/template di template. Elemen tersembunyi (hidden) tidak
// dirender; elemen gambar yang asetnya tidak ada di snapshot dilewati
// (pola fallback section lain: jangan tampilkan kotak rusak).

// cfgNum membaca nilai angka config (JSON number tiba sebagai float64).
func cfgNum(cfg map[string]any, key string) float64 {
	if cfg == nil {
		return 0
	}
	switch n := cfg[key].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

// pctFmt memformat angka persen untuk atribut style: dijepit ke
// 0..100 dan dicetak ringkas (10 -> "10", 10.5 -> "10.5"). Satu-satunya
// jalan angka config masuk CSS — bukan interpolasi string mentah.
func pctFmt(v float64) string {
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// bandStickerWidthPct memetakan size stiker ornamen ke lebar persen
// bidang. Peta yang sama dipakai invitations.validateBebasSections
// untuk estimasi geometri — jaga keduanya tetap sama.
func bandStickerWidthPct(size string) float64 {
	switch size {
	case "kecil":
		return 30
	case "besar":
		return 85
	default: // sedang
		return 55
	}
}

// BandEl adalah satu elemen block bebas yang sudah disiapkan untuk
// template (semua nilai sudah divalidasi/dijepit di Go).
type BandEl struct {
	Kind string
	// Pos adalah atribut style posisi (left/top/width/z-index) —
	// template.CSS karena dibangun murni dari angka terjepit.
	Pos template.CSS
	// Teks
	Text       string
	TeksClass  string
	ColorStyle template.CSS // color:#hex swatch tema (hanya kunci swatch)
	// Gambar
	ImgURL   string
	ImgClass string
	// Stiker (ornamen/karakter dari pustaka server)
	Sticker template.HTML
	// Tombol
	Label    string
	URL      string
	BtnClass string // "" = penuh, " ghost" = garis
	// Pemisah: garis | ornamen | titik
	SepStyle string
}

// BandRatioClass memetakan config ratio ke kelas bidang (bawaan potret).
func (v *renderView) BandRatioClass(s Section) string {
	switch cfgEnum(s.Config, "ratio", "potret", "tinggi", "potret", "kotak", "lebar") {
	case "tinggi":
		return "rb-tinggi"
	case "kotak":
		return "rb-kotak"
	case "lebar":
		return "rb-lebar"
	}
	return "rb-potret"
}

// BandSurfaceClass memetakan config surface block bebas ke kelas
// latar bidang (dasar = tanpa kelas, tampilan kolom apa adanya).
func (v *renderView) BandSurfaceClass(s Section) string {
	switch cfgEnum(s.Config, "surface", "dasar", "dasar", "kartu", "aksen-lembut") {
	case "kartu":
		return "bsf-kartu"
	case "aksen-lembut":
		return "bsf-aksen"
	}
	return ""
}

// BandElements menyiapkan elemen-elemen tampil satu section bebas.
func (v *renderView) BandElements(s Section) []BandEl {
	raw := cfgList(s.Config, "elements")
	out := make([]BandEl, 0, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok || cfgBool(m, "hidden") {
			continue
		}
		kind := cfgStr(m, "kind")
		x, y := cfgNum(m, "x"), cfgNum(m, "y")
		pos := "left:" + pctFmt(x) + "%;top:" + pctFmt(y) + "%;z-index:" + strconv.Itoa(i+1)
		withWidth := func(w float64) template.CSS {
			return template.CSS(pos + ";width:" + pctFmt(w) + "%")
		}
		switch kind {
		case "teks":
			el := BandEl{Kind: kind, Pos: withWidth(cfgNum(m, "w")), Text: cfgStr(m, "text")}
			size := cfgEnum(m, "size", "normal", "kecil", "normal", "besar", "raksasa")
			font := cfgEnum(m, "font", "body", "display", "body", "script")
			align := cfgEnum(m, "align", "tengah", "kiri", "tengah", "kanan")
			el.TeksClass = "elt-" + size + " elf-" + font + " elal-" + align
			if cfgBool(m, "bold") {
				el.TeksClass += " elb"
			}
			switch color := cfgEnum(m, "color", "teks", "teks", "aksen", "muted", "sogan", "redup"); color {
			case "aksen", "muted":
				el.TeksClass += " elc-" + color
			case "sogan", "redup":
				// Kunci swatch tema: hex dipilih dari token (simpan
				// sudah menolak kunci tak terdefinisi); fallback aksen.
				hex := v.Token.Swatches[color]
				if !hexWarnaSah(hex) {
					hex = v.EffectiveColors()["accent"]
				}
				if hexWarnaSah(hex) {
					el.ColorStyle = template.CSS("color:" + hex)
				}
			default:
				el.TeksClass += " elc-teks"
			}
			out = append(out, el)
		case "gambar":
			u := v.AssetURL(cfgStr(m, "assetId"))
			if u == "" {
				continue // aset tidak siap/tidak ada: lewati, jangan kotak rusak
			}
			el := BandEl{Kind: kind, Pos: withWidth(cfgNum(m, "w")), ImgURL: u}
			el.ImgClass = "elg-" + cfgEnum(m, "radius", "tema", "tema", "sharp", "round", "lingkaran")
			if cfgEnum(m, "border", "tidak", "tidak", "aksen") == "aksen" {
				el.ImgClass += " elb-aksen"
			}
			out = append(out, el)
		case "stiker":
			el := BandEl{Kind: kind}
			size := cfgEnum(m, "size", "sedang", "kecil", "sedang", "besar")
			if pose := cfgStr(m, "pose"); pose != "" {
				el.Pos = template.CSS(pos) // karakter: ukuran dari size (px), bukan lebar %
				el.Sticker = CharacterSVG(pose, CharacterAttire(v.ThemeSlug), size)
			} else {
				el.Pos = withWidth(bandStickerWidthPct(size))
				el.Sticker = OrnamentSVG(cfgStr(m, "set"), "full")
			}
			out = append(out, el)
		case "tombol":
			u := cfgStr(m, "url")
			if !strings.HasPrefix(u, "https://") {
				continue // lapis kedua di atas pola skema ^https://
			}
			el := BandEl{Kind: kind, Pos: withWidth(cfgNum(m, "w")), Label: cfgStr(m, "label"), URL: u}
			if cfgEnum(m, "style", "penuh", "penuh", "garis") == "garis" {
				el.BtnClass = " ghost"
			}
			out = append(out, el)
		case "pemisah":
			style := cfgEnum(m, "style", "garis", "garis", "ornamen", "titik")
			el := BandEl{Kind: kind, Pos: withWidth(cfgNum(m, "w")), SepStyle: style}
			if style == "ornamen" {
				el.Sticker = OrnamentSVG(v.Token.Ornament.Set, "light")
			}
			out = append(out, el)
		}
	}
	return out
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
