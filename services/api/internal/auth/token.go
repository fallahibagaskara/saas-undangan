// Token akun sekali pakai untuk verifikasi email & reset password (QA-02).
// Pola sama dengan token sesi: 256-bit acak, yang disimpan hanya SHA-256-nya
// (tabel account_tokens). Token mentah hanya hidup di email yang dikirim dan
// di request verifikasi — tidak pernah di log (stub mail mencatat awalan
// hash saja, pola QA-07).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

const (
	TokenPurposeEmailVerify   = "email_verify"
	TokenPurposePasswordReset = "password_reset"

	EmailVerifyTokenTTL   = 24 * time.Hour // PRD-v2 §5.2
	PasswordResetTokenTTL = time.Hour      // lebih pendek: token ini setara kredensial penuh
)

var ErrAccountTokenInvalid = errors.New("token tidak valid atau sudah kedaluwarsa")

func hashAccountToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// IssueAccountToken menerbitkan token baru untuk user+purpose. Token aktif
// sebelumnya untuk purpose yang sama dihanguskan lebih dulu (satu token aktif
// per user per purpose).
func IssueAccountToken(ctx context.Context, q *sqlc.Queries, userID uuid.UUID, purpose string, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rand token: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	if err := q.InvalidateUserAccountTokens(ctx, sqlc.InvalidateUserAccountTokensParams{
		UserID: userID, Purpose: purpose,
	}); err != nil {
		return "", fmt.Errorf("hanguskan token lama: %w", err)
	}
	if _, err := q.CreateAccountToken(ctx, sqlc.CreateAccountTokenParams{
		UserID:    userID,
		Purpose:   purpose,
		TokenHash: hashAccountToken(raw),
		ExpiresAt: time.Now().Add(ttl),
	}); err != nil {
		return "", fmt.Errorf("simpan token: %w", err)
	}
	return raw, nil
}

// ValidateAccountToken memeriksa token mentah TANPA mengonsumsinya (untuk
// jalur yang perlu pemeriksaan lain dulu, mis. kebijakan password baru pada
// reset). Token salah/kedaluwarsa/sudah dipakai semuanya menghasilkan
// ErrAccountTokenInvalid (tanpa rincian — anti oracle).
func ValidateAccountToken(ctx context.Context, q *sqlc.Queries, raw, purpose string) (sqlc.AccountToken, error) {
	row, err := q.GetAccountTokenByHash(ctx, sqlc.GetAccountTokenByHashParams{
		TokenHash: hashAccountToken(raw), Purpose: purpose,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.AccountToken{}, ErrAccountTokenInvalid
	}
	if err != nil {
		return sqlc.AccountToken{}, fmt.Errorf("baca token: %w", err)
	}
	if row.ConsumedAt != nil || time.Now().After(row.ExpiresAt) {
		return sqlc.AccountToken{}, ErrAccountTokenInvalid
	}
	return row, nil
}

// ConsumeAccountTokenByID menandai token terpakai. Baris yang sudah
// terkonsumsi menghasilkan ErrAccountTokenInvalid (query :one dengan
// RETURNING — sekali pakai ditegakkan atomik oleh database).
func ConsumeAccountTokenByID(ctx context.Context, q *sqlc.Queries, id uuid.UUID) error {
	if _, err := q.ConsumeAccountToken(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAccountTokenInvalid
		}
		return fmt.Errorf("konsumsi token: %w", err)
	}
	return nil
}

// ConsumeAccountToken = Validate + Consume dalam satu panggilan.
func ConsumeAccountToken(ctx context.Context, q *sqlc.Queries, raw, purpose string) (uuid.UUID, error) {
	row, err := ValidateAccountToken(ctx, q, raw, purpose)
	if err != nil {
		return uuid.Nil, err
	}
	if err := ConsumeAccountTokenByID(ctx, q, row.ID); err != nil {
		return uuid.Nil, err
	}
	return row.UserID, nil
}
