package invitations

import (
	"errors"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/render"
)

// QA-BEBAS-01 (pengaman): checkSnapshotBudget menegakkan anggaran
// snapshot publish render.MaxSnapshotBytes — di bawah/di tepat batas
// lolos, di atasnya gagal dengan pesan yang jelas.
func TestCheckSnapshotBudget(t *testing.T) {
	if err := checkSnapshotBudget("snapshot HTML", render.MaxSnapshotBytes-1); err != nil {
		t.Errorf("di bawah anggaran harus lolos: %v", err)
	}
	if err := checkSnapshotBudget("snapshot HTML", render.MaxSnapshotBytes); err != nil {
		t.Errorf("tepat di anggaran harus lolos: %v", err)
	}
	err := checkSnapshotBudget("snapshot HTML", render.MaxSnapshotBytes+1)
	if err == nil {
		t.Fatal("di atas anggaran harus gagal")
	}
	for _, want := range []string{"anggaran snapshot", "100 KB", "publish ulang"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("pesan anggaran harus memuat %q, dapat: %v", want, err)
		}
	}
	// Pesan tidak boleh mengandung kata pemicu status lain di
	// errStatus: penolakan anggaran adalah 400 (lihat test di bawah).
	for _, banned := range []string{"kuota", "melebihi", "tidak bisa", "tidak ditemukan", "tidak tersedia"} {
		if strings.Contains(err.Error(), banned) {
			t.Errorf("pesan anggaran mengandung pemicu status lain %q: %v", banned, err)
		}
	}
}

// QA-BEBAS-03: penolakan geometri block bebas harus 400 (bukan 403
// warisan substring "melebihi"), sementara penolakan kuota paket
// tetap 403 dan penolakan anggaran snapshot 400.
func TestErrStatusPemetaanBebasDanAnggaran(t *testing.T) {
	tok, _ := bebasTokens(t)
	h := &handlers{}
	status := func(err error) int {
		t.Helper()
		if err == nil {
			t.Fatal("error nil")
		}
		var se huma.StatusError
		if !errors.As(h.errStatus(err), &se) {
			t.Fatalf("errStatus tidak menghasilkan StatusError: %v", err)
		}
		return se.GetStatus()
	}

	// Geometri x+lebar tembus bidang -> 400.
	geo := validateBebasSections([]SectionInput{bebasSec(
		`{"elements":[{"kind":"teks","x":60,"y":0,"w":50,"text":"a"}]}`)}, tok, "arunika")
	if geo == nil || !strings.Contains(geo.Error(), "melebihi bidang") {
		t.Fatalf("fixture geometri harus menghasilkan error 'melebihi bidang': %v", geo)
	}
	if got := status(geo); got != 400 {
		t.Errorf("geometri bebas: status %d, harap 400", got)
	}

	// Elemen ke-13 (batas per bidang) -> 400 juga (validasi isi,
	// bukan kuota paket).
	maxEl := validateBebasSections([]SectionInput{bebasSec(
		`{"elements":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"pemisah","x":0,"y":0,"w":10},`, 13), ",") + `]}`)}, tok, "arunika")
	if maxEl == nil {
		t.Fatal("fixture elemen ke-13 harus ditolak")
	}
	if got := status(maxEl); got != 400 {
		t.Errorf("elemen ke-13: status %d, harap 400", got)
	}

	// Anggaran snapshot -> 400.
	budget := checkSnapshotBudget("snapshot HTML", render.MaxSnapshotBytes+5000)
	if got := status(budget); got != 400 {
		t.Errorf("anggaran snapshot: status %d, harap 400", got)
	}

	// Kuota paket tetap 403 — termasuk pesan ber-kata "melebihi"
	// yang memang kuota (terpicu kata "kuota"-nya sendiri).
	if got := status(errors.New("video 5 melebihi kuota paket (3)")); got != 403 {
		t.Errorf("kuota video: status %d, harap 403", got)
	}
	if got := status(errors.New("galeri 120 melebihi kuota paket (100)")); got != 403 {
		t.Errorf("kuota galeri: status %d, harap 403", got)
	}
	// Penolakan lama lain tidak berubah kelasnya.
	if got := status(errors.New("slug sudah dipakai")); got != 403 {
		t.Errorf("slug sudah dipakai: status %d, harap 403", got)
	}
	if got := status(errors.New("undangan tidak ditemukan")); got != 404 {
		t.Errorf("tidak ditemukan: status %d, harap 404", got)
	}
}
