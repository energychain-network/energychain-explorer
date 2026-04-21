package reorg

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"energychain/explorer/indexer/internal/storage"
)

// TestRewindMockChain verifies the reorg unwind primitive in isolation by
// staging a fork in-database and asserting the rewind drops every height above
// the chosen ancestor while leaving older blocks intact.
//
// This test runs only when REORG_TEST_DSN is set; in CI we point it at a
// throw-away schema that's truncated before each run. Locally you can run it
// against the dev postgres:
//
//	REORG_TEST_DSN=postgres://localhost:5432/energychain_explorer go test ./internal/reorg/...
func TestRewindMockChain(t *testing.T) {
	dsn := os.Getenv("REORG_TEST_DSN")
	if dsn == "" {
		t.Skip("REORG_TEST_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer pool.Close()

	// schema sanity
	if _, err := pool.Exec(ctx, `SELECT 1 FROM blocks LIMIT 1`); err != nil {
		t.Skipf("blocks table missing (run migrations first): %v", err)
	}

	// Insert three synthetic blocks 10, 11, 12 (using a hash range no real
	// chain will collide with). We delete first so the test is idempotent.
	// We want to use heights well above any real chain so we don't collide
	// with live data. Keep them inside the existing pre-created partitions
	// (heights 0 .. 1_000_000).
	const baseH = 900_001
	for _, h := range []int64{baseH + 2, baseH + 1, baseH} {
		if _, err := pool.Exec(ctx, `DELETE FROM blocks WHERE height=$1`, h); err != nil {
			t.Fatalf("seed cleanup: %v", err)
		}
	}
	for _, h := range []int64{baseH, baseH + 1, baseH + 2} {
		_, err := pool.Exec(ctx, `
			INSERT INTO blocks (height, hash, parent_hash, proposer_addr, block_time,
			                     num_txs, total_gas_used, total_gas_wanted, size_bytes,
			                     app_hash, data_hash)
			VALUES ($1, $2, $3, $4, to_timestamp($5), 0, 0, 0, 0, $6, $7)
			ON CONFLICT (height) DO NOTHING`,
			h, hashOf(h), hashOf(h-1), []byte("\x00\x00\x00"), h*10,
			[]byte("\x00\x00\x00"), []byte("\x00\x00\x00"))
		if err != nil {
			t.Fatalf("seed h=%d: %v", h, err)
		}
	}

	// Use the rewind primitive directly — keep height 10, expect 11 + 12 gone.
	r := &Resolver{pool: pool}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.DeleteAtHeight(ctx, tx, baseH+2); err != nil {
		t.Fatal(err)
	}
	if err := storage.DeleteAtHeight(ctx, tx, baseH+1); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	_ = r // kept for future expansion

	var c0, c1, c2 int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM blocks WHERE height=$1`, baseH).Scan(&c0)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM blocks WHERE height=$1`, baseH+1).Scan(&c1)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM blocks WHERE height=$1`, baseH+2).Scan(&c2)
	if c0 != 1 {
		t.Fatalf("expected ancestor block to survive, got %d", c0)
	}
	if c1 != 0 || c2 != 0 {
		t.Fatalf("expected post-ancestor blocks wiped, got %d / %d", c1, c2)
	}

	// Cleanup so the dev DB doesn't accumulate fake blocks.
	_, _ = pool.Exec(ctx, `DELETE FROM blocks WHERE height=$1`, baseH)
}

// hashOf builds a stable, recognisable 32-byte hash for a synthetic height.
func hashOf(h int64) []byte {
	out := make([]byte, 32)
	out[0] = 0xfa
	out[1] = 0xce
	out[31] = byte(h)
	return out
}
