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
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/public"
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

// apiCSP adalah kebijakan untuk API dan semua jalur non-publik: respons
// JSON/teks tidak pernah butuh memuat sumber daya apa pun, jadi semuanya
// ditolak. JANGAN terapkan kebijakan ini ke halaman HTML.
const apiCSP = "default-src 'none'; frame-ancestors 'none'"

// publicInvitationCSPFor adalah kebijakan khusus halaman undangan publik
// (/i/*). Snapshot undangan adalah SATU berkas HTML mandiri yang dirender
// server dari template tepercaya (render/templates/invitation.tmpl) dengan
// konten pengguna ter-escape kontekstual (html/template) — gaya dan
// perilakunya HIDUP di dalam berkas itu. Menerapkan apiCSP ke jalur ini
// adalah bug lapangan 2026-12-08: halaman terbitan tersaji putih polos
// dan tombol "Buka Undangan" mati, karena browser memblokir style/script
// inline snapshot. Tiap direktif di bawah diturunkan dari kebutuhan NYATA
// template (diaudit baris per baris; test csp_flow_test.go mem-parse
// snapshot terbitan dan menguji silang kebijakan ini):
//
//   - default-src 'none': basis tolak — semua kebutuhan dinyatakan eksplisit.
//   - script-src 'unsafe-inline': hanya dua blok <script> inline bawaan
//     template (penanda kelas js/locked + skrip interaksi). TIDAK ADA
//     script eksternal. 'unsafe-inline' aman di sini karena tidak ada
//     jalur injeksi: seluruh data pengguna masuk lewat html/template.
//   - style-src 'unsafe-inline': satu blok <style> inline + atribut
//     style="" di seluruh template; tidak ada stylesheet eksternal.
//   - img-src 'self': semua gambar adalah aset sendiri — AssetURL selalu
//     mengembalikan "/media/{storageKey}" (galeri, foto cover/mempelai,
//     poster video). Gambar eksternal tidak pernah dirender.
//   - media-src 'self' https:: video adalah aset /media/ sendiri ('self'),
//     TETAPI <audio> musik latar memakai invitation_data.musicUrl yang
//     skema JSON-nya memaksa ^https:// di host ARBITRER pilihan pemilik
//     undangan (tautan MP3 sah miliknya) — host tidak bisa dienumerasi,
//     jadi sumber skema https: diperlukan. http:// sudah ditolak validasi.
//   - frame-src 'self' <origin platform> https://www.youtube-nocookie.com:
//     dua iframe yang bisa muncul adalah embed livestream (renderer
//     menulis ulang URL pengguna yang host-nya di-allowlist menjadi
//     https://www.youtube-nocookie.com/embed/{id}) dan iframe widget
//     Turnstile RSVP/ucapan (backlog B-2) yang disisipkan SKRIP
//     snapshot dari konfigurasi dinamis server — widget dirender di
//     origin platform (turunan PUBLIC_BASE_URL, dinyatakan dinamis di
//     sini, tidak pernah hardcode domain) agar hostname tamu/custom
//     domain tidak perlu dienumerasi ke widget Cloudflare. 'self'
//     menutup keadaan origin platform kosong/dev (widget same-origin
//     bila PUBLIC_BASE_URL menunjuk host ini sendiri) dan tetap
//     sempit: hanya origin sendiri + origin platform terkonfigurasi +
//     youtube-nocookie. challenges.cloudflare.com SENGAJA tidak ada di
//     sini — ia hanya dimuat di dalam halaman widget origin platform
//     (CSP-nya sendiri, public.TurnstileWidgetCSP).
//   - connect-src 'self': fetch() skrip snapshot hanya menuju API publik
//     same-origin (/v1/public/turnstile-config dan
//     /v1/public/{slug}/rsvp|wishes|gift-registry). Token Turnstile
//     datang lewat postMessage dari iframe widget, bukan fetch
//     lintas-origin — jadi connect-src tidak perlu dilonggarkan.
//   - font-src 'none': snapshot hanya menyebut NAMA font-family; tidak
//     ada @font-face dan tidak ada webfont yang dimuat.
//   - object-src 'none' + base-uri 'none': tidak ada plugin/<base>;
//     pengerasan terhadap markup sisipan.
//   - form-action 'none': kedua form (RSVP, ucapan) SELALU dicegat skrip
//     inline (preventDefault + fetch) — submit natif tidak boleh
//     menavigasi ke mana pun.
//   - frame-ancestors 'self': undangan publik tidak perlu dibingkai
//     lintas-origin (proteksi clickjacking/framing liar tetap ada),
//     tetapi same-origin tetap boleh. Preview editor TIDAK membingkai
//     /i/* — ia menyuntikkan HTML render lewat srcdoc — jadi keputusan
//     ini tidak memengaruhi fitur apa pun. Pasangan legacy-nya
//     X-Frame-Options: SAMEORIGIN (bukan DENY).
//
// publicInvitationCSPFor merakit CSP /i/* untuk origin platform
// terkonfigurasi (config.PlatformOrigin, turunan PUBLIC_BASE_URL).
// Origin kosong (dev tanpa PUBLIC_BASE_URL) = frame-src 'self' +
// youtube-nocookie saja. Nilai origin berasal dari konfigurasi server
// yang sudah divalidasi config.Load (scheme http/https + host), bukan
// dari client, jadi aman disisipkan ke header.
func publicInvitationCSPFor(platformOrigin string) string {
	frameSrc := "'self'"
	if platformOrigin != "" {
		frameSrc += " " + platformOrigin
	}
	frameSrc += " https://www.youtube-nocookie.com"
	return "default-src 'none'; " +
		"script-src 'unsafe-inline'; " +
		"style-src 'unsafe-inline'; " +
		"img-src 'self'; " +
		"media-src 'self' https:; " +
		"frame-src " + frameSrc + "; " +
		"connect-src 'self'; " +
		"font-src 'none'; " +
		"object-src 'none'; " +
		"base-uri 'none'; " +
		"form-action 'none'; " +
		"frame-ancestors 'self'"
}

// securityHeaders memasang header keamanan per kelas jalur.
// platformOrigin adalah config.PlatformOrigin() (boleh kosong di dev).
func securityHeaders(platformOrigin string) func(http.Handler) http.Handler {
	invitationCSP := publicInvitationCSPFor(platformOrigin)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "no-referrer")
			switch {
			case r.URL.Path == public.TurnstileWidgetPath:
				// Halaman widget Turnstile (backlog B-2): dokumen HTML
				// origin platform yang SENGAJA di-iframe undangan di
				// hostname tamu/custom domain. CSP ketatnya sendiri
				// (public.TurnstileWidgetCSP, frame-ancestors https:)
				// dan TANPA X-Frame-Options — SAMEORIGIN/DENY akan
				// memblokir embedding custom domain. Handler widget
				// memasang header yang sama secara defensif.
				h.Set("Content-Security-Policy", public.TurnstileWidgetCSP)
			case strings.HasPrefix(r.URL.Path, "/i/"):
				// Halaman publik undangan: dokumen HTML mandiri — CSP-nya
				// sendiri (lihat publicInvitationCSPFor). Penyaji publik
				// (internal/public) tidak menimpa header ini.
				h.Set("Content-Security-Policy", invitationCSP)
				h.Set("X-Frame-Options", "SAMEORIGIN")
			default:
				h.Set("Content-Security-Policy", apiCSP)
				h.Set("X-Frame-Options", "DENY")
			}
			if strings.HasPrefix(r.URL.Path, "/v1/") {
				// Respons API tidak pernah boleh di-cache (pelajaran insiden panel proyek riset).
				h.Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- batas ukuran body per kelas endpoint ----------

func bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := int64(64 << 10) // 64 KiB default API JSON
			if strings.HasPrefix(r.URL.Path, "/v1/auth/") || strings.HasPrefix(r.URL.Path, "/v1/usher/") {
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
			// Login usher (slug+PIN) adalah permukaan kredensial yang sama
			// seperti login owner: limiter IP ketat kelas auth, di atas
			// lockout per-undangan di DB (migrasi 00023).
			if strings.HasPrefix(r.URL.Path, "/v1/auth/") || r.URL.Path == "/v1/usher/login" {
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
