package httpapi

// Test alur Invitations ujung-ke-ujung (sprint Invitations):
// order lunas -> undangan otomatis dibuat & tertaut -> isi data/section ->
// media reserve/upload/confirm -> publish -> snapshot tersaji + personalisasi
// token -> RSVP upsert anti-ganda -> ucapan masuk Review -> moderasi ->
// suspend -> snapshot tidak tersaji -> resume -> tersaji lagi.
//
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER
// menunjuk DB scratch (saas_undangan_fix).

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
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
)

// png1x1 adalah PNG 1x1 valid (magic bytes benar) untuk uji upload media.
var png1x1 = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

// doFull seperti flowClient.do tetapi mengembalikan header juga.
func (c *flowClient) doFull(method, path string, body any) (int, http.Header, []byte) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

// doMultipart mengunggah satu file ke endpoint multipart media lokal.
func (c *flowClient) doMultipart(path string, data []byte) (int, []byte) {
	c.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "foto.png")
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		c.t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, c.base+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func TestInvitationsFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Invitations")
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
		OTPPepper:         "pepper-khusus-inv-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:   "local",
		StorageLocalDir: t.TempDir(),
		PublicBaseURL:   "https://contoh.invalid",
	}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	mailCap := &captureMail{}
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: mailCap, Audit: auditW, Payments: paySvc, SystemPool: workerPool}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	runTag := time.Now().Format("20060102150405")
	user1 := newFlowClient(t, ts)
	user2 := newFlowClient(t, ts)
	fx.register(user1, "inv1-"+runTag+"@qa.id")
	fx.register(user2, "inv2-"+runTag+"@qa.id")

	// --- order tingkat-2 lunas -> undangan otomatis ---
	ord := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ord.publicCode, "00", ord.amount)
	st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, "299000", "00", "REF-"+ord.publicCode))
	expect(t, st, 200, "callback lunas", body)
	if got := fx.orderStatus(ord.publicCode); got != "fulfilled" {
		t.Fatalf("order harus fulfilled, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM orders WHERE id = $1 AND invitation_id IS NOT NULL", ord.id); n != 1 {
		t.Fatalf("orders.invitation_id harus tertaut setelah fulfillment")
	}
	if n := fx.sqlOne("SELECT count(*) FROM invitations WHERE order_id = $1", ord.id); n != 1 {
		t.Fatalf("harus ada tepat 1 undangan untuk order, dapat %d", n)
	}

	// --- daftar undangan owner ---
	st, body = user1.do("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list invitations", body)
	var listOut struct {
		Items []struct {
			ID     string `json:"id"`
			Slug   string `json:"slug"`
			Status string `json:"status"`
		} `json:"items"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(body, &listOut); err != nil || len(listOut.Items) != 1 {
		t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
	}
	invID := listOut.Items[0].ID
	if listOut.Items[0].Status != "draft" {
		t.Fatalf("undangan baru harus draft, dapat %s", listOut.Items[0].Status)
	}

	// --- IDOR: user2 tidak melihat undangan user1 ---
	st, body = user2.do("GET", "/v1/invitations/"+invID, nil)
	expect(t, st, 404, "IDOR get invitation", body)
	st, body = user2.do("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list user2", body)
	if strings.Contains(string(body), invID) {
		t.Fatalf("list user2 tidak boleh memuat undangan user1")
	}

	// --- slug + data ---
	slug := "sela-dimas-" + runTag
	st, body = user1.do("PUT", "/v1/invitations/"+invID, map[string]any{
		"title": "Sela & Dimas", "slug": slug,
	})
	expect(t, st, 200, "update meta", body)

	// --- PATCH meta parsial (QA-RND-01) ---
	// Ganti slug saja: judul lama dipertahankan.
	slug2 := "sela-dimas-patch-" + runTag
	st, body = user1.do("PATCH", "/v1/invitations/"+invID, map[string]any{"slug": slug2})
	expect(t, st, 200, "PATCH slug saja", body)
	var metaOut struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(body, &metaOut); err != nil || metaOut.Slug != slug2 || metaOut.Title != "Sela & Dimas" {
		t.Fatalf("PATCH slug saja harus ubah slug & pertahankan title: %v (%s)", err, body)
	}
	slug = slug2 // sisa alur memakai slug baru
	// Ganti judul saja: slug dipertahankan.
	st, body = user1.do("PATCH", "/v1/invitations/"+invID, map[string]any{"title": "Sela & Dimas — Baru"})
	expect(t, st, 200, "PATCH title saja", body)
	if err := json.Unmarshal(body, &metaOut); err != nil || metaOut.Slug != slug2 || metaOut.Title != "Sela & Dimas — Baru" {
		t.Fatalf("PATCH title saja harus ubah title & pertahankan slug: %v (%s)", err, body)
	}
	// Judul kosong ditolak 422 (validasi huma minLength).
	st, body = user1.do("PATCH", "/v1/invitations/"+invID, map[string]any{"title": ""})
	if st != 422 {
		t.Fatalf("PATCH title kosong harus 422, dapat %d: %s", st, body)
	}
	// Slug terlarang ditolak — errStatus memetakan "tidak tersedia" ke 404
	// (konvensi yang sama berlaku untuk PUT; bukan cacat PATCH).
	st, body = user1.do("PATCH", "/v1/invitations/"+invID, map[string]any{"slug": "admin"})
	if st != 404 {
		t.Fatalf("PATCH slug terlarang harus 404, dapat %d: %s", st, body)
	}
	// Body kosong = no-op, undangan saat ini dikembalikan.
	st, body = user1.do("PATCH", "/v1/invitations/"+invID, map[string]any{})
	expect(t, st, 200, "PATCH body kosong", body)
	if err := json.Unmarshal(body, &metaOut); err != nil || metaOut.Slug != slug2 {
		t.Fatalf("PATCH body kosong harus kembalikan undangan saat ini: %v (%s)", err, body)
	}
	// IDOR: user2 tidak boleh PATCH undangan user1.
	st, body = user2.do("PATCH", "/v1/invitations/"+invID, map[string]any{"slug": "coba-ambil-alih"})
	expect(t, st, 404, "IDOR PATCH invitation", body)

	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "brideFullName": "Sela Ayu Lestari",
		"brideParents": "Bapak Hartono & Ibu Hartini",
		"groomName":    "Dimas", "groomFullName": "Dimas Arya Pratama",
		"groomParents": "Bapak Wijaya & Ibu Wijayanti",
		"quote":        "Dua hati, satu tujuan.", "closingText": "Sampai jumpa di hari bahagia.",
		"themeSlug": "siger-emas", "motionPreset": "lembut",
		"events": []map[string]any{
			{"kind": "akad", "date": "2027-06-20", "time": "08:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta", "mapsUrl": "https://maps.google.com/?q=Melati"},
			{"kind": "resepsi", "date": "2027-06-20", "time": "11:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta"},
		},
		"accounts": []map[string]any{
			{"bank": "BCA", "holder": "Sela Ayu Lestari", "number": "1234567890"},
		},
	})
	expect(t, st, 200, "update data", body)
	// Data tidak valid (URL non-https) harus ditolak skema.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "groomName": "Dimas", "musicUrl": "http://tidak-aman.invalid/lagu.mp3",
	})
	if st == 200 {
		t.Fatalf("musicUrl http:// harus ditolak, dapat 200: %s", body)
	}

	// --- media: reserve -> upload lokal -> confirm ---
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
	if !strings.Contains(string(body), `"status":"ready"`) {
		t.Fatalf("aset harus ready setelah confirm: %s", body)
	}

	// --- QA-EDT-02: daftar tema dari DB ---
	st, body = user1.do("GET", "/v1/themes", nil)
	expect(t, st, 200, "list themes", body)
	if !strings.Contains(string(body), `"slug":"arunika"`) || !strings.Contains(string(body), `"slug":"siger-emas"`) {
		t.Fatalf("themes harus memuat arunika + siger-emas: %s", body)
	}
	// Tanpa sesi -> 401.
	st, body = newFlowClient(t, ts).do("GET", "/v1/themes", nil)
	expect(t, st, 401, "list themes tanpa sesi", body)

	// --- QA-EDT-03: daftar media per undangan ---
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/media", nil)
	expect(t, st, 200, "list media undangan", body)
	var mediaOut struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(body, &mediaOut); err != nil || mediaOut.Total != 1 || mediaOut.Items[0].ID != reserve.AssetID || mediaOut.Items[0].Status != "ready" {
		t.Fatalf("list media harus memuat 1 aset ready: %v (%s)", err, body)
	}
	st, body = user2.do("GET", "/v1/invitations/"+invID+"/media", nil)
	expect(t, st, 404, "IDOR list media", body)

	// --- QA-BLAST-01 (pola yang sama): total daftar media = jumlah keseluruhan ---
	// Tambah aset kedua, lalu list dengan limit=1 -> 1 item tapi total=2.
	st, body = user1.do("POST", "/v1/media", map[string]any{
		"invitation_id": invID, "content_type": "image/png", "size_bytes": len(png1x1),
	})
	expect(t, st, 200, "reserve media kedua", body)
	var reserve2 struct {
		AssetID string `json:"asset_id"`
	}
	if err := json.Unmarshal(body, &reserve2); err != nil || reserve2.AssetID == "" {
		t.Fatalf("reserve media kedua tidak valid: %v (%s)", err, body)
	}
	st, body = user1.doMultipart("/v1/media/"+reserve2.AssetID+"/upload", png1x1)
	expect(t, st, 200, "upload lokal kedua", body)
	st, body = user1.do("POST", "/v1/media/"+reserve2.AssetID+"/confirm", map[string]any{})
	expect(t, st, 200, "confirm media kedua", body)
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/media?limit=1", nil)
	expect(t, st, 200, "list media limit=1", body)
	if err := json.Unmarshal(body, &mediaOut); err != nil || len(mediaOut.Items) != 1 || mediaOut.Total != 2 {
		t.Fatalf("list media limit=1 harus 1 item + total=2: %v (%s)", err, body)
	}

	// --- sections: default + galeri berisi aset + karakter ---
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
	if err := json.Unmarshal(body, &secsOut); err != nil || len(secsOut.Items) != 9 {
		t.Fatalf("sections default harus 9: %v (%s)", err, body)
	}
	type secIn struct {
		Type    string          `json:"type"`
		Variant string          `json:"variant"`
		Enabled bool            `json:"enabled"`
		Config  json.RawMessage `json:"config"`
	}
	newSecs := make([]secIn, 0, 11)
	for _, s := range secsOut.Items {
		cfg := s.Config
		if s.Type == "gallery" {
			cfg = json.RawMessage(`{"layout":"grid","assetIds":["` + reserve.AssetID + `"]}`)
		}
		newSecs = append(newSecs, secIn{Type: s.Type, Variant: s.Variant, Enabled: s.Enabled, Config: cfg})
	}
	newSecs = append(newSecs,
		secIn{Type: "character", Variant: "default", Enabled: true, Config: json.RawMessage(`{"pose":"sembah","size":"sedang","position":"tengah"}`)},
		secIn{Type: "story", Variant: "default", Enabled: true, Config: json.RawMessage(`{"entries":[{"year":"2020","title":"Pertama Bertemu","text":"Di sebuah kedai kopi kecil."}]}`)},
	)
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": newSecs})
	expect(t, st, 200, "update sections", body)

	// --- Fase A (Atur Tampilan): display + eyebrow/heading + duplikat ---
	// Tema undangan saat ini arunika (data bawaan fulfillment) yang TIDAK
	// mendefinisikan swatch: accent "tema" sah, accent "sogan" ditolak.
	faseA := make([]secIn, 0, len(newSecs)+1)
	for _, s := range newSecs {
		cfg := s.Config
		if s.Type == "couple" {
			cfg = json.RawMessage(`{"showParents":true,"layout":"potret","eyebrow":"Mempelai","heading":"Dua Hati, Satu Tujuan","display":{"align":"tengah","spacing":"longgar","accent":"tema","surface":"kartu","ornament":"ringan"}}`)
		}
		faseA = append(faseA, secIn{Type: s.Type, Variant: s.Variant, Enabled: s.Enabled, Config: cfg})
	}
	// Duplikat tipe yang sama (galeri kedua, isi & display berbeda).
	faseA = append(faseA, secIn{Type: "gallery", Variant: "default", Enabled: true, Config: json.RawMessage(`{"layout":"grid","assetIds":[],"display":{"ornament":"penuh"}}`)})
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": faseA})
	expect(t, st, 200, "update sections Fase A (display + duplikat)", body)
	// display tersimpan apa adanya (dibaca kembali utuh — pemeriksaan
	// struktural karena jsonb menormalisasi teks config).
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/sections", nil)
	expect(t, st, 200, "get sections Fase A", body)
	var faseAOut struct {
		Items []struct {
			Type   string          `json:"type"`
			Config json.RawMessage `json:"config"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &faseAOut); err != nil {
		t.Fatalf("get sections Fase A tidak valid: %v (%s)", err, body)
	}
	galleryCount := 0
	coupleOK := false
	for _, it := range faseAOut.Items {
		if it.Type == "gallery" {
			galleryCount++
		}
		if it.Type == "couple" {
			var cfg struct {
				Heading string `json:"heading"`
				Display struct {
					Accent  string `json:"accent"`
					Surface string `json:"surface"`
				} `json:"display"`
			}
			if err := json.Unmarshal(it.Config, &cfg); err == nil &&
				cfg.Heading == "Dua Hati, Satu Tujuan" && cfg.Display.Accent == "tema" && cfg.Display.Surface == "kartu" {
				coupleOK = true
			}
		}
	}
	if galleryCount != 2 {
		t.Fatalf("duplikat galeri harus tersimpan (2 galeri), dapat %d", galleryCount)
	}
	if !coupleOK {
		t.Fatalf("display/heading couple harus tersimpan apa adanya: %s", body)
	}
	// Accent merujuk swatch yang tidak didefinisikan tema -> 400.
	badAccent := make([]secIn, 0, len(faseA))
	for _, s := range faseA {
		cfg := s.Config
		if s.Type == "couple" {
			cfg = json.RawMessage(`{"showParents":true,"layout":"potret","display":{"accent":"sogan"}}`)
		}
		badAccent = append(badAccent, secIn{Type: s.Type, Variant: s.Variant, Enabled: s.Enabled, Config: cfg})
	}
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": badAccent})
	expect(t, st, 400, "accent di luar swatch tema harus ditolak", body)
	// Hex bebas sebagai accent -> ditolak skema (400).
	hexAccent := make([]secIn, 0, len(faseA))
	for _, s := range faseA {
		cfg := s.Config
		if s.Type == "couple" {
			cfg = json.RawMessage(`{"showParents":true,"layout":"potret","display":{"accent":"#7A4A2B"}}`)
		}
		hexAccent = append(hexAccent, secIn{Type: s.Type, Variant: s.Variant, Enabled: s.Enabled, Config: cfg})
	}
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": hexAccent})
	expect(t, st, 400, "accent hex bebas harus ditolak", body)
	// Pulihkan daftar section persis seperti sebelum blok Fase A.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": newSecs})
	expect(t, st, 200, "pulihkan sections pasca Fase A", body)

	// --- publish ---
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish", body)
	var pub struct {
		Version   int `json:"version"`
		HTMLBytes int `json:"html_bytes"`
	}
	if err := json.Unmarshal(body, &pub); err != nil || pub.Version != 1 {
		t.Fatalf("publish tidak valid: %v (%s)", err, body)
	}
	if pub.HTMLBytes <= 0 || pub.HTMLBytes > 150*1024 {
		t.Fatalf("ukuran snapshot di luar kewajaran: %d byte", pub.HTMLBytes)
	}
	t.Logf("snapshot HTML: %d byte", pub.HTMLBytes)

	// --- QA-EDT-01 (regresi): rollback v1 setelah publish v2 ---
	anon := newFlowClient(t, ts)
	// Data v1: resepsi tanpa mapsUrl + musicUrl tak pernah diisi (persis
	// reproduksi Nadia). Ubah kutipan + kirim musicUrl/mapsUrl "" eksplisit
	// (form dashboard yang dikosongkan) -> PUT harus 200 karena normalisasi
	// "" ≡ field tidak ada; publish v2; rollback v1 -> 200 + snapshot
	// kembali ke kutipan v1.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "brideFullName": "Sela Ayu Lestari",
		"groomName": "Dimas", "groomFullName": "Dimas Arya Pratama",
		"quote": "Kutipan baru v2.", "closingText": "Sampai jumpa di hari bahagia.",
		"musicUrl": "", "themeSlug": "siger-emas", "motionPreset": "lembut",
		"events": []map[string]any{
			{"kind": "akad", "date": "2027-06-20", "time": "08:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta", "mapsUrl": "https://maps.google.com/?q=Melati"},
			{"kind": "resepsi", "date": "2027-06-20", "time": "11:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta", "mapsUrl": ""},
		},
	})
	expect(t, st, 200, "update data v2 (URL kosong eksplisit)", body)
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/data", nil)
	expect(t, st, 200, "get data v2", body)
	var dataMap map[string]any
	if err := json.Unmarshal(body, &dataMap); err != nil {
		t.Fatalf("get data tidak valid: %v (%s)", err, body)
	}
	if _, ok := dataMap["musicUrl"]; ok {
		t.Fatalf("musicUrl kosong harus dinormalisasi (key dihapus), data: %s", body)
	}
	evs, _ := dataMap["events"].([]any)
	if len(evs) != 2 {
		t.Fatalf("events harus 2: %s", body)
	}
	if _, ok := evs[1].(map[string]any)["mapsUrl"]; ok {
		t.Fatalf("mapsUrl kosong resepsi harus dinormalisasi (key dihapus), data: %s", body)
	}
	if _, ok := evs[0].(map[string]any)["mapsUrl"]; !ok {
		t.Fatalf("mapsUrl akad (https) harus dipertahankan: %s", body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish v2", body)
	if err := json.Unmarshal(body, &pub); err != nil || pub.Version != 2 {
		t.Fatalf("publish v2 harus version 2: %v (%s)", err, body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/versions/1/rollback", map[string]any{})
	expect(t, st, 200, "rollback ke v1", body)
	if err := json.Unmarshal(body, &pub); err != nil || pub.Version != 3 {
		t.Fatalf("rollback harus publish versi baru (3): %v (%s)", err, body)
	}
	st, _, body = anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 200, "GET /i/:slug setelah rollback", body)
	if !strings.Contains(string(body), "Dua hati, satu tujuan.") {
		t.Fatalf("snapshot setelah rollback harus kembali ke kutipan v1")
	}
	if strings.Contains(string(body), "Kutipan baru v2.") {
		t.Fatalf("snapshot setelah rollback TIDAK boleh memuat kutipan v2")
	}

	// --- snapshot tersaji publik ---
	st, hdr, body := anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 200, "GET /i/:slug", body)
	if !strings.Contains(string(body), "Sela") || !strings.Contains(string(body), "Dimas") {
		t.Fatalf("snapshot harus memuat nama mempelai")
	}
	if !strings.Contains(string(body), "Gedung Serbaguna Melati") {
		t.Fatalf("snapshot harus memuat venue")
	}
	if cc := hdr.Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Fatalf("tanpa token harus boleh cache publik, dapat %q", cc)
	}
	// OG image tersaji.
	st, _, body = anon.doFull("GET", "/i/"+slug+"/og.png", nil)
	expect(t, st, 200, "GET og.png", body)
	if len(body) < 1000 || !bytes.Equal(body[:4], []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("og.png bukan PNG valid (%d byte)", len(body))
	}

	// --- data publik ---
	st, body = anon.do("GET", "/v1/public/"+slug, nil)
	expect(t, st, 200, "GET public data", body)
	if !strings.Contains(string(body), `"bride_name":"Sela"`) {
		t.Fatalf("data publik harus memuat bride_name: %s", body)
	}
	if strings.Contains(string(body), "1234567890") {
		t.Fatalf("data publik TIDAK boleh memuat nomor rekening: %s", body)
	}

	// --- tamu + personalisasi token ---
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{
		"name": "Keluarga Besar Hartono", "group": "Keluarga",
	})
	expect(t, st, 200, "create guest", body)
	var guestOut struct {
		Token     string `json:"token"`
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(body, &guestOut); err != nil || len(guestOut.Token) < 32 {
		t.Fatalf("token tamu harus >=128-bit hex: %v (%s)", err, body)
	}
	st, hdr, body = anon.doFull("GET", "/i/"+slug+"?t="+guestOut.Token, nil)
	expect(t, st, 200, "GET /i/:slug bertoken", body)
	if !strings.Contains(string(body), "Keluarga Besar Hartono") {
		t.Fatalf("snapshot bertoken harus memuat nama tamu")
	}
	if cc := hdr.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("bertoken harus private, no-store; dapat %q", cc)
	}
	if rp := hdr.Get("Referrer-Policy"); rp != "no-referrer" {
		t.Fatalf("Referrer-Policy harus no-referrer; dapat %q", rp)
	}

	// --- QA-EDT-04: ambil-ulang tautan tamu (reissue) ---
	var guestIDOut struct {
		GuestID string `json:"guest_id"`
	}
	// guest_id dari daftar tamu owner.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/guests", nil)
	expect(t, st, 200, "list guests", body)
	var guestsOut struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(body, &guestsOut); err != nil || guestsOut.Total != 1 {
		t.Fatalf("harus ada tepat 1 tamu (tidak ganda): %v (%s)", err, body)
	}
	guestIDOut.GuestID = guestsOut.Items[0].ID
	oldToken := guestOut.Token
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/"+guestIDOut.GuestID+"/reissue", map[string]any{})
	expect(t, st, 200, "reissue token tamu", body)
	var reissueOut struct {
		GuestID   string `json:"guest_id"`
		Token     string `json:"token"`
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(body, &reissueOut); err != nil || reissueOut.GuestID != guestIDOut.GuestID || len(reissueOut.Token) < 32 || reissueOut.Token == oldToken {
		t.Fatalf("reissue harus kembalikan token baru (>=128-bit, beda): %v (%s)", err, body)
	}
	if !strings.Contains(reissueOut.InviteURL, reissueOut.Token) {
		t.Fatalf("invite_url harus memuat token baru: %s", body)
	}
	// Token lama dicabut: tidak ada personalisasi lagi.
	st, _, body = anon.doFull("GET", "/i/"+slug+"?t="+oldToken, nil)
	expect(t, st, 200, "GET /i/:slug token lama", body)
	if strings.Contains(string(body), "Keluarga Besar Hartono") {
		t.Fatalf("token lama yang dicabut TIDAK boleh mempersonalisasi")
	}
	// Token baru berfungsi.
	st, _, body = anon.doFull("GET", "/i/"+slug+"?t="+reissueOut.Token, nil)
	expect(t, st, 200, "GET /i/:slug token baru", body)
	if !strings.Contains(string(body), "Keluarga Besar Hartono") {
		t.Fatalf("token baru harus mempersonalisasi nama tamu")
	}
	// Tamu tetap 1 (tidak tercatat ganda).
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/guests", nil)
	expect(t, st, 200, "list guests setelah reissue", body)
	if err := json.Unmarshal(body, &guestsOut); err != nil || guestsOut.Total != 1 {
		t.Fatalf("reissue tidak boleh menambah tamu: %v (%s)", err, body)
	}
	// IDOR: user2 tidak boleh reissue tamu user1.
	st, body = user2.do("POST", "/v1/invitations/"+invID+"/guests/"+guestIDOut.GuestID+"/reissue", map[string]any{})
	expect(t, st, 404, "IDOR reissue token", body)

	// --- RSVP anti-ganda (upsert per nama ternormalisasi) ---
	st, body = anon.do("POST", "/v1/public/"+slug+"/rsvp", map[string]any{
		"name": "budi santoso", "attendance": "attending", "guest_count": 2,
	})
	expect(t, st, 200, "RSVP pertama", body)
	st, body = anon.do("POST", "/v1/public/"+slug+"/rsvp", map[string]any{
		"name": "  Budi   Santoso ", "attendance": "declined", "guest_count": 1,
	})
	expect(t, st, 200, "RSVP kedua (nama sama, kapital/spasi beda)", body)
	var invUUID string
	if err := migPool.QueryRow(ctx, "SELECT id::text FROM invitations WHERE slug = $1", slug).Scan(&invUUID); err != nil {
		t.Fatal(err)
	}
	if n := fx.sqlOne("SELECT count(*) FROM rsvps WHERE invitation_id = $1", invUUID); n != 1 {
		t.Fatalf("RSVP harus tepat 1 baris (anti-ganda), dapat %d", n)
	}
	var att string
	if err := migPool.QueryRow(ctx, "SELECT attendance FROM rsvps WHERE invitation_id = $1", invUUID).Scan(&att); err != nil {
		t.Fatal(err)
	}
	if att != "declined" {
		t.Fatalf("RSVP kedua harus menimpa (attendance=declined), dapat %s", att)
	}

	// --- ucapan masuk Review, bukan langsung tayang ---
	st, body = anon.do("POST", "/v1/public/"+slug+"/wishes", map[string]any{
		"name": "Ani Wijaya", "message": "Selamat menempuh hidup baru!",
	})
	expect(t, st, 201, "POST wish", body)
	st, body = anon.do("GET", "/v1/public/"+slug+"/wishes", nil)
	expect(t, st, 200, "GET wishes publik", body)
	if strings.Contains(string(body), "Selamat menempuh hidup baru") {
		t.Fatalf("ucapan belum dimoderasi TIDAK boleh tayang publik: %s", body)
	}
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/wishes", nil)
	expect(t, st, 200, "GET wishes owner", body)
	var wishesOut struct {
		Items []struct {
			ID       string `json:"id"`
			IsHidden bool   `json:"is_hidden"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &wishesOut); err != nil || len(wishesOut.Items) != 1 {
		t.Fatalf("owner harus melihat 1 ucapan di antrean: %v (%s)", err, body)
	}
	if !wishesOut.Items[0].IsHidden {
		t.Fatalf("ucapan baru harus is_hidden=true (Review)")
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/wishes/"+wishesOut.Items[0].ID+"/moderate", map[string]any{"visible": true})
	expect(t, st, 200, "moderasi wish publish", body)
	st, body = anon.do("GET", "/v1/public/"+slug+"/wishes", nil)
	expect(t, st, 200, "GET wishes publik setelah moderasi", body)
	if !strings.Contains(string(body), "Selamat menempuh hidup baru") {
		t.Fatalf("ucapan terbit harus tayang publik: %s", body)
	}

	// --- suspend -> tidak tersaji; resume -> tersaji ---
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/suspend", map[string]any{})
	expect(t, st, 200, "suspend", body)
	st, _, body = anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 404, "GET /i/:slug saat suspend", body)
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/resume", map[string]any{})
	expect(t, st, 200, "resume", body)
	st, _, body = anon.doFull("GET", "/i/"+slug, nil)
	expect(t, st, 200, "GET /i/:slug setelah resume", body)

	// --- slug tak dikenal -> 404 ---
	st, _, _ = anon.doFull("GET", "/i/slug-yang-tidak-ada-"+runTag, nil)
	expect(t, st, 404, "GET slug asing", nil)
}
