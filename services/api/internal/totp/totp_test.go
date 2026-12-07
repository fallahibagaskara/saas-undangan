package totp

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateAndVerify(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	code, err := GenerateCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(code, secret, now) {
		t.Fatal("kode yang baru dibuat harus lolos verifikasi")
	}
	if Verify("000000", secret, now) {
		t.Fatal("kode salah harus ditolak")
	}
	if Verify(code, secret, now.Add(5*time.Minute)) {
		t.Fatal("kode dari 5 menit lalu harus ditolak (di luar skew)")
	}
	if got := OTPAuthURL(secret, "admin@contoh.id"); !strings.HasPrefix(got, "otpauth://totp/") {
		t.Fatalf("otpauth URL tidak valid: %s", got)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	keyB64, err := RandomKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseKey(keyB64)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := GenerateSecret()
	enc, err := EncryptSecret(key, secret)
	if err != nil {
		t.Fatal(err)
	}
	if enc == secret {
		t.Fatal("ciphertext tidak boleh sama dengan plaintext")
	}
	dec, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if dec != secret {
		t.Fatal("dekripsi harus mengembalikan secret awal")
	}
	// Kunci salah -> gagal (fail-closed).
	otherB64, _ := RandomKey()
	other, _ := ParseKey(otherB64)
	if _, err := DecryptSecret(other, enc); err == nil {
		t.Fatal("dekripsi dengan kunci salah harus gagal")
	}
	if _, err := ParseKey("terlalu-pendek"); err == nil {
		t.Fatal("kunci bukan base64 32 byte harus ditolak")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes, err := GenerateRecoveryCodes(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("harus 10 kode, dapat %d/%d", len(codes), len(hashes))
	}
	for i, c := range codes {
		if len(c) != 9 || c[4] != '-' {
			t.Fatalf("format kode salah: %q", c)
		}
		if HashRecoveryCode(c) != hashes[i] {
			t.Fatal("hash kode pemulihan tidak konsisten")
		}
		if HashRecoveryCode(strings.ToLower(strings.ReplaceAll(c, "-", ""))) != hashes[i] {
			t.Fatal("normalisasi kode (huruf kecil, tanpa tanda hubung) harus menghasilkan hash yang sama")
		}
	}
}
