-- Query auth fondasi: users, sessions, OTP. Ditulis tangan (SQL asli), di-generate sqlc.
-- Tabel-tabel ini pra-auth (tanpa konteks RLS) — perlindungan ada di jalur kode.

-- name: CreateUser :one
INSERT INTO users (email, phone_e164, password_hash, display_name)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower($1) AND email IS NOT NULL;

-- name: GetUserByPhone :one
SELECT * FROM users WHERE phone_e164 = $1;

-- name: MarkEmailVerified :exec
UPDATE users SET email_verified_at = now(), updated_at = now() WHERE id = $1;

-- name: MarkPhoneVerified :exec
UPDATE users SET phone_verified_at = now(), updated_at = now() WHERE id = $1;

-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, ip, user_agent, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetSessionByTokenHash :one
SELECT * FROM sessions
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now(), expires_at = $2 WHERE id = $1;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserSessions :exec
UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: CreateOTPCode :one
INSERT INTO otp_codes (phone_e164, purpose, code_hash, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- Circuit breaker biaya OTP global (backlog B-2): terbitkan kode hanya
-- bila jumlah kode 24 jam terakhir masih di bawah cap global. Tanpa
-- baris hasil (pgx.ErrNoRows) = cap tercapai, kode TIDAK diterbitkan
-- dan TIDAK dikirim. Hitungan memakai indeks otp_codes_created_idx
-- (migrasi 00022). Overshoot konkurensi terbatas jumlah request yang
-- sedang berjalan (rate-limit per IP membatasinya) — cukup untuk
-- pemutus biaya, bukan kuota penagihan.
-- name: CreateOTPCodeIfUnderGlobalCap :one
INSERT INTO otp_codes (phone_e164, purpose, code_hash, expires_at)
SELECT $1, $2, $3, $4
WHERE (SELECT count(*) FROM otp_codes AS recent WHERE recent.created_at > now() - interval '24 hours') < sqlc.arg(global_cap)::bigint
RETURNING *;

-- name: GetLatestOTPCode :one
SELECT * FROM otp_codes
WHERE phone_e164 = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > now()
ORDER BY created_at DESC
LIMIT 1;

-- name: IncrementOTPCodeAttempts :exec
UPDATE otp_codes SET attempts = attempts + 1 WHERE id = $1;

-- name: ConsumeOTPCode :exec
UPDATE otp_codes SET consumed_at = now() WHERE id = $1;

-- name: GetOTPPhoneCounter :one
SELECT * FROM otp_phone_counters WHERE phone_e164 = $1;

-- name: UpsertOTPPhoneCounterSent :exec
INSERT INTO otp_phone_counters (phone_e164, last_sent_at, sent_window_started_at, sent_in_window)
VALUES ($1, now(), now(), 1)
ON CONFLICT (phone_e164) DO UPDATE
SET last_sent_at = now(),
    sent_window_started_at = CASE
        WHEN otp_phone_counters.sent_window_started_at < now() - interval '1 hour'
        THEN now() ELSE otp_phone_counters.sent_window_started_at END,
    sent_in_window = CASE
        WHEN otp_phone_counters.sent_window_started_at < now() - interval '1 hour'
        THEN 1 ELSE otp_phone_counters.sent_in_window + 1 END,
    updated_at = now();

-- name: IncrementOTPPhoneFailures :one
-- Kegagalan kumulatif: kode baru TIDAK mereset penghitung ini (syarat Rizky v2 §2).
INSERT INTO otp_phone_counters (phone_e164, failed_total)
VALUES ($1, 1)
ON CONFLICT (phone_e164) DO UPDATE
SET failed_total = otp_phone_counters.failed_total + 1, updated_at = now()
RETURNING *;

-- name: LockOTPPhone :exec
UPDATE otp_phone_counters SET locked_until = $2, updated_at = now() WHERE phone_e164 = $1;

-- name: ResetOTPPhoneFailures :exec
UPDATE otp_phone_counters
SET failed_total = 0, locked_until = NULL, updated_at = now()
WHERE phone_e164 = $1;

-- ---------- Kata sandi & sesi (QA-02/QA-08) ----------

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: RevokeOtherUserSessions :exec
-- Cabut semua sesi user KECUALI sesi ini (dipakai ganti password).
UPDATE sessions SET revoked_at = now()
WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL;

-- name: RevokeExcessSessions :exec
-- Kebijakan sesi bersamaan (QA-08): pertahankan N sesi aktif terbaru per user,
-- cabut sisanya. Dijalankan setiap sesi baru diterbitkan.
UPDATE sessions SET revoked_at = now()
WHERE id IN (
    SELECT s.id FROM sessions s
    WHERE s.user_id = sqlc.arg(user_id) AND s.revoked_at IS NULL AND s.expires_at > now()
    ORDER BY s.created_at DESC
    OFFSET sqlc.arg(keep)::int
);

-- ---------- Token akun: verifikasi email & reset password (QA-02) ----------

-- name: CreateAccountToken :one
INSERT INTO account_tokens (user_id, purpose, token_hash, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetAccountTokenByHash :one
SELECT * FROM account_tokens WHERE token_hash = $1 AND purpose = $2;

-- name: ConsumeAccountToken :one
-- RETURNING di sini aman (peran api punya SELECT di account_tokens; larangan
-- RETURNING pada QA-06 hanya berlaku untuk audit_logs). Baris yang sudah
-- terkonsumsi tidak cocok -> ErrNoRows -> token ditolak (sekali pakai atomik).
UPDATE account_tokens SET consumed_at = now() WHERE id = $1 AND consumed_at IS NULL
RETURNING id;

-- name: InvalidateUserAccountTokens :exec
-- Token lama sejenis hangus begitu token baru diterbitkan (satu token aktif
-- per user per purpose).
UPDATE account_tokens SET consumed_at = now()
WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL;

-- ---------- Rate-limit login per akun (QA-02, PRD-v2 §5.2) ----------

-- name: GetLoginCounter :one
SELECT * FROM login_counters WHERE email_lower = $1;

-- name: IncrementLoginFailures :one
-- Upsert: baris dibuat juga untuk email yang tidak terdaftar, supaya perilaku
-- kunci identik dan tidak membocorkan keberadaan akun.
INSERT INTO login_counters (email_lower, failed_total, last_failed_at)
VALUES ($1, 1, now())
ON CONFLICT (email_lower) DO UPDATE
SET failed_total = login_counters.failed_total + 1,
    last_failed_at = now(),
    updated_at = now()
RETURNING *;

-- name: LockLoginAccount :exec
UPDATE login_counters SET locked_until = $2, updated_at = now() WHERE email_lower = $1;

-- name: ResetLoginFailures :exec
UPDATE login_counters
SET failed_total = 0, locked_until = NULL, updated_at = now()
WHERE email_lower = $1;

-- ---------- 2FA TOTP admin/support (sprint Admin, backlog B-1) ----------
-- totp_secret menyimpan ciphertext AES-256-GCM ber-encode base64 (kunci dari
-- env ADMIN_TOTP_KEY) — TIDAK PERNAH plaintext. totp_verified_at NULL =
-- TOTP belum aktif (setup dimulai tapi belum diverifikasi).

-- name: UpdateUserTOTP :exec
UPDATE users SET totp_secret = $2, totp_verified_at = $3, updated_at = now()
WHERE id = $1;

-- name: GetSessionByID :one
SELECT * FROM sessions WHERE id = $1;

-- name: MarkSessionTwoFA :execrows
-- Tandai sesi ini sudah menyelesaikan 2FA (dipakai gate route admin).
-- Guard revoked: sesi yang sudah dicabut tidak bisa "naik tingkat".
UPDATE sessions SET twofa_at = now()
WHERE id = $1 AND revoked_at IS NULL;

-- name: ClearSessionTwoFA :exec
-- Hapus penanda 2FA sesi (dipakai saat TOTP dinonaktifkan: sesi yang
-- terverifikasi di bawah TOTP lama tidak boleh tetap dianggap terverifikasi
-- setelah TOTP dimatikan).
UPDATE sessions SET twofa_at = NULL WHERE id = $1;

-- ---------- Kode pemulihan TOTP sekali pakai ----------

-- name: InsertRecoveryCode :one
INSERT INTO admin_recovery_codes (user_id, code_hash)
VALUES ($1, $2)
RETURNING *;

-- name: GetRecoveryCodeByHash :one
SELECT * FROM admin_recovery_codes WHERE code_hash = $1;

-- name: UseRecoveryCode :execrows
-- Sekali pakai atomik: hanya baris yang belum terpakai yang bisa dikonsumsi.
UPDATE admin_recovery_codes SET used_at = now()
WHERE id = $1 AND used_at IS NULL;

-- name: DeleteUserRecoveryCodes :exec
-- Hanguskan semua kode lama (setup ulang / disable TOTP).
DELETE FROM admin_recovery_codes WHERE user_id = $1;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*) FROM admin_recovery_codes
WHERE user_id = $1 AND used_at IS NULL;
