package httpapi

// Test alur PIN usher QR check-in ujung-ke-ujung (backlog gelombang 2,
// migrasi 00023): owner buat/ganti/nonaktifkan PIN, usher login slug+PIN
// tanpa akun owner, check-in idempoten, isolasi lintas undangan,
// penolakan token usher di endpoint owner (dan sebaliknya), lockout
// brute-force + reset setelah sukses, gate paket, limiter IP login.
// Env-gated seperti test alur lain:
//   SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER
// menunjuk DB scratch. Email unik per run agar bisa diulang di DB sama.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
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

// doBearer melakukan request dengan token sesi usher (tanpa cookie owner).
func doBearer(t *testing.T, c *flowClient, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func TestUsherPINFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati test alur PIN usher")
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
		OTPPepper:         "pepper-khusus-usher-test-1234567890",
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
	runTag := time.Now().Format("20060102150405") + fmt.Sprintf("%06d", time.Now().UnixNano()%1_000_000)

	paidInvitation := func(c *flowClient, email, pkg string) (string, string) {
		fx.register(c, email)
		ord := fx.createOrder(c, pkg)
		fake.setStatus(ord.publicCode, "00", ord.amount)
		st, body := fx.postForm("/v1/payments/callback",
			fx.callbackForm(ord.publicCode, fmt.Sprintf("%d", ord.amount), "00", "REF-"+ord.publicCode))
		expect(t, st, 200, "callback lunas "+pkg, body)
		st, body = c.do("GET", "/v1/invitations", nil)
		expect(t, st, 200, "list invitations", body)
		var list struct {
			Items []struct {
				ID   string `json:"id"`
				Slug string `json:"slug"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &list); err != nil || len(list.Items) != 1 {
			t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
		}
		return list.Items[0].ID, list.Items[0].Slug
	}
	createGuestQR := func(c *flowClient, invID, name string) (string, string) {
		st, body := c.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{"name": name})
		expect(t, st, 200, "buat tamu "+name, body)
		var g struct {
			GuestID string `json:"guest_id"`
		}
		if err := json.Unmarshal(body, &g); err != nil || g.GuestID == "" {
			t.Fatalf("respons tamu tidak valid: %v (%s)", err, body)
		}
		st, body = c.do("POST", "/v1/invitations/"+invID+"/guests/"+g.GuestID+"/qr", nil)
		expect(t, st, 200, "QR "+name, body)
		var qr struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(body, &qr); err != nil || len(qr.Token) != 32 {
			t.Fatalf("token QR tidak valid: %v (%s)", err, body)
		}
		return g.GuestID, qr.Token
	}
	wrongPIN := func(pin string) string {
		// PIN well-formed yang pasti beda: ganti karakter pertama.
		flat := strings.ReplaceAll(pin, "-", "")
		repl := byte('A')
		if flat[0] == 'A' {
			repl = 'B'
		}
		return string(repl) + flat[1:]
	}
	usherLogin := func(c *flowClient, slug, pin string) (int, []byte, string) {
		st, body := c.do("POST", "/v1/usher/login", map[string]any{"slug": slug, "pin": pin})
		var out struct {
			Token string `json:"token"`
			Slug  string `json:"slug"`
		}
		_ = json.Unmarshal(body, &out)
		return st, body, out.Token
	}

	// ---------- tiga undangan: T2 utama, T2 lain, T1 ----------
	owner1 := newFlowClient(t, ts)
	inv1, slug1 := paidInvitation(owner1, "usher1-"+runTag+"@qa.id", "tingkat-2")
	owner2 := newFlowClient(t, ts)
	inv2, _ := paidInvitation(owner2, "usher2-"+runTag+"@qa.id", "tingkat-2")
	owner3 := newFlowClient(t, ts)
	inv3, _ := paidInvitation(owner3, "usher3-"+runTag+"@qa.id", "tingkat-1")

	_, qrA := createGuestQR(owner1, inv1, "Tamu Usher A")
	gB, qrB := createGuestQR(owner1, inv1, "Tamu Usher B")
	_, qrC := createGuestQR(owner2, inv2, "Tamu Undangan Lain")
	anon := newFlowClient(t, ts)

	// ---------- sebelum PIN dibuat: login seragam 401 ----------
	st, body, _ := usherLogin(anon, slug1, "ABCD-2345")
	expect(t, st, 401, "login sebelum PIN dibuat", body)
	if !strings.Contains(string(body), "slug atau PIN tidak valid") {
		t.Fatalf("pesan login gagal harus seragam: %s", body)
	}
	st, body, _ = usherLogin(anon, "slug-tidak-ada-"+runTag, "ABCD-2345")
	expect(t, st, 401, "login slug tidak ada", body)
	if !strings.Contains(string(body), "slug atau PIN tidak valid") {
		t.Fatalf("pesan slug tidak ada harus sama persis: %s", body)
	}

	// ---------- status awal + IDOR + gate paket ----------
	st, body = owner1.do("GET", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "status PIN awal", body)
	if !strings.Contains(string(body), `"active":false`) {
		t.Fatalf("status awal harus active=false: %s", body)
	}
	st, body = owner2.do("GET", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 404, "IDOR status PIN", body)
	st, body = owner2.do("POST", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 404, "IDOR buat PIN", body)
	st, body = owner3.do("POST", "/v1/invitations/"+inv3+"/usher-pin", nil)
	expect(t, st, 403, "PIN di T1 harus ditolak paket", body)
	st, body = anon.do("POST", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 401, "buat PIN tanpa sesi owner", body)

	// ---------- owner buat PIN ----------
	st, body = owner1.do("POST", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "buat PIN", body)
	var created struct {
		PIN    string `json:"pin"`
		Status struct {
			Active         bool  `json:"active"`
			ActiveSessions int64 `json:"active_sessions"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &created); err != nil || len(created.PIN) != 9 || created.PIN[4] != '-' || !created.Status.Active {
		t.Fatalf("respons buat PIN tidak valid: %v (%s)", err, body)
	}
	pin1 := created.PIN
	// Status tidak pernah memuat PIN mentah; DB hanya hash argon2id.
	st, body = owner1.do("GET", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "status PIN aktif", body)
	if strings.Contains(string(body), pin1) || strings.Contains(string(body), strings.ReplaceAll(pin1, "-", "")) {
		t.Fatalf("PIN mentah bocor di status: %s", body)
	}
	var pinHash string
	if err := migPool.QueryRow(ctx, "SELECT pin_hash FROM usher_pins WHERE invitation_id = $1", inv1).Scan(&pinHash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pinHash, "$argon2id$") || strings.Contains(pinHash, strings.ReplaceAll(pin1, "-", "")) {
		t.Fatalf("pin_hash harus argon2id tanpa PIN mentah: %s", pinHash)
	}

	// ---------- login salah seragam, login benar (huruf kecil tanpa hubung) ----------
	st, body, _ = usherLogin(anon, slug1, wrongPIN(pin1))
	expect(t, st, 401, "login PIN salah", body)
	if !strings.Contains(string(body), "slug atau PIN tidak valid") {
		t.Fatalf("pesan PIN salah harus seragam: %s", body)
	}
	st, body, token1 := usherLogin(anon, slug1, strings.ToLower(strings.ReplaceAll(pin1, "-", "")))
	expect(t, st, 200, "login PIN benar", body)
	if token1 == "" || !strings.Contains(string(body), `"slug":"`+slug1+`"`) {
		t.Fatalf("respons login tidak valid: %s", body)
	}
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", token1, nil)
	expect(t, st, 200, "usher me", body)
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", "", nil)
	expect(t, st, 401, "usher me tanpa token", body)
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", "token-ngawur", nil)
	expect(t, st, 401, "usher me token ngawur", body)

	// ---------- check-in usher idempoten + daftar kehadiran ----------
	st, body = doBearer(t, anon, "POST", "/v1/usher/checkin", token1, map[string]any{"qr_token": qrA})
	expect(t, st, 200, "usher check-in A", body)
	var checkOut struct {
		Name             string `json:"name"`
		CheckedInAt      string `json:"checked_in_at"`
		AlreadyCheckedIn bool   `json:"already_checked_in"`
	}
	if err := json.Unmarshal(body, &checkOut); err != nil || checkOut.AlreadyCheckedIn || checkOut.Name != "Tamu Usher A" {
		t.Fatalf("check-in usher pertama tidak valid: %v (%s)", err, body)
	}
	firstAt := checkOut.CheckedInAt
	st, body = doBearer(t, anon, "POST", "/v1/usher/checkin", token1, map[string]any{"qr_token": qrA})
	expect(t, st, 200, "usher check-in A kedua", body)
	if err := json.Unmarshal(body, &checkOut); err != nil || !checkOut.AlreadyCheckedIn || checkOut.CheckedInAt != firstAt {
		t.Fatalf("check-in usher kedua harus idempoten waktu pertama: %v (%s)", err, body)
	}
	st, body = doBearer(t, anon, "GET", "/v1/usher/checkins", token1, nil)
	expect(t, st, 200, "usher daftar kehadiran", body)
	if !strings.Contains(string(body), `"checked_in":1`) || !strings.Contains(string(body), `"total_guests":2`) ||
		!strings.Contains(string(body), "Tamu Usher A") || strings.Contains(string(body), "Tamu Undangan Lain") {
		t.Fatalf("daftar kehadiran usher harus 1/2 undangan sendiri: %s", body)
	}

	// ---------- isolasi: QR undangan lain + token usher di endpoint owner ----------
	st, body = doBearer(t, anon, "POST", "/v1/usher/checkin", token1, map[string]any{"qr_token": qrC})
	expect(t, st, 404, "usher check-in QR undangan lain", body)
	st, body = doBearer(t, anon, "GET", "/v1/invitations/"+inv1+"/checkins", token1, nil)
	expect(t, st, 401, "token usher di endpoint owner checkins", body)
	st, body = doBearer(t, anon, "POST", "/v1/invitations/"+inv1+"/guests/"+gB+"/qr", token1, nil)
	expect(t, st, 401, "token usher membuat QR", body)
	st, body = doBearer(t, anon, "GET", "/v1/invitations/"+inv1+"/usher-pin", token1, nil)
	expect(t, st, 401, "token usher membaca status PIN", body)
	st, body = doBearer(t, anon, "GET", "/v1/invitations", token1, nil)
	expect(t, st, 401, "token usher daftar undangan", body)
	// Cookie owner saja tidak membuka endpoint usher.
	st, body = owner1.do("POST", "/v1/usher/checkin", map[string]any{"qr_token": qrB})
	expect(t, st, 401, "cookie owner di endpoint usher", body)
	// Jalur owner lama tetap jalan.
	st, body = owner1.do("POST", "/v1/invitations/"+inv1+"/checkin", map[string]any{"qr_token": qrB})
	expect(t, st, 200, "owner check-in B (jalur lama)", body)

	// ---------- ganti PIN: sesi lama + PIN lama mati ----------
	st, body = owner1.do("POST", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "ganti PIN", body)
	if err := json.Unmarshal(body, &created); err != nil || created.PIN == pin1 {
		t.Fatalf("PIN baru harus berbeda: %v (%s)", err, body)
	}
	pin2 := created.PIN
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", token1, nil)
	expect(t, st, 401, "sesi lama setelah ganti PIN", body)
	st, body, _ = usherLogin(anon, slug1, pin1)
	expect(t, st, 401, "login PIN lama", body)
	st, body, token2 := usherLogin(anon, slug1, pin2)
	expect(t, st, 200, "login PIN baru", body)
	st, body = owner1.do("GET", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "status setelah login usher", body)
	if !strings.Contains(string(body), `"active_sessions":1`) {
		t.Fatalf("status harus active_sessions=1: %s", body)
	}
	// Logout mencabut sesi sendiri; logout ulang idempoten.
	st, body = doBearer(t, anon, "POST", "/v1/usher/logout", token2, nil)
	expect(t, st, 200, "usher logout", body)
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", token2, nil)
	expect(t, st, 401, "sesi setelah logout", body)
	st, body = doBearer(t, anon, "POST", "/v1/usher/logout", token2, nil)
	expect(t, st, 200, "usher logout idempoten", body)

	// ---------- lockout: 4 gagal belum kunci, sukses mereset, 5 gagal mengunci ----------
	for i := 0; i < 4; i++ {
		st, body, _ = usherLogin(anon, slug1, wrongPIN(pin2))
		expect(t, st, 401, fmt.Sprintf("gagal ke-%d sebelum ambang", i+1), body)
	}
	st, body, token3 := usherLogin(anon, slug1, pin2)
	expect(t, st, 200, "login benar setelah 4 gagal (belum terkunci)", body)
	st, body = doBearer(t, anon, "POST", "/v1/usher/logout", token3, nil)
	expect(t, st, 200, "logout token3", body)
	for i := 0; i < 4; i++ {
		st, body, _ = usherLogin(anon, slug1, wrongPIN(pin2))
		expect(t, st, 401, fmt.Sprintf("gagal ulang ke-%d (penghitung harus sudah reset)", i+1), body)
	}
	st, body, token4 := usherLogin(anon, slug1, pin2)
	expect(t, st, 200, "login benar membuktikan reset penghitung", body)
	st, body = doBearer(t, anon, "POST", "/v1/usher/logout", token4, nil)
	expect(t, st, 200, "logout token4", body)
	for i := 0; i < 5; i++ {
		st, body, _ = usherLogin(anon, slug1, wrongPIN(pin2))
		expect(t, st, 401, fmt.Sprintf("gagal pengunci ke-%d", i+1), body)
	}
	st, body, _ = usherLogin(anon, slug1, pin2)
	expect(t, st, 401, "PIN benar saat terkunci harus ditolak seragam", body)
	if !strings.Contains(string(body), "slug atau PIN tidak valid") {
		t.Fatalf("pesan terkunci harus seragam: %s", body)
	}
	st, body = owner1.do("GET", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "status terkunci", body)
	if !strings.Contains(string(body), `"locked_until"`) {
		t.Fatalf("owner harus melihat locked_until: %s", body)
	}
	// Ganti PIN mereset lockout.
	st, body = owner1.do("POST", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "ganti PIN setelah terkunci", body)
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	pin3 := created.PIN
	st, body, token5 := usherLogin(anon, slug1, pin3)
	expect(t, st, 200, "login setelah ganti PIN pasca-lockout", body)

	// ---------- nonaktifkan: sesi + login mati, idempoten ----------
	st, body = owner1.do("DELETE", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "nonaktifkan PIN", body)
	if !strings.Contains(string(body), `"active":false`) {
		t.Fatalf("status nonaktif tidak valid: %s", body)
	}
	st, body = doBearer(t, anon, "GET", "/v1/usher/me", token5, nil)
	expect(t, st, 401, "sesi setelah PIN dinonaktifkan", body)
	st, body, _ = usherLogin(anon, slug1, pin3)
	expect(t, st, 401, "login setelah PIN dinonaktifkan", body)
	st, body = owner1.do("DELETE", "/v1/invitations/"+inv1+"/usher-pin", nil)
	expect(t, st, 200, "nonaktifkan PIN idempoten", body)
	if n := fx.sqlOne("SELECT count(*) FROM usher_pins WHERE invitation_id = $1", inv1); n != 0 {
		t.Fatalf("baris PIN harus hilang setelah nonaktif, tersisa %d", n)
	}
	if n := fx.sqlOne("SELECT count(*) FROM usher_sessions WHERE invitation_id = $1", inv1); n != 0 {
		t.Fatalf("baris sesi harus hilang setelah nonaktif, tersisa %d", n)
	}

	// ---------- limiter IP kelas auth di /v1/usher/login ----------
	cfg2 := cfg
	cfg2.RateAuthPerSec = 0.001
	cfg2.RateAuthBurst = 2
	cfg2.StorageLocalDir = t.TempDir()
	handler2 := New(cfg2, apiPool, Deps{OTP: otpSvc, Mail: &captureMail{}, Audit: auditW, Payments: paySvc, SystemPool: workerPool}, logger)
	ts2 := httptest.NewTLSServer(handler2)
	defer ts2.Close()
	anon2 := newFlowClient(t, ts2)
	for i := 0; i < 2; i++ {
		st, body, _ = usherLogin(anon2, slug1, "ABCD-2345")
		expect(t, st, 401, fmt.Sprintf("login limiter ke-%d dalam burst", i+1), body)
	}
	st, body, _ = usherLogin(anon2, slug1, "ABCD-2345")
	expect(t, st, 429, "login melewati burst limiter IP harus 429", body)
}
