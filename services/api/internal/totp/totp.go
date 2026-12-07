// Package totp menyediakan 2FA TOTP (RFC 6238) untuk peran admin/support
// (backlog B-1, security-review-v2 syarat v1 #6).
//
//   - Secret dibuat acak 160-bit (20 byte, base32 tanpa padding) dan disimpan
//     TERENKRIPSI AES-256-GCM dengan kunci dari env ADMIN_TOTP_KEY — tidak
//     pernah plaintext di database.
//   - Verifikasi memakai pquerna/otp (TOTP 6 digit, periode 30 dtk, toleransi
//     1 langkah ke tiap arah untuk jam yang sedikit miring).
//   - Kode pemulihan sekali pakai: 8 karakter dari alfabet tanpa huruf yang
//     mudah tertukar; hanya hash SHA-256-nya yang disimpan.
package totp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	// Issuer tampil di aplikasi authenticator (Google/Microsoft Authenticator).
	Issuer = "SaaS Undangan"
	// RecoveryCodeCount adalah jumlah kode pemulihan yang dibuat saat TOTP diaktifkan.
	RecoveryCodeCount = 10
)

// recoveryAlphabet sengaja tanpa 0/O, 1/I/l agar kode mudah dibaca & diketik.
const recoveryAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// GenerateSecret membuat secret TOTP baru (base32 tanpa padding).
func GenerateSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// OTPAuthURL membangun URL otpauth:// untuk dipindai aplikasi authenticator.
// Dashboard me-render URL ini menjadi QR (pustaka qrcode sudah dipakai di
// dashboard); API tidak perlu menghasilkan gambar QR.
func OTPAuthURL(secret, account string) string {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      Issuer,
		AccountName: account,
		Secret:      []byte(secret),
	})
	if err != nil {
		// Generate hanya gagal bila secret tidak valid base32 — secret kita
		// selalu dibuat GenerateSecret, jadi ini tidak seharusnya terjadi.
		// Fallback: rakit URL manual dengan format standar.
		return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
			Issuer, account, secret, Issuer)
	}
	return key.URL()
}

// Verify memeriksa kode 6 digit terhadap secret pada waktu tertentu.
// Mengembalikan false (tanpa error) bila kode salah atau tidak berbentuk angka.
func Verify(code, secret string, at time.Time) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	ok, err := totp.ValidateCustom(code, secret, at, totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && ok
}

// GenerateCode menghitung kode TOTP saat ini untuk sebuah secret — dipakai
// test (dan hanya test) agar verifikasi dapat diuji tanpa authenticator.
func GenerateCode(secret string, at time.Time) (string, error) {
	return totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
}

// ---------- Enkripsi secret saat disimpan ----------

// ParseKey memvalidasi kunci enkripsi dari env: base64 dari tepat 32 byte
// (AES-256). Kunci yang salah panjang ditolak mentah-mentah (fail-closed).
func ParseKey(b64 string) ([]byte, error) {
	if b64 == "" {
		return nil, errors.New("ADMIN_TOTP_KEY kosong")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("ADMIN_TOTP_KEY bukan base64: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("ADMIN_TOTP_KEY harus 32 byte, dapat %d byte", len(key))
	}
	return key, nil
}

// RandomKey membuat kunci 32 byte baru (base64) — dipakai config saat
// ADMIN_TOTP_KEY tidak diisi di dev (ephemeral) dan untuk .env.example.
func RandomKey() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}
	return base64.StdEncoding.EncodeToString(key), nil
}

// EncryptSecret mengenkripsi secret TOTP dengan AES-256-GCM; hasil
// base64(nonce || ciphertext) untuk disimpan di kolom totp_secret.
func EncryptSecret(key []byte, secret string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}
	ct := gcm.Seal(nonce, nonce, []byte(secret), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

// DecryptSecret mendekripsi hasil EncryptSecret. Gagal bila kunci salah
// atau data rusak — pemanggil harus memperlakukannya sebagai "TOTP tidak
// dapat diverifikasi" (fail-closed), bukan fallback ke tanpa-2FA.
func DecryptSecret(key []byte, encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", fmt.Errorf("ciphertext bukan base64: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext terlalu pendek")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("dekripsi gagal: %w", err)
	}
	return string(pt), nil
}

// ---------- Kode pemulihan sekali pakai ----------

// GenerateRecoveryCodes membuat n kode pemulihan (format XXXX-XXXX) beserta
// hash SHA-256-nya untuk disimpan. Kode mentah hanya dikembalikan sekali.
func GenerateRecoveryCodes(n int) (codes []string, hashes []string, err error) {
	if n <= 0 {
		return nil, nil, errors.New("jumlah kode harus > 0")
	}
	codes = make([]string, 0, n)
	hashes = make([]string, 0, n)
	seen := map[string]bool{}
	for len(codes) < n {
		b := make([]byte, 8)
		if _, err := rand.Read(b); err != nil {
			return nil, nil, fmt.Errorf("rand: %w", err)
		}
		var sb strings.Builder
		for i, v := range b {
			if i == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(v)%len(recoveryAlphabet)])
		}
		code := sb.String()
		if seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
		hashes = append(hashes, HashRecoveryCode(code))
	}
	return codes, hashes, nil
}

// NormalizeRecoveryCode merapikan input pengguna (huruf besar, tanpa spasi,
// tanda hubung opsional) sebelum di-hash.
func NormalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, " ", "")
	code = strings.ReplaceAll(code, "-", "")
	if len(code) != 8 {
		return code
	}
	return code[:4] + "-" + code[4:]
}

// HashRecoveryCode menghitung hash penyimpanan untuk satu kode pemulihan.
func HashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(NormalizeRecoveryCode(code)))
	return fmt.Sprintf("%x", sum[:])
}
