package httpapi

// Test CSP per jalur (bug lapangan 2026-12-08): halaman undangan PUBLIK
// /i/:slug tersaji PUTIH POLOS tanpa gaya dan tombol "Buka Undangan" mati,
// sementara preview editor (srcdoc) tampil normal. Akar masalah:
// securityHeaders global memasang "Content-Security-Policy: default-src
// 'none'" + "X-Frame-Options: DENY" ke SEMUA respons termasuk /i/*, dan
// penyaji publik tidak menimpa CSP — browser memblokir <style>/<script>
// inline milik snapshot. Test ini membuktikan lewat router asli:
//   - /i/:slug terbitan membawa CSP publik yang mengizinkan persis sumber
//     daya yang dipakai snapshot (di-parse dari HTML terbitan itu sendiri);
//   - /v1/* dan /openapi.json tetap default-src 'none' + DENY.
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
	"net/url"
	"os"
	"regexp"
	"strings"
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
)

// ---------- unit: pemisahan header per jalur di middleware ----------

func TestSecurityHeadersPerJalur(t *testing.T) {
	const platformOrigin = "https://app.platform.id"
	cases := []struct {
		path    string
		wantCSP string
		wantXFO string
	}{
		{"/i/sela-dimas", publicInvitationCSPFor(platformOrigin), "SAMEORIGIN"},
		{"/i/sela-dimas/og.png", publicInvitationCSPFor(platformOrigin), "SAMEORIGIN"},
		// Halaman widget Turnstile: CSP ketatnya sendiri, TANPA
		// X-Frame-Options (di-iframe undangan custom domain).
		{public.TurnstileWidgetPath, public.TurnstileWidgetCSP, ""},
		{"/v1/me", apiCSP, "DENY"},
		{"/v1/public/sela-dimas/rsvp", apiCSP, "DENY"},
		{public.TurnstileConfigPath, apiCSP, "DENY"},
		{"/openapi.json", apiCSP, "DENY"},
		{"/healthz", apiCSP, "DENY"},
		{"/media/undangan/foto.png", apiCSP, "DENY"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		securityHeaders(platformOrigin)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Security-Policy"); got != c.wantCSP {
			t.Errorf("%s: CSP = %q, mau %q", c.path, got, c.wantCSP)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != c.wantXFO {
			t.Errorf("%s: X-Frame-Options = %q, mau %q", c.path, got, c.wantXFO)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q, mau nosniff", c.path, got)
		}
	}

	// frame-src /i/*: origin platform dinamis dari konfigurasi (bukan
	// hardcode), tetap youtube-nocookie, dan TIDAK memuat
	// challenges.cloudflare.com (itu hanya di halaman widget).
	policy := parseCSP(publicInvitationCSPFor(platformOrigin))
	frameSrc := cspSources(policy, "frame-src")
	for _, want := range []string{"'self'", platformOrigin, "https://www.youtube-nocookie.com"} {
		if !containsStr(frameSrc, want) {
			t.Errorf("frame-src %v tidak memuat %q", frameSrc, want)
		}
	}
	if containsStr(frameSrc, "https://challenges.cloudflare.com") {
		t.Errorf("frame-src /i/* tidak boleh memuat challenges.cloudflare.com: %v", frameSrc)
	}
	// Origin platform kosong (dev): frame-src 'self' + youtube saja.
	frameSrcDev := cspSources(parseCSP(publicInvitationCSPFor("")), "frame-src")
	if len(frameSrcDev) != 2 || frameSrcDev[0] != "'self'" ||
		frameSrcDev[1] != "https://www.youtube-nocookie.com" {
		t.Errorf("frame-src dev (origin kosong) = %v, mau ['self' youtube-nocookie]", frameSrcDev)
	}
	// CSP halaman widget: script/frame hanya challenges.cloudflare.com
	// (+ inline), frame-ancestors mengizinkan embedding https.
	widgetPolicy := parseCSP(public.TurnstileWidgetCSP)
	if got := cspSources(widgetPolicy, "frame-src"); len(got) != 1 || got[0] != "https://challenges.cloudflare.com" {
		t.Errorf("widget frame-src = %v, mau hanya challenges.cloudflare.com", got)
	}
	if fa := widgetPolicy["frame-ancestors"]; !containsStr(fa, "https:") {
		t.Errorf("widget frame-ancestors = %v, mau memuat https: (custom domain)", fa)
	}
}

// ---------- parser CSP minimal untuk uji silang snapshot ----------

// parseCSP memecah header CSP menjadi peta direktif -> daftar sumber.
func parseCSP(h string) map[string][]string {
	out := map[string][]string{}
	for _, part := range strings.Split(h, ";") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		out[fields[0]] = fields[1:]
	}
	return out
}

// cspSources mengembalikan sumber efektif satu direktif (jatuh ke
// default-src sesuai semantik CSP bila direktif tidak dinyatakan).
func cspSources(policy map[string][]string, directive string) []string {
	if s, ok := policy[directive]; ok {
		return s
	}
	return policy["default-src"]
}

// cspAllowsURL menilai apakah satu URL sumber daya (relatif = same-origin,
// atau absolut) diizinkan oleh daftar sumber CSP.
func cspAllowsURL(sources []string, selfOrigin, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for _, s := range sources {
		switch {
		case s == "'self'":
			if u.Host == "" {
				return true
			}
			if o, err := url.Parse(selfOrigin); err == nil && u.Scheme == o.Scheme && u.Host == o.Host {
				return true
			}
		case s == "*":
			return true
		case strings.HasSuffix(s, ":"): // sumber skema, mis. "https:"
			if u.Scheme == strings.TrimSuffix(s, ":") {
				return true
			}
		case strings.Contains(s, "://"): // sumber host, mis. "https://www.youtube-nocookie.com"
			if su, err := url.Parse(s); err == nil && u.Scheme == su.Scheme && u.Host == su.Host {
				return true
			}
		}
	}
	return false
}

var (
	reScriptInline = regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	reStyleBlock   = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	reStyleAttr    = regexp.MustCompile(`\sstyle="`)
	reImgSrc       = regexp.MustCompile(`<img[^>]+src="([^"]+)"`)
	reAudioSrc     = regexp.MustCompile(`<audio[^>]+src="([^"]+)"`)
	reSourceSrc    = regexp.MustCompile(`<source[^>]+src="([^"]+)"`)
	reVideoDataSrc = regexp.MustCompile(`data-video-src="([^"]+)"`)
	reIframeSrc    = regexp.MustCompile(`<iframe[^>]+src="([^"]+)"`)
)

// assertSnapshotDiizinkanCSP mem-parse snapshot HTML terbitan dan memastikan
// CSP yang menyertainya TIDAK memblokir satu pun sumber daya yang benar-benar
// dipakai snapshot: script & style inline, gambar/media (termasuk musicUrl
// https eksternal), iframe embed, iframe widget Turnstile yang disisipkan
// JS dari konfigurasi dinamis, dan fetch ke API publik.
func assertSnapshotDiizinkanCSP(t *testing.T, htmlStr, csp, selfOrigin, platformOrigin string) {
	t.Helper()
	policy := parseCSP(csp)

	// Script inline: snapshot WAJIB punya (tombol Buka Undangan, RSVP, ...)
	// — bila tidak ada, uji ini hampa dan harus gagal.
	scripts := reScriptInline.FindAllStringSubmatch(htmlStr, -1)
	if len(scripts) == 0 {
		t.Fatalf("snapshot tidak memuat <script> inline — uji CSP hampa")
	}
	if !containsStr(cspSources(policy, "script-src"), "'unsafe-inline'") {
		t.Errorf("script inline snapshot (%d blok) DIBLOKIR CSP: script-src=%v", len(scripts), cspSources(policy, "script-src"))
	}
	// Style inline: <style> + atribut style= di seluruh template.
	if len(reStyleBlock.FindAllString(htmlStr, -1)) == 0 || !reStyleAttr.MatchString(htmlStr) {
		t.Fatalf("snapshot tidak memuat <style>/atribut style — uji CSP hampa")
	}
	if !containsStr(cspSources(policy, "style-src"), "'unsafe-inline'") {
		t.Errorf("style inline snapshot DIBLOKIR CSP: style-src=%v", cspSources(policy, "style-src"))
	}
	// Gambar: semua <img src> harus lolos img-src.
	for _, m := range reImgSrc.FindAllStringSubmatch(htmlStr, -1) {
		if !cspAllowsURL(cspSources(policy, "img-src"), selfOrigin, m[1]) {
			t.Errorf("img %q DIBLOKIR CSP: img-src=%v", m[1], cspSources(policy, "img-src"))
		}
	}
	// Media: <audio src> (musicUrl), <source src> (video cover), dan
	// data-video-src (video section yang diputar saat diklik).
	mediaURLs := []string{}
	for _, re := range []*regexp.Regexp{reAudioSrc, reSourceSrc, reVideoDataSrc} {
		for _, m := range re.FindAllStringSubmatch(htmlStr, -1) {
			mediaURLs = append(mediaURLs, m[1])
		}
	}
	if len(mediaURLs) == 0 {
		t.Fatalf("snapshot tidak memuat URL media — uji media-src hampa (musicUrl harus ter-render)")
	}
	for _, u := range mediaURLs {
		if !cspAllowsURL(cspSources(policy, "media-src"), selfOrigin, u) {
			t.Errorf("media %q DIBLOKIR CSP: media-src=%v", u, cspSources(policy, "media-src"))
		}
	}
	// Iframe: embed livestream harus lolos frame-src.
	frames := reIframeSrc.FindAllStringSubmatch(htmlStr, -1)
	if len(frames) == 0 {
		t.Fatalf("snapshot tidak memuat <iframe> — uji frame-src hampa (section livestream harus ter-render)")
	}
	for _, m := range frames {
		if !cspAllowsURL(cspSources(policy, "frame-src"), selfOrigin, m[1]) {
			t.Errorf("iframe %q DIBLOKIR CSP: frame-src=%v", m[1], cspSources(policy, "frame-src"))
		}
	}
	// fetch() skrip snapshot hanya menuju API publik same-origin.
	if !strings.Contains(htmlStr, "/v1/public/") {
		t.Fatalf("snapshot tidak memuat panggilan /v1/public/ — uji connect-src hampa")
	}
	if !cspAllowsURL(cspSources(policy, "connect-src"), selfOrigin, "/v1/public/slug/rsvp") {
		t.Errorf("fetch API publik DIBLOKIR CSP: connect-src=%v", cspSources(policy, "connect-src"))
	}
	// Turnstile RSVP/ucapan (backlog B-2): snapshot TIDAK memuat site
	// key/widget langsung — skrip mengambil konfigurasi dinamis
	// same-origin, menyisipkan iframe widget origin platform, dan
	// memvalidasi origin postMessage. Ketiganya wajib ada di snapshot
	// terbitan dan lolos CSP yang menyertainya.
	for _, want := range []string{
		"fetch('/v1/public/turnstile-config')",
		`data-turnstile-slot="public_rsvp"`,
		`data-turnstile-slot="public_wish"`,
		"ev.origin!==tsState.origin", // validasi origin postMessage
		"saas-turnstile-reset",       // reset token setelah submit
		"turnstile_token",
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("snapshot tidak memuat %q — kode Turnstile publik hilang", want)
		}
	}
	if strings.Contains(htmlStr, "challenges.cloudflare.com") {
		t.Errorf("snapshot tidak boleh memuat challenges.cloudflare.com langsung — widget hanya di iframe origin platform")
	}
	if !cspAllowsURL(cspSources(policy, "connect-src"), selfOrigin, public.TurnstileConfigPath) {
		t.Errorf("fetch konfigurasi Turnstile DIBLOKIR CSP: connect-src=%v", cspSources(policy, "connect-src"))
	}
	// Iframe widget yang disisipkan JS menunjuk URL absolut origin
	// platform dari konfigurasi server — frame-src wajib mengizinkannya
	// (ini yang membuat widget jalan di subdomain tenant/custom domain).
	widgetURL := platformOrigin + public.TurnstileWidgetPath + "?action=" + public.TurnstileActionRSVP
	if !cspAllowsURL(cspSources(policy, "frame-src"), selfOrigin, widgetURL) {
		t.Errorf("iframe widget %q DIBLOKIR CSP: frame-src=%v", widgetURL, cspSources(policy, "frame-src"))
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// ---------- alur penuh lewat router asli ----------

func TestPublicInvitationCSPFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur CSP")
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

	fake := &fakeDuitku{}
	fakeSrv := httptest.NewServer(fake)
	defer fakeSrv.Close()
	dc := duitku.NewClient(fakeSrv.URL, testMerchantCode, testMerchantKey, nil)
	auditW := audit.New(apiPool, logger)
	sysAuditW := audit.New(workerPool, logger)
	paySvc := payments.NewService(apiPool, workerPool, dc, auditW, sysAuditW, logger,
		"https://contoh.invalid/callback", "https://contoh.invalid/kembali")

	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		OTPPepper:         "pepper-khusus-csp-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:   "local",
		StorageLocalDir: t.TempDir(),
		PublicBaseURL:   "https://contoh.invalid",
	}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: &captureMail{}, Audit: auditW, Payments: paySvc, SystemPool: workerPool}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	runTag := time.Now().Format("20060102150405")
	user1 := newFlowClient(t, ts)
	fx.register(user1, "csp1-"+runTag+"@qa.id")

	// Order tingkat-2 lunas -> undangan otomatis (livestream = fitur tingkat-2).
	ord := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ord.publicCode, "00", ord.amount)
	st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, "299000", "00", "REF-"+ord.publicCode))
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

	slug := "csp-test-" + runTag
	st, body = user1.do("PUT", "/v1/invitations/"+invID, map[string]any{
		"title": "CSP Test", "slug": slug,
	})
	expect(t, st, 200, "update meta", body)

	// Data dengan musicUrl https EKSTERNAL (sah menurut skema ^https://) —
	// inilah yang memaksa media-src mengizinkan https, bukan hanya 'self'.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "brideFullName": "Sela Ayu Lestari",
		"groomName": "Dimas", "groomFullName": "Dimas Arya Pratama",
		"musicUrl":  "https://musik.contoh.invalid/lagu.mp3",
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

	// Satu aset galeri (gambar /media/ same-origin).
	st, body = user1.do("POST", "/v1/media", map[string]any{
		"invitation_id": invID, "content_type": "image/png", "size_bytes": len(png1x1),
	})
	expect(t, st, 200, "reserve media", body)
	var reserve struct {
		AssetID string `json:"asset_id"`
	}
	if err := json.Unmarshal(body, &reserve); err != nil || reserve.AssetID == "" {
		t.Fatalf("reserve media tidak valid: %v (%s)", err, body)
	}
	st, body = user1.doMultipart("/v1/media/"+reserve.AssetID+"/upload", png1x1)
	expect(t, st, 200, "upload lokal", body)
	st, body = user1.do("POST", "/v1/media/"+reserve.AssetID+"/confirm", map[string]any{})
	expect(t, st, 200, "confirm media", body)

	// Sections: galeri berisi aset + section livestream YouTube.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/sections", nil)
	expect(t, st, 200, "get sections", body)
	var secsOut struct {
		Items []struct {
			Type    string          `json:"type"`
			Variant string          `json:"variant"`
			Enabled bool            `json:"enabled"`
			Config  json.RawMessage `json:"config"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &secsOut); err != nil || len(secsOut.Items) == 0 {
		t.Fatalf("sections default tidak valid: %v (%s)", err, body)
	}
	type secIn struct {
		Type    string          `json:"type"`
		Variant string          `json:"variant"`
		Enabled bool            `json:"enabled"`
		Config  json.RawMessage `json:"config"`
	}
	newSecs := make([]secIn, 0, len(secsOut.Items)+1)
	for _, s := range secsOut.Items {
		cfgSec := s.Config
		if s.Type == "gallery" {
			cfgSec = json.RawMessage(`{"layout":"grid","assetIds":["` + reserve.AssetID + `"]}`)
		}
		newSecs = append(newSecs, secIn{Type: s.Type, Variant: s.Variant, Enabled: s.Enabled, Config: cfgSec})
	}
	newSecs = append(newSecs, secIn{Type: "livestream", Variant: "default", Enabled: true,
		Config: json.RawMessage(`{"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ","title":"Live Streaming"}`)})
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": newSecs})
	expect(t, st, 200, "update sections", body)

	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish", body)

	// --- Bukti header aktual per jalur (tercatat di log uji) ---
	anon := newFlowClient(t, ts)
	st, hdr, body := anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 200, "GET /i/:slug", body)
	htmlStr := string(body)
	t.Logf("AKTUAL /i/%s  CSP=%q XFO=%q", slug, hdr.Get("Content-Security-Policy"), hdr.Get("X-Frame-Options"))

	st, hdrAPI, body := user1.doFull("GET", "/v1/me", nil)
	expect(t, st, 200, "GET /v1/me", body)
	t.Logf("AKTUAL /v1/me  CSP=%q XFO=%q", hdrAPI.Get("Content-Security-Policy"), hdrAPI.Get("X-Frame-Options"))

	st, hdrOA, _ := anon.doFull("GET", "/openapi.json", nil)
	expect(t, st, 200, "GET /openapi.json", nil)
	t.Logf("AKTUAL /openapi.json  CSP=%q XFO=%q", hdrOA.Get("Content-Security-Policy"), hdrOA.Get("X-Frame-Options"))

	// --- Aseri kebijakan ---
	// API tetap terkunci penuh.
	if got := hdrAPI.Get("Content-Security-Policy"); got != apiCSP {
		t.Errorf("/v1/me CSP = %q, mau tetap %q", got, apiCSP)
	}
	if got := hdrAPI.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("/v1/me X-Frame-Options = %q, mau DENY", got)
	}
	if got := hdrOA.Get("Content-Security-Policy"); got != apiCSP {
		t.Errorf("/openapi.json CSP = %q, mau tetap %q", got, apiCSP)
	}
	// Halaman publik: BUKAN lagi kebijakan API.
	pubCSP := hdr.Get("Content-Security-Policy")
	if pubCSP == apiCSP {
		t.Fatalf("/i/:slug masih membawa CSP API %q — snapshot pasti polos (bug 2026-12-08)", pubCSP)
	}
	if got := hdr.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("/i/:slug X-Frame-Options = %q, mau SAMEORIGIN", got)
	}
	policy := parseCSP(pubCSP)
	if fa := policy["frame-ancestors"]; !containsStr(fa, "'self'") || containsStr(fa, "'none'") {
		t.Errorf("/i/:slug frame-ancestors = %v, mau 'self' (bukan 'none')", fa)
	}
	// Snapshot yang benar-benar tersaji harus lolos CSP-nya sendiri.
	// Origin platform = PUBLIC_BASE_URL konfigurasi test di atas.
	assertSnapshotDiizinkanCSP(t, htmlStr, pubCSP, ts.URL, cfg.PublicBaseURL)
}
