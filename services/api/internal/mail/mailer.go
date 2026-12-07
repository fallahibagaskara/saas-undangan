// Package mail adalah antarmuka pengiriman email transaksional (verifikasi
// email & reset password, QA-02). Pola sama dengan paket wa: interface +
// stub log untuk dev; provider nyata (SMTP/ESP) dipilih belakangan.
//
// Stub TIDAK mencatat token mentah ke log (pelajaran QA-07): yang dicatat
// hanya awalan token + awalan hash-nya, cukup untuk mengorelasikan baris log
// tanpa membocorkan kredensial. Konsekuensinya, pengujian alur email secara
// ujung-ke-ujung dilakukan lewat test dengan mailer penangkap (capturing
// mailer), bukan membaca token dari log.
package mail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
)

// Mailer mengirim email yang memuat token akun sekali pakai. Token diteruskan
// mentah HANYA ke provider pengiriman; tidak pernah disimpan server selain
// sebagai hash di account_tokens.
type Mailer interface {
	SendEmailVerification(ctx context.Context, toEmail, rawToken string) error
	SendPasswordReset(ctx context.Context, toEmail, rawToken string) error
}

// LogStub tidak mengirim email beneran. Dilarang di production (config.Load).
type LogStub struct {
	Logger *slog.Logger
}

func (s LogStub) SendEmailVerification(ctx context.Context, toEmail, rawToken string) error {
	return s.log(ctx, "verifikasi email", toEmail, rawToken)
}

func (s LogStub) SendPasswordReset(ctx context.Context, toEmail, rawToken string) error {
	return s.log(ctx, "reset password", toEmail, rawToken)
}

func (s LogStub) log(ctx context.Context, purpose, toEmail, rawToken string) error {
	if s.Logger == nil {
		return errors.New("mail stub: logger kosong")
	}
	sum := sha256.Sum256([]byte(rawToken))
	prefix := rawToken
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	s.Logger.InfoContext(ctx, "MAIL STUB (dev, bukan pengiriman nyata)",
		slog.String("purpose", purpose),
		slog.String("to", toEmail),
		slog.String("token_prefix", prefix),
		slog.String("token_sha256_prefix", hex.EncodeToString(sum[:])[:8]),
	)
	return nil
}
