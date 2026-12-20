package public

// Gerbang Turnstile pada POST RSVP + ucapan + klaim gift-registry
// publik (sisa backlog B-2 ditutup 2026-12-19; klaim gift-registry
// menyusul 2026-12-20). Desain iframe origin platform:
//
// Widget TIDAK dirender langsung di hostname tamu. Halaman widget
// disajikan server dari origin platform (turunan PUBLIC_BASE_URL) dan
// disisipkan snapshot undangan sebagai <iframe>; token dikirim ke
// halaman undangan via postMessage. Alasannya terverifikasi: widget
// Turnstile free menampung maks 10 hostname (root domain mencakup
// subdomainnya), tetapi custom domain tamu tidak bisa dienumerasi —
// sedangkan hostname yang dicek Turnstile adalah hostname DOKUMEN
// tempat widget dirender. Dengan iframe origin platform, satu hostname
// terdaftar melayani subdomain tenant DAN custom domain masa depan,
// dan hostname pada respons siteverify selalu host platform yang
// sudah ada di allowlist verifier (TURNSTILE_HOSTNAMES / host
// PUBLIC_BASE_URL; config.Load menolak start bila host platform tidak
// ada di allowlist itu).
//
// Site key TIDAK dibakar ke snapshot HTML: skrip snapshot mengambil
// konfigurasi dinamis same-origin (GET /v1/public/turnstile-config)
// lalu menyisipkan iframe per action. Rotasi kunci tidak mewajibkan
// publish ulang undangan. Konsekuensi yang diterima & didokumentasikan
// (docs/backlog.md B-2): snapshot lama pra-fitur POST tanpa token dan
// DITOLAK bila Turnstile aktif — produk belum launch publik, undangan
// lama cukup publish ulang; tidak ada jalur bypass tokenless
// per-undangan (itu bisa dilewati penyerang).
//
// Trade-off jujur frame-ancestors: halaman widget mengizinkan
// embedding https dari origin mana pun (undangan bisa di custom
// domain), jadi situs lain bisa ikut embed dan memanen token. Tiap
// token tetap harus dipecahkan Turnstile dan sekali pakai, jadi
// gerbang ini tetap gesekan anti-bot massal — bukan bukti kemanusiaan
// (security-review-v2 §5.3) — dan limiter per-(undangan, IP) tetap
// berlaku di belakangnya.
//
// Scope: RSVP, ucapan, dan klaim gift-registry — ketiganya POST
// publik tanpa autentikasi, masing-masing action sendiri, dan tetap
// di belakang limiter per-(undangan, IP) yang sama.

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/turnstile"
)

// Action Turnstile per konteks endpoint publik (diperiksa terhadap
// respons siteverify; halaman widget memakai action yang sama).
// Token untuk action lain — termasuk otp_request/register — ditolak.
const (
	TurnstileActionRSVP      = "public_rsvp"
	TurnstileActionWish      = "public_wish"
	TurnstileActionGiftClaim = "public_gift_claim"
)

// Path halaman widget + konfigurasi dinamis. Keduanya segmen statis di
// bawah /v1/public/; slug undangan yang sama persis dilarang lewat
// reservedSlugs (internal/invitations) agar tidak tertimpa rute ini.
const (
	TurnstileConfigPath = "/v1/public/turnstile-config"
	TurnstileWidgetPath = "/v1/public/turnstile-widget"
)

// TurnstileWidgetCSP adalah CSP khusus halaman widget: hanya skrip/
// frame/connect/img dari challenges.cloudflare.com + inline seperlunya
// (skrip perender widget + gaya minimal halaman ini).
// frame-ancestors mengizinkan embedding https (undangan di subdomain
// tenant maupun custom domain) + http localhost untuk dev; pasangan
// legacy X-Frame-Options SENGAJA tidak dipasang untuk jalur ini
// (SAMEORIGIN/DENY akan memblokir custom domain di browser lama yang
// tidak mengenal frame-ancestors). Lihat trade-off di kepala berkas.
const TurnstileWidgetCSP = "default-src 'none'; " +
	"script-src https://challenges.cloudflare.com 'unsafe-inline'; " +
	"style-src 'unsafe-inline'; " +
	"frame-src https://challenges.cloudflare.com; " +
	"connect-src https://challenges.cloudflare.com; " +
	"img-src https://challenges.cloudflare.com; " +
	"font-src 'none'; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'none'; " +
	"frame-ancestors 'self' https: http://localhost:* http://127.0.0.1:*"

// turnstileEnabled melaporkan apakah gerbang publik aktif. Verifier
// nil = nonaktif eksplisit (development tanpa kunci; config.Load
// menolak production tanpa kunci) — form berjalan tanpa token seperti
// sebelum fitur ini.
func (h *Handler) turnstileEnabled() bool { return h.Turnstile != nil }

// verifyTurnstile menegakkan gerbang B-2 publik bila aktif, pola yang
// sama persis dengan OTP/register (auth.Handlers.verifyTurnstile):
// fail-closed — token hilang/ditolak = 403, siteverify tidak
// terjangkau/bermasalah = 503; pada kedua kasus kiriman TIDAK
// dicatat. Token tidak pernah dicatat/digemakan; error verifier hanya
// memuat kode Cloudflare/klasifikasi. Mengembalikan false bila respons
// error sudah ditulis.
func (h *Handler) verifyTurnstile(w http.ResponseWriter, r *http.Request, token, action string) bool {
	if h.Turnstile == nil {
		return true
	}
	err := h.Turnstile.Verify(r.Context(), token, action, clientIP(r))
	if err == nil {
		return true
	}
	h.log().WarnContext(r.Context(), "verifikasi Turnstile publik gagal",
		slog.String("action", action), slog.Any("error", err))
	if errors.Is(err, turnstile.ErrRejected) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": "verifikasi keamanan gagal — selesaikan pemeriksaan keamanan lalu coba lagi",
		})
		return false
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"error": "verifikasi keamanan sedang tidak tersedia — coba lagi sebentar",
	})
	return false
}

// turnstileConfig melayani konfigurasi dinamis untuk skrip snapshot:
// apakah gerbang aktif, origin platform (untuk validasi postMessage
// di sisi undangan), dan URL widget absolut origin platform per
// action. Site key TIDAK ikut di sini — ia hanya tampil di halaman
// widget itu sendiri; secret tidak pernah ke client dalam bentuk apa
// pun. Respons tidak di-cache (middleware /v1/ memasang no-store)
// agar rotasi kunci/origin langsung berlaku tanpa publish ulang.
func (h *Handler) turnstileConfig(w http.ResponseWriter, _ *http.Request) {
	if !h.turnstileEnabled() {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	out := map[string]any{"enabled": true}
	// Origin platform kosong hanya mungkin bila verifier disuntikkan
	// test tanpa konfigurasi lengkap — config.Load menolak keadaan
	// itu di runtime nyata. Dalam keadaan itu URL widget sengaja
	// TIDAK dikarang: snapshot menampilkan pesan coba lagi dan server
	// tetap menolak POST tokenless (fail-closed), bukan diam-diam
	// meloloskan.
	if h.PlatformOrigin != "" {
		out["platform_origin"] = h.PlatformOrigin
		out["widgets"] = map[string]any{
			TurnstileActionRSVP:      h.PlatformOrigin + TurnstileWidgetPath + "?action=" + TurnstileActionRSVP,
			TurnstileActionWish:      h.PlatformOrigin + TurnstileWidgetPath + "?action=" + TurnstileActionWish,
			TurnstileActionGiftClaim: h.PlatformOrigin + TurnstileWidgetPath + "?action=" + TurnstileActionGiftClaim,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// turnstileWidget menyajikan halaman widget yang di-iframe undangan.
// Halaman ini hidup di origin platform; widget Cloudflare dirender di
// sini sehingga hostname siteverify = host platform. Satu-satunya hal
// yang keluar dari iframe adalah postMessage {type, action, token}
// ke parent (targetOrigin "*" karena parent bisa custom domain mana
// pun — token sekali pakai & terikat action; parent WAJIB memvalidasi
// event.origin == origin platform dari konfigurasi server sebelum
// menerima token, lihat skrip snapshot). Pesan reset dari parent
// ({type:"saas-turnstile-reset", action}) meminta token baru setelah
// submit/gagal agar token basi tidak dipakai ulang; siapa pun bisa
// mengirim reset — tidak berbahaya, hanya me-render ulang widget.
func (h *Handler) turnstileWidget(w http.ResponseWriter, r *http.Request) {
	action := r.URL.Query().Get("action")
	if action != TurnstileActionRSVP && action != TurnstileActionWish && action != TurnstileActionGiftClaim {
		http.Error(w, "action tidak dikenal", http.StatusBadRequest)
		return
	}
	if !h.turnstileEnabled() || h.TurnstileSiteKey == "" {
		// Gerbang nonaktif (dev): tidak ada widget untuk dirender.
		// Snapshot hanya meminta halaman ini bila konfigurasi
		// menyatakan enabled, jadi 404 di sini tidak mengunci form.
		http.NotFound(w, r)
		return
	}
	siteKeyJSON, _ := json.Marshal(h.TurnstileSiteKey)
	actionJSON, _ := json.Marshal(action)
	hdr := w.Header()
	hdr.Set("Content-Type", "text/html; charset=utf-8")
	hdr.Set("Content-Security-Policy", TurnstileWidgetCSP)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Cache-Control", "no-store")
	// X-Frame-Options sengaja tidak dipasang (lihat TurnstileWidgetCSP);
	// middleware httpapi juga mengecualikan jalur ini.
	hdr.Del("X-Frame-Options")
	_, _ = w.Write([]byte(widgetPageHTML(string(siteKeyJSON), string(actionJSON))))
}

// widgetPageHTML merakit halaman widget. siteKeyJSON/actionJSON adalah
// literal JSON (sudah ter-escape, termasuk < > & oleh encoding/json)
// sehingga tidak bisa keluar dari konteks <script>.
func widgetPageHTML(siteKeyJSON, actionJSON string) string {
	return `<!doctype html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Verifikasi keamanan</title>
<style>html,body{margin:0;padding:0;background:transparent}body{font-family:system-ui,sans-serif}#w{display:flex;justify-content:center}</style>
<script>
"use strict";
var ACTION=` + actionJSON + `;
var widgetId=null;
function post(token){
  if(window.parent&&window.parent!==window){
    window.parent.postMessage({type:"saas-turnstile",action:ACTION,token:token||""},"*");
  }
}
window.onTurnstileLoad=function(){
  widgetId=window.turnstile.render("#w",{
    sitekey:` + siteKeyJSON + `,
    action:ACTION,
    callback:function(token){post(token);},
    "expired-callback":function(){post("");if(widgetId!==null)window.turnstile.reset(widgetId);},
    "error-callback":function(){post("");}
  });
};
window.addEventListener("message",function(ev){
  var d=ev.data;
  if(d&&d.type==="saas-turnstile-reset"&&d.action===ACTION&&window.turnstile&&widgetId!==null){
    window.turnstile.reset(widgetId);
  }
});
</script>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit&onload=onTurnstileLoad" async defer></script>
</head>
<body><div id="w"></div></body>
</html>
`
}
