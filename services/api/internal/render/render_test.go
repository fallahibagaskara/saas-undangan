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

// TestOrnamentTileURITanpaVariabelCSS mengunci perbaikan QA-T2-01:
// data-URI tekstur motif adalah dokumen SVG terpisah yang TIDAK
// mewarisi variabel CSS halaman, jadi hasil OrnamentTileURI untuk
// SEMUA set tidak boleh memuat "var(--" apa pun — var(--c-accent) dan
// var(--c-accent-text) (detail kecil set ulos/cakram/floral/sakura/
// surat) harus sudah terganti hex tema. "#" ter-encode menjadi "%23".
func TestOrnamentTileURITanpaVariabelCSS(t *testing.T) {
	const aksen, aksenTeks = "#7A4A2B", "#FBF3EC"
	// Peta berisi 34 set matriks §5.1 + "modern" (fallback) = 35 entri;
	// invarian berlaku untuk semuanya, fallback ikut diperiksa.
	if len(OrnamentSets) != 35 {
		t.Fatalf("OrnamentSets berisi %d set, mau 35 (34 matriks §5.1 + modern)", len(OrnamentSets))
	}
	for set := range OrnamentSets {
		uri := OrnamentTileURI(set, aksen, aksenTeks)
		if uri == "" {
			t.Errorf("OrnamentTileURI(%q) kosong — tekstur hilang", set)
			continue
		}
		if strings.Contains(uri, "var(--") {
			t.Errorf("OrnamentTileURI(%q) masih memuat variabel CSS — bocor ke data-URI", set)
		}
		if !strings.Contains(uri, "%237A4A2B") {
			t.Errorf("OrnamentTileURI(%q) tidak memuat hex aksen ter-encode", set)
		}
	}
	// Lima set berdetail accent-text: hex accentText harus benar-benar
	// muncul di hasil, bukan sekadar variabelnya yang hilang.
	for _, set := range []string{"ulos", "cakram", "floral", "sakura", "surat"} {
		if uri := OrnamentTileURI(set, aksen, aksenTeks); !strings.Contains(uri, "%23FBF3EC") {
			t.Errorf("OrnamentTileURI(%q) tidak memuat hex accentText ter-encode — detail accent-text belum tersubstitusi", set)
		}
	}
	// Hex tak sah → "" (tanpa tekstur), untuk kedua warna.
	if uri := OrnamentTileURI("siger", "merah", aksenTeks); uri != "" {
		t.Error("aksen tak sah harus menghasilkan \"\" (tanpa tekstur)")
	}
	if uri := OrnamentTileURI("siger", aksen, "#FFF"); uri != "" {
		t.Error("accentText tak sah harus menghasilkan \"\" (tanpa tekstur)")
	}
	// Set asing jatuh ke modern, tetap bersih dari variabel.
	if uri := OrnamentTileURI("set-ngawur", aksen, aksenTeks); uri == "" || strings.Contains(uri, "var(--") {
		t.Error("set asing harus jatuh ke tile modern yang bersih variabel")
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
	// Bingkai-ganda Klasik (§7.2, QA-T2-02): siluet oval radius 50%
	// dikelilingi cincin ganda box-shadow — bukan foto kotak bercincin.
	if !strings.Contains(klasik, `html[data-photo="bingkai-ganda"] .photo{border-radius:50%;box-shadow:0 0 0 4px var(--c-bg),0 0 0 6px var(--c-accent)}`) {
		t.Error("aturan CSS bingkai-ganda (oval + cincin ganda) tidak ada")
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
	if strings.Contains(tx, "var(--") {
		t.Error("adat: data-URI tekstur masih memuat variabel CSS — variabel tidak berlaku di dalam url()")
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

// ---------- Fase A editor: konsumsi display + eyebrow/heading + §3.3 ----------

// sectionHTML memotong potongan satu section dari HTML utuh (dari
// tag <section pemilik id itu sampai section berikutnya) untuk asersi
// terarah. Pencarian mundur diperlukan karena atribut class — yang
// justru diperiksa — mendahului atribut id di dalam tag.
func sectionHTML(t *testing.T, html, id string) string {
	t.Helper()
	i := strings.Index(html, `id="`+id+`"`)
	if i < 0 {
		t.Fatalf("section id=%q tidak ditemukan", id)
	}
	start := strings.LastIndex(html[:i], "<section")
	if start < 0 {
		t.Fatalf("tag <section untuk id=%q tidak ditemukan", id)
	}
	rest := html[start:]
	if j := strings.Index(rest[1:], "<section"); j >= 0 {
		return rest[:j+1]
	}
	return rest
}

// TestRenderFaseADisplayTerkonsumsi membuktikan SETIAP properti
// display §3.1 + eyebrow/heading §3.2 + enum §3.3 benar-benar mengubah
// keluaran render pada sumbu yang diklaim (pelajaran token fiktif:
// tidak ada nilai skema tanpa konsumsi yang teruji).
func TestRenderFaseADisplayTerkonsumsi(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	tok, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","radius":"soft","ornament":{"set":"siger","density":"full","placement":"penuh"},"swatches":{"aksen":"#B08D57","sogan":"#5B3A29","redup":"#8A7360"}}`))
	if err != nil {
		t.Fatalf("ParseDesignToken: %v", err)
	}
	s := testSnapshot()
	s.Token = tok
	s.Sections = []Section{
		{Type: "cover", Variant: "default", Enabled: true, Config: map[string]any{"latar": "ornamen", "charSize": "besar", "valign": "bawah"}},
		{Type: "couple", Variant: "default", Enabled: true, Config: map[string]any{
			"showParents": true, "eyebrow": "Pengantin", "heading": "Dua Insan Satu Tujuan",
			"display": map[string]any{"align": "kiri", "spacing": "longgar", "titleSize": "besar", "accent": "sogan", "surface": "kartu", "ornament": "penuh"},
		}},
		{Type: "events", Variant: "default", Enabled: true, Config: map[string]any{
			"style":   "garis",
			"display": map[string]any{"align": "kanan", "ornament": "sembunyi"},
		}},
		{Type: "gallery", Variant: "default", Enabled: true, Config: map[string]any{
			"assetIds": []any{}, "columns": float64(3), "ratio": "landscape",
			"display": map[string]any{"surface": "aksen-lembut", "accent": "aksen"},
		}},
		{Type: "story", Variant: "default", Enabled: true, Config: map[string]any{
			"entries":      []any{map[string]any{"year": "2020", "title": "Awal", "text": "Kami bertemu di kampus."}},
			"linePosition": "tengah",
			"display":      map[string]any{"titleSize": "kecil"},
		}},
		{Type: "wishes", Variant: "default", Enabled: true, Config: map[string]any{"heading": "Kirim <b>Ucapan</b>"}},
		{Type: "closing", Variant: "default", Enabled: true, Config: map[string]any{
			"eyebrow": "Sampai Jumpa", "heading": "Penutup Kami",
			"display": map[string]any{"ornament": "sembunyi"},
		}},
	}
	html, size, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if size > 100*1024 {
		t.Errorf("HTML %d byte melebihi anggaran 100 KB", size)
	}

	// Aturan CSS Fase A harus ada di blok gaya.
	for _, want := range []string{
		"section.al-kiri{text-align:left}",
		"section.al-kanan{text-align:right}",
		"section.sp-longgar{padding-top:92px;padding-bottom:92px}",
		"section.sz-besar h2{font-size:calc(var(--s-h2)*1.28)}",
		"section.sz-kecil h2{font-size:calc(var(--s-h2)*.78)}",
		"section.sf-kartu .wrap{background:var(--c-surface)",
		"section.sf-aksen .wrap{background:color-mix(in srgb,var(--sec-accent,var(--c-accent)) 10%",
		".ornament{--c-accent:var(--sec-accent,var(--c-accent))}",
		"background:var(--sec-accent,var(--c-accent))",
		".cover.va-bawah{justify-content:flex-end}",
		".gallery.gal-3{grid-template-columns:repeat(3,1fr)}",
		".gallery.gal-landscape img",
		"section.ev-garis .card{background:none",
		"section.st-tengah .story{text-align:center",
		".cl-kartu .profile{",
		".cl-berdampingan{flex-direction:row",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("CSS Fase A tidak memuat %q", want)
		}
	}

	// Cover §3.3: valign bawah + karakter besar (208px).
	cover := sectionHTML(t, html, "cover")
	if !strings.Contains(cover, "va-bawah") {
		t.Error("cover: kelas va-bawah tidak ada pada section cover")
	}
	if !strings.Contains(cover, "height:208px") {
		t.Error("cover: charSize besar tidak terkonsumsi (karakter harus 208px)")
	}

	// Couple: semua sumbu display + timpaan judul.
	couple := sectionHTML(t, html, "mempelai")
	for _, want := range []string{
		`class="reveal al-kiri sp-longgar sz-besar sf-kartu"`,
		`style="--sec-accent:#5B3A29"`,
		`<p class="eyebrow">Pengantin</p>`,
		`<h2>Dua Insan Satu Tujuan</h2>`,
	} {
		if !strings.Contains(couple, want) {
			t.Errorf("couple: tidak memuat %q", want)
		}
	}
	if strings.Contains(html, "Dua Hati, Satu Tujuan") {
		t.Error("heading bawaan couple masih tampil walau ditimpa pengguna")
	}

	// Events: rata kanan + gaya garis; ornamen sembunyi meniadakan
	// kepala DAN pembagi untuk section ini walau placement tema penuh.
	events := sectionHTML(t, html, "acara")
	if !strings.Contains(events, "al-kanan") || !strings.Contains(events, "ev-garis") {
		t.Error("events: kelas al-kanan / ev-garis tidak ada")
	}
	if strings.Contains(events, "orn-head") {
		t.Error("events: display.ornament=sembunyi harus meniadakan ornamen kepala")
	}
	if n := strings.Count(html, `class="orn-divider"`); n != 4 {
		t.Errorf("orn-divider = %d, mau 4 (5 antar-section dikurangi 1 yang disembunyikan events)", n)
	}

	// Gallery: permukaan aksen-lembut + swatch aksen + kolom/rasio §3.3.
	gallery := sectionHTML(t, html, "galeri")
	for _, want := range []string{`sf-aksen`, `style="--sec-accent:#B08D57"`, `gal-3`, `gal-landscape`} {
		if !strings.Contains(gallery, want) {
			t.Errorf("gallery: tidak memuat %q", want)
		}
	}

	// Story: garis tengah + judul kecil.
	story := sectionHTML(t, html, "cerita")
	if !strings.Contains(story, "st-tengah") || !strings.Contains(story, "sz-kecil") {
		t.Error("story: kelas st-tengah / sz-kecil tidak ada")
	}

	// Wishes: heading pengguna ter-escape (bukan HTML mentah).
	wishes := sectionHTML(t, html, "ucapan")
	if !strings.Contains(wishes, `Kirim &lt;b&gt;Ucapan&lt;/b&gt;`) {
		t.Error("wishes: heading pengguna tidak tampil ter-escape")
	}
	if strings.Contains(wishes, "Kirim <b>Ucapan</b>") {
		t.Error("wishes: heading pengguna bocor sebagai HTML mentah (XSS)")
	}

	// Closing: eyebrow/heading tampil; ornamen miliknya disembunyikan.
	closing := sectionHTML(t, html, "penutup")
	if !strings.Contains(closing, `<p class="eyebrow">Sampai Jumpa</p>`) || !strings.Contains(closing, `<h2>Penutup Kami</h2>`) {
		t.Error("closing: eyebrow/heading timpaan tidak tampil")
	}
	if strings.Contains(closing, `class="ornament"`) {
		t.Error("closing: display.ornament=sembunyi harus meniadakan ornamen penutup")
	}
}

// TestRenderFaseAOrnamenDipaksaDanFallbackAksen membuktikan dua tepi:
// (1) display.ornament memaksa ornamen kepala tampil walau placement
// tema hanya cover; (2) kunci swatch yang tidak terdefinisi tema tidak
// merusak render — renderer jatuh ke aksen tema (simpan menolaknya,
// renderer memilih tidak patah).
func TestRenderFaseAOrnamenDipaksaDanFallbackAksen(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	s := testSnapshot() // token tanpa placement (cover) & tanpa swatches
	s.Sections = []Section{
		{Type: "cover", Variant: "default", Enabled: true, Config: map[string]any{"latar": "ornamen"}},
		{Type: "couple", Variant: "default", Enabled: true, Config: map[string]any{
			"display": map[string]any{"ornament": "penuh", "accent": "sogan"},
		}},
		{Type: "gallery", Variant: "default", Enabled: true, Config: map[string]any{"assetIds": []any{}}},
	}
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	couple := sectionHTML(t, html, "mempelai")
	if !strings.Contains(couple, `class="orn-head"`) {
		t.Error("couple: display.ornament=penuh harus memaksa ornamen kepala walau placement tema cover")
	}
	if !strings.Contains(couple, `style="--sec-accent:#7A4A2B"`) {
		t.Error("couple: swatch tak terdefinisi harus jatuh ke aksen tema (#7A4A2B) di --sec-accent")
	}
	gallery := sectionHTML(t, html, "galeri")
	if strings.Contains(gallery, "orn-head") {
		t.Error("gallery: tanpa timpaan tidak boleh ada ornamen kepala pada placement cover")
	}
}

// TestRenderFaseACoupleLayoutOrder membuktikan enum §3.3 couple:
// layout kartu/berdampingan + order pria-dulu dirender lewat jalur
// lentur (.couple-flex), sementara potret + wanita-dulu adalah markup
// lama persis (diuji di TestRenderFaseALegasiTidakBerubah).
func TestRenderFaseACoupleLayoutOrder(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	renderCouple := func(cfg map[string]any) string {
		s := testSnapshot()
		s.Sections = []Section{
			{Type: "couple", Variant: "default", Enabled: true, Config: cfg},
		}
		html, _, _, err := r.RenderHTML(s)
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		return sectionHTML(t, html, "mempelai")
	}
	samping := renderCouple(map[string]any{"layout": "berdampingan", "order": "pria-dulu", "showParents": true})
	for _, want := range []string{
		`class="couple-flex cl-berdampingan ord-pria"`,
		`class="profile profile-b"`, `class="profile profile-g"`,
		`<p class="amp">&amp;</p>`,
		"Sela Ayu Lestari", "Dimas Arya Pratama",
	} {
		if !strings.Contains(samping, want) {
			t.Errorf("berdampingan+pria-dulu: tidak memuat %q", want)
		}
	}
	kartu := renderCouple(map[string]any{"layout": "kartu"})
	if !strings.Contains(kartu, `class="couple-flex cl-kartu"`) || strings.Contains(kartu, "ord-pria") {
		t.Error("kartu: harus couple-flex cl-kartu tanpa ord-pria")
	}
}

// TestRenderFaseALegasiVideoCampuranLive menutup cakupan cabang yang
// tidak ada di testSnapshot(): video, mixed-gallery, livestream tanpa
// properti Fase A harus ter-render dengan tag & teks bawaan persis
// (termasuk jalur video yang membungkus isinya dalam {{with}} aset).
func TestRenderFaseALegasiVideoCampuranLive(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	vidID := uuid.New().String()
	s := testSnapshot()
	s.Assets = map[string]AssetView{
		vidID: {StorageKey: "video/uji.mp4", Kind: "video", ContentType: "video/mp4"},
	}
	s.Sections = []Section{
		{Type: "video", Variant: "default", Enabled: true, Config: map[string]any{"assetId": vidID, "peran": "story", "title": "Film Kami"}},
		{Type: "mixed-gallery", Variant: "default", Enabled: true, Config: map[string]any{"items": []any{map[string]any{"assetId": vidID, "kind": "foto"}}}},
		{Type: "livestream", Variant: "default", Enabled: true, Config: map[string]any{"url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}},
	}
	html, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	for _, want := range []string{
		`<section class="reveal" id="video-story">`,
		`<h2>Film Kami</h2>`,
		`<p class="eyebrow">Galeri</p>`, `<h2>Momen Bahagia</h2>`,
		`<p class="eyebrow">Live Streaming</p>`, `<h2>Saksikan Secara Langsung</h2>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("cabang legasi tidak memuat %q", want)
		}
	}
	body := html[strings.Index(html, "</head>"):]
	for _, marker := range []string{"al-kiri", "sp-longgar", "sz-besar", "sf-kartu", "--sec-accent:", "va-bawah"} {
		if strings.Contains(body, marker) {
			t.Errorf("markup legasi video/campuran/live memuat penanda Fase A %q", marker)
		}
	}
}

// TestRenderFaseALegasiTidakBerubah adalah gerbang regresi Fase A:
// snapshot TANPA satu pun properti baru (keadaan semua data lama)
// tidak boleh memperoleh satu pun penanda Fase A, teks bawaan section
// tetap tampil, dan perbedaan keluaran untuk snapshot yang sama
// terkungkung persis pada titik timpaan (dibuktikan dengan menukar
// kembali titik itu → byte identik). Nilai bawaan yang diset eksplisit
// (charSize sedang, layout potret, order wanita-dulu, columns 2,
// ratio potret, style kartu, linePosition kiri) juga harus gratis —
// keluaran identik dengan tanpa properti sama sekali.
func TestRenderFaseALegasiTidakBerubah(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	render := func(s *Snapshot) string {
		html, _, _, err := r.RenderHTML(s)
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		return html
	}
	lama := render(testSnapshot())
	// Penanda dicari di MARKUP body saja: blok <style> bersama memang
	// memuat aturan Fase A untuk semua snapshot (satu-satunya perubahan
	// byte yang tak terhindarkan bagi data lama — tampilannya tidak
	// berubah karena aturan itu hanya menyentuh kelas yang tidak ada).
	bodyLama := lama[strings.Index(lama, "</head>"):]
	for _, marker := range []string{
		"al-kiri", "al-tengah", "al-kanan", "sp-rapat", "sp-longgar",
		"sz-kecil", "sz-besar", "sf-kartu", "sf-aksen", "--sec-accent:",
		"va-atas", "va-bawah", "gal-3", "gal-landscape", "gal-kotak",
		"ev-garis", "st-tengah", "couple-flex", "cl-kartu",
		"cl-berdampingan", "ord-pria",
	} {
		if strings.Contains(bodyLama, marker) {
			t.Errorf("markup snapshot lama memuat penanda Fase A %q — regresi", marker)
		}
	}
	for _, want := range []string{
		`<p class="eyebrow">Mempelai</p>`, `<h2>Dua Hati, Satu Tujuan</h2>`,
		`<p class="eyebrow">Rangkaian Acara</p>`, `<h2>Save the Date</h2>`,
		`<p class="eyebrow">Galeri</p>`, `<h2>Momen Bahagia</h2>`,
		`<p class="eyebrow">Love Story</p>`, `<h2>Kisah Kami</h2>`,
		`<h2>Konfirmasi Kehadiran</h2>`, `<h2>Kirim Ucapan</h2>`,
		`<p class="eyebrow">Amplop Digital</p>`, `<h2>Tanda Kasih</h2>`,
	} {
		if !strings.Contains(lama, want) {
			t.Errorf("snapshot lama kehilangan teks bawaan %q", want)
		}
	}

	// Nilai bawaan eksplisit = gratis (identik byte).
	eksplisit := testSnapshot()
	for i := range eksplisit.Sections {
		switch eksplisit.Sections[i].Type {
		case "cover":
			eksplisit.Sections[i].Config["charSize"] = "sedang"
			eksplisit.Sections[i].Config["valign"] = "tengah"
		case "couple":
			eksplisit.Sections[i].Config["layout"] = "potret"
			eksplisit.Sections[i].Config["order"] = "wanita-dulu"
		case "events":
			eksplisit.Sections[i].Config["style"] = "kartu"
		case "gallery":
			eksplisit.Sections[i].Config["columns"] = float64(2)
			eksplisit.Sections[i].Config["ratio"] = "potret"
		case "story":
			eksplisit.Sections[i].Config["linePosition"] = "kiri"
		}
	}
	if got := render(eksplisit); got != lama {
		t.Error("nilai bawaan §3.3 yang diset eksplisit mengubah keluaran — harus identik byte")
	}

	// Pengungkungan beda: display align kiri pada couple SAJA →
	// perbedaan tepat satu-satunya adalah kelas pada tag section itu.
	s1 := testSnapshot()
	for i := range s1.Sections {
		if s1.Sections[i].Type == "couple" {
			s1.Sections[i].Config["display"] = map[string]any{"align": "kiri"}
		}
	}
	b1 := render(s1)
	if strings.Replace(b1, `class="reveal al-kiri" id="mempelai"`, `class="reveal" id="mempelai"`, 1) != lama {
		t.Error("display align kiri mengubah keluaran di luar tag section couple")
	}
	// Pengungkungan beda: heading couple SAJA → perbedaan tepat pada
	// teks judul itu.
	s2 := testSnapshot()
	for i := range s2.Sections {
		if s2.Sections[i].Type == "couple" {
			s2.Sections[i].Config["heading"] = "Judul Kustom"
		}
	}
	b2 := render(s2)
	if strings.Replace(b2, `<h2>Judul Kustom</h2>`, `<h2>Dua Hati, Satu Tujuan</h2>`, 1) != lama {
		t.Error("heading timpaan mengubah keluaran di luar teks judul couple")
	}
}

// TestRenderCoverTitleSubtitle mengunci konsumsi title/subtitle config
// cover (sebelumnya nilai mati: ada di skema + editor, tak pernah dibaca
// template). title = timpaan teks h1 cover (bawaan: nama pasangan dari
// data undangan), subtitle = timpaan baris tanggal di bawahnya (bawaan:
// tanggal acara utama). Keduanya teks pengguna -> wajib ter-escape, dan
// cover tanpa keduanya (atau string kosong eksplisit) identik byte
// dengan render lama.
func TestRenderCoverTitleSubtitle(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	render := func(s *Snapshot) string {
		html, _, _, err := r.RenderHTML(s)
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		return html
	}
	setCover := func(s *Snapshot, kv map[string]any) {
		for i := range s.Sections {
			if s.Sections[i].Type == "cover" {
				for k, v := range kv {
					s.Sections[i].Config[k] = v
				}
			}
		}
	}

	lama := render(testSnapshot())
	h1Lama := `<h1><span class="script">Sela &amp; Dimas</span></h1>`
	dateLama := `<p class="date">20 Juni 2027 · 08:00</p>`
	for _, want := range []string{h1Lama, dateLama} {
		if !strings.Contains(lama, want) {
			t.Fatalf("render bawaan tidak memuat %q", want)
		}
	}

	// String kosong eksplisit = tidak diset (identik byte).
	kosong := testSnapshot()
	setCover(kosong, map[string]any{"title": "", "subtitle": ""})
	if got := render(kosong); got != lama {
		t.Error("title/subtitle kosong eksplisit mengubah keluaran — harus identik byte")
	}

	// title + subtitle diset (memuat HTML & ampersand mentah): tampil
	// ter-escape menggantikan bawaan, dan perbedaan dari render lama
	// TEPAT hanya pada dua fragmen itu.
	kustom := testSnapshot()
	setCover(kustom, map[string]any{
		"title":    `Sela <b>&</b> Dimas`,
		"subtitle": "20 Juni 2027 · Jakarta <3",
	})
	got := render(kustom)
	h1Baru := `<h1><span class="script">Sela &lt;b&gt;&amp;&lt;/b&gt; Dimas</span></h1>`
	dateBaru := `<p class="date">20 Juni 2027 · Jakarta &lt;3</p>`
	for _, want := range []string{h1Baru, dateBaru} {
		if !strings.Contains(got, want) {
			t.Errorf("render timpaan tidak memuat %q", want)
		}
	}
	if strings.Contains(got, `Sela <b>&</b> Dimas`) || strings.Contains(got, "Jakarta <3") {
		t.Error("title/subtitle mentah lolos tanpa escape — XSS")
	}
	dipulihkan := strings.Replace(got, h1Baru, h1Lama, 1)
	dipulihkan = strings.Replace(dipulihkan, dateBaru, dateLama, 1)
	if dipulihkan != lama {
		t.Error("title/subtitle mengubah keluaran di luar h1 & baris tanggal cover")
	}

	// Hanya title: h1 tertimpa, baris tanggal tetap otomatis.
	judulSaja := testSnapshot()
	setCover(judulSaja, map[string]any{"title": "The Wedding of S & D"})
	got = render(judulSaja)
	if !strings.Contains(got, `<h1><span class="script">The Wedding of S &amp; D</span></h1>`) {
		t.Error("title saja: h1 tidak tertimpa")
	}
	if !strings.Contains(got, dateLama) {
		t.Error("title saja: baris tanggal otomatis hilang")
	}

	// Hanya subtitle: h1 tetap nama pasangan, baris tanggal tertimpa.
	subSaja := testSnapshot()
	setCover(subSaja, map[string]any{"subtitle": "Jakarta, 20 Juni 2027"})
	got = render(subSaja)
	if !strings.Contains(got, h1Lama) {
		t.Error("subtitle saja: h1 bawaan berubah")
	}
	if !strings.Contains(got, `<p class="date">Jakarta, 20 Juni 2027</p>`) {
		t.Error("subtitle saja: baris tanggal tidak tertimpa")
	}
}

// Fase B editor (design/editor-evolution.md §4): block bebas ter-render
// sebagai bidang berasio dengan elemen berposisi absolut persen; teks
// ter-escape; gambar hanya dari peta aset snapshot (/media/); tombol
// hanya https; elemen tersembunyi & referensi rusak dilewati aman.
func TestRenderBebasFaseB(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	assetID := "123e4567-e89b-12d3-a456-426614174000"
	s := testSnapshot()
	s.Assets = map[string]AssetView{
		assetID: {StorageKey: "foto/mempelai.png", Kind: "foto", ContentType: "image/png"},
	}
	s.Sections = []Section{
		{Type: "cover", Variant: "default", Enabled: true, Config: map[string]any{"latar": "ornamen"}},
		{Type: "bebas", Variant: "default", Enabled: true, Config: map[string]any{
			"ratio": "kotak", "surface": "kartu",
			"elements": []any{
				map[string]any{"kind": "teks", "x": 10.0, "y": 8.0, "w": 80.0, "text": "<script>alert(1)</script>", "size": "raksasa", "font": "script", "color": "aksen", "bold": true},
				map[string]any{"kind": "gambar", "x": 30.0, "y": 30.0, "w": 40.0, "assetId": assetID, "radius": "lingkaran", "border": "aksen"},
				map[string]any{"kind": "stiker", "x": 5.0, "y": 60.0, "set": "siger", "size": "sedang"},
				map[string]any{"kind": "stiker", "x": 60.0, "y": 55.0, "pose": "sembah", "size": "kecil"},
				map[string]any{"kind": "tombol", "x": 25.0, "y": 85.0, "w": 50.0, "label": "Lihat Lokasi", "url": "https://maps.google.com/?q=Melati", "style": "penuh"},
				map[string]any{"kind": "pemisah", "x": 20.0, "y": 50.0, "w": 60.0, "style": "ornamen"},
				map[string]any{"kind": "teks", "x": 0.0, "y": 0.0, "w": 50.0, "text": "TEKS-TERSEMBUNYI", "hidden": true},
				map[string]any{"kind": "gambar", "x": 0.0, "y": 0.0, "w": 20.0, "assetId": "123e4567-e89b-12d3-a456-426614174099"},
				map[string]any{"kind": "tombol", "x": 0.0, "y": 0.0, "w": 40.0, "label": "TOMBOL-HTTP", "url": "http://contoh.id"},
			},
		}},
		{Type: "bebas", Variant: "default", Enabled: true, Config: map[string]any{"elements": []any{}}},
		{Type: "closing", Variant: "default", Enabled: true, Config: map[string]any{}},
	}
	html, size, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	for _, want := range []string{
		// Bidang berasio + surface.
		`bebas-band rb-kotak bsf-kartu`,
		// Posisi persen elemen teks persis seperti config.
		`left:10%;top:8%;z-index:1;width:80%`,
		// Teks ter-escape (bukan script hidup).
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		// Gambar dari peta aset snapshot.
		`src="/media/foto/mempelai.png"`,
		`elg-lingkaran elb-aksen`,
		// Stiker ornamen (lebar dari size sedang = 55%) & karakter.
		`left:5%;top:60%;z-index:3;width:55%`,
		`data-pose="sembah"`,
		// Tombol https.
		`href="https://maps.google.com/?q=Melati"`,
		`>Lihat Lokasi</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML bebas tidak memuat %q", want)
		}
	}
	for _, banned := range []string{
		"<script>alert(1)</script>", // teks mentah tidak boleh hidup
		"TEKS-TERSEMBUNYI",          // elemen hidden tidak dirender
		"TOMBOL-HTTP",               // tombol http ditolak renderer
		"426614174099",              // aset tak dikenal tidak dirender
	} {
		if strings.Contains(html, banned) {
			t.Errorf("HTML bebas memuat yang dilarang: %q", banned)
		}
	}
	if size > 100*1024 {
		t.Errorf("HTML %d byte melebihi anggaran 100 KB", size)
	}
}

// TestRenderBebasAnggaranSnapshot memakai komposisi SETARA bukti
// QA-BEBAS-01 (Nadia) — versi lama test ini lolos palsu karena
// campurannya ringan (stiker set kecil + banyak elemen murah):
//
//   - PADAT: snapshot baku + 6 bidang x 12 stiker ornamen SET
//     TERPANJANG (lavender, 4.618 byte/blok). Sebelum dedup komposisi
//     ini 388.856 byte; bukti Nadia untuk kelas komposisi yang sama
//     235.710 byte.
//   - MODERAT: 6 bidang x 8 elemen (3 stiker lavender + 5 teks
//     pendek per bidang). Sebelum dedup 137.654 byte; bukti Nadia
//     117.534 byte.
//
// Sesudah dedup ornamen (dedup.go) keduanya WAJIB di bawah anggaran
// MaxSnapshotBytes. Komposisi yang tetap melewati anggaran sesudah
// dedup (mis. 34 set berbeda sekaligus, 103.481 byte terukur) ditahan
// penegakan publish — dibuktikan test alur httpapi, bukan di sini.
func TestRenderBebasAnggaranSnapshot(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	stiker := func(x, y float64) map[string]any {
		return map[string]any{"kind": "stiker", "x": x, "y": y, "set": "lavender", "size": "sedang"}
	}
	mkBand := func(els []any) Section {
		return Section{Type: "bebas", Variant: "default", Enabled: true, Config: map[string]any{"ratio": "potret", "elements": els}}
	}
	withBands := func(bands ...Section) *Snapshot {
		s := testSnapshot()
		secs := make([]Section, 0, len(s.Sections)+len(bands))
		secs = append(secs, s.Sections[0]) // cover
		secs = append(secs, bands...)
		secs = append(secs, s.Sections[1:]...)
		s.Sections = secs
		return s
	}

	// PADAT: 6 bidang x 12 stiker lavender.
	var padat []Section
	for b := 0; b < 6; b++ {
		var els []any
		for i := 0; i < 12; i++ {
			els = append(els, stiker(float64((i%3)*22), float64((i/3)*24)))
		}
		padat = append(padat, mkBand(els))
	}
	html, size, _, err := r.RenderHTML(withBands(padat...))
	if err != nil {
		t.Fatalf("RenderHTML padat: %v", err)
	}
	t.Logf("snapshot padat stiker 6x12 lavender: %d byte (sebelum dedup 388.856)", size)
	if size > MaxSnapshotBytes {
		t.Errorf("snapshot padat %d byte melewati anggaran %d", size, MaxSnapshotBytes)
	}
	// Dedup benar-benar terjadi: motif lavender utuh hanya SATU kali
	// (di <defs>), kemunculan lain berupa <use>.
	fullLav := string(OrnamentSVG("lavender", "full"))
	innerLav := strings.TrimSuffix(strings.TrimPrefix(fullLav,
		`<svg class="ornament" viewBox="0 0 360 30" width="320" height="27" role="img" aria-hidden="true" focusable="false">`), "</svg>")
	if n := strings.Count(html, innerLav); n != 1 {
		t.Errorf("motif lavender utuh muncul %d kali, harap tepat 1 (defs)", n)
	}
	if n := strings.Count(html, `<use href="#orn-dedup-`); n < 70 {
		t.Errorf("referensi <use> dedup = %d, harap >= 70 untuk 72 stiker", n)
	}

	// MODERAT: 6 bidang x 8 elemen (3 stiker lavender + 5 teks pendek).
	var moderat []Section
	for b := 0; b < 6; b++ {
		els := []any{stiker(0, 2), stiker(22, 2), stiker(45, 2)}
		for i := 0; i < 5; i++ {
			els = append(els, map[string]any{"kind": "teks", "x": 10.0, "y": 30.0 + float64(i*12), "w": 80.0, "text": "Teks pendek", "size": "kecil"})
		}
		moderat = append(moderat, mkBand(els))
	}
	_, size, _, err = r.RenderHTML(withBands(moderat...))
	if err != nil {
		t.Fatalf("RenderHTML moderat: %v", err)
	}
	t.Logf("snapshot moderat 6x8 (3 stiker + 5 teks): %d byte (sebelum dedup 137.654)", size)
	if size > MaxSnapshotBytes {
		t.Errorf("snapshot moderat %d byte melewati anggaran %d", size, MaxSnapshotBytes)
	}
}

// ---------- Diferensiasi tema v2 gelombang 2: G2 struktur cover + G3 gerak tanda tangan ----------

// snapshotCoverV2 merakit snapshot uji gelombang 2: snapshot baku +
// foto latar cover sungguhan (agar varian struktur cover yang memakai
// foto terender penuh) dengan config cover yang bisa dipilih.
func snapshotCoverV2(t *testing.T, tokenJSON string, coverCfg map[string]any) *Snapshot {
	t.Helper()
	tok, err := validate.ParseDesignToken([]byte(tokenJSON))
	if err != nil {
		t.Fatalf("ParseDesignToken: %v", err)
	}
	s := testSnapshot()
	s.Token = tok
	s.Assets = map[string]AssetView{
		"foto-cover": {StorageKey: "cover.jpg", Kind: "image"},
	}
	for i := range s.Sections {
		if s.Sections[i].Type == "cover" {
			s.Sections[i].Config = coverCfg
		}
	}
	return s
}

// coverHTML memotong markup section cover (dari <section class="cover
// sampai </section> pertamanya) untuk asersi struktural terarah.
func coverHTML(t *testing.T, html string) string {
	t.Helper()
	i := strings.Index(html, `<section class="cover`)
	if i < 0 {
		t.Fatal("section cover tidak ditemukan")
	}
	j := strings.Index(html[i:], "</section>")
	if j < 0 {
		t.Fatal("penutup section cover tidak ditemukan")
	}
	return html[i : i+j]
}

const tokenCoverV2 = `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#7A4A2B","muted":"#8A6B4F","accentText":"#FFFFFF"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans","script":"Great Vibes"},"ornament":{"set":"siger","density":"full"},"radius":"soft"`

// TestRenderCoverStrukturG2 membuktikan gelombang 2 G2: token layout
// kini struktur cover BENERAN — penuh (foto layar-penuh + lembar teks),
// belah (panel media + panel teks), lengkung (bingkai & panel lengkung)
// memiliki DOM yang saling berbeda dan berbeda dari warisan; gelap
// mempertahankan perilaku lamanya (palet terbalik, struktur warisan);
// token TANPA layout menghasilkan markup cover yang identik byte
// dengan struktur warisan. Tirai Buka Undangan bekerja di semua varian.
func TestRenderCoverStrukturG2(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	cfgFoto := map[string]any{"latar": "foto", "bgAssetId": "foto-cover", "showCountdown": true}
	render := func(tokenJSON string, cfg map[string]any) string {
		html, size, _, err := r.RenderHTML(snapshotCoverV2(t, tokenJSON, cfg))
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		if size > MaxSnapshotBytes {
			t.Errorf("snapshot %d byte melebihi anggaran %d", size, MaxSnapshotBytes)
		}
		return html
	}

	penuh := render(`{`+tokenCoverV2+`,"layout":"penuh"}`, cfgFoto)
	belah := render(`{`+tokenCoverV2+`,"layout":"belah"}`, cfgFoto)
	lengkung := render(`{`+tokenCoverV2+`,"layout":"lengkung"}`, cfgFoto)
	gelap := render(`{`+tokenCoverV2+`,"layout":"gelap"}`, cfgFoto)
	warisan := render(`{`+tokenCoverV2+`}`, cfgFoto)

	covPenuh, covBelah, covLengkung := coverHTML(t, penuh), coverHTML(t, belah), coverHTML(t, lengkung)
	covGelap, covWarisan := coverHTML(t, gelap), coverHTML(t, warisan)

	// penuh: foto layar-penuh + lembar teks; TANPA bingkai garis.
	for _, want := range []string{`cv-penuh`, `<div class="sheet">`, `<img class="bg" src="/media/cover.jpg"`, `id="open-invitation"`, `data-pose="sapa"`} {
		if !strings.Contains(covPenuh, want) {
			t.Errorf("penuh: cover tidak memuat %q", want)
		}
	}
	if strings.Contains(covPenuh, `<div class="frame">`) {
		t.Error("penuh: bingkai garis warisan tidak boleh tampil (diganti lembar)")
	}
	// belah: panel media (foto pindah ke panel, bukan latar penuh) +
	// panel teks memuat tombol buka.
	for _, want := range []string{`cv-belah`, `<div class="split-media"`, `<div class="split-body">`, `<img class="split-photo" src="/media/cover.jpg"`, `id="open-invitation"`} {
		if !strings.Contains(covBelah, want) {
			t.Errorf("belah: cover tidak memuat %q", want)
		}
	}
	if strings.Contains(covBelah, `<img class="bg"`) || strings.Contains(covBelah, `<div class="sheet">`) {
		t.Error("belah: foto tidak boleh jadi latar penuh / tidak ada lembar penuh")
	}
	// belah tanpa foto: panel media jatuh ke ornamen + karakter.
	belahOrnamen := coverHTML(t, render(`{`+tokenCoverV2+`,"layout":"belah"}`, map[string]any{"latar": "ornamen", "showCountdown": true}))
	if !strings.Contains(belahOrnamen, `class="ornament"`) || !strings.Contains(belahOrnamen, `data-pose="sapa"`) {
		t.Error("belah latar ornamen: panel media harus memuat ornamen + karakter")
	}
	// lengkung: bingkai (yang distyle lengkung via CSS) + panel .arch
	// memuat foto latar.
	for _, want := range []string{`cv-lengkung`, `<div class="frame"></div>`, `<div class="arch">`, `<img src="/media/cover.jpg"`} {
		if !strings.Contains(covLengkung, want) {
			t.Errorf("lengkung: cover tidak memuat %q", want)
		}
	}
	if !strings.Contains(lengkung, `.cover.cv-lengkung .frame{`) || !strings.Contains(lengkung, `border-radius:999px 999px 0 0`) {
		t.Error("lengkung: aturan CSS bingkai lengkung tidak ada")
	}
	// gelap: struktur warisan persis (tanpa kelas varian) + palet
	// terbalik sinematik seperti sebelum G2.
	if strings.Contains(covGelap, "cv-") {
		t.Error("gelap: tidak boleh ada kelas varian struktur — perilakunya palet, bukan struktur baru")
	}
	if !strings.Contains(gelap, "--c-bg:#1E2A26") {
		t.Error("gelap: palet terbalik sinematik hilang — regresi")
	}
	// Tanpa layout: markup cover IDENTIK BYTE dengan struktur warisan
	// (yang diwakili gelap — bedanya hanya palet di :root, bukan di
	// markup cover), dan tidak ada penanda varian apa pun.
	if covWarisan != covGelap {
		t.Errorf("cover tanpa layout harus identik dengan struktur warisan.\nwarisan: %.200s\ngelap:    %.200s", covWarisan, covGelap)
	}
	if strings.Contains(covWarisan, "cv-") || strings.Contains(covWarisan, "sheet") || strings.Contains(covWarisan, "split-") || strings.Contains(covWarisan, "arch") {
		t.Error("cover tanpa layout memuat penanda varian G2 — regresi struktur warisan")
	}
	// Ketiga varian baru saling berbeda dan berbeda dari warisan.
	for name, pair := range map[string][2]string{
		"penuh vs belah": {covPenuh, covBelah}, "penuh vs lengkung": {covPenuh, covLengkung},
		"belah vs lengkung": {covBelah, covLengkung}, "penuh vs warisan": {covPenuh, covWarisan},
		"belah vs warisan": {covBelah, covWarisan}, "lengkung vs warisan": {covLengkung, covWarisan},
	} {
		if pair[0] == pair[1] {
			t.Errorf("struktur cover %s identik — varian tidak benar-benar berbeda", name)
		}
	}
	// Tirai & kunci gulir bekerja di SEMUA varian (markup + CSS + skrip
	// pembuka yang sama; cover tetap section#cover di semua cabang).
	for name, html := range map[string]string{"penuh": penuh, "belah": belah, "lengkung": lengkung, "gelap": gelap, "warisan": warisan} {
		if !strings.Contains(html, `data-cover="1"`) || !strings.Contains(html, "html.locked .cover{") {
			t.Errorf("%s: penanda cover/tirai hilang", name)
		}
		if n := strings.Count(html, "window.scrollTo(0,0)"); n < 2 {
			t.Errorf("%s: skrip pembuka berubah (scrollTo %d kali, mau >= 2)", name, n)
		}
	}
}

// Token persis ketiga tema unggulan sesudah migrasi 00015 (seed) +
// 00019 (struktural) + 00020 (layout/signature) + 00021 (metaphor).
const (
	tokenPiringanHitam = `{"colors":{"bg":"#1E2A26","surface":"#2A3833","text":"#FAF6EF","accent":"#D97E2B","muted":"#B9AFA2","accentText":"#221503"},"fonts":{"display":"Jost","body":"Inter"},"layout":"gelap","ornament":{"set":"cakram","density":"full","placement":"pembagi"},"photo":{"shape":"polaroid"},"rhythm":"panel","texture":"kertas","type":{"scale":"editorial"},"motion":{"signature":"putar"},"metaphor":"piringan","radius":"sharp"}`
	tokenSuratGading   = `{"colors":{"bg":"#FAF6EC","surface":"#FFFFFF","text":"#37332A","accent":"#6E5A2E","muted":"#756D5C","accentText":"#FFFFFF"},"fonts":{"display":"Cormorant Garamond","body":"Lora","script":"Great Vibes"},"layout":"lengkung","ornament":{"set":"surat","density":"light","placement":"pembagi"},"photo":{"shape":"bingkai-ganda"},"rhythm":"polos","texture":"kertas","type":{"scale":"klasik"},"motion":{"signature":"tirai"},"metaphor":"amplop","radius":"soft"}`
	tokenSenjaKota     = `{"colors":{"bg":"#F6F1E7","surface":"#FFFFFF","text":"#23211C","accent":"#9A4E14","muted":"#6D6858","accentText":"#FFFFFF"},"fonts":{"display":"Jost","body":"Inter"},"layout":"belah","ornament":{"set":"kota","density":"light","placement":"cover"},"photo":{"shape":"kotak"},"rhythm":"panel","texture":"none","type":{"scale":"editorial"},"motion":{"signature":"geser-tegas"},"metaphor":"paspor","radius":"sharp"}`
)

// TestRenderTemaMetaforaG9 membuktikan tema unggulan bermetafora
// obyek (G9): token metaphor menggambar obyek ritual cover yang
// menggantikan karakter, label tombol menjadi kata kerja ritualnya,
// sentuhan section khasnya ada di CSS, dan ritual menumpang kelas
// .closed + penimpa preset yang sama. Tema TANPA metaphor tidak
// berubah sama sekali (tanpa atribut, tanpa markup ritual, label
// bawaan), dan nilai metaphor asing gugur di allowlist renderer.
func TestRenderTemaMetaforaG9(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	cfgOrnamen := map[string]any{"latar": "ornamen", "showCountdown": true}
	render := func(tokenJSON string, cfg map[string]any) string {
		html, size, _, err := r.RenderHTML(snapshotCoverV2(t, tokenJSON, cfg))
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		if size > MaxSnapshotBytes {
			t.Errorf("snapshot %d byte melebihi anggaran %d", size, MaxSnapshotBytes)
		}
		return html
	}

	// --- Piringan Hitam: cakram berputar + jarum, label ritual,
	// tracklist & tiket di CSS. Struktur covernya warisan (gelap). ---
	piringan := render(tokenPiringanHitam, cfgOrnamen)
	covP := coverHTML(t, piringan)
	for _, want := range []string{
		`data-metaphor="piringan"`, `class="ritual ritual-piringan"`,
		`class="disc-spin ritual-anim"`, `class="tonearm"`,
		`>SD</text>`, `>Putar Piringan</button>`,
		`id="open-invitation"`, `data-cover="1"`, "html.locked .cover{",
	} {
		if !strings.Contains(piringan, want) && !strings.Contains(covP, want) {
			t.Errorf("piringan: HTML tidak memuat %q", want)
		}
	}
	if strings.Contains(covP, `data-pose=`) {
		t.Error("piringan: karakter cover harus digantikan cakram (tidak ada data-pose di cover)")
	}
	for _, want := range []string{
		`html[data-metaphor="piringan"] section#cerita .story .entry h3:before`,
		`html[data-metaphor="piringan"] section#acara .card{`,
		`content:counter(track,decimal-leading-zero)`,
		".disc-spin{", "@keyframes discspin", ".cover.closed .tonearm{",
		// Penimpa preset: Hening mematikan animasi & transisi ritual;
		// putaran dijeda observer yang sama seperti karakter.
		`html[data-motion="hening"] .ritual-anim{animation:none!important}`,
		`html[data-motion="hening"] .tonearm`, "'.char,.ritual-anim'",
	} {
		if !strings.Contains(piringan, want) {
			t.Errorf("piringan: CSS/JS tidak memuat %q", want)
		}
	}

	// --- Surat Gading: amplop bersegel di dalam panel lengkung. ---
	amplop := render(tokenSuratGading, cfgOrnamen)
	covA := coverHTML(t, amplop)
	for _, want := range []string{
		`data-metaphor="amplop"`, `<div class="arch">`, `class="ritual ritual-amplop"`,
		`class="env-letter"`, `class="env-flap"`, `class="seal-l"`, `class="seal-r"`, `class="seal-core"`,
		`>Buka Amplop</button>`,
		".cover.closed .env-letter{", ".cover.closed .seal-l{", ".cover.closed .env-flap{",
		`html[data-metaphor="amplop"] section#amplop .acct{`,
	} {
		if !strings.Contains(amplop, want) && !strings.Contains(covA, want) {
			t.Errorf("amplop: HTML tidak memuat %q", want)
		}
	}
	if strings.Contains(covA, `data-pose=`) {
		t.Error("amplop: karakter cover harus digantikan amplop (tidak ada data-pose di cover)")
	}
	// Foto cover pilihan pengguna tetap menang atas obyek ritual.
	amplopFoto := coverHTML(t, render(tokenSuratGading, map[string]any{"latar": "foto", "bgAssetId": "foto-cover"}))
	if !strings.Contains(amplopFoto, `<img src="/media/cover.jpg"`) || strings.Contains(amplopFoto, "ritual-amplop") {
		t.Error("amplop + foto cover: foto harus tampil di panel lengkung, amplop tidak dirender")
	}

	// --- Senja Kota: paspor di panel media belah + stempel tanggal. ---
	paspor := render(tokenSenjaKota, cfgOrnamen)
	covS := coverHTML(t, paspor)
	for _, want := range []string{
		`data-metaphor="paspor"`, `<div class="split-media"`, `class="ritual ritual-paspor"`,
		`class="passport-book"`, `class="passport-stamp"`, `<span>Tiba</span>`, `<b>20 JUN 2027</b>`,
		`>Buka Paspor</button>`, "PASPOR",
		".cover.closed .passport-stamp{", ".cover.closed .passport-book{",
		`html[data-metaphor="paspor"] section#acara .card:after`,
		`html[data-metaphor="paspor"] section#cerita .story .entry{border-left-style:dashed}`,
	} {
		if !strings.Contains(paspor, want) && !strings.Contains(covS, want) {
			t.Errorf("paspor: HTML tidak memuat %q", want)
		}
	}
	if strings.Contains(covS, `data-pose=`) {
		t.Error("paspor: karakter panel media harus digantikan paspor (tidak ada data-pose di cover)")
	}
	// Tanpa acara: stempel tampil tanpa baris tanggal (tidak crash).
	sNoEvent := snapshotCoverV2(t, tokenSenjaKota, cfgOrnamen)
	sNoEvent.Data.Events = nil
	htmlNoEvent, _, _, err := r.RenderHTML(sNoEvent)
	if err != nil {
		t.Fatalf("RenderHTML tanpa acara: %v", err)
	}
	if !strings.Contains(htmlNoEvent, `class="passport-stamp"`) || strings.Contains(htmlNoEvent, "JUN 2027") {
		t.Error("paspor tanpa acara: stempel harus tampil tanpa tanggal")
	}

	// --- Regresi: tema tanpa metaphor tidak berubah sama sekali. ---
	warisan := render(`{`+tokenCoverV2+`}`, cfgOrnamen)
	tagW := warisan
	if i := strings.Index(tagW, ">"); i >= 0 {
		tagW = tagW[:i]
	}
	if strings.Contains(tagW, "data-metaphor") {
		t.Error("tema tanpa metaphor tidak boleh memuat data-metaphor")
	}
	// Markup ritual (atribut class) tidak boleh ada; aturan CSS-nya
	// memang tinggal di blok <style> bersama seperti gelombang
	// sebelumnya, tapi hanya terpicu oleh data-metaphor / kelas ritual
	// yang tidak pernah ter-render di tema ini.
	if strings.Contains(warisan, `class="ritual`) || strings.Contains(warisan, `class="passport-stamp"`) || strings.Contains(warisan, `class="env-letter"`) {
		t.Error("tema tanpa metaphor memuat markup ritual — regresi")
	}
	covW := coverHTML(t, warisan)
	if !strings.Contains(covW, `<div class="char-wrap">`) || !strings.Contains(covW, `data-pose="sapa"`) || !strings.Contains(covW, `>Buka Undangan</button>`) {
		t.Error("tema tanpa metaphor: cover warisan (karakter + label bawaan) harus utuh")
	}
	// Nilai asing yang lolos ke struct (snapshot rusak) gugur di
	// allowlist renderer — tidak bocor, tidak menggambar ritual.
	sAsing := snapshotCoverV2(t, `{`+tokenCoverV2+`}`, cfgOrnamen)
	sAsing.Token.Metaphor = "kereta"
	htmlAsing, _, _, err := r.RenderHTML(sAsing)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(htmlAsing, "kereta") || strings.Contains(htmlAsing, `class="ritual`) {
		t.Error("metaphor asing tidak boleh bocor ke HTML")
	}
}

// TestRenderGerakTandaTanganG3 membuktikan gelombang 2 G3: token
// motion.signature menjadi atribut + kelas animasi khas per tanda
// tangan; tanpa token tidak ada tanda tangan; nilai asing gugur di
// allowlist renderer; dan preset hening + reduced-motion tetap
// menimpa (aturan penimpanya memuat clip-path:none dan berada SESUDAH
// blok tanda tangan di stylesheet).
func TestRenderGerakTandaTanganG3(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	render := func(tokenJSON string) string {
		html, size, _, err := r.RenderHTML(snapshotCoverV2(t, tokenJSON, map[string]any{"latar": "ornamen"}))
		if err != nil {
			t.Fatalf("RenderHTML: %v", err)
		}
		if size > MaxSnapshotBytes {
			t.Errorf("snapshot %d byte melebihi anggaran %d", size, MaxSnapshotBytes)
		}
		return html
	}
	for _, sig := range []string{"tirai", "tersingkap-diagonal", "geser-samping", "denyut", "kelopak", "putar", "geser-tegas", "hening"} {
		html := render(`{` + tokenCoverV2 + `,"motion":{"signature":"` + sig + `"}}`)
		if !strings.Contains(html, `data-signature="`+sig+`"`) {
			t.Errorf("signature %s: atribut data-signature tidak ada", sig)
		}
		if !strings.Contains(html, `html[data-signature="`+sig+`"] .js .reveal{`) {
			t.Errorf("signature %s: aturan reveal khasnya tidak ada", sig)
		}
	}
	// Tanpa token motion: tidak ada atribut tanda tangan di <html>.
	tanpa := render(`{` + tokenCoverV2 + `}`)
	tag := tanpa
	if i := strings.Index(tag, ">"); i >= 0 {
		tag = tag[:i]
	}
	if strings.Contains(tag, "data-signature=") {
		t.Error("token tanpa motion tidak boleh memuat data-signature")
	}
	// Nilai asing yang lolos ke struct (snapshot rusak) gugur di
	// allowlist renderer — tidak pernah terinterpolasi.
	s := snapshotCoverV2(t, `{`+tokenCoverV2+`}`, map[string]any{"latar": "ornamen"})
	s.Token.Motion.Signature = "acak-asing"
	htmlAsing, _, _, err := r.RenderHTML(s)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	tagAsing := htmlAsing
	if i := strings.Index(tagAsing, ">"); i >= 0 {
		tagAsing = tagAsing[:i]
	}
	if strings.Contains(tagAsing, "data-signature") || strings.Contains(htmlAsing, "acak-asing") {
		t.Error("signature asing tidak boleh bocor ke HTML")
	}
	// Preset menimpa tanda tangan: dengan preset hening, aturan penimpa
	// (a) ada, (b) mematikan transform DAN clip-path, (c) berada sesudah
	// blok tanda tangan dalam stylesheet (spesifisitas setara -> urutan
	// yang menang).
	sHening := snapshotCoverV2(t, `{`+tokenCoverV2+`,"motion":{"signature":"tirai"}}`, map[string]any{"latar": "ornamen"})
	sHening.Data.MotionPreset = "hening"
	htmlHening, _, _, err := r.RenderHTML(sHening)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	iSig := strings.Index(htmlHening, `html[data-signature="tirai"]`)
	iHen := strings.Index(htmlHening, `html[data-motion="hening"] .js .reveal{opacity:1;transform:none;clip-path:none}`)
	if iSig < 0 || iHen < 0 {
		t.Fatal("blok tanda tangan / aturan penimpa hening tidak ditemukan")
	}
	if iHen < iSig {
		t.Error("aturan penimpa hening harus berada SESUDAH blok tanda tangan agar menang")
	}
	iRM := strings.Index(htmlHening, "@media (prefers-reduced-motion:reduce)")
	if iRM < 0 || !strings.Contains(htmlHening[iRM:], "clip-path:none") {
		t.Error("aturan reduced-motion harus mematikan clip-path tanda tangan juga")
	}
}
