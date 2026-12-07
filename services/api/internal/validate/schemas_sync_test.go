package validate

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSchemasInSync menjaga kontrak: salinan ter-embed di internal/schemas
// HARUS identik byte-per-byte dengan sumber kebenaran di packages/schemas.
// Bila test ini gagal, jalankan: cp app/packages/schemas/*.json
// services/api/internal/schemas/  (dari root repo app/).
func TestSchemasInSync(t *testing.T) {
	entries, err := schemaFS.ReadDir("schemas")
	if err != nil {
		t.Fatalf("baca embed schemas: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("tidak ada skema ter-embed")
	}
	for _, e := range entries {
		embedded, err := schemaFS.ReadFile("schemas/" + e.Name())
		if err != nil {
			t.Fatalf("baca %s: %v", e.Name(), err)
		}
		source, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "schemas", e.Name()))
		if err != nil {
			t.Fatalf("baca sumber %s: %v", e.Name(), err)
		}
		if string(embedded) != string(source) {
			t.Errorf("skema %s DRIFT: salinan embed != packages/schemas — salin ulang dari sumber kebenaran", e.Name())
		}
	}
}
