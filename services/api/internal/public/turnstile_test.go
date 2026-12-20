package public

// Test unit halaman widget + konfigurasi dinamis Turnstile publik
// (sisa backlog B-2): header CSP/frame-ancestors, site key tampil di
// halaman widget saja, secret tidak pernah tampil di mana pun, dan
// konfigurasi menunjuk URL widget absolut origin platform per action.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

const (
	testSiteKey   = "0x4AAAAAAAujiSiteKeyPublik"
	testSecretKey = "secret-uji-tidak-boleh-tampil"
	testOrigin    = "https://app.platform.id"
)

func enabledHandler() *Handler {
	h := New(nil, nil)
	h.Turnstile = &turnstile.Verifier{Secret: testSecretKey, Hostnames: []string{"app.platform.id"}}
	h.TurnstileSiteKey = testSiteKey
	h.PlatformOrigin = testOrigin
	return h
}

func TestTurnstileWidgetPage(t *testing.T) {
	h := enabledHandler()
	for _, action := range []string{TurnstileActionRSVP, TurnstileActionWish, TurnstileActionGiftClaim} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, TurnstileWidgetPath+"?action="+action, nil)
		h.turnstileWidget(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("widget %s: status %d, mau 200", action, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, testSiteKey) {
			t.Errorf("widget %s: site key publik harus tampil di halaman widget", action)
		}
		if strings.Contains(body, testSecretKey) {
			t.Errorf("widget %s: SECRET bocor ke halaman widget", action)
		}
		if !strings.Contains(body, "challenges.cloudflare.com/turnstile/v0/api.js") {
			t.Errorf("widget %s: skrip Turnstile Cloudflare hilang", action)
		}
		if !strings.Contains(body, `action:"`+action+`"`) && !strings.Contains(body, `ACTION="`+action+`"`) {
			t.Errorf("widget %s: action tidak tertanam: %s", action, body)
		}
		// Hanya token+action yang keluar via postMessage; reset didengar.
		for _, want := range []string{"postMessage", "saas-turnstile", "saas-turnstile-reset", "expired-callback"} {
			if !strings.Contains(body, want) {
				t.Errorf("widget %s: tidak memuat %q", action, want)
			}
		}
		hdr := rec.Header()
		if got := hdr.Get("Content-Security-Policy"); got != TurnstileWidgetCSP {
			t.Errorf("widget %s: CSP = %q, mau %q", action, got, TurnstileWidgetCSP)
		}
		if !strings.Contains(hdr.Get("Content-Security-Policy"), "frame-ancestors 'self' https:") {
			t.Errorf("widget %s: frame-ancestors harus mengizinkan embedding https (custom domain)", action)
		}
		if got := hdr.Get("X-Frame-Options"); got != "" {
			t.Errorf("widget %s: X-Frame-Options = %q, mau kosong (memblokir custom domain)", action, got)
		}
		if got := hdr.Get("Cache-Control"); got != "no-store" {
			t.Errorf("widget %s: Cache-Control = %q, mau no-store (rotasi kunci langsung berlaku)", action, got)
		}
	}

	// Action di luar tiga konteks publik ditolak — halaman widget tidak
	// boleh dipakai memanen token otp_request/register.
	for _, action := range []string{"", "otp_request", "register", "public_rsvp2"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, TurnstileWidgetPath+"?action="+action, nil)
		h.turnstileWidget(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("widget action %q: status %d, mau 400", action, rec.Code)
		}
	}

	// Gerbang nonaktif (dev tanpa kunci): tidak ada widget.
	off := New(nil, nil)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, TurnstileWidgetPath+"?action="+TurnstileActionRSVP, nil)
	off.turnstileWidget(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("widget nonaktif: status %d, mau 404", rec.Code)
	}
}

func TestTurnstileConfigEndpoint(t *testing.T) {
	h := enabledHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, TurnstileConfigPath, nil)
	h.turnstileConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("config: status %d, mau 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, testSecretKey) || strings.Contains(body, testSiteKey) {
		t.Fatalf("config tidak boleh memuat kunci apa pun (site key hanya di halaman widget): %s", body)
	}
	var out struct {
		Enabled        bool              `json:"enabled"`
		PlatformOrigin string            `json:"platform_origin"`
		Widgets        map[string]string `json:"widgets"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("config bukan JSON valid: %v (%s)", err, body)
	}
	if !out.Enabled || out.PlatformOrigin != testOrigin {
		t.Fatalf("config enabled/origin salah: %+v", out)
	}
	for _, action := range []string{TurnstileActionRSVP, TurnstileActionWish, TurnstileActionGiftClaim} {
		want := testOrigin + TurnstileWidgetPath + "?action=" + action
		if out.Widgets[action] != want {
			t.Errorf("widgets[%s] = %q, mau %q (absolut origin platform)", action, out.Widgets[action], want)
		}
	}

	// Nonaktif eksplisit: enabled=false saja, form jalan tanpa token.
	off := New(nil, nil)
	rec = httptest.NewRecorder()
	off.turnstileConfig(rec, httptest.NewRequest(http.MethodGet, TurnstileConfigPath, nil))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"enabled":false}` {
		t.Errorf("config nonaktif = %s, mau {\"enabled\":false}", got)
	}
}
