// balances.go runs a periodic loop that refreshes native (bank) balances for
// addresses recently active on chain. We keep the inventory bounded by only
// touching addresses seen in the last N blocks of cosmos messages — over time
// this gives us a complete picture without hammering the REST endpoint.
package runner

import (
	"context"
	"time"

	"energychain/explorer/indexer/internal/cosmos"
)

// runBalanceLoop refreshes ~50 addresses per tick (default 15s) — chain volume
// far exceeds that on local dev so this stays warm.
func (r *Runner) runBalanceLoop(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	if err := r.refreshBalances(ctx); err != nil {
		r.log.Warn().Err(err).Msg("balance sync (initial) failed")
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.refreshBalances(ctx); err != nil {
				r.log.Warn().Err(err).Msg("balance sync failed")
			}
		}
	}
}

func (r *Runner) refreshBalances(ctx context.Context) error {
	cp, err := r.store.Checkpoint(ctx)
	if err != nil || cp.Height == 0 {
		return err
	}
	// Pull any address that:
	//   * appears as a signer on a recent cosmos msg, OR
	//   * has a stale entry in account_balances (>2min old)
	rows, err := r.store.Pool().Query(ctx, `
		WITH recent AS (
		  SELECT DISTINCT signer AS address
		    FROM cosmos_messages
		   WHERE height > $1 - 500 AND signer LIKE 'energy1%'
		),
		stale AS (
		  SELECT address FROM account_balances
		   WHERE updated_height < $1 - 200
		)
		SELECT address FROM recent
		 UNION
		SELECT address FROM stale
		 LIMIT 50`, cp.Height)
	if err != nil {
		return err
	}
	addrs := []string{}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			rows.Close()
			return err
		}
		addrs = append(addrs, a)
	}
	rows.Close()

	for _, a := range addrs {
		bs, err := r.rpc.AccountBalances(ctx, a)
		if err != nil {
			r.log.Debug().Err(err).Str("addr", a).Msg("balance fetch")
			continue
		}
		if err := r.persistBalances(ctx, a, cp.Height, bs); err != nil {
			r.log.Warn().Err(err).Str("addr", a).Msg("balance upsert")
		}
	}
	if len(addrs) > 0 {
		r.log.Debug().Int("addrs", len(addrs)).Msg("balances refreshed")
	}
	return nil
}

func (r *Runner) persistBalances(ctx context.Context, addr string, height int64, bs []cosmos.Balance) error {
	tx, err := r.store.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Drop denoms that disappeared (sent everything out) so we don't show
	// stale non-zero rows.
	if _, err := tx.Exec(ctx, `DELETE FROM account_balances WHERE address=$1`, addr); err != nil {
		return err
	}
	for _, b := range bs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO account_balances (address, denom, amount, updated_height)
			VALUES ($1,$2,$3::numeric,$4)
			ON CONFLICT (address, denom) DO UPDATE SET
			  amount=EXCLUDED.amount, updated_height=EXCLUDED.updated_height`,
			addr, b.Denom, b.Amount, height); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
