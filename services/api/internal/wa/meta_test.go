package wa

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Server Graph API palsu: menangkap request terakhir, membalas ID pesan.
type fakeGraph struct {
	lastPath string
	lastAuth string
	lastBody map[string]any
	status   int
	respBody string
	hits     int
}

func (f *fakeGraph) handler(w http.ResponseWriter, r *http.Request) {
	f.hits++
	f.lastPath = r.URL.Path
	f.lastAuth = r.Header.Get("Authorization")
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &f.lastBody)
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	body := f.respBody
	if body == "" {
		body = `{"messaging_product":"whatsapp","messages":[{"id":"wamid.uji123"}]}`
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func testProvider(base string) MetaProvider {
	return MetaProvider{
		PhoneNumberID: "123456789012345",
		AccessToken:   "token-uji-rahasia",
		APIVersion:    "v26.0",
		OTPTemplate:   "undangan_otp",
		OTPLanguage:   "id",
		BaseURL:       base,
	}
}

func components(t *testing.T, body map[string]any) []any {
	t.Helper()
	tpl, ok := body["template"].(map[string]any)
	if !ok {
		t.Fatalf("payload tanpa template: %v", body)
	}
	comps, _ := tpl["components"].([]any)
	return comps
}

// OTP: kode masuk dua kali (body + tombol copy-code sub_type url),
// token hanya di header, nomor tanpa "+".
func TestMetaSendOTP(t *testing.T) {
	fake := &fakeGraph{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()

	p := testProvider(srv.URL)
	if err := p.SendOTP(context.Background(), "+6281234567890", "123456"); err != nil {
		t.Fatalf("SendOTP gagal: %v", err)
	}
	if fake.lastPath != "/v26.0/123456789012345/messages" {
		t.Fatalf("path salah: %s", fake.lastPath)
	}
	if fake.lastAuth != "Bearer token-uji-rahasia" {
		t.Fatalf("header Authorization salah: %q", fake.lastAuth)
	}
	if fake.lastBody["messaging_product"] != "whatsapp" || fake.lastBody["to"] != "6281234567890" || fake.lastBody["type"] != "template" {
		t.Fatalf("payload dasar salah: %v", fake.lastBody)
	}
	tpl := fake.lastBody["template"].(map[string]any)
	if tpl["name"] != "undangan_otp" || tpl["language"].(map[string]any)["code"] != "id" {
		t.Fatalf("template OTP salah: %v", tpl)
	}
	comps := components(t, fake.lastBody)
	if len(comps) != 2 {
		t.Fatalf("OTP wajib 2 komponen (body+tombol), dapat %d", len(comps))
	}
	body := comps[0].(map[string]any)
	button := comps[1].(map[string]any)
	if body["type"] != "body" || button["type"] != "button" || button["sub_type"] != "url" || button["index"] != "0" {
		t.Fatalf("komponen OTP salah: %v / %v", body, button)
	}
	for _, comp := range []map[string]any{body, button} {
		params := comp["parameters"].([]any)
		if len(params) != 1 || params[0].(map[string]any)["text"] != "123456" {
			t.Fatalf("parameter kode salah: %v", params)
		}
	}
}

// Blast: parameter body berurutan apa adanya, ID pesan Meta dikembalikan.
func TestMetaSendTemplate(t *testing.T) {
	fake := &fakeGraph{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()

	p := testProvider(srv.URL)
	id, err := p.SendTemplate(context.Background(), TemplateMessage{
		To: "+6281234567890", TemplateName: "undangan_invitation", Language: "id",
		Params: []string{"Andi", "Sela & Dimas", "Sabtu, 20 Juni 2026", "https://app.contoh.id/i/x?t=rahasia"},
	})
	if err != nil {
		t.Fatalf("SendTemplate gagal: %v", err)
	}
	if id != "wamid.uji123" {
		t.Fatalf("ID pesan salah: %q", id)
	}
	comps := components(t, fake.lastBody)
	if len(comps) != 1 {
		t.Fatalf("blast wajib 1 komponen body, dapat %d", len(comps))
	}
	params := comps[0].(map[string]any)["parameters"].([]any)
	want := []string{"Andi", "Sela & Dimas", "Sabtu, 20 Juni 2026", "https://app.contoh.id/i/x?t=rahasia"}
	if len(params) != len(want) {
		t.Fatalf("jumlah parameter salah: %d", len(params))
	}
	for i, w := range want {
		if params[i].(map[string]any)["text"] != w {
			t.Fatalf("parameter %d salah: %v", i, params[i])
		}
	}
}

// Error Meta diteruskan sebatas kode+pesan API — token tidak bocor.
func TestMetaErrorDoesNotLeakToken(t *testing.T) {
	fake := &fakeGraph{status: http.StatusBadRequest,
		respBody: `{"error":{"message":"Template name does not exist","code":132001}}`}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()

	p := testProvider(srv.URL)
	_, err := p.SendTemplate(context.Background(), TemplateMessage{
		To: "+6281234567890", TemplateName: "undangan_invitation", Language: "id",
	})
	if err == nil {
		t.Fatal("error Graph API harus diteruskan")
	}
	if !strings.Contains(err.Error(), "132001") || !strings.Contains(err.Error(), "Template name does not exist") {
		t.Fatalf("error harus memuat kode+pesan Meta: %v", err)
	}
	if strings.Contains(err.Error(), "token-uji-rahasia") {
		t.Fatalf("token bocor di error: %v", err)
	}
}

// Konfigurasi setengah jadi / nomor tidak valid: ditolak sebelum request.
func TestMetaInvalidConfigNoRequest(t *testing.T) {
	fake := &fakeGraph{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()

	for name, mutate := range map[string]func(*MetaProvider){
		"phone id bukan digit": func(p *MetaProvider) { p.PhoneNumberID = "abc" },
		"token kosong":         func(p *MetaProvider) { p.AccessToken = "" },
		"versi kotor":          func(p *MetaProvider) { p.APIVersion = "26" },
		"template kotor":       func(p *MetaProvider) { p.OTPTemplate = "Undangan OTP" },
		"bahasa kotor":         func(p *MetaProvider) { p.OTPLanguage = "id-ID" },
	} {
		p := testProvider(srv.URL)
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Fatalf("%s: Validate harus menolak", name)
		}
	}
	p := testProvider(srv.URL)
	if err := p.SendOTP(context.Background(), "bukan-nomor", "123456"); err == nil {
		t.Fatal("nomor tidak valid harus ditolak")
	}
	if fake.hits != 0 {
		t.Fatalf("request tidak boleh terkirim untuk konfigurasi/nomor tidak valid, hits=%d", fake.hits)
	}
}
