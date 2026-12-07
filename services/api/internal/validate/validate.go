// Package validate memvalidasi data undangan terhadap JSON Schema bersama
// (packages/schemas — salinan ter-embed di internal/schemas, dijaga sinkron
// oleh schemas_sync_test.go) memakai santhosh-tekuri/jsonschema v6, plus
// allowlist per-field untuk design token (Rizky security-review-v2 §4/§6:
// warna = pola hex sah, font = enum terkurasi, angka = rentang; tidak ada
// CSS mentah dari user).
package validate

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed schemas/*.json
var schemaFS embed.FS

// sectionSchemaFile memetakan tipe section/block ke file skemanya.
var sectionSchemaFile = map[string]string{
	"cover":         "section-cover.schema.json",
	"couple":        "section-couple.schema.json",
	"events":        "section-events.schema.json",
	"gallery":       "section-gallery.schema.json",
	"story":         "section-story.schema.json",
	"rsvp":          "section-rsvp.schema.json",
	"wishes":        "section-wishes.schema.json",
	"gift":          "section-gift.schema.json",
	"closing":       "section-closing.schema.json",
	"livestream":    "section-livestream.schema.json",
	"video":         "section-video.schema.json",
	"character":     "section-character.schema.json",
	"mixed-gallery": "section-mixed-gallery.schema.json",
}

// SectionTypes adalah daftar tipe section/block yang dikenal renderer.
func SectionTypes() []string {
	out := make([]string, 0, len(sectionSchemaFile))
	for t := range sectionSchemaFile {
		out = append(out, t)
	}
	return out
}

// KnownSectionType melaporkan apakah tipe section dikenal.
func KnownSectionType(t string) bool {
	_, ok := sectionSchemaFile[t]
	return ok
}

// loadSchemaBytes membaca satu file skema dari FS ter-embed.
func loadSchemaBytes(name string) ([]byte, error) {
	b, err := schemaFS.ReadFile("schemas/" + name)
	if err != nil {
		return nil, fmt.Errorf("skema %s tidak ditemukan: %w", name, err)
	}
	return b, nil
}

// validateAgainst mengembalikan error bila data tidak lolos skema.
func validateAgainst(schemaFile string, data json.RawMessage) error {
	raw, err := loadSchemaBytes(schemaFile)
	if err != nil {
		return err
	}
	c := newCompiler()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("skema %s bukan JSON valid: %w", schemaFile, err)
	}
	if err := c.addResource(schemaFile, doc); err != nil {
		return fmt.Errorf("kompilasi skema %s: %w", schemaFile, err)
	}
	sch, err := c.compile(schemaFile)
	if err != nil {
		return fmt.Errorf("kompilasi skema %s: %w", schemaFile, err)
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("data bukan JSON valid: %w", err)
	}
	if err := sch.Validate(v); err != nil {
		return fmt.Errorf("tidak lolos %s: %w", schemaFile, err)
	}
	return nil
}

// ValidateSection memvalidasi config satu section terhadap skema per-tipenya.
func ValidateSection(sectionType string, config json.RawMessage) error {
	file, ok := sectionSchemaFile[sectionType]
	if !ok {
		return fmt.Errorf("tipe section tidak dikenal: %q", sectionType)
	}
	if len(config) == 0 {
		config = json.RawMessage("{}")
	}
	return validateAgainst(file, config)
}

// ValidateInvitationData memvalidasi invitation_data.data.
func ValidateInvitationData(data json.RawMessage) error {
	if len(data) == 0 {
		data = json.RawMessage("{}")
	}
	return validateAgainst("invitation-data.schema.json", data)
}

// NormalizeInvitationData menghapus nilai string kosong ("") dari data
// undangan — string kosong ≡ field tidak ada untuk semua field string
// opsional. Tanpa ini, field URL opsional yang dikirim klien sebagai ""
// (form dashboard yang dikosongkan) atau yang lahir dari marshal ulang
// struct akan gagal pola skema (^https://, pola tanggal, dsb.) saat
// divalidasi ulang — persis yang mematahkan rollback versi (QA-EDT-01:
// snapshot v1 menyimpan musicUrl:"" dan mapsUrl:"").
//
// Normalisasi TIDAK melemahkan validasi: nilai non-kosong tetap harus
// lolos skema penuh (https, format tanggal, dsb.); yang dihapus hanya
// string kosong yang memang tidak membawa makna. Objek `en` yang kosong
// setelah normalisasi ikut dihapus; array events/accounts yang kosong
// dibiarkan apa adanya (skema mengizinkan array kosong).
func NormalizeInvitationData(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage("{}"), nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("data bukan JSON valid: %w", err)
	}
	stripEmptyStrings(m)
	for _, key := range []string{"events", "accounts"} {
		if arr, ok := m[key].([]any); ok {
			for _, it := range arr {
				if im, ok := it.(map[string]any); ok {
					stripEmptyStrings(im)
				}
			}
		}
	}
	if en, ok := m["en"].(map[string]any); ok {
		stripEmptyStrings(en)
		if len(en) == 0 {
			delete(m, "en")
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("normalisasi data: %w", err)
	}
	return out, nil
}

// stripEmptyStrings menghapus semua key bernilai string kosong dari map.
func stripEmptyStrings(m map[string]any) {
	for k, v := range m {
		if s, ok := v.(string); ok && s == "" {
			delete(m, k)
		}
	}
}

// ---------- Design token allowlist ----------

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// curatedFonts adalah daftar font yang boleh dipakai tema (OFL, self-host).
var curatedFonts = map[string]bool{
	"Plus Jakarta Sans":  true,
	"Fraunces":           true,
	"Cormorant Garamond": true,
	"Great Vibes":        true,
	"Jost":               true,
	"Inter":              true,
	"Playfair Display":   true,
	"Lora":               true,
}

// DesignToken adalah bentuk terurai tokens tema (subset yang dipakai renderer).
type DesignToken struct {
	Colors struct {
		Bg         string `json:"bg"`
		Surface    string `json:"surface"`
		Text       string `json:"text"`
		Accent     string `json:"accent"`
		Muted      string `json:"muted"`
		AccentText string `json:"accentText"`
	} `json:"colors"`
	Fonts struct {
		Display string `json:"display"`
		Body    string `json:"body"`
		Script  string `json:"script,omitempty"`
	} `json:"fonts"`
	Layout   string `json:"layout,omitempty"`
	Radius   string `json:"radius,omitempty"`
	Ornament struct {
		Set     string `json:"set,omitempty"`
		Density string `json:"density,omitempty"`
	} `json:"ornament,omitempty"`
}

// ParseDesignToken memvalidasi JSON token tema terhadap skema + allowlist
// per-field, lalu mengembalikan token terurai dengan default yang aman.
func ParseDesignToken(raw []byte) (DesignToken, error) {
	var tok DesignToken
	if err := validateAgainst("design-token.schema.json", json.RawMessage(raw)); err != nil {
		return tok, err
	}
	if err := json.Unmarshal(raw, &tok); err != nil {
		return tok, fmt.Errorf("token bukan JSON valid: %w", err)
	}
	// Allowlist tambahan di atas skema: font harus dari daftar terkurasi
	// (skema hanya membatasi panjang — nama font arbitrer bisa memicu
	// pemuatan resource luar di renderer bila lolos).
	for _, f := range []string{tok.Fonts.Display, tok.Fonts.Body, tok.Fonts.Script} {
		if f == "" {
			continue
		}
		if !curatedFonts[f] {
			return tok, fmt.Errorf("font %q tidak ada di daftar terkurasi", f)
		}
	}
	for _, c := range []string{tok.Colors.Bg, tok.Colors.Surface, tok.Colors.Text, tok.Colors.Accent} {
		if !hexColorRe.MatchString(c) {
			return tok, fmt.Errorf("warna %q bukan hex #RRGGBB", c)
		}
	}
	if tok.Ornament.Set != "" {
		if !regexp.MustCompile(`^[a-z0-9-]{1,60}$`).MatchString(tok.Ornament.Set) {
			return tok, fmt.Errorf("ornament.set %q tidak valid", tok.Ornament.Set)
		}
	}
	// Default aman bila field opsional kosong.
	if tok.Layout == "" {
		tok.Layout = "penuh"
	}
	if tok.Radius == "" {
		tok.Radius = "soft"
	}
	if tok.Colors.Muted == "" {
		tok.Colors.Muted = tok.Colors.Text
	}
	if tok.Colors.AccentText == "" {
		tok.Colors.AccentText = "#FFFFFF"
	}
	if tok.Fonts.Script == "" {
		tok.Fonts.Script = tok.Fonts.Display
	}
	return tok, nil
}

// ---------- util ----------

// NormalizeName menormalisasi nama tamu untuk kunci anti-duplikat RSVP:
// lowercase + trim + collapse spasi (sama seperti kolom normalized_name).
func NormalizeName(name string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(name)))
	return strings.Join(fields, " ")
}

// HasLink mendeteksi URL di teks ucapan (untuk moderasi: ucapan bertautan
// default tersembunyi — di sini hanya penanda, keputusan di tangan owner).
func HasLink(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "http://") || strings.Contains(lower, "https://") ||
		strings.Contains(lower, "www.")
}
