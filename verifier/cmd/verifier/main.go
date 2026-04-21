// Verifier worker — pulls jobs off `verification_queue`, compiles Solidity with
// solc, and matches the produced runtime bytecode against on-chain code.
// Falls back to Sourcify when VERIFIER_SOURCIFY_FALLBACK=true.
//
// One worker process is enough for hundreds of jobs/day; ops can scale
// horizontally by running more replicas — `FOR UPDATE SKIP LOCKED` keeps the
// queue safe under concurrency.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"energychain/explorer/verifier/internal/evm"
	"energychain/explorer/verifier/internal/match"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Str("svc", "verifier").Logger()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal().Msg("DATABASE_URL required")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal().Err(err).Msg("postgres")
	}
	defer pool.Close()

	if err := ensureSchema(ctx, pool); err != nil {
		log.Fatal().Err(err).Msg("ensure schema")
	}

	evmRPC := evm.New(envOr("EVM_HTTP_URL", "http://127.0.0.1:8545"))

	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	log.Info().Msg("verifier started")
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := poll(ctx, pool, evmRPC, log); err != nil {
				log.Warn().Err(err).Msg("poll failed")
			}
		}
	}
}

func ensureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS verification_queue (
			id           BIGSERIAL PRIMARY KEY,
			address      BYTEA       NOT NULL,
			source       JSONB       NOT NULL,
			compiler     TEXT        NOT NULL,
			optimizer    BOOLEAN     NOT NULL,
			runs         INTEGER,
			contract     TEXT,
			file         TEXT,
			status       TEXT        NOT NULL DEFAULT 'pending',
			match_kind   TEXT,
			attempts     INTEGER     NOT NULL DEFAULT 0,
			error        TEXT,
			submitted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX IF NOT EXISTS vq_status_idx ON verification_queue (status, submitted_at);
	`)
	return err
}

type job struct {
	ID        int64
	Address   []byte
	Source    json.RawMessage
	Compiler  string
	Optimizer bool
	Runs      *int
	Contract  *string
	File      *string
}

func poll(ctx context.Context, pool *pgxpool.Pool, eth *evm.Client, log zerolog.Logger) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var j job
	row := tx.QueryRow(ctx, `
		SELECT id, address, source, compiler, optimizer, runs, contract, file
		  FROM verification_queue
		 WHERE status = 'pending'
		 ORDER BY submitted_at ASC
		 FOR UPDATE SKIP LOCKED
		 LIMIT 1`)
	if err := row.Scan(&j.ID, &j.Address, &j.Source, &j.Compiler, &j.Optimizer,
		&j.Runs, &j.Contract, &j.File); err != nil {
		return nil // no jobs
	}
	if _, err := tx.Exec(ctx,
		`UPDATE verification_queue SET status='running', updated_at=now() WHERE id=$1`, j.ID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	logger := log.With().Int64("id", j.ID).Hex("addr", j.Address).Logger()
	logger.Info().Msg("verifying")

	kind, vErr := verify(ctx, eth, j)
	if vErr == nil {
		writeVerified(ctx, pool, j, string(kind))
		logger.Info().Str("kind", string(kind)).Msg("verified (native)")
		return nil
	}
	logger.Warn().Err(vErr).Msg("native verify failed")

	if envOr("VERIFIER_SOURCIFY_FALLBACK", "false") == "true" {
		if k, err := sourcifyFallback(ctx, j); err == nil {
			writeVerified(ctx, pool, j, "sourcify-"+k)
			logger.Info().Str("kind", k).Msg("verified (sourcify)")
			return nil
		} else {
			logger.Warn().Err(err).Msg("sourcify fallback failed")
		}
	}

	_, _ = pool.Exec(ctx,
		`UPDATE verification_queue SET status='failed', error=$1, attempts=attempts+1, updated_at=now() WHERE id=$2`,
		vErr.Error(), j.ID)
	return nil
}

// verify runs solc and compares deployedBytecode against eth_getCode.
func verify(ctx context.Context, eth *evm.Client, j job) (match.Result, error) {
	if _, err := exec.LookPath("solc"); err != nil {
		return match.NoMatch, fmt.Errorf("solc not installed: %w", err)
	}
	tmp, err := os.MkdirTemp("", "verify-*")
	if err != nil {
		return match.NoMatch, err
	}
	defer os.RemoveAll(tmp)

	inputFile := tmp + "/input.json"
	if err := os.WriteFile(inputFile, j.Source, 0o600); err != nil {
		return match.NoMatch, err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "solc", "--standard-json")
	cmd.Stdin = bytes.NewReader(j.Source)
	out, err := cmd.Output()
	if err != nil {
		return match.NoMatch, fmt.Errorf("solc: %w", err)
	}

	file := strDeref(j.File, "input.sol")
	contract := strDeref(j.Contract, guessContract(j.Source))
	compiled, err := match.ParseSolcOutput(out, file, contract)
	if err != nil {
		return match.NoMatch, fmt.Errorf("parse solc output (%s:%s): %w", file, contract, err)
	}

	onChain, err := eth.GetCode(ctx, j.Address)
	if err != nil {
		return match.NoMatch, fmt.Errorf("get on-chain code: %w", err)
	}
	res := match.Compare(onChain, compiled)
	if res == match.NoMatch {
		return res, errors.New("bytecode mismatch")
	}
	return res, nil
}

// guessContract extracts the first contract name from the standard-json input.
// Cheap heuristic — sufficient when callers don't supply `contract` explicitly.
func guessContract(source []byte) string {
	idx := bytes.Index(source, []byte(`"contractName"`))
	if idx < 0 {
		return "Contract"
	}
	q := bytes.IndexByte(source[idx+15:], '"')
	if q < 0 {
		return "Contract"
	}
	start := idx + 15 + q + 1
	e := bytes.IndexByte(source[start:], '"')
	if e < 0 {
		return "Contract"
	}
	return string(source[start : start+e])
}

// sourcifyFallback uploads the source to Sourcify and waits for a verdict.
// Returns "perfect" / "partial" on success.
func sourcifyFallback(ctx context.Context, j job) (string, error) {
	url := envOr("VERIFIER_SOURCIFY_URL", "https://sourcify.dev/server")
	hc := &http.Client{Timeout: 90 * time.Second}
	req := map[string]any{
		"address": fmt.Sprintf("0x%x", j.Address),
		"chain":   envOr("EVM_CHAIN_ID", "262144"),
		"files":   json.RawMessage(j.Source),
	}
	body, _ := json.Marshal(req)
	httpReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, url+"/verify", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("sourcify status %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		Result []struct {
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if len(out.Result) == 0 {
		return "", errors.New("empty sourcify result")
	}
	switch strings.ToLower(out.Result[0].Status) {
	case "perfect":
		return "full", nil
	case "partial":
		return "partial", nil
	default:
		return "", fmt.Errorf("sourcify status %q", out.Result[0].Status)
	}
}

func writeVerified(ctx context.Context, pool *pgxpool.Pool, j job, kind string) {
	_, _ = pool.Exec(ctx,
		`UPDATE verification_queue SET status='verified', match_kind=$1, error=NULL, updated_at=now() WHERE id=$2`,
		kind, j.ID)
	via := "native"
	if strings.HasPrefix(kind, "sourcify") {
		via = "sourcify"
	}
	name := strDeref(j.Contract, "Contract")
	// abi/source: at this stage we only have the standard-json input; abi
	// extraction will run as a follow-up worker. Stash an empty array.
	_, _ = pool.Exec(ctx, `
		INSERT INTO verified_contracts (address, name, compiler_version, optimizer_enabled,
			optimizer_runs, source, abi, verified_via, verified_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, '[]'::jsonb, $7, now())
		ON CONFLICT (address) DO UPDATE
		   SET name=EXCLUDED.name,
		       compiler_version=EXCLUDED.compiler_version,
		       optimizer_enabled=EXCLUDED.optimizer_enabled,
		       optimizer_runs=EXCLUDED.optimizer_runs,
		       source=EXCLUDED.source,
		       verified_via=EXCLUDED.verified_via,
		       verified_at=now()`,
		j.Address, name, j.Compiler, j.Optimizer, j.Runs, string(j.Source), via)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func strDeref(p *string, def string) string {
	if p == nil || *p == "" {
		return def
	}
	return *p
}
