// Package duitku adalah klien HTTP ke gateway pembayaran Duitku (mode POP).
//
// Kontrak API diverifikasi dari dokumentasi publik Duitku + SDK PHP resmi
// (duitkupg/duitku-php) — lihat docs/duitku-activation.md untuk sumber &
// langkah verifikasi ulang saat aktivasi sandbox:
//   - POP createInvoice: POST {base}/api/merchant/createInvoice (JSON),
//     header x-duitku-signature = SHA256 hex(merchantCode + timestampMs +
//     apiKey), x-duitku-timestamp (epoch milidetik), x-duitku-merchantcode.
//     Sandbox: https://api-sandbox.duitku.com — Produksi: https://api-prod.duitku.com
//   - transactionStatus: POST {base}/api/merchant/transactionStatus (JSON),
//     signature MD5(merchantCode + merchantOrderId + apiKey).
//     statusCode: "00" sukses | "01" pending | "02" gagal/dibatalkan/kedaluwarsa.
//   - Callback: POST form, signature MD5(merchantCode + amount +
//     merchantOrderId + merchantKey), resultCode "00" = sukses.
//   - Signature POP berbasis timestamp -> jam VPS yang meleset membuat
//     pembuatan transaksi gagal (syarat Rizky v2 #13: pantau NTP).
//
// Aturan keamanan yang ditegakkan klien ini:
//   - Nominal selalu int64 rupiah; parse ketat (digit murni) di semua arah.
//   - merchantKey TIDAK PERNAH dicatat ke log (bahkan potongannya).
//   - Status akhir TIDAK PERNAH diputuskan dari badan callback — hanya dari
//     GetTransactionStatus (lihat internal/payments).
package duitku

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Client adalah klien Duitku POP. BaseURL tanpa garis miring akhir.
type Client struct {
	BaseURL      string
	MerchantCode string
	APIKey       string // merchantKey — rahasia; jangan pernah di-log
	HTTP         *http.Client
	Now          func() time.Time // dapat disuntik test (default time.Now)
}

// NewClient membangun klien. httpClient boleh nil (default timeout 10 dtk).
func NewClient(baseURL, merchantCode, apiKey string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		MerchantCode: merchantCode,
		APIKey:       apiKey,
		HTTP:         httpClient,
		Now:          time.Now,
	}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Configured melaporkan apakah kredensial Duitku terisi (tanpa membocorkan nilainya).
func (c *Client) Configured() bool {
	return c != nil && c.MerchantCode != "" && c.APIKey != "" && c.BaseURL != ""
}

// ---------- Signature ----------

// popSignature menghitung SHA256 hex(merchantCode + timestampMs + apiKey)
// untuk pembuatan transaksi POP.
func popSignature(merchantCode, timestampMs, apiKey string) string {
	sum := sha256.Sum256([]byte(merchantCode + timestampMs + apiKey))
	return hex.EncodeToString(sum[:])
}

// statusSignature menghitung MD5 hex(merchantCode + merchantOrderId + apiKey)
// untuk transactionStatus.
func statusSignature(merchantCode, merchantOrderID, apiKey string) string {
	sum := md5.Sum([]byte(merchantCode + merchantOrderID + apiKey))
	return hex.EncodeToString(sum[:])
}

// CallbackSignature menghitung MD5 hex(merchantCode + amount +
// merchantOrderId + apiKey) — skema yang ditetapkan Duitku untuk callback.
func CallbackSignature(merchantCode, amount, merchantOrderID, apiKey string) string {
	sum := md5.Sum([]byte(merchantCode + amount + merchantOrderID + apiKey))
	return hex.EncodeToString(sum[:])
}

var md5HexRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// VerifyCallbackSignature membandingkan signature callback secara
// konstan-waktu. Signature yang bukan 32 hex huruf-kecil ditolak sebelum
// perbandingan (tanpa membocorkan nilai yang diterima ke log pemanggil).
func VerifyCallbackSignature(merchantCode, amount, merchantOrderID, apiKey, got string) bool {
	got = strings.ToLower(strings.TrimSpace(got))
	if !md5HexRe.MatchString(got) {
		return false
	}
	want := CallbackSignature(merchantCode, amount, merchantOrderID, apiKey)
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// ---------- Parse nominal ketat ----------

var digitsRe = regexp.MustCompile(`^[0-9]+$`)

// ParseStrictAmount mem-parse string nominal rupiah menjadi int64.
// Hanya digit murni yang diterima: "300000.00", " 300000", "+300000",
// "" dan nilai meluap int64 semuanya DITOLAK. Ini menutup kelas bug format
// yang ditunjuk Rizky (security-review-v2 §3).
func ParseStrictAmount(s string) (int64, error) {
	if !digitsRe.MatchString(s) {
		return 0, fmt.Errorf("amount bukan digit murni: %q", s)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount tidak valid: %w", err)
	}
	if n < 0 {
		return 0, errors.New("amount negatif")
	}
	return n, nil
}

// ---------- createInvoice (POP) ----------

// CreateInvoiceRequest adalah parameter pembuatan transaksi POP.
type CreateInvoiceRequest struct {
	PaymentAmount   int64
	MerchantOrderID string
	ProductDetails  string
	CustomerVaName  string
	Email           string
	PhoneNumber     string
	CallbackURL     string
	ReturnURL       string
	ExpiryMinutes   int // masa berlaku transaksi di Duitku (menit); 0 = 1440 (24 jam)
}

// CreateInvoiceResponse adalah balasan POP createInvoice.
type CreateInvoiceResponse struct {
	StatusCode    string `json:"statusCode"`
	StatusMessage string `json:"statusMessage"`
	Reference     string `json:"reference"`
	PaymentURL    string `json:"paymentUrl"`
}

// CreateInvoice membuat transaksi POP dan mengembalikan URL bayar.
// Gagal bila: kredensial kosong, HTTP gagal, status HTTP bukan 2xx,
// statusCode Duitku bukan "00", atau paymentUrl/reference kosong/tidak https.
func (c *Client) CreateInvoice(ctx context.Context, req CreateInvoiceRequest) (*CreateInvoiceResponse, error) {
	if !c.Configured() {
		return nil, errors.New("duitku belum dikonfigurasi (merchant code / api key kosong)")
	}
	if req.PaymentAmount <= 0 {
		return nil, errors.New("paymentAmount harus > 0")
	}
	if req.MerchantOrderID == "" || len(req.MerchantOrderID) > 50 {
		return nil, errors.New("merchantOrderId wajib 1-50 karakter")
	}
	expiry := req.ExpiryMinutes
	if expiry <= 0 {
		expiry = 1440
	}
	timestampMs := strconv.FormatInt(c.now().UnixMilli(), 10)
	body := map[string]any{
		"paymentAmount":    req.PaymentAmount,
		"merchantOrderId":  req.MerchantOrderID,
		"productDetails":   req.ProductDetails,
		"additionalParam":  "",
		"merchantUserInfo": "",
		"customerVaName":   req.CustomerVaName,
		"email":            req.Email,
		"phoneNumber":      req.PhoneNumber,
		"itemDetails": []map[string]any{{
			"name":     req.ProductDetails,
			"price":    req.PaymentAmount,
			"quantity": 1,
		}},
		"customerDetail": map[string]any{
			"firstName":   req.CustomerVaName,
			"lastName":    "",
			"email":       req.Email,
			"phoneNumber": req.PhoneNumber,
		},
		"callbackUrl":  req.CallbackURL,
		"returnUrl":    req.ReturnURL,
		"expiryPeriod": expiry,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/merchant/createInvoice", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-duitku-signature", popSignature(c.MerchantCode, timestampMs, c.APIKey))
	httpReq.Header.Set("x-duitku-timestamp", timestampMs)
	httpReq.Header.Set("x-duitku-merchantcode", c.MerchantCode)

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("duitku createInvoice: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("duitku createInvoice baca respons: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("duitku createInvoice status HTTP %d", resp.StatusCode)
	}
	var out CreateInvoiceResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("duitku createInvoice respons bukan JSON: %w", err)
	}
	if out.StatusCode != "00" {
		return nil, fmt.Errorf("duitku createInvoice ditolak: statusCode=%s statusMessage=%s", out.StatusCode, out.StatusMessage)
	}
	if out.Reference == "" || out.PaymentURL == "" {
		return nil, errors.New("duitku createInvoice: reference/paymentUrl kosong")
	}
	if u, err := url.Parse(out.PaymentURL); err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("duitku createInvoice: paymentUrl bukan https yang valid")
	}
	return &out, nil
}

// ---------- transactionStatus ----------

// TxStatus adalah status kanonik hasil re-query ke Duitku.
type TxStatus int

const (
	// TxPending: "01" — belum lunas; jangan ubah status order.
	TxPending TxStatus = iota
	// TxSuccess: "00" — lunas; satu-satunya status yang memicu fulfillment.
	TxSuccess
	// TxFailed: "02" — gagal/dibatalkan/kedaluwarsa.
	TxFailed
)

// TransactionStatus adalah hasil re-query status transaksi.
type TransactionStatus struct {
	MerchantOrderID string
	Reference       string
	Amount          int64
	Status          TxStatus
	StatusCode      string
	StatusMessage   string
}

// ErrTxStatusUnknown dipakai bila Duitku mengembalikan statusCode yang tidak
// dikenal — pemanggil WAJIB memperlakukannya sebagai kegagalan re-query
// (tidak mengubah status order), bukan sebagai sukses maupun gagal final.
var ErrTxStatusUnknown = errors.New("duitku transactionStatus: statusCode tidak dikenal")

// GetTransactionStatus menanyakan status akhir transaksi ke Duitku.
// Ini adalah SATU-SATUNYA sumber kebenaran status bayar; badan callback
// tidak pernah dipakai untuk memutuskan status.
func (c *Client) GetTransactionStatus(ctx context.Context, merchantOrderID string) (*TransactionStatus, error) {
	if !c.Configured() {
		return nil, errors.New("duitku belum dikonfigurasi (merchant code / api key kosong)")
	}
	if merchantOrderID == "" {
		return nil, errors.New("merchantOrderId kosong")
	}
	body := map[string]any{
		"merchantCode":    c.MerchantCode,
		"merchantOrderId": merchantOrderID,
		"signature":       statusSignature(c.MerchantCode, merchantOrderID, c.APIKey),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/merchant/transactionStatus", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("duitku transactionStatus: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("duitku transactionStatus baca respons: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("duitku transactionStatus status HTTP %d", resp.StatusCode)
	}
	dec := json.NewDecoder(bytes.NewReader(respBody))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("duitku transactionStatus respons bukan JSON: %w", err)
	}
	out := &TransactionStatus{
		MerchantOrderID: strField(m, "merchantOrderId"),
		Reference:       strField(m, "reference"),
		StatusCode:      strField(m, "statusCode"),
		StatusMessage:   strField(m, "statusMessage"),
	}
	amtRaw, ok := m["amount"]
	if !ok {
		return nil, errors.New("duitku transactionStatus: field amount hilang")
	}
	amt, err := parseAmountValue(amtRaw)
	if err != nil {
		return nil, fmt.Errorf("duitku transactionStatus amount tidak valid: %w", err)
	}
	out.Amount = amt
	switch out.StatusCode {
	case "00":
		out.Status = TxSuccess
	case "01":
		out.Status = TxPending
	case "02":
		out.Status = TxFailed
	default:
		return nil, fmt.Errorf("%w: %q", ErrTxStatusUnknown, out.StatusCode)
	}
	return out, nil
}

func strField(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// parseAmountValue menerima angka JSON (json.Number) atau string digit murni.
func parseAmountValue(v any) (int64, error) {
	switch t := v.(type) {
	case json.Number:
		return ParseStrictAmount(t.String())
	case string:
		return ParseStrictAmount(t)
	case float64:
		// Jalur ini tidak terjadi bila decoder memakai UseNumber; ditolak
		// tegas daripada menebak pembulatan float.
		return 0, fmt.Errorf("amount float tidak diterima: %v", t)
	default:
		return 0, fmt.Errorf("amount bertipe tak dikenal %T", v)
	}
}
