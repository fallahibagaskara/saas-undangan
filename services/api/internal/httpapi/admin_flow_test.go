package httpapi

// Test alur Panel Admin + 2FA TOTP ujung-ke-ujung terhadap PostgreSQL nyata.
// Membutuhkan database scratch KOSONG; migrasi dijalankan oleh test sendiri.
// Lewati (skip) bila env tidak diisi:
//
//	SAAS_TEST_DSN_MIGRATE=postgres://saas_migrate@127.0.0.1:5433/saas_undangan_admin?sslmode=disable
//	SAAS_TEST_DSN_API=postgres://saas_api@127.0.0.1:5433/saas_undangan_admin?sslmode=disable
//	SAAS_TEST_DSN_WORKER=postgres://saas_worker@127.0.0.1:5433/saas_undangan_admin?sslmode=disable

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/totp"
)

func TestAdminFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur Admin")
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
	// Verifikasi migrasi 00013 masuk.
	var ver int
	if err := migPool.QueryRow(ctx, "SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY version_id DESC LIMIT 1").Scan(&ver); err != nil || ver < 13 {
		t.Fatalf("versi migrasi harus >= 13, dapat %d (%v)", ver, err)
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

	totpKey, err := totp.RandomKey()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		AdminSessionTTL:   8 * time.Hour,
		AdminTOTPKey:      totpKey,
		OTPPepper:         "pepper-khusus-admin-test-1234567890",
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

	// ---------- helper lokal ----------
	promote := func(email, role string) {
		if _, err := migPool.Exec(ctx, "UPDATE users SET role = $2 WHERE email = $1", email, role); err != nil {
			t.Fatalf("promote %s: %v", email, err)
		}
	}
	login := func(c *flowClient, email string) map[string]any {
		st, body := c.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "Sore-Hujan!Kopi77"})
		expect(t, st, 200, "login "+email, body)
		// Respons login adalah userDTO langsung (huma memakai nilai field
		// Body sebagai body; tag json pada field Body diabaikan).
		var out map[string]any
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("respons login bukan JSON: %v", err)
		}
		return out
	}
	// setupAdmin: register -> promosikan -> login -> setup TOTP ->
	// verify-setup -> kembalikan klien dengan sesi terverifikasi 2FA +
	// satu kode pemulihan yang belum terpakai.
	setupAdmin := func(email string) (*flowClient, string) {
		c := newFlowClient(t, ts)
		fx.register(c, email)
		promote(email, "admin")
		// Sesi dari register kini membawa peran admin (role dibaca dari DB).
		st, body := c.do("POST", "/v1/auth/totp/setup", map[string]any{})
		expect(t, st, 200, "totp setup "+email, body)
		var setup struct {
			Secret     string `json:"secret"`
			OTPAuthURL string `json:"otpauth_url"`
		}
		if err := json.Unmarshal(body, &setup); err != nil || setup.Secret == "" {
			t.Fatalf("respons setup TOTP tidak valid: %v (%s)", err, body)
		}
		if !strings.HasPrefix(setup.OTPAuthURL, "otpauth://totp/") {
			t.Fatalf("otpauth_url tidak valid: %s", setup.OTPAuthURL)
		}
		code, err := totp.GenerateCode(setup.Secret, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		st, body = c.do("POST", "/v1/auth/totp/verify-setup", map[string]any{"code": code})
		expect(t, st, 200, "totp verify-setup "+email, body)
		var vs struct {
			RecoveryCodes []string `json:"recovery_codes"`
		}
		if err := json.Unmarshal(body, &vs); err != nil || len(vs.RecoveryCodes) != 10 {
			t.Fatalf("kode pemulihan harus 10, dapat %v (%s)", vs.RecoveryCodes, body)
		}
		st, body = c.do("GET", "/v1/admin/stats", nil)
		expect(t, st, 200, "admin stats setelah 2FA "+email, body)
		return c, vs.RecoveryCodes[0]
	}
	paidOrder := func(c *flowClient, email string) string {
		ord := fx.createOrder(c, "tingkat-1")
		fake.setStatus(ord.publicCode, "00", ord.amount)
		amount := fmt.Sprintf("%d", ord.amount)
		st, body := fx.postForm("/v1/payments/callback", fx.callbackForm(ord.publicCode, amount, "00", "REF-"+ord.publicCode))
		expect(t, st, 200, "callback lunas", body)
		if got := fx.orderStatus(ord.publicCode); got != "fulfilled" {
			t.Fatalf("order harus fulfilled, dapat %s", got)
		}
		return ord.publicCode
	}
	adminID := func(email string) string {
		var id string
		if err := migPool.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", email).Scan(&id); err != nil {
			t.Fatalf("adminID %s: %v", email, err)
		}
		return id
	}
	orderID := func(publicCode string) string {
		var id string
		if err := migPool.QueryRow(ctx, "SELECT id FROM orders WHERE public_code = $1", publicCode).Scan(&id); err != nil {
			t.Fatalf("orderID %s: %v", publicCode, err)
		}
		return id
	}

	// ---------- 1. Customer tidak boleh masuk admin ----------
	custEmail := "cust-admin-" + runTag + "@qa.id"
	cust := newFlowClient(t, ts)
	fx.register(cust, custEmail)
	st, body := cust.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 403, "customer ditolak admin", body)
	st, body = cust.do("GET", "/v1/admin/users", nil)
	expect(t, st, 403, "customer ditolak list users", body)

	// ---------- 2. Admin tanpa 2FA: login OK tapi route admin 403 ----------
	adminAEmail := "admin-a-" + runTag + "@qa.id"
	adminA := newFlowClient(t, ts)
	fx.register(adminA, adminAEmail)
	promote(adminAEmail, "admin")
	user := login(adminA, adminAEmail)
	if user["totp_setup_required"] != true {
		t.Fatalf("login admin tanpa TOTP harus totp_setup_required=true, dapat %v", user)
	}
	st, body = adminA.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 403, "admin tanpa 2FA ditolak", body)
	if !strings.Contains(string(body), "2FA") {
		t.Fatalf("pesan 403 harus menyebut 2FA: %s", body)
	}
	// Setup dengan kode salah -> 401; kode benar -> 200 + 10 kode pemulihan.
	st, body = adminA.do("POST", "/v1/auth/totp/setup", map[string]any{})
	expect(t, st, 200, "totp setup admin A", body)
	var setupA struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &setupA); err != nil || setupA.Secret == "" {
		t.Fatalf("setup A tidak valid: %v", err)
	}
	st, body = adminA.do("POST", "/v1/auth/totp/verify-setup", map[string]any{"code": "000000"})
	expect(t, st, 401, "verify-setup kode salah", body)
	codeA, _ := totp.GenerateCode(setupA.Secret, time.Now())
	st, body = adminA.do("POST", "/v1/auth/totp/verify-setup", map[string]any{"code": codeA})
	expect(t, st, 200, "verify-setup admin A", body)
	var vsA struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal(body, &vsA); err != nil || len(vsA.RecoveryCodes) != 10 {
		t.Fatalf("kode pemulihan A harus 10: %v", err)
	}
	recoveryA := vsA.RecoveryCodes[0]
	st, body = adminA.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 200, "admin A masuk setelah 2FA", body)

	// ---------- 3. Login baru: totp_required sampai verify ----------
	adminA2 := newFlowClient(t, ts)
	user = login(adminA2, adminAEmail)
	if user["totp_required"] != true {
		t.Fatalf("login ulang admin harus totp_required=true, dapat %v", user)
	}
	st, body = adminA2.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 403, "sesi password-only ditolak admin", body)
	st, body = adminA2.do("POST", "/v1/auth/totp/verify", map[string]any{"code": "000000"})
	expect(t, st, 401, "verify kode salah", body)
	codeA2, _ := totp.GenerateCode(setupA.Secret, time.Now())
	st, body = adminA2.do("POST", "/v1/auth/totp/verify", map[string]any{"code": codeA2})
	expect(t, st, 200, "verify kode benar", body)
	st, body = adminA2.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 200, "admin A2 masuk setelah verify", body)
	// Sesi admin lebih pendek: expires_at <= 8 jam dari sekarang (+toleransi).
	var exp time.Time
	if err := migPool.QueryRow(ctx,
		`SELECT expires_at FROM sessions s JOIN users u ON u.id = s.user_id WHERE u.email = $1 ORDER BY s.created_at DESC LIMIT 1`,
		adminAEmail).Scan(&exp); err != nil {
		t.Fatalf("baca expires_at sesi admin: %v", err)
	}
	if time.Until(exp) > 8*time.Hour+5*time.Minute {
		t.Fatalf("sesi admin harus <= 8 jam, dapat %v", time.Until(exp))
	}

	// ---------- 4. Kode pemulihan: sekali pakai ----------
	adminA3 := newFlowClient(t, ts)
	login(adminA3, adminAEmail)
	st, body = adminA3.do("POST", "/v1/auth/totp/verify", map[string]any{"code": recoveryA})
	expect(t, st, 200, "verify kode pemulihan", body)
	st, body = adminA3.do("GET", "/v1/auth/totp/status", nil)
	expect(t, st, 200, "totp status", body)
	var totpStatus struct {
		Enabled           bool `json:"enabled"`
		VerifiedSession   bool `json:"verified_this_session"`
		RecoveryCodesLeft int  `json:"recovery_codes_left"`
	}
	if err := json.Unmarshal(body, &totpStatus); err != nil {
		t.Fatalf("status TOTP bukan JSON: %v", err)
	}
	if !totpStatus.Enabled || !totpStatus.VerifiedSession || totpStatus.RecoveryCodesLeft != 9 {
		t.Fatalf("status TOTP salah: %+v (harus enabled, verified, 9 kode tersisa)", totpStatus)
	}
	// Kode yang sama tidak bisa dipakai kedua kali.
	adminA4 := newFlowClient(t, ts)
	login(adminA4, adminAEmail)
	st, body = adminA4.do("POST", "/v1/auth/totp/verify", map[string]any{"code": recoveryA})
	expect(t, st, 401, "kode pemulihan terpakai ditolak", body)

	// ---------- 5. Disable TOTP (re-auth) lalu setup ulang ----------
	st, body = adminA.do("POST", "/v1/auth/totp/disable", map[string]any{"password": "salah"})
	expect(t, st, 401, "disable password salah", body)
	st, body = adminA.do("POST", "/v1/auth/totp/disable", map[string]any{"password": "Sore-Hujan!Kopi77"})
	expect(t, st, 200, "disable password benar", body)
	st, body = adminA.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 403, "admin tanpa TOTP lagi ditolak", body)
	// Setup ulang untuk langkah berikutnya (sesi yang sama).
	st, body = adminA.do("POST", "/v1/auth/totp/setup", map[string]any{})
	expect(t, st, 200, "setup ulang admin A", body)
	var setupA2 struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &setupA2); err != nil {
		t.Fatalf("setup ulang A: %v", err)
	}
	codeA3, _ := totp.GenerateCode(setupA2.Secret, time.Now())
	st, body = adminA.do("POST", "/v1/auth/totp/verify-setup", map[string]any{"code": codeA3})
	expect(t, st, 200, "verify-setup ulang admin A", body)

	// ---------- 6. Daftar user, detail, statistik ----------
	st, body = adminA.do("GET", "/v1/admin/users?q=admin-a-"+runTag, nil)
	expect(t, st, 200, "list users cari", body)
	var usersOut struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(body, &usersOut); err != nil || usersOut.Total != 1 || len(usersOut.Items) != 1 {
		t.Fatalf("pencarian user harus 1 hasil: %v (%s)", err, body)
	}
	if _, ok := usersOut.Items[0]["password_hash"]; ok {
		t.Fatal("daftar user membocorkan password_hash")
	}
	st, body = adminA.do("GET", "/v1/admin/users/"+adminID(custEmail), nil)
	expect(t, st, 200, "detail user", body)
	var detail struct {
		User struct {
			Email string `json:"email"`
		} `json:"user"`
		OrdersTotal int64 `json:"orders_total"`
	}
	if err := json.Unmarshal(body, &detail); err != nil || detail.User.Email != custEmail {
		t.Fatalf("detail user salah: %v (%s)", err, body)
	}
	st, body = adminA.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 200, "stats", body)
	var stats struct {
		UsersTotal int64 `json:"users_total"`
	}
	if err := json.Unmarshal(body, &stats); err != nil || stats.UsersTotal < 2 {
		t.Fatalf("stats users_total harus >= 2: %v (%s)", err, body)
	}
	// Tanpa sesi -> 401.
	anon := newFlowClient(t, ts)
	st, body = anon.do("GET", "/v1/admin/stats", nil)
	expect(t, st, 401, "anon ditolak admin", body)

	// ---------- 7. Buka suspensi WA ----------
	if _, err := migPool.Exec(ctx, "UPDATE users SET wa_suspended_at = now() WHERE email = $1", custEmail); err != nil {
		t.Fatal(err)
	}
	st, body = adminA.do("POST", "/v1/admin/users/"+adminID(custEmail)+"/wa-unsuspend", map[string]any{})
	expect(t, st, 200, "buka suspensi WA", body)
	st, body = adminA.do("POST", "/v1/admin/users/"+adminID(custEmail)+"/wa-unsuspend", map[string]any{})
	expect(t, st, 409, "buka suspensi kedua kali", body)
	st, body = adminA.do("GET", "/v1/admin/audit-logs?action=admin.wa.unsuspended", nil)
	expect(t, st, 200, "audit logs filter", body)
	var auditOut struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(body, &auditOut); err != nil || auditOut.Total < 1 {
		t.Fatalf("audit admin.wa.unsuspended harus tercatat: %v (%s)", err, body)
	}

	// ---------- 8. Refund empat mata ----------
	adminBEmail := "admin-b-" + runTag + "@qa.id"
	adminB, _ := setupAdmin(adminBEmail)
	refundCode := paidOrder(cust, custEmail)
	refundOrderID := orderID(refundCode)
	// Tandai undangan sebagai terbit agar cabang penangguhan refund teruji.
	if _, err := migPool.Exec(ctx, "UPDATE invitations SET status = 'published' WHERE order_id = $1", refundOrderID); err != nil {
		t.Fatal(err)
	}
	// A mengajukan; pengajuan ganda pending -> 409.
	st, body = adminA.do("POST", "/v1/admin/orders/"+refundOrderID+"/request-action",
		map[string]any{"kind": "refund", "reason": "customer minta refund, pembayaran ganda"})
	expect(t, st, 200, "ajukan refund", body)
	var act struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &act); err != nil || act.Status != "pending" {
		t.Fatalf("aksi refund harus pending: %v (%s)", err, body)
	}
	st, body = adminA.do("POST", "/v1/admin/orders/"+refundOrderID+"/request-action",
		map[string]any{"kind": "refund", "reason": "duplikat"})
	expect(t, st, 409, "pengajuan refund ganda", body)
	// A tidak boleh menyetujui aksinya sendiri.
	st, body = adminA.do("POST", "/v1/admin/order-actions/"+act.ID+"/decide",
		map[string]any{"approve": true, "note": "saya setuju sendiri"})
	expect(t, st, 403, "self-approval ditolak", body)
	// B menyetujui -> order refunded, payment refunded, undangan suspended.
	st, body = adminB.do("POST", "/v1/admin/order-actions/"+act.ID+"/decide",
		map[string]any{"approve": true, "note": "terverifikasi, refund"})
	expect(t, st, 200, "B menyetujui refund", body)
	if err := json.Unmarshal(body, &act); err != nil || act.Status != "executed" {
		t.Fatalf("aksi refund harus executed: %v (%s)", err, body)
	}
	if got := fx.orderStatus(refundCode); got != "refunded" {
		t.Fatalf("order harus refunded, dapat %s", got)
	}
	if got := fx.paymentStatus(refundCode); got != "refunded" {
		t.Fatalf("payment harus refunded, dapat %s", got)
	}
	var invStatus string
	if err := migPool.QueryRow(ctx,
		"SELECT status FROM invitations WHERE order_id = $1", refundOrderID).Scan(&invStatus); err != nil {
		t.Fatalf("baca status undangan refund: %v", err)
	}
	if invStatus != "suspended" {
		t.Fatalf("undangan refund harus suspended, dapat %s", invStatus)
	}
	// Persetujuan kedua kali -> 409 (sudah diputuskan).
	st, body = adminB.do("POST", "/v1/admin/order-actions/"+act.ID+"/decide",
		map[string]any{"approve": true})
	expect(t, st, 409, "decide kedua kali", body)

	// ---------- 9. Aktivasi manual empat mata (late success) ----------
	cust2Email := "cust2-admin-" + runTag + "@qa.id"
	cust2 := newFlowClient(t, ts)
	fx.register(cust2, cust2Email)
	lateCode := paidOrder(cust2, cust2Email)
	lateOrderID := orderID(lateCode)
	// Simulasi late success: order kedaluwarsa padahal pembayaran sukses.
	if _, err := migPool.Exec(ctx, "UPDATE orders SET status = 'expired' WHERE public_code = $1", lateCode); err != nil {
		t.Fatal(err)
	}
	// A mengajukan aktivasi; B menolak dulu -> order tetap expired.
	st, body = adminA.do("POST", "/v1/admin/orders/"+lateOrderID+"/request-action",
		map[string]any{"kind": "manual_activate", "reason": "bayar masuk setelah kedaluwarsa"})
	expect(t, st, 200, "ajukan aktivasi manual", body)
	if err := json.Unmarshal(body, &act); err != nil {
		t.Fatalf("aksi aktivasi: %v", err)
	}
	st, body = adminB.do("POST", "/v1/admin/order-actions/"+act.ID+"/decide",
		map[string]any{"approve": false, "note": "bukti bayar belum dicek"})
	expect(t, st, 200, "B menolak aktivasi", body)
	if got := fx.orderStatus(lateCode); got != "expired" {
		t.Fatalf("order ditolak harus tetap expired, dapat %s", got)
	}
	// A mengajukan lagi; B menyetujui -> fulfilled + undangan tetap ada.
	st, body = adminA.do("POST", "/v1/admin/orders/"+lateOrderID+"/request-action",
		map[string]any{"kind": "manual_activate", "reason": "bukti bayar terverifikasi"})
	expect(t, st, 200, "ajukan aktivasi kedua", body)
	if err := json.Unmarshal(body, &act); err != nil {
		t.Fatalf("aksi aktivasi kedua: %v", err)
	}
	st, body = adminB.do("POST", "/v1/admin/order-actions/"+act.ID+"/decide",
		map[string]any{"approve": true, "note": "bukti bayar cocok"})
	expect(t, st, 200, "B menyetujui aktivasi", body)
	if got := fx.orderStatus(lateCode); got != "fulfilled" {
		t.Fatalf("order harus fulfilled setelah aktivasi manual, dapat %s", got)
	}
	// Daftar aksi: filter executed harus memuat refund + aktivasi.
	st, body = adminA.do("GET", "/v1/admin/order-actions?status=executed", nil)
	expect(t, st, 200, "list aksi executed", body)
	var actsOut struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(body, &actsOut); err != nil || actsOut.Total < 2 {
		t.Fatalf("aksi executed harus >= 2: %v (%s)", err, body)
	}
	// Audit: persetujuan tercatat.
	st, body = adminA.do("GET", "/v1/admin/audit-logs?action=admin.order_action.executed", nil)
	expect(t, st, 200, "audit executed", body)
	if err := json.Unmarshal(body, &auditOut); err != nil || auditOut.Total < 2 {
		t.Fatalf("audit executed harus >= 2: %v (%s)", err, body)
	}

	// ---------- 10. Regresi paginasi admin (QA-ADM-01) ----------
	// limit/offset pernah diabaikan (struct tertanam tidak ter-bind huma):
	// limit=1 harus mengembalikan tepat 1 item dengan total keseluruhan,
	// offset harus menggeser halaman.
	st, body = adminA.do("GET", "/v1/admin/users?limit=1", nil)
	expect(t, st, 200, "list users limit=1", body)
	if err := json.Unmarshal(body, &usersOut); err != nil || len(usersOut.Items) != 1 || usersOut.Total < 4 {
		t.Fatalf("users limit=1 harus 1 item, total >= 4: %v (%s)", err, body)
	}
	firstUser := usersOut.Items[0]["email"]
	st, body = adminA.do("GET", "/v1/admin/users?limit=1&offset=1", nil)
	expect(t, st, 200, "list users limit=1 offset=1", body)
	if err := json.Unmarshal(body, &usersOut); err != nil || len(usersOut.Items) != 1 || usersOut.Total < 4 {
		t.Fatalf("users offset=1 harus 1 item, total >= 4: %v (%s)", err, body)
	}
	if usersOut.Items[0]["email"] == firstUser {
		t.Fatalf("users offset=1 harus item berbeda dari offset=0, keduanya %v", firstUser)
	}
	st, body = adminA.do("GET", "/v1/admin/audit-logs?limit=1", nil)
	expect(t, st, 200, "audit-logs limit=1", body)
	if err := json.Unmarshal(body, &auditOut); err != nil || len(auditOut.Items) != 1 || auditOut.Total < 2 {
		t.Fatalf("audit-logs limit=1 harus 1 item, total >= 2: %v (%s)", err, body)
	}
	st, body = adminA.do("GET", "/v1/admin/order-actions?limit=1", nil)
	expect(t, st, 200, "order-actions limit=1", body)
	if err := json.Unmarshal(body, &actsOut); err != nil || len(actsOut.Items) != 1 || actsOut.Total < 2 {
		t.Fatalf("order-actions limit=1 harus 1 item, total >= 2: %v (%s)", err, body)
	}
	st, body = adminA.do("GET", "/v1/admin/order-actions?limit=1&offset=1", nil)
	expect(t, st, 200, "order-actions limit=1 offset=1", body)
	if err := json.Unmarshal(body, &actsOut); err != nil || len(actsOut.Items) != 1 {
		t.Fatalf("order-actions offset=1 harus 1 item: %v (%s)", err, body)
	}
}
