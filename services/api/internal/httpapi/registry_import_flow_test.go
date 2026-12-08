package httpapi

// Test alur Gift Registry + Impor Tamu CSV ujung-ke-ujung (migrasi 00014):
// order lunas -> undangan -> owner CRUD registry -> publish -> publik
// membaca registry (TANPA nama pengklaim) -> tamu klaim "akan dibeli" ->
// klaim kedua ditolak 409 -> owner melihat pengklaim + melepas klaim ->
// impor CSV (baris valid + duplikat berkas + duplikat DB + baris gagal)
// -> isolasi tenant: user lain tidak bisa membaca registry.
//
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER
// menunjuk DB scratch (mis. saas_undangan_reg).

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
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

func TestRegistryImportFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Registry/Impor")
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
		OTPPepper:         "pepper-khusus-registry-test-1234567890",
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
	fx.register(user1, "reg1-"+runTag+"@qa.id")
	fx.register(user2, "reg2-"+runTag+"@qa.id")

	// --- order lunas -> undangan ---
	ord := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ord.publicCode, "00", ord.amount)
	st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, "299000", "00", "REF-"+ord.publicCode))
	expect(t, st, 200, "callback lunas", body)
	st, body = user1.do("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list invitations", body)
	var listOut struct {
		Items []struct {
			ID   string `json:"id"`
			Slug string `json:"slug"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &listOut); err != nil || len(listOut.Items) != 1 {
		t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
	}
	invID := listOut.Items[0].ID
	slug := listOut.Items[0].Slug

	// ---------- Gift Registry: CRUD owner ----------
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/gift-registry", map[string]any{
		"name": "Air Fryer 4L", "estimated_price": 750000,
		"store_url": "https://tokopedia.example/airfryer", "note": "Warna putih",
	})
	expect(t, st, 200, "buat item registry", body)
	var item1 struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Claimed bool   `json:"claimed"`
	}
	if err := json.Unmarshal(body, &item1); err != nil || item1.ID == "" {
		t.Fatalf("respons item registry tidak valid: %v (%s)", err, body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/gift-registry", map[string]any{
		"name": "Set Piring Keramik",
	})
	expect(t, st, 200, "buat item registry 2", body)
	var item2 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &item2)

	// URL http:// harus ditolak (wajib https).
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/gift-registry", map[string]any{
		"name": "Barang Jahat", "store_url": "http://toko.example/x",
	})
	expect(t, st, 400, "store_url http ditolak", body)

	// Isolasi tenant: user2 tidak boleh membaca registry user1.
	st, body = user2.do("GET", "/v1/invitations/"+invID+"/gift-registry", nil)
	expect(t, st, 404, "registry user lain harus 404", body)

	// ---------- Publik: daftar + klaim ----------
	// Sebelum publish: endpoint publik 404.
	anon := newFlowClient(t, ts)
	st, body = anon.do("GET", "/v1/public/"+slug+"/gift-registry", nil)
	expect(t, st, 404, "registry publik sebelum publish harus 404", body)

	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish", body)

	st, body = anon.do("GET", "/v1/public/"+slug+"/gift-registry", nil)
	expect(t, st, 200, "registry publik", body)
	if strings.Contains(string(body), "claim_name") {
		t.Fatalf("respons publik TIDAK boleh memuat claim_name: %s", body)
	}
	var pubList struct {
		Items []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Claimed bool   `json:"claimed"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &pubList); err != nil || len(pubList.Items) != 2 {
		t.Fatalf("daftar publik harus berisi 2 item: %v (%s)", err, body)
	}

	// Tamu klaim item pertama.
	st, body = anon.do("POST", "/v1/public/"+slug+"/gift-registry/"+item1.ID+"/claim", map[string]any{"name": "Tante Ratna"})
	expect(t, st, 200, "klaim pertama", body)
	// Klaim kedua atas barang yang sama -> 409.
	st, body = anon.do("POST", "/v1/public/"+slug+"/gift-registry/"+item1.ID+"/claim", map[string]any{"name": "Om Budi"})
	expect(t, st, 409, "klaim ganda harus 409", body)

	// Publik melihat claimed=true, tetap tanpa nama pengklaim.
	st, body = anon.do("GET", "/v1/public/"+slug+"/gift-registry", nil)
	expect(t, st, 200, "registry publik setelah klaim", body)
	if strings.Contains(string(body), "Tante Ratna") || strings.Contains(string(body), "claim_name") {
		t.Fatalf("nama pengklaim bocor ke publik: %s", body)
	}
	_ = json.Unmarshal(body, &pubList)
	if !pubList.Items[0].Claimed {
		t.Fatalf("item pertama harus claimed=true di publik: %s", body)
	}

	// Owner melihat nama pengklaim, lalu melepas klaim.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/gift-registry", nil)
	expect(t, st, 200, "registry owner", body)
	if !strings.Contains(string(body), "Tante Ratna") {
		t.Fatalf("owner harus melihat nama pengklaim: %s", body)
	}
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/gift-registry/"+item1.ID, map[string]any{
		"name": "Air Fryer 4L", "estimated_price": 750000,
		"store_url": "https://tokopedia.example/airfryer", "note": "Warna putih",
		"clear_claim": true,
	})
	expect(t, st, 200, "lepas klaim via PUT clear_claim", body)
	if strings.Contains(string(body), "Tante Ratna") {
		t.Fatalf("klaim harus sudah lepas: %s", body)
	}
	// Setelah lepas, tamu lain bisa mengklaim.
	st, body = anon.do("POST", "/v1/public/"+slug+"/gift-registry/"+item1.ID+"/claim", map[string]any{"name": "Om Budi"})
	expect(t, st, 200, "klaim ulang setelah lepas", body)

	// Hapus item kedua.
	st, body = user1.do("DELETE", "/v1/invitations/"+invID+"/gift-registry/"+item2.ID, nil)
	expect(t, st, 200, "hapus item", body)
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/gift-registry", nil)
	expect(t, st, 200, "registry setelah hapus", body)
	var ownerList struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(body, &ownerList)
	if ownerList.Total != 1 {
		t.Fatalf("registry owner harus tersisa 1 item: %s", body)
	}

	// ---------- Impor tamu CSV ----------
	// Satu tamu manual dulu sebagai sumber duplikat DB.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{"name": "Sudah Ada", "phone": "0812"})
	expect(t, st, 200, "tamu manual", body)

	csvContent := "nama,telepon,grup\n" +
		"Tamu Satu,08120001,Keluarga\n" + // valid
		"Tamu Dua,,Teman\n" + // valid
		"tamu  satu,0899,Keluarga\n" + // duplikat di berkas (normalisasi)
		"Sudah Ada,0813,Keluarga\n" + // duplikat DB
		",0812,Keluarga\n" + // gagal: nama kosong (baris 6)
		"Tamu Tiga,08123,Keluarga\n" // valid
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/import", map[string]any{
		"content": csvContent, "filename": "tamu.csv",
	})
	expect(t, st, 200, "impor CSV", body)
	var imp struct {
		TotalRows  int `json:"total_rows"`
		Created    int `json:"created"`
		Duplicates []struct {
			Row    int    `json:"row"`
			Reason string `json:"reason"`
		} `json:"duplicates"`
		Failed []struct {
			Row    int    `json:"row"`
			Reason string `json:"reason"`
		} `json:"failed"`
	}
	if err := json.Unmarshal(body, &imp); err != nil {
		t.Fatalf("respons impor bukan JSON: %v (%s)", err, body)
	}
	if imp.TotalRows != 6 || imp.Created != 3 {
		t.Fatalf("impor: total=%d created=%d, harap 6/3 (%s)", imp.TotalRows, imp.Created, body)
	}
	if len(imp.Duplicates) != 2 {
		t.Fatalf("impor: duplikat harus 2, dapat %+v", imp.Duplicates)
	}
	if len(imp.Failed) != 1 || imp.Failed[0].Row != 6 {
		t.Fatalf("impor: kegagalan harus 1 di baris 6, dapat %+v", imp.Failed)
	}

	// Daftar tamu kini: 1 manual + 3 impor = 4.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/guests", nil)
	expect(t, st, 200, "list tamu setelah impor", body)
	var guestList struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(body, &guestList)
	if guestList.Total != 4 {
		t.Fatalf("total tamu harus 4, dapat %d (%s)", guestList.Total, body)
	}

	// Impor oleh user lain ke undangan user1 -> 404.
	st, body = user2.do("POST", "/v1/invitations/"+invID+"/guests/import", map[string]any{"content": "nama\nX\n"})
	expect(t, st, 404, "impor user lain harus 404", body)

	// Berkas kosong -> 400.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/import", map[string]any{"content": "  \n"})
	expect(t, st, 400, "impor berkas kosong harus 400", body)
}
