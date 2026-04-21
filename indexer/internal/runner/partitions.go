package runner

import (
	"context"
	"time"
)

// partitionStep defines how many heights live in one partition. Keep it in sync
// with migrations/0099_partitions.sql.
const partitionStep int64 = 100_000

// partitionedTables enumerates every height-range partitioned table. New
// partition ranges are created lazily so the operator never has to remember to
// run the SQL helper.
var partitionedTables = []string{
	"blocks",
	"cosmos_txs",
	"cosmos_messages",
	"evm_txs",
	"evm_logs",
	"evm_internal_txs",
	"token_transfers",
	"validator_signatures",
	"oracle_data",
}

// runPartitionLoop wakes up every 5 minutes and provisions the *next* two
// partitions ahead of tip for every table. We keep two so a tip surge across
// the boundary can never wedge the writer.
func (r *Runner) runPartitionLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	if err := r.ensurePartitions(ctx); err != nil {
		r.log.Warn().Err(err).Msg("partition ensure (initial)")
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.ensurePartitions(ctx); err != nil {
				r.log.Warn().Err(err).Msg("partition ensure")
			}
		}
	}
}

func (r *Runner) ensurePartitions(ctx context.Context) error {
	cp, err := r.store.Checkpoint(ctx)
	if err != nil {
		return err
	}
	// always provision two ranges ahead of current tip (or 0).
	base := (cp.Height / partitionStep) * partitionStep
	for _, p := range partitionedTables {
		for i := int64(0); i <= 2; i++ {
			start := base + i*partitionStep
			if _, err := r.store.Pool().Exec(ctx,
				`SELECT ensure_height_partition($1::regclass, $2)`, p, start); err != nil {
				// helper missing → fallback to inline DDL
				if _, err2 := r.store.Pool().Exec(ctx,
					`CREATE TABLE IF NOT EXISTS `+p+`_h`+itoa(start)+` PARTITION OF `+p+
						` FOR VALUES FROM (`+itoa(start)+`) TO (`+itoa(start+partitionStep)+`)`); err2 != nil {
					return err2
				}
			}
		}
	}
	return nil
}

// runSignaturesArchiveLoop keeps validator_signatures from growing without
// bound. Older blocks are still useful for uptime aggregates so we don't
// outright delete them — instead they're rolled into a per-day, per-validator
// summary and the raw rows are dropped.
func (r *Runner) runSignaturesArchiveLoop(ctx context.Context) {
	if r.cfg.SignatureRetentionBlocks <= 0 {
		return
	}
	t := time.NewTicker(15 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.archiveSignatures(ctx); err != nil {
				r.log.Warn().Err(err).Msg("sig archive")
			}
		}
	}
}

func (r *Runner) archiveSignatures(ctx context.Context) error {
	keep := r.cfg.SignatureRetentionBlocks
	tx, err := r.store.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS validator_signatures_daily (
		  day        DATE   NOT NULL,
		  cons_addr  BYTEA  NOT NULL,
		  signed     BIGINT NOT NULL,
		  total      BIGINT NOT NULL,
		  PRIMARY KEY (day, cons_addr)
		)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		WITH cutoff AS (
		  SELECT max(height) - $1::bigint AS h FROM validator_signatures
		), summary AS (
		  SELECT date_trunc('day', block_time)::date AS day,
		         cons_addr,
		         count(*) FILTER (WHERE signed)      AS signed,
		         count(*)                            AS total
		    FROM validator_signatures, cutoff
		   WHERE height < cutoff.h
		   GROUP BY 1, 2
		)
		INSERT INTO validator_signatures_daily AS d (day, cons_addr, signed, total)
		SELECT day, cons_addr, signed, total FROM summary
		ON CONFLICT (day, cons_addr) DO UPDATE
		   SET signed = EXCLUDED.signed, total = EXCLUDED.total`, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		WITH cutoff AS (
		  SELECT max(height) - $1::bigint AS h FROM validator_signatures
		)
		DELETE FROM validator_signatures vs USING cutoff
		 WHERE vs.height < cutoff.h`, keep); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// itoa is a tiny no-fmt int formatter — used to build DDL literals so that we
// don't pay for fmt.Sprintf in a hot path.
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
