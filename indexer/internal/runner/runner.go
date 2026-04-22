// Package runner drives the indexer's main loop.
//
// One loop, single writer:
//   1. Read checkpoint H from indexer_state.
//   2. Ask cosmos RPC for the latest height L.
//   3. For each height from H+1 .. min(H+batch, L):
//        a. fetch (Block, BlockResults) and (optionally) eth block + receipts
//        b. detect reorg by parent-hash check; if mismatch → rewind, restart loop
//        c. open a single tx, write everything (cosmos, evm, custom modules)
//        d. update checkpoint
//   4. Sleep PollInterval, repeat.
package runner

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"

	"energychain/explorer/indexer/internal/config"
	"energychain/explorer/indexer/internal/cosmos"
	"energychain/explorer/indexer/internal/custom"
	"energychain/explorer/indexer/internal/evm"
	"energychain/explorer/indexer/internal/metrics"
	"energychain/explorer/indexer/internal/pubsub"
	"energychain/explorer/indexer/internal/reorg"
	"energychain/explorer/indexer/internal/storage"
)

type Runner struct {
	cfg       *config.Config
	store     *storage.Store
	rpc       *cosmos.Client
	evm       *evm.Client
	cosmosIng *cosmos.Ingester
	evmIng    *evm.Ingester
	reorg     *reorg.Resolver
	pub       *pubsub.Publisher
	log       zerolog.Logger

	// Tiny in-process cache for cons-addr → (operator, moniker). Refreshed on
	// miss + when stale; bounded by validator-set size so there's no eviction.
	propMu     sync.RWMutex
	propCache  map[string]proposerInfo
	propLoaded time.Time
}

type proposerInfo struct {
	operator string
	moniker  string
}

// withSavepoint runs fn inside a nested transaction (SAVEPOINT under the
// hood, courtesy of pgx v5). When fn returns an error, only the writes made
// against the inner tx are rolled back; the outer tx remains usable. This is
// the canonical fix for "decoder warns and continues" patterns that would
// otherwise leave the outer tx in PG state 25P02 and stall progress.
func withSavepoint(ctx context.Context, tx pgx.Tx, fn func(pgx.Tx) error) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(sp); err != nil {
		_ = sp.Rollback(ctx)
		return err
	}
	return sp.Commit(ctx)
}

func New(cfg *config.Config, store *storage.Store, pub *pubsub.Publisher, log zerolog.Logger) *Runner {
	rpc := cosmos.NewClient(cfg.CosmosRPC, cfg.CosmosREST)
	return &Runner{
		cfg:       cfg,
		store:     store,
		rpc:       rpc,
		evm:       evm.New(cfg.EVMHTTP),
		cosmosIng: cosmos.New(),
		evmIng:    evm.NewIngester(cfg.TraceEnabled),
		reorg:     reorg.New(store.Pool(), rpc, cfg.ReorgDepth),
		pub:       pub,
		log:       log,
	}
}

// Run blocks until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	r.log.Info().Msg("indexer started")
	t := time.NewTicker(r.cfg.PollInterval)
	defer t.Stop()

	statsTicker := time.NewTicker(r.cfg.StatsRefresh)
	defer statsTicker.Stop()
	go r.refreshStatsLoop(ctx, statsTicker)

	// Validators don't change every block, but we want them in DB shortly after
	// the indexer comes up so /api/v1/validators is non-empty. We also re-sync
	// every minute to pick up commission/jail/voting-power updates.
	valTicker := time.NewTicker(60 * time.Second)
	defer valTicker.Stop()
	go r.syncValidatorsLoop(ctx, valTicker)
	govTicker := time.NewTicker(45 * time.Second)
	defer govTicker.Stop()
	go r.syncGovLoop(ctx, govTicker)

	// Bank balance refresh — pulls all balances for addresses recently active
	// on-chain so /api/v1/addresses/<a> shows live amounts.
	go r.runBalanceLoop(ctx)

	// Auto-create the next partition ahead of tip + roll old signatures into
	// daily aggregates so the writer never has to think about it.
	go r.runPartitionLoop(ctx)
	go r.runSignaturesArchiveLoop(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := r.tick(ctx); err != nil {
				r.log.Error().Err(err).Msg("ingest tick failed")
			}
		}
	}
}

func (r *Runner) tick(ctx context.Context) error {
	cp, err := r.store.Checkpoint(ctx)
	if err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}

	tip, err := r.rpc.LatestHeight(ctx)
	if err != nil {
		return fmt.Errorf("rpc latest height: %w", err)
	}
	metrics.ChainTip.Set(float64(tip))

	// Bootstrap from configured start height when DB is empty.
	start := cp.Height + 1
	if cp.Height == 0 && r.cfg.StartHeight > 0 {
		start = r.cfg.StartHeight
	}
	end := start + int64(r.cfg.BatchSize) - 1
	if end > tip {
		end = tip
	}
	if start > tip {
		return nil
	}

	for h := start; h <= end; h++ {
		if err := r.ingestOne(ctx, h, cp.Hash); err != nil {
			return err
		}
		// reload checkpoint hash for next iteration's parent-hash check
		newCP, err := r.store.Checkpoint(ctx)
		if err != nil {
			return err
		}
		cp = newCP
	}
	return nil
}

func (r *Runner) ingestOne(ctx context.Context, height int64, prevHash []byte) error {
	t0 := time.Now()
	blk, err := r.rpc.Block(ctx, height)
	if err != nil {
		return fmt.Errorf("rpc block %d: %w", height, err)
	}
	br, err := r.rpc.BlockResults(ctx, height)
	if err != nil {
		return fmt.Errorf("rpc block_results %d: %w", height, err)
	}

	parentHash, _ := cosmos.HexFromHex(blk.Result.Block.Header.LastBlockID.Hash)
	if height > 1 && len(prevHash) > 0 && !bytes.Equal(parentHash, prevHash) {
		metrics.Reorgs.Inc()
		r.log.Warn().Int64("height", height).Msg("reorg detected, rewinding")
		ancestor, err := r.reorg.CommonAncestor(ctx, height-1)
		if err != nil {
			return fmt.Errorf("find common ancestor: %w", err)
		}
		// Expose the unwind depth so alerts can fire on deep forks.
		if depth := height - ancestor; depth > 0 {
			metrics.ReorgDepth.Set(float64(depth))
		}
		if err := r.reorg.Rewind(ctx, ancestor); err != nil {
			return fmt.Errorf("rewind: %w", err)
		}
		return nil // next tick will re-enter from the new tip
	}
	// Stable progression — clamp the reorg-depth gauge back to zero so
	// staleness doesn't keep the alert firing forever.
	metrics.ReorgDepth.Set(0)

	tx, err := r.store.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	res, err := r.cosmosIng.IngestBlock(ctx, tx, blk, br)
	if err != nil {
		return fmt.Errorf("cosmos ingest %d: %w", height, err)
	}
	cosmosBlk := res.Block
	blockTime := blk.Result.Block.Header.Time

	evmTxs, err := r.evmIng.Ingest(ctx, r.evm, tx, uint64(height), cosmosBlk.Time)
	if err != nil {
		// EVM ingest failures should not block cosmos ingest — log + continue.
		r.log.Warn().Err(err).Int64("height", height).Msg("evm ingest failed, continuing")
	}

	customRes := &custom.DecodeResult{}
	for idx, txRes := range br.Result.TxsResults {
		var txHashB []byte
		if idx < len(res.Txs) {
			txHashB, _ = hex.DecodeString(strings.TrimPrefix(res.Txs[idx].Hash, "0x"))
		}
		evts := normaliseEvents(txRes.Events)
		// Each per-tx decoder runs inside its own SAVEPOINT so that a single
		// malformed event (e.g. a hex field that fails to decode under a
		// custom encoder) only rolls back its own writes, not the whole block.
		// Without this, a Warn-only handler still leaves the outer tx in an
		// aborted state (PG SQLSTATE 25P02), which silently sticks the
		// indexer on the offending block forever.
		var dr *custom.DecodeResult
		if err := withSavepoint(ctx, tx, func(sp pgx.Tx) error {
			var derr error
			dr, derr = custom.Decode(ctx, sp, height, blockTime, txHashB, evts)
			return derr
		}); err != nil {
			r.log.Warn().Err(err).Int64("height", height).Msg("custom decode failed")
		}
		customRes.Merge(dr)
		if err := withSavepoint(ctx, tx, func(sp pgx.Tx) error {
			return cosmos.DecodeStakingGov(ctx, sp, height, blockTime, txHashB, evts)
		}); err != nil {
			r.log.Warn().Err(err).Int64("height", height).Msg("staking/gov decode failed")
		}
	}
	// finalize-block events (custom modules can emit there, e.g. epoch hooks).
	finalEvts := normaliseEvents(br.Result.FinalizeBlockEvts)
	var finalDR *custom.DecodeResult
	if err := withSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var derr error
		finalDR, derr = custom.Decode(ctx, sp, height, blockTime, nil, finalEvts)
		return derr
	}); err != nil {
		r.log.Warn().Err(err).Int64("height", height).Msg("finalize decode failed")
	} else {
		customRes.Merge(finalDR)
	}
	if err := withSavepoint(ctx, tx, func(sp pgx.Tx) error {
		return cosmos.DecodeStakingGov(ctx, sp, height, blockTime, nil, finalEvts)
	}); err != nil {
		r.log.Warn().Err(err).Int64("height", height).Msg("finalize staking decode failed")
	}

	hash, _ := cosmos.HexFromHex(blk.Result.BlockID.Hash)
	if _, err := tx.Exec(ctx,
		`UPDATE indexer_state SET last_height=$1, last_hash=$2, last_updated=now() WHERE id=1`,
		height, hash); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Internal-tx ingest happens in its own short-lived tx after the main one
	// commits — that way a missing debug_* method on the EVM node never blocks
	// the rest of the block.
	if r.evmIng.TraceEnabled() && len(evmTxs) > 0 {
		go r.ingestTracesAsync(context.Background(), uint64(height), evmTxs)
	}

	r.publishLive(ctx, cosmosBlk, res.Txs, evmTxs, customRes)

	metrics.LastHeight.Set(float64(height))
	metrics.BlocksTotal.Inc()
	metrics.CosmosTxs.Add(float64(cosmosBlk.NumTxs))
	metrics.EVMTxs.Add(float64(len(evmTxs)))
	metrics.TickDuration.Observe(time.Since(t0).Seconds())

	r.log.Info().
		Int64("height", height).
		Int("txs", cosmosBlk.NumTxs).
		Int("evm", len(evmTxs)).
		Dur("dur", time.Since(t0)).
		Msg("ingested")
	return nil
}

// publishLive emits one block + per-tx + per-touched-address message on Redis
// pub/sub. The publisher is nil-safe and timeout-bounded so the hot path is
// unaffected by a Redis outage.
func (r *Runner) publishLive(ctx context.Context, blk storage.Block, ctxs []cosmos.CosmosTxSummary, etxs []evm.EVMTxSummary, customRes *custom.DecodeResult) {
	if r.pub == nil {
		return
	}
	// Best-effort enrichment: look up proposer operator/moniker so the live
	// feed can render a human-friendly link instead of a raw cons-pubkey hex.
	// The lookup is cached for ~30s in the runner to avoid hammering Postgres
	// (one validator set per block at most, ~hundreds in steady-state).
	op, mon := r.lookupProposer(ctx, blk.ProposerAddr)
	r.pub.Publish(ctx, pubsub.ChBlocks, map[string]any{
		"height":            blk.Height,
		"hash":              "0x" + hex.EncodeToString(blk.Hash),
		"time":              blk.Time,
		"num_txs":           blk.NumTxs,
		"gas_used":          blk.TotalGasUsed,
		"size":              blk.SizeBytes,
		"proposer":          "0x" + hex.EncodeToString(blk.ProposerAddr),
		"proposer_operator": op,
		"proposer_moniker":  mon,
	})
	for _, t := range ctxs {
		r.pub.Publish(ctx, pubsub.ChCosmosTx, t)
		for _, s := range t.Signers {
			if s == "" {
				continue
			}
			r.pub.Publish(ctx, pubsub.ChAddrTpl+strings.ToLower(s), map[string]any{"kind": "cosmos_tx", "tx": t})
		}
	}
	for _, t := range etxs {
		r.pub.Publish(ctx, pubsub.ChEVMTx, t)
		if t.From != "" {
			r.pub.Publish(ctx, pubsub.ChAddrTpl+strings.ToLower(t.From), map[string]any{"kind": "evm_tx", "tx": t})
		}
		if t.To != "" {
			r.pub.Publish(ctx, pubsub.ChAddrTpl+strings.ToLower(t.To), map[string]any{"kind": "evm_tx", "tx": t})
		}
	}
	if customRes != nil {
		for _, p := range customRes.EnergyRecords {
			r.pub.Publish(ctx, pubsub.ChEnergy, p)
		}
		for _, p := range customRes.EnergyBatches {
			r.pub.Publish(ctx, pubsub.ChEnergy, p)
		}
		for _, p := range customRes.Oracle {
			r.pub.Publish(ctx, pubsub.ChOracle, p)
		}
		for _, p := range customRes.Identity {
			r.pub.Publish(ctx, pubsub.ChIdentity, p)
		}
		for _, p := range customRes.Audit {
			r.pub.Publish(ctx, pubsub.ChAudit, p)
		}
	}
}

// lookupProposer resolves a 20-byte cons address to its (operator, moniker)
// pair using the validators table. The cache is invalidated every 30s so a
// commission/moniker edit shows up quickly without a query per WS frame.
func (r *Runner) lookupProposer(ctx context.Context, consAddr []byte) (string, string) {
	if len(consAddr) == 0 {
		return "", ""
	}
	key := strings.ToLower(hex.EncodeToString(consAddr))

	r.propMu.RLock()
	if r.propCache != nil && time.Since(r.propLoaded) < 30*time.Second {
		if pi, ok := r.propCache[key]; ok {
			r.propMu.RUnlock()
			return pi.operator, pi.moniker
		}
	}
	r.propMu.RUnlock()

	// Refresh the entire cache in one shot — validator sets are tiny (<<1k).
	rows, err := r.store.Pool().Query(ctx,
		`SELECT cons_addr, operator_addr, COALESCE(moniker,'') FROM validators`)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	next := make(map[string]proposerInfo, 64)
	for rows.Next() {
		var ca []byte
		var op, mon string
		if err := rows.Scan(&ca, &op, &mon); err != nil {
			continue
		}
		next[strings.ToLower(hex.EncodeToString(ca))] = proposerInfo{operator: op, moniker: mon}
	}
	r.propMu.Lock()
	r.propCache = next
	r.propLoaded = time.Now()
	r.propMu.Unlock()
	if pi, ok := next[key]; ok {
		return pi.operator, pi.moniker
	}
	return "", ""
}

// ingestTracesAsync runs debug_traceBlockByNumber out-of-band and writes
// internal txs in their own transaction. We fire-and-forget here because
// traces are ancillary; failures are logged but never rolled into the main
// indexer state.
func (r *Runner) ingestTracesAsync(ctx context.Context, height uint64, etxs []evm.EVMTxSummary) {
	hashes := make([][]byte, 0, len(etxs))
	for _, t := range etxs {
		b, err := hex.DecodeString(strings.TrimPrefix(t.Hash, "0x"))
		if err != nil {
			continue
		}
		hashes = append(hashes, b)
	}
	if len(hashes) == 0 {
		return
	}
	tx, err := r.store.Pool().Begin(ctx)
	if err != nil {
		r.log.Debug().Err(err).Msg("trace tx begin")
		return
	}
	defer tx.Rollback(ctx)
	if err := evm.IngestTraces(ctx, r.evm, tx, height, hashes); err != nil {
		r.log.Debug().Err(err).Uint64("height", height).Msg("trace ingest")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		r.log.Debug().Err(err).Uint64("height", height).Msg("trace commit")
	}
}

// syncValidatorsLoop fetches the staking module's validator set via REST and
// upserts it into the validators table. The first run executes immediately so
// the API has data to serve right after start.
func (r *Runner) syncValidatorsLoop(ctx context.Context, t *time.Ticker) {
	if err := r.syncValidators(ctx); err != nil {
		r.log.Warn().Err(err).Msg("validator sync failed (initial)")
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.syncValidators(ctx); err != nil {
				r.log.Warn().Err(err).Msg("validator sync failed")
			}
		}
	}
}

func (r *Runner) syncValidators(ctx context.Context) error {
	vs, err := r.rpc.FetchValidators(ctx)
	if err != nil {
		return err
	}
	cp, _ := r.store.Checkpoint(ctx)
	height := cp.Height
	for _, v := range vs {
		_, err := r.store.Pool().Exec(ctx, `
			INSERT INTO validators (
			  operator_addr, cons_addr, cons_pubkey, account_addr,
			  moniker, identity, website, details, security_contact,
			  commission_rate, commission_max, commission_change, min_self_deleg,
			  status, jailed, voting_power, delegator_shares, updated_height
			) VALUES (
			  $1,$2,$3,'',
			  $4,$5,$6,$7,$8,
			  $9::numeric,$10::numeric,$11::numeric,$12::numeric,
			  $13,$14,$15::numeric,$16::numeric,$17
			)
			ON CONFLICT (operator_addr) DO UPDATE SET
			  cons_addr=EXCLUDED.cons_addr,
			  cons_pubkey=EXCLUDED.cons_pubkey,
			  moniker=EXCLUDED.moniker, identity=EXCLUDED.identity,
			  website=EXCLUDED.website, details=EXCLUDED.details,
			  security_contact=EXCLUDED.security_contact,
			  commission_rate=EXCLUDED.commission_rate,
			  commission_max=EXCLUDED.commission_max,
			  commission_change=EXCLUDED.commission_change,
			  min_self_deleg=EXCLUDED.min_self_deleg,
			  status=EXCLUDED.status, jailed=EXCLUDED.jailed,
			  voting_power=EXCLUDED.voting_power,
			  delegator_shares=EXCLUDED.delegator_shares,
			  updated_height=EXCLUDED.updated_height,
			  updated_at=now()`,
			v.OperatorAddr, v.ConsAddr, v.ConsPubkey,
			v.Moniker, v.Identity, v.Website, v.Details, v.SecurityContact,
			v.CommissionRate, v.CommissionMax, v.CommissionChange, v.MinSelfDelegation,
			v.Status, v.Jailed, v.VotingPower, v.DelegatorShares, height,
		)
		if err != nil {
			return err
		}
		// Per-operator gauges so alerts can fire on jail / low uptime.
		jailed := 0.0
		if v.Jailed {
			jailed = 1.0
		}
		metrics.ValidatorJailed.WithLabelValues(v.OperatorAddr, v.Moniker).Set(jailed)
	}
	metrics.Validators.Set(float64(len(vs)))

	// Compute per-validator uptime ratio from the last 1000 signatures.
	rows, err := r.store.Pool().Query(ctx, `
		SELECT v.operator_addr, v.moniker, v.status,
		       COALESCE(AVG(CASE WHEN vs.signed THEN 1.0 ELSE 0.0 END), 1.0)
		  FROM validators v
		  LEFT JOIN validator_signatures vs
		    ON vs.cons_addr = v.cons_addr
		   AND vs.height > (SELECT COALESCE(MAX(height),0)-1000 FROM blocks)
		 GROUP BY v.operator_addr, v.moniker, v.status`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var op, mon, st string
			var ratio float64
			if err := rows.Scan(&op, &mon, &st, &ratio); err == nil {
				metrics.ValidatorUptimeRatio.WithLabelValues(op, mon, st).Set(ratio)
			}
		}
	}
	r.log.Info().Int("count", len(vs)).Msg("validators synced")
	return nil
}

// syncGovLoop pulls the gov module's proposal list from REST and backfills
// title/summary/proposer onto rows the event-driven path inserted with empty
// metadata. Idempotent: every run is an UPSERT.
func (r *Runner) syncGovLoop(ctx context.Context, t *time.Ticker) {
	if err := r.syncGov(ctx); err != nil {
		r.log.Debug().Err(err).Msg("gov sync failed (initial)")
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.syncGov(ctx); err != nil {
				r.log.Debug().Err(err).Msg("gov sync failed")
			}
		}
	}
}

func (r *Runner) syncGov(ctx context.Context) error {
	props, err := r.rpc.FetchGovProposals(ctx)
	if err != nil {
		return err
	}
	cp, _ := r.store.Checkpoint(ctx)
	for _, p := range props {
		title := p.Title
		if title == "" {
			title = "(untitled)"
		}
		msgs := []byte("[]")
		if len(p.Messages) > 0 {
			msgs = p.Messages
		}
		// Map SDK enum strings (e.g. PROPOSAL_STATUS_VOTING_PERIOD) onto the
		// snake-case form the API uses so the explorer doesn't have to know
		// both spellings.
		status := normaliseGovStatus(p.Status)
		if _, err := r.store.Pool().Exec(ctx, `
			INSERT INTO gov_proposals (proposal_id, proposer, title, summary, status, msgs, submit_time, updated_height)
			VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5,''),'deposit_period'), $6::jsonb, NULLIF($7,'')::timestamptz, $8)
			ON CONFLICT (proposal_id) DO UPDATE SET
			  proposer = COALESCE(NULLIF(EXCLUDED.proposer,''), gov_proposals.proposer),
			  title    = COALESCE(NULLIF(EXCLUDED.title,'(untitled)'), gov_proposals.title),
			  summary  = COALESCE(NULLIF(EXCLUDED.summary,''), gov_proposals.summary),
			  status   = EXCLUDED.status,
			  msgs     = EXCLUDED.msgs,
			  submit_time = COALESCE(EXCLUDED.submit_time, gov_proposals.submit_time),
			  updated_height = EXCLUDED.updated_height`,
			p.ID, p.Proposer, title, p.Summary, status, msgs, p.SubmitTime, cp.Height,
		); err != nil {
			r.log.Warn().Err(err).Int64("id", p.ID).Msg("gov upsert")
		}
	}
	if len(props) > 0 {
		r.log.Info().Int("count", len(props)).Msg("gov synced")
	}
	return nil
}

// normaliseGovStatus maps the SDK's PROPOSAL_STATUS_* enum onto the lowercase
// snake-case form the API and frontend use.
func normaliseGovStatus(s string) string {
	switch s {
	case "PROPOSAL_STATUS_DEPOSIT_PERIOD":
		return "deposit_period"
	case "PROPOSAL_STATUS_VOTING_PERIOD":
		return "voting_period"
	case "PROPOSAL_STATUS_PASSED":
		return "proposal_passed"
	case "PROPOSAL_STATUS_REJECTED":
		return "proposal_rejected"
	case "PROPOSAL_STATUS_FAILED":
		return "proposal_failed"
	case "":
		return ""
	}
	if strings.HasPrefix(s, "PROPOSAL_STATUS_") {
		return strings.ToLower(strings.TrimPrefix(s, "PROPOSAL_STATUS_"))
	}
	return s
}

// refreshStatsLoop keeps the materialised views warm.
func (r *Runner) refreshStatsLoop(ctx context.Context, t *time.Ticker) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, v := range []string{"mv_minute_stats", "mv_24h_overview", "mv_energy_daily"} {
				if _, err := r.store.Pool().Exec(ctx, `REFRESH MATERIALIZED VIEW `+v); err != nil {
					r.log.Warn().Err(err).Str("view", v).Msg("refresh stats failed")
				}
			}
		}
	}
}

// normaliseEvents converts cometbft events into the shape custom.Decode expects.
func normaliseEvents(in []cosmos.TmEvent) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, e := range in {
		attrs := make(map[string]string, len(e.Attributes))
		for _, a := range e.Attributes {
			k := tryB64(a.Key)
			v := tryB64(a.Value)
			attrs[k] = v
		}
		out = append(out, map[string]any{"type": e.Type, "attributes": attrs})
	}
	return out
}

// tryB64 mirrors the helper in cosmos/ingest.go. SDK <0.50 base64-encoded
// event keys/values; newer versions ship plain UTF-8. We only treat the
// decoded payload as authoritative when it is *strictly* printable ASCII —
// otherwise common UTF-8 strings like "category" (which happens to be a
// valid base64 input) silently decode to a high-byte garbage key and the
// "category" attribute disappears from the map.
func tryB64(s string) string {
	d, err := cosmos.HexFromBase64(s)
	if err == nil && len(d) > 0 && isPrintable(d) {
		return string(d)
	}
	return s
}

func isPrintable(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
		if c < 0x09 || (c > 0x0d && c < 0x20) {
			return false
		}
	}
	return true
}
