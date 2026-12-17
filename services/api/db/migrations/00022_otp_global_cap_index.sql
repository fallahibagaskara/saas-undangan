-- +goose Up
-- Migrasi 00022 — Indeks untuk circuit breaker biaya OTP global
-- (backlog B-2): CreateOTPCodeIfUnderGlobalCap menghitung kode OTP
-- 24 jam terakhir pada setiap permintaan; tanpa indeks created_at
-- hitungan itu memindai seluruh riwayat otp_codes.
-- sqlc-schema:begin
CREATE INDEX otp_codes_created_idx ON otp_codes (created_at);
-- sqlc-schema:end

-- +goose Down
DROP INDEX IF EXISTS otp_codes_created_idx;
