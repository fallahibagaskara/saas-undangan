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
		"SMTP_TLS", "MAIL_LINK_BASE_URL", "PUBLIC_BASE_URL"} {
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
