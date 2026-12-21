package httpapi

// Snapshot OpenAPI (gerbang pra-launch CI): kontrak API tergenerate huma
// dibekukan sebagai golden file docs/openapi.json di root repo. Test ini
// GAGAL bila spec hasil generate berubah tanpa golden diperbarui — supaya
// perubahan kontrak API selalu terlihat sebagai diff yang disadari di
// review, bukan lolos diam-diam (dashboard menggenerate klien dari
// kontrak yang sama).
//
// Regenerasi setelah perubahan API yang disengaja (satu perintah dari
// root repo app/):
//
//	make openapi
//
// atau langsung:
//
//	cd services/api && UPDATE_OPENAPI_SNAPSHOT=1 go test ./internal/httpapi/ -run TestOpenAPISnapshot -count=1
//
// Handler dirakit TANPA database (pool nil): spec huma murni dari struct
// handler, tidak ada query yang jalan untuk GET /openapi.json. Blast
// disuntikkan sebagai Service kosong agar rute blast ikut terdaftar
// persis seperti proses API production (main.go selalu mengisinya);
// tanpa itu snapshot akan kehilangan operasi blast secara senyap.

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
)

// openapiGoldenPath menunjuk docs/openapi.json di root repo (app/) dari
// direktori paket ini (services/api/internal/httpapi).
func openapiGoldenPath() string {
	return filepath.Join("..", "..", "..", "..", "docs", "openapi.json")
}

// fetchOpenAPISpec merakit handler lengkap (tanpa DB) dan mengambil
// GET /openapi.json — persis kontrak yang dilihat klien.
func fetchOpenAPISpec(t *testing.T) []byte {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		Mode:              "api",
		Env:               "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		RateAuthPerSec:    10000,
		RateAuthBurst:     10000,
		StorageDriver:     "local",
		StorageLocalDir:   t.TempDir(),
		PublicBaseURL:     "https://contoh.invalid",
	}
	handler := New(cfg, nil, Deps{Blast: &blast.Service{}}, logger)
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: status %d, body: %s", rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

// normalizeJSON menormalisasi dokumen JSON agar deterministik:
// kunci objek terurut (encoding/json mengurutkan kunci map), angka
// dipertahankan apa adanya (UseNumber, tanpa reformatting float),
// indentasi 2 spasi, newline di akhir.
func normalizeJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// currentOpenAPISpec mengembalikan spec ternormalisasi + bentuk terparse.
func currentOpenAPISpec(t *testing.T) ([]byte, map[string]any) {
	t.Helper()
	normalized, err := normalizeJSON(fetchOpenAPISpec(t))
	if err != nil {
		t.Fatalf("normalisasi spec OpenAPI: %v", err)
	}
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(normalized))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("parse spec OpenAPI: %v", err)
	}
	return normalized, doc
}

func TestOpenAPISnapshotMatchesGolden(t *testing.T) {
	normalized, _ := currentOpenAPISpec(t)
	goldenPath := openapiGoldenPath()

	if os.Getenv("UPDATE_OPENAPI_SNAPSHOT") == "1" {
		if err := os.WriteFile(goldenPath, normalized, 0o644); err != nil {
			t.Fatalf("tulis golden %s: %v", goldenPath, err)
		}
		t.Logf("golden OpenAPI diperbarui: %s (%d byte)", goldenPath, len(normalized))
		return
	}

	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("baca golden %s: %v — buat dengan `make openapi` dari root repo", goldenPath, err)
	}
	if !bytes.Equal(golden, normalized) {
		t.Fatalf("kontrak OpenAPI berubah dari snapshot docs/openapi.json.\n"+
			"Kalau perubahan API ini disengaja, regenerasi snapshot dengan `make openapi` "+
			"dari root repo lalu commit diff-nya agar terlihat di review.\n"+
			"golden %d byte, spec sekarang %d byte; baris beda pertama: %s",
			len(golden), len(normalized), firstDiffLine(golden, normalized))
	}
}

// firstDiffLine membantu menunjuk drift pertama tanpa membanjiri log
// dengan seluruh spec.
func firstDiffLine(a, b []byte) string {
	al := bytes.Split(a, []byte("\n"))
	bl := bytes.Split(b, []byte("\n"))
	for i := 0; i < len(al) && i < len(bl); i++ {
		if !bytes.Equal(al[i], bl[i]) {
			return "baris " + strconv.Itoa(i+1) + ": golden=" + string(al[i]) + " sekarang=" + string(bl[i])
		}
	}
	return "(satu dokumen adalah awalan dokumen lain)"
}
