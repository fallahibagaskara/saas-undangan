package render

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

func testSnapshot() *Snapshot {
	tok, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","radius":"soft"}`))
	if err != nil {
		panic(err)
	}
	return &Snapshot{
		InvitationID: uuid.New(),
		Slug:         "sela-dimas",
		Version:      1,
		ThemeSlug:    "siger-emas",
		Token:        tok,
		Data: InvitationData{
			BrideName: "Sela", BrideFullName: "Sela Ayu Lestari", BrideParents: "Bapak Rengga & Ibu Yanti",
			GroomName: "Dimas", GroomFullName: "Dimas Arya Pratama", GroomParents: "Bapak Saha & Ibu Saha",
			Quote: "Dan di antara tanda-tanda kebesaran-Nya...", ClosingText: "Terima kasih atas doa restu Anda.",
			MotionPreset: "lembut",
			Events: []Event{
				{Kind: "akad", Date: "2027-06-20", Time: "08:00", Venue: "Gedung Serbaguna Melati", Address: "Jl. Melati No. 10, Jakarta", MapsURL: "https://maps.google.com/?q=Melati"},
				{Kind: "resepsi", Date: "2027-06-20", Time: "11:00", Venue: "Gedung Serbaguna Melati", Address: "Jl. Melati No. 10, Jakarta"},
			},
			Accounts: []Account{{Bank: "BCA", Holder: "Sela Ayu Lestari", Number: "1234567890"}},
		},
		Sections: []Section{
			{Type: "cover", Variant: "default", Enabled: true, Config: map[string]any{"latar": "ornamen", "showCountdown": true}},
			{Type: "couple", Variant: "default", Enabled: true, Config: map[string]any{"showParents": true}},
			{Type: "events", Variant: "default", Enabled: true, Config: map[string]any{"showMaps": true, "showCalendar": true}},
			{Type: "gallery", Variant: "default", Enabled: true, Config: map[string]any{"assetIds": []any{}}},
			{Type: "story", Variant: "default", Enabled: true, Config: map[string]any{"entries": []any{map[string]any{"year": "2020", "title": "Awal", "text": "Kami bertemu di kampus."}}}},
			{Type: "rsvp", Variant: "default", Enabled: true, Config: map[string]any{"showGuestCount": true}},
			{Type: "wishes", Variant: "default", Enabled: true, Config: map[string]any{}},
			{Type: "gift", Variant: "default", Enabled: true, Config: map[string]any{"showAccounts": true}},
			{Type: "closing", Variant: "default", Enabled: true, Config: map[string]any{"showCharacter": true, "characterPose": "dadah"}},
		},
	}
}

func TestRenderHTML(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	s := testSnapshot()
	html, size, dur, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	t.Logf("HTML %d byte, render %v", size, dur)
	for _, want := range []string{
		"Sela Ayu Lestari", "Dimas Arya Pratama", "Gedung Serbaguna Melati",
		"20 Juni 2027", "1234567890", "data-guest-name", "data-countdown",
		"og:image", "Buka Undangan", "Kirim Konfirmasi", "Kirim Ucapan",
		"data-motion=\"lembut\"", "data-pose=\"sapa\"", "data-pose=\"dadah\"",
		// Momen Buka Undangan: cover aktif -> halaman mulai terkunci.
		"data-cover=\"1\"", "classList.add('locked')", "html.locked .cover",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML tidak memuat %q", want)
		}
	}
	if size > 100*1024 {
		t.Errorf("HTML %d byte melebihi target 100 KB", size)
	}
}

// TestRenderTokenFontRadiusDipakai membuktikan token fonts & radius tema
// benar-benar dikonsumsi CSS template (matriks tema §6 butir 1–2): dua tema
// dengan font/radius berbeda menghasilkan deklarasi CSS berbeda, dan tema
// lama (Fraunces + Plus Jakarta Sans + soft) mempertahankan tampilan persis
// seperti sebelum token dikonsumsi (fallback aman).
func TestRenderTokenFontRadiusDipakai(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	renderDenganToken := func(tokenJSON string) string {
		tok, err := validate.ParseDesignToken([]byte(tokenJSON))
		if err != nil {
			t.Fatalf("ParseDesignToken: %v", err)
		}
		s := testSnapshot()
		s.Token = tok
		html, _, _, err := r.RenderHTML(s)
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		return html
	}

	// Tema lama (testSnapshot): stack & radius bawaan tidak berubah.
	lama := renderDenganToken(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","radius":"soft"}`)
	for _, want := range []string{
		`--f-display:"Fraunces",Georgia,serif`,
		`--f-body:"Plus Jakarta Sans",system-ui,-apple-system,sans-serif`,
		"--r-frame:18px", "--r-card:16px", "--r-media:12px",
		"font-family:var(--f-body)", "font-family:var(--f-display)", "border-radius:var(--r-card)",
	} {
		if !strings.Contains(lama, want) {
			t.Errorf("tema lama: HTML tidak memuat %q", want)
		}
	}

	// Tema geometris (Jost/Inter, radius sharp) vs tema klasik
	// (Cormorant Garamond/Lora, radius round): CSS harus beda nyata.
	geo := renderDenganToken(`{"colors":{"bg":"#FAF5EC","surface":"#FFFFFF","text":"#2A2320","accent":"#7E2A20","muted":"#7C6A5C","accentText":"#FFFFFF"},"fonts":{"display":"Jost","body":"Inter"},"layout":"belah","ornament":{"set":"ulos","density":"full"},"radius":"sharp"}`)
	klasik := renderDenganToken(`{"colors":{"bg":"#FAFAF6","surface":"#FFFFFF","text":"#2C332A","accent":"#47744A","muted":"#646E5F","accentText":"#FFFFFF"},"fonts":{"display":"Cormorant Garamond","body":"Lora","script":"Great Vibes"},"layout":"lengkung","ornament":{"set":"melati","density":"full"},"radius":"round"}`)
	for _, want := range []string{`--f-display:"Jost","Plus Jakarta Sans",system-ui,sans-serif`, `--f-body:"Inter",system-ui,-apple-system,sans-serif`, "--r-frame:6px", "--r-card:6px"} {
		if !strings.Contains(geo, want) {
			t.Errorf("tema geometris: HTML tidak memuat %q", want)
		}
	}
	for _, want := range []string{`--f-display:"Cormorant Garamond",Georgia,serif`, `--f-body:"Lora",Georgia,serif`, `--f-script:"Great Vibes",cursive`, "--r-frame:28px", "--r-card:24px"} {
		if !strings.Contains(klasik, want) {
			t.Errorf("tema klasik: HTML tidak memuat %q", want)
		}
	}
	if strings.Contains(geo, "--r-frame:28px") || strings.Contains(klasik, "--r-frame:6px") {
		t.Error("skala radius tertukar antar tema")
	}
}

func TestRenderTanpaCoverTidakMengunci(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	s := testSnapshot()
	for i := range s.Sections {
		if s.Sections[i].Type == "cover" {
			s.Sections[i].Enabled = false
		}
	}
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(html, "data-cover") {
		t.Error("tanpa cover aktif, HTML tidak boleh memuat data-cover (halaman tidak terkunci)")
	}
}

func TestRenderEscapesUserInput(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	s := testSnapshot()
	s.Data.BrideName = `<script>alert("xss")</script>`
	s.Data.ClosingText = `"><img src=x onerror=alert(1)>`
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(html, "<script>alert") || strings.Contains(html, "<img src=x onerror") {
		t.Fatal("input user TIDAK ter-escape di HTML (XSS!)")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatal("input user seharusnya tampil ter-escape (&lt;script&gt;)")
	}
}

// TestCharacterAttireMatriks membuktikan pemetaan slug→busana batch tema 1
// (matriks §5.2): 6 set baru terpetakan, siger tetap, tema adat yang belum
// punya set sendiri & tema lain jatuh ke modern (fallback terencana).
func TestCharacterAttireMatriks(t *testing.T) {
	cases := map[string]string{
		"siger-emas":      "siger",
		"paes-ageng":      "paes",
		"suntiang-gadang": "suntiang",
		"ulos-hangoluan":  "ulos",
		"kamboja-bali":    "bali",
		"pinto-aceh":      "muslim",
		"sulam-melayu":    "muslim",
		"sekar-arum":      "muslim",
		"melati-putih":    "muslim",
		"nur-cahaya":      "muslim",
		"taman-syukur":    "muslim",
		"fitri-kembali":   "muslim",
		"mawar-gading":    "klasik-eropa",
		"kamelia-putih":   "klasik-eropa",
		"kala-rindu":      "klasik-eropa",
		"puspa-kirana":    "klasik-eropa",
		"surat-gading":    "klasik-eropa",
		// Fallback terencana: adat tanpa set sendiri + semua tema lain.
		"songket-palembang": "modern",
		"mega-mendung":      "modern",
		"arunika":           "modern",
		"tema-ngawur":       "modern",
	}
	for slug, want := range cases {
		if got := CharacterAttire(slug); got != want {
			t.Errorf("CharacterAttire(%q) = %q, mau %q", slug, got, want)
		}
	}
	// Setiap set terpetakan harus lolos validasi CharacterSVG (tidak
	// terdegradasi diam-diam ke modern) dan termuat di atribut data-attire.
	for _, attire := range []string{"paes", "suntiang", "ulos", "bali", "muslim", "klasik-eropa"} {
		svg := string(CharacterSVG("berdua", attire, "sedang"))
		if !strings.Contains(svg, `data-attire="`+attire+`"`) {
			t.Errorf("CharacterSVG attire %q tidak termuat di SVG", attire)
		}
	}
	// Penanda visual khas tiap set baru harus ada di gambarnya.
	marks := map[string]string{
		"paes":         "char-goyang",   // cunduk mentul paes
		"suntiang":     "char-suntiang", // kipas busur suntiang
		"ulos":         "char-ulos",     // selempang ulos
		"bali":         "char-kamboja",  // bunga kamboja di udeng/gelung
		"muslim":       "C123 27",       // lengkung atas draperi hijab (path khas)
		"klasik-eropa": "M75 92",        // dasi kupu-kupu jas berekor
	}
	for attire, mark := range marks {
		if svg := string(CharacterSVG("berdua", attire, "sedang")); !strings.Contains(svg, mark) {
			t.Errorf("SVG attire %q tidak memuat penanda %q", attire, mark)
		}
	}
}

// TestOrnamentSets membuktikan 5 set ornamen adat jangkar batch 1 +
// floral/siger/modern terdaftar & menghasilkan SVG; density none kosong;
// set asing jatuh ke modern.
func TestOrnamentSets(t *testing.T) {
	for _, set := range []string{"paes", "suntiang", "ulos", "mega-mendung", "kamboja", "floral", "siger", "modern"} {
		svg := string(OrnamentSVG(set, "full"))
		if !strings.Contains(svg, `class="ornament"`) || !strings.Contains(svg, "</svg>") {
			t.Errorf("OrnamentSVG(%q, full) bukan SVG ornamen utuh", set)
		}
	}
	if got := OrnamentSVG("paes", "none"); got != "" {
		t.Errorf("density none harus kosong, dapat %q", got)
	}
	if asing := string(OrnamentSVG("songket", "full")); asing != string(OrnamentSVG("modern", "full")) {
		t.Error("set belum digambar (songket) harus jatuh ke ornamen modern")
	}
	// Tanda khas mega-mendung: tiga baris kontur opacity bertingkat.
	mm := string(OrnamentSVG("mega-mendung", "full"))
	for _, want := range []string{`opacity="0.45"`, `opacity="0.70"`, `opacity="1.00"`} {
		if !strings.Contains(mm, want) {
			t.Errorf("ornamen mega-mendung tidak memuat %q", want)
		}
	}
}

func TestRenderOG(t *testing.T) {
	s := testSnapshot()
	png, err := RenderOG(s)
	if err != nil {
		t.Fatalf("RenderOG: %v", err)
	}
	if len(png) < 1000 {
		t.Fatalf("OG PNG terlalu kecil: %d byte", len(png))
	}
	if string(png[1:4]) != "PNG" {
		t.Fatal("OG bukan PNG valid")
	}
	t.Logf("OG %d byte", len(png))
}

func TestYoutubeEmbedAllowlist(t *testing.T) {
	if got := youtubeEmbedURL("https://www.youtube.com/watch?v=dQw4w9WgXcQ"); got != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Errorf("youtube watch: %q", got)
	}
	if got := youtubeEmbedURL("https://youtu.be/dQw4w9WgXcQ"); got != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Errorf("youtu.be: %q", got)
	}
	if got := youtubeEmbedURL("https://evil.com/watch?v=x"); got != "" {
		t.Errorf("host jahat harus ditolak, dapat %q", got)
	}
	if got := youtubeEmbedURL("javascript:alert(1)"); got != "" {
		t.Errorf("skema javascript harus ditolak, dapat %q", got)
	}
	if got := youtubeEmbedURL("https://www.youtube.com/watch?v=a/b"); got != "" {
		t.Errorf("id video berisi / harus ditolak, dapat %q", got)
	}
}
