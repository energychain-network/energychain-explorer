// handlers_more.go: round-2 endpoints needed by the production frontend.
//
// We keep these in a separate file so router.go stays a clear table-of-contents.
// Anything cross-cutting (auth, caching, metrics) goes through middleware,
// these handlers just shape data.
package rest

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// ---------- Block sub-resources ---------------------------------------------

// handleBlockTxs returns both cosmos and evm txs that landed in a block,
// merged into a single height-ordered feed. We cap at 200 because the page
// already has its own pagination.
func (s *Server) handleBlockTxs(w http.ResponseWriter, r *http.Request) {
	h, err := strconv.ParseInt(chi.URLParam(r, "height"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid height")
		return
	}
	cosmos := []map[string]any{}
	evm := []map[string]any{}

	cRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT hash, tx_index, code, gas_used, gas_wanted,
		       COALESCE(fee_amount::text,'0'), COALESCE(fee_denom,''), signers, msg_types
		  FROM cosmos_txs WHERE height=$1 ORDER BY tx_index`, h)
	if err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var (
				hash                 []byte
				idx                  int
				code                 int32
				gu, gw               int64
				feeAmt, feeDen       string
				signers, msgTypes    []string
			)
			if err := cRows.Scan(&hash, &idx, &code, &gu, &gw, &feeAmt, &feeDen, &signers, &msgTypes); err == nil {
				cosmos = append(cosmos, map[string]any{
					"hash":       "0x" + bytesHex(hash),
					"tx_index":   idx,
					"code":       code,
					"gas_used":   gu, "gas_wanted": gw,
					"fee_amount": feeAmt, "fee_denom": feeDen,
					"signers":    dedupSignersAPI(signers),
					"msg_types":  msgTypes,
				})
			}
		}
	}

	eRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT hash, tx_index, from_addr, to_addr,
		       COALESCE(value::text,'0'), status, gas_used, gas_limit,
		       COALESCE(gas_price::text,''), tx_type
		  FROM evm_txs WHERE height=$1 ORDER BY tx_index`, h)
	if err == nil {
		defer eRows.Close()
		for eRows.Next() {
			var (
				hash, fr, to []byte
				idx          int
				val, gp      string
				status       int16
				gu, gl       int64
				ttype        int16
			)
			if err := eRows.Scan(&hash, &idx, &fr, &to, &val, &status, &gu, &gl, &gp, &ttype); err == nil {
				row := map[string]any{
					"hash":      "0x" + bytesHex(hash),
					"tx_index":  idx,
					"from":      "0x" + bytesHex(fr),
					"value":     val,
					"status":    status,
					"gas_used":  gu, "gas_limit": gl,
					"gas_price": gp, "tx_type": ttype,
				}
				if len(to) > 0 {
					row["to"] = "0x" + bytesHex(to)
				}
				evm = append(evm, row)
			}
		}
	}
	writeData(w, map[string]any{"cosmos": cosmos, "evm": evm})
}

// handleBlockSigners returns the validator set that signed (or missed) this
// block, sorted by voting power descending.
func (s *Server) handleBlockSigners(w http.ResponseWriter, r *http.Request) {
	h, err := strconv.ParseInt(chi.URLParam(r, "height"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid height")
		return
	}
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT vs.cons_addr, vs.signed,
		       COALESCE(v.operator_addr,''), COALESCE(v.moniker,''),
		       COALESCE(v.voting_power::text,'0')
		  FROM validator_signatures vs
		  LEFT JOIN validators v ON v.cons_addr = vs.cons_addr
		 WHERE vs.height = $1
		 ORDER BY v.voting_power DESC NULLS LAST`, h)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var cons []byte
		var signed bool
		var op, mon, vp string
		if err := rows.Scan(&cons, &signed, &op, &mon, &vp); err == nil {
			out = append(out, map[string]any{
				"cons_addr":     "0x" + bytesHex(cons),
				"signed":        signed,
				"operator_addr": op,
				"moniker":       mon,
				"voting_power":  vp,
			})
		}
	}
	writeData(w, out)
}

// handleBlockEvents extracts begin_block / end_block events, plus any
// "block-level" events not tied to a specific tx.
func (s *Server) handleBlockEvents(w http.ResponseWriter, r *http.Request) {
	h, err := strconv.ParseInt(chi.URLParam(r, "height"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid height")
		return
	}
	// We don't separately persist begin/end block events yet; surface the
	// union of all tx-level events so the UI has *something* to render.
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT events FROM cosmos_txs WHERE height=$1 ORDER BY tx_index`, h)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	var all []any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			continue
		}
		if len(raw) == 0 {
			continue
		}
		var v []any
		if err := json.Unmarshal(raw, &v); err == nil {
			all = append(all, v...)
		}
	}
	writeData(w, all)
}

// ---------- Validator sub-resources -----------------------------------------

func (s *Server) handleValidatorMissed(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT vs.height, vs.block_time
		  FROM validator_signatures vs
		  JOIN validators v ON v.cons_addr = vs.cons_addr
		 WHERE v.operator_addr = $1 AND vs.signed = false
		 ORDER BY vs.height DESC LIMIT $2`, op, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var h int64
		var t time.Time
		if err := rows.Scan(&h, &t); err == nil {
			out = append(out, map[string]any{"height": h, "time": t})
		}
	}
	writeData(w, out)
}

func (s *Server) handleValidatorProposedBlocks(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT b.height, b.block_time, b.num_txs, b.total_gas_used, b.size_bytes
		  FROM blocks b
		  JOIN validators v ON v.cons_addr = b.proposer_addr
		 WHERE v.operator_addr = $1
		 ORDER BY b.height DESC LIMIT $2`, op, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var h, gu int64
		var n, sz int
		var t time.Time
		if err := rows.Scan(&h, &t, &n, &gu, &sz); err == nil {
			out = append(out, map[string]any{
				"height": h, "time": t, "num_txs": n,
				"gas_used": gu, "size_bytes": sz,
			})
		}
	}
	writeData(w, out)
}

// handleValidatorUptimeSeries — last 200 windows of 100 blocks each, used for
// a sparkline on the validator detail page.
func (s *Server) handleValidatorUptimeSeries(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	rows, err := s.Store.Pool.Query(r.Context(), `
		WITH lim AS (
		  SELECT cons_addr FROM validators WHERE operator_addr = $1
		)
		SELECT (height / 100) * 100 AS window, count(*) FILTER (WHERE signed), count(*)
		  FROM validator_signatures vs
		  JOIN lim ON lim.cons_addr = vs.cons_addr
		 WHERE vs.height > (SELECT max(height) - 20000 FROM validator_signatures)
		 GROUP BY 1 ORDER BY 1 DESC LIMIT 200`, op)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var win, signed, total int64
		if err := rows.Scan(&win, &signed, &total); err == nil {
			pct := 0.0
			if total > 0 {
				pct = float64(signed) / float64(total) * 100
			}
			out = append(out, map[string]any{"window": win, "uptime": pct, "total": total})
		}
	}
	writeData(w, out)
}

// ---------- Token enrichments -----------------------------------------------

func (s *Server) handleTokenStats(w http.ResponseWriter, r *http.Request) {
	con := chi.URLParam(r, "contract")
	con = strings.TrimPrefix(strings.TrimPrefix(con, "0x"), "0X")
	if len(con) != 40 {
		writeErr(w, 400, "contract must be 20 bytes")
		return
	}
	b, err := hexBytes(con)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	var x24, holders24 int64
	_ = s.Store.Pool.QueryRow(r.Context(), `
		SELECT count(*), count(DISTINCT from_addr)
		  FROM token_transfers
		 WHERE contract=$1 AND block_time > now() - interval '24 hours'`, b).Scan(&x24, &holders24)
	writeData(w, map[string]any{
		"transfers_24h":      x24,
		"unique_senders_24h": holders24,
	})
}

func (s *Server) handleTokenNFTs(w http.ResponseWriter, r *http.Request) {
	con := chi.URLParam(r, "contract")
	con = strings.TrimPrefix(strings.TrimPrefix(con, "0x"), "0X")
	if len(con) != 40 {
		writeErr(w, 400, "contract must be 20 bytes")
		return
	}
	b, err := hexBytes(con)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT token_id::text, holder, balance::text, updated_height
		  FROM token_holders
		 WHERE contract=$1 AND token_id > 0 AND balance > 0
		 ORDER BY updated_height DESC LIMIT $2`, b, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var tid, bal string
		var holder []byte
		var uh int64
		if err := rows.Scan(&tid, &holder, &bal, &uh); err == nil {
			out = append(out, map[string]any{
				"token_id":       tid,
				"holder":         "0x" + bytesHex(holder),
				"balance":        bal,
				"updated_height": uh,
			})
		}
	}
	writeData(w, out)
}

// ---------- Governance enrichments ------------------------------------------

func (s *Server) handleProposalParams(w http.ResponseWriter, _ *http.Request) {
	// Static for v1 SDK defaults — these are normally read from gov module
	// params via REST, but most explorers display the active values cached.
	writeData(w, map[string]any{
		"quorum":         "0.334",
		"threshold":      "0.5",
		"veto_threshold": "0.334",
		"max_deposit":    "10000000uecy",
		"voting_period":  "2 days",
	})
}

// ---------- Verified contracts list -----------------------------------------

func (s *Server) handleVerifiedContractsList(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	q := r.URL.Query().Get("q")
	args := []any{}
	sql := `SELECT address, name, compiler_version, optimizer_enabled, optimizer_runs,
	               COALESCE(license,''), verified_at, verified_via
	          FROM verified_contracts`
	if q != "" {
		args = append(args, "%"+q+"%")
		sql += ` WHERE name ILIKE $1`
	}
	args = append(args, limit)
	sql += fmt.Sprintf(" ORDER BY verified_at DESC LIMIT $%d", len(args))
	rows, err := s.Store.Pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			addr     []byte
			name, cv string
			optEn    bool
			optRuns  *int32
			lic, via string
			t        time.Time
		)
		if err := rows.Scan(&addr, &name, &cv, &optEn, &optRuns, &lic, &t, &via); err == nil {
			row := map[string]any{
				"address":           "0x" + bytesHex(addr),
				"name":              name,
				"compiler_version":  cv,
				"optimizer_enabled": optEn,
				"license":           lic,
				"verified_at":       t,
				"verified_via":      via,
			}
			if optRuns != nil {
				row["optimizer_runs"] = *optRuns
			}
			out = append(out, row)
		}
	}
	writeData(w, out)
}

// handleVerifiedContractSource returns full source + ABI for the source viewer.
func (s *Server) handleVerifiedContractSource(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "address")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "invalid address")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT name, compiler_version, optimizer_enabled, optimizer_runs,
		       COALESCE(evm_version,''), COALESCE(license,''),
		       source::text, abi::text, COALESCE(constructor_args,''::bytea),
		       verified_at, verified_via
		  FROM verified_contracts WHERE address=$1`, b)
	var (
		name, cv string
		optEn    bool
		optRuns  *int32
		evmV     string
		lic      string
		src, abi string
		cargs    []byte
		t        time.Time
		via      string
	)
	if err := row.Scan(&name, &cv, &optEn, &optRuns, &evmV, &lic,
		&src, &abi, &cargs, &t, &via); err != nil {
		writeErr(w, 404, "not verified")
		return
	}
	out := map[string]any{
		"address":           "0x" + addr,
		"name":              name,
		"compiler_version":  cv,
		"optimizer_enabled": optEn,
		"evm_version":       evmV,
		"license":           lic,
		"source":            json.RawMessage(src),
		"abi":               json.RawMessage(abi),
		"constructor_args":  "0x" + bytesHex(cargs),
		"verified_at":       t,
		"verified_via":      via,
	}
	if optRuns != nil {
		out["optimizer_runs"] = *optRuns
	}
	writeData(w, out)
}

// ---------- Address: internal txs + CSV export ------------------------------

func (s *Server) handleAddressInternalTxs(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "invalid address")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT height, tx_hash, call_type, from_addr, to_addr,
		       value::text, COALESCE(gas_used,0), COALESCE(error,'')
		  FROM evm_internal_txs
		 WHERE from_addr=$1 OR to_addr=$1
		 ORDER BY height DESC LIMIT $2`, b, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			h, gu        int64
			hash, fr, to []byte
			ct, val, er  string
		)
		if err := rows.Scan(&h, &hash, &ct, &fr, &to, &val, &gu, &er); err == nil {
			row := map[string]any{
				"height":   h,
				"tx_hash":  "0x" + bytesHex(hash),
				"type":     ct,
				"from":     "0x" + bytesHex(fr),
				"value":    val,
				"gas_used": gu,
			}
			if len(to) > 0 {
				row["to"] = "0x" + bytesHex(to)
			}
			if er != "" {
				row["error"] = er
			}
			out = append(out, row)
		}
	}
	writeData(w, out)
}

// handleAddressExportCSV streams a CSV of the given address's transactions.
// Type can be "cosmos", "evm", or "all" (default). Newest-first up to 5,000 rows.
func (s *Server) handleAddressExportCSV(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	kind := r.URL.Query().Get("type")
	if kind == "" {
		kind = "all"
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="txs-%s.csv"`, addr))
	cw := csv.NewWriter(w)
	defer cw.Flush()
	_ = cw.Write([]string{"kind", "hash", "height", "block_time", "from", "to", "value", "status", "gas_used"})

	if kind == "cosmos" || kind == "all" {
		rows, err := s.Store.Pool.Query(r.Context(), `
			SELECT t.hash, t.height, t.block_time, t.code, t.gas_used, t.signers, t.msg_types
			  FROM cosmos_txs t
			  JOIN cosmos_messages m ON m.tx_hash = t.hash AND m.height = t.height
			 WHERE m.signer = $1
			 ORDER BY t.height DESC LIMIT 5000`, addr)
		if err == nil {
			defer rows.Close()
			seen := map[string]bool{}
			for rows.Next() {
				var (
					hash       []byte
					h, gu      int64
					t          time.Time
					code       int32
					signers    []string
					mtypes     []string
				)
				if err := rows.Scan(&hash, &h, &t, &code, &gu, &signers, &mtypes); err != nil {
					continue
				}
				hexh := "0x" + bytesHex(hash)
				if seen[hexh] {
					continue
				}
				seen[hexh] = true
				lab := "—"
				if len(mtypes) > 0 {
					lab = mtypes[0]
				}
				_ = cw.Write([]string{
					"cosmos", hexh, strconv.FormatInt(h, 10), t.UTC().Format(time.RFC3339),
					strings.Join(signers, ","), lab, "0",
					strconv.Itoa(int(code)), strconv.FormatInt(gu, 10),
				})
			}
		}
	}
	if kind == "evm" || kind == "all" {
		// EVM lookups need a 0x address.
		clean := strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
		if len(clean) == 40 {
			b, err := hexBytes(clean)
			if err == nil {
				rows, err := s.Store.Pool.Query(r.Context(), `
					SELECT hash, height, block_time, from_addr, to_addr,
					       COALESCE(value::text,'0'), status, gas_used
					  FROM evm_txs
					 WHERE from_addr=$1 OR to_addr=$1
					 ORDER BY height DESC LIMIT 5000`, b)
				if err == nil {
					defer rows.Close()
					for rows.Next() {
						var (
							hash, fr, to []byte
							h, gu        int64
							t            time.Time
							val          string
							status       int16
						)
						if err := rows.Scan(&hash, &h, &t, &fr, &to, &val, &status, &gu); err == nil {
							to0 := ""
							if len(to) > 0 {
								to0 = "0x" + bytesHex(to)
							}
							_ = cw.Write([]string{
								"evm", "0x" + bytesHex(hash),
								strconv.FormatInt(h, 10), t.UTC().Format(time.RFC3339),
								"0x" + bytesHex(fr), to0, val,
								strconv.Itoa(int(status)), strconv.FormatInt(gu, 10),
							})
						}
					}
				}
			}
		}
	}
}

// ---------- Charts -----------------------------------------------------------

func (s *Server) handleChartTPS(w http.ResponseWriter, r *http.Request) {
	rng := parseChartRange(r)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT date_trunc($1, minute) AS bucket,
		       sum(blocks)::bigint AS blocks,
		       sum(COALESCE(txs,0))::bigint AS txs,
		       sum(COALESCE(gas_used,0))::bigint AS gas_used,
		       avg(COALESCE(avg_block_interval_s,0))::float8 AS avg_interval
		  FROM mv_minute_stats
		 WHERE minute > now() - $2::interval
		 GROUP BY 1 ORDER BY 1`, rng.bucket, rng.interval)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	bucketSec := bucketSeconds(rng.bucket)
	out := []map[string]any{}
	for rows.Next() {
		var t time.Time
		var blocks, txs, gas int64
		var avgI float64
		if err := rows.Scan(&t, &blocks, &txs, &gas, &avgI); err == nil {
			tps := 0.0
			if bucketSec > 0 {
				tps = float64(txs) / float64(bucketSec)
			}
			out = append(out, map[string]any{
				"time": t, "blocks": blocks,
				"txs": txs, "gas_used": gas,
				"tps": tps, "avg_block_interval_s": avgI,
			})
		}
	}
	writeData(w, out)
}

// bucketSeconds returns the wall-clock width of a chart bucket. Used to derive
// rate metrics (TPS / blocks-per-second) without baking the range into every
// query.
func bucketSeconds(bucket string) int64 {
	switch bucket {
	case "minute":
		return 60
	case "5 minutes":
		return 300
	case "hour":
		return 3600
	case "day":
		return 86400
	}
	return 60
}

func (s *Server) handleChartGasPrice(w http.ResponseWriter, r *http.Request) {
	rng := parseChartRange(r)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT date_trunc($1, block_time) AS bucket,
		       avg(gas_price)::text, max(gas_price)::text, min(gas_price)::text,
		       count(*)::bigint
		  FROM evm_txs
		 WHERE block_time > now() - $2::interval AND gas_price IS NOT NULL
		 GROUP BY 1 ORDER BY 1`, rng.bucket, rng.interval)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var t time.Time
		var avg, max, min string
		var n int64
		if err := rows.Scan(&t, &avg, &max, &min, &n); err == nil {
			out = append(out, map[string]any{
				"time": t, "avg_wei": avg, "max_wei": max, "min_wei": min, "txs": n,
			})
		}
	}
	writeData(w, out)
}

func (s *Server) handleChartValidatorShare(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT moniker, voting_power::text
		  FROM validators
		 WHERE NOT jailed AND status='BOND_STATUS_BONDED'
		 ORDER BY voting_power DESC LIMIT 25`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var mon, vp string
		if err := rows.Scan(&mon, &vp); err == nil {
			out = append(out, map[string]any{"moniker": mon, "voting_power": vp})
		}
	}
	writeData(w, out)
}

// ---------- Improved fuzzy search -------------------------------------------

func (s *Server) handleSearchFuzzy(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeErr(w, 400, "missing q")
		return
	}
	results := []map[string]any{}

	// Numeric → block height suggestion.
	if h, err := strconv.ParseInt(q, 10, 64); err == nil && h > 0 {
		results = append(results, map[string]any{
			"kind": "block", "label": fmt.Sprintf("Block #%d", h), "href": fmt.Sprintf("/blocks/%d", h),
		})
	}

	// Validator moniker.
	mRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT operator_addr, moniker FROM validators
		 WHERE moniker ILIKE $1 LIMIT 5`, "%"+q+"%")
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var op, mon string
			if err := mRows.Scan(&op, &mon); err == nil {
				results = append(results, map[string]any{
					"kind": "validator", "label": mon, "subtitle": op,
					"href": "/validators/" + op,
				})
			}
		}
	}

	// Tokens.
	tRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT contract, name, symbol FROM tokens
		 WHERE name ILIKE $1 OR symbol ILIKE $1 LIMIT 5`, "%"+q+"%")
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var con []byte
			var name, sym string
			if err := tRows.Scan(&con, &name, &sym); err == nil {
				addr := "0x" + bytesHex(con)
				label := name
				if label == "" {
					label = sym
				}
				if label == "" {
					label = addr
				}
				results = append(results, map[string]any{
					"kind": "token", "label": label, "subtitle": addr,
					"href": "/tokens/" + addr,
				})
			}
		}
	}

	// Verified contracts by name.
	vcRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT address, name FROM verified_contracts
		 WHERE name ILIKE $1 LIMIT 5`, "%"+q+"%")
	if err == nil {
		defer vcRows.Close()
		for vcRows.Next() {
			var addr []byte
			var name string
			if err := vcRows.Scan(&addr, &name); err == nil {
				a := "0x" + bytesHex(addr)
				results = append(results, map[string]any{
					"kind": "contract", "label": name, "subtitle": a,
					"href": "/address/" + a,
				})
			}
		}
	}

	// Governance proposals by title.
	gRows, err := s.Store.Pool.Query(r.Context(), `
		SELECT proposal_id, title FROM gov_proposals
		 WHERE title ILIKE $1 LIMIT 5`, "%"+q+"%")
	if err == nil {
		defer gRows.Close()
		for gRows.Next() {
			var id int64
			var title string
			if err := gRows.Scan(&id, &title); err == nil {
				results = append(results, map[string]any{
					"kind": "proposal", "label": title,
					"subtitle": fmt.Sprintf("Proposal #%d", id),
					"href":     fmt.Sprintf("/governance/%d", id),
				})
			}
		}
	}

	// Hash prefix (>=6 chars) — search both cosmos_txs and evm_txs hash columns.
	clean := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(q, "0x"), "0X"))
	if len(clean) >= 6 && len(clean) <= 64 && isHex(clean) {
		// Use a bytea prefix scan via encode(...) ILIKE — this hits the hash idx
		// for full matches, otherwise it falls back to a sequential scan within
		// the cap we set (LIMIT 5 + recent rows).
		hRows, err := s.Store.Pool.Query(r.Context(), `
			SELECT 'cosmos'::text, hash, height FROM cosmos_txs
			 WHERE encode(hash,'hex') LIKE $1 ORDER BY height DESC LIMIT 5`,
			clean+"%")
		if err == nil {
			defer hRows.Close()
			for hRows.Next() {
				var kind string
				var hash []byte
				var h int64
				if err := hRows.Scan(&kind, &hash, &h); err == nil {
					hh := "0x" + bytesHex(hash)
					results = append(results, map[string]any{
						"kind":     "tx",
						"label":    hh,
						"subtitle": fmt.Sprintf("%s · block #%d", kind, h),
						"href":     "/tx/" + hh,
					})
				}
			}
		}
		eRows, err := s.Store.Pool.Query(r.Context(), `
			SELECT 'evm'::text, hash, height FROM evm_txs
			 WHERE encode(hash,'hex') LIKE $1 ORDER BY height DESC LIMIT 5`,
			clean+"%")
		if err == nil {
			defer eRows.Close()
			for eRows.Next() {
				var kind string
				var hash []byte
				var h int64
				if err := eRows.Scan(&kind, &hash, &h); err == nil {
					hh := "0x" + bytesHex(hash)
					results = append(results, map[string]any{
						"kind":     "tx",
						"label":    hh,
						"subtitle": fmt.Sprintf("%s · block #%d", kind, h),
						"href":     "/tx/" + hh,
					})
				}
			}
		}
	}

	writeData(w, results)
}

func isHex(s string) bool {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// dedupSignersAPI dedups while preserving order. Lives here so handlers_more
// stays self-contained.
func dedupSignersAPI(in []string) []string {
	if len(in) <= 1 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := in[:0]
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
