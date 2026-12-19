// Package httpapi merakit router chi + API huma v2 (OpenAPI 3.1 tergenerate
// dari struct — kontrak yang sama dipakai dashboard untuk generate klien).
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/admin"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/cloudflare"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/invitations"
	mailpkg "github.com/fallahibagaskara/saas-undangan/services/api/internal/mail"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/public"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

// Deps adalah dependensi handler yang dirakit di main (agar test dapat
// menyuntikkan mailer/audit penangkap).
type Deps struct {
	OTP   *auth.OTPService
	Mail  mailpkg.Mailer
	Audit *audit.Writer
	// Payments boleh nil: server merakit layanan default (Duitku dari config,
	// pool sistem dari SystemPool) agar endpoint paket tetap hidup dan order
	// gagal tertutup 503 bila Duitku belum dikonfigurasi.
	Payments   *payments.Service
	SystemPool *pgxpool.Pool // peran saas_worker untuk callback Duitku sinkron
	// Storage boleh nil: server merakit dari config (local di dev, R2 di
	// production). Dipakai media, invitations (snapshot), dan penyaji publik.
	Storage media.Storage
	// Invitations boleh nil: server merakit layanan default dari pool +
	// SystemPool + Storage. Test dapat menyuntikkan versi sendiri.
	Invitations *invitations.Service
	// Media boleh nil: server merakit dari pool + Storage.
	Media *media.Service
	// Blast boleh nil: bila nil, endpoint WA Blast tidak didaftarkan
	// (server tetap jalan untuk auth/payments/invitations).
	Blast *blast.Service
	// Admin boleh nil: server merakit layanan default dari pool + SystemPool.
	// Tanpa SystemPool, endpoint admin membalas 503 (fail-closed).
	Admin *admin.Service
	// Turnstile boleh nil: server merakit verifier dari config bila
	// kunci terisi (production selalu — config.Load menolak tanpa
	// kunci). Test menyuntikkan verifier ke siteverify palsu.
	// Verifier yang sama menjaga OTP/register dan POST RSVP/ucapan
	// publik (action berbeda per konteks).
	Turnstile *turnstile.Verifier
}

// New membangun handler HTTP lengkap untuk mode api.
func New(cfg config.Config, pool *pgxpool.Pool, deps Deps, logger *slog.Logger) http.Handler {
	installErrorSanitizer() // QA-01: lucuti value sensitif dari error huma
	q := sqlc.New(pool)

	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(recoverer(logger))
	r.Use(accessLog(logger))
	r.Use(securityHeaders(cfg.PlatformOrigin()))
	r.Use(bodyLimit)
	// Rate limit dasar: umum 20/dtk burst 60; auth per config (default
	// 1 per 6 dtk, burst 5) per IP. Nilai config <= 0 jatuh ke default agar
	// Config yang dirakit manual (test) tetap aman.
	authPerSec, authBurst := cfg.RateAuthPerSec, cfg.RateAuthBurst
	if authPerSec <= 0 {
		authPerSec = 1.0 / 6
	}
	if authBurst <= 0 {
		authBurst = 5
	}
	r.Use(rateLimitMiddleware(newIPLimiter(20, 60), newIPLimiter(authPerSec, authBurst)))
	r.Use(originCheck)
	r.Use(sessionMiddleware(q, cfg, logger))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeHealth(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeHealth(w, http.StatusServiceUnavailable, map[string]string{"status": "db tidak siap"})
			return
		}
		writeHealth(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	humaCfg := huma.DefaultConfig("SaaS Undangan API", "0.1.0")
	humaCfg.Info.Description = "API SaaS Undangan Digital — fondasi (auth). Kontrak tergenerate dari kode Go."
	api := humachi.New(r, humaCfg)

	// Gerbang Turnstile B-2: rakit dari config bila aktif dan tidak
	// disuntikkan test. Tanpa kunci (development saja) verifier nil
	// dan endpoint auth berjalan tanpa gerbang — main mencatat
	// peringatan keras saat startup agar tidak senyap.
	turnstileVerifier := deps.Turnstile
	if turnstileVerifier == nil && cfg.TurnstileEnabled() {
		turnstileVerifier = &turnstile.Verifier{
			Secret:    cfg.TurnstileSecretKey,
			Hostnames: cfg.TurnstileExpectedHostnames(),
		}
	}
	handlers := &auth.Handlers{
		Q: q, Pool: pool, OTP: deps.OTP, Cfg: cfg, Logger: logger,
		Audit: deps.Audit, Mail: deps.Mail, Turnstile: turnstileVerifier,
	}
	handlers.Register(api)

	// Order & pembayaran Duitku (PRD-v2 §5.3).
	paySvc := deps.Payments
	if paySvc == nil {
		var sysAudit *audit.Writer
		if deps.SystemPool != nil {
			sysAudit = audit.New(deps.SystemPool, logger)
		}
		paySvc = payments.NewService(pool, deps.SystemPool,
			duitku.NewClient(cfg.DuitkuBaseURL, cfg.DuitkuMerchantCode, cfg.DuitkuAPIKey, nil),
			deps.Audit, sysAudit, logger, cfg.DuitkuCallbackURL, cfg.DuitkuReturnURL)
	}
	payHandlers := &payments.Handlers{Svc: paySvc}
	payHandlers.Register(api)
	// Callback Duitku: POST form mentah (bukan huma/JSON) — lihat
	// internal/payments/handlers.go. Didaftarkan di chi agar tidak terkena
	// validasi JSON huma; originCheck sudah mengecualikan path ini.
	r.Post("/v1/payments/callback", (&payments.CallbackHandler{Svc: paySvc, Logger: logger}).ServeHTTP)

	// ---------- Media + Invitations + penyaji publik (sprint Invitations) ----------
	storage := deps.Storage
	if storage == nil {
		var err error
		storage, err = media.NewStorageFromConfig(cfg)
		if err != nil {
			// Storage salah konfigurasi = fail-closed: server tetap jalan
			// untuk auth/payments, endpoint media & publish akan menolak.
			logger.Error("storage tidak dapat dirakit — media & publish nonaktif", slog.Any("error", err))
			storage = nil
		}
	}
	mediaSvc := deps.Media
	if mediaSvc == nil && storage != nil {
		mediaSvc = media.NewService(pool, storage, logger)
	}
	if mediaSvc != nil {
		mediaHandlers := &media.Handlers{Svc: mediaSvc, Logger: logger}
		mediaHandlers.Register(api)
		// Upload multipart driver local (R2 memakai presigned PUT langsung).
		r.Post("/v1/media/{id}/upload", mediaHandlers.UploadLocalHandler)
	}
	invSvc := deps.Invitations
	if invSvc == nil {
		renderer, rerr := render.NewRenderer()
		if rerr != nil {
			logger.Error("renderer gagal dirakit — invitations nonaktif", slog.Any("error", rerr))
		} else {
			invSvc = &invitations.Service{
				Pool: pool, SystemPool: deps.SystemPool, Storage: storage,
				Purger:   cloudflare.NewPurger(cfg.CFAPIToken, cfg.CFZoneID, logger),
				Renderer: renderer, Logger: logger, Audit: deps.Audit,
				BaseURL: cfg.PublicBaseURL,
			}
		}
	}
	if invSvc != nil {
		invitations.RegisterRoutes(api, invSvc)
		// Penyaji publik: snapshot /i/:slug + API publik RSVP/ucapan.
		// Gerbang Turnstile B-2 publik memakai verifier yang sama
		// dengan OTP/register (hostname siteverify token publik =
		// host platform karena widget dirender di iframe origin
		// platform — internal/public/turnstile.go).
		pubHandler := public.New(invSvc, logger)
		pubHandler.Turnstile = turnstileVerifier
		pubHandler.TurnstileSiteKey = cfg.TurnstileSiteKey
		pubHandler.PlatformOrigin = cfg.PlatformOrigin()
		pubHandler.Routes(r)
	}
	// WA Blast + opt-out (PRD-v2 §5.8).
	if deps.Blast != nil {
		blast.RegisterRoutes(api, deps.Blast)
	}
	// Panel Admin minimal (sprint Admin, PRD-v2 §5.2).
	adminSvc := deps.Admin
	if adminSvc == nil {
		adminSvc = &admin.Service{Pool: pool, SystemPool: deps.SystemPool, Audit: deps.Audit, Logger: logger}
	}
	(&admin.Handlers{Svc: adminSvc}).Register(api)
	if storage != nil {
		// Berkas media final untuk halaman publik.
		r.Get("/media/*", media.ServeMediaHandler(storage))
	}

	return r
}

func writeHealth(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
