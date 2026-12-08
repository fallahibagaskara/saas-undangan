package invitations

import (
	"encoding/json"
	"strings"
	"testing"
)

// Tes unit murni untuk timpaan data teks per varian (migrasi 00018):
// normalisasi menolak field di luar daftar teks inti, membuang string
// kosong, dan penggabungan tidak pernah mengubah data basis.

func TestNormalizeVariantDataOverride(t *testing.T) {
	out, err := NormalizeVariantDataOverride(json.RawMessage(`{
		"brideName": "Sela", "closingText": "", "quote": "Kutipan segmen",
		"en": {"quote": "Segment quote", "closingText": ""}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["brideName"] != "Sela" || m["quote"] != "Kutipan segmen" {
		t.Fatalf("field teks harus lolos: %s", out)
	}
	if _, ok := m["closingText"]; ok {
		t.Fatalf("string kosong harus dibuang (≡ tidak menimpa): %s", out)
	}
	en, _ := m["en"].(map[string]any)
	if en["quote"] != "Segment quote" {
		t.Fatalf("en.quote harus lolos: %s", out)
	}
	if _, ok := en["closingText"]; ok {
		t.Fatalf("en.closingText kosong harus dibuang: %s", out)
	}

	// Kosong / null -> {} kanonis.
	for _, raw := range []string{"", "null", "{}"} {
		out, err := NormalizeVariantDataOverride(json.RawMessage(raw))
		if err != nil || string(out) != "{}" {
			t.Fatalf("input %q harus menjadi {}: %s (%v)", raw, out, err)
		}
	}
}

func TestNormalizeVariantDataOverrideRejects(t *testing.T) {
	cases := map[string]string{
		"field struktural events": `{"events": []}`,
		"field tema":              `{"themeSlug": "arunika"}`,
		"field tak dikenal":       `{"alamat": "Jakarta"}`,
		"nilai bukan teks":        `{"brideName": 42}`,
		"en bukan objek":          `{"en": "halo"}`,
		"en field tak dikenal":    `{"en": {"venue": "X"}}`,
		"bukan objek":             `["brideName"]`,
	}
	for name, raw := range cases {
		if _, err := NormalizeVariantDataOverride(json.RawMessage(raw)); err == nil {
			t.Fatalf("%s harus ditolak: %s", name, raw)
		}
	}
}

func TestMergeVariantDataOverride(t *testing.T) {
	base := []byte(`{"brideName":"Basis","groomName":"BasisGroom","themeSlug":"arunika","en":{"quote":"Base EN","closingText":"Base closing EN"}}`)
	override := []byte(`{"brideName":"Segmen","en":{"quote":"Segmen EN"}}`)
	merged, err := MergeVariantDataOverride(base, override)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(merged, &m); err != nil {
		t.Fatal(err)
	}
	if m["brideName"] != "Segmen" {
		t.Fatalf("timpaan harus menang: %s", merged)
	}
	if m["groomName"] != "BasisGroom" || m["themeSlug"] != "arunika" {
		t.Fatalf("field tanpa timpaan harus dari basis: %s", merged)
	}
	en, _ := m["en"].(map[string]any)
	if en["quote"] != "Segmen EN" || en["closingText"] != "Base closing EN" {
		t.Fatalf("en harus digabung per sub-field: %s", merged)
	}
	// Basis tidak berubah (fungsi murni).
	if !strings.Contains(string(base), `"brideName":"Basis"`) {
		t.Fatalf("data basis tidak boleh berubah: %s", base)
	}
	// Timpaan kosong -> basis apa adanya.
	same, err := MergeVariantDataOverride(base, []byte(`{}`))
	if err != nil || string(same) != string(base) {
		t.Fatalf("timpaan kosong harus mengembalikan basis: %s (%v)", same, err)
	}
}
