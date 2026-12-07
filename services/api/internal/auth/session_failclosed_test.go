package auth

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

// OBS-02 (Nadia): bila penegakan batas sesi gagal (DB tidak terjangkau),
// penerbitan sesi HARUS gagal — bukan sesi yang diterbitkan diam-diam.
// Test ini memakai pool ke port mati (koneksi langsung ditolak) sehingga
// ketiga percobaan retry gagal cepat; total waktu dibatasi agar tidak lambat.
func TestIssueSessionFailClosedOnDBDown(t *testing.T) {
	ctx := context.Background()
	// Pool malas (tanpa ping): pembuatan berhasil, query pertama gagal.
	pool, err := pgxpool.New(ctx, "postgres://saas_api:dev@127.0.0.1:1/saas_undangan?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatalf("buat pool: %v", err)
	}
	defer pool.Close()

	h := &Handlers{
		Q:      sqlc.New(pool),
		Pool:   pool,
		Cfg:    config.Config{SessionCookieName: "__Host-sid", SessionTTL: time.Hour},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	start := time.Now()
	_, err = h.issueSession(ctx, uuid.New())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("issueSession harus GAGAL saat DB tidak terjangkau (fail-closed OBS-02)")
	}
	if elapsed > 5*time.Second {
		t.Fatalf("retry terlalu lama: %v", elapsed)
	}
	if elapsed < 100*time.Millisecond {
		t.Fatalf("retry singkat diharapkan (>=100ms untuk 3 percobaan), hanya %v", elapsed)
	}
}

func TestIssueSessionRequiresPool(t *testing.T) {
	h := &Handlers{
		Q:   nil, // tidak dipakai — Pool nil harus ditolak sebelum query apa pun
		Cfg: config.Config{SessionCookieName: "__Host-sid", SessionTTL: time.Hour},
	}
	if _, err := h.issueSession(context.Background(), uuid.New()); err == nil {
		t.Fatal("issueSession tanpa Pool harus gagal, bukan panic / sesi palsu")
	}
}
