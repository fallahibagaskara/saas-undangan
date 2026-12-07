package httpapi

// Test alur Order & Pembayaran Duitku ujung-ke-ujung terhadap PostgreSQL
// nyata + server palsu Duitku (httptest) yang meniru kontrak POP, callback,
// dan transactionStatus — TANPA kredensial Duitku asli.
// Membutuhkan database scratch KOSONG + tiga DSN peran:
//
//	SAAS_TEST_DSN_MIGRATE=postgres://saas_migrate@127.0.0.1:5433/saas_undangan_pay?sslmode=disable
//	SAAS_TEST_DSN_API=postgres://saas_api@127.0.0.1:5433/saas_undangan_pay?sslmode=disable
//	SAAS_TEST_DSN_WORKER=postgres://saas_worker@127.0.0.1:5433/saas_undangan_pay?sslmode=disable
//
// Lewati (skip) bila env tidak diisi. Skenario yang diuji (PRD-v2 §5.3,
// security-review-v2 §3):
//   - seed paket 149/299/449rb + kuota blast 25/100/200
//   - buat order -> POP -> pending_payment; IDOR antar-user (404)
//   - callback valid -> fulfilled tepat satu kali; duplikat -> tetap satu
//   - race 10 callback paralel -> tepat satu fulfillment
//   - signature salah / nominal salah / format "300000.00" -> ditolak 400
//   - re-query gagal -> 502, order tetap pending, TANPA baris ledger;
//     retry setelah pulih -> fulfilled (bukti tidak ada ledger setengah jalan)
//   - re-query gagal (02) -> payment failed, order CANCELLED (QA-PAY-03),
//     dan late success pada order cancelled TIDAK mengaktivasi (late_success)
//   - re-query pending (01) padahal callback resultCode 00 -> TIDAK fulfill
//     (badan callback bukan bukti bayar); callback IDENTIK berikutnya
//     setelah re-query menjadi 00 HARUS fulfilled (regresi QA-PAY-01:
//     kunci ledger kini memuat hasil re-query, REF:00:01 != REF:00:00)
//   - CreateInvoice gagal -> 502, order draft dibatalkan kompensasi +
//     payment failed (QA-PAY-04)
//   - rekonsiliasi: pending lama + status 00 -> fulfilled; kedaluwarsa;
//     late success (lunas setelah expired) -> TIDAK diaktivasi senyap
//   - OBS-01: RLS account_tokens/login_counters/audit_chain_head +
//     policy orders_system_worker

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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

const (
	testMerchantCode = "DTEST"
	testMerchantKey  = "kunci-test-rahasia-jangan-dipakai-produksi"
)

// ---------- server palsu Duitku ----------

type fakeDuitku struct {
	mu         sync.Mutex
	statuses   map[string]string // merchantOrderId -> statusCode ("00"/"01"/"02")
	amounts    map[string]int64
	failCreate bool
	failStatus bool
	creates    int
	statusHits int
}

func (f *fakeDuitku) setStatus(orderCode, code string, amount int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statuses == nil {
		f.statuses = map[string]string{}
		f.amounts = map[string]int64{}
	}
	f.statuses[orderCode] = code
	f.amounts[orderCode] = amount
}

func (f *fakeDuitku) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/merchant/createInvoice":
		f.mu.Lock()
		fail := f.failCreate
		f.mu.Unlock()
		if fail {
			http.Error(w, "duitku palsu: createInvoice gagal", http.StatusInternalServerError)
			return
		}
		ts := r.Header.Get("x-duitku-timestamp")
		mc := r.Header.Get("x-duitku-merchantcode")
		sig := r.Header.Get("x-duitku-signature")
		sum := sha256.Sum256([]byte(mc + ts + testMerchantKey))
		if mc != testMerchantCode || ts == "" || sig != hex.EncodeToString(sum[:]) {
			http.Error(w, "signature POP salah", http.StatusUnauthorized)
			return
		}
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "body bukan JSON", http.StatusBadRequest)
			return
		}
		orderID, _ := in["merchantOrderId"].(string)
		if orderID == "" {
			http.Error(w, "merchantOrderId kosong", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.creates++
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"statusCode": "00", "statusMessage": "OK",
			"reference":  "REF-" + orderID,
			"paymentUrl": "https://bayar.duitku.test/" + orderID,
		})
	case "/api/merchant/transactionStatus":
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "body bukan JSON", http.StatusBadRequest)
			return
		}
		orderID, _ := in["merchantOrderId"].(string)
		mc, _ := in["merchantCode"].(string)
		sig, _ := in["signature"].(string)
		sum := md5.Sum([]byte(mc + orderID + testMerchantKey))
		if mc != testMerchantCode || sig != hex.EncodeToString(sum[:]) {
			http.Error(w, "signature status salah", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		fail := f.failStatus
		code, ok := f.statuses[orderID]
		amount := f.amounts[orderID]
		f.statusHits++
		f.mu.Unlock()
		if fail {
			http.Error(w, "duitku palsu: transactionStatus gagal", http.StatusInternalServerError)
			return
		}
		if !ok {
			code = "01" // belum dikenal = pending
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"merchantOrderId": orderID,
			"reference":       "REF-" + orderID,
			"amount":          amount,
			"statusCode":      code,
			"statusMessage":   "test",
		})
	default:
		http.NotFound(w, r)
	}
}

func callbackSig(amount, orderID string) string {
	sum := md5.Sum([]byte(testMerchantCode + amount + orderID + testMerchantKey))
	return hex.EncodeToString(sum[:])
}

// ---------- helper test ----------

type payFixture struct {
	t          *testing.T
	ts         *httptest.Server
	migPool    *pgxpool.Pool
	apiPool    *pgxpool.Pool
	workerPool *pgxpool.Pool
	fake       *fakeDuitku
	paySvc     *payments.Service
	ctx        context.Context
}

func (f *payFixture) postForm(path string, form url.Values) (int, []byte) {
	req, err := http.NewRequest(http.MethodPost, f.ts.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := f.ts.Client().Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func (f *payFixture) callbackForm(orderCode, amount, resultCode, reference string) url.Values {
	v := url.Values{}
	v.Set("merchantCode", testMerchantCode)
	v.Set("amount", amount)
	v.Set("merchantOrderId", orderCode)
	v.Set("paymentCode", "QRIS")
	v.Set("resultCode", resultCode)
	v.Set("reference", reference)
	v.Set("signature", callbackSig(amount, orderCode))
	return v
}

func (f *payFixture) sqlOne(query string, args ...any) int64 {
	var n int64
	if err := f.migPool.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatalf("sql %q: %v", query, err)
	}
	return n
}

func (f *payFixture) orderStatus(publicCode string) string {
	var st string
	if err := f.migPool.QueryRow(f.ctx, "SELECT status FROM orders WHERE public_code = $1", publicCode).Scan(&st); err != nil {
		f.t.Fatalf("orderStatus %s: %v", publicCode, err)
	}
	return st
}

func (f *payFixture) paymentStatus(orderCode string) string {
	var st string
	err := f.migPool.QueryRow(f.ctx,
		"SELECT p.status FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_code = $1 ORDER BY p.created_at DESC LIMIT 1",
		orderCode).Scan(&st)
	if err != nil {
		f.t.Fatalf("paymentStatus %s: %v", orderCode, err)
	}
	return st
}

// latestOrderForUser mengembalikan (public_code, status) order terbaru user
// berdasarkan email — dipakai skenario QA-PAY-04 yang respons error-nya
// tidak memuat public_code.
func (f *payFixture) latestOrderForUser(email string) (string, string) {
	var code, st string
	err := f.migPool.QueryRow(f.ctx,
		"SELECT o.public_code, o.status FROM orders o JOIN users u ON u.id = o.user_id WHERE u.email = $1 ORDER BY o.created_at DESC LIMIT 1",
		email).Scan(&code, &st)
	if err != nil {
		f.t.Fatalf("latestOrderForUser %s: %v", email, err)
	}
	return code, st
}

type orderCreated struct {
	id         string
	publicCode string
	amount     int64
	status     string
	paymentURL string
}

func (f *payFixture) createOrder(c *flowClient, pkgCode string) orderCreated {
	st, body := c.do("POST", "/v1/orders", map[string]any{"package_code": pkgCode})
	expect(f.t, st, 200, "buat order "+pkgCode, body)
	var out struct {
		OrderID    string `json:"order_id"`
		PublicCode string `json:"public_code"`
		AmountIdr  int64  `json:"amount_idr"`
		Status     string `json:"status"`
		PaymentURL string `json:"payment_url"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		f.t.Fatalf("respons order bukan JSON: %v (%s)", err, body)
	}
	if out.Status != "pending_payment" {
		f.t.Fatalf("order baru harus pending_payment, dapat %s", out.Status)
	}
	if !strings.HasPrefix(out.PaymentURL, "https://bayar.duitku.test/") {
		f.t.Fatalf("payment_url palsu tidak sesuai: %s", out.PaymentURL)
	}
	return orderCreated{id: out.OrderID, publicCode: out.PublicCode, amount: out.AmountIdr, status: out.Status, paymentURL: out.PaymentURL}
}

func (f *payFixture) register(c *flowClient, email string) {
	st, body := c.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": "Sore-Hujan!Kopi77", "display_name": "Pay QA",
	})
	expect(f.t, st, 200, "register "+email, body)
}

// ---------- test utama ----------

func TestPaymentsFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Duitku")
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
		OTPPepper:         "pepper-khusus-pay-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
	}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	mailCap := &captureMail{}
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: mailCap, Audit: auditW, Payments: paySvc, SystemPool: workerPool}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	user1 := newFlowClient(t, ts)
	user2 := newFlowClient(t, ts)
	// Email unik per run agar test dapat diulang pada DB scratch yang sama.
	runTag := time.Now().Format("20060102150405")
	fx.register(user1, "pay1-"+runTag+"@qa.id")
	fx.register(user2, "pay2-"+runTag+"@qa.id")

	// --- seed paket ---
	st, body := user1.do("GET", "/v1/packages", nil)
	expect(t, st, 200, "daftar paket", body)
	var pkgs struct {
		Packages []struct {
			Code     string         `json:"code"`
			PriceIdr int64          `json:"price_idr"`
			Limits   map[string]any `json:"limits"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(body, &pkgs); err != nil {
		t.Fatalf("paket bukan JSON: %v", err)
	}
	if len(pkgs.Packages) != 3 {
		t.Fatalf("paket aktif: %d, harap 3", len(pkgs.Packages))
	}
	wantPrice := map[string]int64{"tingkat-1": 149000, "tingkat-2": 299000, "tingkat-3": 449000}
	wantBlast := map[string]float64{"tingkat-1": 25, "tingkat-2": 100, "tingkat-3": 200}
	for _, p := range pkgs.Packages {
		if wantPrice[p.Code] != p.PriceIdr {
			t.Fatalf("paket %s harga %d, harap %d", p.Code, p.PriceIdr, wantPrice[p.Code])
		}
		if p.Limits["wa_blast_quota"] != wantBlast[p.Code] {
			t.Fatalf("paket %s kuota blast %v, harap %v", p.Code, p.Limits["wa_blast_quota"], wantBlast[p.Code])
		}
	}

	// --- buat order A (tingkat-1) ---
	ordA := fx.createOrder(user1, "tingkat-1")
	if ordA.amount != 149000 {
		t.Fatalf("order A amount %d, harap 149000", ordA.amount)
	}
	st, body = user1.do("GET", "/v1/orders/"+ordA.id, nil)
	expect(t, st, 200, "GET order A", body)
	st, body = user1.do("GET", "/v1/orders", nil)
	expect(t, st, 200, "list order user1", body)
	if !strings.Contains(string(body), ordA.publicCode) {
		t.Fatalf("list order harus memuat %s: %s", ordA.publicCode, body)
	}

	// --- IDOR: user2 tidak boleh melihat order user1 ---
	st, body = user2.do("GET", "/v1/orders/"+ordA.id, nil)
	expect(t, st, 404, "IDOR GET order orang lain", body)
	st, body = user2.do("GET", "/v1/orders", nil)
	expect(t, st, 200, "list order user2", body)
	if strings.Contains(string(body), ordA.publicCode) {
		t.Fatalf("list order user2 tidak boleh memuat order user1: %s", body)
	}

	// --- input bisnis: paket tak dikenal -> 400; format -> 422 ---
	st, body = user1.do("POST", "/v1/orders", map[string]any{"package_code": "tingkat-99"})
	expect(t, st, 400, "paket tak dikenal", body)
	st, body = user1.do("POST", "/v1/orders", map[string]any{"package_code": "TINGKAT 1!"})
	expect(t, st, 422, "package_code format salah", body)
	st, body = user1.do("POST", "/v1/orders", map[string]any{"package_code": "tingkat-1", "receipt_email": "bukan-email"})
	expect(t, st, 422, "receipt_email format salah", body)

	// --- callback valid A -> fulfilled ---
	fake.setStatus(ordA.publicCode, "00", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordA.publicCode, "149000", "00", "REF-"+ordA.publicCode))
	expect(t, st, 200, "callback valid A", []byte(body))
	if string(body) != "SUCCESS" {
		t.Fatalf("callback sukses harus membalas SUCCESS, dapat %q", body)
	}
	if got := fx.orderStatus(ordA.publicCode); got != "fulfilled" {
		t.Fatalf("order A harus fulfilled, dapat %s", got)
	}
	if got := fx.paymentStatus(ordA.publicCode); got != "success" {
		t.Fatalf("payment A harus success, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE event_key = $1", "REF-"+ordA.publicCode+":00:00"); n != 1 {
		t.Fatalf("webhook_events A: %d, harap 1", n)
	}
	if n := fx.sqlOne("SELECT count(*) FROM audit_logs WHERE action = 'order.fulfilled' AND target_id = $1", ordA.publicCode); n != 1 {
		t.Fatalf("audit order.fulfilled A: %d, harap 1", n)
	}

	// --- duplikat callback A -> tetap satu fulfillment ---
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordA.publicCode, "149000", "00", "REF-"+ordA.publicCode))
	expect(t, st, 200, "callback duplikat A", []byte(body))
	if n := fx.sqlOne("SELECT count(*) FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_code = $1 AND p.status = 'success'", ordA.publicCode); n != 1 {
		t.Fatalf("payment sukses A setelah duplikat: %d, harap 1", n)
	}

	// --- race: 10 callback paralel untuk order B ---
	ordB := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ordB.publicCode, "00", 299000)
	formB := fx.callbackForm(ordB.publicCode, "299000", "00", "REF-"+ordB.publicCode)
	var wg sync.WaitGroup
	statuses := make([]int, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s, _ := fx.postForm("/v1/payments/callback", formB)
			statuses[idx] = s
		}(i)
	}
	wg.Wait()
	for i, s := range statuses {
		if s != 200 {
			t.Fatalf("race callback B[%d]: status %d, harap 200", i, s)
		}
	}
	if got := fx.orderStatus(ordB.publicCode); got != "fulfilled" {
		t.Fatalf("order B harus fulfilled setelah race, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_code = $1 AND p.status = 'success'", ordB.publicCode); n != 1 {
		t.Fatalf("payment sukses B setelah race: %d, harap 1", n)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE event_key = $1", "REF-"+ordB.publicCode+":00:00"); n != 1 {
		t.Fatalf("webhook_events B setelah race: %d, harap 1", n)
	}

	// --- signature salah / nominal salah / format desimal -> 400, tetap pending ---
	ordC := fx.createOrder(user1, "tingkat-1")
	badForm := fx.callbackForm(ordC.publicCode, "149000", "00", "REF-"+ordC.publicCode)
	badForm.Set("signature", "00000000000000000000000000000000")
	st, _ = fx.postForm("/v1/payments/callback", badForm)
	expect(t, st, 400, "callback signature salah", []byte("x"))
	if got := fx.orderStatus(ordC.publicCode); got != "pending_payment" {
		t.Fatalf("order C harus tetap pending setelah signature salah, dapat %s", got)
	}
	st, _ = fx.postForm("/v1/payments/callback", fx.callbackForm(ordC.publicCode, "149001", "00", "REF-"+ordC.publicCode))
	expect(t, st, 400, "callback nominal salah", []byte("x"))
	st, _ = fx.postForm("/v1/payments/callback", fx.callbackForm(ordC.publicCode, "149000.00", "00", "REF-"+ordC.publicCode))
	expect(t, st, 400, "callback amount desimal", []byte("x"))
	if got := fx.orderStatus(ordC.publicCode); got != "pending_payment" {
		t.Fatalf("order C harus tetap pending setelah nominal salah, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE payload->>'merchantOrderId' = $1", ordC.publicCode); n != 0 {
		t.Fatalf("callback ditolak tidak boleh menulis ledger: %d baris", n)
	}

	// --- re-query gagal -> 502, tanpa ledger; retry setelah pulih -> fulfilled ---
	fake.setStatus(ordC.publicCode, "00", 149000)
	fake.mu.Lock()
	fake.failStatus = true
	fake.mu.Unlock()
	st, _ = fx.postForm("/v1/payments/callback", fx.callbackForm(ordC.publicCode, "149000", "00", "REF-"+ordC.publicCode))
	expect(t, st, 502, "callback saat re-query gagal", []byte("x"))
	if got := fx.orderStatus(ordC.publicCode); got != "pending_payment" {
		t.Fatalf("order C harus tetap pending setelah re-query gagal, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE payload->>'merchantOrderId' = $1", ordC.publicCode); n != 0 {
		t.Fatalf("re-query gagal tidak boleh menulis ledger: %d baris", n)
	}
	fake.mu.Lock()
	fake.failStatus = false
	fake.mu.Unlock()
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordC.publicCode, "149000", "00", "REF-"+ordC.publicCode))
	expect(t, st, 200, "retry callback C setelah pulih", []byte(body))
	if got := fx.orderStatus(ordC.publicCode); got != "fulfilled" {
		t.Fatalf("order C harus fulfilled setelah retry, dapat %s", got)
	}

	// --- re-query gagal final (02) -> payment failed, order CANCELLED (QA-PAY-03) ---
	ordD := fx.createOrder(user1, "tingkat-1")
	fake.setStatus(ordD.publicCode, "02", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordD.publicCode, "149000", "01", "REF-"+ordD.publicCode))
	expect(t, st, 200, "callback re-query gagal final", []byte(body))
	if got := fx.orderStatus(ordD.publicCode); got != "cancelled" {
		t.Fatalf("order D harus cancelled (pembayaran gagal final), dapat %s", got)
	}
	if got := fx.paymentStatus(ordD.publicCode); got != "failed" {
		t.Fatalf("payment D harus failed, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM audit_logs WHERE action = 'order.cancelled' AND target_id = $1", ordD.publicCode); n != 1 {
		t.Fatalf("audit order.cancelled D: %d, harap 1", n)
	}

	// --- late success pada order cancelled -> TIDAK diaktivasi (late_success) ---
	fake.setStatus(ordD.publicCode, "00", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordD.publicCode, "149000", "00", "REF-"+ordD.publicCode))
	expect(t, st, 200, "callback late success pada order cancelled", []byte(body))
	if got := fx.orderStatus(ordD.publicCode); got != "cancelled" {
		t.Fatalf("order D harus TETAP cancelled setelah late success, dapat %s", got)
	}
	if got := fx.paymentStatus(ordD.publicCode); got == "success" {
		t.Fatalf("payment D tidak boleh success setelah late success")
	}
	if n := fx.sqlOne("SELECT count(*) FROM audit_logs WHERE action = 'payment.late_success' AND target_id = $1", ordD.publicCode); n != 1 {
		t.Fatalf("audit payment.late_success D: %d, harap 1", n)
	}

	// --- re-query pending (01) padahal callback resultCode 00 -> TIDAK fulfill ---
	ordE := fx.createOrder(user1, "tingkat-1")
	fake.setStatus(ordE.publicCode, "01", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordE.publicCode, "149000", "00", "REF-"+ordE.publicCode))
	expect(t, st, 200, "callback re-query pending", []byte(body))
	if got := fx.orderStatus(ordE.publicCode); got != "pending_payment" {
		t.Fatalf("order E harus tetap pending (re-query pending), dapat %s", got)
	}
	if got := fx.paymentStatus(ordE.publicCode); got != "pending" {
		t.Fatalf("payment E harus tetap pending, dapat %s", got)
	}

	// --- REGRESI QA-PAY-01: callback IDENTIK setelah re-query menjadi 00
	//     HARUS fulfilled (tanpa menunggu rekonsiliasi). Callback pertama
	//     mencatat REF:00:01 (pending); yang kedua mencatat REF:00:00 —
	//     kunci berbeda, jadi bukan duplikat. ---
	fake.setStatus(ordE.publicCode, "00", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordE.publicCode, "149000", "00", "REF-"+ordE.publicCode))
	expect(t, st, 200, "callback identik kedua setelah re-query sukses (QA-PAY-01)", []byte(body))
	if string(body) != "SUCCESS" {
		t.Fatalf("callback kedua QA-PAY-01 harus membalas SUCCESS, dapat %q", body)
	}
	if got := fx.orderStatus(ordE.publicCode); got != "fulfilled" {
		t.Fatalf("order E harus fulfilled lewat callback kedua (QA-PAY-01), dapat %s", got)
	}
	if got := fx.paymentStatus(ordE.publicCode); got != "success" {
		t.Fatalf("payment E harus success, dapat %s", got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_code = $1 AND p.status = 'success'", ordE.publicCode); n != 1 {
		t.Fatalf("payment sukses E setelah callback kedua: %d, harap 1 (tanpa aktivasi ganda)", n)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE payload->>'merchantOrderId' = $1", ordE.publicCode); n != 2 {
		t.Fatalf("webhook_events E: %d, harap 2 (REF:00:01 pending + REF:00:00 sukses)", n)
	}
	if n := fx.sqlOne("SELECT count(*) FROM webhook_events WHERE event_key = $1", "REF-"+ordE.publicCode+":00:00"); n != 1 {
		t.Fatalf("webhook_events E kunci sukses: %d, harap 1", n)
	}
	// Callback ketiga yang benar-benar identik (re-query tetap 00) tetap
	// didedup — tidak ada fulfillment kedua.
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordE.publicCode, "149000", "00", "REF-"+ordE.publicCode))
	expect(t, st, 200, "callback ketiga identik (dedup tetap bekerja)", []byte(body))
	if n := fx.sqlOne("SELECT count(*) FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_code = $1 AND p.status = 'success'", ordE.publicCode); n != 1 {
		t.Fatalf("payment sukses E setelah callback ketiga: %d, harap 1", n)
	}

	// --- QA-PAY-04: CreateInvoice gagal -> 502, draft dibatalkan kompensasi ---
	fake.mu.Lock()
	fake.failCreate = true
	fake.mu.Unlock()
	st, _ = user1.do("POST", "/v1/orders", map[string]any{"package_code": "tingkat-1"})
	expect(t, st, 502, "buat order saat CreateInvoice gagal", []byte("x"))
	fake.mu.Lock()
	fake.failCreate = false
	fake.mu.Unlock()
	failedCode, failedStatus := fx.latestOrderForUser("pay1-" + runTag + "@qa.id")
	if failedStatus != "cancelled" {
		t.Fatalf("order gagal POP %s harus cancelled (kompensasi QA-PAY-04), dapat %s", failedCode, failedStatus)
	}
	if got := fx.paymentStatus(failedCode); got != "failed" {
		t.Fatalf("payment order gagal POP %s harus failed, dapat %s", failedCode, got)
	}
	if n := fx.sqlOne("SELECT count(*) FROM audit_logs WHERE action = 'order.cancelled' AND target_id = $1", failedCode); n != 1 {
		t.Fatalf("audit order.cancelled order gagal POP: %d, harap 1", n)
	}
	// Tidak ada draft menggantung untuk user1 setelah kompensasi.
	if n := fx.sqlOne("SELECT count(*) FROM orders o JOIN users u ON u.id = o.user_id WHERE u.email = $1 AND o.status = 'draft'", "pay1-"+runTag+"@qa.id"); n != 0 {
		t.Fatalf("draft menggantung user1 setelah QA-PAY-04: %d, harap 0", n)
	}

	// --- rekonsiliasi: pending lama + status 00 -> fulfilled ---
	ordF := fx.createOrder(user1, "tingkat-2")
	fake.setStatus(ordF.publicCode, "00", 299000)
	// Buat order tampak berumur >10 menit agar masuk kriteria rekonsiliasi.
	if _, err := migPool.Exec(ctx, "UPDATE orders SET created_at = now() - interval '11 minutes' WHERE public_code = $1", ordF.publicCode); err != nil {
		t.Fatalf("age order F: %v", err)
	}
	stats, err := paySvc.Reconcile(ctx)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if stats.Fulfilled < 1 {
		t.Fatalf("Reconcile harus memenuhi >=1 order, dapat %+v", stats)
	}
	if got := fx.orderStatus(ordF.publicCode); got != "fulfilled" {
		t.Fatalf("order F harus fulfilled via rekonsiliasi, dapat %s", got)
	}

	// --- kedaluwarsa: order lewat batas bayar -> expired ---
	ordG := fx.createOrder(user1, "tingkat-1")
	if _, err := migPool.Exec(ctx, "UPDATE orders SET expires_at = now() - interval '1 hour' WHERE public_code = $1", ordG.publicCode); err != nil {
		t.Fatalf("expire order G: %v", err)
	}
	stats, err = paySvc.Reconcile(ctx)
	if err != nil {
		t.Fatalf("Reconcile kedaluwarsa: %v", err)
	}
	if stats.Expired < 1 {
		t.Fatalf("Reconcile harus mengkedaluwarsakan >=1 order, dapat %+v", stats)
	}
	if got := fx.orderStatus(ordG.publicCode); got != "expired" {
		t.Fatalf("order G harus expired, dapat %s", got)
	}

	// --- late success: lunas setelah expired -> TIDAK diaktivasi senyap ---
	fake.setStatus(ordG.publicCode, "00", 149000)
	st, body = fx.postForm("/v1/payments/callback", fx.callbackForm(ordG.publicCode, "149000", "00", "REF-"+ordG.publicCode))
	expect(t, st, 200, "callback late success", []byte(body))
	if got := fx.orderStatus(ordG.publicCode); got != "expired" {
		t.Fatalf("order G harus TETAP expired setelah late success, dapat %s", got)
	}
	if got := fx.paymentStatus(ordG.publicCode); got == "success" {
		t.Fatalf("payment G tidak boleh success setelah late success")
	}
	if n := fx.sqlOne("SELECT count(*) FROM audit_logs WHERE action = 'payment.late_success' AND target_id = $1", ordG.publicCode); n != 1 {
		t.Fatalf("audit payment.late_success G: %d, harap 1", n)
	}

	// --- OBS-01: RLS tabel layanan ---
	var rls bool
	for _, tbl := range []string{"account_tokens", "login_counters", "audit_chain_head"} {
		if err := migPool.QueryRow(ctx, "SELECT relrowsecurity FROM pg_class WHERE relname = $1", tbl).Scan(&rls); err != nil || !rls {
			t.Fatalf("RLS %s harus aktif: rls=%v err=%v", tbl, rls, err)
		}
	}
	if n := fx.sqlOne("SELECT count(*) FROM pg_policies WHERE tablename = 'orders' AND policyname = 'orders_system_worker'"); n != 1 {
		t.Fatalf("policy orders_system_worker harus ada: %d", n)
	}
	// api BOLEH membaca tabel layanan (policy USING true); worker TIDAK BOLEH.
	if _, err := apiPool.Exec(ctx, "SELECT count(*) FROM account_tokens"); err != nil {
		t.Fatalf("saas_api harus bisa SELECT account_tokens: %v", err)
	}
	if _, err := workerPool.Exec(ctx, "SELECT count(*) FROM account_tokens"); err == nil {
		t.Fatal("saas_worker TIDAK BOLEH bisa SELECT account_tokens (RLS lapis kedua)")
	}
	if _, err := workerPool.Exec(ctx, "SELECT count(*) FROM audit_chain_head"); err != nil {
		t.Fatalf("saas_worker harus bisa SELECT audit_chain_head: %v", err)
	}
	if _, err := workerPool.Exec(ctx, "SELECT count(*) FROM orders"); err != nil {
		t.Fatalf("saas_worker harus bisa SELECT orders (policy sistem): %v", err)
	}
}
