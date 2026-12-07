// Package wa adalah antarmuka provider WhatsApp (BSP resmi).
// Provider nyata belum dipilih (keputusan sementara tim, PRD-v2 §9.1) — sprint
// fondasi hanya menyediakan interface + stub log untuk pengembangan.
package wa

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
)

// TemplateMessage adalah satu pesan template WhatsApp (Meta/BSP).
// Params adalah parameter body template BERURUTAN sesuai definisi template
// yang didaftarkan ke Meta — isinya hanya yang dibutuhkan pesan itu
// (nama tamu, tautan undangan, tanggal acara). Provider nyata memetakan
// ini ke komponen template API WhatsApp Business.
type TemplateMessage struct {
	To           string   // E.164, mis. +6281234567890
	TemplateName string   // nama template yang sudah disetujui Meta
	Language     string   // "id" | "en"
	Params       []string // parameter body, berurutan
}

// Provider mengirim pesan WhatsApp. Payload yang diteruskan ke provider
// tidak pernah memuat data selain yang dibutuhkan pengiriman itu sendiri.
// SendTemplate mengembalikan ID pesan provider (untuk korelasi laporan).
type Provider interface {
	SendOTP(ctx context.Context, phoneE164, code string) error
	SendTemplate(ctx context.Context, msg TemplateMessage) (string, error)
}

// LogStub TIDAK mengirim WhatsApp beneran; ia mencatat kode ke log agar alur
// OTP bisa diuji di dev. Dilarang keras di production (dijaga config.Load).
type LogStub struct {
	Logger *slog.Logger
}

func (s LogStub) SendOTP(_ context.Context, phoneE164, code string) error {
	if s.Logger == nil {
		return errors.New("wa stub: logger kosong")
	}
	// QA-07: kode OTP mentah TIDAK dicatat — cukup awalan SHA-256 kode untuk
	// mengorelasikan baris log. Alur OTP dev diuji lewat test dengan provider
	// penangkap, bukan membaca kode dari log.
	sum := sha256.Sum256([]byte(code))
	s.Logger.Info("WA STUB (dev, bukan pengiriman nyata): OTP",
		slog.String("phone", phoneE164),
		slog.String("otp_sha256_prefix", hex.EncodeToString(sum[:])[:8]))
	return nil
}

// SendTemplate TIDAK mengirim WhatsApp beneran; ia mencatat template +
// nomor tujuan saja (tanpa isi parameter — parameter memuat nama tamu dan
// tautan bertoken yang tidak boleh masuk log). Mengembalikan ID pesan
// stub deterministik agar alur blast dapat diuji ujung-ke-ujung di dev.
func (s LogStub) SendTemplate(_ context.Context, msg TemplateMessage) (string, error) {
	if s.Logger == nil {
		return "", errors.New("wa stub: logger kosong")
	}
	s.Logger.Info("WA STUB (dev, bukan pengiriman nyata): template",
		slog.String("phone", msg.To),
		slog.String("template", msg.TemplateName),
		slog.String("language", msg.Language),
		slog.Int("params", len(msg.Params)))
	sum := sha256.Sum256([]byte(msg.To + "|" + msg.TemplateName))
	return "stub-" + hex.EncodeToString(sum[:])[:12], nil
}
