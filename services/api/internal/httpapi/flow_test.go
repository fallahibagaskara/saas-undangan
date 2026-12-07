package httpapi

// Test alur auth ujung-ke-ujung terhadap PostgreSQL nyata (QA-01/02/03/08).
// Membutuhkan database scratch KOSONG; migrasi dijalankan oleh test sendiri.
// Lewati (skip) bila env tidak diisi:
//
//	SAAS_TEST_DSN_MIGRATE=postgres://saas_migrate:...@localhost:5432/saas_undangan_fix?sslmode=disable
//	SAAS_TEST_DSN_API=postgres://saas_api:...@localhost:5432/saas_undangan_fix?sslmode=disable

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	dbembed "github.com/fallahibagaskara/saas-undangan/services/api/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

// ---------- penangkap stub ----------

type captureMail struct {
	mu     sync.Mutex
	verify []string
	reset  []string
}

func (c *captureMail) SendEmailVerification(_ context.Context, _, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.verify = append(c.verify, token)
	return nil
}

func (c *captureMail) SendPasswordReset(_ context.Context, _, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reset = append(c.reset, token)
	return nil
}

type captureWA struct {
	mu   sync.Mutex
	code string
}

func (c *captureWA) SendOTP(_ context.Context, _, code string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.code = code
	return nil
}

// SendTemplate memenuhi wa.Provider (sprint WA Blast): penangkap test
// tidak mengirim apa-apa, hanya mencatat template yang diminta.
func (c *captureWA) SendTemplate(_ context.Context, msg wa.TemplateMessage) (string, error) {
	return "test-" + msg.TemplateName, nil
}

// ---------- helper HTTP ----------

type flowClient struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func newFlowClient(t *testing.T, ts *httptest.Server) *flowClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	// PENTING: httptest.Server.Client() mengembalikan POINTER *http.Client yang
	// SAMA di setiap panggilan (di-cache server). Menyetel .Jar langsung di
	// hasil Client() akan menimpa jar semua klien lain — semua sesi lalu
	// bercampur dalam satu jar (bug ini sempat membuat asersi batas-5 gagal
	// palsu: jars[0] mengirim cookie sesi terbaru). Kloning klien per
	// flowClient; hanya Transport (aman dipakai bersama) yang dipakai ulang.
	base := ts.Client()
	hc := &http.Client{
		Transport:     base.Transport,
		CheckRedirect: base.CheckRedirect,
		Jar:           jar,
		Timeout:       base.Timeout,
	}
	return &flowClient{t: t, base: ts.URL, hc: hc}
}

func (c *flowClient) do(method, path string, body any) (int, []byte) {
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
	return resp.StatusCode, raw
}

func expect(t *testing.T, got, want int, what string, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d, harap %d; body: %s", what, got, want, body)
	}
}

// ---------- test utama ----------

func TestAuthFlowEndToEnd(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	if migDSN == "" || apiDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API tidak diisi — lewati test alur DB")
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

	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		OTPPepper:         "pepper-khusus-flow-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
	}
	// Penulis audit memakai pool API (peran api: INSERT audit + kepala rantai)
	// — sama seperti produksi.
	auditW := audit.New(apiPool, logger)
	mailCap := &captureMail{}
	waCap := &captureWA{}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), waCap, cfg.OTPPepper, auditW)
	handler := New(cfg, apiPool, Deps{OTP: otpSvc, Mail: mailCap, Audit: auditW}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	// Email unik per run agar test dapat diulang pada DB scratch yang sama
	// tanpa bentrok 409 (perbaikan isolasi test, Des 2026).
	email := "flow-" + time.Now().Format("20060102150405") + "@qa.id"
	const passAwal = "Kuda-Lari!Pagi42"
	web := newFlowClient(t, ts)

	// --- QA-01: password tidak boleh terpantul di error validasi ---
	st, body := web.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": "Qz!987xyz", "display_name": "Flow",
	})
	expect(t, st, 422, "register password pendek", body)
	if strings.Contains(string(body), "Qz!987xyz") {
		t.Fatalf("QA-01: password terpantul di respons 422: %s", body)
	}
	st, body = web.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": "Rahasia!Banget99", "display_name": "Flow", "role": "admin",
	})
	expect(t, st, 422, "register field asing", body)
	if strings.Contains(string(body), "Rahasia!Banget99") {
		t.Fatalf("QA-01: password terpantul di gema body: %s", body)
	}

	// --- register valid + verifikasi email (QA-02a) ---
	st, body = web.do("POST", "/v1/auth/register", map[string]any{
		"email": email, "password": passAwal, "display_name": "Flow QA",
	})
	expect(t, st, 200, "register valid", body)
	if len(mailCap.verify) != 1 {
		t.Fatalf("token verifikasi terkirim: %d, harap 1", len(mailCap.verify))
	}
	tokenV1 := mailCap.verify[0]

	st, body = web.do("POST", "/v1/auth/email/resend", map[string]any{"email": email})
	expect(t, st, 200, "resend verifikasi", body)
	if len(mailCap.verify) != 2 {
		t.Fatalf("token verifikasi setelah resend: %d, harap 2", len(mailCap.verify))
	}
	tokenV2 := mailCap.verify[1]

	st, body = web.do("POST", "/v1/auth/email/verify", map[string]any{"token": tokenV1})
	expect(t, st, 400, "token lama harus hangus setelah resend", body)
	st, body = web.do("POST", "/v1/auth/email/verify", map[string]any{"token": tokenV2})
	expect(t, st, 200, "verifikasi email token baru", body)
	st, body = web.do("POST", "/v1/auth/email/verify", map[string]any{"token": tokenV2})
	expect(t, st, 400, "token sekali pakai tidak boleh dipakai ulang", body)

	st, body = web.do("GET", "/v1/me", nil)
	expect(t, st, 200, "me setelah register", body)

	// --- lockout login PER AKUN (QA-02c) ---
	for i := 0; i < 10; i++ {
		st, body = web.do("POST", "/v1/auth/login", map[string]any{
			"email": email, "password": "salah-terus-aja-1",
		})
		expect(t, st, 401, "login salah", body)
	}
	st, body = web.do("POST", "/v1/auth/login", map[string]any{
		"email": email, "password": passAwal,
	})
	expect(t, st, 429, "akun terkunci setelah 10x gagal (password benar pun ditolak)", body)

	// --- reset password (QA-02b) ---
	st, body = web.do("POST", "/v1/auth/password/reset/request", map[string]any{"email": email})
	expect(t, st, 200, "reset request generik", body)
	st, body = web.do("POST", "/v1/auth/password/reset/request", map[string]any{"email": "hantu@qa.id"})
	expect(t, st, 200, "reset request email tak dikenal tetap 200 generik", body)
	if len(mailCap.reset) != 1 {
		t.Fatalf("token reset terkirim: %d, harap 1 (email hantu tidak boleh mengirim)", len(mailCap.reset))
	}
	tokenReset := mailCap.reset[0]

	st, body = web.do("POST", "/v1/auth/password/reset/confirm", map[string]any{
		"token": tokenReset, "new_password": "password123",
	})
	expect(t, st, 400, "reset dengan password terblokir ditolak", body)
	const passBaru = "Baru-Kuat!Sekali7"
	st, body = web.do("POST", "/v1/auth/password/reset/confirm", map[string]any{
		"token": tokenReset, "new_password": passBaru,
	})
	expect(t, st, 200, "reset confirm (token tidak hangus oleh percobaan gagal sebelumnya)", body)

	// Semua sesi lama mati setelah reset.
	st, body = web.do("GET", "/v1/me", nil)
	expect(t, st, 401, "sesi lama harus mati setelah reset password", body)

	// Login password lama gagal; password baru berhasil (sekaligus membuktikan
	// lockout per akun ter-reset oleh reset password).
	web2 := newFlowClient(t, ts)
	st, body = web2.do("POST", "/v1/auth/login", map[string]any{
		"email": email, "password": passAwal,
	})
	expect(t, st, 401, "login password lama setelah reset", body)
	st, body = web2.do("POST", "/v1/auth/login", map[string]any{
		"email": email, "password": passBaru,
	})
	expect(t, st, 200, "login password baru setelah reset", body)

	// --- ganti password (QA-02b lanjutan) ---
	st, body = web2.do("POST", "/v1/auth/password/change", map[string]any{
		"current_password": "bukan-passwordnya", "new_password": "Ganti-Lagi!Aman88",
	})
	expect(t, st, 401, "ganti password: password kini salah", body)
	st, body = web2.do("POST", "/v1/auth/password/change", map[string]any{
		"current_password": passBaru, "new_password": "indonesia123",
	})
	expect(t, st, 400, "ganti password: password baru terblokir", body)
	st, body = web2.do("POST", "/v1/auth/password/change", map[string]any{
		"current_password": passBaru, "new_password": "Ganti-Lagi!Aman88",
	})
	expect(t, st, 200, "ganti password berhasil", body)

	// --- batas sesi bersamaan (QA-08: maks 5) ---
	jars := make([]*flowClient, 0, 6)
	for i := 0; i < 6; i++ {
		c := newFlowClient(t, ts)
		st, body = c.do("POST", "/v1/auth/login", map[string]any{
			"email": email, "password": "Ganti-Lagi!Aman88",
		})
		expect(t, st, 200, "login sesi bersamaan", body)
		jars = append(jars, c)
	}
	st, body = jars[0].do("GET", "/v1/me", nil)
	expect(t, st, 401, "sesi terlama harus tercabut melewati batas 5", body)
	st, body = jars[5].do("GET", "/v1/me", nil)
	expect(t, st, 200, "sesi terbaru tetap hidup", body)

	// --- OTP via provider penangkap (QA-07 tidak merusak alur) ---
	// Nomor unik per run (isolasi yang sama seperti email di atas).
	phone := fmt.Sprintf("+62812%08d", time.Now().UnixNano()%100000000)
	st, body = web.do("POST", "/v1/auth/otp/request", map[string]any{
		"phone": phone, "purpose": "login",
	})
	expect(t, st, 200, "minta OTP", body)
	if waCap.code == "" {
		t.Fatal("provider penangkap tidak menerima kode OTP")
	}
	wrong := "000000"
	if waCap.code == wrong {
		wrong = "111111"
	}
	st, body = web.do("POST", "/v1/auth/otp/verify", map[string]any{
		"phone": phone, "purpose": "login", "code": wrong,
	})
	expect(t, st, 401, "OTP salah ditolak", body)
	webOtp := newFlowClient(t, ts)
	st, body = webOtp.do("POST", "/v1/auth/otp/verify", map[string]any{
		"phone": phone, "purpose": "login", "code": waCap.code,
	})
	expect(t, st, 200, "OTP benar diterima", body)
	st, body = webOtp.do("GET", "/v1/me", nil)
	expect(t, st, 200, "me dari sesi OTP", body)

	// --- logout ---
	st, body = jars[5].do("POST", "/v1/auth/logout", nil)
	expect(t, st, 200, "logout", body)
	st, body = jars[5].do("GET", "/v1/me", nil)
	expect(t, st, 401, "sesi mati setelah logout", body)

	// --- audit: kejadian tercatat + rantai hash utuh (QA-03) ---
	verifyAuditChain(t, ctx, migPool)
}

func verifyAuditChain(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(ctx, `
		SELECT actor_user_id::text, action, target_type, target_id, host(ip), metadata, prev_hash, entry_hash
		FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	prev := "GENESIS"
	seen := map[string]bool{}
	n := 0
	for rows.Next() {
		var actor, ip, prevHash, entryHash *string
		var action, targetType, targetID string
		var metaRaw []byte
		if err := rows.Scan(&actor, &action, &targetType, &targetID, &ip, &metaRaw, &prevHash, &entryHash); err != nil {
			t.Fatal(err)
		}
		n++
		seen[action] = true
		if prevHash == nil || *prevHash != prev {
			t.Fatalf("rantai putus di baris %d (%s): prev_hash tidak cocok", n, action)
		}
		var actorID *uuid.UUID
		if actor != nil {
			id, err := uuid.Parse(*actor)
			if err != nil {
				t.Fatal(err)
			}
			actorID = &id
		}
		ipStr := ""
		if ip != nil {
			ipStr = *ip
		}
		dec := json.NewDecoder(bytes.NewReader(metaRaw))
		dec.UseNumber()
		var meta any
		if err := dec.Decode(&meta); err != nil {
			t.Fatal(err)
		}
		got := audit.ComputeEntryHash(prev, audit.Event{
			ActorUserID: actorID, Action: action, TargetType: targetType,
			TargetID: targetID, IP: ipStr,
		}, audit.CanonicalJSON(meta))
		if entryHash == nil || got != *entryHash {
			t.Fatalf("entry_hash baris %d (%s) tidak terverifikasi: hitung %s, simpan %v", n, action, got, entryHash)
		}
		prev = *entryHash
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("tidak ada baris audit sama sekali")
	}
	for _, want := range []string{
		"auth.register", "auth.email.verification_sent", "auth.email.verified",
		"auth.login.failed", "auth.login.success",
		"auth.password.reset.requested", "auth.password.reset.completed",
		"auth.password.change.failed", "auth.password.changed",
		"auth.otp.requested", "auth.otp.verify.failed", "auth.otp.verified",
		"auth.logout",
	} {
		if !seen[want] {
			t.Errorf("kejadian audit %q tidak tercatat", want)
		}
	}
	t.Logf("audit: %d baris, rantai hash utuh GENESIS -> %s…", n, prev[:12])
}
