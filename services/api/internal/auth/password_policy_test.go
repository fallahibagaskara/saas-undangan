package auth

import "testing"

func TestPolicyBlocksCommonPasswords(t *testing.T) {
	// Semua entri di bawah ada persis di daftar blokir (setelah lowercase /
	// normalisasi leetspeak). Daftar memakai pencocokan persis — varian
	// berimbuhan bebas (mis. "sayang12345") memang tidak dijamin tertangkap
	// oleh daftar; itu batas desain yang didokumentasikan.
	for _, pw := range []string{
		"Password123",  // "password123" di daftar, case-insensitive
		"p@ssw0rd",     // leetspeak -> "password"
		"indonesia123", // khas Indonesia
		"bismillah123", // khas Indonesia
		"Qwerty123",    // "qwerty123" di daftar
		"123456789",    // daftar global teratas
	} {
		if err := CheckPasswordPolicy(pw, "user@contoh.id", "User"); err == nil {
			t.Errorf("password %q seharusnya ditolak", pw)
		}
	}
}

func TestPolicyBlocksPatterns(t *testing.T) {
	cases := map[string]string{
		"aaaaaaaaaa": "semua karakter sama",
		"abcdefghij": "urutan huruf naik",
		"9876543210": "urutan digit turun",
		"ababababab": "unit pendek berulang penuh",
		"qwertyuiop": "pola keyboard",
	}
	for pw, why := range cases {
		if err := CheckPasswordPolicy(pw, "", ""); err != ErrPasswordPattern && err != ErrPasswordBlocked {
			t.Errorf("%s (%q): harap ditolak pola/blokir, dapat %v", why, pw, err)
		}
	}
}

func TestPolicyBlocksAccountContext(t *testing.T) {
	if err := CheckPasswordPolicy("budi.santoso99", "budi.santoso@contoh.id", "Budi"); err != ErrPasswordContext {
		t.Errorf("memuat lokal email: harap ErrPasswordContext, dapat %v", err)
	}
	if err := CheckPasswordPolicy("xxSANTOSOxx99", "lain@contoh.id", "Budi Santoso"); err != ErrPasswordContext {
		t.Errorf("memuat kata nama: harap ErrPasswordContext, dapat %v", err)
	}
}

func TestPolicyAcceptsStrongPassword(t *testing.T) {
	if err := CheckPasswordPolicy("Kuda-Lari!Pagi42", "sari@contoh.id", "Sari Dewi"); err != nil {
		t.Fatalf("password kuat ditolak: %v", err)
	}
	if err := CheckPasswordPolicy("meja kayu bundar 77", "sari@contoh.id", "Sari Dewi"); err != nil {
		t.Fatalf("frasa kuat ditolak: %v", err)
	}
}
