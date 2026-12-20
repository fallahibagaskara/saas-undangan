// Hashing password argon2id dengan parameter OWASP (m=19 MiB, t=2, p=1),
// disimpan sebagai string PHC: $argon2id$v=19$m=...,t=...,p=...$salt$hash.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemoryKiB  = 19 * 1024
	argonIterations = 2
	argonThreads    = 1
	argonSaltLen    = 16
	argonKeyLen     = 32

	MinPasswordLength = 10 // PRD-v2 §5.2
)

var ErrPasswordTooShort = errors.New("password minimal 10 karakter")

func HashPassword(password string) (string, error) {
	if len(password) < MinPasswordLength {
		return "", ErrPasswordTooShort
	}
	return hashArgon2id(password)
}

// MinPINLength adalah panjang minimum PIN usher (dibuat server, bukan
// dipilih pengguna — lihat invitations.GenerateUsherPIN: 8 karakter dari
// alfabet 31 simbol tanpa karakter ambigu ≈ 39,6 bit entropi, dipasangkan
// lockout DB + limiter IP; kebijakan panjang password tidak berlaku).
const MinPINLength = 8

var ErrPINTooShort = errors.New("PIN minimal 8 karakter")

// HashPIN meng-hash PIN usher dengan argon2id parameter yang sama seperti
// password. Verifikasi memakai VerifyPassword (format PHC sama).
func HashPIN(pin string) (string, error) {
	if len(pin) < MinPINLength {
		return "", ErrPINTooShort
	}
	return hashArgon2id(pin)
}

func hashArgon2id(secret string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	hash := argon2.IDKey([]byte(secret), salt, argonIterations, argonMemoryKiB, argonThreads, argonKeyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonIterations, argonThreads,
		enc.EncodeToString(salt), enc.EncodeToString(hash)), nil
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	// ["", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash]
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version, memory, iterations, threads int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, uint32(iterations), uint32(memory), uint8(threads), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
