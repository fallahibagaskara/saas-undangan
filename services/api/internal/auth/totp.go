// Endpoint 2FA TOTP untuk peran admin/support (backlog B-1, PRD-v2 §5.2 &
// Lampiran A syarat v1 #6).
//
// Alur:
//  1. Login password admin/support -> sesi password-only (twofa_at NULL).
//     Route admin menolak sesi ini sampai langkah 2FA selesai.
//  2. POST /totp/setup (sekali, sebelum aktif) -> secret terenkripsi
//     disimpan, otpauth_url dikembalikan untuk dipindai.
//  3. POST /totp/verify-setup {code} -> TOTP aktif + 10 kode pemulihan
//     (tampil SEKALI) + sesi ini langsung terverifikasi 2FA.
//  4. Login berikutnya -> POST /totp/verify {code TOTP | kode pemulihan}
//     -> sesi terverifikasi 2FA (twofa_at terisi).
//  5. POST /totp/disable {password} -> re-auth password, TOTP dimatikan,
//     kode pemulihan hangus, sesi lain dicabut.
//
// Kegagalan verifikasi memakai penghitung login per akun yang sama dengan
// login password (kunci kumulatif, lockout progresif) agar TOTP tidak bisa
// di-brute-force tanpa batas.
package auth

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/totp"
)

// totpKey mengembalikan kunci enkripsi secret TOTP dari config. Tanpa kunci
// (hanya mungkin bila config dirakit manual tanpa Load) semua endpoint TOTP
// gagal fail-closed 503 — tidak ada jalur tanpa enkripsi.
func (h *Handlers) totpKey() ([]byte, error) {
	return h.Cfg.AdminTOTPKeyBytes()
}

// requirePrivilegedSession memeriksa sesi + peran admin/support. Mengembalikan
// user dan error huma yang siap dikembalikan (401 tanpa sesi, 403 bukan admin).
func (h *Handlers) requirePrivilegedSession(ctx context.Context) (sqlc.User, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return sqlc.User{}, huma.Error401Unauthorized("belum login")
	}
	if info.Role != "admin" && info.Role != "support" {
		return sqlc.User{}, huma.Error403Forbidden("hanya admin/support")
	}
	user, err := h.Q.GetUserByID(ctx, info.UserID)
	if err != nil {
		return sqlc.User{}, huma.Error401Unauthorized("sesi tidak berlaku")
	}
	return user, nil
}

// totpCounterKey adalah kunci penghitung kegagalan untuk user ini (email
// ternormalisasi bila ada, jika tidak id user — akun admin selalu email).
func totpCounterKey(u sqlc.User) string {
	if u.Email != nil && *u.Email != "" {
		return strings.ToLower(strings.TrimSpace(*u.Email))
	}
	return "totp:" + u.ID.String()
}

// totpLocked melaporkan apakah akun ini sedang terkunci karena kegagalan
// beruntun (login password atau verifikasi TOTP).
func (h *Handlers) totpLocked(ctx context.Context, key string) bool {
	ctr, err := h.Q.GetLoginCounter(ctx, key)
	if err != nil {
		return false
	}
	return ctr.LockedUntil != nil && ctr.LockedUntil.After(time.Now())
}

type totpSetupOutput struct {
	Body struct {
		Secret     string `json:"secret"`
		OTPAuthURL string `json:"otpauth_url"`
		Issuer     string `json:"issuer"`
		Account    string `json:"account"`
	}
}

type totpCodeInput struct {
	Body struct {
		Code string `json:"code" minLength:"6" maxLength:"9"`
	}
}

type totpVerifySetupOutput struct {
	Body struct {
		OK             bool     `json:"ok"`
		RecoveryCodes  []string `json:"recovery_codes"`
		RecoveryNotice string   `json:"recovery_notice"`
	}
}

type totpDisableInput struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"128"`
	}
}

type totpStatusOutput struct {
	Body struct {
		Enabled           bool `json:"enabled"`
		VerifiedSession   bool `json:"verified_this_session"`
		RecoveryCodesLeft int  `json:"recovery_codes_left"`
	}
}

// totpVerifyOutput tidak memakai sessionOutput — verify tidak menerbitkan
// cookie baru (sesi sudah ada), jadi tidak ada header Set-Cookie yang dikirim.
type totpVerifyOutput struct {
	Body userDTO
}

// ---------- setup ----------

func (h *Handlers) totpSetup(ctx context.Context, _ *struct{}) (*totpSetupOutput, error) {
	user, err := h.requirePrivilegedSession(ctx)
	if err != nil {
		return nil, err
	}
	if totpEnabled(user) {
		return nil, huma.Error409Conflict("TOTP sudah aktif — nonaktifkan dulu untuk setup ulang")
	}
	key, err := h.totpKey()
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("2FA tidak dikonfigurasi di server")
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		return nil, err
	}
	enc, err := totp.EncryptSecret(key, secret)
	if err != nil {
		return nil, err
	}
	// Secret disimpan TERENKRIPSI dengan totp_verified_at NULL (belum aktif)
	// — setup yang tidak diselesaikan tidak mengaktifkan 2FA.
	if err := h.Q.UpdateUserTOTP(ctx, sqlc.UpdateUserTOTPParams{
		ID: user.ID, TotpSecret: &enc, TotpVerifiedAt: nil,
	}); err != nil {
		return nil, err
	}
	// Kode pemulihan lama (bila ada dari setup sebelumnya) hangus.
	_ = h.Q.DeleteUserRecoveryCodes(ctx, user.ID)
	account := ""
	if user.Email != nil {
		account = *user.Email
	}
	h.audit(ctx, &user.ID, "auth.totp.setup_started", "user", user.ID.String(), nil)
	out := &totpSetupOutput{}
	out.Body.Secret = secret
	out.Body.OTPAuthURL = totp.OTPAuthURL(secret, account)
	out.Body.Issuer = totp.Issuer
	out.Body.Account = account
	return out, nil
}

// ---------- verify-setup (aktivasi) ----------

func (h *Handlers) totpVerifySetup(ctx context.Context, in *totpCodeInput) (*totpVerifySetupOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.requirePrivilegedSession(ctx)
	if err != nil {
		return nil, err
	}
	if totpEnabled(user) {
		return nil, huma.Error409Conflict("TOTP sudah aktif")
	}
	if user.TotpSecret == nil || *user.TotpSecret == "" {
		return nil, huma.Error409Conflict("belum ada setup TOTP — panggil /totp/setup dulu")
	}
	key, err := h.totpKey()
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("2FA tidak dikonfigurasi di server")
	}
	secret, err := totp.DecryptSecret(key, *user.TotpSecret)
	if err != nil {
		// Secret tidak dapat didekripsi (kunci berubah/rusak) — fail-closed:
		// jangan aktifkan apa-apa; admin harus setup ulang dengan kunci benar.
		h.audit(ctx, &user.ID, "auth.totp.verify_failed", "user", user.ID.String(), map[string]any{"reason": "decrypt_failed"})
		return nil, huma.Error500InternalServerError("secret TOTP tidak dapat dibaca — ulangi setup")
	}
	counterKey := totpCounterKey(user)
	if h.totpLocked(ctx, counterKey) {
		return nil, huma.Error429TooManyRequests("terlalu banyak percobaan, coba lagi nanti")
	}
	if !totp.Verify(in.Body.Code, secret, time.Now()) {
		h.noteLoginFailure(ctx, counterKey)
		h.audit(ctx, &user.ID, "auth.totp.verify_failed", "user", user.ID.String(), map[string]any{"reason": "bad_code", "step": "setup"})
		return nil, huma.Error401Unauthorized("kode TOTP salah")
	}
	now := time.Now()
	if err := h.Q.UpdateUserTOTP(ctx, sqlc.UpdateUserTOTPParams{
		ID: user.ID, TotpSecret: user.TotpSecret, TotpVerifiedAt: &now,
	}); err != nil {
		return nil, err
	}
	codes, hashes, err := totp.GenerateRecoveryCodes(totp.RecoveryCodeCount)
	if err != nil {
		return nil, err
	}
	for _, hash := range hashes {
		if _, err := h.Q.InsertRecoveryCode(ctx, sqlc.InsertRecoveryCodeParams{
			UserID: user.ID, CodeHash: hash,
		}); err != nil {
			return nil, err
		}
	}
	if err := h.Q.ResetLoginFailures(ctx, counterKey); err != nil && h.Logger != nil {
		h.Logger.ErrorContext(ctx, "gagal mereset penghitung TOTP", slog.Any("error", err))
	}
	if n, err := h.Q.MarkSessionTwoFA(ctx, info.SessionID); err != nil || n != 1 {
		return nil, huma.Error500InternalServerError("gagal menandai sesi 2FA")
	}
	h.audit(ctx, &user.ID, "auth.totp.enabled", "user", user.ID.String(), map[string]any{"recovery_codes": totp.RecoveryCodeCount})
	out := &totpVerifySetupOutput{}
	out.Body.OK = true
	out.Body.RecoveryCodes = codes
	out.Body.RecoveryNotice = "Simpan kode pemulihan ini di tempat aman — masing-masing hanya bisa dipakai sekali dan tidak akan ditampilkan lagi."
	return out, nil
}

// ---------- verify (langkah kedua login) ----------

func (h *Handlers) totpVerify(ctx context.Context, in *totpCodeInput) (*totpVerifyOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.requirePrivilegedSession(ctx)
	if err != nil {
		return nil, err
	}
	if !totpEnabled(user) {
		return nil, huma.Error409Conflict("TOTP belum aktif — selesaikan setup dulu")
	}
	if info.TOTPVerified {
		dto := toUserDTO(user)
		dto.TOTPEnabled = true
		dto.TOTPVerified = true
		return &totpVerifyOutput{Body: dto}, nil
	}
	counterKey := totpCounterKey(user)
	if h.totpLocked(ctx, counterKey) {
		return nil, huma.Error429TooManyRequests("terlalu banyak percobaan, coba lagi nanti")
	}
	code := strings.TrimSpace(in.Body.Code)
	verified := false
	usedRecovery := false
	if len(code) == 6 {
		key, err := h.totpKey()
		if err != nil {
			return nil, huma.Error503ServiceUnavailable("2FA tidak dikonfigurasi di server")
		}
		secret, err := totp.DecryptSecret(key, *user.TotpSecret)
		if err != nil {
			h.audit(ctx, &user.ID, "auth.totp.verify_failed", "user", user.ID.String(), map[string]any{"reason": "decrypt_failed"})
			return nil, huma.Error500InternalServerError("secret TOTP tidak dapat dibaca — ulangi setup")
		}
		verified = totp.Verify(code, secret, time.Now())
	} else {
		// Bukan 6 digit -> coba sebagai kode pemulihan (sekali pakai).
		hash := totp.HashRecoveryCode(code)
		rc, err := h.Q.GetRecoveryCodeByHash(ctx, hash)
		if err == nil && rc.UserID == user.ID {
			if n, err := h.Q.UseRecoveryCode(ctx, rc.ID); err == nil && n == 1 {
				verified = true
				usedRecovery = true
			}
		}
	}
	if !verified {
		h.noteLoginFailure(ctx, counterKey)
		h.audit(ctx, &user.ID, "auth.totp.verify_failed", "user", user.ID.String(), map[string]any{"reason": "bad_code"})
		return nil, huma.Error401Unauthorized("kode TOTP atau kode pemulihan salah")
	}
	if err := h.Q.ResetLoginFailures(ctx, counterKey); err != nil && h.Logger != nil {
		h.Logger.ErrorContext(ctx, "gagal mereset penghitung TOTP", slog.Any("error", err))
	}
	if n, err := h.Q.MarkSessionTwoFA(ctx, info.SessionID); err != nil || n != 1 {
		return nil, huma.Error500InternalServerError("gagal menandai sesi 2FA")
	}
	action := "auth.totp.verified"
	if usedRecovery {
		action = "auth.totp.recovery_used"
	}
	h.audit(ctx, &user.ID, action, "user", user.ID.String(), nil)
	dto := toUserDTO(user)
	dto.TOTPEnabled = true
	dto.TOTPVerified = true
	return &totpVerifyOutput{Body: dto}, nil
}

// ---------- disable (dengan re-auth password) ----------

func (h *Handlers) totpDisable(ctx context.Context, in *totpDisableInput) (*okOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.requirePrivilegedSession(ctx)
	if err != nil {
		return nil, err
	}
	if !totpEnabled(user) {
		return nil, huma.Error409Conflict("TOTP belum aktif")
	}
	// Re-auth: password wajib benar (pola ganti password — Rizky §2).
	if user.PasswordHash == nil || !VerifyPassword(*user.PasswordHash, in.Body.Password) {
		h.audit(ctx, &user.ID, "auth.totp.disable_failed", "user", user.ID.String(), map[string]any{"reason": "bad_password"})
		return nil, huma.Error401Unauthorized("password salah")
	}
	empty := ""
	if err := h.Q.UpdateUserTOTP(ctx, sqlc.UpdateUserTOTPParams{
		ID: user.ID, TotpSecret: &empty, TotpVerifiedAt: nil,
	}); err != nil {
		return nil, err
	}
	_ = h.Q.DeleteUserRecoveryCodes(ctx, user.ID)
	// Sesi ini sendiri kehilangan penanda 2FA — tanpa ini, sesi yang
	// terverifikasi di bawah TOTP lama akan tetap lolos gate admin padahal
	// TOTP sudah dimatikan.
	_ = h.Q.ClearSessionTwoFA(ctx, info.SessionID)
	// Menonaktifkan 2FA adalah perubahan keamanan sensitif — cabut semua sesi
	// lain (sesi ini tetap hidup, tetapi tanpa 2FA route admin tertutup sampai
	// setup ulang selesai).
	if h.Pool != nil {
		_ = h.Q.RevokeOtherUserSessions(ctx, sqlc.RevokeOtherUserSessionsParams{
			UserID: user.ID, ID: info.SessionID,
		})
	}
	h.audit(ctx, &user.ID, "auth.totp.disabled", "user", user.ID.String(), nil)
	return respondOK(), nil
}

// ---------- status ----------

func (h *Handlers) totpStatus(ctx context.Context, _ *struct{}) (*totpStatusOutput, error) {
	info, ok := InfoFrom(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("belum login")
	}
	user, err := h.Q.GetUserByID(ctx, info.UserID)
	if err != nil {
		return nil, huma.Error401Unauthorized("sesi tidak berlaku")
	}
	left, err := h.Q.CountUnusedRecoveryCodes(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	out := &totpStatusOutput{}
	out.Body.Enabled = totpEnabled(user)
	out.Body.VerifiedSession = info.TOTPVerified
	out.Body.RecoveryCodesLeft = int(left)
	return out, nil
}
