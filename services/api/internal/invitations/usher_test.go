package invitations

import (
	"strings"
	"testing"
)

func TestGenerateUsherPINFormat(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		pin, err := generateUsherPIN()
		if err != nil {
			t.Fatal(err)
		}
		if !validUsherPINFormat(pin) {
			t.Fatalf("PIN %q tidak sesuai format alfabet/length", pin)
		}
		if strings.ContainsAny(pin, "0O1IL") {
			t.Fatalf("PIN %q mengandung karakter ambigu", pin)
		}
		seen[pin] = true
	}
	// 200 PIN dari ruang 31^8 harus praktis semuanya unik.
	if len(seen) < 199 {
		t.Fatalf("terlalu banyak tabrakan PIN: %d unik dari 200", len(seen))
	}
}

func TestUsherPINFormatNormalize(t *testing.T) {
	if got := formatUsherPIN("ABCD2345"); got != "ABCD-2345" {
		t.Fatalf("formatUsherPIN = %q", got)
	}
	for in, want := range map[string]string{
		"ABCD-2345":  "ABCD2345",
		"abcd2345":   "ABCD2345",
		" abcd 2345": "ABCD2345",
		"ABCD2345":   "ABCD2345",
	} {
		if got := normalizeUsherPIN(in); got != want {
			t.Fatalf("normalizeUsherPIN(%q) = %q, harap %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "ABC2345", "ABCD23456", "ABCD2340", "ABCD234O", "ABCD-234"} {
		if validUsherPINFormat(normalizeUsherPIN(bad)) {
			t.Fatalf("PIN %q seharusnya tidak valid", bad)
		}
	}
}

func TestUsherBearer(t *testing.T) {
	for in, want := range map[string]string{
		"Bearer abc123":  "abc123",
		"bearer abc123":  "abc123",
		"Bearer  abc123": "abc123",
		"abc123":         "",
		"Basic abc123":   "",
		"":               "",
		"Bearer ":        "",
	} {
		if got := usherBearer(in); got != want {
			t.Fatalf("usherBearer(%q) = %q, harap %q", in, got, want)
		}
	}
}
