package turnstile

// Test verifikasi Turnstile terhadap server siteverify PALSU (httptest):
// tidak ada panggilan ke Cloudflare sungguhan dan tidak ada secret asli.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "secret-uji-turnstile-jangan-bocor"

// fakeSiteverify menjalankan server palsu; handler menerima form yang
// sudah di-parse agar test dapat memeriksa secret/response/remoteip.
func fakeSiteverify(t *testing.T, handler func(w http.ResponseWriter, form map[string]string)) (*Verifier, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form siteverify: %v", err)
		}
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		handler(w, form)
	}))
	t.Cleanup(srv.Close)
	return &Verifier{
		Secret:        testSecret,
		Hostnames:     []string{"app.platform.id"},
		SiteverifyURL: srv.URL,
	}, &calls
}

func writeJSON(w http.ResponseWriter, status int, v map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func TestVerifySuccess(t *testing.T) {
	v, calls := fakeSiteverify(t, func(w http.ResponseWriter, form map[string]string) {
		if form["secret"] != testSecret {
			t.Errorf("secret yang dikirim salah")
		}
		if form["response"] != "token-abc" {
			t.Errorf("response = %q, harap token-abc", form["response"])
		}
		if form["remoteip"] != "203.0.113.7" {
			t.Errorf("remoteip = %q, harap 203.0.113.7", form["remoteip"])
		}
		writeJSON(w, 200, map[string]any{
			"success": true, "hostname": "app.platform.id", "action": "otp_request",
		})
	})
	if err := v.Verify(context.Background(), "token-abc", "otp_request", "203.0.113.7"); err != nil {
		t.Fatalf("verifikasi sah harus lolos: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("siteverify dipanggil %d kali, harap 1", calls.Load())
	}
}

func TestVerifyRejectedCases(t *testing.T) {
	cases := []struct {
		name   string
		action string
		body   map[string]any
	}{
		{"success false", "otp_request", map[string]any{
			"success": false, "error-codes": []string{"invalid-input-response"}}},
		{"hostname salah", "otp_request", map[string]any{
			"success": true, "hostname": "situs-lain.example", "action": "otp_request"}},
		{"hostname kosong", "otp_request", map[string]any{
			"success": true, "action": "otp_request"}},
		{"action salah", "otp_request", map[string]any{
			"success": true, "hostname": "app.platform.id", "action": "register"}},
		{"action kosong", "register", map[string]any{
			"success": true, "hostname": "app.platform.id"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, _ := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
				writeJSON(w, 200, tc.body)
			})
			err := v.Verify(context.Background(), "token-abc", tc.action, "203.0.113.7")
			if !errors.Is(err, ErrRejected) {
				t.Fatalf("harus ErrRejected, dapat: %v", err)
			}
			if strings.Contains(err.Error(), testSecret) {
				t.Fatalf("secret bocor ke error: %v", err)
			}
		})
	}
}

// Token kosong / kepanjangan ditolak TANPA memanggil siteverify.
func TestVerifyMissingTokenNoCall(t *testing.T) {
	v, calls := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
		writeJSON(w, 200, map[string]any{"success": true, "hostname": "app.platform.id", "action": "register"})
	})
	for _, token := range []string{"", "   ", strings.Repeat("x", maxTokenLength+1)} {
		if err := v.Verify(context.Background(), token, "register", ""); !errors.Is(err, ErrRejected) {
			t.Fatalf("token %q harus ErrRejected, dapat: %v", token, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("siteverify tidak boleh dipanggil untuk token kosong, dipanggil %d kali", calls.Load())
	}
}

// Upstream bermasalah (500, JSON rusak, timeout) = error BUKAN
// ErrRejected, dan tetap fail-closed (tidak pernah nil).
func TestVerifyUpstreamFailClosed(t *testing.T) {
	t.Run("http 500", func(t *testing.T) {
		v, _ := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
			writeJSON(w, 500, map[string]any{"success": true})
		})
		err := v.Verify(context.Background(), "token-abc", "register", "")
		if err == nil || errors.Is(err, ErrRejected) {
			t.Fatalf("HTTP 500 harus error upstream fail-closed, dapat: %v", err)
		}
		if strings.Contains(err.Error(), testSecret) {
			t.Fatalf("secret bocor ke error: %v", err)
		}
	})
	t.Run("json rusak", func(t *testing.T) {
		v, _ := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
			_, _ = w.Write([]byte("bukan json"))
		})
		if err := v.Verify(context.Background(), "token-abc", "register", ""); err == nil {
			t.Fatal("JSON rusak harus gagal (fail-closed)")
		}
	})
	t.Run("timeout", func(t *testing.T) {
		v, _ := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
			time.Sleep(300 * time.Millisecond)
			writeJSON(w, 200, map[string]any{"success": true, "hostname": "app.platform.id", "action": "register"})
		})
		v.Timeout = 50 * time.Millisecond
		err := v.Verify(context.Background(), "token-abc", "register", "")
		if err == nil || errors.Is(err, ErrRejected) {
			t.Fatalf("timeout harus error upstream fail-closed, dapat: %v", err)
		}
		if strings.Contains(err.Error(), testSecret) {
			t.Fatalf("secret bocor ke error: %v", err)
		}
	})
}

// Hostname yang diharapkan kosong = semua ditolak (fail-closed),
// bukan semua diterima.
func TestVerifyNoExpectedHostnameRejectsAll(t *testing.T) {
	v, _ := fakeSiteverify(t, func(w http.ResponseWriter, _ map[string]string) {
		writeJSON(w, 200, map[string]any{"success": true, "hostname": "app.platform.id", "action": "register"})
	})
	v.Hostnames = nil
	if err := v.Verify(context.Background(), "token-abc", "register", ""); !errors.Is(err, ErrRejected) {
		t.Fatalf("tanpa hostname yang diharapkan harus ditolak, dapat: %v", err)
	}
}

// Verifier tanpa secret tidak pernah meloloskan token.
func TestVerifyNoSecretFailsClosed(t *testing.T) {
	v := &Verifier{Hostnames: []string{"app.platform.id"}}
	if err := v.Verify(context.Background(), "token-abc", "register", ""); err == nil {
		t.Fatal("verifier tanpa secret harus gagal")
	}
}
