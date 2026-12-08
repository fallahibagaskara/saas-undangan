package httpapi

// Test alur penegakan anggaran snapshot publish (QA-BEBAS-01):
// config SAH yang snapshot-nya tetap melewati 100 KB SESUDAH dedup
// ornamen (6 bidang bebas padat stiker dari 34 set berbeda sekaligus —
// defs tiap set hanya bisa ditulis sekali, sisanya memang massa isi)
// harus GAGAL publish dengan 400 + pesan anggaran yang jelas, dan
// undangan tetap draft. Pratinjau tetap boleh (penegakan hanya di
// publish) — test memakai html_size pratinjau sebagai prasyarat
// terukur: bila komposisi fixture belum melewati anggaran, test
// memperkaya dengan section story padat (config sah) sampai lewat,
// dan GAGAL KERAS bila tetap tidak lewat (fixture membusuk, bukan
// lolos diam-diam).
//
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"sort"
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
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
)

func TestPublishAnggaranSnapshotEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur anggaran")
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
		OTPPepper:         "pepper-khusus-budget-test-1234567890",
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
	fx.register(user1, "budget-"+runTag+"@qa.id")

	// Order tingkat-2 lunas -> undangan otomatis.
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

	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"brideName": "Sela", "brideFullName": "Sela Ayu Lestari",
		"groomName": "Dimas", "groomFullName": "Dimas Arya Pratama",
		"themeSlug": "siger-emas", "motionPreset": "lembut",
		"events": []map[string]any{
			{"kind": "akad", "date": "2027-06-20", "time": "08:00", "venue": "Gedung Serbaguna Melati", "address": "Jl. Melati No. 10, Jakarta"},
		},
	})
	expect(t, st, 200, "update data", body)

	// Sections: bawaan (9) + 6 bidang bebas x 12 stiker ornamen dari
	// 34 set berbeda bergiliran (massa defs maksimum yang sah).
	type secIn struct {
		Type    string          `json:"type"`
		Variant string          `json:"variant"`
		Enabled bool            `json:"enabled"`
		Config  json.RawMessage `json:"config"`
	}
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/sections", nil)
	expect(t, st, 200, "get sections", body)
	var secsOut struct {
		Items []secIn `json:"items"`
	}
	if err := json.Unmarshal(body, &secsOut); err != nil || len(secsOut.Items) == 0 {
		t.Fatalf("sections bawaan tidak valid: %v (%s)", err, body)
	}
	sets := make([]string, 0, len(render.OrnamentSets))
	for s := range render.OrnamentSets {
		sets = append(sets, s)
	}
	sort.Strings(sets)
	secs := make([]secIn, 0, len(secsOut.Items)+8)
	secs = append(secs, secsOut.Items...)
	k := 0
	for b := 0; b < 6; b++ {
		els := make([]map[string]any, 0, 12)
		for i := 0; i < 12; i++ {
			els = append(els, map[string]any{
				"kind": "stiker", "set": sets[k%len(sets)], "size": "kecil",
				"x": float64((i % 3) * 35), "y": float64((i / 3) * 24),
			})
			k++
		}
		cfgRaw, _ := json.Marshal(map[string]any{"ratio": "potret", "elements": els})
		secs = append(secs, secIn{Type: "bebas", Variant: "default", Enabled: true, Config: cfgRaw})
	}
	putSections := func() {
		t.Helper()
		st, body := user1.do("PUT", "/v1/invitations/"+invID+"/sections", map[string]any{"sections": secs})
		expect(t, st, 200, "update sections padat", body)
	}
	previewSize := func() int {
		t.Helper()
		st, body := user1.do("POST", "/v1/invitations/"+invID+"/preview", map[string]any{})
		expect(t, st, 200, "preview tetap boleh untuk draft raksasa", body)
		var pv struct {
			HTMLSize int `json:"html_size"`
		}
		if err := json.Unmarshal(body, &pv); err != nil {
			t.Fatalf("preview tidak valid: %v (%s)", err, body)
		}
		return pv.HTMLSize
	}
	putSections()
	size := previewSize()
	// Perkaya deterministik bila belum lewat anggaran: satu section
	// story duplikat berisi 20 entri teks nyaris maksimum (±21 KB).
	for size <= render.MaxSnapshotBytes {
		entries := make([]map[string]any, 0, 20)
		for i := 0; i < 20; i++ {
			entries = append(entries, map[string]any{
				"year": "2020", "title": "Bab Kisah",
				"text": strings.Repeat("Kisah kami berawal dari pertemuan sederhana. ", 21),
			})
		}
		cfgRaw, _ := json.Marshal(map[string]any{"entries": entries})
		secs = append(secs, secIn{Type: "story", Variant: "default", Enabled: true, Config: cfgRaw})
		putSections()
		size = previewSize()
		if len(secs) > len(secsOut.Items)+6+3 {
			t.Fatalf("fixture gagal melewati anggaran: ukuran mentok %d <= %d", size, render.MaxSnapshotBytes)
		}
	}
	t.Logf("ukuran snapshot fixture (sesudah dedup): %d byte > anggaran %d", size, render.MaxSnapshotBytes)

	// Publish WAJIB gagal 400 dengan pesan anggaran yang jelas.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	if st != 400 {
		t.Fatalf("publish snapshot raksasa: status %d, harap 400; body: %s", st, body)
	}
	if !strings.Contains(string(body), "anggaran snapshot") {
		t.Fatalf("body penolakan harus menyebut anggaran snapshot: %s", body)
	}
	// Undangan tetap draft (tidak ada versi terbitan yang jebol).
	st, body = user1.do("GET", "/v1/invitations/"+invID, nil)
	expect(t, st, 200, "get invitation", body)
	if !strings.Contains(string(body), `"status":"draft"`) {
		t.Fatalf("undangan harus tetap draft sesudah publish ditolak: %s", body)
	}
}
