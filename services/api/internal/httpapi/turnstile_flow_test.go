package httpapi

// Test alur gerbang Turnstile (backlog B-2) ujung-ke-ujung: router
// asli + PostgreSQL scratch + server siteverify PALSU (httptest).
// Membuktikan: tanpa token sah OTP TIDAK terkirim dan akun TIDAK
// dibuat; action salah ditolak; siteverify 500/timeout fail-closed
// (503); circuit breaker biaya OTP global menolak saat cap tercapai;
// secret tidak pernah muncul di respons.
//
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	dbembed "github.com/fallahibagaskara/saas-undangan/services/api/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

const turnstileTestSecret = "secret-uji-flow-turnstile"

func TestTurnstileFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	if migDSN == "" || apiDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API tidak diisi — lewati test alur Turnstile")
	}
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	migPool, err := db.NewPool(ctx, migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer migPool.Close()
	goose.SetBaseFS(dbembed.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(migPool)
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	_ = sqlDB.Close()
	if err := jobs.Migrate(ctx, migPool); err != nil {
		t.Fatalf("river migrate: %v", err)
	}
	apiPool, err := db.NewPool(ctx, apiDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer apiPool.Close()

	// Siteverify palsu: mode dapat diganti di tengah test.
	// Token "sah-otp" -> success action otp_request;
	// token "sah-register" -> success action register;
	// token lain -> success=false. Mode "500"/"timeout" mensimulasikan
	// gangguan upstream.
	var mode atomic.Value
	mode.Store("ok")
	siteverify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load().(string) {
		case "500":
			w.WriteHeader(http.StatusInternalServerError)
			return
		case "timeout":
			time.Sleep(400 * time.Millisecond)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form siteverify: %v", err)
		}
		if r.PostForm.Get("secret") != turnstileTestSecret {
			t.Errorf("siteverify menerima secret yang salah")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.PostForm.Get("response") {
		case "sah-otp":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "app.platform.id", "action": "otp_request"})
		case "sah-register":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "app.platform.id", "action": "register"})
		case "hostname-salah":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "situs-lain.example", "action": "otp_request"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": false, "error-codes": []string{"invalid-input-response"}})
		}
	}))
	defer siteverify.Close()

	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		OTPPepper:         "pepper-khusus-flow-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
	}
	auditW := audit.New(apiPool, logger)
	mailCap := &captureMail{}
	waCap := &captureWA{}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), waCap, cfg.OTPPepper, auditW)
	verifier := &turnstile.Verifier{
		Secret:        turnstileTestSecret,
		Hostnames:     []string{"app.platform.id"},
		SiteverifyURL: siteverify.URL,
		Timeout:       100 * time.Millisecond,
	}
	handler := New(cfg, apiPool, Deps{
		OTP: otpSvc, Mail: mailCap, Audit: auditW, Turnstile: verifier,
	}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()
	web := newFlowClient(t, ts)

	// Nomor & email unik per run (DB scratch dipakai ulang).
	stamp := time.Now().Format("150405")
	phone := "+62812" + stamp + "01"
	phone2 := "+62812" + stamp + "02"
	email := "turnstile-" + stamp + "@qa.id"

	assertNoSecret := func(what string, body []byte) {
		t.Helper()
		if strings.Contains(string(body), turnstileTestSecret) {
			t.Fatalf("%s: secret Turnstile bocor ke respons: %s", what, body)
		}
	}

	// --- OTP tanpa token / token salah / action salah / hostname salah ---
	for name, body := range map[string]map[string]any{
		"tanpa token":    {"phone": phone, "purpose": "login"},
		"token salah":    {"phone": phone, "purpose": "login", "turnstile_token": "palsu"},
		"action salah":   {"phone": phone, "purpose": "login", "turnstile_token": "sah-register"},
		"hostname salah": {"phone": phone, "purpose": "login", "turnstile_token": "hostname-salah"},
	} {
		st, resp := web.do("POST", "/v1/auth/otp/request", body)
		expect(t, st, 403, "OTP "+name, resp)
		assertNoSecret("OTP "+name, resp)
	}
	if waCap.code != "" {
		t.Fatal("OTP terkirim padahal Turnstile menolak semua percobaan")
	}

	// --- OTP token sah: terkirim ---
	st, resp := web.do("POST", "/v1/auth/otp/request", map[string]any{
		"phone": phone, "purpose": "login", "turnstile_token": "sah-otp",
	})
	expect(t, st, 200, "OTP token sah", resp)
	if waCap.code == "" {
		t.Fatal("OTP token sah harus terkirim")
	}
	sentCode := waCap.code

	// --- Register tanpa token: 403 dan akun TIDAK dibuat ---
	st, resp = web.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": "Kuda-Lari!Pagi42", "display_name": "Turnstile QA",
	})
	expect(t, st, 403, "register tanpa token", resp)
	assertNoSecret("register tanpa token", resp)
	// Bukti akun tidak dibuat: register yang sama dengan token sah
	// berhasil (bukan 409 email sudah terdaftar).
	st, resp = web.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": "Kuda-Lari!Pagi42", "display_name": "Turnstile QA",
		"turnstile_token": "sah-register",
	})
	expect(t, st, 200, "register token sah setelah penolakan", resp)

	// --- Siteverify 500 & timeout: fail-closed 503, OTP tidak terkirim ---
	for _, m := range []string{"500", "timeout"} {
		mode.Store(m)
		waCap.code = ""
		st, resp = web.do("POST", "/v1/auth/otp/request", map[string]any{
			"phone": phone2, "purpose": "login", "turnstile_token": "sah-otp",
		})
		expect(t, st, 503, "OTP siteverify "+m, resp)
		assertNoSecret("OTP siteverify "+m, resp)
		if waCap.code != "" {
			t.Fatalf("OTP terkirim padahal siteverify %s (harus fail-closed)", m)
		}
		st, resp = web.do("POST", "/v1/auth/register", map[string]any{
			"email":    "turnstile-" + m + "-" + stamp + "@qa.id",
			"password": "Kuda-Lari!Pagi42", "display_name": "Turnstile QA",
			"turnstile_token": "sah-register",
		})
		expect(t, st, 503, "register siteverify "+m, resp)
	}
	mode.Store("ok")
	_ = sentCode

	// --- Circuit breaker biaya OTP global ---
	// Pasang cap persis pada jumlah kode 24 jam terakhir: permintaan
	// berikutnya (token sah sekalipun) harus ditolak 429 tanpa kirim.
	var issued int64
	if err := migPool.QueryRow(ctx,
		"SELECT count(*) FROM otp_codes WHERE created_at > now() - interval '24 hours'",
	).Scan(&issued); err != nil {
		t.Fatal(err)
	}
	otpSvc.DailyGlobalCap = issued
	waCap.code = ""
	st, resp = web.do("POST", "/v1/auth/otp/request", map[string]any{
		"phone": phone2, "purpose": "login", "turnstile_token": "sah-otp",
	})
	expect(t, st, 429, fmt.Sprintf("OTP cap global tercapai (cap=%d)", issued), resp)
	if waCap.code != "" {
		t.Fatal("OTP terkirim padahal cap global tercapai")
	}
	// Cap dilonggarkan satu: permintaan yang sama lolos lagi.
	otpSvc.DailyGlobalCap = issued + 1
	st, resp = web.do("POST", "/v1/auth/otp/request", map[string]any{
		"phone": phone2, "purpose": "login", "turnstile_token": "sah-otp",
	})
	expect(t, st, 200, "OTP di bawah cap global", resp)
	if waCap.code == "" {
		t.Fatal("OTP di bawah cap global harus terkirim")
	}
}
