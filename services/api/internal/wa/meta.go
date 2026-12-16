package wa

// Provider WhatsApp Cloud API resmi Meta (WA_PROVIDER=meta) — jalur
// langsung ke Meta tanpa BSP perantara: owner cukup punya WhatsApp
// Business Account + nomor terdaftar, lalu mengisi phone number ID dan
// access token (system user) di env. BSP tetap bisa dipilih belakangan
// sebagai provider lain; interface Provider tidak berubah.
//
// Pengiriman selalu lewat template yang disetujui Meta:
//   - OTP: template kategori AUTHENTICATION dengan tombol copy-code.
//     Kode dikirim dua kali sesuai format Meta: parameter body dan
//     parameter tombol (sub_type "url", index "0" — tombol OTP berubah
//     menjadi tombol URL di sisi Meta).
//   - Blast: template utility/marketing yang namanya sudah ada di
//     templates.go, parameter body berurutan.
//
// Keamanan: token hanya di header Authorization, tidak pernah di URL,
// log, atau pesan error. Error dari Meta diteruskan sebatas kode +
// pesan API-nya (tidak memuat token/kode OTP/parameter pesan).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// MetaProvider mengirim WhatsApp lewat Graph API Meta.
type MetaProvider struct {
	PhoneNumberID string // WA_META_PHONE_NUMBER_ID (digit saja)
	AccessToken   string // WA_META_ACCESS_TOKEN — rahasia
	APIVersion    string // WA_META_API_VERSION, mis. v26.0
	OTPTemplate   string // WA_OTP_TEMPLATE, template AUTHENTICATION copy-code
	OTPLanguage   string // WA_OTP_LANGUAGE, mis. id
	// BaseURL hanya untuk test (server palsu lokal). Kosong =
	// https://graph.facebook.com. Di production jangan pernah diisi
	// lewat env — tidak ada env untuk ini, sengaja.
	BaseURL string
	// HTTPClient opsional (test). Kosong = client dengan Timeout.
	HTTPClient *http.Client
	Timeout    time.Duration // 0 = 15 detik
}

var (
	metaPhoneIDRe  = regexp.MustCompile(`^[0-9]{5,20}$`)
	metaVersionRe  = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	metaTemplateRe = regexp.MustCompile(`^[a-z0-9_]+$`)
	metaLanguageRe = regexp.MustCompile(`^[a-z]{2,3}(_[A-Z]{2})?$`)
	recipientRe    = regexp.MustCompile(`^[0-9]{7,15}$`)
)

// Validate memeriksa kelengkapan konfigurasi provider (dipakai
// config.Load agar server menolak start bila setengah terkonfigurasi —
// fail-closed, pola yang sama dengan SMTP).
func (p MetaProvider) Validate() error {
	if !metaPhoneIDRe.MatchString(p.PhoneNumberID) {
		return errors.New("WA_META_PHONE_NUMBER_ID wajib digit (ID nomor pengirim dari Meta)")
	}
	if p.AccessToken == "" || strings.ContainsAny(p.AccessToken, " \t\r\n") {
		return errors.New("WA_META_ACCESS_TOKEN wajib diisi (tanpa spasi)")
	}
	if !metaVersionRe.MatchString(p.APIVersion) {
		return fmt.Errorf("WA_META_API_VERSION tidak valid: %q (mis. v26.0)", p.APIVersion)
	}
	if !metaTemplateRe.MatchString(p.OTPTemplate) {
		return fmt.Errorf("WA_OTP_TEMPLATE tidak valid: %q (huruf kecil, digit, underscore)", p.OTPTemplate)
	}
	if !metaLanguageRe.MatchString(p.OTPLanguage) {
		return fmt.Errorf("WA_OTP_LANGUAGE tidak valid: %q (mis. id)", p.OTPLanguage)
	}
	return nil
}

type metaParameter struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type metaComponent struct {
	Type       string          `json:"type"`
	SubType    string          `json:"sub_type,omitempty"`
	Index      string          `json:"index,omitempty"`
	Parameters []metaParameter `json:"parameters"`
}

type metaSendRequest struct {
	MessagingProduct string `json:"messaging_product"`
	RecipientType    string `json:"recipient_type"`
	To               string `json:"to"`
	Type             string `json:"type"`
	Template         struct {
		Name     string `json:"name"`
		Language struct {
			Code string `json:"code"`
		} `json:"language"`
		Components []metaComponent `json:"components,omitempty"`
	} `json:"template"`
}

func textParams(values []string) []metaParameter {
	params := make([]metaParameter, len(values))
	for i, v := range values {
		params[i] = metaParameter{Type: "text", Text: v}
	}
	return params
}

// SendOTP mengirim kode lewat template AUTHENTICATION copy-code.
func (p MetaProvider) SendOTP(ctx context.Context, phoneE164, code string) error {
	if code == "" {
		return errors.New("wa meta: kode OTP kosong")
	}
	_, err := p.send(ctx, phoneE164, p.OTPTemplate, p.OTPLanguage, []metaComponent{
		{Type: "body", Parameters: textParams([]string{code})},
		{Type: "button", SubType: "url", Index: "0", Parameters: textParams([]string{code})},
	})
	return err
}

// SendTemplate mengirim template blast; mengembalikan ID pesan Meta.
func (p MetaProvider) SendTemplate(ctx context.Context, msg TemplateMessage) (string, error) {
	if !metaTemplateRe.MatchString(msg.TemplateName) {
		return "", fmt.Errorf("wa meta: nama template tidak valid: %q", msg.TemplateName)
	}
	if !metaLanguageRe.MatchString(msg.Language) {
		return "", fmt.Errorf("wa meta: bahasa template tidak valid: %q", msg.Language)
	}
	var components []metaComponent
	if len(msg.Params) > 0 {
		components = []metaComponent{{Type: "body", Parameters: textParams(msg.Params)}}
	}
	return p.send(ctx, msg.To, msg.TemplateName, msg.Language, components)
}

func (p MetaProvider) send(ctx context.Context, toE164, templateName, language string, components []metaComponent) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	to := strings.TrimPrefix(strings.TrimSpace(toE164), "+")
	if !recipientRe.MatchString(to) {
		return "", errors.New("wa meta: nomor tujuan bukan E.164 yang valid")
	}

	var payload metaSendRequest
	payload.MessagingProduct = "whatsapp"
	payload.RecipientType = "individual"
	payload.To = to
	payload.Type = "template"
	payload.Template.Name = templateName
	payload.Template.Language.Code = language
	payload.Template.Components = components

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("wa meta: rakit payload: %w", err)
	}

	base := p.BaseURL
	if base == "" {
		base = "https://graph.facebook.com"
	}
	url := strings.TrimSuffix(base, "/") + "/" + p.APIVersion + "/" + p.PhoneNumberID + "/messages"

	timeout := p.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("wa meta: buat request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	client := p.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	resp, err := client.Do(req)
	if err != nil {
		// Error transport tidak memuat token (token di header, bukan URL).
		return "", fmt.Errorf("wa meta: kirim ke Graph API gagal: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("wa meta: baca respons Graph API: %w", err)
	}

	var parsed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error *struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(respBody, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return "", fmt.Errorf("wa meta: Graph API menolak (HTTP %d, kode %d): %s",
				resp.StatusCode, parsed.Error.Code, parsed.Error.Message)
		}
		return "", fmt.Errorf("wa meta: Graph API menolak (HTTP %d)", resp.StatusCode)
	}
	if len(parsed.Messages) == 0 || parsed.Messages[0].ID == "" {
		return "", errors.New("wa meta: respons Graph API tanpa ID pesan")
	}
	return parsed.Messages[0].ID, nil
}
