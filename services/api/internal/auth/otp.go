// Layanan OTP WhatsApp.
//
// Aturan keamanan (Rizky security-review-v2 §2, PRD-v2 §5.2):
//   - Kode 6 digit, berlaku 5 menit, disimpan sebagai HMAC-SHA256 ber-pepper.
//   - Kegagalan dihitung KUMULATIF per nomor di otp_phone_counters; menerbitkan
//     kode baru TIDAK mereset jatah tebak. Hanya verifikasi sukses yang mereset.
//   - Lockout progresif: >=10 gagal -> 15 mnt, >=20 -> 1 jam, >=30 -> 24 jam.
//   - Kirim dibatasi: jeda 60 detik antar-kirim, maks 3 kode per nomor per jam,
//     dan circuit breaker global maks kode per 24 jam semua nomor (B-2;
//     OTP_DAILY_GLOBAL_CAP, default 1000) — Turnstile bukan kontrol tunggal.
//   - Satu kode hangus setelah 5 percobaan gagal pada kode itu.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

var (
	ErrOTPLocked     = errors.New("nomor terkunci sementara karena terlalu banyak percobaan gagal")
	ErrOTPCooldown   = errors.New("tunggu sebelum meminta kode baru")
	ErrOTPSendLimit  = errors.New("batas pengiriman kode per jam tercapai")
	ErrOTPInvalid    = errors.New("kode OTP salah atau sudah kedaluwarsa")
	ErrOTPNotPending = errors.New("tidak ada kode OTP aktif untuk nomor ini")
	// ErrOTPGlobalCap: circuit breaker biaya OTP global tercapai
	// (backlog B-2) — kode tidak diterbitkan/dikirim.
	ErrOTPGlobalCap = errors.New("layanan OTP sedang sibuk, coba lagi nanti")
)

const (
	otpTTL           = 5 * time.Minute
	otpMaxPerCode    = 5
	otpSendCooldown  = 60 * time.Second
	otpSendPerHour   = 3
	otpLockThreshold = 10
	// defaultOTPDailyGlobalCap: maks kode OTP per 24 jam untuk semua
	// nomor bila OTP_DAILY_GLOBAL_CAP tidak diisi (circuit breaker
	// biaya, backlog B-2). Cukup longgar untuk peluncuran awal,
	// cukup ketat untuk memutus banjir OTP berbayar.
	defaultOTPDailyGlobalCap = 1000
)

type OTPService struct {
	q      *sqlc.Queries
	wa     wa.Provider
	pepper []byte
	audit  *audit.Writer // QA-03: kejadian OTP ikut tercatat; boleh nil
	// DailyGlobalCap adalah circuit breaker biaya OTP global
	// (OTP_DAILY_GLOBAL_CAP). <= 0 = defaultOTPDailyGlobalCap.
	DailyGlobalCap int64
}

func NewOTPService(q *sqlc.Queries, provider wa.Provider, pepper string, auditW *audit.Writer) *OTPService {
	return &OTPService{q: q, wa: provider, pepper: []byte(pepper), audit: auditW}
}

func (s *OTPService) auditEvent(ctx context.Context, action, phone string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	m := MetaFrom(ctx)
	s.audit.Log(ctx, audit.Event{
		Action: action, TargetType: "phone", TargetID: phone, IP: m.IP, Metadata: meta,
	})
}

func (s *OTPService) hashCode(phone, purpose, code string) string {
	mac := hmac.New(sha256.New, s.pepper)
	mac.Write([]byte(phone + ":" + purpose + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

func lockDuration(failedTotal int32) time.Duration {
	switch {
	case failedTotal >= 30:
		return 24 * time.Hour
	case failedTotal >= 20:
		return time.Hour
	case failedTotal >= otpLockThreshold:
		return 15 * time.Minute
	default:
		return 0
	}
}

// RequestCode menerbitkan kode baru dan mengirimnya lewat provider WA.
func (s *OTPService) RequestCode(ctx context.Context, phone, purpose string) error {
	ctr, err := s.q.GetOTPPhoneCounter(ctx, phone)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("baca penghitung OTP: %w", err)
	}
	if err == nil {
		now := time.Now()
		if ctr.LockedUntil != nil && ctr.LockedUntil.After(now) {
			return ErrOTPLocked
		}
		if ctr.LastSentAt != nil && now.Sub(*ctr.LastSentAt) < otpSendCooldown {
			return ErrOTPCooldown
		}
		if ctr.SentWindowStartedAt != nil &&
			now.Sub(*ctr.SentWindowStartedAt) < time.Hour &&
			ctr.SentInWindow >= otpSendPerHour {
			return ErrOTPSendLimit
		}
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return fmt.Errorf("rand OTP: %w", err)
	}
	code := fmt.Sprintf("%06d", n.Int64())

	capGlobal := s.DailyGlobalCap
	if capGlobal <= 0 {
		capGlobal = defaultOTPDailyGlobalCap
	}
	if _, err := s.q.CreateOTPCodeIfUnderGlobalCap(ctx, sqlc.CreateOTPCodeIfUnderGlobalCapParams{
		PhoneE164: phone,
		Purpose:   purpose,
		CodeHash:  s.hashCode(phone, purpose, code),
		ExpiresAt: time.Now().Add(otpTTL),
		GlobalCap: capGlobal,
	}); errors.Is(err, pgx.ErrNoRows) {
		// Cap global tercapai: TIDAK ada kode diterbitkan/dikirim.
		s.auditEvent(ctx, "auth.otp.global_cap", phone, map[string]any{"purpose": purpose})
		return ErrOTPGlobalCap
	} else if err != nil {
		return fmt.Errorf("simpan OTP: %w", err)
	}
	if err := s.q.UpsertOTPPhoneCounterSent(ctx, phone); err != nil {
		return fmt.Errorf("catat pengiriman OTP: %w", err)
	}
	if err := s.wa.SendOTP(ctx, phone, code); err != nil {
		return fmt.Errorf("kirim OTP via WA: %w", err)
	}
	s.auditEvent(ctx, "auth.otp.requested", phone, map[string]any{"purpose": purpose})
	return nil
}

// VerifyCode memeriksa kode. Sukses -> kode dikonsumsi & penghitung gagal direset.
func (s *OTPService) VerifyCode(ctx context.Context, phone, purpose, code string) error {
	ctr, err := s.q.GetOTPPhoneCounter(ctx, phone)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("baca penghitung OTP: %w", err)
	}
	if err == nil && ctr.LockedUntil != nil && ctr.LockedUntil.After(time.Now()) {
		return ErrOTPLocked
	}

	row, err := s.q.GetLatestOTPCode(ctx, sqlc.GetLatestOTPCodeParams{PhoneE164: phone, Purpose: purpose})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOTPNotPending
	}
	if err != nil {
		return fmt.Errorf("baca OTP: %w", err)
	}

	ok := subtle.ConstantTimeCompare([]byte(row.CodeHash), []byte(s.hashCode(phone, purpose, code))) == 1
	if !ok || row.Attempts >= otpMaxPerCode {
		if err := s.q.IncrementOTPCodeAttempts(ctx, row.ID); err != nil {
			return fmt.Errorf("catat percobaan OTP: %w", err)
		}
		updated, err := s.q.IncrementOTPPhoneFailures(ctx, phone)
		if err != nil {
			return fmt.Errorf("catat kegagalan OTP: %w", err)
		}
		s.auditEvent(ctx, "auth.otp.verify.failed", phone, map[string]any{"purpose": purpose})
		if d := lockDuration(updated.FailedTotal); d > 0 {
			until := time.Now().Add(d)
			if err := s.q.LockOTPPhone(ctx, sqlc.LockOTPPhoneParams{PhoneE164: phone, LockedUntil: &until}); err != nil {
				return fmt.Errorf("kunci nomor OTP: %w", err)
			}
			return ErrOTPLocked
		}
		return ErrOTPInvalid
	}

	if err := s.q.ConsumeOTPCode(ctx, row.ID); err != nil {
		return fmt.Errorf("konsumsi OTP: %w", err)
	}
	if err := s.q.ResetOTPPhoneFailures(ctx, phone); err != nil {
		return fmt.Errorf("reset penghitung OTP: %w", err)
	}
	s.auditEvent(ctx, "auth.otp.verified", phone, map[string]any{"purpose": purpose})
	return nil
}
