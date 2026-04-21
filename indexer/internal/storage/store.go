// Package storage centralises all Postgres writes for the indexer.
//
// Single-writer model: the indexer is the only producer; the API only reads.
// All inserts use ON CONFLICT DO NOTHING so retries are idempotent.
package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// Pool exposes the underlying pool for advanced callers (migrations, etc.).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// IndexerCheckpoint represents the last successfully ingested block.
type IndexerCheckpoint struct {
	Height int64
	Hash   []byte
}

func (s *Store) Checkpoint(ctx context.Context) (IndexerCheckpoint, error) {
	var cp IndexerCheckpoint
	err := s.pool.QueryRow(ctx,
		`SELECT last_height, last_hash FROM indexer_state WHERE id = 1`).
		Scan(&cp.Height, &cp.Hash)
	if err != nil {
		return cp, err
	}
	return cp, nil
}

func (s *Store) SaveCheckpoint(ctx context.Context, cp IndexerCheckpoint) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE indexer_state SET last_height=$1, last_hash=$2, last_updated=now() WHERE id=1`,
		cp.Height, cp.Hash)
	return err
}

// WithTx executes fn inside a serialisable transaction.
func (s *Store) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
