package runner

import (
	"context"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"energychain/explorer/indexer/internal/evm"
)

// runTokenMetadataLoop pulls metadata for tokens that don't have name / symbol
// / decimals yet, plus periodically refreshes total_supply for known tokens
// (cheap eth_call, low cardinality on a single chain).
//
// Two cadences:
//   - hot pass every 30s: tokens missing any of name/symbol/decimals
//   - cold pass every  5m: refresh total_supply for the rest
//
// Errors are logged at debug only — non-compliant tokens (no symbol(), etc.)
// are extremely common and would otherwise spam the logs.
func (r *Runner) runTokenMetadataLoop(ctx context.Context) {
	hot := time.NewTicker(30 * time.Second)
	defer hot.Stop()
	cold := time.NewTicker(5 * time.Minute)
	defer cold.Stop()

	if err := r.enrichMissingMetadata(ctx, 100); err != nil {
		r.log.Warn().Err(err).Msg("token metadata initial pass failed")
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-hot.C:
			if err := r.enrichMissingMetadata(ctx, 50); err != nil {
				r.log.Debug().Err(err).Msg("token metadata hot pass")
			}
		case <-cold.C:
			if err := r.refreshTotalSupply(ctx, 200); err != nil {
				r.log.Debug().Err(err).Msg("token metadata cold pass")
			}
		}
	}
}

func (r *Runner) enrichMissingMetadata(ctx context.Context, limit int) error {
	rows, err := r.store.Pool().Query(ctx, `
		SELECT contract FROM tokens
		 WHERE (name IS NULL OR symbol IS NULL OR decimals IS NULL)
		   AND type IN ('erc20','erc721','erc1155')
		 ORDER BY first_seen DESC
		 LIMIT $1`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()

	var todo [][]byte
	for rows.Next() {
		var addr []byte
		if err := rows.Scan(&addr); err != nil {
			return err
		}
		cp := make([]byte, len(addr))
		copy(cp, addr)
		todo = append(todo, cp)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, addr := range todo {
		meta, err := evm.FetchTokenMetadata(ctx, r.evm, addr)
		if err != nil || meta == nil {
			r.log.Debug().Err(err).Str("contract", hex.EncodeToString(addr)).Msg("token metadata fetch")
			continue
		}
		if err := UpsertTokenMeta(ctx, r.store.Pool(), addr, meta); err != nil && !errors.Is(err, context.Canceled) {
			r.log.Warn().Err(err).Str("contract", hex.EncodeToString(addr)).Msg("upsert token metadata")
		}
	}
	return nil
}

func (r *Runner) refreshTotalSupply(ctx context.Context, limit int) error {
	rows, err := r.store.Pool().Query(ctx, `
		SELECT contract FROM tokens
		 WHERE type = 'erc20' AND symbol IS NOT NULL
		 ORDER BY updated_at ASC
		 LIMIT $1`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	var todo [][]byte
	for rows.Next() {
		var addr []byte
		if err := rows.Scan(&addr); err != nil {
			return err
		}
		cp := make([]byte, len(addr))
		copy(cp, addr)
		todo = append(todo, cp)
	}
	for _, addr := range todo {
		meta, err := evm.FetchTokenMetadata(ctx, r.evm, addr)
		if err != nil || meta == nil || meta.TotalSupply == nil {
			continue
		}
		_, _ = r.store.Pool().Exec(ctx, `
			UPDATE tokens
			   SET total_supply = $2,
			       updated_at   = now()
			 WHERE contract = $1`, addr, meta.TotalSupply.String())
	}
	return nil
}

// UpsertTokenMeta is the single writer used by both the indexer loop and the
// `cmd/backfill-tokens` one-shot. It only updates columns that the contract
// actually responded to — non-compliant tokens keep their NULLs untouched.
func UpsertTokenMeta(ctx context.Context, pool *pgxpool.Pool, contract []byte, meta *evm.TokenMeta) error {
	var (
		name     any
		symbol   any
		decimals any
		supply   any
	)
	if meta.Name != nil {
		name = *meta.Name
	}
	if meta.Symbol != nil {
		symbol = *meta.Symbol
	}
	if meta.Decimals != nil {
		decimals = *meta.Decimals
	}
	if meta.TotalSupply != nil {
		supply = meta.TotalSupply.String()
	}
	_, err := pool.Exec(ctx, `
		UPDATE tokens
		   SET name         = COALESCE($2, name),
		       symbol       = COALESCE($3, symbol),
		       decimals     = COALESCE($4, decimals),
		       total_supply = COALESCE($5, total_supply),
		       updated_at   = now()
		 WHERE contract = $1`,
		contract, name, symbol, decimals, supply)
	return err
}
