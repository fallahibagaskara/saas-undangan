package httpapi

// Test alur gerbang Turnstile RSVP + ucapan + klaim gift-registry publik
// ujung-ke-ujung: router asli + PostgreSQL scratch + server siteverify
// PALSU. Membuktikan: token sah lolos RSVP+ucapan; tanpa token 403 dan
// tidak tercatat; action salah (termasuk token action satunya)
// ditolak; hostname salah ditolak; siteverify 500/timeout fail-closed
// 503; konfigurasi dinamis + halaman widget origin platform benar dan
// secret tidak bocor; snapshot terbitan memuat kode iframe/postMessage
// + validasi origin; mode nonaktif eksplisit tetap jalan tanpa token.
//
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER

import (
	"context"
	"encoding/json"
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
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/public"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

func TestPublicTurnstileFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Turnstile publik")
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
	workerPool, err := db.NewPool(ctx, workerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer workerPool.Close()

	// Siteverify palsu: token per action; hostname selalu host
	// platform (widget dirender di iframe origin platform) kecuali
	// token hostname-salah. Mode 500/timeout = gangguan upstream.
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
		actions := map[string]string{
			"sah-rsvp":     public.TurnstileActionRSVP,
			"sah-wish":     public.TurnstileActionWish,
			"sah-gift":     public.TurnstileActionGiftClaim,
			"sah-register": "register",
		}
		switch tok := r.PostForm.Get("response"); {
		case actions[tok] != "":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "app.platform.id", "action": actions[tok]})
		case tok == "hostname-salah":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "situs-lain.example", "action": public.TurnstileActionRSVP})
		case tok == "hostname-salah-gift":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true, "hostname": "situs-lain.example", "action": public.TurnstileActionGiftClaim})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": false, "error-codes": []string{"invalid-input-response"}})
		}
	}))
	defer siteverify.Close()

	fake := &fakeDuitku{}
	fakeSrv := httptest.NewServer(fake)
	defer fakeSrv.Close()
	dc := duitku.NewClient(fakeSrv.URL, testMerchantCode, testMerchantKey, nil)
	auditW := audit.New(apiPool, logger)
	sysAuditW := audit.New(workerPool, logger)
	paySvc := payments.NewService(apiPool, workerPool, dc, auditW, sysAuditW, logger,
		"https://contoh.invalid/callback", "https://contoh.invalid/kembali")

	const siteKey = "0x4AAAAAAAujiSiteKeyPublik"
	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		OTPPepper:         "pepper-khusus-turnstile-publik-123456",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:    "local",
		StorageLocalDir:  t.TempDir(),
		PublicBaseURL:    "https://app.platform.id",
		TurnstileSiteKey: siteKey,
	}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	verifier := &turnstile.Verifier{
		Secret:        turnstileTestSecret,
		Hostnames:     []string{"app.platform.id"},
		SiteverifyURL: siteverify.URL,
		Timeout:       100 * time.Millisecond,
	}
	handler := New(cfg, apiPool, Deps{
		OTP: otpSvc, Mail: &captureMail{}, Audit: auditW,
		Payments: paySvc, SystemPool: workerPool, Turnstile: verifier,
	}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	runTag := time.Now().Format("20060102150405")
	user1 := newFlowClient(t, ts)
	// Register juga di belakang gerbang yang sama (token action register).
	st, body := user1.do("POST", "/v1/auth/register", map[string]any{
		"email": "pubts-" + runTag + "@qa.id", "password": "Sore-Hujan!Kopi77",
		"display_name": "Pub TS QA", "turnstile_token": "sah-register",
	})
	expect(t, st, 200, "register token sah", body)

	ord := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ord.publicCode, "00", ord.amount)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, "299000", "00", "REF-"+ord.publicCode))
	expect(t, st, 200, "callback lunas", body)

	st, body = user1.do("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list invitations", body)
	var listOut struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &listOut); err != nil || len(listOut.Items) != 1 {
		t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
	}
	invID := listOut.Items[0].ID
	slug := "pub-ts-" + runTag
	st, body = user1.do("PUT", "/v1/invitations/"+invID, map[string]any{
		"title": "Turnstile Publik Test", "slug": slug,
	})
	expect(t, st, 200, "update meta", body)
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "brideFullName": "Sela Ayu Lestari",
		"groomName": "Dimas", "groomFullName": "Dimas Arya Pratama",
		"themeSlug": "siger-emas", "motionPreset": "lembut",
		"closingText": "Sampai jumpa di hari bahagia.",
		"events": []map[string]any{
			{"kind": "akad", "date": "2027-06-20", "time": "08:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta", "mapsUrl": "https://maps.google.com/?q=Melati"},
		},
		"accounts": []map[string]any{
			{"bank": "BCA", "holder": "Sela Ayu Lestari", "number": "1234567890"},
		},
	})
	expect(t, st, 200, "update data", body)
	// Dua barang gift-registry: satu untuk klaim ber-Turnstile, satu
	// untuk klaim mode nonaktif di akhir.
	var giftItems []string
	for _, nm := range []string{"Air Fryer 4L", "Set Piring Keramik"} {
		st, body = user1.do("POST", "/v1/invitations/"+invID+"/gift-registry", map[string]any{"name": nm})
		expect(t, st, 200, "buat item registry "+nm, body)
		var it struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &it); err != nil || it.ID == "" {
			t.Fatalf("respons item registry tidak valid: %v (%s)", err, body)
		}
		giftItems = append(giftItems, it.ID)
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish", body)

	anon := newFlowClient(t, ts)
	assertNoSecret := func(what string, b []byte) {
		t.Helper()
		if strings.Contains(string(b), turnstileTestSecret) {
			t.Fatalf("%s: secret Turnstile bocor ke respons: %s", what, b)
		}
	}

	// --- Snapshot terbitan: kode iframe/postMessage + validasi origin,
	// site key TIDAK dibakar, CSP frame-src memuat origin platform. ---
	st, hdr, body := anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 200, "GET /i/:slug", body)
	htmlStr := string(body)
	for _, want := range []string{
		"fetch('/v1/public/turnstile-config')",
		`data-turnstile-slot="public_rsvp"`,
		`data-turnstile-slot="public_wish"`,
		`data-turnstile-slot="public_gift_claim"`,
		"ev.origin!==tsState.origin",
		"saas-turnstile-reset",
		"turnstile_token",
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("snapshot tidak memuat %q", want)
		}
	}
	if strings.Contains(htmlStr, siteKey) {
		t.Errorf("site key terbakar ke snapshot — harus dinamis via konfigurasi/widget")
	}
	if csp := hdr.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self' https://app.platform.id https://www.youtube-nocookie.com") {
		t.Errorf("CSP /i/* frame-src salah: %q", csp)
	}

	// --- Konfigurasi dinamis + halaman widget ---
	st, hdr, body = anon.doFull("GET", public.TurnstileConfigPath, nil)
	expect(t, st, 200, "GET turnstile-config", body)
	assertNoSecret("turnstile-config", body)
	if strings.Contains(string(body), siteKey) {
		t.Errorf("site key tidak boleh ada di konfigurasi (hanya halaman widget): %s", body)
	}
	var cfgOut struct {
		Enabled        bool              `json:"enabled"`
		PlatformOrigin string            `json:"platform_origin"`
		Widgets        map[string]string `json:"widgets"`
	}
	if err := json.Unmarshal(body, &cfgOut); err != nil || !cfgOut.Enabled ||
		cfgOut.PlatformOrigin != "https://app.platform.id" ||
		cfgOut.Widgets[public.TurnstileActionRSVP] != "https://app.platform.id"+public.TurnstileWidgetPath+"?action=public_rsvp" ||
		cfgOut.Widgets[public.TurnstileActionWish] != "https://app.platform.id"+public.TurnstileWidgetPath+"?action=public_wish" ||
		cfgOut.Widgets[public.TurnstileActionGiftClaim] != "https://app.platform.id"+public.TurnstileWidgetPath+"?action=public_gift_claim" {
		t.Fatalf("konfigurasi Turnstile publik salah: %v (%s)", err, body)
	}

	st, hdr, body = anon.doFull("GET", public.TurnstileWidgetPath+"?action=public_rsvp", nil)
	expect(t, st, 200, "GET turnstile-widget", body)
	assertNoSecret("turnstile-widget", body)
	if !strings.Contains(string(body), siteKey) {
		t.Errorf("halaman widget harus memuat site key publik")
	}
	if got := hdr.Get("Content-Security-Policy"); got != public.TurnstileWidgetCSP {
		t.Errorf("CSP widget = %q, mau %q", got, public.TurnstileWidgetCSP)
	}
	if got := hdr.Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options widget = %q, mau kosong (embedding custom domain)", got)
	}
	st, _, body = anon.doFull("GET", public.TurnstileWidgetPath+"?action=otp_request", nil)
	expect(t, st, 400, "widget action otp_request ditolak", body)

	countRows := func(table string) int64 {
		var n int64
		if err := migPool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE invitation_id = $1", invID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// --- RSVP: tanpa token / action salah / hostname salah = 403,
	// tidak tercatat. Token sah = tercatat. ---
	for name, payload := range map[string]map[string]any{
		"tanpa token":    {"name": "Tamu Tanpa Token", "attendance": "attending", "guest_count": 2},
		"action salah":   {"name": "Tamu Action Salah", "attendance": "attending", "guest_count": 2, "turnstile_token": "sah-wish"},
		"hostname salah": {"name": "Tamu Host Salah", "attendance": "attending", "guest_count": 2, "turnstile_token": "hostname-salah"},
	} {
		st, body = anon.do("POST", "/v1/public/"+slug+"/rsvp", payload)
		expect(t, st, 403, "RSVP "+name, body)
		assertNoSecret("RSVP "+name, body)
	}
	if n := countRows("rsvps"); n != 0 {
		t.Fatalf("RSVP tercatat padahal Turnstile menolak: %d baris", n)
	}
	st, body = anon.do("POST", "/v1/public/"+slug+"/rsvp", map[string]any{
		"name": "Tamu Sah", "attendance": "attending", "guest_count": 2, "turnstile_token": "sah-rsvp",
	})
	expect(t, st, 200, "RSVP token sah", body)
	if n := countRows("rsvps"); n != 1 {
		t.Fatalf("RSVP token sah harus tercatat 1 baris, dapat %d", n)
	}

	// --- Ucapan: pola yang sama, action public_wish. ---
	for name, payload := range map[string]map[string]any{
		"tanpa token":  {"name": "Tamu Tanpa Token", "message": "Selamat!"},
		"action salah": {"name": "Tamu Action Salah", "message": "Selamat!", "turnstile_token": "sah-rsvp"},
	} {
		st, body = anon.do("POST", "/v1/public/"+slug+"/wishes", payload)
		expect(t, st, 403, "ucapan "+name, body)
		assertNoSecret("ucapan "+name, body)
	}
	if n := countRows("wishes"); n != 0 {
		t.Fatalf("ucapan tercatat padahal Turnstile menolak: %d baris", n)
	}
	st, body = anon.do("POST", "/v1/public/"+slug+"/wishes", map[string]any{
		"name": "Tamu Sah", "message": "Selamat menempuh hidup baru!", "turnstile_token": "sah-wish",
	})
	expect(t, st, 201, "ucapan token sah", body)
	if n := countRows("wishes"); n != 1 {
		t.Fatalf("ucapan token sah harus tercatat 1 baris, dapat %d", n)
	}

	// --- Klaim gift-registry: pola yang sama, action
	// public_gift_claim. Penolakan tidak boleh menandai barang. ---
	claimURL := "/v1/public/" + slug + "/gift-registry/" + giftItems[0] + "/claim"
	for name, payload := range map[string]map[string]any{
		"tanpa token":    {"name": "Tamu Tanpa Token"},
		"action salah":   {"name": "Tamu Action Salah", "turnstile_token": "sah-rsvp"},
		"hostname salah": {"name": "Tamu Host Salah", "turnstile_token": "hostname-salah-gift"},
	} {
		st, body = anon.do("POST", claimURL, payload)
		expect(t, st, 403, "klaim gift "+name, body)
		assertNoSecret("klaim gift "+name, body)
	}
	st, body = anon.do("GET", "/v1/public/"+slug+"/gift-registry", nil)
	expect(t, st, 200, "registry publik setelah klaim ditolak", body)
	if strings.Contains(string(body), `"claimed":true`) {
		t.Fatalf("barang tertandai diklaim padahal Turnstile menolak: %s", body)
	}
	st, body = anon.do("POST", claimURL, map[string]any{
		"name": "Tamu Sah", "turnstile_token": "sah-gift",
	})
	expect(t, st, 200, "klaim gift token sah", body)
	// Klaim kedua dengan token sah tetap 409 (sudah diklaim).
	st, body = anon.do("POST", claimURL, map[string]any{
		"name": "Tamu Lain", "turnstile_token": "sah-gift",
	})
	expect(t, st, 409, "klaim gift ganda token sah", body)

	// --- Siteverify 500 & timeout: fail-closed 503, tidak tercatat. ---
	for _, m := range []string{"500", "timeout"} {
		mode.Store(m)
		st, body = anon.do("POST", "/v1/public/"+slug+"/rsvp", map[string]any{
			"name": "Tamu Gangguan " + m, "attendance": "attending", "guest_count": 1, "turnstile_token": "sah-rsvp",
		})
		expect(t, st, 503, "RSVP siteverify "+m, body)
		assertNoSecret("RSVP siteverify "+m, body)
		st, body = anon.do("POST", "/v1/public/"+slug+"/wishes", map[string]any{
			"name": "Tamu Gangguan " + m, "message": "Selamat!", "turnstile_token": "sah-wish",
		})
		expect(t, st, 503, "ucapan siteverify "+m, body)
		assertNoSecret("ucapan siteverify "+m, body)
		st, body = anon.do("POST", "/v1/public/"+slug+"/gift-registry/"+giftItems[1]+"/claim", map[string]any{
			"name": "Tamu Gangguan " + m, "turnstile_token": "sah-gift",
		})
		expect(t, st, 503, "klaim gift siteverify "+m, body)
		assertNoSecret("klaim gift siteverify "+m, body)
	}
	mode.Store("ok")
	if n := countRows("rsvps"); n != 1 {
		t.Fatalf("RSVP gangguan siteverify tidak boleh tercatat: %d baris", n)
	}
	if n := countRows("wishes"); n != 1 {
		t.Fatalf("ucapan gangguan siteverify tidak boleh tercatat: %d baris", n)
	}

	// --- Mode nonaktif eksplisit (dev tanpa kunci): form jalan tanpa
	// token seperti sebelum fitur, konfigurasi enabled=false. ---
	cfgOff := cfg
	cfgOff.TurnstileSiteKey = ""
	handlerOff := New(cfgOff, apiPool, Deps{
		OTP: otpSvc, Mail: &captureMail{}, Audit: auditW,
		Payments: paySvc, SystemPool: workerPool,
	}, logger)
	tsOff := httptest.NewTLSServer(handlerOff)
	defer tsOff.Close()
	anonOff := newFlowClient(t, tsOff)
	st, body = anonOff.do("GET", public.TurnstileConfigPath, nil)
	expect(t, st, 200, "config nonaktif", body)
	if strings.TrimSpace(string(body)) != `{"enabled":false}` {
		t.Fatalf("config nonaktif = %s, mau {\"enabled\":false}", body)
	}
	st, body = anonOff.do("POST", "/v1/public/"+slug+"/rsvp", map[string]any{
		"name": "Tamu Mode Dev", "attendance": "declined", "guest_count": 1,
	})
	expect(t, st, 200, "RSVP mode nonaktif tanpa token", body)
	st, body = anonOff.do("POST", "/v1/public/"+slug+"/wishes", map[string]any{
		"name": "Tamu Mode Dev", "message": "Selamat!",
	})
	expect(t, st, 201, "ucapan mode nonaktif tanpa token", body)
	// Barang kedua belum terklaim (gangguan 503 di atas tidak
	// mencatat) dan mode nonaktif mengklaimnya tanpa token.
	st, body = anonOff.do("POST", "/v1/public/"+slug+"/gift-registry/"+giftItems[1]+"/claim", map[string]any{
		"name": "Tamu Mode Dev",
	})
	expect(t, st, 200, "klaim gift mode nonaktif tanpa token", body)
}
