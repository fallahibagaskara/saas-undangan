package httpapi

import (
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

func TestSanitizeStripsSensitiveFieldValue(t *testing.T) {
	d := &huma.ErrorDetail{Location: "body.password", Message: "minLength", Value: "kata-sandi-aman"}
	SanitizeErrorDetail(d)
	if d.Value != nil {
		t.Fatalf("value password harus dibuang, dapat %v", d.Value)
	}
}

func TestSanitizeStripsNestedBodyEcho(t *testing.T) {
	// Kasus QA-01 persis: error "unexpected property" menggemakan SELURUH
	// body, termasuk password di dalamnya.
	d := &huma.ErrorDetail{
		Location: "body",
		Message:  "unexpected property",
		Value: map[string]any{
			"email": "evil@qa.id", "password": "kata-sandi-aman", "role": "admin",
		},
	}
	SanitizeErrorDetail(d)
	if d.Value != nil {
		t.Fatalf("gema body berisi password harus dibuang, dapat %v", d.Value)
	}
}

func TestSanitizeStripsCodeAndToken(t *testing.T) {
	for _, loc := range []string{"body.code", "body.token", "body.new_password", "body.items[2].otp_code"} {
		d := &huma.ErrorDetail{Location: loc, Value: "123456"}
		SanitizeErrorDetail(d)
		if d.Value != nil {
			t.Fatalf("lokasi %s: value harus dibuang", loc)
		}
	}
}

func TestSanitizeKeepsInnocentValue(t *testing.T) {
	d := &huma.ErrorDetail{Location: "body.display_name", Message: "maxLength", Value: "Nama Panjang"}
	SanitizeErrorDetail(d)
	if d.Value != "Nama Panjang" {
		t.Fatalf("value non-sensitif tidak boleh dibuang, dapat %v", d.Value)
	}
}

func TestSanitizeNestedSlice(t *testing.T) {
	d := &huma.ErrorDetail{
		Location: "body",
		Value:    []any{map[string]any{"note": "halo"}, map[string]any{"reset_token": "abc"}},
	}
	SanitizeErrorDetail(d)
	if d.Value != nil {
		t.Fatal("kunci sensitif bersarang dalam slice harus membuang value")
	}
}
