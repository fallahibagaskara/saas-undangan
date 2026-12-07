package public

import (
	"strings"
	"testing"
	"time"
)

func TestPersonalizeHTMLEscapes(t *testing.T) {
	in := `<p>Kepada <span data-guest-name>Bapak/Ibu/Saudara/i</span> di tempat</p>`
	out := personalizeHTML(in, `<script>alert(1)</script>`)
	if strings.Contains(out, "<script>alert") {
		t.Fatalf("nama tamu tidak di-escape: %s", out)
	}
	if !strings.Contains(out, "&lt;script&gt;") {
		t.Fatalf("nama tamu harus tampil ter-escape: %s", out)
	}
	out = personalizeHTML(in, "Keluarga Besar Hartono")
	if !strings.Contains(out, "Keluarga Besar Hartono") {
		t.Fatalf("nama tamu tidak tersisip: %s", out)
	}
	// Tanpa nama -> tidak berubah.
	if got := personalizeHTML(in, ""); got != in {
		t.Fatalf("tanpa nama tidak boleh berubah")
	}
}

func TestIPLimiter(t *testing.T) {
	l := newIPLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !l.Allow("k") {
			t.Fatalf("percobaan %d harus diizinkan", i+1)
		}
	}
	if l.Allow("k") {
		t.Fatal("percobaan ke-4 harus ditolak")
	}
	if !l.Allow("lain") {
		t.Fatal("kunci lain tidak terpengaruh")
	}
}
