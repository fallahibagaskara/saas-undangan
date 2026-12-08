package validate

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateSectionEnumFaseA33 mengunci enum per-tipe §3.3 evolusi
// editor (cover charSize/valign, couple layout berdampingan + order,
// gallery columns/ratio, events style, story linePosition): nilai sah
// lolos, nilai asing ditolak skema — renderer mengonsumsinya lewat
// allowlist yang sama (tidak ada nilai skema tanpa konsumsi).
func TestValidateSectionEnumFaseA33(t *testing.T) {
	valid := map[string]string{
		"cover":   `{"charSize":"besar","valign":"bawah"}`,
		"couple":  `{"layout":"berdampingan","order":"pria-dulu"}`,
		"gallery": `{"columns":3,"ratio":"kotak"}`,
		"events":  `{"style":"garis"}`,
		"story":   `{"linePosition":"tengah"}`,
	}
	for typ, cfg := range valid {
		if err := ValidateSection(typ, json.RawMessage(cfg)); err != nil {
			t.Errorf("%s %s harus lolos: %v", typ, cfg, err)
		}
	}
	invalid := map[string]string{
		"cover":   `{"valign":"samping"}`,
		"couple":  `{"layout":"miring"}`,
		"gallery": `{"ratio":"wide"}`,
		"events":  `{"style":"tabel"}`,
		"story":   `{"linePosition":"kanan"}`,
	}
	for typ, cfg := range invalid {
		if err := ValidateSection(typ, json.RawMessage(cfg)); err == nil {
			t.Errorf("%s %s harus ditolak", typ, cfg)
		}
	}
	if err := ValidateSection("cover", json.RawMessage(`{"charSize":"raksasa"}`)); err == nil {
		t.Error("cover charSize di luar enum harus ditolak")
	}
	if err := ValidateSection("couple", json.RawMessage(`{"order":"acak"}`)); err == nil {
		t.Error("couple order di luar enum harus ditolak")
	}
	if err := ValidateSection("gallery", json.RawMessage(`{"columns":4}`)); err == nil {
		t.Error("gallery columns=4 harus ditolak (hanya 2/3)")
	}
	if err := ValidateSection("gallery", json.RawMessage(`{"columns":"3"}`)); err == nil {
		t.Error("gallery columns string harus ditolak (integer)")
	}
}

func TestValidateSection(t *testing.T) {
	if err := ValidateSection("cover", json.RawMessage(`{"latar":"foto","showCountdown":true}`)); err != nil {
		t.Fatalf("cover valid ditolak: %v", err)
	}
	if err := ValidateSection("cover", json.RawMessage(`{"latar":"hologram"}`)); err == nil {
		t.Fatal("cover latar di luar enum harus ditolak")
	}
	if err := ValidateSection("cover", json.RawMessage(`{"latar":"foto","hacker":true}`)); err == nil {
		t.Fatal("cover additionalProperties harus ditolak")
	}
	if err := ValidateSection("tidak-ada", json.RawMessage(`{}`)); err == nil {
		t.Fatal("tipe section tidak dikenal harus ditolak")
	}
	if err := ValidateSection("video", json.RawMessage(`{"assetId":"bukan-uuid","peran":"cerita"}`)); err == nil {
		t.Fatal("video assetId bukan UUID harus ditolak")
	}
	if err := ValidateSection("character", json.RawMessage(`{"pose":"sapa","size":"raksasa"}`)); err == nil {
		t.Fatal("character size di luar enum harus ditolak")
	}
	if err := ValidateSection("mixed-gallery", json.RawMessage(`{"items":[{"kind":"foto","assetId":"123e4567-e89b-12d3-a456-426614174000"}]}`)); err != nil {
		t.Fatalf("mixed-gallery valid ditolak: %v", err)
	}
}

// Fase A editor (design/editor-evolution.md §3): objek display bersama +
// eyebrow/heading. Skema menerima yang sah, menolak nilai liar; config
// lama tanpa display tetap valid (kompatibilitas mundur snapshot lama).
func TestValidateSectionDisplayFaseA(t *testing.T) {
	full := `{"align":"kiri","spacing":"longgar","titleSize":"besar","accent":"sogan","surface":"kartu","ornament":"ringan"}`
	if err := ValidateSection("couple", json.RawMessage(`{"showParents":true,"display":`+full+`}`)); err != nil {
		t.Fatalf("couple + display lengkap harus valid: %v", err)
	}
	if err := ValidateSection("gallery", json.RawMessage(`{"assetIds":[],"display":{"align":"tengah"}}`)); err != nil {
		t.Fatalf("gallery + display sebagian harus valid: %v", err)
	}
	if err := ValidateSection("cover", json.RawMessage(`{"latar":"ornamen","display":{"spacing":"rapat","ornament":"sembunyi"}}`)); err != nil {
		t.Fatalf("cover + display harus valid: %v", err)
	}
	// Kompatibilitas mundur: config pra-Fase A (tanpa display) tetap sah.
	if err := ValidateSection("couple", json.RawMessage(`{"showParents":true,"layout":"potret"}`)); err != nil {
		t.Fatalf("config lama tanpa display harus tetap valid: %v", err)
	}
	// Nilai liar: enum di luar daftar.
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"align":"miring"}}`)); err == nil {
		t.Fatal("display.align di luar enum harus ditolak")
	}
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"spacing":"jauh"}}`)); err == nil {
		t.Fatal("display.spacing di luar enum harus ditolak")
	}
	// Nilai liar: hex bebas sebagai accent (inti larangan Fase A —
	// accent hanya KUNCI swatch, tidak pernah warna mentah).
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"accent":"#7A4A2B"}}`)); err == nil {
		t.Fatal("display.accent berupa hex bebas harus ditolak")
	}
	// Nilai liar: kunci swatch di luar slot yang dikenal.
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"accent":"ungu"}}`)); err == nil {
		t.Fatal("display.accent di luar enum kunci harus ditolak")
	}
	// Nilai liar: properti asing / CSS mentah di dalam display.
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"css":"color:red"}}`)); err == nil {
		t.Fatal("properti asing di display harus ditolak")
	}
	if err := ValidateSection("couple", json.RawMessage(`{"display":{"fontSize":42}}`)); err == nil {
		t.Fatal("properti numerik bebas di display harus ditolak")
	}
	// display bukan objek.
	if err := ValidateSection("couple", json.RawMessage(`{"display":"kartu"}`)); err == nil {
		t.Fatal("display bukan objek harus ditolak")
	}
}

func TestValidateSectionEyebrowHeadingFaseA(t *testing.T) {
	if err := ValidateSection("couple", json.RawMessage(`{"eyebrow":"Mempelai","heading":"Dua Hati, Satu Tujuan"}`)); err != nil {
		t.Fatalf("eyebrow/heading di couple harus valid: %v", err)
	}
	if err := ValidateSection("closing", json.RawMessage(`{"text":"Terima kasih","eyebrow":"Penutup","heading":"Sampai Jumpa"}`)); err != nil {
		t.Fatalf("eyebrow/heading di closing harus valid: %v", err)
	}
	long81 := `{"heading":"` + strings.Repeat("a", 81) + `"}`
	if err := ValidateSection("couple", json.RawMessage(long81)); err == nil {
		t.Fatal("heading > 80 char harus ditolak")
	}
	long41 := `{"eyebrow":"` + strings.Repeat("a", 41) + `"}`
	if err := ValidateSection("couple", json.RawMessage(long41)); err == nil {
		t.Fatal("eyebrow > 40 char harus ditolak")
	}
	// Cover & character tidak berjudul section — eyebrow di sana ditolak
	// oleh additionalProperties (mereka punya title/pose sendiri).
	if err := ValidateSection("cover", json.RawMessage(`{"eyebrow":"Pembuka"}`)); err == nil {
		t.Fatal("eyebrow di cover harus ditolak")
	}
	if err := ValidateSection("character", json.RawMessage(`{"pose":"sapa","heading":"Halo"}`)); err == nil {
		t.Fatal("heading di character harus ditolak")
	}
}

// Fase B editor (design/editor-evolution.md §4): skema block bebas —
// bentuk 5 kind elemen diterima, semua nilai liar ditolak. Geometri
// rinci & kuota BUKAN urusan skema (ditegakkan server, diuji di
// invitations.TestValidateBebasSections).
func TestValidateSectionBebasFaseB(t *testing.T) {
	full := `{"ratio":"kotak","surface":"kartu","elements":[` +
		`{"kind":"teks","x":10,"y":8,"w":80,"text":"Dua Hati, Satu Tujuan","size":"raksasa","font":"script","align":"tengah","color":"aksen","bold":true},` +
		`{"kind":"gambar","x":30,"y":30,"w":40,"assetId":"123e4567-e89b-12d3-a456-426614174000","radius":"lingkaran","border":"aksen"},` +
		`{"kind":"stiker","x":5,"y":60,"set":"siger","size":"sedang"},` +
		`{"kind":"stiker","x":60,"y":55,"pose":"sembah","size":"kecil"},` +
		`{"kind":"tombol","x":25,"y":85,"w":50,"label":"Lihat Lokasi","url":"https://maps.google.com/?q=Melati","style":"penuh"},` +
		`{"kind":"pemisah","x":20,"y":50,"w":60,"style":"ornamen"}]}`
	if err := ValidateSection("bebas", json.RawMessage(full)); err != nil {
		t.Fatalf("bebas lengkap 5 kind harus valid: %v", err)
	}
	if err := ValidateSection("bebas", json.RawMessage(`{"elements":[]}`)); err != nil {
		t.Fatalf("bebas tanpa elemen harus valid (bidang kosong aman): %v", err)
	}
	invalid := map[string]string{
		"kind asing":            `{"elements":[{"kind":"video","x":0,"y":0,"w":50}]}`,
		"elemen ke-13":          `{"elements":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"pemisah","x":0,"y":0,"w":10},`, 13), ",") + `]}`,
		"x di atas 100":         `{"elements":[{"kind":"teks","x":101,"y":0,"w":10,"text":"a"}]}`,
		"url http":              `{"elements":[{"kind":"tombol","x":0,"y":0,"w":40,"label":"x","url":"http://contoh.id"}]}`,
		"teks 301 char":         `{"elements":[{"kind":"teks","x":0,"y":0,"w":50,"text":"` + strings.Repeat("a", 301) + `"}]}`,
		"properti asing elemen": `{"elements":[{"kind":"teks","x":0,"y":0,"w":50,"text":"a","css":"color:red"}]}`,
		"stiker set asing":      `{"elements":[{"kind":"stiker","x":0,"y":0,"set":"hologram"}]}`,
		"stiker set+pose":       `{"elements":[{"kind":"stiker","x":0,"y":0,"set":"siger","pose":"sapa"}]}`,
		"stiker tanpa set/pose": `{"elements":[{"kind":"stiker","x":0,"y":0}]}`,
		"gambar assetId rusak":  `{"elements":[{"kind":"gambar","x":0,"y":0,"w":50,"assetId":"bukan-uuid"}]}`,
		"tombol label 41 char":  `{"elements":[{"kind":"tombol","x":0,"y":0,"w":40,"label":"` + strings.Repeat("a", 41) + `","url":"https://contoh.id"}]}`,
		"ratio asing":           `{"ratio":"layar-penuh","elements":[]}`,
		"tanpa elements":        `{"ratio":"kotak"}`,
		"hex bebas di color":    `{"elements":[{"kind":"teks","x":0,"y":0,"w":50,"text":"a","color":"#7A4A2B"}]}`,
	}
	for name, cfg := range invalid {
		if err := ValidateSection("bebas", json.RawMessage(cfg)); err == nil {
			t.Errorf("bebas %s harus ditolak: %s", name, cfg)
		}
	}
}

func TestValidateInvitationData(t *testing.T) {
	ok := `{"brideName":"Sela","groomName":"Dimas","musicUrl":"https://example.com/a.mp3","motionPreset":"lembut","events":[{"kind":"akad","venue":"Gedung A","date":"2027-06-20","time":"08:00","mapsUrl":"https://maps.google.com/?q=x"}]}`
	if err := ValidateInvitationData(json.RawMessage(ok)); err != nil {
		t.Fatalf("data valid ditolak: %v", err)
	}
	if err := ValidateInvitationData(json.RawMessage(`{"musicUrl":"http://example.com/a.mp3"}`)); err == nil {
		t.Fatal("musicUrl http (bukan https) harus ditolak")
	}
	if err := ValidateInvitationData(json.RawMessage(`{"motionPreset":"disco"}`)); err == nil {
		t.Fatal("motionPreset di luar enum harus ditolak")
	}
	if err := ValidateInvitationData(json.RawMessage(`{"accounts":[{"bank":"BCA","holder":"A","number":"123"},{"bank":"B","holder":"B","number":"1"},{"bank":"C","holder":"C","number":"1"},{"bank":"D","holder":"D","number":"1"},{"bank":"E","holder":"E","number":"1"}]}`)); err == nil {
		t.Fatal("accounts >4 harus ditolak")
	}
}

func TestNormalizeInvitationData(t *testing.T) {
	// QA-EDT-01: string kosong ≡ field tidak ada.
	raw := `{"brideName":"Sela","groomName":"Dimas","musicUrl":"","quote":"","events":[{"kind":"akad","venue":"Gedung A","mapsUrl":""},{"kind":"resepsi","venue":"Gedung A","date":"","mapsUrl":"https://maps.google.com/?q=x"}],"en":{"quote":"","closingText":"See you!"}}`
	out, err := NormalizeInvitationData(json.RawMessage(raw))
	if err != nil {
		t.Fatalf("normalisasi gagal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"musicUrl", "quote"} {
		if _, ok := m[k]; ok {
			t.Fatalf("key kosong %q harus dihapus, dapat %s", k, out)
		}
	}
	evs := m["events"].([]any)
	if _, ok := evs[0].(map[string]any)["mapsUrl"]; ok {
		t.Fatalf("mapsUrl kosong di event harus dihapus: %s", out)
	}
	if _, ok := evs[1].(map[string]any)["date"]; ok {
		t.Fatalf("date kosong di event harus dihapus: %s", out)
	}
	if _, ok := evs[1].(map[string]any)["mapsUrl"]; !ok {
		t.Fatalf("mapsUrl non-kosong harus dipertahankan: %s", out)
	}
	en := m["en"].(map[string]any)
	if _, ok := en["quote"]; ok {
		t.Fatalf("quote kosong di en harus dihapus: %s", out)
	}
	if en["closingText"] != "See you!" {
		t.Fatalf("closingText en harus dipertahankan: %s", out)
	}
	// Hasil normalisasi harus lolos skema (inilah yang gagal sebelum fix).
	if err := ValidateInvitationData(out); err != nil {
		t.Fatalf("hasil normalisasi harus lolos skema: %v", err)
	}
	// Nilai non-kosong yang tidak valid tetap ditolak setelah normalisasi.
	bad, _ := NormalizeInvitationData(json.RawMessage(`{"musicUrl":"http://tidak-aman.invalid/x.mp3"}`))
	if err := ValidateInvitationData(bad); err == nil {
		t.Fatal("musicUrl http harus tetap ditolak setelah normalisasi")
	}
	// Input kosong / bukan JSON tetap ditangani.
	if out, err := NormalizeInvitationData(nil); err != nil || string(out) != "{}" {
		t.Fatalf("input kosong harus jadi {}: %q, %v", out, err)
	}
	if _, err := NormalizeInvitationData(json.RawMessage(`{bukan json`)); err == nil {
		t.Fatal("JSON tidak valid harus error")
	}
}

func TestParseDesignToken(t *testing.T) {
	good := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","radius":"soft"}`
	tok, err := ParseDesignToken([]byte(good))
	if err != nil {
		t.Fatalf("token valid ditolak: %v", err)
	}
	if tok.Layout != "lengkung" || tok.Fonts.Display != "Fraunces" {
		t.Fatalf("token terurai salah: %+v", tok)
	}
	if _, err := ParseDesignToken([]byte(`{"colors":{"bg":"red","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}}`)); err == nil {
		t.Fatal("warna bukan hex harus ditolak")
	}
	if _, err := ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Comic Sans","body":"Plus Jakarta Sans"}}`)); err == nil {
		t.Fatal("font di luar daftar terkurasi harus ditolak")
	}
}

// Swatch kurasi tema (Fase A): tinggal di design token; slot tetap;
// token lama tanpa swatches tetap valid (kompatibilitas mundur).
// TestParseDesignTokenStrukturalV2 membuktikan token struktural
// diferensiasi tema v2 (G1/G4/G5/G6): field baru terurai, token lama
// mendapat default perilaku-lama, dan nilai di luar enum ditolak skema.
func TestParseDesignTokenStrukturalV2(t *testing.T) {
	full := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"layout":"lengkung","ornament":{"set":"siger","density":"full","placement":"penuh"},"photo":{"shape":"lengkung"},"rhythm":"panel","texture":"motif","type":{"scale":"editorial"},"radius":"soft"}`
	tok, err := ParseDesignToken([]byte(full))
	if err != nil {
		t.Fatalf("token struktural v2 valid ditolak: %v", err)
	}
	if tok.Ornament.Placement != "penuh" || tok.Photo.Shape != "lengkung" ||
		tok.Rhythm != "panel" || tok.Texture != "motif" || tok.Type.Scale != "editorial" {
		t.Fatalf("token struktural terurai salah: %+v", tok)
	}
	// Token lama tanpa field v2: default = perilaku sebelum v2.
	plain := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}}`
	tok2, err := ParseDesignToken([]byte(plain))
	if err != nil {
		t.Fatalf("token lama harus tetap valid: %v", err)
	}
	if tok2.Ornament.Placement != "cover" || tok2.Photo.Shape != "" ||
		tok2.Rhythm != "polos" || tok2.Texture != "none" || tok2.Type.Scale != "klasik" {
		t.Fatalf("default token lama salah (harus perilaku lama): %+v", tok2)
	}
	// Nilai di luar enum per sumbu harus ditolak.
	base := `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}`
	for _, bad := range []string{
		`{` + base + `,"ornament":{"set":"siger","density":"full","placement":"acak"}}`,
		`{` + base + `,"photo":{"shape":"segitiga"}}`,
		`{` + base + `,"rhythm":"zigzag"}`,
		`{` + base + `,"texture":"beludru"}`,
		`{` + base + `,"type":{"scale":"raksasa"}}`,
	} {
		if _, err := ParseDesignToken([]byte(bad)); err == nil {
			t.Fatalf("token dengan nilai enum asing harus ditolak: %s", bad)
		}
	}
}

// TestParseDesignTokenGelombang2 membuktikan token gelombang 2
// (G2 struktur cover + G3 gerak tanda tangan): motion.signature
// terurai & divalidasi enum skema; dan layout TANPA default — token
// tanpa layout menghasilkan Layout "" (cover warisan), BUKAN "penuh"
// seperti era layout fiktif, agar tema lama tidak berpindah struktur.
func TestParseDesignTokenGelombang2(t *testing.T) {
	base := `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}`
	tok, err := ParseDesignToken([]byte(`{` + base + `,"layout":"belah","motion":{"signature":"kelopak"}}`))
	if err != nil {
		t.Fatalf("token gelombang 2 valid ditolak: %v", err)
	}
	if tok.Layout != "belah" || tok.Motion.Signature != "kelopak" {
		t.Fatalf("token gelombang 2 terurai salah: %+v", tok)
	}
	plain, err := ParseDesignToken([]byte(`{` + base + `}`))
	if err != nil {
		t.Fatalf("token lama harus tetap valid: %v", err)
	}
	if plain.Layout != "" {
		t.Fatalf("token tanpa layout harus Layout \"\" (cover warisan), dapat %q", plain.Layout)
	}
	if plain.Motion.Signature != "" {
		t.Fatalf("token tanpa motion harus Signature \"\", dapat %q", plain.Motion.Signature)
	}
	for _, bad := range []string{
		`{` + base + `,"motion":{"signature":"berputar-cepat"}}`,
		`{` + base + `,"motion":{"signature":"kelopak","kecepatan":2}}`,
		`{` + base + `,"layout":"miring"}`,
	} {
		if _, err := ParseDesignToken([]byte(bad)); err == nil {
			t.Fatalf("token gelombang 2 asing harus ditolak: %s", bad)
		}
	}
}

// TestParseDesignTokenMetafora membuktikan token tema unggulan
// bermetafora obyek (diferensiasi tema v2 G9): metaphor terurai &
// divalidasi enum skema (piringan | amplop | paspor); token tanpa
// metaphor menghasilkan Metaphor "" (tema biasa) dan tetap valid —
// token TIDAK PERNAH diberi default metafora.
func TestParseDesignTokenMetafora(t *testing.T) {
	base := `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}`
	for _, m := range []string{"piringan", "amplop", "paspor"} {
		tok, err := ParseDesignToken([]byte(`{` + base + `,"metaphor":"` + m + `"}`))
		if err != nil {
			t.Fatalf("token metafora %q valid ditolak: %v", m, err)
		}
		if tok.Metaphor != m {
			t.Fatalf("metaphor terurai salah: dapat %q, mau %q", tok.Metaphor, m)
		}
	}
	plain, err := ParseDesignToken([]byte(`{` + base + `}`))
	if err != nil {
		t.Fatalf("token lama harus tetap valid: %v", err)
	}
	if plain.Metaphor != "" {
		t.Fatalf("token tanpa metaphor harus Metaphor \"\", dapat %q", plain.Metaphor)
	}
	for _, bad := range []string{
		`{` + base + `,"metaphor":"kereta"}`,
		`{` + base + `,"metaphor":"Piringan"}`,
		`{` + base + `,"metaphor":3}`,
	} {
		if _, err := ParseDesignToken([]byte(bad)); err == nil {
			t.Fatalf("token metafora asing harus ditolak: %s", bad)
		}
	}
}

func TestParseDesignTokenSwatches(t *testing.T) {
	withSw := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"swatches":{"sogan":"#7A4A2B","redup":"#8A7360"}}`
	tok, err := ParseDesignToken([]byte(withSw))
	if err != nil {
		t.Fatalf("token + swatches valid ditolak: %v", err)
	}
	if tok.Swatches["sogan"] != "#7A4A2B" || len(tok.Swatches) != 2 {
		t.Fatalf("swatches terurai salah: %+v", tok.Swatches)
	}
	if !tok.AccentSwatchDefined("tema") || !tok.AccentSwatchDefined("sogan") || !tok.AccentSwatchDefined("redup") {
		t.Fatal("kunci tema/sogan/redup harus terdefinisi untuk token ini")
	}
	if tok.AccentSwatchDefined("aksen") {
		t.Fatal("kunci aksen tidak didefinisikan token ini — harus false")
	}
	// Nilai swatch bukan hex -> tolak.
	bad := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"swatches":{"sogan":"coklat"}}`
	if _, err := ParseDesignToken([]byte(bad)); err == nil {
		t.Fatal("swatch bukan hex harus ditolak")
	}
	// Slot swatch di luar daftar tetap -> tolak (additionalProperties).
	foreign := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"swatches":{"ungu":"#7A4A9B"}}`
	if _, err := ParseDesignToken([]byte(foreign)); err == nil {
		t.Fatal("slot swatch asing harus ditolak")
	}
	// Token lama tanpa swatches: valid, hanya "tema" yang terdefinisi.
	plain := `{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}}`
	tok2, err := ParseDesignToken([]byte(plain))
	if err != nil {
		t.Fatalf("token lama tanpa swatches harus tetap valid: %v", err)
	}
	if !tok2.AccentSwatchDefined("tema") || tok2.AccentSwatchDefined("sogan") {
		t.Fatal("token tanpa swatches: hanya 'tema' yang boleh terdefinisi")
	}
}

func TestNormalizeName(t *testing.T) {
	if got := NormalizeName("  Sela   Ayu  Lestari "); got != "sela ayu lestari" {
		t.Fatalf("normalisasi salah: %q", got)
	}
}
