// Package jobs membungkus River (antrean di PostgreSQL — Redis tidak dipakai).
//
// Aturan payload (Rizky security-review-v2 §1.4): argumen job HANYA berisi ID.
// Tidak ada kode OTP, token, kunci gateway, atau data pribadi utuh di payload —
// tabel job ikut ter-backup dan terlihat di UI administratif River.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/media"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
)

// HealthPingArgs adalah job contoh no-op: membuktikan antrean, scheduler
// periodik, dan worker berjalan ujung ke ujung. Tanpa argumen sama sekali.
type HealthPingArgs struct{}

func (HealthPingArgs) Kind() string { return "health_ping" }

type HealthPingWorker struct {
	river.WorkerDefaults[HealthPingArgs]
	Logger *slog.Logger
}

func (w *HealthPingWorker) Work(ctx context.Context, _ *river.Job[HealthPingArgs]) error {
	w.Logger.InfoContext(ctx, "river: health_ping dieksekusi")
	return nil
}

// ---------- Rekonsiliasi pembayaran ----------

// PaymentReconcileArgs adalah job rekonsiliasi Duitku (PRD-v2 §5.3): menutup
// webhook yang hilang dengan re-query transactionStatus. Tanpa argumen
// (payload job = IDs saja; tidak ada data sensitif).
type PaymentReconcileArgs struct{}

func (PaymentReconcileArgs) Kind() string { return "payment_reconcile" }

type PaymentReconcileWorker struct {
	river.WorkerDefaults[PaymentReconcileArgs]
	Payments *payments.Service
	Logger   *slog.Logger
}

func (w *PaymentReconcileWorker) Work(ctx context.Context, _ *river.Job[PaymentReconcileArgs]) error {
	if w.Payments == nil {
		return nil // Duitku belum dikonfigurasi — lewati diam-diam (bukan error job)
	}
	stats, err := w.Payments.Reconcile(ctx)
	if err != nil {
		return err // River akan retry dengan backoff
	}
	w.Logger.InfoContext(ctx, "river: payment_reconcile selesai",
		slog.Int("dibatalkan_draft", stats.CancelledDrafts),
		slog.Int("kedaluwarsa", stats.Expired),
		slog.Int("terpenuhi", stats.Fulfilled),
		slog.Int("gagal", stats.Failed),
		slog.Int("masih_pending", stats.StillPending),
		slog.Int("dilewati", stats.Skipped))
	return nil
}

// ---------- Sapu media yatim ----------

// MediaSweepArgs adalah job pembersihan reservasi media kedaluwarsa
// (lifecycle ≤24 jam untuk objek tak tervalidasi). Tanpa argumen.
type MediaSweepArgs struct{}

func (MediaSweepArgs) Kind() string { return "media_sweep" }

type MediaSweepWorker struct {
	river.WorkerDefaults[MediaSweepArgs]
	Media  *media.Service
	Logger *slog.Logger
}

func (w *MediaSweepWorker) Work(ctx context.Context, _ *river.Job[MediaSweepArgs]) error {
	if w.Media == nil {
		return nil
	}
	n, err := w.Media.SweepOrphaned(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		w.Logger.InfoContext(ctx, "river: media_sweep selesai", slog.Int("dihapus", n))
	}
	return nil
}

// ---------- WA Blast ----------

// WASendArgs adalah job kirim satu pesan blast (PRD-v2 §5.8). Payload HANYA
// berisi ID recipient — nomor & isi pesan dibaca worker dari DB saat
// eksekusi (Lampiran A: argumen job tidak memuat data pribadi).
type WASendArgs struct {
	MessageID uuid.UUID `json:"message_id"`
}

func (WASendArgs) Kind() string { return "wa_send" }

type WASendWorker struct {
	river.WorkerDefaults[WASendArgs]
	Blast  *blast.Service
	Logger *slog.Logger
}

func (w *WASendWorker) Work(ctx context.Context, job *river.Job[WASendArgs]) error {
	if w.Blast == nil {
		return nil
	}
	return w.Blast.SendMessage(ctx, job.Args.MessageID)
}

// NewInsertClient membuat klien River khusus insert (proses API hanya
// mengantre job, tidak mengeksekusi). Dipakai blast service untuk
// mengantre job kirim setelah commit transaksi pembuatan blast.
// River mewajibkan kind job terdaftar di bundle Workers bahkan untuk
// insert saja — WASendWorker didaftarkan dengan Blast nil (tidak pernah
// dieksekusi di proses ini).
func NewInsertClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	ws := river.NewWorkers()
	river.AddWorker(ws, &WASendWorker{})
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Workers: ws,
	})
	if err != nil {
		return nil, fmt.Errorf("buat river insert client: %w", err)
	}
	return client, nil
}

func workers(logger *slog.Logger, paySvc *payments.Service, mediaSvc *media.Service, blastSvc *blast.Service) *river.Workers {
	ws := river.NewWorkers()
	river.AddWorker(ws, &HealthPingWorker{Logger: logger})
	if paySvc != nil {
		river.AddWorker(ws, &PaymentReconcileWorker{Payments: paySvc, Logger: logger})
	}
	if mediaSvc != nil {
		river.AddWorker(ws, &MediaSweepWorker{Media: mediaSvc, Logger: logger})
	}
	if blastSvc != nil {
		river.AddWorker(ws, &WASendWorker{Blast: blastSvc, Logger: logger})
	}
	return ws
}

// NewWorkerClient membuat klien River mode worker (mengeksekusi job).
// paySvc boleh nil (mis. test yang tidak butuh rekonsiliasi) — job
// payment_reconcile tidak didaftarkan bila nil. mediaSvc boleh nil —
// media_sweep tidak didaftarkan bila nil. blastSvc boleh nil — job
// wa_send tidak didaftarkan bila nil.
func NewWorkerClient(pool *pgxpool.Pool, logger *slog.Logger, paySvc *payments.Service, mediaSvc *media.Service, blastSvc *blast.Service) (*river.Client[pgx.Tx], error) {
	periodic := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(5*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return HealthPingArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
	}
	if paySvc != nil {
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(15*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return PaymentReconcileArgs{}, nil
			},
			// RunOnStart: true — setelah restart worker, webhook yang hilang
			// selama downtime langsung dikejar, bukan menunggu 15 menit.
			&river.PeriodicJobOpts{RunOnStart: true},
		))
	}
	if mediaSvc != nil {
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return MediaSweepArgs{}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		))
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 10},
			// Antrean khusus WA: maks 2 worker kirim bersamaan — pembatas
			// kecepatan kasar di sisi kita; batas resmi provider + circuit
			// breaker biaya ditegakkan service blast (bukan di sini).
			"wa": {MaxWorkers: 2},
		},
		Workers:      workers(logger, paySvc, mediaSvc, blastSvc),
		PeriodicJobs: periodic,
	})
	if err != nil {
		return nil, fmt.Errorf("buat river client: %w", err)
	}
	return client, nil
}

// Migrate menjalankan migrasi skema River (tabel river_*) lalu memberikan
// akses tabel River ke peran runtime. Dipanggil mode `migrate` SETELAH goose.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("river migrator: %w", err)
	}
	if _, err := m.Migrate(ctx, rivermigrate.DirectionUp, &rivermigrate.MigrateOpts{}); err != nil {
		return fmt.Errorf("river migrate: %w", err)
	}
	// Tabel river_* dibuat oleh peran migrasi; peran api/worker butuh akses DML.
	grant := `
DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables
             WHERE schemaname = 'public' AND tablename LIKE 'river\_%'
    LOOP
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO saas_api, saas_worker', t);
    END LOOP;
    FOR t IN SELECT sequencename FROM pg_sequences
             WHERE schemaname = 'public' AND sequencename LIKE 'river\_%'
    LOOP
        EXECUTE format('GRANT USAGE, SELECT ON SEQUENCE %I TO saas_api, saas_worker', t);
    END LOOP;
END
$$;`
	if _, err := pool.Exec(ctx, grant); err != nil {
		return fmt.Errorf("grant tabel river: %w", err)
	}
	return nil
}
