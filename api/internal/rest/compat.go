// compat.go provides a thin Blockscout-v2 + Cosmos-REST compatibility layer
// so popular tooling (etherscan-likes, cosmos wallets, ping.pub plugins) can
// point at this explorer without code changes. Only the most-used endpoints
// are stubbed; we re-shape from PostgreSQL to keep parity with our native
// schema rather than running a second indexing path.
package rest

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"energychain/explorer/api/internal/store"
)

func (s *Server) mountCompat(r chi.Router) {
	// ---- Blockscout v2 (subset) -------------------------------------------
	r.Route("/api/v2", func(r chi.Router) {
		r.Get("/stats", s.bsStats)
		r.Get("/blocks", s.bsBlocks)
		r.Get("/blocks/{number}", s.bsBlockDetail)
		r.Get("/transactions", s.bsTxs)
		r.Get("/transactions/{hash}", s.bsTxDetail)
		r.Get("/transactions/{hash}/internal-transactions", s.bsTxInternalTxs)
		r.Get("/transactions/{hash}/logs", s.bsTxLogs)
		r.Get("/transactions/{hash}/token-transfers", s.bsTxTokenTransfers)
		r.Get("/addresses/{addr}", s.bsAddress)
		r.Get("/addresses/{addr}/transactions", s.bsAddressTxs)
		r.Get("/addresses/{addr}/token-transfers", s.bsAddressTokenTransfers)
		r.Get("/addresses/{addr}/token-balances", s.bsAddressTokenBalances)
		r.Get("/tokens", s.bsTokens)
		r.Get("/tokens/{contract}", s.bsTokenDetail)
		r.Get("/main-page/blocks", s.bsBlocks)
		r.Get("/main-page/transactions", s.bsTxs)
		r.Get("/charts/transactions", s.bsChartTxs)
		r.Get("/search", s.bsSearch)
	})

	// ---- Cosmos REST (subset) ---------------------------------------------
	// All routes are mounted at the root so the canonical
	//   /cosmos/<module>/v1beta1/...
	// paths line up with what the SDK exposes (and what wallets / ping.pub
	// plugins expect). Tendermint endpoints live under /cosmos/base/...
	r.Get("/cosmos/base/tendermint/v1beta1/blocks/latest", s.cosmosLatestBlock)
	r.Get("/cosmos/base/tendermint/v1beta1/blocks/{height}", s.cosmosBlock)
	r.Get("/cosmos/tx/v1beta1/txs/{hash}", s.cosmosTx)
	r.Get("/cosmos/staking/v1beta1/validators", s.cosmosValidators)
	r.Get("/cosmos/staking/v1beta1/validators/{operator}", s.cosmosValidator)
	r.Get("/cosmos/staking/v1beta1/pool", s.cosmosStakingPool)
	r.Get("/cosmos/bank/v1beta1/balances/{address}", s.cosmosBankBalances)
	r.Get("/cosmos/bank/v1beta1/supply", s.cosmosBankSupply)
	r.Get("/cosmos/auth/v1beta1/accounts/{address}", s.cosmosAuthAccount)
	r.Get("/cosmos/gov/v1beta1/proposals", s.cosmosGovProposals)
	r.Get("/cosmos/gov/v1beta1/proposals/{id}", s.cosmosGovProposal)
	r.Get("/cosmos/distribution/v1beta1/community_pool", s.cosmosCommunityPool)
	r.Get("/cosmos/slashing/v1beta1/signing_infos", s.cosmosSigningInfos)
}

// ---- Blockscout v2 ----------------------------------------------------------

func (s *Server) bsStats(w http.ResponseWriter, r *http.Request) {
	o, err := s.Store.Overview(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"total_blocks":               strconv.FormatInt(o.LatestHeight, 10),
		"total_transactions":         strconv.FormatInt(o.CosmosTxs24h+o.EVMTxs24h, 10),
		"average_block_time":         floatOr(o.AvgBlockIntervalS, 0) * 1000,
		"network_utilization_percentage": 0,
		"market_cap":                 "0",
		"static_gas_price":           nil,
		"transactions_today":         strconv.FormatInt(o.EVMTxs24h, 10),
	})
}

func (s *Server) bsBlocks(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("items_count"), 25)
	rows, err := s.Store.LatestBlocks(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		items = append(items, map[string]any{
			"height":         b.Height,
			"hash":           b.Hash,
			"timestamp":      b.Time,
			"transactions_count": b.NumTxs,
			"gas_used":       strconv.FormatInt(b.GasUsed, 10),
			"size":           b.SizeBytes,
			"miner": map[string]any{
				"hash": b.ProposerOperator,
				"name": b.ProposerMoniker,
			},
		})
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) bsBlockDetail(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(chi.URLParam(r, "number"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid block number")
		return
	}
	bd, err := s.Store.BlockByHeight(r.Context(), n)
	if err != nil {
		writeErr(w, 404, "block not found")
		return
	}
	writeJSON(w, 200, map[string]any{
		"height":             bd.Height,
		"hash":               bd.Hash,
		"parent_hash":        bd.ParentHash,
		"timestamp":          bd.Time,
		"transactions_count": bd.NumTxs,
		"gas_used":           strconv.FormatInt(bd.GasUsed, 10),
		"size":               bd.SizeBytes,
		"miner": map[string]any{
			"hash": bd.ProposerOperator, "name": bd.ProposerMoniker,
		},
	})
}

func (s *Server) bsTxs(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("items_count"), 25)
	out, err := s.Store.LatestEVMTxs(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(out))
	for _, t := range out {
		items = append(items, bsEVMTxJSON(t.Hash, t.From, t.To, t.Value, t.Status, t.GasUsed, t.Height, t.Time.Unix()))
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) bsTxDetail(w http.ResponseWriter, r *http.Request) {
	hash := strings.TrimSpace(chi.URLParam(r, "hash"))
	hash = strings.TrimPrefix(strings.TrimPrefix(hash, "0x"), "0X")
	if len(hash) != 64 {
		writeErr(w, 400, "tx hash must be 32 bytes")
		return
	}
	b, err := hexBytes(hash)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	if d, err := s.Store.EVMTxByHash(r.Context(), b); err == nil {
		writeJSON(w, 200, bsEVMTxDetailJSON(d))
		return
	}
	if d, err := s.Store.CosmosTxByHash(r.Context(), b); err == nil {
		writeJSON(w, 200, map[string]any{
			"hash":      d.Hash,
			"block":     d.Height,
			"timestamp": d.Time.Unix(),
			"status":    boolStatus(d.Code == 0),
			"gas_used":  strconv.FormatInt(d.GasUsed, 10),
			"raw_log":   d.RawLog,
			"messages":  d.Messages,
			"kind":      "cosmos",
		})
		return
	}
	writeErr(w, 404, "tx not found")
}

func (s *Server) bsAddress(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	o, err := s.Store.LookupAddress(r.Context(), addr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"hash":           o.EVMAddress,
		"is_contract":    o.Type == "contract",
		"is_verified":    false,
		"coin_balance":   "0",
		"transactions_count": o.EVMTxCount,
		"token_transfers_count": o.TokenTransfersCount,
		"name": o.IdentityRole,
	})
}

func (s *Server) bsAddressTxs(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := atoiDefault(r.URL.Query().Get("items_count"), 25)
	out, err := s.Store.AddressEVMTxs(r.Context(), b, cursor, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items := make([]map[string]any, 0, len(out.Items))
	for _, t := range out.Items {
		items = append(items, bsEVMTxJSON(t.Hash, t.From, t.To, t.Value, t.Status, t.GasUsed, t.Height, t.Time.Unix()))
	}
	writeJSON(w, 200, map[string]any{"items": items, "next_page_params": map[string]any{"cursor": out.NextCursor}})
}

func (s *Server) bsAddressTokenTransfers(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := atoiDefault(r.URL.Query().Get("items_count"), 25)
	out, err := s.Store.AddressTokenTransfers(r.Context(), b, cursor, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": out.Items, "next_page_params": map[string]any{"cursor": out.NextCursor}})
}

func (s *Server) bsTxInternalTxs(w http.ResponseWriter, r *http.Request) {
	d := s.txDetailFromHash(w, r)
	if d == nil {
		return
	}
	writeJSON(w, 200, map[string]any{"items": d.InternalTxs})
}

func (s *Server) bsTxLogs(w http.ResponseWriter, r *http.Request) {
	d := s.txDetailFromHash(w, r)
	if d == nil {
		return
	}
	writeJSON(w, 200, map[string]any{"items": d.Logs})
}

func (s *Server) bsTxTokenTransfers(w http.ResponseWriter, r *http.Request) {
	d := s.txDetailFromHash(w, r)
	if d == nil {
		return
	}
	writeJSON(w, 200, map[string]any{"items": d.TokenTransfers})
}

func (s *Server) txDetailFromHash(w http.ResponseWriter, r *http.Request) *store.EVMTxDetail {
	hash := strings.TrimSpace(chi.URLParam(r, "hash"))
	hash = strings.TrimPrefix(strings.TrimPrefix(hash, "0x"), "0X")
	if len(hash) != 64 {
		writeErr(w, 400, "tx hash must be 32 bytes")
		return nil
	}
	b, err := hexBytes(hash)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return nil
	}
	d, err := s.Store.EVMTxByHash(r.Context(), b)
	if err != nil {
		writeErr(w, 404, "tx not found")
		return nil
	}
	return d
}

func (s *Server) bsAddressTokenBalances(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	o, err := s.Store.LookupAddress(r.Context(), addr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, o.TokenHoldings)
}

func (s *Server) bsTokens(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("items_count"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT contract, type, COALESCE(name,''), COALESCE(symbol,''),
		       decimals, COALESCE(total_supply::text,'0'), holders
		  FROM tokens ORDER BY holders DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var (
			con               []byte
			ttype, name, sym  string
			dec               *int16
			supply            string
			holders           int64
		)
		if err := rows.Scan(&con, &ttype, &name, &sym, &dec, &supply, &holders); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		row := map[string]any{
			"address":      "0x" + bytesToHexStr(con),
			"type":         ttype,
			"name":         name,
			"symbol":       sym,
			"total_supply": supply,
			"holders":      holders,
		}
		if dec != nil {
			row["decimals"] = *dec
		}
		items = append(items, row)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) bsTokenDetail(w http.ResponseWriter, r *http.Request) {
	con := strings.TrimSpace(chi.URLParam(r, "contract"))
	con = strings.TrimPrefix(strings.TrimPrefix(con, "0x"), "0X")
	if len(con) != 40 {
		writeErr(w, 400, "contract must be 20 bytes")
		return
	}
	b, err := hexBytes(con)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT contract, type, COALESCE(name,''), COALESCE(symbol,''),
		       decimals, COALESCE(total_supply::text,'0'), holders
		  FROM tokens WHERE contract=$1`, b)
	var (
		bs                []byte
		ttype, name, sym  string
		dec               *int16
		supply            string
		holders           int64
	)
	if err := row.Scan(&bs, &ttype, &name, &sym, &dec, &supply, &holders); err != nil {
		writeErr(w, 404, "token not found")
		return
	}
	out := map[string]any{
		"address":      "0x" + bytesToHexStr(bs),
		"type":         ttype,
		"name":         name,
		"symbol":       sym,
		"total_supply": supply,
		"holders":      holders,
	}
	if dec != nil {
		out["decimals"] = *dec
	}
	writeJSON(w, 200, out)
}

func (s *Server) bsChartTxs(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT minute, blocks, txs
		  FROM mv_minute_stats
		 WHERE minute > now() - interval '24 hours'
		 ORDER BY minute`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var (
			minute interface{}
			blocks int64
			txs    *int64
		)
		if err := rows.Scan(&minute, &blocks, &txs); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		t := int64(0)
		if txs != nil {
			t = *txs
		}
		items = append(items, map[string]any{
			"date":              minute,
			"transaction_count": t,
			"blocks":            blocks,
		})
	}
	writeJSON(w, 200, map[string]any{"chart_data": items})
}

func (s *Server) bsSearch(w http.ResponseWriter, r *http.Request) {
	// re-use native search but rewrap
	r.URL.RawQuery = "q=" + r.URL.Query().Get("q")
	s.handleSearch(w, r)
}

// ---- Cosmos REST ------------------------------------------------------------

func (s *Server) cosmosLatestBlock(w http.ResponseWriter, r *http.Request) {
	o, err := s.Store.Overview(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	bd, err := s.Store.BlockByHeight(r.Context(), o.LatestHeight)
	if err != nil {
		writeErr(w, 404, "no block")
		return
	}
	writeJSON(w, 200, cosmosBlockJSON(bd, s.Cfg.ChainID))
}

func (s *Server) cosmosBlock(w http.ResponseWriter, r *http.Request) {
	h, err := strconv.ParseInt(chi.URLParam(r, "height"), 10, 64)
	if err != nil {
		writeErr(w, 400, "bad height")
		return
	}
	bd, err := s.Store.BlockByHeight(r.Context(), h)
	if err != nil {
		writeErr(w, 404, "block not found")
		return
	}
	writeJSON(w, 200, cosmosBlockJSON(bd, s.Cfg.ChainID))
}

func (s *Server) cosmosTx(w http.ResponseWriter, r *http.Request) {
	hash := strings.TrimSpace(chi.URLParam(r, "hash"))
	hash = strings.TrimPrefix(strings.TrimPrefix(hash, "0x"), "0X")
	if len(hash) != 64 {
		writeErr(w, 400, "hash must be 32 bytes")
		return
	}
	b, err := hexBytes(hash)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	d, err := s.Store.CosmosTxByHash(r.Context(), b)
	if err != nil {
		writeErr(w, 404, "tx not found")
		return
	}
	writeJSON(w, 200, map[string]any{
		"tx_response": map[string]any{
			"height":    d.Height,
			"txhash":    strings.ToUpper(strings.TrimPrefix(d.Hash, "0x")),
			"code":      d.Code,
			"raw_log":   d.RawLog,
			"gas_used":  d.GasUsed,
			"gas_wanted": d.GasWanted,
			"timestamp": d.Time,
			"events":    d.Events,
		},
		"tx": map[string]any{
			"body": map[string]any{"messages": d.Messages, "memo": d.Memo},
		},
	})
}

func (s *Server) cosmosValidators(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.Validators(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(v))
	for _, x := range v {
		out = append(out, map[string]any{
			"operator_address":  x.OperatorAddr,
			"consensus_pubkey":  nil,
			"jailed":            x.Jailed,
			"status":            x.Status,
			"tokens":            x.VotingPower,
			"delegator_shares":  x.VotingPower,
			"description": map[string]any{
				"moniker": x.Moniker, "identity": x.Identity, "website": x.Website, "details": x.Details,
			},
			"commission": map[string]any{
				"commission_rates": map[string]any{"rate": x.CommissionRate},
			},
		})
	}
	writeJSON(w, 200, map[string]any{"validators": out, "pagination": map[string]any{"total": strconv.Itoa(len(out))}})
}

func (s *Server) cosmosValidator(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT operator_addr, COALESCE(moniker,''), COALESCE(identity,''),
		       COALESCE(website,''), COALESCE(details,''),
		       status, jailed, voting_power::text, commission_rate
		  FROM validators WHERE operator_addr=$1`, op)
	var (
		v    store.Validator
		rate float64
	)
	if err := row.Scan(&v.OperatorAddr, &v.Moniker, &v.Identity, &v.Website,
		&v.Details, &v.Status, &v.Jailed, &v.VotingPower, &rate); err != nil {
		writeErr(w, 404, "validator not found")
		return
	}
	v.CommissionRate = rate
	writeJSON(w, 200, map[string]any{
		"validator": map[string]any{
			"operator_address": v.OperatorAddr,
			"jailed":           v.Jailed,
			"status":           v.Status,
			"tokens":           v.VotingPower,
			"description": map[string]any{
				"moniker": v.Moniker, "identity": v.Identity,
				"website": v.Website, "details": v.Details,
			},
			"commission": map[string]any{
				"commission_rates": map[string]any{"rate": rate},
			},
		},
	})
}

func (s *Server) cosmosStakingPool(w http.ResponseWriter, r *http.Request) {
	var bonded, notBonded *string
	_ = s.Store.Pool.QueryRow(r.Context(), `
		SELECT sum(voting_power)::text FROM validators WHERE status='BOND_STATUS_BONDED'`).Scan(&bonded)
	_ = s.Store.Pool.QueryRow(r.Context(), `
		SELECT sum(voting_power)::text FROM validators WHERE status<>'BOND_STATUS_BONDED'`).Scan(&notBonded)
	writeJSON(w, 200, map[string]any{
		"pool": map[string]any{
			"bonded_tokens":     strDeref(bonded, "0"),
			"not_bonded_tokens": strDeref(notBonded, "0"),
		},
	})
}

func (s *Server) cosmosBankBalances(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "address")
	rows, err := s.Store.Pool.Query(r.Context(),
		`SELECT denom, amount::text FROM account_balances WHERE address=$1`, addr)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	bals := []map[string]any{}
	for rows.Next() {
		var d, a string
		if err := rows.Scan(&d, &a); err == nil {
			bals = append(bals, map[string]any{"denom": d, "amount": a})
		}
	}
	writeJSON(w, 200, map[string]any{"balances": bals, "pagination": map[string]any{"total": strconv.Itoa(len(bals))}})
}

func (s *Server) cosmosBankSupply(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(),
		`SELECT denom, sum(amount)::text FROM account_balances GROUP BY denom`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var d, a string
		if err := rows.Scan(&d, &a); err == nil {
			out = append(out, map[string]any{"denom": d, "amount": a})
		}
	}
	writeJSON(w, 200, map[string]any{"supply": out})
}

func (s *Server) cosmosAuthAccount(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "address")
	writeJSON(w, 200, map[string]any{
		"account": map[string]any{
			"@type":   "/cosmos.auth.v1beta1.BaseAccount",
			"address": addr,
		},
	})
}

func (s *Server) cosmosGovProposals(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT proposal_id, status, COALESCE(title,''), COALESCE(summary,''),
		       COALESCE(proposer,''), submit_time, voting_end,
		       yes::text, no::text, abstain::text, no_with_veto::text
		  FROM gov_proposals ORDER BY proposal_id DESC LIMIT 100`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var (
			id                              int64
			status, title, summary, proposer string
			submit, vend                    *time.Time
			y, n, a, v                      string
		)
		if err := rows.Scan(&id, &status, &title, &summary, &proposer, &submit, &vend, &y, &n, &a, &v); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		items = append(items, map[string]any{
			"proposal_id":     strconv.FormatInt(id, 10),
			"status":          status,
			"proposer":        proposer,
			"submit_time":     submit,
			"voting_end_time": vend,
			"final_tally_result": map[string]any{
				"yes": y, "no": n, "abstain": a, "no_with_veto": v,
			},
			"messages": []any{},
			"metadata": map[string]any{"title": title, "summary": summary},
		})
	}
	writeJSON(w, 200, map[string]any{"proposals": items, "pagination": map[string]any{"total": strconv.Itoa(len(items))}})
}

func (s *Server) cosmosGovProposal(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT proposal_id, status, COALESCE(title,''), COALESCE(summary,''),
		       COALESCE(proposer,''), submit_time, voting_end,
		       yes::text, no::text, abstain::text, no_with_veto::text
		  FROM gov_proposals WHERE proposal_id=$1`, id)
	var (
		pid                              int64
		status, title, summary, proposer string
		submit, vend                    *time.Time
		y, n, a, v                      string
	)
	if err := row.Scan(&pid, &status, &title, &summary, &proposer, &submit, &vend, &y, &n, &a, &v); err != nil {
		writeErr(w, 404, "proposal not found")
		return
	}
	writeJSON(w, 200, map[string]any{
		"proposal": map[string]any{
			"proposal_id":     strconv.FormatInt(pid, 10),
			"status":          status,
			"proposer":        proposer,
			"submit_time":     submit,
			"voting_end_time": vend,
			"final_tally_result": map[string]any{
				"yes": y, "no": n, "abstain": a, "no_with_veto": v,
			},
			"metadata": map[string]any{"title": title, "summary": summary},
		},
	})
}

func (s *Server) cosmosCommunityPool(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"pool": []any{}})
}

func (s *Server) cosmosSigningInfos(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT cons_addr, jailed FROM validators ORDER BY voting_power DESC`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			addr   []byte
			jailed bool
		)
		if err := rows.Scan(&addr, &jailed); err == nil {
			out = append(out, map[string]any{
				"address":              "0x" + bytesToHexStr(addr),
				"missed_blocks_counter": "0",
				"jailed_until":         nil,
				"tombstoned":           false,
				"index_offset":         "0",
				"start_height":         "1",
				"jailed":               jailed,
			})
		}
	}
	writeJSON(w, 200, map[string]any{"info": out})
}

func strDeref(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

func bytesToHexStr(b []byte) string {
	const h = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = h[c>>4]
		out[i*2+1] = h[c&0x0f]
	}
	return string(out)
}

// ---- shared shape helpers ---------------------------------------------------

func bsEVMTxJSON(hash, from, to, value string, status int, gasUsed, height, ts int64) map[string]any {
	return map[string]any{
		"hash":      hash,
		"from":      map[string]any{"hash": from},
		"to":        map[string]any{"hash": to},
		"value":     value,
		"status":    boolStatus(status == 1),
		"gas_used":  strconv.FormatInt(gasUsed, 10),
		"block":     height,
		"timestamp": ts,
		"kind":      "evm",
	}
}

func bsEVMTxDetailJSON(d *store.EVMTxDetail) map[string]any {
	return map[string]any{
		"hash":      d.Hash,
		"from":      map[string]any{"hash": d.From},
		"to":        map[string]any{"hash": d.To},
		"value":     d.Value,
		"status":    boolStatus(d.Status == 1),
		"gas_used":  strconv.FormatInt(d.GasUsed, 10),
		"gas_limit": strconv.FormatInt(d.GasLimit, 10),
		"gas_price": d.GasPrice,
		"nonce":     d.Nonce,
		"input":     d.Input,
		"method":    d.MethodID,
		"block":     d.Height,
		"timestamp": d.Time.Unix(),
		"logs":      d.Logs,
		"token_transfers": d.TokenTransfers,
		"contract_address": d.ContractAddress,
	}
}

func cosmosBlockJSON(bd *store.BlockDetail, chainID string) map[string]any {
	return map[string]any{
		"block_id": map[string]any{"hash": strings.ToUpper(strings.TrimPrefix(bd.Hash, "0x"))},
		"block": map[string]any{
			"header": map[string]any{
				"chain_id":  chainID,
				"height":    strconv.FormatInt(bd.Height, 10),
				"time":      bd.Time,
				"app_hash":  strings.ToUpper(strings.TrimPrefix(bd.AppHash, "0x")),
				"last_block_id": map[string]any{"hash": strings.ToUpper(strings.TrimPrefix(bd.ParentHash, "0x"))},
				"proposer_address": bd.ProposerOperator,
			},
		},
	}
}

func boolStatus(ok bool) string {
	if ok {
		return "ok"
	}
	return "error"
}

func floatOr(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

