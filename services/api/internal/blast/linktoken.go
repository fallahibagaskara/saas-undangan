package blast

// Token tautan personal WA Blast (migrasi 00016, gelombang 1.5).
//
// Desain (keputusan Dimas, didokumentasikan juga di docs/wa-blast-activation.md):
//   - Token tautan adalah kredensial TERPISAH dari token undangan utama
//     tamu (pola token QR 00012): menerbitkan / mencabutnya tidak
//     mengganggu tautan yang dibagikan owner secara manual, dan sebaliknya.
//   - Token acak 128-bit (16 byte crypto/rand, hex 32 char — format sama
//     dengan token tamu agar jalur resolusi ?t= seragam).
//   - Yang disimpan untuk resolusi HANYA hash SHA-256 (guest_link_tokens),
//     sama seperti semua token lain di sistem ini.
//   - Karena worker harus menyusun tautan saat kirim (async, tanpa
//     manusia), token mentah disimpan TERENKRIPSI AES-256-GCM di
//     wa_blast_recipients.link_token_enc dengan kunci server
//     (WA_LINK_ENC_KEY, config.WALinkKeyBytes) — pola enkripsi yang sama
//     dengan secret TOTP (internal/totp). DB yang bocor sendirian tidak
//     menghasilkan tautan yang bisa dipakai.
//   - Masa berlaku: <= invitations.expires_at, maksimum 90 hari
//     (linkTokenExpiry). Pencabutan: reissue token utama tamu mencabut
//     semua token tautannya (invitations.ReissueGuestToken).

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// linkTokenMaxTTL adalah batas maksimum masa berlaku token tautan blast
// bila undangan tidak punya tanggal kedaluwarsa (paket selamanya).
const linkTokenMaxTTL = 90 * 24 * time.Hour

// newLinkToken membuat token tautan baru: (mentah, hash SHA-256 hex).
func newLinkToken() (raw string, hash string, err error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", fmt.Errorf("gagal membuat token tautan: %w", err)
	}
	raw = hex.EncodeToString(b[:])
	return raw, hashLinkToken(raw), nil
}

// hashLinkToken adalah sidik SHA-256 hex token mentah (yang disimpan DB).
func hashLinkToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// linkTokenExpiry menentukan kedaluwarsa token tautan: masa aktif
// undangan bila ada dan lebih dekat, selain itu sekarang + 90 hari.
func linkTokenExpiry(now time.Time, invitationExpiresAt *time.Time) time.Time {
	exp := now.Add(linkTokenMaxTTL)
	if invitationExpiresAt != nil && invitationExpiresAt.Before(exp) {
		exp = *invitationExpiresAt
	}
	return exp
}

// sealLinkToken mengenkripsi token mentah dengan AES-256-GCM; hasil
// base64(nonce || ciphertext) — format identik totp.EncryptSecret agar
// pola penyimpanan kredensial terenkripsi konsisten di seluruh sistem.
func sealLinkToken(key []byte, raw string) (string, error) {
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
	ct := gcm.Seal(nonce, nonce, []byte(raw), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

// openLinkToken mendekripsi hasil sealLinkToken. Gagal = kunci salah /
// data rusak; pemanggil (worker) jatuh kembali ke tautan publik, BUKAN
// menggagalkan pengiriman.
func openLinkToken(key []byte, encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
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
