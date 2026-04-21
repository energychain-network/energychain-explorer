// Package reorg detects and unwinds chain reorganisations.
//
// Strategy: before inserting block H, we verify that block H's parent_hash
// matches the hash of block H-1 already in the database. If it doesn't, we
// walk backwards (up to ReorgDepth blocks) to find the highest common
// ancestor, delete every height above it, and let the main loop reingest.
package reorg

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"energychain/explorer/indexer/internal/cosmos"
	"energychain/explorer/indexer/internal/storage"
)

type Resolver struct {
	pool     *pgxpool.Pool
	rpc      *cosmos.Client
	maxDepth int
}

func New(pool *pgxpool.Pool, rpc *cosmos.Client, maxDepth int) *Resolver {
	return &Resolver{pool: pool, rpc: rpc, maxDepth: maxDepth}
}

// CommonAncestor finds the height of the highest block whose hash matches
// what the chain currently reports.
func (r *Resolver) CommonAncestor(ctx context.Context, tip int64) (int64, error) {
	for delta := 0; delta <= r.maxDepth; delta++ {
		h := tip - int64(delta)
		if h <= 0 {
			return 0, nil
		}
		var dbHash []byte
		err := r.pool.QueryRow(ctx, `SELECT hash FROM blocks WHERE height=$1`, h).Scan(&dbHash)
		if err != nil {
			continue
		}
		blk, err := r.rpc.Block(ctx, h)
		if err != nil {
			return -1, err
		}
		chainHash, _ := cosmos.HexFromHex(blk.Result.BlockID.Hash)
		if bytes.Equal(chainHash, dbHash) {
			return h, nil
		}
	}
	return -1, fmt.Errorf("no common ancestor within %d blocks", r.maxDepth)
}

// Rewind deletes every height strictly above keepHeight.
func (r *Resolver) Rewind(ctx context.Context, keepHeight int64) error {
	var tip int64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(max(height),0) FROM blocks`).Scan(&tip); err != nil {
		return err
	}
	for h := tip; h > keepHeight; h-- {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if err := storage.DeleteAtHeight(ctx, tx, h); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("delete height %d: %w", h, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE indexer_state
		   SET last_height = $1,
		       last_hash   = (SELECT hash FROM blocks WHERE height = $1)
		 WHERE id = 1`, keepHeight)
	return err
}
