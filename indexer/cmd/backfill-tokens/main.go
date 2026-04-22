// backfill-tokens is a one-shot helper that walks every row in `tokens` and
// fills in name / symbol / decimals / total_supply via eth_call. Safe to run
// against a live indexer because each row is updated independently and the
// `UpsertTokenMeta` writer only sets non-NULL values returned by the contract.
//
// Usage:
//
//	DATABASE_URL=...  EVM_HTTP=http://127.0.0.1:8545 \
//	    backfill-tokens [-limit 0] [-only erc20] [-concurrency 4]
//
// Flags:
//
//	-limit       cap the number of rows processed (0 = no cap, default 0)
//	-only        restrict by token type (erc20|erc721|erc1155 or empty)
//	-concurrency how many concurrent eth_call sets to issue (default 4)
//
// Exit codes: 0 success, non-zero on connection error. Individual contract
// reverts are logged at debug and never fail the run.
package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"energychain/explorer/indexer/internal/evm"
	"energychain/explorer/indexer/internal/logging"
	"energychain/explorer/indexer/internal/runner"
)

func main() {
	var (
		limit       = flag.Int("limit", 0, "cap rows processed (0 = no cap)")
		only        = flag.String("only", "", "filter by type: erc20 / erc721 / erc1155 / blank")
		concurrency = flag.Int("concurrency", 4, "concurrent eth_call sets")
	)
	flag.Parse()

	log := logging.Setup("backfill-tokens")

	dsn := os.Getenv("DATABASE_URL")
	rpcURL := os.Getenv("EVM_HTTP")
	if dsn == "" || rpcURL == "" {
		log.Fatal().Msg("DATABASE_URL and EVM_HTTP must both be set")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal().Err(err).Msg("pgxpool")
	}
	defer pool.Close()

	cli := evm.New(rpcURL)

	q := `SELECT contract FROM tokens WHERE 1=1`
	args := []any{}
	if *only != "" {
		q += ` AND type = $1`
		args = append(args, *only)
	}
	q += ` ORDER BY first_seen DESC`
	if *limit > 0 {
		if len(args) == 0 {
			q += ` LIMIT $1`
			args = append(args, *limit)
		} else {
			q += ` LIMIT $2`
			args = append(args, *limit)
		}
	}

	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		log.Fatal().Err(err).Msg("select tokens")
	}
	var todo [][]byte
	for rows.Next() {
		var addr []byte
		if err := rows.Scan(&addr); err != nil {
			log.Fatal().Err(err).Msg("scan")
		}
		cp := make([]byte, len(addr))
		copy(cp, addr)
		todo = append(todo, cp)
	}
	rows.Close()
	log.Info().Int("count", len(todo)).Msg("backfill plan")

	sem := make(chan struct{}, *concurrency)
	var wg sync.WaitGroup
	var ok, fail int
	var mu sync.Mutex

	start := time.Now()
	for _, addr := range todo {
		select {
		case <-ctx.Done():
		default:
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(a []byte) {
			defer wg.Done()
			defer func() { <-sem }()
			meta, err := evm.FetchTokenMetadata(ctx, cli, a)
			if err != nil || meta == nil {
				mu.Lock()
				fail++
				mu.Unlock()
				return
			}
			if err := runner.UpsertTokenMeta(ctx, pool, a, meta); err != nil {
				mu.Lock()
				fail++
				mu.Unlock()
				return
			}
			mu.Lock()
			ok++
			mu.Unlock()
		}(addr)
	}
	wg.Wait()

	log.Info().
		Int("ok", ok).Int("fail", fail).
		Dur("elapsed", time.Since(start)).
		Msg("backfill complete")
}
