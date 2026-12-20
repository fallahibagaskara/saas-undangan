package render

// Snapshot undangan dan gerbang Turnstile RSVP/ucapan (sisa backlog
// B-2): site key TIDAK dibakar ke snapshot; skrip mengambil
// konfigurasi dinamis same-origin, menyisipkan iframe widget origin
// platform per action, memvalidasi origin postMessage, me-reset
// widget setelah submit, dan melewati widget di preview srcdoc.

import (
	"strings"
	"testing"
)

func TestRenderTurnstilePublik(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	html, size, _, err := r.RenderHTML(testSnapshot())
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	t.Logf("HTML %d byte", size)
	for _, want := range []string{
		// Slot widget di kedua form, per action terpisah.
		`data-turnstile-slot="public_rsvp"`,
		`data-turnstile-slot="public_wish"`,
		`data-turnstile-slot="public_gift_claim"`,
		// Konfigurasi dinamis same-origin (bukan site key di snapshot).
		"fetch('/v1/public/turnstile-config')",
		// Iframe disisipkan JS dari URL konfigurasi server.
		"document.createElement('iframe')",
		"fr.src=url",
		// Validasi origin postMessage terhadap origin platform server.
		"ev.origin!==tsState.origin",
		// Token dikirim sebagai turnstile_token; reset setelah submit.
		"body.turnstile_token=tsToken",
		"wbody.turnstile_token=tsToken",
		"cbody.turnstile_token=tsToken",
		"saas-turnstile-reset",
		// Preview editor srcdoc melewati widget (tidak terblokir).
		"location.href==='about:srcdoc'",
		// Pesan gagal dwibahasa.
		"Selesaikan pemeriksaan keamanan di atas",
		"Please complete the security check above",
		// Wadah responsif anti-overflow layar sempit.
		".ts-slot iframe{width:300px;max-width:100%",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("snapshot tidak memuat %q", want)
		}
	}
	// Widget Cloudflare tidak pernah dimuat langsung di hostname tamu.
	if strings.Contains(html, "challenges.cloudflare.com") {
		t.Errorf("snapshot memuat challenges.cloudflare.com — widget harus di iframe origin platform")
	}
	if size > 100*1024 {
		t.Errorf("HTML %d byte melebihi target 100 KB", size)
	}
}
