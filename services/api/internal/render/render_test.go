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
