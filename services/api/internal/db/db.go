// Package db membungkus pgxpool dan pola transaksi tenant tunggal.
//
// Pola transaksi tenant (syarat Rizky v2 §1.2): SEMUA akses ke tabel ber-RLS
// wajib lewat WithTenantTx, yang memasang SET LOCAL app.user_id di dalam
// transaksi yang sama. Satu endpoint yang lupa konteks = policy mengevaluasi
// NULL = deny. Tidak ada jalur query tenant lain yang disediakan paket ini.
package db

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
)

func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("DSN database kosong (atur DATABASE_URL / DATABASE_URL_<PERAN>)")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DSN: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("buat pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// WithTenantTx menjalankan fn dalam satu transaksi dengan konteks RLS terpasang.
// Queries sqlc di dalam fn terikat ke transaksi itu.
func WithTenantTx(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlc.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
		return fmt.Errorf("set konteks tenant: %w", err)
	}
	if err := fn(sqlc.New(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// WithTenantRead menjalankan fn baca dalam transaksi dengan konteks RLS
// terpasang; transaksi selalu di-rollback (baca saja, tidak ada commit).
func WithTenantRead(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlc.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
		return fmt.Errorf("set konteks tenant: %w", err)
	}
	return fn(sqlc.New(tx))
}

// var _ memastikan pgx.Tx memenuhi ekspektasi sqlc (DBTX).
var _ sqlc.DBTX = (pgx.Tx)(nil)
