// Package turnstile memverifikasi token Cloudflare Turnstile di sisi
// server (backlog B-2, security-review-v2 §5.3).
//
// Verifikasi lengkap, bukan dekorasi widget:
//   - POST secret + token + remoteip ke endpoint siteverify Cloudflare;
//   - periksa `success`, `hostname` (harus termasuk hostname yang
//     diharapkan dari KONFIGURASI server — tidak pernah dari klaim
//     client), dan `action` (harus persis konteks endpoint, mis.
//     "otp_request" / "register" / "public_rsvp" / "public_wish" /
//     "public_gift_claim" —
//     token untuk action lain ditolak). Untuk RSVP/ucapan publik
//     widget dirender di iframe origin platform sehingga hostname
//     siteverify selalu host platform (internal/public/turnstile.go);
//   - token sekali pakai & berumur pendek dijaga Cloudflare sendiri
//     (token yang sama diverifikasi dua kali ditolak siteverify);
//     paket ini tidak pernah meng-cache token;
//   - FAIL-CLOSED: siteverify error/timeout/respons tidak masuk akal
//     berarti verifikasi GAGAL — pemanggil tidak boleh melanjutkan
//     tindakan berbiaya (kirim OTP, buat akun, catat RSVP/ucapan).
//
// Secret tidak pernah muncul di error, log, atau URL: secret hanya ada
// di body POST ke Cloudflare, dan pesan error paket ini dibangun dari
// kode error Cloudflare / status HTTP saja, tidak pernah menggemakan
// body permintaan/respons.
//
// Turnstile adalah gesekan, bukan bukti kemanusiaan (§5.3): ia tidak
// pernah menjadi kontrol tunggal — rate-limit per IP, batas per nomor,
// dan circuit breaker biaya OTP global tetap berlaku di belakangnya.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultSiteverifyURL adalah endpoint verifikasi resmi Cloudflare.
const DefaultSiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// ErrRejected berarti token ditolak: kosong, tidak valid, kedaluwarsa,
// sudah dipakai, atau hostname/action tidak cocok. Ini kesalahan di
// sisi client (pemanggil membalas 403), bukan gangguan upstream.
var ErrRejected = errors.New("turnstile: token ditolak")

// maxTokenLength adalah batas panjang token Turnstile menurut
// dokumentasi Cloudflare (token tidak pernah lebih panjang dari ini).
const maxTokenLength = 2048

// Verifier memverifikasi token Turnstile terhadap siteverify.
// Nilai nol tidak dapat dipakai: Secret wajib terisi (config.Load
// menolak start production tanpa secret; di dev tanpa kunci verifier
// tidak dirakit sama sekali — lihat auth.Handlers.Turnstile nil).
type Verifier struct {
	Secret string // TURNSTILE_SECRET_KEY — rahasia, tidak pernah dicatat
	// Hostnames adalah hostname yang diharapkan (dari konfigurasi
	// server: TURNSTILE_HOSTNAMES, atau host PUBLIC_BASE_URL /
	// MAIL_LINK_BASE_URL). Respons siteverify dengan hostname di luar
	// daftar ini ditolak. Kosong = semua ditolak (fail-closed);
	// config.Load menolak start bila Turnstile aktif tanpa hostname.
	Hostnames []string
	// SiteverifyURL hanya untuk test (server palsu lokal). Kosong =
	// DefaultSiteverifyURL. Sengaja tidak ada env untuk ini: operator
	// tidak boleh bisa mengarahkan verifikasi ke server lain.
	SiteverifyURL string
	// HTTPClient opsional (test). Kosong = client dengan Timeout.
	HTTPClient *http.Client
	Timeout    time.Duration // 0 = 5 detik
}

// RejectedError membungkus ErrRejected dengan kode error Cloudflare
// (mis. "timeout-or-duplicate") untuk dicatat di log server. Kode ini
// tidak memuat secret maupun token.
type RejectedError struct {
	Codes []string
}

func (e *RejectedError) Error() string {
	if len(e.Codes) == 0 {
		return ErrRejected.Error()
	}
	return ErrRejected.Error() + " (" + strings.Join(e.Codes, ",") + ")"
}

func (e *RejectedError) Is(target error) bool { return target == ErrRejected }

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	Hostname   string   `json:"hostname"`
	Action     string   `json:"action"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify memeriksa satu token untuk action tertentu. remoteIP adalah
// IP client menurut server (boleh kosong bila tidak diketahui; bila
// terisi harus IP valid agar tidak mengirim sampah ke Cloudflare).
//
// Mengembalikan nil hanya bila siteverify menyatakan success DAN
// hostname termasuk yang diharapkan DAN action persis cocok.
// ErrRejected (errors.Is) = token ditolak; error lain = upstream
// bermasalah — keduanya FAIL-CLOSED bagi pemanggil.
func (v *Verifier) Verify(ctx context.Context, token, action, remoteIP string) error {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenLength {
		return &RejectedError{Codes: []string{"missing-input-response"}}
	}
	if v.Secret == "" {
		// Seharusnya tidak pernah terjadi (config fail-closed), tapi
		// verifier tanpa secret tidak boleh meloloskan apa pun.
		return errors.New("turnstile: secret tidak dikonfigurasi")
	}

	form := url.Values{}
	form.Set("secret", v.Secret)
	form.Set("response", token)
	if ip := net.ParseIP(strings.TrimSpace(remoteIP)); ip != nil {
		form.Set("remoteip", ip.String())
	}

	endpoint := v.SiteverifyURL
	if endpoint == "" {
		endpoint = DefaultSiteverifyURL
	}
	timeout := v.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("turnstile: buat permintaan siteverify: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := v.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		// Pesan error http.Client memuat URL endpoint (bukan secret —
		// secret ada di body), tapi tetap tidak diteruskan apa adanya
		// agar tidak ada kejutan; cukup klasifikasinya.
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("turnstile: siteverify timeout")
		}
		return errors.New("turnstile: siteverify tidak terjangkau")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("turnstile: siteverify membalas HTTP %d", resp.StatusCode)
	}
	var out siteverifyResponse
	dec := json.NewDecoder(io.LimitReader(resp.Body, 64<<10))
	if err := dec.Decode(&out); err != nil {
		return errors.New("turnstile: respons siteverify tidak valid")
	}
	if !out.Success {
		return &RejectedError{Codes: out.ErrorCodes}
	}
	if !v.hostnameAllowed(out.Hostname) {
		return &RejectedError{Codes: []string{"hostname-mismatch"}}
	}
	if out.Action != action {
		return &RejectedError{Codes: []string{"action-mismatch"}}
	}
	return nil
}

// hostnameAllowed memeriksa hostname respons siteverify terhadap
// daftar konfigurasi (tidak peka huruf besar/kecil; port diabaikan
// karena siteverify mengembalikan hostname tanpa port).
func (v *Verifier) hostnameAllowed(hostname string) bool {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" {
		return false
	}
	for _, want := range v.Hostnames {
		if strings.ToLower(strings.TrimSpace(want)) == hostname {
			return true
		}
	}
	return false
}
