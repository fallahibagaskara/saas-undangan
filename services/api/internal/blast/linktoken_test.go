package blast

import (
	"strings"
	"testing"
	"time"
)

func testLinkKey() []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

// Token tautan: format sama token tamu (32 hex = 128-bit), hash konsisten,
// dan dua token tidak pernah sama.
func TestNewLinkToken(t *testing.T) {
	raw1, hash1, err := newLinkToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw1) != 32 {
		t.Fatalf("token harus 32 char hex (128-bit), dapat %d", len(raw1))
	}
	if hashLinkToken(raw1) != hash1 {
		t.Fatal("hash harus SHA-256 hex dari token mentah")
	}
	raw2, _, err := newLinkToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw1 == raw2 {
		t.Fatal("dua token tidak boleh sama")
	}
}

// Seal/open harus round-trip; kunci lain harus gagal (worker jatuh ke
// tautan publik, bukan mengirim tautan rusak).
func TestSealOpenLinkToken(t *testing.T) {
	key := testLinkKey()
	enc, err := sealLinkToken(key, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "0123456789abcdef") {
		t.Fatal("ciphertext tidak boleh memuat token mentah")
	}
	raw, err := openLinkToken(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if raw != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("round-trip gagal: %q", raw)
	}
	wrong := testLinkKey()
	wrong[0] ^= 0xff
	if _, err := openLinkToken(wrong, enc); err == nil {
		t.Fatal("kunci salah harus gagal dekripsi")
	}
	if _, err := openLinkToken(key, "bukan-base64!!"); err == nil {
		t.Fatal("ciphertext rusak harus gagal")
	}
}

// Kedaluwarsa: masa aktif undangan yang lebih dekat menang; tanpa masa
// aktif undangan, batasnya 90 hari.
func TestLinkTokenExpiry(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	invExp := now.Add(30 * 24 * time.Hour)
	if got := linkTokenExpiry(now, &invExp); !got.Equal(invExp) {
		t.Fatalf("harus mengikuti masa aktif undangan: %v", got)
	}
	far := now.Add(365 * 24 * time.Hour)
	if got := linkTokenExpiry(now, &far); !got.Equal(now.Add(linkTokenMaxTTL)) {
		t.Fatalf("masa aktif jauh harus dibatasi 90 hari: %v", got)
	}
	if got := linkTokenExpiry(now, nil); !got.Equal(now.Add(linkTokenMaxTTL)) {
		t.Fatalf("tanpa masa aktif undangan harus 90 hari: %v", got)
	}
}
