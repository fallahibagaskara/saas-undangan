package httpapi

// Test alur WA Blast + QR Check-in ujung-ke-ujung (sprint WA/QR, PRD-v2
// §5.7–§5.8): kuota paket ditegakkan (termasuk konkurensi dua blast),
// STOP/opt-out dihormati, circuit breaker harian, suspensi otomatis,
// QR check-in idempoten + gate fitur paket, IDOR.
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER
// menunjuk DB scratch (saas_undangan_fix).
//
// ISOLASI: test ini harus lulus DUA KALI berturut-turut di DB yang sama.
// wa_opt_outs bersifat global per nomor telepon dan tidak terikat user —
// nomor tetap akan sudah berstatus opt-out pada run kedua dan mengubah
// hitungan blast. Karena itu SEMUA nomor telepon tamu dibuat unik per
// run (pembangkit `phone` di bawah); tidak ada state global run lama
// yang bisa bocor ke run berikutnya. Aseri tidak dilemahkan sama sekali.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

// captureTemplateProvider adalah provider WA penangkap untuk test alur:
// mencatat pengiriman template (tanpa mengirim apa pun) dan bisa
// dipaksa gagal untuk menguji suspensi otomatis.
type captureTemplateProvider struct {
	mu    sync.Mutex
	sends []wa.TemplateMessage
	fail  bool
}

func (p *captureTemplateProvider) SendOTP(_ context.Context, _, _ string) error { return nil }

func (p *captureTemplateProvider) SendTemplate(_ context.Context, msg wa.TemplateMessage) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return "", fmt.Errorf("provider gagal (simulasi)")
	}
	p.sends = append(p.sends, msg)
	return fmt.Sprintf("prov-%d", len(p.sends)), nil
}

func (p *captureTemplateProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sends)
}

func (p *captureTemplateProvider) phones() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.sends))
	for _, m := range p.sends {
		out = append(out, m.To)
	}
	return out
}

func (p *captureTemplateProvider) setFail(f bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fail = f
}

func TestBlastQRFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Blast/QR")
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
		OTPPepper:         "pepper-khusus-blast-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:   "local",
		StorageLocalDir: t.TempDir(),
		PublicBaseURL:   "https://contoh.invalid",
	}

	// Provider penangkap (dipakai API + worker) + layanan blast dua sisi.
	prov := &captureTemplateProvider{}
	insertClient, err := jobs.NewInsertClient(apiPool)
	if err != nil {
		t.Fatal(err)
	}
	blastAPI := &blast.Service{
		Pool: apiPool, SystemPool: workerPool, Provider: prov,
		Logger: logger, Audit: auditW, BaseURL: cfg.PublicBaseURL,
		Enqueue: func(ctx context.Context, recipientID uuid.UUID) error {
			_, err := insertClient.Insert(ctx, jobs.WASendArgs{MessageID: recipientID},
				&river.InsertOpts{Queue: "wa", MaxAttempts: 5})
			return err
		},
	}
	blastWorker := &blast.Service{
		Pool: workerPool, SystemPool: workerPool, Provider: prov,
		Logger: logger, Audit: sysAuditW, BaseURL: cfg.PublicBaseURL,
	}

	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	mailCap := &captureMail{}
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: mailCap, Audit: auditW, Payments: paySvc, SystemPool: workerPool, Blast: blastAPI}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	// Worker River in-process (mengeksekusi job wa_send beneran).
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
	// runTag unik per run sampai mikrodetik (email user test tidak boleh
	// bertabrakan antar run di DB yang sama).
	runTag := time.Now().Format("20060102150405") + fmt.Sprintf("%06d", time.Now().UnixNano()%1_000_000)
	// phone membangkitkan nomor E.164 unik per run + unik per seq dalam
	// satu run: "+62812" + 6 digit acuan run + 3 digit urutan (14 digit,
	// lolos pola nomor blast). Lihat catatan ISOLASI di kepala berkas.
	phoneRun := int(time.Now().UnixNano() % 1_000_000)
	phone := func(seq int) string {
		return fmt.Sprintf("+62812%06d%03d", phoneRun, seq)
	}
	phoneA, phoneB := phone(1), phone(2)

	// ---------- helper lokal ----------
	paidInvitation := func(c *flowClient, email, pkg string) string {
		fx.register(c, email)
		ord := fx.createOrder(c, pkg)
		fake.setStatus(ord.publicCode, "00", ord.amount)
		amount := fmt.Sprintf("%d", ord.amount)
		st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, amount, "00", "REF-"+ord.publicCode))
		expect(t, st, 200, "callback lunas "+pkg, body)
		if got := fx.orderStatus(ord.publicCode); got != "fulfilled" {
			t.Fatalf("order %s harus fulfilled, dapat %s", pkg, got)
		}
		st, body = c.do("GET", "/v1/invitations", nil)
		expect(t, st, 200, "list invitations", body)
		var list struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &list); err != nil || len(list.Items) != 1 {
			t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
		}
		return list.Items[0].ID
	}
	createGuest := func(c *flowClient, invID, name, phone string) string {
		st, body := c.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{
			"name": name, "phone": phone,
		})
		expect(t, st, 200, "buat tamu "+name, body)
		var out struct {
			GuestID string `json:"guest_id"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.GuestID == "" {
			t.Fatalf("respons tamu tidak valid: %v (%s)", err, body)
		}
		return out.GuestID
	}
	waitBlast := func(c *flowClient, invID, blastID string) string {
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			st, body := c.do("GET", "/v1/invitations/"+invID+"/blasts/"+blastID, nil)
			if st != 200 {
				t.Fatalf("get blast gagal: %d %s", st, body)
			}
			var out struct {
				Blast struct {
					Status      string `json:"status"`
					SentCount   int    `json:"sent_count"`
					FailedCount int    `json:"failed_count"`
				} `json:"blast"`
			}
			if err := json.Unmarshal(body, &out); err != nil {
				t.Fatalf("respons blast bukan JSON: %v", err)
			}
			switch out.Blast.Status {
			case "done", "failed", "partially_failed":
				return out.Blast.Status
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("blast %s tidak selesai dalam 60 dtk", blastID)
		return ""
	}

	// ---------- user1 tingkat-2 (kuota 100, QR aktif) ----------
	user1 := newFlowClient(t, ts)
	inv1 := paidInvitation(user1, "blast1-"+runTag+"@qa.id", "tingkat-2")
	gA := createGuest(user1, inv1, "Tamu A", phoneA)
	gB := createGuest(user1, inv1, "Tamu B", phoneB)
	createGuest(user1, inv1, "Tamu Tanpa Nomor", "")
	createGuest(user1, inv1, "Tamu Duplikat", phoneA)

	// Blast 1: 4 tamu dipertimbangkan -> 2 terkirim (A,B), 2 skipped
	// (tanpa nomor + duplikat). Kuota tidak termakan skipped.
	st, body := user1.do("POST", "/v1/invitations/"+inv1+"/blast", map[string]any{
		"category": "invitation", "language": "id",
	})
	expect(t, st, 200, "blast 1", body)
	var blastOut struct {
		Blast struct {
			ID            string `json:"id"`
			Status        string `json:"status"`
			Total         int    `json:"total"`
			SkippedCount  int    `json:"skipped_count"`
			QuotaReserved int    `json:"quota_reserved"`
		} `json:"blast"`
		Recipients []struct {
			Phone  string `json:"phone_e164"`
			Status string `json:"status"`
		} `json:"recipients"`
	}
	if err := json.Unmarshal(body, &blastOut); err != nil {
		t.Fatalf("respons blast bukan JSON: %v (%s)", err, body)
	}
	if blastOut.Blast.Total != 4 || blastOut.Blast.SkippedCount != 2 || blastOut.Blast.QuotaReserved != 2 {
		t.Fatalf("blast 1 harus total=4 skipped=2 reserved=2, dapat %+v", blastOut.Blast)
	}
	if len(blastOut.Recipients) != 2 {
		t.Fatalf("blast 1 harus 2 recipient, dapat %d", len(blastOut.Recipients))
	}
	blast1 := blastOut.Blast.ID
	if got := waitBlast(user1, inv1, blast1); got != "done" {
		t.Fatalf("blast 1 harus done, dapat %s", got)
	}
	if n := prov.count(); n != 2 {
		t.Fatalf("provider harus dipanggil 2x, dipanggil %d", n)
	}
	for _, want := range []string{phoneA, phoneB} {
		found := false
		for _, p := range prov.phones() {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("provider tidak pernah dipanggil untuk %s", want)
		}
	}

	// ---------- STOP/opt-out dihormati ----------
	st, body = user1.do("POST", "/v1/wa/opt-out", map[string]any{"phone": phoneB})
	expect(t, st, 200, "opt-out B", body)
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/blast", map[string]any{
		"category": "rsvp_reminder", "language": "id",
	})
	expect(t, st, 200, "blast 2", body)
	if err := json.Unmarshal(body, &blastOut); err != nil {
		t.Fatalf("respons blast 2 bukan JSON: %v", err)
	}
	if blastOut.Blast.QuotaReserved != 1 || blastOut.Blast.SkippedCount != 3 {
		t.Fatalf("blast 2 harus reserved=1 skipped=3 (B opt-out), dapat %+v", blastOut.Blast)
	}
	if got := waitBlast(user1, inv1, blastOut.Blast.ID); got != "done" {
		t.Fatalf("blast 2 harus done, dapat %s", got)
	}
	if n := prov.count(); n != 3 {
		t.Fatalf("provider harus dipanggil 3x total (B tidak dikirim ulang), dipanggil %d", n)
	}

	// ---------- QA-BLAST-01: total daftar blast = jumlah keseluruhan ----------
	// (bukan ukuran halaman) — dengan limit=1, items 1 tapi total harus 2.
	st, body = user1.do("GET", "/v1/invitations/"+inv1+"/blasts?limit=1", nil)
	expect(t, st, 200, "list blasts limit=1", body)
	var blastsOut struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(body, &blastsOut); err != nil || len(blastsOut.Items) != 1 || blastsOut.Total != 2 {
		t.Fatalf("list blasts limit=1 harus 1 item + total=2: %v (%s)", err, body)
	}

	// ---------- IDOR blast ----------
	user2 := newFlowClient(t, ts)
	inv2 := paidInvitation(user2, "blast2-"+runTag+"@qa.id", "tingkat-1")
	st, body = user2.do("GET", "/v1/invitations/"+inv1+"/blasts/"+blast1, nil)
	expect(t, st, 404, "IDOR get blast", body)
	st, body = user2.do("POST", "/v1/invitations/"+inv1+"/blast", map[string]any{"category": "invitation"})
	expect(t, st, 404, "IDOR buat blast", body)

	// ---------- QR check-in (user1, T2) ----------
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/guests/"+gA+"/qr", nil)
	expect(t, st, 200, "generate QR A", body)
	var qrOut struct {
		Token   string `json:"token"`
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(body, &qrOut); err != nil || len(qrOut.Token) != 32 {
		t.Fatalf("token QR harus 32 hex: %v (%s)", err, body)
	}
	if !strings.Contains(qrOut.Payload, qrOut.Token) {
		t.Fatalf("payload QR harus memuat token: %s", qrOut.Payload)
	}
	st, body = user1.do("GET", "/v1/invitations/"+inv1+"/guests/"+gA+"/qr", nil)
	expect(t, st, 200, "info QR A", body)
	if !strings.Contains(string(body), `"issued":true`) {
		t.Fatalf("info QR harus issued=true: %s", body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": qrOut.Token})
	expect(t, st, 200, "check-in A", body)
	var checkOut struct {
		CheckedInAt      string `json:"checked_in_at"`
		AlreadyCheckedIn bool   `json:"already_checked_in"`
	}
	if err := json.Unmarshal(body, &checkOut); err != nil || checkOut.AlreadyCheckedIn || checkOut.CheckedInAt == "" {
		t.Fatalf("check-in pertama harus sukses bukan-ulang: %v (%s)", err, body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": qrOut.Token})
	expect(t, st, 200, "check-in A kedua", body)
	if err := json.Unmarshal(body, &checkOut); err != nil || !checkOut.AlreadyCheckedIn {
		t.Fatalf("check-in kedua harus already=true: %v (%s)", err, body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": "00000000000000000000000000000000"})
	expect(t, st, 404, "check-in token salah", body)
	st, body = user2.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": qrOut.Token})
	expect(t, st, 404, "IDOR check-in", body)
	// Regenerate: token lama mati.
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/guests/"+gA+"/qr", nil)
	expect(t, st, 200, "regenerate QR A", body)
	var qrOut2 struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &qrOut2); err != nil || qrOut2.Token == qrOut.Token {
		t.Fatalf("token QR baru harus berbeda: %v (%s)", err, body)
	}
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": qrOut.Token})
	expect(t, st, 404, "check-in token lama setelah regenerate", body)
	st, body = user1.do("GET", "/v1/invitations/"+inv1+"/checkins", nil)
	expect(t, st, 200, "daftar check-in", body)
	if !strings.Contains(string(body), `"checked_in":1`) || !strings.Contains(string(body), `"total_guests":4`) {
		t.Fatalf("daftar check-in harus 1/4: %s", body)
	}
	_ = gB

	// ---------- QR gate paket (user2, T1: qr_checkin=false) ----------
	g2 := createGuest(user2, inv2, "Tamu T1", phone(10))
	st, body = user2.do("POST", "/v1/invitations/"+inv2+"/guests/"+g2+"/qr", nil)
	expect(t, st, 403, "QR di T1 harus ditolak paket", body)

	// ---------- Kuota + konkurensi (user2, T1 kuota 25) ----------
	for i := 0; i < 25; i++ {
		createGuest(user2, inv2, fmt.Sprintf("Tamu %02d", i), phone(100+i))
	}
	// Dua blast bersamaan: tepat satu yang lolos (25), satunya 403 kuota habis.
	type blastRes struct {
		st   int
		body []byte
	}
	results := make(chan blastRes, 2)
	for i := 0; i < 2; i++ {
		go func() {
			st, body := user2.do("POST", "/v1/invitations/"+inv2+"/blast", map[string]any{
				"category": "invitation", "language": "id",
			})
			results <- blastRes{st, body}
		}()
	}
	var okCount, failCount int
	var blast2ID string
	for i := 0; i < 2; i++ {
		r := <-results
		if r.st == 200 {
			okCount++
			var o struct {
				Blast struct {
					ID string `json:"id"`
				} `json:"blast"`
			}
			_ = json.Unmarshal(r.body, &o)
			blast2ID = o.Blast.ID
		} else if r.st == 403 {
			failCount++
		} else {
			t.Fatalf("blast konkuren: status tak terduga %d: %s", r.st, r.body)
		}
	}
	if okCount != 1 || failCount != 1 {
		t.Fatalf("konkurensi kuota: harus 1 sukses + 1 gagal-403, dapat %d sukses %d gagal", okCount, failCount)
	}
	if got := waitBlast(user2, inv2, blast2ID); got != "done" {
		t.Fatalf("blast user2 harus done, dapat %s", got)
	}
	// Kuota sudah habis: blast berikutnya ditolak.
	st, body = user2.do("POST", "/v1/invitations/"+inv2+"/blast", map[string]any{"category": "invitation"})
	expect(t, st, 403, "blast setelah kuota habis", body)

	// ---------- Circuit breaker harian ----------
	// Batas harian tenant user1 diturunkan ke 4 (sudah terkirim 3 hari ini):
	// pembuatan blast lolos (3 < 4), kirim pertama lolos (3 -> 4), kirim
	// kedua terhenti breaker (4 >= 4) -> partially_failed.
	blastAPI.DailyTenantCapOverride = 4
	blastWorker.DailyTenantCapOverride = 4
	gC := createGuest(user1, inv1, "Tamu C", phone(3))
	gD := createGuest(user1, inv1, "Tamu D", phone(4))
	st, body = user1.do("POST", "/v1/invitations/"+inv1+"/blast", map[string]any{
		"category": "event_reminder", "language": "id", "guest_ids": []string{gC, gD},
	})
	expect(t, st, 200, "blast 3 (breaker)", body)
	if err := json.Unmarshal(body, &blastOut); err != nil {
		t.Fatalf("respons blast 3 bukan JSON: %v", err)
	}
	if got := waitBlast(user1, inv1, blastOut.Blast.ID); got != "partially_failed" {
		t.Fatalf("blast 3 harus partially_failed (breaker), dapat %s", got)
	}
	if n := prov.count(); n != 29 {
		t.Fatalf("provider harus 29 panggilan (28 + 1 sebelum breaker), dipanggil %d", n)
	}
	blastAPI.DailyTenantCapOverride = 0
	blastWorker.DailyTenantCapOverride = 0

	// ---------- Suspensi otomatis (provider gagal total) ----------
	user4 := newFlowClient(t, ts)
	inv4 := paidInvitation(user4, "blast4-"+runTag+"@qa.id", "tingkat-1")
	for i := 0; i < 6; i++ {
		createGuest(user4, inv4, fmt.Sprintf("Korban %d", i), phone(200+i))
	}
	prov.setFail(true)
	st, body = user4.do("POST", "/v1/invitations/"+inv4+"/blast", map[string]any{
		"category": "invitation", "language": "id",
	})
	expect(t, st, 200, "blast gagal-total", body)
	if err := json.Unmarshal(body, &blastOut); err != nil {
		t.Fatalf("respons blast 4 bukan JSON: %v", err)
	}
	if got := waitBlast(user4, inv4, blastOut.Blast.ID); got != "failed" {
		t.Fatalf("blast 4 harus failed, dapat %s", got)
	}
	prov.setFail(false)
	// Tenant tersuspensi: tercatat di DB + blast berikutnya ditolak 403.
	var suspended *string
	if err := migPool.QueryRow(ctx, "SELECT wa_suspended_at::text FROM users WHERE email = $1", "blast4-"+runTag+"@qa.id").Scan(&suspended); err != nil {
		t.Fatalf("baca suspensi: %v", err)
	}
	if suspended == nil {
		t.Fatalf("user4 harus tersuspensi setelah 6/6 gagal")
	}
	st, body = user4.do("POST", "/v1/invitations/"+inv4+"/blast", map[string]any{"category": "invitation"})
	expect(t, st, 403, "blast setelah suspensi", body)

	// ---------- Bahasa EN butuh dual language (user2 T1) ----------
	st, body = user2.do("POST", "/v1/invitations/"+inv2+"/blast", map[string]any{
		"category": "invitation", "language": "en",
	})
	if st != 403 {
		t.Fatalf("blast EN di T1 harus 403 (dual language), dapat %d: %s", st, body)
	}
}
