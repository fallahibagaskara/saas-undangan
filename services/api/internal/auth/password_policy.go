// Kebijakan password (QA-02, PRD-v2 §5.2): panjang minimum (ditegakkan
// HashPassword) + cek daftar password bocor/umum secara OFFLINE.
//
// Pilihan yang diambil & alasannya (juga dicatat di README repo):
//   - Daftar blokir lokal terkurasi (data/common-passwords.txt, di-embed ke
//     binary) — BUKAN API eksternal (mis. HIBP) dari jalur registrasi:
//     (1) PRD meminta cek offline; (2) jalur daftar/login tidak boleh
//     bergantung pada layanan pihak ketiga (latensi & titik gagal);
//     (3) tidak ada potongan hash password user yang meninggalkan server.
//   - Perbandingan case-insensitive + normalisasi leetspeak ringan
//     (0->o, 1->i, 3->e, 4->a, 5->s, 7->t, @->a, $->s) agar "P@ssw0rd"
//     tertangkap sama seperti "password".
//   - Pola umum ditolak: semua karakter sama, urutan digit/huruf lurus,
//     pengulangan unit pendek, pola keyboard, dan password yang memuat
//     bagian lokal email / kata dari nama tampilan (konteks akun).
package auth

import (
	_ "embed"
	"errors"
	"strings"
)

//go:embed data/common-passwords.txt
var commonPasswordsRaw string

var commonPasswords = buildBlocklist(commonPasswordsRaw)

var ErrPasswordBlocked = errors.New("password terlalu umum / termasuk daftar password bocor")
var ErrPasswordPattern = errors.New("password mengikuti pola yang mudah ditebak")
var ErrPasswordContext = errors.New("password tidak boleh memuat nama atau email kamu")

func buildBlocklist(raw string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m[normalizeLeet(strings.ToLower(line))] = struct{}{}
	}
	return m
}

var leetReplacer = strings.NewReplacer(
	"0", "o", "1", "i", "3", "e", "4", "a",
	"5", "s", "7", "t", "@", "a", "$", "s",
)

func normalizeLeet(s string) string { return leetReplacer.Replace(s) }

// CheckPasswordPolicy memeriksa password terhadap daftar blokir + pola.
// email & displayName memberi konteks akun (boleh kosong). Mengembalikan
// error siap-tampil; nil berarti lolos.
func CheckPasswordPolicy(password, email, displayName string) error {
	lower := strings.ToLower(password)
	if _, blocked := commonPasswords[normalizeLeet(lower)]; blocked {
		return ErrPasswordBlocked
	}
	if hasGuessablePattern(lower) {
		return ErrPasswordPattern
	}
	// Konteks akun: bagian lokal email (bila >= 4 char) dan kata nama
	// tampilan (bila >= 4 char) tidak boleh muncul di password.
	if email != "" {
		local := email
		if i := strings.Index(local, "@"); i >= 0 {
			local = local[:i]
		}
		if len(local) >= 4 && strings.Contains(lower, strings.ToLower(local)) {
			return ErrPasswordContext
		}
	}
	for _, word := range strings.Fields(strings.ToLower(displayName)) {
		if len(word) >= 4 && strings.Contains(lower, word) {
			return ErrPasswordContext
		}
	}
	return nil
}

func hasGuessablePattern(p string) bool {
	if len(p) == 0 {
		return false
	}
	// Semua karakter sama.
	same := true
	for i := 1; i < len(p); i++ {
		if p[i] != p[0] {
			same = false
			break
		}
	}
	if same {
		return true
	}
	// Urutan lurus naik/turun penuh (123456..., abcdef..., 987654...).
	asc, desc := true, true
	for i := 1; i < len(p); i++ {
		if p[i] != p[i-1]+1 {
			asc = false
		}
		if p[i] != p[i-1]-1 {
			desc = false
		}
	}
	if asc || desc {
		return true
	}
	// Pengulangan satu unit pendek yang mengisi seluruh password (abcabcabc).
	for unit := 1; unit <= 4 && unit*2 <= len(p); unit++ {
		if len(p)%unit == 0 && strings.Repeat(p[:unit], len(p)/unit) == p {
			return true
		}
	}
	// Pola keyboard yang sangat dikenal sebagai substring panjang.
	for _, kb := range []string{"qwerty", "asdfgh", "zxcvbn", "qazwsx", "1qaz2wsx", "qwert"} {
		if strings.Contains(p, kb) {
			return true
		}
	}
	return false
}
