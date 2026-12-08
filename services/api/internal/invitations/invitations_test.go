package invitations

import (
	"encoding/json"
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/validate"
)

func TestValidateSlug(t *testing.T) {
	valid := []string{"sela-dimas", "und-a1b2c3d4", "abc", "a-1-b", "nikah2027"}
	for _, s := range valid {
		if err := ValidateSlug(s); err != nil {
			t.Errorf("slug %q harus valid: %v", s, err)
		}
	}
	invalid := []string{"", "ab", "Admin", "slug spasi", "-awal", "akhir-", "ga--nda", "admin", "login", "i", "media", "UPPER", "titik.com", "garis_bawah"}
	for _, s := range invalid {
		if err := ValidateSlug(s); err == nil {
			t.Errorf("slug %q harus ditolak", s)
		}
	}
}

// Fase A: aturan rujukan display.accent — kunci selain "tema" wajib
// didefinisikan swatches tema; fungsi murni, tanpa DB. Section varian
// Split memakai SectionInput yang sama, jadi warisannya ikut teruji.
func TestCheckDisplayAccents(t *testing.T) {
	tokNoSwatch, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"}}`))
	if err != nil {
		t.Fatal(err)
	}
	tokSogan, err := validate.ParseDesignToken([]byte(`{"colors":{"bg":"#FBF3EC","surface":"#FFF9F2","text":"#3B2413","accent":"#C6A15B"},"fonts":{"display":"Fraunces","body":"Plus Jakarta Sans"},"swatches":{"sogan":"#7A4A2B"}}`))
	if err != nil {
		t.Fatal(err)
	}
	sec := func(cfg string) SectionInput {
		return SectionInput{Type: "couple", Variant: "default", Enabled: true, Config: json.RawMessage(cfg)}
	}
	// Tanpa display / display tanpa accent: selalu lolos.
	if err := checkDisplayAccents([]SectionInput{sec(`{"showParents":true}`)}, tokNoSwatch, "arunika"); err != nil {
		t.Fatalf("tanpa display harus lolos: %v", err)
	}
	if err := checkDisplayAccents([]SectionInput{sec(`{"display":{"align":"kiri"}}`)}, tokNoSwatch, "arunika"); err != nil {
		t.Fatalf("display tanpa accent harus lolos: %v", err)
	}
	// "tema" selalu sah walau tema tanpa swatches.
	if err := checkDisplayAccents([]SectionInput{sec(`{"display":{"accent":"tema"}}`)}, tokNoSwatch, "arunika"); err != nil {
		t.Fatalf("accent tema harus lolos: %v", err)
	}
	// Kunci tak terdefinisi tema -> tolak, termasuk di section nonaktif.
	bad := sec(`{"display":{"accent":"sogan"}}`)
	if err := checkDisplayAccents([]SectionInput{bad}, tokNoSwatch, "arunika"); err == nil {
		t.Fatal("accent sogan tanpa swatch tema harus ditolak")
	}
	bad.Enabled = false
	if err := checkDisplayAccents([]SectionInput{bad}, tokNoSwatch, "arunika"); err == nil {
		t.Fatal("accent tak terdefinisi di section nonaktif tetap harus ditolak")
	}
	// Kunci yang didefinisikan tema -> lolos.
	if err := checkDisplayAccents([]SectionInput{sec(`{"display":{"accent":"sogan"}}`)}, tokSogan, "siger-emas"); err != nil {
		t.Fatalf("accent sogan + swatch sogan harus lolos: %v", err)
	}
	// Daftar campuran: satu pelanggar di tengah tetap ketahuan.
	mixed := []SectionInput{
		sec(`{"display":{"accent":"tema"}}`),
		sec(`{"display":{"accent":"redup"}}`),
	}
	if err := checkDisplayAccents(mixed, tokSogan, "siger-emas"); err == nil {
		t.Fatal("accent redup (tak terdefinisi) di daftar campuran harus ditolak")
	}
}

// Section default undangan baru harus lolos skema bersama — bila skema
// berubah dan default tertinggal, test ini menangkapnya.
func TestDefaultSectionsValid(t *testing.T) {
	secs := DefaultSections()
	if len(secs) != 9 {
		t.Fatalf("section default: %d, harap 9", len(secs))
	}
	seen := map[string]bool{}
	for _, s := range secs {
		if seen[s.Type] {
			t.Errorf("tipe section default ganda: %s", s.Type)
		}
		seen[s.Type] = true
		if err := validate.ValidateSection(s.Type, s.Config); err != nil {
			t.Errorf("section default %s tidak valid: %v", s.Type, err)
		}
	}
}
