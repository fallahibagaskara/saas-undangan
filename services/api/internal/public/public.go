// Package public melayani undangan terpublish ke tamu: penyajian snapshot
// HTML (/i/:slug), OG image, data publik, RSVP, dan ucapan.
//
// Aturan keamanan (security-review-v2):
//   - Hanya status=published yang tayang; suspended/draft/kedaluwarsa -> 404
//     (tidak membocorkan keberadaan undangan).
//   - Personalisasi token: nama tamu disisipkan ke snapshot di sisi server
//     dengan html-escape; header Cache-Control: private, no-store +
//     Referrer-Policy: no-referrer agar URL bertoken tidak bocor ke cache
//     atau referer.
//   - Tanpa token: snapshot boleh di-cache edge 5 menit.
//   - RSVP/ucapan/klaim gift-registry publik dilindungi limiter
//     per-(undangan, IP) di memori DAN gerbang Turnstile backlog B-2
//     (action public_rsvp / public_wish / public_gift_claim,
//     fail-closed 403/503 persis pola OTP/register) bila verifier
//     terkonfigurasi — widget dirender di iframe origin platform,
//     lihat turnstile.go di paket ini.
//   - Ucapan publik SELALU masuk Review (is_hidden=true).
package public

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/invitations"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

// Handler melayani rute publik undangan.
type Handler struct {
	Invitations *invitations.Service
	Logger      *slog.Logger
	// Turnstile adalah gerbang anti-bot backlog B-2 untuk POST RSVP +
	// ucapan + klaim gift-registry publik. Nil = nonaktif eksplisit (hanya development/test
	// tanpa kunci — config.Load menolak production tanpa kunci, dan
	// httpapi.New merakit verifier dari config bila aktif).
	Turnstile *turnstile.Verifier
	// TurnstileSiteKey adalah site key PUBLIK untuk halaman widget
	// (turnstile.go). Secret tidak pernah masuk paket ini.
	TurnstileSiteKey string
	// PlatformOrigin adalah origin platform turunan PUBLIC_BASE_URL
	// (config.PlatformOrigin) — asal halaman widget iframe dan nilai
	// yang divalidasi snapshot pada postMessage token.
	PlatformOrigin string
	limiter        *ipLimiter
}

func New(inv *invitations.Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{Invitations: inv, Logger: logger, limiter: newIPLimiter(10, time.Minute)}
}

// Routes mendaftarkan rute publik ke chi router.
func (h *Handler) Routes(r chi.Router) {
	// Konfigurasi + halaman widget Turnstile publik (segmen statis;
	// slug yang sama dilarang reservedSlugs). Didaftarkan sebelum
	// rute {slug} agar maksudnya terbaca jelas — chi memang
	// memprioritaskan segmen statis atas parameter.
	r.Get(TurnstileConfigPath, h.turnstileConfig)
	r.Get(TurnstileWidgetPath, h.turnstileWidget)
	r.Get("/i/{slug}", h.serveInvitation)
	r.Get("/i/{slug}/og.png", h.serveOG)
	r.Get("/v1/public/{slug}", h.publicData)
	r.Get("/v1/public/{slug}/wishes", h.listWishes)
	r.Post("/v1/public/{slug}/rsvp", h.submitRSVP)
	r.Post("/v1/public/{slug}/wishes", h.submitWish)
	r.Get("/v1/public/{slug}/gift-registry", h.listRegistry)
	r.Post("/v1/public/{slug}/gift-registry/{itemID}/claim", h.claimRegistry)
}

func (h *Handler) log() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return slog.Default()
}

// marker tamu di snapshot: <span data-guest-name>...</span>
var guestNameMarker = regexp.MustCompile(`(?s)(<span data-guest-name>).*?(</span>)`)

func personalizeHTML(htmlStr, guestName string) string {
	if guestName == "" {
		return htmlStr
	}
	escaped := html.EscapeString(guestName)
	return guestNameMarker.ReplaceAllString(htmlStr, "${1}"+escaped+"${2}")
}

// serveInvitation menyajikan snapshot HTML.
func (h *Handler) serveInvitation(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimSpace(r.URL.Query().Get("t"))
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	var guestName string
	var guestID *uuid.UUID
	var guestVariantID *uuid.UUID
	if token != "" {
		g, err := h.Invitations.ResolveGuestToken(r.Context(), token)
		if err != nil || g.InvitationID != inv.ID {
			// Token salah/tidak cocok -> tetap tayang sebagai tamu umum
			// (jangan bocorkan validitas token lewat 401).
			h.log().DebugContext(r.Context(), "token tamu tidak cocok", slog.String("slug", slug))
		} else {
			guestName = g.Name
			id := g.ID
			guestID = &id
			if g.VariantID.Valid {
				vid := uuid.UUID(g.VariantID.Bytes)
				guestVariantID = &vid
			}
		}
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	var htmlStr string
	// Split Invitation (migrasi 00017): tamu yang ditetapkan ke varian
	// menerima snapshot varian itu. Snapshot varian hilang di storage
	// (mis. varian dibuat setelah publish terakhir) -> jatuh ke basis,
	// tidak pernah 404 selama undangan published.
	if guestVariantID != nil {
		if v, err := h.Invitations.GetVariantSystem(r.Context(), *guestVariantID); err == nil && v.InvitationID == inv.ID {
			if s, err := h.Invitations.LoadVariantSnapshotHTML(r.Context(), inv, v.Key); err == nil {
				htmlStr = s
			} else {
				h.log().DebugContext(r.Context(), "snapshot varian tidak tersedia, pakai basis",
					slog.String("slug", slug), slog.String("variant", v.Key))
			}
		}
	}
	if lang == "en" && guestName == "" {
		// Dual bahasa: render ulang dari snapshot DB dengan Lang=en.
		// Di-cache privat (konten dinamis per bahasa).
		if s, err := h.Invitations.LoadSnapshotForLang(r.Context(), inv, "en"); err == nil {
			htmlStr = s
		}
	}
	if htmlStr == "" {
		s, err := h.Invitations.LoadSnapshotHTML(r.Context(), inv)
		if err != nil {
			h.log().ErrorContext(r.Context(), "gagal memuat snapshot", slog.String("slug", slug), slog.Any("error", err))
			http.NotFound(w, r)
			return
		}
		htmlStr = s
	}
	if guestName != "" {
		htmlStr = personalizeHTML(htmlStr, guestName)
		w.Header().Set("Cache-Control", "private, no-store")
		// Prefill RSVP: sisipkan nama + status kehadiran tamu bertoken.
		htmlStr = h.prefillRSVP(r.Context(), htmlStr, inv.ID, guestID, guestName)
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(htmlStr))
}

// prefillRSVP menyisipkan nama tamu + status RSVP-nya ke form snapshot
// (value input nama + radio kehadiran yang tercentang). Semua nilai
// di-escape; bila tidak ada RSVP, hanya nama yang diisi.
func (h *Handler) prefillRSVP(ctx context.Context, htmlStr string, invitationID uuid.UUID, guestID *uuid.UUID, guestName string) string {
	if guestID == nil {
		return htmlStr
	}
	// Nama: <input ... data-rsvp-name value="">
	nameRe := regexp.MustCompile(`(<input[^>]*data-rsvp-name[^>]*value=")[^"]*(")`)
	htmlStr = nameRe.ReplaceAllString(htmlStr, "${1}"+html.EscapeString(guestName)+"${2}")
	// Kehadiran: pindahkan `checked` ke radio yang sesuai.
	rsvp, ok, err := h.Invitations.GetRSVPByGuest(ctx, invitationID, *guestID)
	if err != nil || !ok {
		return htmlStr
	}
	att := rsvp.Attendance // attending | declined
	// Hapus semua checked dari radio attendance, lalu pasang di yang benar.
	attRe := regexp.MustCompile(`(<input[^>]*name="attendance"[^>]*)( checked)([^>]*>)`)
	htmlStr = attRe.ReplaceAllString(htmlStr, "${1}${3}")
	target := "data-rsvp-attending"
	if att == "declined" {
		target = "data-rsvp-declined"
	}
	targetRe := regexp.MustCompile(`(<input[^>]*` + target + `[^>]*)(/?>)`)
	htmlStr = targetRe.ReplaceAllString(htmlStr, "${1} checked${2}")
	return htmlStr
}

// serveOG menyajikan OG image versi aktif. Parameter ?v={kunci varian}
// (yang ditunjuk meta og:image snapshot varian) melayani OG PER VARIAN;
// kunci tak dikenal/format salah jatuh ke OG basis, tidak pernah 404
// selama undangan published.
func (h *Handler) serveOG(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var b []byte
	var err2 error
	if vKey := strings.TrimSpace(r.URL.Query().Get("v")); vKey != "" {
		b, err2 = h.Invitations.LoadVariantOGBytes(r.Context(), inv, vKey)
	} else {
		b, err2 = h.Invitations.LoadOGBytes(r.Context(), inv)
	}
	if err2 != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

// publicData mengembalikan data publik undangan (tanpa data sensitif).
func (h *Handler) publicData(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	snap, err := h.Invitations.LoadSnapshot(r.Context(), inv)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Tamu bertoken yang ditetapkan ke varian menerima data variannya
	// (snapshot JSON varian yang dibekukan saat publish) — sama seperti
	// halaman HTML-nya. Gagal memuat varian -> data basis, bukan 404.
	if token := strings.TrimSpace(r.URL.Query().Get("t")); token != "" {
		if g, gerr := h.Invitations.ResolveGuestToken(r.Context(), token); gerr == nil && g.InvitationID == inv.ID && g.VariantID.Valid {
			if v, verr := h.Invitations.GetVariantSystem(r.Context(), uuid.UUID(g.VariantID.Bytes)); verr == nil && v.InvitationID == inv.ID {
				if vsnap, lerr := h.Invitations.LoadVariantSnapshot(r.Context(), inv, v.Key); lerr == nil {
					snap = vsnap
				}
			}
		}
	}
	events := make([]map[string]any, 0, len(snap.Data.Events))
	for _, e := range snap.Data.Events {
		events = append(events, map[string]any{
			"kind": e.Kind, "date": e.Date, "time": e.Time,
			"venue": e.Venue, "address": e.Address, "maps_url": e.MapsURL,
		})
	}
	primary := snap.PrimaryEvent()
	countdown := ""
	if primary != nil && primary.Date != "" {
		countdown = primary.Date
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":          inv.Slug,
		"title":         inv.Title,
		"bride_name":    snap.Data.BrideName,
		"groom_name":    snap.Data.GroomName,
		"events":        events,
		"countdown":     countdown,
		"theme_slug":    snap.ThemeSlug,
		"motion_preset": snap.MotionPreset(),
	})
}

// listWishes mengembalikan ucapan yang sudah diterbitkan owner.
func (h *Handler) listWishes(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		fmt.Sscanf(v, "%d", &limit)
	}
	rows, err := h.Invitations.ListWishesPublic(r.Context(), inv, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "gagal memuat ucapan"})
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, wsh := range rows {
		items = append(items, map[string]any{
			"id": wsh.ID.String(), "name": wsh.Name, "message": wsh.Message,
			"created_at": wsh.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"wishes": items, "items": items, "total": len(items)})
}

// submitRSVP menerima RSVP publik (upsert per nama ternormalisasi).
func (h *Handler) submitRSVP(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !h.limiter.Allow(inv.ID.String() + "|" + clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "terlalu banyak percobaan, coba lagi sebentar"})
		return
	}
	var in invitations.RSVPInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body bukan JSON valid"})
		return
	}
	// Gerbang Turnstile B-2 (fail-closed) sebelum pencatatan apa pun.
	if !h.verifyTurnstile(w, r, in.TurnstileToken, TurnstileActionRSVP) {
		return
	}
	var guestID *uuid.UUID
	token := strings.TrimSpace(r.URL.Query().Get("t"))
	if token == "" {
		token = strings.TrimSpace(in.Token)
	}
	if token != "" {
		if g, err := h.Invitations.ResolveGuestToken(r.Context(), token); err == nil && g.InvitationID == inv.ID {
			id := g.ID
			guestID = &id
		}
	}
	row, err := h.Invitations.SubmitRSVP(r.Context(), inv, guestID, in)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": row.ID.String(), "name": row.Name, "attendance": row.Attendance,
		"guest_count": row.GuestCount,
	})
}

// submitWish menerima ucapan publik (masuk Review).
func (h *Handler) submitWish(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !h.limiter.Allow(inv.ID.String() + "|w|" + clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "terlalu banyak percobaan, coba lagi sebentar"})
		return
	}
	var in invitations.WishInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body bukan JSON valid"})
		return
	}
	// Gerbang Turnstile B-2 (fail-closed) sebelum pencatatan apa pun.
	if !h.verifyTurnstile(w, r, in.TurnstileToken, TurnstileActionWish) {
		return
	}
	var guestID *uuid.UUID
	token := strings.TrimSpace(r.URL.Query().Get("t"))
	if token == "" {
		token = strings.TrimSpace(in.Token)
	}
	if token != "" {
		if g, err := h.Invitations.ResolveGuestToken(r.Context(), token); err == nil && g.InvitationID == inv.ID {
			id := g.ID
			guestID = &id
		}
	}
	row, err := h.Invitations.SubmitWish(r.Context(), inv, guestID, in)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": row.ID.String(), "name": row.Name,
		"status":  "review",
		"message": "Ucapanmu masuk antrean review dan akan tampil setelah disetujui.",
	})
}

// listRegistry mengembalikan Gift Registry publik: nama barang, harga
// perkiraan, tautan toko, catatan, dan status klaim. Nama tamu pengklaim
// TIDAK PERNAH disertakan (data pribadi).
func (h *Handler) listRegistry(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	items, err := h.Invitations.ListRegistryPublic(r.Context(), inv)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "gagal memuat daftar hadiah"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// claimRegistry menerima klaim "akan dibeli" dari tamu. Respons hanya
// menyebut status klaim — tidak pernah siapa pengklaimnya.
func (h *Handler) claimRegistry(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	inv, err := h.Invitations.LoadPublishedBySlug(r.Context(), slug)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !h.limiter.Allow(inv.ID.String() + "|g|" + clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "terlalu banyak percobaan, coba lagi sebentar"})
		return
	}
	itemID, err := uuid.Parse(chi.URLParam(r, "itemID"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "id barang tidak valid"})
		return
	}
	var in struct {
		Name           string `json:"name"`
		TurnstileToken string `json:"turnstile_token,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body bukan JSON valid"})
		return
	}
	// Gerbang Turnstile (fail-closed) sebelum klaim dicatat — pola
	// yang sama persis dengan RSVP/ucapan.
	if !h.verifyTurnstile(w, r, in.TurnstileToken, TurnstileActionGiftClaim) {
		return
	}
	if err := h.Invitations.ClaimRegistryPublic(r.Context(), inv, itemID, in.Name); err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "tidak ditemukan"):
			writeJSON(w, http.StatusNotFound, map[string]any{"error": msg})
		case strings.Contains(msg, "sudah diklaim"):
			writeJSON(w, http.StatusConflict, map[string]any{"error": msg})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": itemID.String(), "claimed": true})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// clientIP mengambil IP klien (mendukung X-Forwarded-For satu hop).
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		return host[:i]
	}
	return host
}

// ---------- limiter per-IP sederhana ----------

type ipLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{hits: map[string][]time.Time{}, limit: limit, window: window}
}

func (l *ipLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	hits := l.hits[key]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}
