package validate

import (
	"encoding/json"
	"testing"
)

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

func TestNormalizeName(t *testing.T) {
	if got := NormalizeName("  Sela   Ayu  Lestari "); got != "sela ayu lestari" {
		t.Fatalf("normalisasi salah: %q", got)
	}
}
