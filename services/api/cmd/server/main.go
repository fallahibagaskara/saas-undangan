// Entrypoint tunggal binary API. Mode proses dipilih via env APP_MODE:
//
//	api     -> HTTP server (chi + huma)
//	worker  -> River worker (job latar)
//	migrate -> goose up + migrasi River, lalu keluar
//
// Satu binary, tiga peran — kredensial DB dibedakan per mode (config.DSN).
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/riverqueue/river"

	dbembed "github.com/fallahibagaskara/saas-undangan/services/api/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/httpapi"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	mailpkg "github.com/fallahibagaskara/saas-undangan/services/api/internal/mail"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/wa"
)

// currentDBUser mengembalikan peran DB dari sebuah pool (untuk pemeriksaan
// pemisahan peran di bawah).
func currentDBUser(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var u string
	if err := pool.QueryRow(ctx, "SELECT current_user").Scan(&u); err != nil {
		return "", err
	}
	return u, nil
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := newLogger(cfg.LogLevel)
	if cfg.AdminTOTPKeyEphemeral {
		// Kunci TOTP dibuat acak saat startup (ADMIN_TOTP_KEY tidak diisi):
		// secret TOTP yang dienkripsi kunci ini tidak dapat diverifikasi
		// setelah restart. Jangan andalkan 2FA di lingkungan ini.
		logger.Warn("ADMIN_TOTP_KEY tidak diisi — memakai kunci TOTP ephemeral (2FA tidak bertahan restart)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var runErr error
	switch cfg.Mode {
	case "migrate":
		runErr = runMigrate(ctx, cfg, logger)
	case "worker":
		runErr = runWorker(ctx, cfg, logger)
	default:
		runErr = runAPI(ctx, cfg, logger)
	}
	if runErr != nil {
		logger.Error("proses berhenti dengan error", slog.Any("error", runErr))
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

func runMigrate(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	pool, err := db.NewPool(ctx, cfg.DSN())
	if err != nil {
		return err
	}
	defer pool.Close()

	goose.SetBaseFS(dbembed.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	logger.Info("migrasi goose selesai")

	if err := jobs.Migrate(ctx, pool); err != nil {
		return err
	}
	logger.Info("migrasi river selesai")
	return nil
}

// validateProviders menolak nilai provider yang belum diimplementasikan.
// WA_PROVIDER mendukung "stub" (LogStub: OTP hanya dicatat sebagai
// awalan hash, tidak pernah terkirim) dan "meta" (WhatsApp Cloud API
// resmi Meta, internal/wa); MAIL_PROVIDER mendukung "stub" dan "smtp"
// (SMTP generik, internal/mail). Tanpa penjaga ini, nilai apa pun selain
// "stub" lolos cek production di config.Load lalu diam-diam tetap
// memakai LogStub — server terlihat production padahal OTP/email tidak
// terkirim (fail-open). Dengan meta+smtp, APP_ENV=production kini bisa
// start dari sisi kode. Turnstile (backlog B-2, tuntas) terpasang pada
// OTP request + register + POST RSVP/ucapan publik dan wajib di
// production (config.Load menolak start tanpa kunci), lihat
// docs/backlog.md §0f.
// Mode migrate sengaja tidak dijaga agar migrasi tetap bisa jalan.
func validateProviders(cfg config.Config) error {
	if cfg.WAProvider != "stub" && cfg.WAProvider != "meta" {
		return fmt.Errorf("WA_PROVIDER %q belum didukung — stub|meta", cfg.WAProvider)
	}
	if cfg.WAProvider == "meta" {
		if err := metaProvider(cfg).Validate(); err != nil {
			return err
		}
	}
	if cfg.MailProvider != "stub" && cfg.MailProvider != "smtp" {
		return fmt.Errorf("MAIL_PROVIDER %q belum didukung — stub|smtp", cfg.MailProvider)
	}
	return nil
}

func metaProvider(cfg config.Config) wa.MetaProvider {
	return wa.MetaProvider{
		PhoneNumberID: cfg.WAMetaPhoneNumberID,
		AccessToken:   cfg.WAMetaAccessToken,
		APIVersion:    cfg.WAMetaAPIVersion,
		OTPTemplate:   cfg.WAOTPTemplate,
		OTPLanguage:   cfg.WAOTPLanguage,
	}
}

// buildWAProvider memilih provider WhatsApp sesuai WA_PROVIDER (sudah
// divalidasi validateProviders + config.Load). Dipakai proses API (OTP
// + pembuatan blast) dan worker (pengiriman blast) agar keduanya tidak
// pernah berbeda provider.
func buildWAProvider(cfg config.Config, logger *slog.Logger) wa.Provider {
	if cfg.WAProvider == "meta" {
		return metaProvider(cfg)
	}
	return wa.LogStub{Logger: logger}
}

// buildMailer memilih pengirim email sesuai MAIL_PROVIDER (sudah
// divalidasi validateProviders + config.Load).
func buildMailer(cfg config.Config, logger *slog.Logger) mailpkg.Mailer {
	if cfg.MailProvider == "smtp" {
		linkBase := cfg.MailLinkBase
		if linkBase == "" {
			linkBase = cfg.PublicBaseURL
		}
		return mailpkg.SMTPMailer{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.SMTPFrom, TLSMode: cfg.SMTPTLS, LinkBase: linkBase,
		}
	}
	return mailpkg.LogStub{Logger: logger}
}

func runAPI(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := validateProviders(cfg); err != nil {
		return err
	}
	pool, err := db.NewPool(ctx, cfg.DSN())
	if err != nil {
		return err
	}
	defer pool.Close()

	// Pool sistem (peran saas_worker) untuk callback Duitku sinkron — hanya
	// dibuka bila DATABASE_URL_WORKER diisi. Tanpa pool ini callback membalas
	// 503 (fail-closed); JANGAN fallback ke pool api (peran api tidak boleh
	// menulis order lintas tenant tanpa konteks RLS).
	var systemPool *pgxpool.Pool
	if cfg.SystemDSN() != "" {
		systemPool, err = db.NewPool(ctx, cfg.SystemDSN())
		if err != nil {
			return fmt.Errorf("pool sistem (worker): %w", err)
		}
		defer systemPool.Close()
		// Pemisahan peran: pool sistem HARUS berbeda peran dari pool api.
		// Di production ini fatal; di dev/staging hanya peringatan.
		apiUser, err1 := currentDBUser(ctx, pool)
		sysUser, err2 := currentDBUser(ctx, systemPool)
		if err1 == nil && err2 == nil && apiUser == sysUser {
			if cfg.Env == "production" {
				return fmt.Errorf("DATABASE_URL_WORKER memakai peran yang sama dengan API (%s) — pemisahan peran wajib di production", apiUser)
			}
			logger.Warn("pool sistem memakai peran yang sama dengan API — periksa DATABASE_URL_WORKER", slog.String("role", apiUser))
		}
	}
	if cfg.Env == "production" && strings.Contains(cfg.DuitkuBaseURL, "sandbox") {
		logger.Warn("APP_ENV=production tetapi DUITKU_BASE_URL masih sandbox — periksa konfigurasi gateway")
	}

	q := sqlc.New(pool)
	auditW := audit.New(pool, logger)
	otpSvc := auth.NewOTPService(q, buildWAProvider(cfg, logger), cfg.OTPPepper, auditW)
	otpSvc.DailyGlobalCap = cfg.OTPDailyGlobalCap
	if !cfg.TurnstileEnabled() {
		// Hanya mungkin di luar production (config.Load menolak
		// production tanpa kunci): gerbang anti-bot B-2 mati —
		// jangan pernah senyap soal ini.
		logger.Warn("Turnstile NONAKTIF (TURNSTILE_SITE_KEY/SECRET_KEY kosong) — OTP request, register, RSVP, ucapan & klaim gift-registry publik tanpa gerbang anti-bot; hanya untuk development lokal")
	}
	deps := httpapi.Deps{OTP: otpSvc, Mail: buildMailer(cfg, logger), Audit: auditW, SystemPool: systemPool}

	insertClient, ierr := jobs.NewInsertClient(pool)
	if ierr != nil {
		return fmt.Errorf("river insert client: %w", ierr)
	}
	linkKey, lerr := cfg.WALinkKeyBytes()
	if lerr != nil {
		return fmt.Errorf("kunci token tautan WA: %w", lerr)
	}
	deps.Blast = &blast.Service{
		Pool: pool, SystemPool: systemPool,
		Provider: buildWAProvider(cfg, logger),
		Logger:   logger, Audit: auditW, BaseURL: cfg.PublicBaseURL,
		LinkKey:                linkKey,
		DailyTenantCapOverride: cfg.WABlastDailyTenantCap,
		DailyGlobalCap:         cfg.WABlastDailyGlobalCap,
		Enqueue: func(ctx context.Context, recipientID uuid.UUID) error {
			_, err := insertClient.Insert(ctx, jobs.WASendArgs{MessageID: recipientID},
				&river.InsertOpts{Queue: "wa", MaxAttempts: 5})
			return err
		},
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.New(cfg, pool, deps, logger),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api mendengarkan", slog.String("addr", cfg.HTTPAddr), slog.String("env", cfg.Env))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("sinyal berhenti diterima, graceful shutdown api")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func runWorker(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := validateProviders(cfg); err != nil {
		return err
	}
	pool, err := db.NewPool(ctx, cfg.DSN())
	if err != nil {
		return err
	}
	defer pool.Close()

	// Di mode worker, pool utama SUDAH berperan saas_worker — ia adalah pool
	// sistem untuk rekonsiliasi Duitku (tanpa pool kedua).
	auditW := audit.New(pool, logger)
	dc := duitku.NewClient(cfg.DuitkuBaseURL, cfg.DuitkuMerchantCode, cfg.DuitkuAPIKey, nil)
	paySvc := payments.NewService(pool, pool, dc, auditW, auditW, logger, cfg.DuitkuCallbackURL, cfg.DuitkuReturnURL)
	if !dc.Configured() {
		logger.Warn("duitku belum dikonfigurasi — job payment_reconcile dilewati sampai kredensial diisi")
		paySvc = nil
	}

	// Sapu media yatim: pool worker adalah pool sistem untuk media_assets
	// (policy media_assets_system_worker, migrasi 00010).
	storage, serr := media.NewStorageFromConfig(cfg)
	if serr != nil {
		logger.Warn("storage tidak dapat dirakit — job media_sweep dilewati", slog.Any("error", serr))
		storage = nil
	}
	var mediaSvc *media.Service
	if storage != nil {
		mediaSvc = media.NewService(pool, storage, logger)
	}

	// WA Blast: di mode worker pool utama SUDAH berperan saas_worker.
	linkKey, lerr := cfg.WALinkKeyBytes()
	if lerr != nil {
		return fmt.Errorf("kunci token tautan WA: %w", lerr)
	}
	blastSvc := &blast.Service{
		Pool: pool, SystemPool: pool,
		Provider: buildWAProvider(cfg, logger),
		Logger:   logger, Audit: auditW, BaseURL: cfg.PublicBaseURL,
		LinkKey:                linkKey,
		DailyTenantCapOverride: cfg.WABlastDailyTenantCap,
		DailyGlobalCap:         cfg.WABlastDailyGlobalCap,
	}

	client, err := jobs.NewWorkerClient(pool, logger, paySvc, mediaSvc, blastSvc)
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	logger.Info("worker river berjalan")

	<-ctx.Done()
	logger.Info("sinyal berhenti diterima, graceful shutdown worker")
	stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return client.Stop(stopCtx)
}
