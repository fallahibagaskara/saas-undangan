package invitations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

// Fase B editor (design/editor-evolution.md §4): aturan server block
// bebas yang tidak bisa dinyatakan JSON Schema — geometri, tombol tak
// tertutup, rujukan swatch warna elemen — diuji murni di sini (pola
// yang sama seperti TestCheckDisplayAccents).

func bebasSec(cfg string) SectionInput {
	return SectionInput{Type: "bebas", Variant: "default", Enabled: true, Config: json.RawMessage(cfg)}
}

func bebasTokens(t *testing.T) (noSwatch, withSogan validate.DesignToken) {
	t.Helper()
	base := `"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}`
	var err error
	if noSwatch, err = validate.ParseDesignToken([]byte(`{` + base + `}`)); err != nil {
		t.Fatal(err)
	}
	if withSogan, err = validate.ParseDesignToken([]byte(`{` + base + `,"swatches":{"sogan":"#7A4A2B"}}`)); err != nil {
		t.Fatal(err)
	}
	return noSwatch, withSogan
}

func TestValidateBebasSectionsGeometri(t *testing.T) {
	tok, _ := bebasTokens(t)
	sah := map[string]string{
		"bidang kosong":   `{"elements":[]}`,
		"teks biasa":      `{"elements":[{"kind":"teks","x":10,"y":8,"w":80,"text":"Halo"}]}`,
		"stiker karakter": `{"elements":[{"kind":"stiker","x":60,"y":10,"pose":"sapa","size":"besar"}]}`,
		"y tepat 95":      `{"elements":[{"kind":"pemisah","x":0,"y":95,"w":100,"style":"garis"}]}`,
	}
	for name, cfg := range sah {
		if err := validateBebasSections([]SectionInput{bebasSec(cfg)}, tok, "arunika"); err != nil {
			t.Errorf("%s harus lolos: %v", name, err)
		}
	}
	liar := map[string]string{
		"x+w tembus bidang":      `{"elements":[{"kind":"teks","x":60,"y":0,"w":50,"text":"a"}]}`,
		"lebar di bawah 10":      `{"elements":[{"kind":"teks","x":0,"y":0,"w":5,"text":"a"}]}`,
		"y di atas 95":           `{"elements":[{"kind":"teks","x":0,"y":96,"w":50,"text":"a"}]}`,
		"stiker ornamen keluar":  `{"elements":[{"kind":"stiker","x":20,"y":0,"set":"siger","size":"besar"}]}`,
		"stiker karakter keluar": `{"elements":[{"kind":"stiker","x":70,"y":0,"pose":"sapa","size":"besar"}]}`,
		"elemen ke-13":           `{"elements":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"pemisah","x":0,"y":0,"w":10},`, 13), ",") + `]}`,
	}
	for name, cfg := range liar {
		if err := validateBebasSections([]SectionInput{bebasSec(cfg)}, tok, "arunika"); err == nil {
			t.Errorf("%s harus ditolak", name)
		}
	}
	// Section nonaktif tetap divalidasi (data tersimpan harus sah).
	bad := bebasSec(`{"elements":[{"kind":"teks","x":60,"y":0,"w":50,"text":"a"}]}`)
	bad.Enabled = false
	if err := validateBebasSections([]SectionInput{bad}, tok, "arunika"); err == nil {
		t.Error("geometri liar di section nonaktif tetap harus ditolak")
	}
	// Section tipe lain diabaikan fungsi ini.
	other := SectionInput{Type: "couple", Variant: "default", Enabled: true, Config: json.RawMessage(`{"showParents":true}`)}
	if err := validateBebasSections([]SectionInput{other}, tok, "arunika"); err != nil {
		t.Errorf("section non-bebas harus diabaikan: %v", err)
	}
}

func TestValidateBebasSectionsTombol(t *testing.T) {
	tok, _ := bebasTokens(t)
	btn := `{"kind":"tombol","x":25,"y":80,"w":50,"label":"Lihat Lokasi","url":"https://maps.google.com/?q=x"}`
	// Tombol sendirian / berdampingan dengan teks: lolos.
	ok := `{"ratio":"kotak","elements":[` + btn + `,{"kind":"teks","x":0,"y":80,"w":20,"text":"Halo"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(ok)}, tok, "arunika"); err != nil {
		t.Fatalf("tombol berdampingan harus lolos: %v", err)
	}
	// Teks panjang menimpa area tombol: ditolak.
	cover := `{"ratio":"kotak","elements":[` + btn + `,{"kind":"teks","x":20,"y":75,"w":60,"text":"` + strings.Repeat("a", 300) + `"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(cover)}, tok, "arunika"); err == nil {
		t.Fatal("tombol tertutup teks harus ditolak")
	}
	// Gambar menimpa tombol: ditolak.
	coverImg := `{"ratio":"kotak","elements":[` + btn + `,{"kind":"gambar","x":25,"y":70,"w":50,"assetId":"123e4567-e89b-12d3-a456-426614174000"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(coverImg)}, tok, "arunika"); err == nil {
		t.Fatal("tombol tertutup gambar harus ditolak")
	}
	// Stiker (dekorasi) menimpa tombol: LOLOS — dekorasi dirender
	// pointer-events:none, tidak menghalangi klik.
	decor := `{"ratio":"kotak","elements":[` + btn + `,{"kind":"stiker","x":25,"y":78,"set":"siger","size":"sedang"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(decor)}, tok, "arunika"); err != nil {
		t.Fatalf("tombol ditimpa dekorasi harus lolos: %v", err)
	}
	// Elemen penutup yang tersembunyi: LOLOS (tidak dirender).
	hidden := `{"ratio":"kotak","elements":[` + btn + `,{"kind":"teks","x":20,"y":75,"w":60,"hidden":true,"text":"` + strings.Repeat("a", 300) + `"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(hidden)}, tok, "arunika"); err != nil {
		t.Fatalf("tombol ditimpa elemen tersembunyi harus lolos: %v", err)
	}
	// Tombol terlalu sempit: ditolak walau sendirian.
	narrow := `{"elements":[{"kind":"tombol","x":0,"y":0,"w":25,"label":"x","url":"https://contoh.id"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(narrow)}, tok, "arunika"); err == nil {
		t.Fatal("tombol lebar 25 harus ditolak (minimum 30)")
	}
}

func TestValidateBebasSectionsWarnaSwatch(t *testing.T) {
	noSwatch, withSogan := bebasTokens(t)
	cfg := `{"elements":[{"kind":"teks","x":0,"y":0,"w":50,"text":"a","color":"sogan"}]}`
	if err := validateBebasSections([]SectionInput{bebasSec(cfg)}, noSwatch, "arunika"); err == nil {
		t.Fatal("warna teks sogan tanpa swatch tema harus ditolak")
	}
	if err := validateBebasSections([]SectionInput{bebasSec(cfg)}, withSogan, "siger-emas"); err != nil {
		t.Fatalf("warna teks sogan + swatch sogan harus lolos: %v", err)
	}
	// Warna token dasar selalu sah.
	for _, c := range []string{"teks", "aksen", "muted"} {
		c2 := `{"elements":[{"kind":"teks","x":0,"y":0,"w":50,"text":"a","color":"` + c + `"}]}`
		if err := validateBebasSections([]SectionInput{bebasSec(c2)}, noSwatch, "arunika"); err != nil {
			t.Errorf("warna dasar %s harus lolos: %v", c, err)
		}
	}
}

func TestBebasStats(t *testing.T) {
	cfg := `{"elements":[` +
		`{"kind":"gambar","x":0,"y":0,"w":40,"assetId":"123e4567-e89b-12d3-a456-426614174000"},` +
		`{"kind":"gambar","x":50,"y":0,"w":40,"assetId":"123e4567-e89b-12d3-a456-426614174001"},` +
		`{"kind":"stiker","x":0,"y":50,"pose":"sapa"},` +
		`{"kind":"stiker","x":50,"y":50,"set":"siger"},` +
		`{"kind":"teks","x":0,"y":80,"w":50,"text":"a"}]}`
	ids, chars, err := bebasStats(json.RawMessage(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 {
		t.Errorf("assetIDs = %d, harap 2", len(ids))
	}
	if chars != 1 {
		t.Errorf("stickerChars = %d, harap 1 (hanya stiker pose; stiker set ornamen bukan karakter)", chars)
	}
}

// TestMinimalSectionsValid: susunan "Mulai dari Kosong" = tepat satu
// cover minimal yang lolos skema (cover tidak boleh absen — momen
// Buka Undangan adalah pola inti; lihat MinimalSections).
func TestMinimalSectionsValid(t *testing.T) {
	secs := MinimalSections()
	if len(secs) != 1 || secs[0].Type != "cover" {
		t.Fatalf("MinimalSections = %d section, harap tepat 1 cover", len(secs))
	}
	if err := validate.ValidateSection(secs[0].Type, secs[0].Config); err != nil {
		t.Errorf("cover minimal tidak valid: %v", err)
	}
	if len(DefaultSections()) != 9 {
		t.Error("DefaultSections tidak boleh berubah oleh Fase B")
	}
}

// TestBebasSkemaSinkronRenderer menjaga enum pustaka stiker di skema
// bebas tetap sama persis dengan pustaka renderer (set ornamen & pose
// karakter) — skema tidak boleh menjanjikan stiker yang tidak bisa
// digambar renderer, dan sebaliknya.
func TestBebasSkemaSinkronRenderer(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "schemas", "section-bebas.schema.json"))
	if err != nil {
		t.Fatalf("baca skema bebas: %v", err)
	}
	var doc struct {
		Properties struct {
			Elements struct {
				Items struct {
					OneOf []struct {
						Properties map[string]struct {
							Enum []string `json:"enum"`
						} `json:"properties"`
					} `json:"oneOf"`
				} `json:"items"`
			} `json:"elements"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("skema bebas bukan JSON valid: %v", err)
	}
	var setEnum, poseEnum []string
	for _, form := range doc.Properties.Elements.Items.OneOf {
		if p, ok := form.Properties["set"]; ok {
			setEnum = p.Enum
		}
		if p, ok := form.Properties["pose"]; ok {
			poseEnum = p.Enum
		}
	}
	if len(setEnum) == 0 || len(poseEnum) == 0 {
		t.Fatal("enum set/pose stiker tidak ditemukan di skema bebas")
	}
	if len(setEnum) != len(render.OrnamentSets) {
		t.Errorf("enum set skema = %d, renderer punya %d set", len(setEnum), len(render.OrnamentSets))
	}
	for _, s := range setEnum {
		if !render.OrnamentSets[s] {
			t.Errorf("set %q di skema tidak dikenal renderer", s)
		}
	}
	if len(poseEnum) != len(render.CharacterPoses) {
		t.Errorf("enum pose skema = %d, renderer punya %d pose", len(poseEnum), len(render.CharacterPoses))
	}
	for _, p := range poseEnum {
		if !render.CharacterPoses[p] {
			t.Errorf("pose %q di skema tidak dikenal renderer", p)
		}
	}
}
