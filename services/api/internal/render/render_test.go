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
// (matriks §5.2) + batch tema 2 (matriks §6.4): semua tema adat kini punya
// set sendiri — songket, tapis, dayak, betawi, encim melengkapi enam set
// batch 1 — dan hanya tema non-adat/asing yang jatuh ke modern.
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
		// Batch tema 2 (matriks §6.4): lima set adat lanjutan.
		"songket-palembang": "songket",
		"tapis-lampung":     "tapis",
		"enggang-dayak":     "dayak",
		"ondel-betawi":      "betawi",
		"mega-mendung":      "encim",
		// Fallback: tema non-adat & slug asing tetap modern.
		"arunika":     "modern",
		"tema-ngawur": "modern",
	}
	for slug, want := range cases {
		if got := CharacterAttire(slug); got != want {
			t.Errorf("CharacterAttire(%q) = %q, mau %q", slug, got, want)
		}
	}
	// Setiap set terpetakan harus lolos validasi CharacterSVG (tidak
	// terdegradasi diam-diam ke modern) dan termuat di atribut data-attire.
	for _, attire := range []string{"paes", "suntiang", "ulos", "bali", "muslim", "klasik-eropa", "songket", "tapis", "dayak", "betawi", "encim"} {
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
		"songket":      "char-songket",  // selempang & kesuhun songket
		"tapis":        "char-tapis",    // sabuk tapis & siger Lampung
		"dayak":        "char-dayak",    // bulu enggang & kalung manik
		"betawi":       "char-betawi",   // rantai emas & mahkota Betawi
		"encim":        "char-encim",    // panel batik & kebaya encim
	}
	for attire, mark := range marks {
		if svg := string(CharacterSVG("berdua", attire, "sedang")); !strings.Contains(svg, mark) {
			t.Errorf("SVG attire %q tidak memuat penanda %q", attire, mark)
		}
	}
}

// TestOrnamentSets membuktikan SELURUH 34 set ornamen matriks §5.1
// (batch 1: paes/suntiang/ulos/mega-mendung/kamboja/floral/siger/modern;
// batch 2: 27 set sisanya) terdaftar, menghasilkan SVG utuh, dan saling
// berbeda — tidak ada lagi set tema yang jatuh ke fallback modern.
// Density none tetap kosong; nama set asing di luar matriks yang jatuh
// ke modern.
func TestOrnamentSets(t *testing.T) {
	sets := []string{
		"paes", "suntiang", "ulos", "mega-mendung", "kamboja", "floral",
		"siger", "modern", "songket", "pinto-aceh", "tapis", "sulam",
		"enggang", "ondel", "melati", "anggrek", "mawar", "teratai",
		"kamelia", "flamboyan", "bugenvil", "dahlia", "lavender", "sakura",
		"alamanda", "ukiran", "surat", "kota", "garis", "bulan", "geometri",
		"merpati", "cakram", "mei-hua", "kuas",
	}
	seen := map[string]string{}
	for _, set := range sets {
		if !OrnamentSets[set] {
			t.Errorf("set %q belum terdaftar di OrnamentSets", set)
		}
		svg := string(OrnamentSVG(set, "full"))
		if !strings.Contains(svg, `class="ornament"`) || !strings.Contains(svg, "</svg>") {
			t.Errorf("OrnamentSVG(%q, full) bukan SVG ornamen utuh", set)
		}
		if prev, dup := seen[svg]; dup {
			t.Errorf("ornamen %q identik dengan %q — set harus tergambar asli, bukan fotokopi", set, prev)
		}
		seen[svg] = set
		// Varian light juga harus menghasilkan SVG (kecuali memang kosong).
		if light := string(OrnamentSVG(set, "light")); !strings.Contains(light, "</svg>") {
			t.Errorf("OrnamentSVG(%q, light) bukan SVG utuh", set)
		}
	}
	if got := OrnamentSVG("paes", "none"); got != "" {
		t.Errorf("density none harus kosong, dapat %q", got)
	}
	if asing := string(OrnamentSVG("set-ngawur", "full")); asing != string(OrnamentSVG("modern", "full")) {
		t.Error("set asing di luar matriks harus jatuh ke ornamen modern")
	}
	// Tanda khas mega-mendung: tiga baris kontur opacity bertingkat.
	mm := string(OrnamentSVG("mega-mendung", "full"))
	for _, want := range []string{`opacity="0.45"`, `opacity="0.70"`, `opacity="1.00"`} {
		if !strings.Contains(mm, want) {
			t.Errorf("ornamen mega-mendung tidak memuat %q", want)
		}
	}
}

// TestRenderSnapshotBatchTema2 merender snapshot penuh untuk tema-tema
// yang sebelum batch 2 tampil dengan ornamen/busana fallback modern
// (songket-palembang, melati-putih, enggang-dayak, ondel-betawi,
// mega-mendung) dan membuktikan ornamen & busana aslinya kini tampil —
// dan snapshotnya berbeda dari varian fallback modern-nya. Token persis
// seed Lampiran A matriks.
func TestRenderSnapshotBatchTema2(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	cases := []struct {
		slug    string
		token   string
		attire  string
		markSVG string // penanda khas ornamen asli di HTML snapshot
	}{
		{
			slug:   "songket-palembang",
			token:  `{"colors":{"bg":"#FBF4EA","surface":"#FFFDF8","text":"#40222A","accent":"#8E2A3C","muted":"#80635B","accentText":"#FFFFFF"},"fonts":{"display":"Playfair Display","body":"Plus Jakarta Sans","script":"Great Vibes"},"layout":"lengkung","ornament":{"set":"songket","density":"full"},"radius":"soft"}`,
			attire: "songket",
			// Deret tumpal songket mulai dari x=16 pada density full.
			markSVG: "M16 24 L24 12 L32 24",
		},
		{
			slug:   "melati-putih",
			token:  `{"colors":{"bg":"#FAFAF6","surface":"#FFFFFF","text":"#2C332A","accent":"#47744A","muted":"#646E5F","accentText":"#FFFFFF"},"fonts":{"display":"Cormorant Garamond","body":"Plus Jakarta Sans","script":"Great Vibes"},"layout":"lengkung","ornament":{"set":"melati","density":"full"},"radius":"round"}`,
			attire: "muslim",
			// Kuntum ronce melati di untaian x=52.
			markSVG: `<circle cx="52" cy="6" r="2.5"`,
		},
		{
			slug:   "enggang-dayak",
			token:  `{"colors":{"bg":"#FAF6EF","surface":"#FFFFFF","text":"#26201C","accent":"#B03A2E","muted":"#77675A","accentText":"#FFFFFF"},"fonts":{"display":"Jost","body":"Plus Jakarta Sans"},"layout":"belah","ornament":{"set":"enggang","density":"full"},"radius":"sharp"}`,
			attire: "dayak",
			// Cabang batang garing enggang.
			markSVG: "M180 13 L171 19",
		},
		{
			slug:   "ondel-betawi",
			token:  `{"colors":{"bg":"#FFF8EC","surface":"#FFFFFF","text":"#33302A","accent":"#A84A12","muted":"#746A5D","accentText":"#FFFFFF"},"fonts":{"display":"Jost","body":"Plus Jakarta Sans","script":"Great Vibes"},"layout":"penuh","ornament":{"set":"ondel","density":"light"},"radius":"round"}`,
			attire: "betawi",
			// Sinar kipas kembang kelapa ondel paling kiri.
			markSVG: "M180 26 L154 6",
		},
		{
			slug:   "mega-mendung",
			token:  `{"colors":{"bg":"#EFF5FA","surface":"#FFFFFF","text":"#1E3A4C","accent":"#2E6DA4","muted":"#587182","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans","script":"Great Vibes"},"layout":"penuh","ornament":{"set":"mega-mendung","density":"full"},"radius":"soft"}`,
			attire: "encim",
			// Ornamen mega-mendung batch 1 (sudah asli); yang baru di sini
			// busana encim — penanda SVG-nya kelas char-encim.
			markSVG: "char-encim",
		},
	}
	for _, c := range cases {
		tok, err := validate.ParseDesignToken([]byte(c.token))
		if err != nil {
			t.Fatalf("%s: ParseDesignToken: %v", c.slug, err)
		}
		s := testSnapshot()
		s.ThemeSlug = c.slug
		s.Token = tok
		html, _, _, err := r.RenderHTML(s)
		if err != nil {
			t.Fatalf("%s: RenderHTML: %v", c.slug, err)
		}
		if !strings.Contains(html, `data-attire="`+c.attire+`"`) {
			t.Errorf("%s: snapshot tidak memuat data-attire=%q", c.slug, c.attire)
		}
		if !strings.Contains(html, c.markSVG) {
			t.Errorf("%s: snapshot tidak memuat penanda ornamen/busana asli %q", c.slug, c.markSVG)
		}
		// Bandingkan dengan varian fallback: token sama tetapi set
		// ornamen dipaksa "modern" — HTML-nya WAJIB berbeda.
		fbTok, err := validate.ParseDesignToken([]byte(strings.Replace(c.token, `"set":"`+tok.Ornament.Set+`"`, `"set":"modern"`, 1)))
		if err != nil {
			t.Fatalf("%s: ParseDesignToken fallback: %v", c.slug, err)
		}
		fs := testSnapshot()
		fs.ThemeSlug = c.slug
		fs.Token = fbTok
		fbHTML, _, _, err := r.RenderHTML(fs)
		if err != nil {
			t.Fatalf("%s: RenderHTML fallback: %v", c.slug, err)
		}
		if html == fbHTML {
			t.Errorf("%s: snapshot identik dengan varian fallback modern — ornamen asli tidak tampil", c.slug)
		}
	}
}

// snapshotV2 merakit snapshot uji diferensiasi v2: snapshot baku +
// foto mempelai sungguhan (agar bentuk bingkai foto G4 terender).
func snapshotV2(t *testing.T, tokenJSON string) *Snapshot {
	t.Helper()
	tok, err := validate.ParseDesignToken([]byte(tokenJSON))
	if err != nil {
		t.Fatalf("ParseDesignToken: %v", err)
	}
	s := testSnapshot()
	s.Token = tok
	s.Assets = map[string]AssetView{
		"foto-wanita": {StorageKey: "bride.jpg", Kind: "image"},
		"foto-pria":   {StorageKey: "groom.jpg", Kind: "image"},
	}
	for i := range s.Sections {
		if s.Sections[i].Type == "couple" {
			s.Sections[i].Config = map[string]any{
				"showParents":       true,
				"bridePhotoAssetId": "foto-wanita",
				"groomPhotoAssetId": "foto-pria",
			}
		}
	}
	return s
}

// TestRenderDiferensiasiStrukturalV2 adalah bukti gelombang 1
// diferensiasi tema v2 (research/theme-differentiation-v2.md §7.3):
// tema perwakilan tiap keluarga — dengan token persis hasil migrasi
// 00019 — menghasilkan snapshot yang berbeda STRUKTURAL (penempatan
// ornamen di sepanjang halaman, bentuk bingkai foto, ritme latar,
// tekstur, skala huruf), bukan hanya beda warna. Token lama tanpa
// field v2 mempertahankan perilaku persis sebelum v2.
func TestRenderDiferensiasiStrukturalV2(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	render := func(tokenJSON string) string {
		html, size, _, err := r.RenderHTML(snapshotV2(t, tokenJSON))
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		if size > 100*1024 {
			t.Errorf("snapshot %d byte melebihi anggaran 100 KB", size)
		}
		return html
	}
	warna := `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans","script":"Great Vibes"}`
	adat := render(`{` + warna + `,"layout":"lengkung","ornament":{"set":"siger","density":"full","placement":"penuh"},"photo":{"shape":"lengkung"},"rhythm":"panel","texture":"motif","type":{"scale":"klasik"},"radius":"soft"}`)
	floral := render(`{` + warna + `,"layout":"lengkung","ornament":{"set":"melati","density":"full","placement":"header"},"photo":{"shape":"lengkung"},"rhythm":"selang","texture":"none","type":{"scale":"klasik"},"radius":"round"}`)
	modern := render(`{` + warna + `,"layout":"penuh","ornament":{"set":"kota","density":"light","placement":"cover"},"photo":{"shape":"kotak"},"rhythm":"panel","texture":"none","type":{"scale":"editorial"},"radius":"sharp"}`)
	klasik := render(`{` + warna + `,"layout":"lengkung","ornament":{"set":"surat","density":"full","placement":"pembagi"},"photo":{"shape":"bingkai-ganda"},"rhythm":"polos","texture":"kertas","type":{"scale":"klasik"},"radius":"soft"}`)
	lama := render(`{` + warna + `,"layout":"lengkung","ornament":{"set":"siger","density":"full"},"radius":"soft"}`)

	count := func(html, sub string) int { return strings.Count(html, sub) }

	// G1 — penempatan ornamen: adat (penuh) memuat ornamen kepala DAN
	// pembagi di sepanjang halaman; floral hanya kepala; klasik hanya
	// pembagi; modern & tema lama hanya cover + penutup (2 ornamen).
	if n := count(adat, `class="orn-head"`); n < 6 {
		t.Errorf("adat: orn-head = %d, mau >= 6 (satu per section berkepala)", n)
	}
	if n := count(adat, `class="orn-divider"`); n < 6 {
		t.Errorf("adat: orn-divider = %d, mau >= 6 (satu antar-section)", n)
	}
	if n := count(adat, `class="ornament"`); n < 14 {
		t.Errorf("adat: total ornamen = %d, mau >= 14 (cover+penutup+kepala+pembagi)", n)
	}
	if n := count(floral, `class="orn-head"`); n < 6 {
		t.Errorf("floral: orn-head = %d, mau >= 6", n)
	}
	if n := count(floral, `class="orn-divider"`); n != 0 {
		t.Errorf("floral: orn-divider = %d, mau 0 (placement header)", n)
	}
	if n := count(klasik, `class="orn-divider"`); n < 6 {
		t.Errorf("klasik: orn-divider = %d, mau >= 6", n)
	}
	if n := count(klasik, `class="orn-head"`); n != 0 {
		t.Errorf("klasik: orn-head = %d, mau 0 (placement pembagi)", n)
	}
	for name, html := range map[string]string{"modern": modern, "lama": lama} {
		if n := count(html, `class="ornament"`); n != 2 {
			t.Errorf("%s: total ornamen = %d, mau tepat 2 (cover + penutup)", name, n)
		}
		if strings.Contains(html, "orn-head") && !strings.Contains(html, ".orn-head .ornament") {
			t.Errorf("%s: markup orn-head bocor pada placement cover", name)
		}
		if strings.Contains(html, `class="orn-divider"`) {
			t.Errorf("%s: markup orn-divider bocor pada placement cover", name)
		}
	}

	// G4 — bentuk bingkai foto: atribut + aturan CSS bentuk per tema,
	// dan foto mempelai memakai kelas .photo.
	for name, tc := range map[string]struct{ html, shape string }{
		"adat":   {adat, "lengkung"},
		"floral": {floral, "lengkung"},
		"modern": {modern, "kotak"},
		"klasik": {klasik, "bingkai-ganda"},
	} {
		if !strings.Contains(tc.html, `data-photo="`+tc.shape+`"`) {
			t.Errorf("%s: data-photo=%q tidak ada", name, tc.shape)
		}
		if !strings.Contains(tc.html, `class="photo"`) {
			t.Errorf("%s: foto mempelai tidak memakai kelas .photo", name)
		}
	}
	if !strings.Contains(adat, `html[data-photo="lengkung"] .photo{border-radius:999px 999px`) {
		t.Error("aturan CSS bingkai lengkung tidak ada")
	}
	if !strings.Contains(klasik, `html[data-photo="bingkai-ganda"] .photo{box-shadow:0 0 0 4px`) {
		t.Error("aturan CSS bingkai-ganda tidak ada")
	}
	// Atribut data-photo hanya diperiksa di tag <html> — string yang sama
	// sah muncul di aturan CSS untuk tema yang memang berbentuk.
	tagHTML := lama
	if i := strings.Index(tagHTML, ">"); i >= 0 {
		tagHTML = tagHTML[:i]
	}
	if strings.Contains(tagHTML, "data-photo=") {
		t.Error("tema lama tidak boleh memuat atribut data-photo di <html> (perlakuan foto lama)")
	}

	// G5 — ritme & tekstur: atribut + aturan + tile motif data-URI.
	if !strings.Contains(adat, `data-rhythm="panel"`) || !strings.Contains(adat, `section#acara`) {
		t.Error("adat: atribut ritme panel tidak ada")
	}
	if !strings.Contains(floral, `data-rhythm="selang"`) ||
		!strings.Contains(floral, `html[data-rhythm="selang"] section:nth-of-type(2n){background:var(--c-surface)}`) {
		t.Error("floral: ritme selang tidak terender")
	}
	i := strings.Index(adat, "--tx-motif:")
	if i < 0 {
		t.Fatal("adat (tekstur motif): --tx-motif tidak ada")
	}
	tx := adat[i:]
	if j := strings.Index(tx, ";"); j >= 0 {
		tx = tx[:j]
	}
	if !strings.Contains(tx, `url("data:image/svg+xml,`) || !strings.Contains(tx, "%23") {
		t.Errorf("adat: tile tekstur motif bukan data-URI SVG ter-encode: %.80s", tx)
	}
	if strings.Contains(tx, "var(--c-accent)") {
		t.Error("adat: data-URI tekstur masih memuat var(--c-accent) — variabel CSS tidak berlaku di dalam url()")
	}
	if strings.Contains(modern, "--tx-motif:") || strings.Contains(klasik, "--tx-motif:") {
		t.Error("tekstur none/kertas tidak boleh memuat --tx-motif")
	}
	if !strings.Contains(klasik, `data-texture="kertas"`) ||
		!strings.Contains(klasik, `html[data-texture="kertas"] body{background-image:repeating-linear-gradient`) {
		t.Error("klasik: tekstur kertas tidak terender")
	}

	// G6 — skala tipografi: variabel ukuran per skala + pola kepala
	// editorial rata kiri.
	if !strings.Contains(modern, "--s-h2:38px") || !strings.Contains(modern, `data-scale="editorial"`) {
		t.Error("modern: skala editorial tidak terender")
	}
	if !strings.Contains(modern, `html[data-scale="editorial"] section:not(.cover){text-align:left}`) {
		t.Error("pola kepala editorial (rata kiri) tidak ada di CSS")
	}
	if !strings.Contains(lama, "--s-h2:30px") || !strings.Contains(lama, "--s-cover:44px") {
		t.Error("tema lama: skala klasik harus mempertahankan ukuran template lama persis")
	}

	// Perbedaan struktural lintas keluarga TIDAK boleh bisa dijelaskan
	// oleh warna: penanda markup struktural adat vs modern berlawanan.
	if adat == modern {
		t.Fatal("snapshot adat dan modern identik — diferensiasi struktural gagal total")
	}
}

// TestRenderKunciGulirResetPosisi mengunci perbaikan gulir sebelum
// dibuka: kunci berlaku di html DAN body, dan skrip pembuka mereset
// posisi gulir sejak klik (bukan hanya sesudah tirai terangkat) agar
// tamu yang menggeser halaman di balik tirai tetap mendarat di atas.
func TestRenderKunciGulirResetPosisi(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	html, _, _, err := r.RenderHTML(testSnapshot())
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(html, "html.locked,html.locked body{overflow:hidden}") {
		t.Error("kunci gulir harus mencakup body (html.locked body), bukan html saja")
	}
	if n := strings.Count(html, "window.scrollTo(0,0)"); n < 2 {
		t.Errorf("window.scrollTo(0,0) muncul %d kali, mau >= 2 (sejak klik + sesudah tirai terangkat)", n)
	}
	i := strings.Index(html, "window.scrollTo(0,0)")
	j := strings.Index(html, "cover.classList.add('closed')")
	if i < 0 || j < 0 || i > j {
		t.Error("reset gulir pertama harus terjadi SEBELUM tirai mulai terangkat (di awal handler klik)")
	}
	// Tirai kedap tidak regresi: latar cover terkunci tetap ada.
	k := strings.Index(html, "html.locked .cover{")
	if k < 0 || !strings.Contains(html[k:], "background:var(--c-bg)") {
		t.Error("latar kedap tirai cover (perbaikan bug bertumpuk) hilang — regresi")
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

// TestRenderCoverTiraiKedapSebelumDibuka mengunci keadaan BELUM dibuka
// (bug lapangan 2026-12-08, tema Arunika): cover yang menjadi tirai
// (html.locked .cover, position:fixed) WAJIB berlatar kedap. Tanpa latar,
// cover transparan dan — karena position:fixed mengeluarkannya dari alur
// dokumen — section sesudahnya mulai dari titik yang sama di viewport dan
// TAMPIL MENEMBUS tirai: eyebrow/judul Mempelai tercetak di dalam area
// cover dan ilustrasi pasangan section mempelai tampil kedua kalinya
// menimpa teks "Kepada Yth." pada cover.
func TestRenderCoverTiraiKedapSebelumDibuka(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	tok, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF7F0","surface":"#FFFFFF","text":"#24382E","accent":"#C6A15B","muted":"#7A6F63","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"penuh","ornament":{"set":"floral","density":"light"},"radius":"soft"}`))
	if err != nil {
		t.Fatalf("ParseDesignToken Arunika: %v", err)
	}
	s := testSnapshot()
	s.ThemeSlug = "arunika"
	s.Token = tok
	s.Sections = []Section{
		{Type: "cover", Variant: "default", Enabled: true, Config: map[string]any{"latar": "ornamen"}},
		{Type: "couple", Variant: "default", Enabled: true, Config: map[string]any{"showParents": true}},
	}
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(html, `data-cover="1"`) {
		t.Fatalf("snapshot ber-cover harus memuat data-cover=\"1\" (mode terkunci)")
	}
	// Ekstrak aturan tirai dari blok <style> dan periksa isinya.
	i := strings.Index(html, "html.locked .cover{")
	if i < 0 {
		t.Fatalf("aturan html.locked .cover tidak ditemukan di CSS")
	}
	rule := html[i:]
	if j := strings.Index(rule, "}"); j >= 0 {
		rule = rule[:j]
	}
	for _, want := range []string{"position:fixed", "inset:0", "background:var(--c-bg)"} {
		if !strings.Contains(rule, want) {
			t.Errorf("aturan tirai cover tidak memuat %q — isi di bawah tirai akan menembus (aturan: %s)", want, rule)
		}
	}
	// Struktur: tepat satu cover dan satu section mempelai (yang terlihat
	// dobel di lapangan adalah kebocoran visual, bukan duplikasi markup).
	if n := strings.Count(html, `id="cover"`); n != 1 {
		t.Errorf("jumlah section cover = %d, want 1", n)
	}
	if n := strings.Count(html, `id="mempelai"`); n != 1 {
		t.Errorf("jumlah section mempelai = %d, want 1", n)
	}
	// Tanpa cover aktif tidak boleh ada mode terkunci sama sekali.
	s2 := testSnapshot()
	s2.Sections = []Section{
		{Type: "cover", Variant: "default", Enabled: false, Config: map[string]any{}},
		{Type: "couple", Variant: "default", Enabled: true, Config: map[string]any{}},
	}
	html2, _, _, err := r.RenderHTML(s2)
	if err != nil {
		t.Fatalf("RenderHTML tanpa cover: %v", err)
	}
	if strings.Contains(html2, `data-cover="1"`) {
		t.Errorf("cover nonaktif tidak boleh memicu data-cover=\"1\"")
	}
}
