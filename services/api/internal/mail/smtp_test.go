package mail

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeSMTP menjalankan server SMTP minimal satu koneksi dan mengembalikan
// transkrip perintah + isi DATA yang diterima.
func fakeSMTP(t *testing.T) (addr string, transcript chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	transcript = make(chan string, 1)
	go func() {
		defer ln.Close()
		conn, err := ln.Accept()
		if err != nil {
			transcript <- "accept error: " + err.Error()
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		r := bufio.NewReader(conn)
		var sb strings.Builder
		_, _ = conn.Write([]byte("220 fake ESMTP\r\n"))
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				break
			}
			sb.WriteString(line)
			upper := strings.ToUpper(line)
			switch {
			case inData:
				if strings.TrimRight(line, "\r\n") == "." {
					inData = false
					_, _ = conn.Write([]byte("250 OK queued\r\n"))
				}
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = conn.Write([]byte("250-fake\r\n250 AUTH PLAIN\r\n"))
			case strings.HasPrefix(upper, "AUTH"):
				_, _ = conn.Write([]byte("235 OK\r\n"))
			case strings.HasPrefix(upper, "DATA"):
				inData = true
				_, _ = conn.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
			case strings.HasPrefix(upper, "QUIT"):
				_, _ = conn.Write([]byte("221 Bye\r\n"))
				transcript <- sb.String()
				return
			default:
				_, _ = conn.Write([]byte("250 OK\r\n"))
			}
		}
		transcript <- sb.String()
	}()
	return ln.Addr().String(), transcript
}

func TestSMTPMailerSendsVerificationLink(t *testing.T) {
	addr, transcript := fakeSMTP(t)
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	m := SMTPMailer{
		Host: host, Port: port, Username: "user", Password: "pass",
		From: "Undangan <noreply@platform.id>", TLSMode: "none",
		LinkBase: "https://app.platform.id",
	}
	if err := m.SendEmailVerification(context.Background(), "tamu@contoh.id", "token-rahasia-123"); err != nil {
		t.Fatalf("kirim: %v", err)
	}
	got := <-transcript
	for _, want := range []string{
		"MAIL FROM:<noreply@platform.id>",
		"RCPT TO:<tamu@contoh.id>",
		"Subject: Verifikasi email kamu",
		"https://app.platform.id/verifikasi-email?token=token-rahasia-123",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("transkrip tidak memuat %q:\n%s", want, got)
		}
	}
}

func TestSMTPMailerRejectsHeaderInjectionAndMissingLinkBase(t *testing.T) {
	m := SMTPMailer{Host: "127.0.0.1", From: "noreply@platform.id", TLSMode: "none", LinkBase: "https://app.platform.id"}
	if err := m.SendPasswordReset(context.Background(), "a@b.id\r\nBcc: x@y.id", "tok"); err == nil {
		t.Fatal("alamat dengan CRLF harus ditolak")
	}
	m.LinkBase = ""
	if err := m.SendPasswordReset(context.Background(), "a@b.id", "tok"); err == nil {
		t.Fatal("LinkBase kosong harus ditolak")
	}
}

// Mode starttls ke server yang tidak menawarkannya harus gagal, bukan
// diam-diam turun ke koneksi polos.
func TestSMTPMailerStartTLSRequired(t *testing.T) {
	addr, _ := fakeSMTP(t)
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	m := SMTPMailer{Host: host, Port: port, From: "noreply@platform.id", TLSMode: "starttls", LinkBase: "https://app.platform.id"}
	if err := m.SendEmailVerification(context.Background(), "a@b.id", "tok"); err == nil ||
		!strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("ingin error STARTTLS, dapat: %v", err)
	}
}
