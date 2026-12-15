package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// SMTPMailer mengirim email verifikasi/reset lewat SMTP generik
// (MAIL_PROVIDER=smtp) — provider email apa pun yang menawarkan SMTP
// (ESP, mailbox hosting, relay) bisa dipakai tanpa mengubah kode;
// owner cukup mengisi kredensialnya di env.
//
// Keamanan:
//   - Mode TLS "starttls" (default, port 587) dan "tls" (implicit,
//     port 465) memverifikasi sertifikat server; "none" hanya untuk
//     relay lokal/dev dan ditolak config.Load di production.
//   - AUTH hanya dikirim setelah TLS aktif (kecuali mode none dev),
//     dan net/smtp sendiri menolak PLAIN auth di koneksi tak terenkripsi
//     ke host non-lokal.
//   - Alamat from/to divalidasi net/mail dan ditolak bila mengandung
//     CR/LF (anti header injection). Token hanya muncul di body tautan.
type SMTPMailer struct {
	Host     string // SMTP_HOST
	Port     int    // SMTP_PORT (default 587; 465 untuk mode tls)
	Username string // SMTP_USERNAME (kosong = tanpa AUTH, relay allowlist IP)
	Password string // SMTP_PASSWORD
	From     string // SMTP_FROM, mis. "Undangan Digital <noreply@platform.id>"
	TLSMode  string // starttls | tls | none
	// LinkBase adalah origin dashboard tempat tautan email mendarat
	// (MAIL_LINK_BASE_URL, fallback PUBLIC_BASE_URL), tanpa trailing slash.
	LinkBase string
	// Timeout membatasi satu pengiriman penuh. 0 = 30 detik.
	Timeout time.Duration
}

func (m SMTPMailer) SendEmailVerification(ctx context.Context, toEmail, rawToken string) error {
	link := m.LinkBase + "/verifikasi-email?token=" + url.QueryEscape(rawToken)
	body := "Halo,\n\n" +
		"Terima kasih sudah mendaftar. Klik tautan berikut untuk memverifikasi alamat email kamu:\n\n" +
		link + "\n\n" +
		"Tautan ini hanya berlaku sekali. Bila kamu tidak merasa mendaftar, abaikan email ini.\n"
	return m.send(ctx, toEmail, "Verifikasi email kamu", body)
}

func (m SMTPMailer) SendPasswordReset(ctx context.Context, toEmail, rawToken string) error {
	link := m.LinkBase + "/reset-password?token=" + url.QueryEscape(rawToken)
	body := "Halo,\n\n" +
		"Kami menerima permintaan reset password untuk akun kamu. Klik tautan berikut untuk membuat password baru:\n\n" +
		link + "\n\n" +
		"Tautan ini hanya berlaku sekali. Bila kamu tidak meminta reset password, abaikan email ini — password kamu tidak berubah.\n"
	return m.send(ctx, toEmail, "Reset password kamu", body)
}

func (m SMTPMailer) send(ctx context.Context, toEmail, subject, body string) error {
	from, err := parseAddress("SMTP_FROM", m.From)
	if err != nil {
		return err
	}
	to, err := parseAddress("alamat tujuan", toEmail)
	if err != nil {
		return err
	}
	if m.Host == "" || strings.ContainsAny(m.Host, " \r\n") {
		return errors.New("SMTP_HOST kosong/tidak valid")
	}
	if m.LinkBase == "" {
		return errors.New("MAIL_LINK_BASE_URL/PUBLIC_BASE_URL kosong — tautan email tidak bisa dibuat")
	}
	port := m.Port
	if port == 0 {
		port = 587
	}
	timeout := m.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	addr := net.JoinHostPort(m.Host, fmt.Sprint(port))

	dialer := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	switch m.TLSMode {
	case "tls":
		tlsDialer := &tls.Dialer{NetDialer: &dialer, Config: &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	case "starttls", "none", "":
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	default:
		return fmt.Errorf("SMTP_TLS %q tidak dikenal (starttls|tls|none)", m.TLSMode)
	}
	if err != nil {
		return fmt.Errorf("sambung SMTP %s: %w", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return fmt.Errorf("handshake SMTP: %w", err)
	}
	defer client.Close()

	if m.TLSMode == "starttls" || m.TLSMode == "" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("server SMTP tidak menawarkan STARTTLS — menolak kirim tanpa enkripsi")
		}
		if err := client.StartTLS(&tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if m.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return fmt.Errorf("AUTH SMTP: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	msg := "From: " + from.String() + "\r\n" +
		"To: " + to.String() + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("tulis pesan: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("selesaikan DATA: %w", err)
	}
	return client.Quit()
}

func parseAddress(field, raw string) (*mail.Address, error) {
	if strings.ContainsAny(raw, "\r\n") {
		return nil, fmt.Errorf("%s mengandung CR/LF", field)
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%s tidak valid: %w", field, err)
	}
	return addr, nil
}
