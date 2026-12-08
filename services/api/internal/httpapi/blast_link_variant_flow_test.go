package httpapi

// Test alur gelombang 1.5 + Split Invitation (migrasi 00016/00017):
//   - WA Blast mengirim tautan PERSONAL per tamu (token tautan terpisah,
//     hash saja di guest_link_tokens, mentah terenkripsi di recipient);
//     tautan membuka undangan terpersonalisasi; reissue token utama
//     mencabut token tautan; token utama tamu tidak berubah oleh blast.
//   - Varian segmen: CRUD + section per varian + penetapan tamu +
//     publish merender snapshot varian + penyaji publik menyajikan
//     varian sesuai penetapan tamu bertoken.
// Env-gated seperti test alur lain (SAAS_TEST_DSN_*).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river"

	dbembed "github.com/fallahibagaskara/saas-undangan/services/api/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
)

func TestBlastPersonalLinkAndVariants(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur link/varian")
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
		OTPPepper:         "pepper-khusus-link-test-1234567890ab",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:   "local",
		StorageLocalDir: t.TempDir(),
		PublicBaseURL:   "https://contoh.invalid",
	}
	linkKey := make([]byte, 32)
	for i := range linkKey {
		linkKey[i] = byte(7 + i)
	}

	prov := &captureTemplateProvider{}
	insertClient, err := jobs.NewInsertClient(apiPool)
	if err != nil {
		t.Fatal(err)
	}
	blastAPI := &blast.Service{
		Pool: apiPool, SystemPool: workerPool, Provider: prov,
		Logger: logger, Audit: auditW, BaseURL: cfg.PublicBaseURL, LinkKey: linkKey,
		Enqueue: func(ctx context.Context, recipientID uuid.UUID) error {
			_, err := insertClient.Insert(ctx, jobs.WASendArgs{MessageID: recipientID},
				&river.InsertOpts{Queue: "wa", MaxAttempts: 5})
			return err
		},
	}
	blastWorker := &blast.Service{
		Pool: workerPool, SystemPool: workerPool, Provider: prov,
		Logger: logger, Audit: sysAuditW, BaseURL: cfg.PublicBaseURL, LinkKey: linkKey,
	}

	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	mailCap := &captureMail{}
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: mailCap, Audit: auditW, Payments: paySvc, SystemPool: workerPool, Blast: blastAPI}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	wctx, wcancel := context.WithCancel(ctx)
	defer wcancel()
	workerClient, err := jobs.NewWorkerClient(workerPool, logger, nil, nil, blastWorker)
	if err != nil {
		t.Fatal(err)
	}
	if err := workerClient.Start(wctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = workerClient.Stop(context.Background()) }()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	runTag := time.Now().Format("20060102150405")
	user1 := newFlowClient(t, ts)
	pub := newFlowClient(t, ts) // klien publik tanpa sesi

	// ---------- undangan lunas + tamu + publish ----------
	fx.register(user1, "link1-"+runTag+"@qa.id")
	ord := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ord.publicCode, "00", ord.amount)
	st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, fmt.Sprintf("%d", ord.amount), "00", "REF-"+ord.publicCode))
	expect(t, st, 200, "callback lunas", body)
	st, body = user1.do("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list invitations", body)
	var invList struct {
		Items []struct {
			ID   string `json:"id"`
			Slug string `json:"slug"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &invList); err != nil || len(invList.Items) != 1 {
		t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
	}
	invID, slug := invList.Items[0].ID, invList.Items[0].Slug

	createGuestFull := func(name, phone string) (string, string) {
		st, body := user1.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{"name": name, "phone": phone})
		expect(t, st, 200, "buat tamu "+name, body)
		var out struct {
			GuestID string `json:"guest_id"`
			Token   string `json:"token"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.GuestID == "" || out.Token == "" {
			t.Fatalf("respons tamu tidak valid: %v (%s)", err, body)
		}
		return out.GuestID, out.Token
	}
	gA, mainTokenA := createGuestFull("Tamu Link A", "+6281230000001")
	gB, mainTokenB := createGuestFull("Tamu Link B", "+6281230000002")

	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish v1", body)

	// ---------- blast: tautan personal per tamu ----------
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/blast", map[string]any{"category": "invitation", "language": "id"})
	expect(t, st, 200, "blast", body)
	var blastOut struct {
		Blast struct {
			ID string `json:"id"`
		} `json:"blast"`
	}
	if err := json.Unmarshal(body, &blastOut); err != nil {
		t.Fatalf("respons blast bukan JSON: %v", err)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		st, body = user1.do("GET", "/v1/invitations/"+invID+"/blasts/"+blastOut.Blast.ID, nil)
		expect(t, st, 200, "get blast", body)
		var out struct {
			Blast struct {
				Status string `json:"status"`
			} `json:"blast"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatal(err)
		}
		if out.Blast.Status == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("blast tidak selesai, status %s", out.Blast.Status)
		}
		time.Sleep(200 * time.Millisecond)
	}

	linkByPhone := map[string]string{}
	prov.mu.Lock()
	for _, m := range prov.sends {
		if len(m.Params) == 4 {
			linkByPhone[m.To] = m.Params[3]
		}
	}
	prov.mu.Unlock()
	if len(linkByPhone) != 2 {
		t.Fatalf("provider harus menerima 2 pesan berparameter 4, dapat %d", len(linkByPhone))
	}
	tokenOf := func(phone string) string {
		link := linkByPhone[phone]
		i := strings.Index(link, "?t=")
		if i < 0 {
			t.Fatalf("tautan untuk %s harus personal (?t=), dapat %q", phone, link)
		}
		return link[i+3:]
	}
	linkTokenA, linkTokenB := tokenOf("+6281230000001"), tokenOf("+6281230000002")
	if linkTokenA == linkTokenB {
		t.Fatal("token tautan antar tamu tidak boleh sama")
	}
	if linkTokenA == mainTokenA || linkTokenB == mainTokenB {
		t.Fatal("token tautan blast TIDAK BOLEH sama dengan token undangan utama tamu")
	}

	// DB: hanya hash yang tersimpan untuk resolusi; mentah tidak ada di
	// guest_link_tokens maupun di kolom terenkripsi recipient.
	sum := sha256.Sum256([]byte(linkTokenA))
	wantHash := hex.EncodeToString(sum[:])
	var storedHash, enc string
	if err := migPool.QueryRow(ctx,
		"SELECT token_hash FROM guest_link_tokens WHERE guest_id = $1", gA).Scan(&storedHash); err != nil {
		t.Fatalf("guest_link_tokens untuk A tidak ada: %v", err)
	}
	if storedHash != wantHash {
		t.Fatalf("hash tersimpan %s, want %s", storedHash, wantHash)
	}
	if err := migPool.QueryRow(ctx,
		"SELECT link_token_enc FROM wa_blast_recipients WHERE guest_id = $1", gA).Scan(&enc); err != nil {
		t.Fatalf("link_token_enc untuk A tidak ada: %v", err)
	}
	if enc == "" || strings.Contains(enc, linkTokenA) {
		t.Fatal("link_token_enc harus ciphertext (tidak memuat token mentah)")
	}

	// Tautan blast membuka undangan terpersonalisasi untuk A.
	st, hdr, body := pub.doFull("GET", "/i/"+slug+"?t="+linkTokenA, nil)
	expect(t, st, 200, "buka tautan blast A", body)
	if !strings.Contains(string(body), "Tamu Link A") {
		t.Fatal("halaman dari tautan blast harus terpersonalisasi nama A")
	}
	if cc := hdr.Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Fatalf("respons bertoken harus private, dapat %q", cc)
	}
	// Token utama A tetap berlaku (blast tidak merotasinya).
	st, hdr, _ = pub.doFull("GET", "/i/"+slug+"?t="+mainTokenA, nil)
	expect(t, st, 200, "buka token utama A", nil)
	if cc := hdr.Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Fatal("token utama A harus tetap terpersonalisasi setelah blast")
	}

	// Reissue token utama A -> token tautan blast A ikut mati.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/"+gA+"/reissue", map[string]any{})
	expect(t, st, 200, "reissue A", body)
	var reissueOut struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &reissueOut); err != nil || reissueOut.Token == "" {
		t.Fatalf("respons reissue tidak valid: %v (%s)", err, body)
	}
	newMainTokenA := reissueOut.Token
	st, hdr, _ = pub.doFull("GET", "/i/"+slug+"?t="+linkTokenA, nil)
	expect(t, st, 200, "tautan blast A setelah reissue (tayang umum)", nil)
	if cc := hdr.Get("Cache-Control"); strings.Contains(cc, "private") {
		t.Fatal("token tautan A harus TIDAK resolusi lagi setelah reissue token utama")
	}
	// Token tautan B tidak ikut mati oleh reissue A.
	st, hdr, _ = pub.doFull("GET", "/i/"+slug+"?t="+linkTokenB, nil)
	expect(t, st, 200, "tautan blast B tetap hidup", nil)
	if cc := hdr.Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Fatal("token tautan B tidak boleh ikut dicabut oleh reissue A")
	}

	// ---------- Split Invitation: varian ----------
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants", map[string]any{
		"key": "Keluarga!", "name": "Keluarga",
	})
	expect(t, st, 400, "kunci varian buruk harus ditolak", body)
	// QA-LV-02: kunci cadangan "default" adalah kegagalan validasi -> 400,
	// BUKAN 404.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants", map[string]any{
		"key": "default", "name": "Cadangan",
	})
	expect(t, st, 400, "kunci varian 'default' harus 400 (validasi), bukan 404", body)
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants", map[string]any{
		"key": "keluarga", "name": "Keluarga Besar",
	})
	expect(t, st, 200, "buat varian keluarga", body)
	var variantOut struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	if err := json.Unmarshal(body, &variantOut); err != nil || variantOut.ID == "" {
		t.Fatalf("respons varian tidak valid: %v (%s)", err, body)
	}
	variantID := variantOut.ID
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants", map[string]any{
		"key": "keluarga", "name": "Duplikat",
	})
	// Konflik kunci -> 403, mengikuti konvensi errStatus yang sama dengan
	// konflik slug undangan ("sudah dipakai" -> 403 di handlers.go).
	expect(t, st, 403, "kunci varian duplikat harus ditolak", body)

	// ---------- Data teks per varian (migrasi 00018) ----------
	// Data basis: nama + penutup basis.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/data", map[string]any{
		"themeSlug": "arunika", "motionPreset": "lembut",
		"brideName": "BasisSela", "groomName": "BasisDimas",
		"closingText": "Penutup basis untuk semua segmen.",
	})
	expect(t, st, 200, "put data basis", body)
	// Timpaan field struktural (events) harus ditolak 400.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/variants/"+variantID+"/data", map[string]any{
		"events": []any{},
	})
	expect(t, st, 400, "timpaan field struktural harus ditolak", body)
	// Timpaan teks inti yang sah.
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/variants/"+variantID+"/data", map[string]any{
		"brideName": "KeluargaSela", "closingText": "Penutup khusus keluarga besar.",
	})
	expect(t, st, 200, "put data varian", body)
	if !strings.Contains(string(body), "KeluargaSela") {
		t.Fatalf("respons put data varian harus memuat timpaan: %s", body)
	}
	// GET data varian = timpaan saja; data basis TIDAK berubah.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/variants/"+variantID+"/data", nil)
	expect(t, st, 200, "get data varian", body)
	if !strings.Contains(string(body), "KeluargaSela") || strings.Contains(string(body), "BasisSela") {
		t.Fatalf("data varian harus timpaan saja (tanpa basis): %s", body)
	}
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/data", nil)
	expect(t, st, 200, "get data basis setelah edit varian", body)
	if !strings.Contains(string(body), "BasisSela") || strings.Contains(string(body), "KeluargaSela") {
		t.Fatalf("data BASIS tidak boleh berubah oleh operasi varian: %s", body)
	}
	// Pratinjau varian memakai timpaan; pratinjau basis tidak.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants/"+variantID+"/preview", map[string]any{})
	expect(t, st, 200, "preview varian (data)", body)
	if !strings.Contains(string(body), "KeluargaSela") || !strings.Contains(string(body), "Penutup khusus keluarga besar.") {
		t.Fatal("pratinjau varian harus memakai timpaan data teks")
	}
	if strings.Contains(string(body), "BasisSela") {
		t.Fatal("pratinjau varian tidak boleh memuat nama basis yang ditimpa")
	}
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/preview", map[string]any{})
	expect(t, st, 200, "preview basis (data)", body)
	if !strings.Contains(string(body), "BasisSela") || strings.Contains(string(body), "KeluargaSela") {
		t.Fatal("pratinjau basis harus murni data basis")
	}

	// ---------- Impor CSV kolom varian ----------
	csvContent := "nama,telepon,grup,varian\n" +
		"Tamu Impor Varian,,Keluarga,keluarga\n" + // valid -> ditetapkan ke varian
		"Tamu Impor Basis,,Teman,\n" + // valid -> basis
		"Tamu Impor Nyasar,,Teman,tidak-ada\n" // kunci tak dikenal -> gagal per baris
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/import", map[string]any{
		"content": csvContent, "filename": "tamu-varian.csv",
	})
	expect(t, st, 200, "impor CSV varian", body)
	var impOut struct {
		Created int `json:"created"`
		Failed  []struct {
			Row    int    `json:"row"`
			Reason string `json:"reason"`
		} `json:"failed"`
	}
	if err := json.Unmarshal(body, &impOut); err != nil {
		t.Fatalf("respons impor bukan JSON: %v (%s)", err, body)
	}
	if impOut.Created != 2 {
		t.Fatalf("impor varian harus membuat 2 tamu, dapat %d (%s)", impOut.Created, body)
	}
	if len(impOut.Failed) != 1 || impOut.Failed[0].Row != 4 || !strings.Contains(impOut.Failed[0].Reason, "tidak dikenal") {
		t.Fatalf("baris kunci tak dikenal harus gagal per baris di baris 4: %+v", impOut.Failed)
	}
	// Tamu impor bervarian benar-benar tercatat dengan variant_id.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/guests", nil)
	expect(t, st, 200, "list tamu setelah impor", body)
	var impGuests struct {
		Items []struct {
			Name      string  `json:"name"`
			VariantID *string `json:"variant_id,omitempty"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &impGuests); err != nil {
		t.Fatal(err)
	}
	for _, g := range impGuests.Items {
		switch g.Name {
		case "Tamu Impor Varian":
			if g.VariantID == nil || *g.VariantID != variantID {
				t.Fatalf("Tamu Impor Varian harus terhubung ke varian keluarga: %+v", g)
			}
		case "Tamu Impor Basis":
			if g.VariantID != nil {
				t.Fatalf("Tamu Impor Basis harus tanpa varian: %+v", g)
			}
		case "Tamu Impor Nyasar":
			t.Fatal("Tamu Impor Nyasar tidak boleh dibuat (kunci varian tak dikenal)")
		}
	}

	// Section varian = salinan basis (jumlah sama).
	getSections := func(path string) []map[string]any {
		st, body := user1.do("GET", path, nil)
		expect(t, st, 200, "get sections "+path, body)
		var out struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("sections bukan JSON: %v", err)
		}
		return out.Items
	}
	baseSecs := getSections("/v1/invitations/" + invID + "/sections")
	varSecs := getSections("/v1/invitations/" + invID + "/variants/" + variantID + "/sections")
	if len(varSecs) != len(baseSecs) || len(varSecs) == 0 {
		t.Fatalf("section varian harus salinan basis (%d), dapat %d", len(baseSecs), len(varSecs))
	}
	// Matikan section gift (amplop) HANYA di varian. Field keluaran DTO
	// yang bukan input (id, position) dibuang — skema huma ketat.
	for i, s := range varSecs {
		if s["type"] == "gift" {
			varSecs[i]["enabled"] = false
		}
		delete(varSecs[i], "id")
		delete(varSecs[i], "position")
	}
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/variants/"+variantID+"/sections", map[string]any{"sections": varSecs})
	expect(t, st, 200, "put sections varian", body)
	// Basis tidak berubah: gift basis tetap aktif.
	for _, s := range getSections("/v1/invitations/" + invID + "/sections") {
		if s["type"] == "gift" && s["enabled"] != true {
			t.Fatal("section gift BASIS tidak boleh ikut berubah oleh edit varian")
		}
	}

	// Pratinjau varian: gift tidak tampil.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/variants/"+variantID+"/preview", map[string]any{})
	expect(t, st, 200, "preview varian", body)
	var previewOut struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(body, &previewOut); err != nil {
		t.Fatalf("respons preview bukan JSON: %v", err)
	}
	if strings.Contains(previewOut.HTML, `id="amplop"`) {
		t.Fatal("pratinjau varian tidak boleh memuat section amplop yang dimatikan")
	}

	// Tetapkan B ke varian keluarga; A tetap basis.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/guests/"+gB+"/variant", map[string]any{"variant_id": variantID})
	expect(t, st, 200, "tetapkan B ke varian", body)

	// QA-LV-01: guest_count pada list & update varian harus jumlah nyata,
	// bukan literal 0. Yang terhitung di sini: B (ditetapkan manual) +
	// Tamu Impor Varian (impor CSV kolom varian) = 2.
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/variants", nil)
	expect(t, st, 200, "list varian", body)
	var listVarOut struct {
		Items []struct {
			ID         string `json:"id"`
			GuestCount int64  `json:"guest_count"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &listVarOut); err != nil {
		t.Fatalf("respons list varian bukan JSON: %v", err)
	}
	foundVariant := false
	for _, it := range listVarOut.Items {
		if it.ID == variantID {
			foundVariant = true
			if it.GuestCount != 2 {
				t.Fatalf("guest_count varian keluarga harus 2 (B + tamu impor), dapat %d", it.GuestCount)
			}
		}
	}
	if !foundVariant {
		t.Fatal("varian keluarga tidak ada di list varian")
	}
	st, body = user1.do("PUT", "/v1/invitations/"+invID+"/variants/"+variantID, map[string]any{
		"name": "Keluarga Besar", "is_default": false,
	})
	expect(t, st, 200, "update varian", body)
	var updVarOut struct {
		GuestCount int64 `json:"guest_count"`
	}
	if err := json.Unmarshal(body, &updVarOut); err != nil {
		t.Fatalf("respons update varian bukan JSON: %v", err)
	}
	if updVarOut.GuestCount != 2 {
		t.Fatalf("guest_count respons update varian harus 2, dapat %d", updVarOut.GuestCount)
	}

	// Publish v2: varian ikut dirender.
	st, body = user1.do("POST", "/v1/invitations/"+invID+"/publish", map[string]any{})
	expect(t, st, 200, "publish v2", body)
	if !strings.Contains(string(body), `"keluarga"`) {
		t.Fatalf("publish v2 harus menyebut varian keluarga: %s", body)
	}

	// B (bertoken, bervarian) menerima halaman varian: tanpa amplop.
	st, _, body = pub.doFull("GET", "/i/"+slug+"?t="+mainTokenB, nil)
	expect(t, st, 200, "buka halaman B", body)
	if strings.Contains(string(body), `id="amplop"`) {
		t.Fatal("halaman B harus varian keluarga (tanpa amplop)")
	}
	if !strings.Contains(string(body), "Tamu Link B") {
		t.Fatal("halaman B harus terpersonalisasi")
	}
	// Halaman B memakai TIMPAAN data varian (nama + penutup keluarga),
	// dan meta og:image-nya menunjuk OG per varian.
	if !strings.Contains(string(body), "KeluargaSela") || !strings.Contains(string(body), "Penutup khusus keluarga besar.") {
		t.Fatal("halaman B harus memakai timpaan data teks varian")
	}
	if strings.Contains(string(body), "BasisSela") {
		t.Fatal("halaman B tidak boleh memuat nama basis yang sudah ditimpa")
	}
	if !strings.Contains(string(body), "og.png?v=keluarga") {
		t.Fatal("halaman B harus menunjuk OG per varian (?v=keluarga)")
	}
	// A (bertoken baru pasca-reissue, tanpa varian) tetap menerima halaman
	// basis: dengan amplop + terpersonalisasi.
	st, _, body = pub.doFull("GET", "/i/"+slug+"?t="+newMainTokenA, nil)
	expect(t, st, 200, "buka halaman A (token utama baru)", body)
	if !strings.Contains(string(body), `id="amplop"`) {
		t.Fatal("halaman A harus snapshot BASIS (dengan amplop)")
	}
	if !strings.Contains(string(body), "Tamu Link A") {
		t.Fatal("halaman A harus terpersonalisasi")
	}
	if !strings.Contains(string(body), "BasisSela") || strings.Contains(string(body), "KeluargaSela") {
		t.Fatal("halaman A harus murni data basis")
	}

	// OG per varian: PNG sah dan BERBEDA dari OG basis (nama mempelai
	// pada gambar mengikuti timpaan); kunci tak dikenal jatuh ke basis.
	_, _, ogBase := pub.doFull("GET", "/i/"+slug+"/og.png", nil)
	_, _, ogVar := pub.doFull("GET", "/i/"+slug+"/og.png?v=keluarga", nil)
	if len(ogBase) < 100 || len(ogVar) < 100 {
		t.Fatalf("OG basis/varian harus PNG utuh: %d / %d byte", len(ogBase), len(ogVar))
	}
	if string(ogBase) == string(ogVar) {
		t.Fatal("OG varian harus berbeda dari OG basis (nama ditimpa)")
	}
	st, _, ogUnknown := pub.doFull("GET", "/i/"+slug+"/og.png?v=tidak-ada", nil)
	expect(t, st, 200, "OG kunci tak dikenal jatuh ke basis", ogUnknown)
	if string(ogUnknown) != string(ogBase) {
		t.Fatal("OG kunci tak dikenal harus sama dengan OG basis")
	}

	// Data publik per tamu: B mendapat nama varian, A nama basis.
	st, body = pub.do("GET", "/v1/public/"+slug+"?t="+mainTokenB, nil)
	expect(t, st, 200, "data publik B", body)
	if !strings.Contains(string(body), `"bride_name":"KeluargaSela"`) {
		t.Fatalf("data publik B harus nama varian: %s", body)
	}
	st, body = pub.do("GET", "/v1/public/"+slug+"?t="+newMainTokenA, nil)
	expect(t, st, 200, "data publik A", body)
	if !strings.Contains(string(body), `"bride_name":"BasisSela"`) {
		t.Fatalf("data publik A harus nama basis: %s", body)
	}

	// Hapus varian: B kembali ke basis.
	st, body = user1.do("DELETE", "/v1/invitations/"+invID+"/variants/"+variantID, nil)
	expect(t, st, 200, "hapus varian", body)
	st, body = user1.do("GET", "/v1/invitations/"+invID+"/guests", nil)
	expect(t, st, 200, "list tamu setelah hapus varian", body)
	var guestList struct {
		Items []struct {
			ID        string  `json:"id"`
			VariantID *string `json:"variant_id,omitempty"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &guestList); err != nil {
		t.Fatal(err)
	}
	for _, g := range guestList.Items {
		if g.ID == gB && g.VariantID != nil {
			t.Fatal("variant_id B harus kembali kosong setelah varian dihapus")
		}
	}
}
