// Endpoint auth fondasi (huma v2). DTO tulis per-endpoint dan TERPISAH dari
// model baca — tidak ada field istimewa (role/status/kuota) yang bisa terikat
// dari body (anti mass-assignment, Rizky security-review-v2 §1.1).
//
// Tindak lanjut QA fondasi (Nadia):
//
//	QA-02: verifikasi email via token, reset password (mencabut SEMUA sesi),
//	       rate-limit login PER AKUN (login_counters, melengkapi per-IP),
//	       cek kebijakan password offline (password_policy.go).
//	QA-03: semua kejadian auth ditulis ke audit log berantai hash.
//	QA-08: kebijakan sesi bersamaan — maks 5 sesi aktif per user; sesi
//	       terlama dicabut saat sesi baru diterbitkan melebihi batas.
//	OBS-02 (Nadia): penegakan batas sesi FAIL-CLOSED — bila penegakan gagal,
//	       penerbitan sesi GAGAL (bukan sesi tanpa penegakan); retry singkat 3x.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	mailpkg "github.com/fallahibagaskara/saas-undangan/services/api/internal/mail"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

var phoneRe = regexp.MustCompile(`^\+[0-9]{9,15}$`)

// MaxSessionsPerUser adalah batas sesi aktif bersamaan per user (QA-08).
const MaxSessionsPerUser = 5

type Handlers struct {
	Q      *sqlc.Queries
	Pool   *pgxpool.Pool // wajib: issueSession butuh transaksi (OBS-02)
	OTP    *OTPService
	Cfg    config.Config
	Logger *slog.Logger
	Audit  *audit.Writer  // boleh nil di test unit murni; handler menoleransi
	Mail   mailpkg.Mailer // pengirim email verifikasi/reset
	// Turnstile adalah gerbang anti-bot backlog B-2 untuk OTP request
	// & register. Nil = nonaktif (hanya mungkin di development/test
	// tanpa kunci — config.Load menolak production tanpa kunci, dan
	// httpapi.New merakit verifier dari config bila aktif).
	Turnstile *turnstile.Verifier
}

// Action Turnstile per konteks endpoint (diperiksa terhadap respons
// siteverify; widget dashboard wajib memakai action yang sama).
const (
	TurnstileActionOTPRequest = "otp_request"
	TurnstileActionRegister   = "register"
)

// verifyTurnstile menegakkan gerbang B-2 bila aktif. Keputusan desain:
// SELALU pada setiap OTP request (bukan hanya "OTP pertama dari
// perangkat/IP baru") — lebih kuat dan menghindari pelacakan perangkat
// baru yang rapuh/mudah dipalsukan; dicatat di docs/backlog.md.
// Fail-closed: token hilang/ditolak = 403, siteverify bermasalah =
// 503; pada kedua kasus tindakan berbiaya TIDAK dilanjutkan.
func (h *Handlers) verifyTurnstile(ctx context.Context, token, action string) error {
	if h.Turnstile == nil {
		return nil
	}
	err := h.Turnstile.Verify(ctx, token, action, MetaFrom(ctx).IP)
	if err == nil {
		return nil
	}
	if h.Logger != nil {
		// Error verifier hanya memuat kode Cloudflare/klasifikasi —
		// tidak pernah secret atau token.
		h.Logger.WarnContext(ctx, "verifikasi Turnstile gagal",
			slog.String("action", action), slog.Any("error", err))
	}
	if errors.Is(err, turnstile.ErrRejected) {
		return huma.Error403Forbidden("verifikasi keamanan gagal — selesaikan pemeriksaan keamanan lalu coba lagi")
	}
	return huma.Error503ServiceUnavailable("verifikasi keamanan sedang tidak tersedia — coba lagi sebentar")
}

// dummyHash dipakai untuk menyamakan waktu respons login saat email tidak
// ditemukan (mengurangi enumerasi via timing).
var dummyHash, _ = HashPassword("dummy-password-untuk-timing")

type userDTO struct {
	ID          uuid.UUID `json:"id"`
	Email       *string   `json:"email,omitempty"`
	Phone       *string   `json:"phone,omitempty"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	// Status 2FA (backlog B-1): hanya relevan untuk admin/support.
	// TOTPEnabled: TOTP sudah aktif di akun ini.
	// TOTPRequired: sesi ini belum menyelesaikan 2FA (login password lolos,
	// tapi route admin ditolak sampai /totp/verify berhasil).
	// TOTPSetupRequired: admin/support yang belum mengaktifkan TOTP sama sekali.
	TOTPEnabled       bool `json:"totp_enabled,omitempty"`
	TOTPVerified      bool `json:"totp_verified,omitempty"`
	TOTPRequired      bool `json:"totp_required,omitempty"`
	TOTPSetupRequired bool `json:"totp_setup_required,omitempty"`
}

func toUserDTO(u sqlc.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, Phone: u.PhoneE164, DisplayName: u.DisplayName, Role: u.Role}
}

type sessionOutput struct {
	SetCookie string  `header:"Set-Cookie"`
	Body      userDTO `json:"user"`
}

// sessionTTLFor mengembalikan TTL sesi menurut peran (backlog B-1): sesi
// admin/support jauh lebih pendek (default 8 jam, env ADMIN_SESSION_TTL)
// daripada sesi customer (default 30 hari).
func (h *Handlers) sessionTTLFor(role string) time.Duration {
	if role == "admin" || role == "support" {
		if h.Cfg.AdminSessionTTL > 0 {
			return h.Cfg.AdminSessionTTL
		}
		return 8 * time.Hour
	}
	return h.Cfg.SessionTTL
}

// totpEnabled melaporkan apakah TOTP sudah aktif di akun ini (secret ada DAN
// sudah diverifikasi lewat /totp/verify-setup).
func totpEnabled(u sqlc.User) bool {
	return u.TotpSecret != nil && *u.TotpSecret != "" && u.TotpVerifiedAt != nil
}

// totpFlags mengisi field status 2FA pada DTO user untuk respons login/OTP:
// sesi password-only admin/support yang TOTP-nya aktif harus menyelesaikan
// langkah kedua sebelum memakai route admin.
func totpFlags(u sqlc.User) (required, setupRequired bool) {
	if u.Role != "admin" && u.Role != "support" {
		return false, false
	}
	if totpEnabled(u) {
		return true, false
	}
	return false, true
}

// issueSession menerbitkan sesi baru dengan penegakan batas FAIL-CLOSED
// (OBS-02, Nadia): pembuatan sesi + pencabutan sesi berlebih berjalan dalam
// SATU transaksi; bila penegakan gagal, TIDAK ADA sesi yang diterbitkan —
// pemanggil (register/login/OTP) mengembalikan 500, bukan sesi tanpa
// penegakan batas. Retry singkat maks 3x untuk galat transien (koneksi,
// deadlock, serialisasi); tiap percobaan memakai token baru agar retry bersih.
func (h *Handlers) issueSession(ctx context.Context, userID uuid.UUID) (string, error) {
	return h.issueSessionWithTTL(ctx, userID, h.Cfg.SessionTTL)
}

// issueSessionWithTTL sama dengan issueSession tetapi dengan TTL eksplisit
// (sesi admin/support lebih pendek — lihat sessionTTLFor).
func (h *Handlers) issueSessionWithTTL(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error) {
	if h.Pool == nil {
		return "", fmt.Errorf("pool database sesi tidak dikonfigurasi")
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(50*attempt) * time.Millisecond):
			}
		}
		raw, hash, err := GenerateSessionToken()
		if err != nil {
			return "", err
		}
		cookie, err := h.issueSessionOnce(ctx, userID, raw, hash, ttl)
		if err == nil {
			return cookie, nil
		}
		lastErr = err
		if h.Logger != nil {
			h.Logger.WarnContext(ctx, "penerbitan sesi gagal, retry",
				slog.Int("percobaan", attempt+1), slog.Any("error", err))
		}
	}
	if h.Logger != nil {
		h.Logger.ErrorContext(ctx, "penerbitan sesi GAGAL setelah 3 percobaan — login ditolak (fail-closed, OBS-02)",
			slog.Any("error", lastErr))
	}
	return "", fmt.Errorf("gagal menerbitkan sesi: %w", lastErr)
}

// issueSessionOnce: satu percobaan penerbitan sesi dalam satu transaksi.
func (h *Handlers) issueSessionOnce(ctx context.Context, userID uuid.UUID, raw, hash string, ttl time.Duration) (string, error) {
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := h.Q.WithTx(tx)
	meta := MetaFrom(ctx)
	var ip *netip.Addr
	if addr, err := netip.ParseAddr(meta.IP); err == nil {
		ip = &addr
	}
	if _, err := q.CreateSession(ctx, sqlc.CreateSessionParams{
		UserID:    userID,
		TokenHash: hash,
		Ip:        ip,
		UserAgent: meta.UserAgent,
		ExpiresAt: time.Now().Add(ttl),
	}); err != nil {
		return "", err
	}
	// QA-08: tegakkan batas sesi bersamaan DALAM transaksi yang sama — sesi
	// baru adalah yang terbaru sehingga tidak pernah ikut tercabut.
	if err := q.RevokeExcessSessions(ctx, sqlc.RevokeExcessSessionsParams{
		UserID: userID, Keep: MaxSessionsPerUser,
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return NewSessionCookie(h.Cfg.SessionCookieName, raw, ttl, h.Cfg.SessionCookieSecure()).String(), nil
}

// audit mencatat event auth (QA-03). Metadata tidak pernah memuat rahasia.
func (h *Handlers) audit(ctx context.Context, actor *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if h.Audit == nil {
		return
	}
	m := MetaFrom(ctx)
	h.Audit.Log(ctx, audit.Event{
		ActorUserID: actor, Action: action, TargetType: targetType,
		TargetID: targetID, IP: m.IP, Metadata: meta,
	})
}

// ---------- DTO ----------

type registerInput struct {
	Body struct {
		Email       string `json:"email" format:"email" maxLength:"254"`
		Password    string `json:"password" minLength:"10" maxLength:"128"`
		DisplayName string `json:"display_name" maxLength:"100"`
		// Token Turnstile sekali pakai (backlog B-2). Opsional di
		// skema agar development tanpa kunci tetap jalan; wajib lolos
		// verifikasi server bila Turnstile aktif (production selalu).
		TurnstileToken string `json:"turnstile_token,omitempty" maxLength:"2048"`
	}
}

type loginInput struct {
	Body struct {
		Email    string `json:"email" format:"email" maxLength:"254"`
		Password string `json:"password" minLength:"1" maxLength:"128"`
	}
}

type otpRequestInput struct {
	Body struct {
		Phone   string `json:"phone" pattern:"^\\+[0-9]{9,15}$"`
		Purpose string `json:"purpose" enum:"login,register"`
		// Token Turnstile sekali pakai (backlog B-2) — lihat registerInput.
		TurnstileToken string `json:"turnstile_token,omitempty" maxLength:"2048"`
	}
}

type otpVerifyInput struct {
	Body struct {
		Phone   string `json:"phone" pattern:"^\\+[0-9]{9,15}$"`
		Purpose string `json:"purpose" enum:"login,register"`
		Code    string `json:"code" pattern:"^[0-9]{6}$"`
	}
}

type emailOnlyInput struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254"`
	}
}

type tokenOnlyInput struct {
	Body struct {
		Token string `json:"token" minLength:"20" maxLength:"200"`
	}
}

type resetConfirmInput struct {
	Body struct {
		Token       string `json:"token" minLength:"20" maxLength:"200"`
		NewPassword string `json:"new_password" minLength:"10" maxLength:"128"`
	}
}

type changePasswordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password" minLength:"1" maxLength:"128"`
		NewPassword     string `json:"new_password" minLength:"10" maxLength:"128"`
	}
}

type emptyOutput struct {
	SetCookie string `header:"Set-Cookie"`
	Body      struct {
		OK bool `json:"ok"`
	}
}

type okOutput struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

type meOutput struct {
	Body userDTO `json:"user"`
}

func respondOK() *okOutput {
	out := &okOutput{}
	out.Body.OK = true
	return out
}

// ---------- registrasi endpoint ----------

func (h *Handlers) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "auth-register", Method: "POST", Path: "/v1/auth/register",
		Summary: "Daftar dengan email + password", Tags: []string{"auth"},
	}, h.register)

	huma.Register(api, huma.Operation{
		OperationID: "auth-login", Method: "POST", Path: "/v1/auth/login",
		Summary: "Login email + password", Tags: []string{"auth"},
	}, h.login)

	huma.Register(api, huma.Operation{
		OperationID: "auth-logout", Method: "POST", Path: "/v1/auth/logout",
		Summary: "Logout (cabut sesi ini)", Tags: []string{"auth"},
	}, h.logout)

	huma.Register(api, huma.Operation{
		OperationID: "auth-me", Method: "GET", Path: "/v1/me",
		Summary: "Profil user dari sesi aktif", Tags: []string{"auth"},
	}, h.me)

	huma.Register(api, huma.Operation{
		OperationID: "auth-otp-request", Method: "POST", Path: "/v1/auth/otp/request",
		Summary: "Minta kode OTP WhatsApp", Tags: []string{"auth"},
	}, h.otpRequest)

	huma.Register(api, huma.Operation{
		OperationID: "auth-otp-verify", Method: "POST", Path: "/v1/auth/otp/verify",
		Summary: "Verifikasi OTP (login/daftar via nomor WA)", Tags: []string{"auth"},
	}, h.otpVerify)

	huma.Register(api, huma.Operation{
		OperationID: "auth-email-verify", Method: "POST", Path: "/v1/auth/email/verify",
		Summary: "Verifikasi email via token dari link email", Tags: []string{"auth"},
	}, h.emailVerify)

	huma.Register(api, huma.Operation{
		OperationID: "auth-email-resend", Method: "POST", Path: "/v1/auth/email/resend",
		Summary: "Kirim ulang email verifikasi (respons selalu generik)", Tags: []string{"auth"},
	}, h.emailResend)

	huma.Register(api, huma.Operation{
		OperationID: "auth-password-reset-request", Method: "POST", Path: "/v1/auth/password/reset/request",
		Summary: "Minta reset password via email (respons selalu generik)", Tags: []string{"auth"},
	}, h.passwordResetRequest)

	huma.Register(api, huma.Operation{
		OperationID: "auth-password-reset-confirm", Method: "POST", Path: "/v1/auth/password/reset/confirm",
		Summary: "Tetapkan password baru via token reset (semua sesi dicabut)", Tags: []string{"auth"},
	}, h.passwordResetConfirm)

	huma.Register(api, huma.Operation{
		OperationID: "auth-password-change", Method: "POST", Path: "/v1/auth/password/change",
		Summary: "Ganti password (wajib login; sesi lain dicabut)", Tags: []string{"auth"},
	}, h.passwordChange)

	// 2FA TOTP admin/support (backlog B-1). Setup & verify-setup hanya untuk
	// sesi admin/support; verify adalah langkah kedua login.
	huma.Register(api, huma.Operation{
		OperationID: "auth-totp-setup", Method: "POST", Path: "/v1/auth/totp/setup",
		Summary: "Mulai setup TOTP (admin/support) — kembalikan secret + otpauth_url sekali", Tags: []string{"auth"},
	}, h.totpSetup)
	huma.Register(api, huma.Operation{
		OperationID: "auth-totp-verify-setup", Method: "POST", Path: "/v1/auth/totp/verify-setup",
		Summary: "Aktivasi TOTP dengan kode dari authenticator — kembalikan kode pemulihan sekali", Tags: []string{"auth"},
	}, h.totpVerifySetup)
	huma.Register(api, huma.Operation{
		OperationID: "auth-totp-verify", Method: "POST", Path: "/v1/auth/totp/verify",
		Summary: "Verifikasi 2FA sesi ini (kode TOTP atau kode pemulihan)", Tags: []string{"auth"},
	}, h.totpVerify)
	huma.Register(api, huma.Operation{
		OperationID: "auth-totp-disable", Method: "POST", Path: "/v1/auth/totp/disable",
		Summary: "Nonaktifkan TOTP (re-auth password; sesi lain dicabut)", Tags: []string{"auth"},
	}, h.totpDisable)
	huma.Register(api, huma.Operation{
		OperationID: "auth-totp-status", Method: "GET", Path: "/v1/auth/totp/status",
		Summary: "Status TOTP akun & sesi ini", Tags: []string{"auth"},
	}, h.totpStatus)
}

// ---------- register / login / logout / me ----------

func (h *Handlers) register(ctx context.Context, in *registerInput) (*sessionOutput, error) {
	if _, err := mail.ParseAddress(in.Body.Email); err != nil {
		return nil, huma.Error400BadRequest("format email tidak valid")
	}
	if err := CheckPasswordPolicy(in.Body.Password, in.Body.Email, in.Body.DisplayName); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	// Gerbang B-2 sebelum menyentuh DB: akun tidak dibuat dan
	// keberadaan email (409) tidak bisa diprobe tanpa token sah.
	if err := h.verifyTurnstile(ctx, in.Body.TurnstileToken, TurnstileActionRegister); err != nil {
		return nil, err
	}
	if _, err := h.Q.GetUserByEmail(ctx, in.Body.Email); err == nil {
		return nil, huma.Error409Conflict("email sudah terdaftar")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	hash, err := HashPassword(in.Body.Password)
	if errors.Is(err, ErrPasswordTooShort) {
		return nil, huma.Error400BadRequest("password minimal 10 karakter")
	}
	if err != nil {
		return nil, err
	}
	user, err := h.Q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        &in.Body.Email,
		PasswordHash: &hash,
		DisplayName:  in.Body.DisplayName,
	})
	if err != nil {
		return nil, err
	}
	h.audit(ctx, &user.ID, "auth.register", "user", user.ID.String(), map[string]any{"method": "email"})
	h.sendVerificationEmail(ctx, user)
	cookie, err := h.issueSession(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return &sessionOutput{SetCookie: cookie, Body: toUserDTO(user)}, nil
}

// sendVerificationEmail menerbitkan token verifikasi & mengirimnya. Kegagalan
// kirim tidak menggagalkan alur pemanggil (user dapat meminta kirim ulang).
func (h *Handlers) sendVerificationEmail(ctx context.Context, user sqlc.User) {
	if h.Mail == nil || user.Email == nil || user.EmailVerifiedAt != nil {
		return
	}
	raw, err := IssueAccountToken(ctx, h.Q, user.ID, TokenPurposeEmailVerify, EmailVerifyTokenTTL)
	if err != nil {
		if h.Logger != nil {
			h.Logger.ErrorContext(ctx, "gagal menerbitkan token verifikasi email", slog.Any("error", err))
		}
		return
	}
	if err := h.Mail.SendEmailVerification(ctx, *user.Email, raw); err != nil && h.Logger != nil {
		h.Logger.ErrorContext(ctx, "gagal mengirim email verifikasi", slog.Any("error", err))
	}
}

// loginLockDuration: tangga kunci per akun, sama dengan tangga OTP
// (>=10 gagal -> 15 mnt, >=20 -> 1 jam, >=30 -> 24 jam).
func loginLockDuration(failedTotal int32) time.Duration {
	switch {
	case failedTotal >= 30:
		return 24 * time.Hour
	case failedTotal >= 20:
		return time.Hour
	case failedTotal >= 10:
		return 15 * time.Minute
	default:
		return 0
	}
}

func (h *Handlers) noteLoginFailure(ctx context.Context, emailKey string) {
	updated, err := h.Q.IncrementLoginFailures(ctx, emailKey)
	if err != nil {
		if h.Logger != nil {
			h.Logger.ErrorContext(ctx, "gagal mencatat kegagalan login", slog.Any("error", err))
		}
		return
	}
	if d := loginLockDuration(updated.FailedTotal); d > 0 {
		until := time.Now().Add(d)
		if err := h.Q.LockLoginAccount(ctx, sqlc.LockLoginAccountParams{
			EmailLower: emailKey, LockedUntil: &until,
		}); err != nil && h.Logger != nil {
			h.Logger.ErrorContext(ctx, "gagal mengunci akun login", slog.Any("error", err))
		}
	}
}

func (h *Handlers) login(ctx context.Context, in *loginInput) (*sessionOutput, error) {
	emailKey := strings.ToLower(strings.TrimSpace(in.Body.Email))

	// Rate-limit PER AKUN (QA-02): kunci berlaku per string email — termasuk
	// email yang tidak terdaftar — jadi respons kunci tidak membocorkan
	// keberadaan akun. Melengkapi rate-limit per IP di middleware.
	if ctr, err := h.Q.GetLoginCounter(ctx, emailKey); err == nil &&
		ctr.LockedUntil != nil && ctr.LockedUntil.After(time.Now()) {
		VerifyPassword(dummyHash, in.Body.Password) // samakan waktu respons
		h.audit(ctx, nil, "auth.login.failed", "email", emailKey, map[string]any{"reason": "account_locked"})
		return nil, huma.Error429TooManyRequests("terlalu banyak percobaan login, coba lagi nanti")
	}

	user, err := h.Q.GetUserByEmail(ctx, in.Body.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		VerifyPassword(dummyHash, in.Body.Password) // samakan timing
		h.noteLoginFailure(ctx, emailKey)
		h.audit(ctx, nil, "auth.login.failed", "email", emailKey, map[string]any{"reason": "bad_credentials"})
		return nil, huma.Error401Unauthorized("email atau password salah")
	}
	if err != nil {
		return nil, err
	}
	if user.PasswordHash == nil || !VerifyPassword(*user.PasswordHash, in.Body.Password) {
		h.noteLoginFailure(ctx, emailKey)
		h.audit(ctx, &user.ID, "auth.login.failed", "user", user.ID.String(), map[string]any{"reason": "bad_credentials"})
		return nil, huma.Error401Unauthorized("email atau password salah")
	}
	if user.Status != "active" {
		h.audit(ctx, &user.ID, "auth.login.failed", "user", user.ID.String(), map[string]any{"reason": "suspended"})
		return nil, huma.Error403Forbidden("akun dinonaktifkan")
	}
	if err := h.Q.ResetLoginFailures(ctx, emailKey); err != nil && h.Logger != nil {
		h.Logger.ErrorContext(ctx, "gagal mereset penghitung login", slog.Any("error", err))
	}
	// Sesi admin/support lebih pendek (B-1) dan belum menyelesaikan 2FA —
	// route admin menolak sesi ini sampai /totp/verify berhasil.
	cookie, err := h.issueSessionWithTTL(ctx, user.ID, h.sessionTTLFor(user.Role))
	if err != nil {
		return nil, err
	}
	h.audit(ctx, &user.ID, "auth.login.success", "user", user.ID.String(), map[string]any{"method": "email"})
	dto := toUserDTO(user)
	dto.TOTPEnabled = totpEnabled(user)
	dto.TOTPRequired, dto.TOTPSetupRequired = totpFlags(user)
	return &sessionOutput{SetCookie: cookie, Body: dto}, nil
}

func (h *Handlers) logout(ctx context.Context, _ *struct{}) (*emptyOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	if err := h.Q.RevokeSession(ctx, info.SessionID); err != nil {
		return nil, err
	}
	h.audit(ctx, &info.UserID, "auth.logout", "user", info.UserID.String(), nil)
	out := &emptyOutput{SetCookie: ExpiredSessionCookie(h.Cfg.SessionCookieName, h.Cfg.SessionCookieSecure()).String()}
	out.Body.OK = true
	return out, nil
}

func (h *Handlers) me(ctx context.Context, _ *struct{}) (*meOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.Q.GetUserByID(ctx, info.UserID)
	if err != nil {
		return nil, huma.Error401Unauthorized("sesi tidak berlaku")
	}
	dto := toUserDTO(user)
	dto.TOTPEnabled = totpEnabled(user)
	dto.TOTPVerified = info.TOTPVerified
	return &meOutput{Body: dto}, nil
}

// ---------- OTP ----------

func (h *Handlers) otpRequest(ctx context.Context, in *otpRequestInput) (*okOutput, error) {
	if !phoneRe.MatchString(in.Body.Phone) {
		return nil, huma.Error400BadRequest("format nomor harus E.164 (diawali +)")
	}
	// Gerbang B-2: tanpa token sah OTP TIDAK diterbitkan/dikirim.
	if err := h.verifyTurnstile(ctx, in.Body.TurnstileToken, TurnstileActionOTPRequest); err != nil {
		return nil, err
	}
	err := h.OTP.RequestCode(ctx, in.Body.Phone, in.Body.Purpose)
	switch {
	case errors.Is(err, ErrOTPLocked), errors.Is(err, ErrOTPCooldown), errors.Is(err, ErrOTPSendLimit), errors.Is(err, ErrOTPGlobalCap):
		return nil, huma.Error429TooManyRequests(err.Error())
	case err != nil:
		return nil, err
	}
	return respondOK(), nil
}

func (h *Handlers) otpVerify(ctx context.Context, in *otpVerifyInput) (*sessionOutput, error) {
	err := h.OTP.VerifyCode(ctx, in.Body.Phone, in.Body.Purpose, in.Body.Code)
	switch {
	case errors.Is(err, ErrOTPLocked):
		return nil, huma.Error429TooManyRequests(err.Error())
	case errors.Is(err, ErrOTPInvalid), errors.Is(err, ErrOTPNotPending):
		return nil, huma.Error401Unauthorized("kode OTP salah atau sudah kedaluwarsa")
	case err != nil:
		return nil, err
	}

	user, err := h.Q.GetUserByPhone(ctx, &in.Body.Phone)
	if errors.Is(err, pgx.ErrNoRows) {
		user, err = h.Q.CreateUser(ctx, sqlc.CreateUserParams{PhoneE164: &in.Body.Phone})
		if err != nil {
			return nil, err
		}
		h.audit(ctx, &user.ID, "auth.register", "user", user.ID.String(), map[string]any{"method": "otp"})
	} else if err != nil {
		return nil, err
	}
	if user.Status != "active" {
		return nil, huma.Error403Forbidden("akun dinonaktifkan")
	}
	if err := h.Q.MarkPhoneVerified(ctx, user.ID); err != nil {
		return nil, err
	}
	cookie, err := h.issueSessionWithTTL(ctx, user.ID, h.sessionTTLFor(user.Role))
	if err != nil {
		return nil, err
	}
	h.audit(ctx, &user.ID, "auth.login.success", "user", user.ID.String(), map[string]any{"method": "otp"})
	dto := toUserDTO(user)
	dto.TOTPEnabled = totpEnabled(user)
	dto.TOTPRequired, dto.TOTPSetupRequired = totpFlags(user)
	return &sessionOutput{SetCookie: cookie, Body: dto}, nil
}

// ---------- verifikasi email (QA-02) ----------

func (h *Handlers) emailVerify(ctx context.Context, in *tokenOnlyInput) (*okOutput, error) {
	userID, err := ConsumeAccountToken(ctx, h.Q, in.Body.Token, TokenPurposeEmailVerify)
	if err != nil {
		return nil, huma.Error400BadRequest("token tidak valid atau sudah kedaluwarsa")
	}
	if err := h.Q.MarkEmailVerified(ctx, userID); err != nil {
		return nil, err
	}
	h.audit(ctx, &userID, "auth.email.verified", "user", userID.String(), nil)
	return respondOK(), nil
}

func (h *Handlers) emailResend(ctx context.Context, in *emailOnlyInput) (*okOutput, error) {
	// Respons selalu generik & identik (anti enumerasi): pekerjaan nyata
	// hanya terjadi diam-diam bila email terdaftar & belum terverifikasi.
	if user, err := h.Q.GetUserByEmail(ctx, in.Body.Email); err == nil && user.EmailVerifiedAt == nil {
		h.sendVerificationEmail(ctx, user)
		h.audit(ctx, &user.ID, "auth.email.verification_sent", "user", user.ID.String(), nil)
	}
	return respondOK(), nil
}

// ---------- reset & ganti password (QA-02) ----------

func (h *Handlers) passwordResetRequest(ctx context.Context, in *emailOnlyInput) (*okOutput, error) {
	// Respons selalu generik & identik (anti enumerasi). OTP TIDAK dipakai
	// sebagai faktor pemulihan (PRD §5.2) — pemulihan hanya via email.
	user, err := h.Q.GetUserByEmail(ctx, in.Body.Email)
	if err == nil && user.PasswordHash != nil && user.Email != nil && h.Mail != nil {
		raw, ierr := IssueAccountToken(ctx, h.Q, user.ID, TokenPurposePasswordReset, PasswordResetTokenTTL)
		if ierr != nil {
			if h.Logger != nil {
				h.Logger.ErrorContext(ctx, "gagal menerbitkan token reset", slog.Any("error", ierr))
			}
		} else if merr := h.Mail.SendPasswordReset(ctx, *user.Email, raw); merr != nil {
			if h.Logger != nil {
				h.Logger.ErrorContext(ctx, "gagal mengirim email reset", slog.Any("error", merr))
			}
		} else {
			h.audit(ctx, &user.ID, "auth.password.reset.requested", "user", user.ID.String(), nil)
		}
	}
	return respondOK(), nil
}

func (h *Handlers) passwordResetConfirm(ctx context.Context, in *resetConfirmInput) (*okOutput, error) {
	row, err := ValidateAccountToken(ctx, h.Q, in.Body.Token, TokenPurposePasswordReset)
	if err != nil {
		return nil, huma.Error400BadRequest("token tidak valid atau sudah kedaluwarsa")
	}
	user, err := h.Q.GetUserByID(ctx, row.UserID)
	if err != nil {
		return nil, huma.Error400BadRequest("token tidak valid atau sudah kedaluwarsa")
	}
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	if err := CheckPasswordPolicy(in.Body.NewPassword, email, user.DisplayName); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	hash, err := HashPassword(in.Body.NewPassword)
	if errors.Is(err, ErrPasswordTooShort) {
		return nil, huma.Error400BadRequest("password minimal 10 karakter")
	}
	if err != nil {
		return nil, err
	}
	// Konsumsi token SEBELUM mengubah password: bila konsumsi kalah balapan
	// (token dipakai bersamaan), password tidak berubah.
	if err := ConsumeAccountTokenByID(ctx, h.Q, row.ID); err != nil {
		return nil, huma.Error400BadRequest("token tidak valid atau sudah kedaluwarsa")
	}
	if err := h.Q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID: user.ID, PasswordHash: &hash,
	}); err != nil {
		return nil, err
	}
	// PRD §5.2: reset password menginvalidasi SEMUA sesi.
	if err := h.Q.RevokeAllUserSessions(ctx, user.ID); err != nil {
		return nil, err
	}
	if err := h.Q.ResetLoginFailures(ctx, strings.ToLower(strings.TrimSpace(email))); err != nil && h.Logger != nil {
		h.Logger.ErrorContext(ctx, "gagal mereset penghitung login pasca-reset", slog.Any("error", err))
	}
	h.audit(ctx, &user.ID, "auth.password.reset.completed", "user", user.ID.String(), nil)
	return respondOK(), nil
}

func (h *Handlers) passwordChange(ctx context.Context, in *changePasswordInput) (*okOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.Q.GetUserByID(ctx, info.UserID)
	if err != nil {
		return nil, huma.Error401Unauthorized("sesi tidak berlaku")
	}
	if user.PasswordHash == nil {
		return nil, huma.Error400BadRequest("akun ini tidak memakai password (login via OTP)")
	}
	if !VerifyPassword(*user.PasswordHash, in.Body.CurrentPassword) {
		h.audit(ctx, &user.ID, "auth.password.change.failed", "user", user.ID.String(), map[string]any{"reason": "bad_current_password"})
		return nil, huma.Error401Unauthorized("password saat ini salah")
	}
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	if err := CheckPasswordPolicy(in.Body.NewPassword, email, user.DisplayName); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	hash, err := HashPassword(in.Body.NewPassword)
	if errors.Is(err, ErrPasswordTooShort) {
		return nil, huma.Error400BadRequest("password minimal 10 karakter")
	}
	if err != nil {
		return nil, err
	}
	if err := h.Q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID: user.ID, PasswordHash: &hash,
	}); err != nil {
		return nil, err
	}
	// Sesi lain dicabut; sesi yang sedang dipakai tetap hidup.
	if err := h.Q.RevokeOtherUserSessions(ctx, sqlc.RevokeOtherUserSessionsParams{
		UserID: user.ID, ID: info.SessionID,
	}); err != nil {
		return nil, err
	}
	h.audit(ctx, &user.ID, "auth.password.changed", "user", user.ID.String(), nil)
	return respondOK(), nil
}
