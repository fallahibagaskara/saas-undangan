// Sesi DB opaque: token acak 256-bit di cookie, SHA-256-nya di database.
// Cookie memakai prefiks __Host- + server menolak cookie sesi duplikat
// (anti cookie-tossing dari subdomain tenant — Rizky security-review-v2 §2.1).
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// GenerateSessionToken mengembalikan token mentah (untuk cookie) dan hash-nya (untuk DB).
func GenerateSessionToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("rand: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashSessionToken(raw), nil
}

func HashSessionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NewSessionCookie membangun cookie sesi: Path=/ wajib, TANPA atribut
// Domain (host-only). Atribut Secure diturunkan dari config
// (Config.SessionCookieSecure): selalu true di luar development dan bila
// nama berprefiks __Host- (prefiks itu mensyaratkan Secure + Path=/);
// false hanya untuk nama polos di development lokal atas http:// polos.
func NewSessionCookie(name, raw string, ttl time.Duration, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    raw,
		Path:     "/",
		Secure:   secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	}
}

// ExpiredSessionCookie menghapus cookie sesi di browser. Atribut Secure
// harus sama dengan cookie yang diterbitkan agar penghapusan dikenali.
func ExpiredSessionCookie(name string, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Secure:   secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

// CountSessionCookies menghitung kemunculan cookie sesi di header Cookie MENTAH.
// r.Cookie() hanya mengembalikan yang pertama, jadi duplikat (indikasi lemparan
// cookie dari subdomain) hanya terlihat dari header mentah.
func CountSessionCookies(r *http.Request, name string) int {
	n := 0
	for _, h := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(h, ";") {
			k, _, _ := strings.Cut(strings.TrimSpace(part), "=")
			if k == name {
				n++
			}
		}
	}
	return n
}
