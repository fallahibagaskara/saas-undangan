package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	enc, err := HashPassword("kata-sandi-rahasia")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$") {
		t.Fatalf("format PHC tidak sesuai: %s", enc)
	}
	if !VerifyPassword(enc, "kata-sandi-rahasia") {
		t.Fatal("password benar ditolak")
	}
	if VerifyPassword(enc, "kata-sandi-salah") {
		t.Fatal("password salah diterima")
	}
}

func TestHashPasswordTooShort(t *testing.T) {
	if _, err := HashPassword("pendek"); err != ErrPasswordTooShort {
		t.Fatalf("harap ErrPasswordTooShort, dapat %v", err)
	}
}

func TestVerifyPasswordGarbage(t *testing.T) {
	for _, bad := range []string{"", "bukan-phc", "$argon2id$v=19$m=x,t=y,p=z$!!$??", "$bcrypt$abc"} {
		if VerifyPassword(bad, "apa-saja-disini") {
			t.Fatalf("string rusak diterima: %q", bad)
		}
	}
}

func TestHashPIN(t *testing.T) {
	// PIN usher 8 karakter: di bawah minimum password, tapi sah untuk PIN.
	enc, err := HashPIN("ABCD2345")
	if err != nil {
		t.Fatalf("HashPIN: %v", err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$") || strings.Contains(enc, "ABCD2345") {
		t.Fatalf("hash PIN tidak sesuai: %s", enc)
	}
	if !VerifyPassword(enc, "ABCD2345") {
		t.Fatal("PIN benar ditolak")
	}
	if VerifyPassword(enc, "ABCD2346") {
		t.Fatal("PIN salah diterima")
	}
	if _, err := HashPIN("ABC2345"); err != ErrPINTooShort {
		t.Fatalf("harap ErrPINTooShort, dapat %v", err)
	}
}
