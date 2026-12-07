package auth

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGenerateSessionToken(t *testing.T) {
	raw, hash, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken: %v", err)
	}
	if len(raw) < 40 {
		t.Fatalf("token terlalu pendek: %d char", len(raw))
	}
	if hash != HashSessionToken(raw) {
		t.Fatal("hash tidak konsisten")
	}
	if hash == raw {
		t.Fatal("hash tidak boleh sama dengan token mentah")
	}
	raw2, _, _ := GenerateSessionToken()
	if raw2 == raw {
		t.Fatal("dua token tidak boleh sama")
	}
}

func TestSessionCookieHostPrefixRules(t *testing.T) {
	c := NewSessionCookie("__Host-sid", "token", time.Hour)
	if !c.Secure || !c.HttpOnly {
		t.Fatal("cookie sesi wajib Secure + HttpOnly")
	}
	if c.Path != "/" {
		t.Fatal("prefiks __Host- mensyaratkan Path=/")
	}
	// Atribut Domain TIDAK boleh ada dalam representasi header (host-only).
	if strings.Contains(c.String(), "Domain=") {
		t.Fatalf("cookie sesi tidak boleh membawa Domain: %s", c.String())
	}
}

func TestCountSessionCookies(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://app.platform.id/v1/me", nil)
	if got := CountSessionCookies(req, "__Host-sid"); got != 0 {
		t.Fatalf("tanpa cookie: dapat %d", got)
	}
	req.Header.Set("Cookie", "__Host-sid=abc; other=1")
	if got := CountSessionCookies(req, "__Host-sid"); got != 1 {
		t.Fatalf("satu cookie: dapat %d", got)
	}
	// Simulasi lemparan cookie dari subdomain: dua cookie bernama sama.
	req.Header.Set("Cookie", "__Host-sid=asli; __Host-sid=lemparan")
	if got := CountSessionCookies(req, "__Host-sid"); got != 2 {
		t.Fatalf("duplikat harus terdeteksi: dapat %d", got)
	}
}
