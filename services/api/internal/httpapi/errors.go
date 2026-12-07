package httpapi

// Pelucutan nilai sensitif dari respons error validasi huma (QA-01).
//
// Secara bawaan huma menyertakan `errors[].value` — nilai yang dikirim klien
// pada lokasi error — untuk membantu debugging. Untuk field rahasia itu
// berarti password/OTP/token MENTAH terpantul ke klien (dan berpotensi ke log
// proksi / pelaporan error klien). Semua jalur error huma melewati
// huma.NewErrorWithContext, jadi di situlah pelucutan dipasang: satu titik,
// berlaku untuk semua endpoint.
//
// Aturan:
//   - Bila lokasi error menunjuk field sensitif (password, token, code/OTP,
//     secret, dst.) -> value dibuang.
//   - Bila value berupa objek/array (mis. gema seluruh body pada error
//     "unexpected property") dan di dalamnya ADA kunci sensitif di kedalaman
//     berapa pun -> seluruh value dibuang.

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// sensitiveFieldName menilai nama field/kunci: true bila menyangkut rahasia.
func sensitiveFieldName(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "code", "otp", "pin", "apikey", "api_key", "merchantkey", "merchant_key",
		"token_hash", "code_hash", "password_hash":
		return true
	}
	for _, frag := range []string{"password", "passwd", "token", "secret", "otp"} {
		if strings.Contains(n, frag) {
			return true
		}
	}
	return false
}

// locationField mengekstrak nama field terakhir dari lokasi huma
// (mis. "body.new_password" -> "new_password"; "body.items[3].code" -> "code").
func locationField(location string) string {
	loc := location
	if i := strings.LastIndex(loc, "."); i >= 0 {
		loc = loc[i+1:]
	}
	if i := strings.Index(loc, "["); i >= 0 {
		loc = loc[:i]
	}
	return loc
}

// valueContainsSensitive menelusuri value (hasil decode JSON: map/slice/
// skalar) mencari kunci sensitif di kedalaman berapa pun.
func valueContainsSensitive(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if sensitiveFieldName(k) || valueContainsSensitive(val) {
				return true
			}
		}
	case []any:
		for _, val := range t {
			if valueContainsSensitive(val) {
				return true
			}
		}
	}
	return false
}

// SanitizeErrorDetail membuang Value dari satu detail error bila berisiko
// memantulkan rahasia. Diekspor untuk unit test.
func SanitizeErrorDetail(d *huma.ErrorDetail) {
	if d == nil || d.Value == nil {
		return
	}
	if sensitiveFieldName(locationField(d.Location)) || valueContainsSensitive(d.Value) {
		d.Value = nil
	}
}

// installErrorSanitizer membungkus huma.NewErrorWithContext bawaan dengan
// pelucutan di atas. Dipanggil sekali saat server dirakit.
func installErrorSanitizer() {
	orig := huma.NewErrorWithContext
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		for _, e := range errs {
			if d, ok := e.(*huma.ErrorDetail); ok {
				SanitizeErrorDetail(d)
			}
		}
		return orig(ctx, status, msg, errs...)
	}
}
