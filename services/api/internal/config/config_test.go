package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

// setBaseEnv mengisi env minimum agar Load deterministik per kasus uji.
func setBaseEnv(t *testing.T, env, cookieName string) {
	t.Helper()
	t.Setenv("APP_ENV", env)
	t.Setenv("SESSION_COOKIE_NAME", cookieName)
	t.Setenv("APP_MODE", "api")
	t.Setenv("DUITKU_MERCHANT_CODE", "")
	t.Setenv("DUITKU_API_KEY", "")
	// Provider deterministik: jangan warisi env mesin yang menjalankan test.
	for _, k := range []string{"WA_PROVIDER", "WA_META_PHONE_NUMBER_ID", "WA_META_ACCESS_TOKEN",
		"WA_META_API_VERSION", "WA_OTP_TEMPLATE", "WA_OTP_LANGUAGE",
		"MAIL_PROVIDER", "SMTP_HOST", "SMTP_FROM", "SMTP_USERNAME", "SMTP_PASSWORD",
		"SMTP_TLS", "MAIL_LINK_BASE_URL", "PUBLIC_BASE_URL",
		"TURNSTILE_SITE_KEY", "TURNSTILE_SECRET_KEY", "TURNSTILE_HOSTNAMES",
		"OTP_DAILY_GLOBAL_CAP"} {
		t.Setenv(k, "")
	}
}

// Development: nama polos diizinkan dan cookie TIDAK Secure (http lokal).
func TestLoadDevPlainCookieNameAllowed(t *testing.T) {
	setBaseEnv(t, "development", "sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("development + nama polos harus diterima: %v", err)
	}
	if c.SessionCookieSecure() {
		t.Fatal("development + nama polos: cookie tidak boleh Secure (browser menolaknya di http:// polos)")
	}
}

// Development dengan nama __Host-: tetap diterima dan tetap Secure
// (prefiks __Host- sendiri mensyaratkan Secure).
func TestLoadDevHostPrefixStaysSecure(t *testing.T) {
	setBaseEnv(t, "development", "__Host-sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("development + __Host-sid harus diterima: %v", err)
	}
	if !c.SessionCookieSecure() {
		t.Fatal("nama __Host- wajib tetap Secure, termasuk di development")
	}
}

// Di luar development, nama polos DITOLAK — staging maupun production.
func TestLoadNonDevPlainCookieNameRejected(t *testing.T) {
	for _, env := range []string{"staging", "production"} {
		setBaseEnv(t, env, "sid")
		if _, err := Load(); err == nil {
			t.Fatalf("%s + nama polos harus DITOLAK", env)
		} else if !strings.Contains(err.Error(), "__Host-") {
			t.Fatalf("%s: error harus menyebut syarat __Host-, dapat: %v", env, err)
		}
	}
}

// Production TANPA WA_LINK_ENC_KEY: DITOLAK (migrasi 00016 — kunci
// enkripsi token tautan tidak boleh diam-diam turun ke konstanta dev).
func TestLoadProductionWALinkKeyRequired(t *testing.T) {
	setBaseEnv(t, "production", "__Host-sid")
	t.Setenv("ADMIN_TOTP_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("OTP_PEPPER", "pepper-uji-production-minimal-32-karakter")
	t.Setenv("WA_PROVIDER", "bsp-nyata")
	t.Setenv("MAIL_PROVIDER", "esp-nyata")
	setTurnstileEnv(t)
	t.Setenv("WA_LINK_ENC_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("production tanpa WA_LINK_ENC_KEY harus DITOLAK")
	} else if !strings.Contains(err.Error(), "WA_LINK_ENC_KEY") {
		t.Fatalf("error harus menyebut WA_LINK_ENC_KEY, dapat: %v", err)
	}
}

// QA-LV-03: WA_LINK_ENC_KEY tidak valid -> error menyebut WA_LINK_ENC_KEY
// itu sendiri, BUKAN ADMIN_TOTP_KEY (parser tidak lagi berbagi pesan
// dengan parser TOTP).
func TestLoadWALinkKeyInvalidNamesItself(t *testing.T) {
	for _, bad := range []string{"bukan-base64!!", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		setBaseEnv(t, "development", "sid")
		t.Setenv("WA_LINK_ENC_KEY", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("WA_LINK_ENC_KEY %q harus DITOLAK", bad)
		} else {
			if !strings.Contains(err.Error(), "WA_LINK_ENC_KEY") {
				t.Fatalf("error harus menyebut WA_LINK_ENC_KEY, dapat: %v", err)
			}
			if strings.Contains(err.Error(), "ADMIN_TOTP_KEY") {
				t.Fatalf("error WA_LINK_ENC_KEY tidak boleh menyebut ADMIN_TOTP_KEY, dapat: %v", err)
			}
		}
	}
	// Jalur WALinkKeyBytes juga bersih.
	c := Config{Env: "development", WALinkEncKey: "bukan-base64!!"}
	if _, err := c.WALinkKeyBytes(); err == nil || !strings.Contains(err.Error(), "WA_LINK_ENC_KEY") || strings.Contains(err.Error(), "ADMIN_TOTP_KEY") {
		t.Fatalf("WALinkKeyBytes harus gagal menyebut WA_LINK_ENC_KEY saja, dapat: %v", err)
	}
}

// Production dengan konfigurasi lengkap + __Host-sid: diterima, cookie Secure.
func TestLoadProductionHostPrefixSecure(t *testing.T) {
	setBaseEnv(t, "production", "__Host-sid")
	t.Setenv("ADMIN_TOTP_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("OTP_PEPPER", "pepper-uji-production-minimal-32-karakter")
	t.Setenv("WA_PROVIDER", "bsp-nyata")
	t.Setenv("MAIL_PROVIDER", "esp-nyata")
	setTurnstileEnv(t)
	// WA_LINK_ENC_KEY wajib di production (migrasi 00016): fixture
	// production lengkap harus menyertakan kunci uji yang sah (base64
	// 32 byte) — validasinya sendiri TIDAK dilonggarkan untuk test ini.
	t.Setenv("WA_LINK_ENC_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	c, err := Load()
	if err != nil {
		t.Fatalf("production valid harus diterima: %v", err)
	}
	if !c.SessionCookieSecure() {
		t.Fatal("cookie sesi production WAJIB Secure")
	}
}

// APP_ENV kotor (mis. komentar sebaris systemd yang ikut jadi nilai)
// harus DITOLAK keras — bukan diam-diam dianggap bukan-production.
func TestLoadUnknownEnvRejected(t *testing.T) {
	for _, env := range []string{"production # catatan", "prod", "Production"} {
		setBaseEnv(t, env, "__Host-sid")
		t.Setenv("ADMIN_TOTP_KEY", "")
		if _, err := Load(); err == nil {
			t.Fatalf("APP_ENV %q harus DITOLAK", env)
		} else if !strings.Contains(err.Error(), "APP_ENV") {
			t.Fatalf("APP_ENV %q: error harus menyebut APP_ENV, dapat: %v", env, err)
		}
	}
}

// WA_PROVIDER=meta setengah terkonfigurasi: DITOLAK di semua env
// (fail-closed, pola SMTP) — bukan diam-diam OTP tidak terkirim.
func TestLoadWAMetaIncompleteRejected(t *testing.T) {
	for name, envs := range map[string]map[string]string{
		"tanpa keduanya": {},
		"tanpa token":    {"WA_META_PHONE_NUMBER_ID": "123456789012345"},
		"tanpa phone id": {"WA_META_ACCESS_TOKEN": "token-uji"},
	} {
		setBaseEnv(t, "development", "sid")
		t.Setenv("ADMIN_TOTP_KEY", "")
		t.Setenv("WA_PROVIDER", "meta")
		for k, v := range envs {
			t.Setenv(k, v)
		}
		if _, err := Load(); err == nil {
			t.Fatalf("%s: WA meta tidak lengkap harus DITOLAK", name)
		} else if !strings.Contains(err.Error(), "WA_META_") {
			t.Fatalf("%s: error harus menyebut WA_META_*, dapat: %v", name, err)
		}
	}
}

// WA_PROVIDER=meta lengkap: diterima, default versi/template/bahasa terisi.
func TestLoadWAMetaCompleteAccepted(t *testing.T) {
	setBaseEnv(t, "development", "sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	t.Setenv("WA_PROVIDER", "meta")
	t.Setenv("WA_META_PHONE_NUMBER_ID", "123456789012345")
	t.Setenv("WA_META_ACCESS_TOKEN", "token-uji")
	c, err := Load()
	if err != nil {
		t.Fatalf("WA meta lengkap harus diterima: %v", err)
	}
	if c.WAMetaAPIVersion != "v26.0" || c.WAOTPTemplate != "undangan_otp" || c.WAOTPLanguage != "id" {
		t.Fatalf("default WA meta salah: %+v", c)
	}
}

// setTurnstileEnv mengisi kunci Turnstile uji yang lolos validasi
// production (bukan kunci dummy Cloudflare) + PUBLIC_BASE_URL sebagai
// sumber hostname yang diharapkan.
func setTurnstileEnv(t *testing.T) {
	t.Helper()
	t.Setenv("TURNSTILE_SITE_KEY", "0x4AAAAAAAujiSiteKeyProduction")
	t.Setenv("TURNSTILE_SECRET_KEY", "0x4AAAAAAAujiSecretKeyProduction")
	t.Setenv("PUBLIC_BASE_URL", "https://app.platform.id")
}

// Production TANPA Turnstile: DITOLAK (backlog B-2 — OTP/register
// tanpa gerbang anti-bot tidak boleh naik ke publik).
func TestLoadProductionTurnstileRequired(t *testing.T) {
	setBaseEnv(t, "production", "__Host-sid")
	t.Setenv("ADMIN_TOTP_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("OTP_PEPPER", "pepper-uji-production-minimal-32-karakter")
	t.Setenv("WA_PROVIDER", "meta")
	t.Setenv("WA_META_PHONE_NUMBER_ID", "123456789012345")
	t.Setenv("WA_META_ACCESS_TOKEN", "token-uji")
	t.Setenv("MAIL_PROVIDER", "smtp")
	t.Setenv("SMTP_HOST", "smtp.contoh.id")
	t.Setenv("SMTP_FROM", "Undangan <noreply@platform.id>")
	t.Setenv("PUBLIC_BASE_URL", "https://app.platform.id")
	t.Setenv("WA_LINK_ENC_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if _, err := Load(); err == nil {
		t.Fatal("production tanpa Turnstile harus DITOLAK")
	} else if !strings.Contains(err.Error(), "TURNSTILE_") {
		t.Fatalf("error harus menyebut TURNSTILE_*, dapat: %v", err)
	}
}

// Turnstile setengah terkonfigurasi: DITOLAK di semua env.
func TestLoadTurnstileHalfConfiguredRejected(t *testing.T) {
	for name, envs := range map[string]map[string]string{
		"hanya site key":   {"TURNSTILE_SITE_KEY": "0x4AAAAAAAuji"},
		"hanya secret key": {"TURNSTILE_SECRET_KEY": "0x4AAAAAAAuji"},
	} {
		setBaseEnv(t, "development", "sid")
		t.Setenv("ADMIN_TOTP_KEY", "")
		for k, v := range envs {
			t.Setenv(k, v)
		}
		if _, err := Load(); err == nil {
			t.Fatalf("%s: harus DITOLAK", name)
		} else if !strings.Contains(err.Error(), "TURNSTILE_") {
			t.Fatalf("%s: error harus menyebut TURNSTILE_*, dapat: %v", name, err)
		}
	}
}

// Development tanpa kunci: diterima, Turnstile nonaktif eksplisit
// (alur lokal owner tidak rusak).
func TestLoadDevTurnstileDisabledAllowed(t *testing.T) {
	setBaseEnv(t, "development", "sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("development tanpa Turnstile harus diterima: %v", err)
	}
	if c.TurnstileEnabled() {
		t.Fatal("tanpa kunci Turnstile harus nonaktif")
	}
}

// Kunci uji Cloudflare (selalu lolos) DITOLAK di production, diterima
// di development (memang untuk uji lokal).
func TestLoadTurnstileDummyKeysRejectedInProduction(t *testing.T) {
	setBaseEnv(t, "production", "__Host-sid")
	t.Setenv("ADMIN_TOTP_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("OTP_PEPPER", "pepper-uji-production-minimal-32-karakter")
	t.Setenv("WA_PROVIDER", "meta")
	t.Setenv("WA_META_PHONE_NUMBER_ID", "123456789012345")
	t.Setenv("WA_META_ACCESS_TOKEN", "token-uji")
	t.Setenv("MAIL_PROVIDER", "smtp")
	t.Setenv("SMTP_HOST", "smtp.contoh.id")
	t.Setenv("SMTP_FROM", "Undangan <noreply@platform.id>")
	t.Setenv("PUBLIC_BASE_URL", "https://app.platform.id")
	t.Setenv("WA_LINK_ENC_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("TURNSTILE_SITE_KEY", "1x00000000000000000000AA")
	t.Setenv("TURNSTILE_SECRET_KEY", "1x0000000000000000000000000000000AA")
	if _, err := Load(); err == nil {
		t.Fatal("kunci uji Turnstile di production harus DITOLAK")
	} else if !strings.Contains(err.Error(), "TURNSTILE_") {
		t.Fatalf("error harus menyebut TURNSTILE_*, dapat: %v", err)
	}
}

// Hostname yang diharapkan: dari TURNSTILE_HOSTNAMES bila diisi,
// selain itu host PUBLIC_BASE_URL + MAIL_LINK_BASE_URL. Turnstile
// aktif tanpa sumber hostname mana pun DITOLAK.
func TestLoadTurnstileHostnames(t *testing.T) {
	setBaseEnv(t, "development", "sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	t.Setenv("TURNSTILE_SITE_KEY", "0x4AAAAAAAuji")
	t.Setenv("TURNSTILE_SECRET_KEY", "0x4AAAAAAAujiSecret")
	if _, err := Load(); err == nil {
		t.Fatal("Turnstile aktif tanpa hostname yang diharapkan harus DITOLAK")
	}
	t.Setenv("PUBLIC_BASE_URL", "https://app.platform.id")
	t.Setenv("MAIL_LINK_BASE_URL", "https://dashboard.platform.id")
	c, err := Load()
	if err != nil {
		t.Fatalf("Turnstile + PUBLIC_BASE_URL harus diterima: %v", err)
	}
	hosts := c.TurnstileExpectedHostnames()
	if len(hosts) != 2 || hosts[0] != "app.platform.id" || hosts[1] != "dashboard.platform.id" {
		t.Fatalf("hostname turunan salah: %v", hosts)
	}
	t.Setenv("TURNSTILE_HOSTNAMES", "app.platform.id, www.platform.id")
	c, err = Load()
	if err != nil {
		t.Fatalf("TURNSTILE_HOSTNAMES eksplisit harus diterima: %v", err)
	}
	hosts = c.TurnstileExpectedHostnames()
	if len(hosts) != 2 || hosts[1] != "www.platform.id" {
		t.Fatalf("hostname eksplisit salah: %v", hosts)
	}
}

// Origin platform untuk iframe widget RSVP/ucapan (penutup B-2): Turnstile
// aktif tanpa PUBLIC_BASE_URL valid DITOLAK (halaman widget tidak punya
// asal), dan TURNSTILE_HOSTNAMES eksplisit yang tidak memuat host
// platform DITOLAK (token publik dirender di host platform dan pasti
// ditolak siteverify — form tamu terkunci senyap).
func TestLoadTurnstilePlatformOriginRequired(t *testing.T) {
	setBaseEnv(t, "development", "sid")
	t.Setenv("ADMIN_TOTP_KEY", "")
	t.Setenv("TURNSTILE_SITE_KEY", "0x4AAAAAAAuji")
	t.Setenv("TURNSTILE_SECRET_KEY", "0x4AAAAAAAujiSecret")
	// Hanya MAIL_LINK_BASE_URL: hostname ada, tapi origin platform
	// (PUBLIC_BASE_URL) kosong -> ditolak.
	t.Setenv("MAIL_LINK_BASE_URL", "https://dashboard.platform.id")
	if _, err := Load(); err == nil {
		t.Fatal("Turnstile aktif tanpa PUBLIC_BASE_URL harus DITOLAK")
	} else if !strings.Contains(err.Error(), "PUBLIC_BASE_URL") {
		t.Fatalf("error harus menyebut PUBLIC_BASE_URL, dapat: %v", err)
	}
	// PUBLIC_BASE_URL ada tapi allowlist eksplisit tidak memuat host-nya.
	t.Setenv("PUBLIC_BASE_URL", "https://app.platform.id")
	t.Setenv("TURNSTILE_HOSTNAMES", "dashboard.platform.id")
	if _, err := Load(); err == nil {
		t.Fatal("host platform di luar TURNSTILE_HOSTNAMES harus DITOLAK")
	} else if !strings.Contains(err.Error(), "TURNSTILE_HOSTNAMES") {
		t.Fatalf("error harus menyebut TURNSTILE_HOSTNAMES, dapat: %v", err)
	}
	// Allowlist memuat host platform: diterima, origin terderivasi bersih.
	t.Setenv("TURNSTILE_HOSTNAMES", "app.platform.id, dashboard.platform.id")
	c, err := Load()
	if err != nil {
		t.Fatalf("konfigurasi lengkap harus diterima: %v", err)
	}
	if got := c.PlatformOrigin(); got != "https://app.platform.id" {
		t.Fatalf("PlatformOrigin = %q, mau https://app.platform.id", got)
	}
}

// PlatformOrigin: hanya scheme+host dari PUBLIC_BASE_URL; nilai rusak
// menghasilkan kosong (Load menolaknya bila Turnstile aktif).
func TestPlatformOrigin(t *testing.T) {
	cases := map[string]string{
		"https://app.platform.id":        "https://app.platform.id",
		"https://app.platform.id/":       "https://app.platform.id",
		"https://app.platform.id:8443/x": "https://app.platform.id:8443",
		"http://localhost:8080":          "http://localhost:8080",
		"":                               "",
		"app.platform.id":                "",
		"ftp://app.platform.id":          "",
	}
	for in, want := range cases {
		if got := (Config{PublicBaseURL: in}).PlatformOrigin(); got != want {
			t.Errorf("PlatformOrigin(%q) = %q, mau %q", in, got, want)
		}
	}
}
