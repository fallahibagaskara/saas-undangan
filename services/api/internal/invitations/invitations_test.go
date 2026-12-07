package invitations

import (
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
