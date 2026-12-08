package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
	"golang.org/x/time/rate"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// ---------- logging & recover ----------

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func accessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: 200}
			next.ServeHTTP(sw, r)
			logger.Info("http",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", sw.status),
				slog.Duration("dur", time.Since(start)),
				slog.String("request_id", chimw.GetReqID(r.Context())),
			)
		})
	}
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic di handler", slog.Any("panic", rec), slog.String("path", r.URL.Path))
					writeJSONError(w, http.StatusInternalServerError, "internal error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- header keamanan ----------

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			// Respons API tidak pernah boleh di-cache (pelajaran insiden panel proyek riset).
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- batas ukuran body per kelas endpoint ----------

func bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := int64(64 << 10) // 64 KiB default API JSON
			if strings.HasPrefix(r.URL.Path, "/v1/auth/") {
				limit = 32 << 10
			}
			if strings.HasSuffix(r.URL.Path, "/guests/import") {
				// Impor CSV tamu: isi berkas dikirim sebagai teks JSON
				// (maks 1000 baris ditegakkan di lapisan layanan).
				limit = 2 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- rate limit per IP (memori proses; limit akurat lintas-proses
// untuk OTP/login ditegakkan di lapisan layanan/DB — Rizky v2 §1.5) ----------

type ipLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	limit    rate.Limit
	burst    int
}

func newIPLimiter(perSec float64, burst int) *ipLimiter {
	l := &ipLimiter{limiters: map[string]*rate.Limiter{}, limit: rate.Limit(perSec), burst: burst}
	go func() { // penyapu entri diam
		for range time.Tick(10 * time.Minute) {
			l.mu.Lock()
			l.limiters = map[string]*rate.Limiter{}
			l.mu.Unlock()
		}
	}()
	return l
}

func (l *ipLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.limiters[ip]
	if !ok {
		lim = rate.NewLimiter(l.limit, l.burst)
		l.limiters[ip] = lim
	}
	return lim.Allow()
}

func clientIP(r *http.Request) string {
	// Di belakang Caddy nanti, IP klien datang dari X-Forwarded-For yang hanya
	// boleh dipercaya dari proxy tepercaya — fondasi ini memakai RemoteAddr.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func rateLimitMiddleware(general, authL *ipLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lim := general
			if strings.HasPrefix(r.URL.Path, "/v1/auth/") {
				lim = authL
			}
			if !lim.allow(clientIP(r)) {
				writeJSONError(w, http.StatusTooManyRequests, "terlalu banyak permintaan, coba lagi sebentar")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- CSRF: pemeriksaan Origin + Content-Type untuk mutasi ----------

func originCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// PENGECUALIAN: callback Duitku adalah POST form-urlencoded
		// server-to-server (bukan browser): tidak ada Origin yang bermakna
		// dan Content-Type-nya bukan JSON. Ia dilindungi signature MD5 +
		// re-query status (internal/payments), bukan pemeriksaan Origin —
		// memaksakan aturan ini akan membuat SEMUA callback ditolak 415 dan
		// pembayaran hilang.
		if r.URL.Path == "/v1/payments/callback" {
			next.ServeHTTP(w, r)
			return
		}
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if origin := r.Header.Get("Origin"); origin != "" {
				// Satu origin (SPA + API se-host): Origin wajib se-host dengan Host.
				if u, err := parseOriginHost(origin); err != nil || u != r.Host {
					writeJSONError(w, http.StatusForbidden, "origin tidak diizinkan")
					return
				}
			}
			if r.ContentLength != 0 {
				ct := r.Header.Get("Content-Type")
				// PENGECUALIAN SEMPIT: upload media lokal (dev) adalah
				// multipart/form-data — endpoint chi di luar huma, tetap
				// diautentikasi sesi + pemeriksaan Origin di atas.
				isMediaUpload := strings.HasPrefix(r.URL.Path, "/v1/media/") && strings.HasSuffix(r.URL.Path, "/upload")
				if isMediaUpload && strings.HasPrefix(ct, "multipart/form-data") {
					next.ServeHTTP(w, r)
					return
				}
				if !strings.HasPrefix(ct, "application/json") {
					writeJSONError(w, http.StatusUnsupportedMediaType, "Content-Type wajib application/json")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func parseOriginHost(origin string) (string, error) {
	// origin berbentuk scheme://host[:port]
	rest := origin
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.Index(rest, "/"); i >= 0 {
		rest = rest[:i]
	}
	return rest, nil
}

// ---------- sesi ----------

// sessionMiddleware memasang RequestMeta selalu, dan Info auth bila cookie
// sesi sah. Cookie sesi DUPLIKAT ditolak mentah-mentah (indikasi cookie
// tossing dari subdomain tenant — Rizky v2 §2.1).
func sessionMiddleware(q *sqlc.Queries, cfg config.Config, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithMeta(r.Context(), auth.RequestMeta{
				IP:        clientIP(r),
				UserAgent: r.UserAgent(),
			})
			r = r.WithContext(ctx)

			n := auth.CountSessionCookies(r, cfg.SessionCookieName)
			if n > 1 {
				logger.Warn("cookie sesi duplikat ditolak", slog.String("path", r.URL.Path))
				writeJSONError(w, http.StatusBadRequest, "cookie sesi duplikat")
				return
			}
			if n == 1 {
				if c, err := r.Cookie(cfg.SessionCookieName); err == nil && c.Value != "" {
					if info, ok := loadSessionWithConfig(r.Context(), q, cfg, c.Value); ok {
						r = r.WithContext(auth.WithInfo(r.Context(), info))
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// loadSessionWithConfig memuat sesi + identitas user. TOTPVerified true bila
// peran customer (2FA tidak wajib) atau sessions.twofa_at terisi (admin/
// support sudah menyelesaikan langkah kedua). Perpanjangan geser memakai
// TTL per peran (sesi admin lebih pendek — backlog B-1).
func loadSessionWithConfig(ctx context.Context, q *sqlc.Queries, cfg config.Config, rawToken string) (auth.Info, bool) {
	sess, err := q.GetSessionByTokenHash(ctx, auth.HashSessionToken(rawToken))
	if err != nil {
		return auth.Info{}, false
	}
	user, err := q.GetUserByID(ctx, sess.UserID)
	if err != nil || user.Status != "active" {
		return auth.Info{}, false
	}
	ttl := cfg.SessionTTL
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	if user.Role == "admin" || user.Role == "support" {
		if cfg.AdminSessionTTL > 0 {
			ttl = cfg.AdminSessionTTL
		} else {
			ttl = 8 * time.Hour
		}
	}
	// Perpanjangan geser: sentuh maksimal 1x per jam.
	if time.Since(sess.LastSeenAt) > time.Hour {
		_ = q.TouchSession(ctx, sqlc.TouchSessionParams{
			ID:        sess.ID,
			ExpiresAt: time.Now().Add(ttl),
		})
	}
	verified := user.Role == "customer" || sess.TwofaAt != nil
	return auth.Info{UserID: user.ID, SessionID: sess.ID, Role: user.Role, TOTPVerified: verified}, true
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":` + strconvQuote(msg) + `}`))
}

func strconvQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		if c == '"' || c == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	b.WriteByte('"')
	return b.String()
}
