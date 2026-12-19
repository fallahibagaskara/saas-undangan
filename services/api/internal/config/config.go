// Package config memuat konfigurasi dari environment variable.
// Tidak ada secret asli di repo — lihat .env.example. Kredensial tiga peran DB
// dipisah per mode proses (syarat Rizky security-review-v2 §1.3).
package config

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/totp"
)

type Config struct {
	Mode     string // api | worker | migrate
	Env      string // development | staging | production
	HTTPAddr string

	// DSN per peran DB. Kosong = fallback ke DATABASE_URL.
	DatabaseURL        string
	APIDatabaseURL     string
	WorkerDatabaseURL  string
	MigrateDatabaseURL string

	SessionCookieName string        // default __Host-sid (prefiks __Host- wajib di luar development, Rizky v2 §2.1)
	SessionTTL        time.Duration // default 30 hari (sesi customer)
	AdminSessionTTL   time.Duration // default 8 jam (sesi admin/support — backlog B-1)
	AdminTOTPKey      string        // base64 32 byte untuk enkripsi secret TOTP (env ADMIN_TOTP_KEY)
	// AdminTOTPKeyEphemeral: true bila kunci dibuat acak saat startup karena
	// env tidak diisi (hanya dev/staging — production menolak start tanpa kunci).
	AdminTOTPKeyEphemeral bool
	OTPPepper             string // kunci HMAC hash kode OTP; WAJIB di production
	WAProvider            string // stub | meta (WhatsApp Cloud API resmi Meta)
	WAMetaPhoneNumberID   string // WA_META_PHONE_NUMBER_ID (digit)
	WAMetaAccessToken     string // WA_META_ACCESS_TOKEN — rahasia
	WAMetaAPIVersion      string // WA_META_API_VERSION (default v26.0)
	WAOTPTemplate         string // WA_OTP_TEMPLATE (default undangan_otp)
	WAOTPLanguage         string // WA_OTP_LANGUAGE (default id)
	// Circuit breaker biaya WA Blast (PRD-v2 §5.8): batas kirim harian.
	// TenantCap 0 = jumlah kuota paket semua undangan owner; GlobalCap
	// 0 = 5000 (default di service blast).
	WABlastDailyTenantCap int64 // WA_BLAST_DAILY_TENANT_CAP
	WABlastDailyGlobalCap int64 // WA_BLAST_DAILY_GLOBAL_CAP
	// WALinkEncKey: base64 32 byte, kunci AES-256-GCM untuk token tautan
	// personal WA Blast yang disimpan terenkripsi di wa_blast_recipients
	// (migrasi 00016). WAJIB di production; di env lain yang kosong
	// diturunkan dari konstanta dev (agar proses API & worker lokal
	// memakai kunci yang sama — pola dev fallback OTP_PEPPER).
	WALinkEncKey string // WA_LINK_ENC_KEY
	MailProvider string // stub | smtp (SMTP generik, internal/mail)
	SMTPHost     string // SMTP_HOST
	SMTPPort     int    // SMTP_PORT (default 587; 465 untuk SMTP_TLS=tls)
	SMTPUsername string // SMTP_USERNAME (kosong = tanpa AUTH)
	SMTPPassword string // SMTP_PASSWORD — rahasia
	SMTPFrom     string // SMTP_FROM, mis. "Undangan <noreply@platform.id>"
	SMTPTLS      string // SMTP_TLS: starttls (default) | tls | none (dev saja)
	MailLinkBase string // MAIL_LINK_BASE_URL: origin dashboard untuk tautan email; kosong = PUBLIC_BASE_URL
	// Turnstile (backlog B-2): gerbang anti-bot sebelum OTP request &
	// register, dan pada POST RSVP/ucapan publik (action public_rsvp /
	// public_wish; widget dirender di iframe origin platform —
	// internal/public — agar hostname tamu/custom domain tidak perlu
	// dienumerasi). Keduanya WAJIB di production (server menolak start
	// bila kosong/setengah); di development/test boleh keduanya kosong
	// = Turnstile nonaktif eksplisit (peringatan log saat startup)
	// agar alur lokal tidak rusak. Site key bersifat publik (dipakai
	// widget dashboard lewat VITE_TURNSTILE_SITE_KEY saat build dan
	// halaman widget publik yang disajikan server); secret hanya
	// untuk verifikasi server-side.
	TurnstileSiteKey   string   // TURNSTILE_SITE_KEY (publik)
	TurnstileSecretKey string   // TURNSTILE_SECRET_KEY — rahasia
	TurnstileHostnames []string // TURNSTILE_HOSTNAMES (pisah koma); kosong = turunkan dari PUBLIC_BASE_URL/MAIL_LINK_BASE_URL
	// OTPDailyGlobalCap adalah circuit breaker biaya OTP global
	// (backlog B-2): maks kode OTP diterbitkan per 24 jam untuk semua
	// nomor. 0 = default di layanan OTP (1000).
	OTPDailyGlobalCap int64  // OTP_DAILY_GLOBAL_CAP
	LogLevel          string // debug | info | warn | error

	// Duitku (sprint pembayaran). Kredensial HANYA via env; tidak ada nilai
	// default berisi rahasia. Kosong = pembayaran nonaktif (fail-closed 503).
	DuitkuMerchantCode string // DUITKU_MERCHANT_CODE
	DuitkuAPIKey       string // DUITKU_API_KEY (merchantKey) — rahasia
	DuitkuBaseURL      string // DUITKU_BASE_URL, default sandbox api-sandbox.duitku.com
	DuitkuCallbackURL  string // DUITKU_CALLBACK_URL — URL publik callback kita
	DuitkuReturnURL    string // DUITKU_RETURN_URL — kembali ke dashboard (UX)

	// Rate limit per IP di middleware. Default = desain fondasi (auth:
	// 1 req / 6 dtk, burst 5). Env override ada untuk kebutuhan uji alur.
	RateAuthPerSec float64
	RateAuthBurst  int

	// Media & storage (sprint Invitations). R2 hanya lewat env; kosong =
	// driver local (dev). Kredensial ASLI tidak pernah ditulis di repo.
	StorageDriver     string // local | r2 (default local)
	StorageLocalDir   string // root local storage (default ./data/storage)
	R2AccountID       string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string
	R2PublicBase      string // URL publik aset R2 (custom domain) bila ada

	// Cloudflare purge + URL publik undangan (sprint Invitations).
	// Kosong = purge no-op dengan log (dev); production wajib diisi.
	CFAPIToken    string
	CFZoneID      string
	PublicBaseURL string // mis. https://nama.platform.id (tanpa trailing slash)
}

func Load() (Config, error) {
	c := Config{
		Mode:                  envOr("APP_MODE", "api"),
		Env:                   envOr("APP_ENV", "development"),
		HTTPAddr:              envOr("HTTP_ADDR", ":8080"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		APIDatabaseURL:        os.Getenv("DATABASE_URL_API"),
		WorkerDatabaseURL:     os.Getenv("DATABASE_URL_WORKER"),
		MigrateDatabaseURL:    os.Getenv("DATABASE_URL_MIGRATE"),
		SessionCookieName:     envOr("SESSION_COOKIE_NAME", "__Host-sid"),
		SessionTTL:            30 * 24 * time.Hour,
		AdminSessionTTL:       envDurationOr("ADMIN_SESSION_TTL", 8*time.Hour),
		AdminTOTPKey:          os.Getenv("ADMIN_TOTP_KEY"),
		OTPPepper:             os.Getenv("OTP_PEPPER"),
		WAProvider:            envOr("WA_PROVIDER", "stub"),
		WAMetaPhoneNumberID:   os.Getenv("WA_META_PHONE_NUMBER_ID"),
		WAMetaAccessToken:     os.Getenv("WA_META_ACCESS_TOKEN"),
		WAMetaAPIVersion:      envOr("WA_META_API_VERSION", "v26.0"),
		WAOTPTemplate:         envOr("WA_OTP_TEMPLATE", "undangan_otp"),
		WAOTPLanguage:         envOr("WA_OTP_LANGUAGE", "id"),
		WABlastDailyTenantCap: int64(envIntOr("WA_BLAST_DAILY_TENANT_CAP", 0)),
		WABlastDailyGlobalCap: int64(envIntOr("WA_BLAST_DAILY_GLOBAL_CAP", 0)),
		WALinkEncKey:          os.Getenv("WA_LINK_ENC_KEY"),
		MailProvider:          envOr("MAIL_PROVIDER", "stub"),
		SMTPHost:              os.Getenv("SMTP_HOST"),
		SMTPPort:              envIntOr("SMTP_PORT", 587),
		SMTPUsername:          os.Getenv("SMTP_USERNAME"),
		SMTPPassword:          os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:              os.Getenv("SMTP_FROM"),
		SMTPTLS:               envOr("SMTP_TLS", "starttls"),
		MailLinkBase:          strings.TrimSuffix(os.Getenv("MAIL_LINK_BASE_URL"), "/"),
		TurnstileSiteKey:      os.Getenv("TURNSTILE_SITE_KEY"),
		TurnstileSecretKey:    os.Getenv("TURNSTILE_SECRET_KEY"),
		TurnstileHostnames:    parseHostnameList(os.Getenv("TURNSTILE_HOSTNAMES")),
		OTPDailyGlobalCap:     int64(envIntOr("OTP_DAILY_GLOBAL_CAP", 0)),
		LogLevel:              envOr("LOG_LEVEL", "info"),
		RateAuthPerSec:        envFloatOr("RATE_LIMIT_AUTH_PER_SEC", 1.0/6),
		RateAuthBurst:         envIntOr("RATE_LIMIT_AUTH_BURST", 5),
		DuitkuMerchantCode:    os.Getenv("DUITKU_MERCHANT_CODE"),
		DuitkuAPIKey:          os.Getenv("DUITKU_API_KEY"),
		DuitkuBaseURL:         envOr("DUITKU_BASE_URL", "https://api-sandbox.duitku.com"),
		DuitkuCallbackURL:     os.Getenv("DUITKU_CALLBACK_URL"),
		DuitkuReturnURL:       os.Getenv("DUITKU_RETURN_URL"),
		StorageDriver:         envOr("STORAGE_DRIVER", "local"),
		StorageLocalDir:       os.Getenv("STORAGE_LOCAL_DIR"),
		R2AccountID:           os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:         os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretAccessKey:     os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2Bucket:              os.Getenv("R2_BUCKET"),
		R2PublicBase:          os.Getenv("R2_PUBLIC_BASE"),
		CFAPIToken:            os.Getenv("CF_API_TOKEN"),
		CFZoneID:              os.Getenv("CF_ZONE_ID"),
		PublicBaseURL:         strings.TrimSuffix(os.Getenv("PUBLIC_BASE_URL"), "/"),
	}
	if c.DuitkuMerchantCode != "" && c.DuitkuAPIKey == "" {
		return c, fmt.Errorf("DUITKU_MERCHANT_CODE diisi tapi DUITKU_API_KEY kosong")
	}
	if c.DuitkuMerchantCode == "" && c.DuitkuAPIKey != "" {
		return c, fmt.Errorf("DUITKU_API_KEY diisi tapi DUITKU_MERCHANT_CODE kosong")
	}
	switch c.Mode {
	case "api", "worker", "migrate":
	default:
		return c, fmt.Errorf("APP_MODE tidak dikenal: %q (api|worker|migrate)", c.Mode)
	}
	// APP_ENV wajib persis salah satu dari tiga nilai ini. Tanpa validasi,
	// nilai kotor (mis. "production # catatan" dari komentar sebaris di
	// file env systemd, yang tidak mengenal komentar sebaris) tidak sama
	// dengan "production" sehingga SELURUH cek production di bawah
	// terlewati diam-diam — fail-open. Tolak keras di sini.
	switch c.Env {
	case "development", "staging", "production":
	default:
		return c, fmt.Errorf("APP_ENV tidak dikenal: %q (development|staging|production) — periksa komentar sebaris di file env", c.Env)
	}
	// Prefiks __Host- wajib di SEMUA env kecuali development. Pengecualian
	// dev: di http:// polos (lokal), browser — Safari terutama — menolak
	// cookie Secure, dan prefiks __Host- sendiri mensyaratkan Secure, jadi
	// cookie sesi tidak akan pernah tersimpan dan login memantul terus.
	// Nama polos (mis. sid) + Secure=false hanya mungkin di development;
	// staging/production tetap menolak start (lihat SessionCookieSecure).
	if c.Env != "development" && !strings.HasPrefix(c.SessionCookieName, "__Host-") {
		return c, fmt.Errorf("SESSION_COOKIE_NAME wajib berprefiks __Host- di luar development (anti cookie-tossing, Rizky v2 §2.1)")
	}
	// Kunci enkripsi secret TOTP (backlog B-1): wajib di production; di
	// dev/staging yang tidak diisi dibuatkan ephemeral acak saat startup
	// (secret TOTP yang dienkripsi kunci ephemeral tidak dapat diverifikasi
	// setelah restart — itu disengaja: dev tidak boleh mengandalkan 2FA
	// yang dibuat tanpa kunci tetap).
	if c.AdminTOTPKey == "" {
		if c.Env == "production" {
			return c, fmt.Errorf("ADMIN_TOTP_KEY wajib diisi di production (base64 32 byte; buat dengan: openssl rand -base64 32)")
		}
		key, err := totp.RandomKey()
		if err != nil {
			return c, fmt.Errorf("buat kunci TOTP ephemeral: %w", err)
		}
		c.AdminTOTPKey = key
		c.AdminTOTPKeyEphemeral = true
	} else if _, err := totp.ParseKey(c.AdminTOTPKey); err != nil {
		return c, fmt.Errorf("ADMIN_TOTP_KEY tidak valid: %w", err)
	}
	if c.Env == "production" {
		if len(c.OTPPepper) < 32 {
			return c, fmt.Errorf("OTP_PEPPER wajib >= 32 karakter di production")
		}
		if c.WAProvider == "stub" {
			return c, fmt.Errorf("WA_PROVIDER=stub dilarang di production (OTP tidak akan terkirim)")
		}
		if c.MailProvider == "stub" {
			return c, fmt.Errorf("MAIL_PROVIDER=stub dilarang di production (email verifikasi/reset tidak akan terkirim)")
		}
	} else if c.OTPPepper == "" {
		c.OTPPepper = "dev-only-pepper-jangan-dipakai-di-production"
	}
	// Kunci enkripsi token tautan WA Blast (migrasi 00016): pola yang sama
	// — production wajib eksplisit (token tautan yang terenkripsi kunci
	// turunan-konstanta bisa didekripsi siapa pun yang membaca repo ini);
	// env lain divalidasi formatnya bila diisi (WALinkKeyBytes yang
	// menurunkan kunci final).
	if c.WALinkEncKey == "" {
		if c.Env == "production" {
			return c, fmt.Errorf("WA_LINK_ENC_KEY wajib diisi di production (base64 32 byte; buat dengan: openssl rand -base64 32)")
		}
	} else if _, err := parseEncodedKey32("WA_LINK_ENC_KEY", c.WALinkEncKey); err != nil {
		return c, err
	}
	// WA_PROVIDER=meta wajib lengkap di semua env (fail-closed): provider
	// setengah terkonfigurasi = OTP/blast gagal senyap. Format persisnya
	// divalidasi wa.MetaProvider.Validate saat provider dirakit di main;
	// di sini kelengkapan dasarnya agar config.Load sendiri menolak.
	if c.WAProvider == "meta" {
		if c.WAMetaPhoneNumberID == "" || c.WAMetaAccessToken == "" {
			return c, fmt.Errorf("WA_PROVIDER=meta wajib WA_META_PHONE_NUMBER_ID dan WA_META_ACCESS_TOKEN")
		}
	}
	// MAIL_PROVIDER=smtp wajib lengkap di semua env (fail-closed): SMTP
	// setengah terkonfigurasi = email verifikasi/reset gagal senyap.
	if c.MailProvider == "smtp" {
		if c.SMTPHost == "" || c.SMTPFrom == "" {
			return c, fmt.Errorf("MAIL_PROVIDER=smtp wajib SMTP_HOST dan SMTP_FROM")
		}
		if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
			return c, fmt.Errorf("SMTP_USERNAME dan SMTP_PASSWORD wajib diisi berpasangan (atau keduanya kosong untuk relay allowlist IP)")
		}
		switch c.SMTPTLS {
		case "starttls", "tls":
		case "none":
			if c.Env == "production" {
				return c, fmt.Errorf("SMTP_TLS=none dilarang di production (kredensial & token email lewat koneksi polos)")
			}
		default:
			return c, fmt.Errorf("SMTP_TLS tidak dikenal: %q (starttls|tls|none)", c.SMTPTLS)
		}
		if c.MailLinkBase == "" && c.PublicBaseURL == "" {
			return c, fmt.Errorf("MAIL_PROVIDER=smtp wajib MAIL_LINK_BASE_URL atau PUBLIC_BASE_URL (tautan verifikasi/reset)")
		}
	}
	// Turnstile (backlog B-2) fail-closed, pola WA/SMTP:
	//   - setengah terkonfigurasi (satu kunci ada, pasangannya kosong)
	//     DITOLAK di semua env — widget tanpa verifikasi server adalah
	//     dekorasi, verifikasi tanpa widget mengunci semua pengguna;
	//   - production WAJIB keduanya (OTP/register tanpa gerbang anti-bot
	//     tidak boleh naik ke publik);
	//   - kunci uji/placeholder Cloudflare DITOLAK di production:
	//     secret uji (1x000.../2x000.../3x000...) membuat siteverify
	//     SELALU menjawab success — gerbang yang selalu terbuka;
	//   - Turnstile aktif wajib punya hostname yang diharapkan, agar
	//     pemeriksaan hostname siteverify tidak pernah kosong
	//     (kosong = semua token ditolak di verifier);
	//   - Turnstile aktif wajib PUBLIC_BASE_URL yang valid dan host-nya
	//     termasuk hostname yang diharapkan: halaman widget RSVP/ucapan
	//     disajikan dari origin platform itu (iframe), jadi hostname
	//     pada respons siteverify untuk token publik SELALU host
	//     platform — bila host itu tidak ada di allowlist, semua token
	//     publik pasti ditolak dan form tamu terkunci senyap. Di
	//     production origin platform wajib https (widget Turnstile
	//     tidak jalan di http polos selain localhost dev).
	if (c.TurnstileSiteKey == "") != (c.TurnstileSecretKey == "") {
		return c, fmt.Errorf("TURNSTILE_SITE_KEY dan TURNSTILE_SECRET_KEY wajib diisi berpasangan (atau keduanya kosong di development untuk menonaktifkan Turnstile)")
	}
	if c.Env == "production" && c.TurnstileSiteKey == "" {
		return c, fmt.Errorf("TURNSTILE_SITE_KEY dan TURNSTILE_SECRET_KEY wajib diisi di production (gerbang anti-bot OTP/register/RSVP/ucapan publik, backlog B-2)")
	}
	if c.TurnstileEnabled() {
		if c.Env == "production" {
			for _, kv := range []struct{ name, value string }{
				{"TURNSTILE_SITE_KEY", c.TurnstileSiteKey},
				{"TURNSTILE_SECRET_KEY", c.TurnstileSecretKey},
			} {
				if isPlaceholderKey(kv.value) {
					return c, fmt.Errorf("%s berisi kunci uji/placeholder — production wajib kunci Turnstile asli dari dashboard Cloudflare", kv.name)
				}
			}
		}
		if len(c.TurnstileExpectedHostnames()) == 0 {
			return c, fmt.Errorf("Turnstile aktif tapi hostname yang diharapkan kosong: isi TURNSTILE_HOSTNAMES atau PUBLIC_BASE_URL/MAIL_LINK_BASE_URL yang valid")
		}
		origin := c.PlatformOrigin()
		if origin == "" {
			return c, fmt.Errorf("Turnstile aktif tapi PUBLIC_BASE_URL kosong/tidak valid: origin platform wajib ada untuk halaman widget RSVP/ucapan publik (mis. https://app.<domain>)")
		}
		if c.Env == "production" && !strings.HasPrefix(origin, "https://") {
			return c, fmt.Errorf("PUBLIC_BASE_URL wajib https di production bila Turnstile aktif (halaman widget RSVP/ucapan publik disajikan dari origin itu)")
		}
		platformHost := ""
		if u, err := url.Parse(origin); err == nil {
			platformHost = strings.ToLower(u.Hostname())
		}
		hostAllowed := false
		for _, h := range c.TurnstileExpectedHostnames() {
			if h == platformHost {
				hostAllowed = true
				break
			}
		}
		if !hostAllowed {
			return c, fmt.Errorf("hostname PUBLIC_BASE_URL (%s) tidak ada di TURNSTILE_HOSTNAMES: token widget RSVP/ucapan publik dirender di host platform dan pasti ditolak siteverify — tambahkan host itu ke TURNSTILE_HOSTNAMES dan ke widget Cloudflare", platformHost)
		}
	}
	return c, nil
}

// TurnstileEnabled melaporkan apakah gerbang Turnstile aktif (kedua
// kunci terisi; Load menolak keadaan setengah).
func (c Config) TurnstileEnabled() bool {
	return c.TurnstileSiteKey != "" && c.TurnstileSecretKey != ""
}

// PlatformOrigin mengembalikan origin platform (scheme://host[:port],
// tanpa path) turunan PUBLIC_BASE_URL — tempat halaman widget
// Turnstile RSVP/ucapan publik disajikan sebagai iframe. Kosong bila
// PUBLIC_BASE_URL kosong/bukan URL http(s) berhost; Load menolak
// start bila Turnstile aktif dan origin ini kosong, jadi pemanggil di
// jalur publik boleh menganggapnya ada saat gerbang aktif.
func (c Config) PlatformOrigin() string {
	raw := strings.TrimSpace(c.PublicBaseURL)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// TurnstileExpectedHostnames mengembalikan hostname yang diterima
// pada respons siteverify. Sumbernya KONFIGURASI server saja — tidak
// pernah header/klaim client: TURNSTILE_HOSTNAMES eksplisit bila
// diisi, selain itu host dari PUBLIC_BASE_URL dan MAIL_LINK_BASE_URL
// (origin dashboard tempat widget dirender).
func (c Config) TurnstileExpectedHostnames() []string {
	if len(c.TurnstileHostnames) > 0 {
		return c.TurnstileHostnames
	}
	seen := map[string]bool{}
	var out []string
	for _, raw := range []string{c.PublicBaseURL, c.MailLinkBase} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if !seen[host] {
			seen[host] = true
			out = append(out, host)
		}
	}
	return out
}

// parseHostnameList memecah TURNSTILE_HOSTNAMES (pisah koma) menjadi
// daftar hostname bersih (huruf kecil, tanpa skema/port/spasi).
func parseHostnameList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		host := strings.ToLower(strings.TrimSpace(part))
		host = strings.TrimPrefix(host, "https://")
		host = strings.TrimPrefix(host, "http://")
		if i := strings.IndexAny(host, "/:"); i >= 0 {
			host = host[:i]
		}
		if host != "" {
			out = append(out, host)
		}
	}
	return out
}

// dummyTurnstileKeyRe mencocokkan kunci uji resmi Cloudflare
// (1x00000000000000000000AA, 2x000..., 3x000...): site key uji selalu
// lolos dan secret uji selalu menjawab success di siteverify.
var dummyTurnstileKeyRe = regexp.MustCompile(`^[123]x0{10,}`)

// isPlaceholderKey menilai kunci Turnstile sebagai uji/placeholder
// yang tidak boleh dipakai production.
func isPlaceholderKey(v string) bool {
	if dummyTurnstileKeyRe.MatchString(v) {
		return true
	}
	lower := strings.ToLower(v)
	for _, frag := range []string{"<", ">", "ganti", "contoh", "placeholder", "xxxx"} {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

// SessionCookieSecure menentukan atribut Secure pada cookie sesi.
// Selalu true di luar development. Di development: true bila nama
// berprefiks __Host- (prefiks itu sendiri mewajibkan Secure menurut
// spesifikasi cookie prefix), false bila nama polos — supaya cookie mau
// tersimpan di http:// lokal (Safari menolak cookie Secure di http polos).
func (c Config) SessionCookieSecure() bool {
	if c.Env != "development" {
		return true
	}
	return strings.HasPrefix(c.SessionCookieName, "__Host-")
}

// AdminTOTPKeyBytes mengembalikan kunci enkripsi TOTP yang sudah divalidasi
// di Load (fail-closed bila tidak ada — tidak pernah mengembalikan nil).
func (c Config) AdminTOTPKeyBytes() ([]byte, error) {
	return totp.ParseKey(c.AdminTOTPKey)
}

// devWALinkKeySeed adalah konstanta penurun kunci enkripsi token tautan
// WA Blast KHUSUS env non-production (lihat WALinkKeyBytes). Nilainya
// sengaja terbaca jelas sebagai bukan-rahasia: siapa pun yang bisa
// membaca string ini bisa mendekripsi token tautan dev — karena itu
// production menolak start tanpa WA_LINK_ENC_KEY eksplisit.
const devWALinkKeySeed = "dev-only-wa-link-enc-key-jangan-dipakai-di-production"

// WALinkKeyBytes mengembalikan kunci AES-256 (32 byte) untuk token tautan
// personal WA Blast. Bila env diisi, formatnya sudah divalidasi di Load.
// Bila kosong (hanya mungkin di luar production — Load menolak), kunci
// diturunkan deterministik dari konstanta dev agar proses API (mengenkripsi
// saat blast dibuat) dan worker (mendekripsi saat kirim) yang berjalan
// sebagai proses terpisah tetap memakai kunci yang sama.
// parseEncodedKey32 memvalidasi kunci base64 tepat 32 byte milik env
// bernama name. Pesan kesalahannya menyebut name itu sendiri — JANGAN
// memakai totp.ParseKey untuk env selain ADMIN_TOTP_KEY: pesan internal
// parser itu menyebut ADMIN_TOTP_KEY dan akan membingungkan operator
// (QA-LV-03).
func parseEncodedKey32(name, b64 string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("%s bukan base64 yang valid", name)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s harus 32 byte, dapat %d byte", name, len(key))
	}
	return key, nil
}

func (c Config) WALinkKeyBytes() ([]byte, error) {
	if c.WALinkEncKey != "" {
		return parseEncodedKey32("WA_LINK_ENC_KEY", c.WALinkEncKey)
	}
	if c.Env == "production" {
		return nil, fmt.Errorf("WA_LINK_ENC_KEY wajib diisi di production")
	}
	sum := sha256.Sum256([]byte(devWALinkKeySeed))
	return sum[:], nil
}

// SystemDSN mengembalikan DSN peran saas_worker untuk jalur sistem di proses
// api (callback Duitku sinkron). Kosong = jalur sistem nonaktif (callback
// membalas 503; JANGAN fallback ke DSN api — peran api tidak boleh menulis
// order lintas tenant tanpa konteks RLS).
func (c Config) SystemDSN() string {
	return c.WorkerDatabaseURL
}

// DuitkuConfigured melaporkan apakah kredensial Duitku lengkap.
func (c Config) DuitkuConfigured() bool {
	return c.DuitkuMerchantCode != "" && c.DuitkuAPIKey != ""
}

// DSN mengembalikan DSN sesuai peran proses ini.
func (c Config) DSN() string {
	switch c.Mode {
	case "worker":
		if c.WorkerDatabaseURL != "" {
			return c.WorkerDatabaseURL
		}
	case "migrate":
		if c.MigrateDatabaseURL != "" {
			return c.MigrateDatabaseURL
		}
	default:
		if c.APIDatabaseURL != "" {
			return c.APIDatabaseURL
		}
	}
	return c.DatabaseURL
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDurationOr(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return def
}

func envFloatOr(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		var f float64
		if _, err := fmt.Sscanf(v, "%g", &f); err == nil && f > 0 {
			return f
		}
	}
	return def
}

func envIntOr(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n > 0 {
			return n
		}
	}
	return def
}
