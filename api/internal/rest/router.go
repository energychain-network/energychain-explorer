// Package rest wires up the HTTP routes.
//
// URL conventions:
//   /api/v1/...                      native explorer API (canonical, used by web)
//   /api/v2/...                      partial Blockscout v2 compat (third-party tools)
//   /cosmos/...                      partial Cosmos REST proxy convention
//
// All native routes return JSON with `data` + `meta` envelopes. Cursor pagination
// is always preferred over OFFSET to keep deep pages fast.
package rest

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"energychain/explorer/api/internal/cache"
	"energychain/explorer/api/internal/config"
	apimetrics "energychain/explorer/api/internal/metrics"
	mw "energychain/explorer/api/internal/middleware"
	"energychain/explorer/api/internal/store"
)

type Server struct {
	Cfg   *config.Config
	Store *store.Store
	Cache *cache.Cache
}

func (s *Server) Mount(r chi.Router) {
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Heartbeat("/health"))
	r.Use(mw.CORS(s.Cfg.CORSAllowedHost))
	r.Use(mw.APIKey(s.Cfg.APIKeys))
	r.Use(mw.TieredRateLimit(s.Cfg.RateLimitRPS, s.Cfg.RateLimitAuthRPS))
	r.Use(mw.RequestTimer())
	r.Use(apimetrics.Instrument)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/overview", s.handleOverview)
		r.Get("/chain", s.handleChainInfo)

		r.Get("/blocks", s.handleBlocks)
		r.Get("/blocks/{height}", s.handleBlockDetail)
		r.Get("/blocks/{height}/txs", s.handleBlockTxs)
		r.Get("/blocks/{height}/signers", s.handleBlockSigners)
		r.Get("/blocks/{height}/events", s.handleBlockEvents)

		r.Get("/txs/cosmos", s.handleCosmosTxs)
		r.Get("/txs/evm", s.handleEVMTxs)
		r.Get("/txs/{hash}", s.handleTxByHash) // auto detects kind by length

		r.Get("/address/{addr}", s.handleAddress)
		r.Get("/address/{addr}/cosmos-txs", s.handleAddressCosmosTxs)
		r.Get("/address/{addr}/evm-txs", s.handleAddressEVMTxs)
		r.Get("/address/{addr}/token-transfers", s.handleAddressTokenTransfers)
		r.Get("/address/{addr}/internal-txs", s.handleAddressInternalTxs)
		r.Get("/address/{addr}/export.csv", s.handleAddressExportCSV)

		r.Get("/validators", s.handleValidators)
		r.Get("/validators/{operator}", s.handleValidatorDetail)
		r.Get("/validators/{operator}/missed", s.handleValidatorMissed)
		r.Get("/validators/{operator}/proposed", s.handleValidatorProposedBlocks)
		r.Get("/validators/{operator}/uptime", s.handleValidatorUptimeSeries)

		r.Get("/governance/proposals", s.handleProposals)
		r.Get("/governance/proposals/{id}", s.handleProposalDetail)
		r.Get("/governance/params", s.handleProposalParams)

		r.Get("/staking/delegations/{delegator}", s.handleDelegations)
		r.Get("/staking/validator/{operator}/delegations", s.handleValidatorDelegations)

		r.Get("/ibc/transfers", s.handleIBCTransfers)
		r.Get("/ibc/channels", s.handleIBCChannels)

		r.Get("/tokens", s.handleTokens)
		r.Get("/tokens/{contract}", s.handleTokenDetail)
		r.Get("/tokens/{contract}/holders", s.handleTokenHolders)
		r.Get("/tokens/{contract}/transfers", s.handleTokenTransfers)
		r.Get("/tokens/{contract}/stats", s.handleTokenStats)
		r.Get("/tokens/{contract}/nfts", s.handleTokenNFTs)

		r.Post("/verify", s.handleVerifySubmit)
		r.Get("/verify/{address}", s.handleVerifyStatus)
		r.Get("/contracts/verified", s.handleVerifiedContractsList)
		r.Get("/contracts/{address}/source", s.handleVerifiedContractSource)

		r.Get("/charts/tps", s.handleChartTPS)
		r.Get("/charts/gas-price", s.handleChartGasPrice)
		r.Get("/charts/validator-share", s.handleChartValidatorShare)
		r.Get("/charts/blocks-per-min", s.handleChartBlocksPerMin)
		r.Get("/charts/gas-per-block", s.handleChartGasPerBlock)
		r.Get("/charts/active-addresses", s.handleChartActiveAddresses)

		r.Get("/energy/records", s.handleEnergyRecords)
		r.Get("/energy/batches", s.handleEnergyBatches)

		r.Get("/oracle/feeds", s.handleOracleFeeds)
		r.Get("/identity", s.handleIdentityList)
		r.Get("/audit", s.handleAuditList)

		r.Get("/search", s.handleSearch)
		r.Get("/search/fuzzy", s.handleSearchFuzzy)
	})

	s.mountCompat(r)
}

// ----- responses -------------------------------------------------------------

type envelope struct {
	Data any `json:"data"`
	Meta any `json:"meta,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
func writeData(w http.ResponseWriter, v any) { writeJSON(w, 200, envelope{Data: v}) }
func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// ----- handlers --------------------------------------------------------------

func (s *Server) handleChainInfo(w http.ResponseWriter, _ *http.Request) {
	writeData(w, map[string]any{
		"chain_id":       s.Cfg.ChainID,
		"bech32_prefix":  s.Cfg.Bech32Prefix,
		"native_denom":   s.Cfg.NativeDenom,
		"native_decimal": s.Cfg.NativeDecimal,
		"evm_chain_id":   s.Cfg.EVMChainID,
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	o, err := cache.GetOrSet(r.Context(), s.Cache, "overview", func(ctx context.Context) (store.Overview, error) {
		return s.Store.Overview(ctx)
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=2, stale-while-revalidate=10")
	writeData(w, o)
}

func (s *Server) handleBlocks(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.LatestBlocks(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleBlockDetail(w http.ResponseWriter, r *http.Request) {
	hStr := chi.URLParam(r, "height")
	h, err := strconv.ParseInt(hStr, 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid height")
		return
	}
	bd, err := s.Store.BlockByHeight(r.Context(), h)
	if err != nil {
		writeErr(w, 404, "block not found")
		return
	}
	writeData(w, bd)
}

func (s *Server) handleCosmosTxs(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.LatestCosmosTxs(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleEVMTxs(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.LatestEVMTxs(r.Context(), limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleTxByHash(w http.ResponseWriter, r *http.Request) {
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
	if d, err := s.Store.CosmosTxByHash(r.Context(), b); err == nil {
		writeData(w, map[string]any{"kind": "cosmos", "tx": d})
		return
	}
	if d, err := s.Store.EVMTxByHash(r.Context(), b); err == nil {
		writeData(w, map[string]any{"kind": "evm", "tx": d})
		return
	}
	writeErr(w, 404, "tx not found")
}

func (s *Server) handleAddress(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	o, err := s.Store.LookupAddress(r.Context(), addr)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeData(w, o)
}

func (s *Server) handleAddressCosmosTxs(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	cursor := r.URL.Query().Get("cursor")
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.AddressCosmosTxs(r.Context(), addr, cursor, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleAddressEVMTxs(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "evm address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.AddressEVMTxs(r.Context(), b, cursor, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleAddressTokenTransfers(w http.ResponseWriter, r *http.Request) {
	addr := chi.URLParam(r, "addr")
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "evm address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	cursor := r.URL.Query().Get("cursor")
	limit := atoiDefault(r.URL.Query().Get("limit"), 25)
	out, err := s.Store.AddressTokenTransfers(r.Context(), b, cursor, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleValidators(w http.ResponseWriter, r *http.Request) {
	out, err := cache.GetOrSet(r.Context(), s.Cache, "validators", func(ctx context.Context) ([]store.Validator, error) {
		return s.Store.Validators(ctx)
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=10")
	writeData(w, out)
}

func (s *Server) handleEnergyRecords(w http.ResponseWriter, r *http.Request) {
	cat := r.URL.Query().Get("category")
	sub := r.URL.Query().Get("submitter")
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	out, err := s.Store.EnergyRecords(r.Context(), cat, sub, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, out)
}

func (s *Server) handleEnergyBatches(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT id, encode(merkle_root,'hex'), size, submitter, height, block_time
		  FROM energy_batches ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			id, height int64
			root       string
			size       int
			sub        string
			t          time.Time
		)
		if err := rows.Scan(&id, &root, &size, &sub, &height, &t); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{
			"id":           id,
			"merkle_root":  "0x" + root,
			"size":         size,
			"submitter":    sub,
			"height":       height,
			"time":         t,
		})
	}
	writeData(w, out)
}

func (s *Server) handleOracleFeeds(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT feed_id, height, COALESCE(value::text,''), COALESCE(oracle_addr,''), updated_at
		  FROM oracle_feeds_latest ORDER BY updated_at DESC LIMIT 200`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			feed, val, oracle string
			h                 int64
			t                 time.Time
		)
		if err := rows.Scan(&feed, &h, &val, &oracle, &t); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{
			"feed_id": feed, "value": val, "oracle": oracle,
			"updated_height": h, "updated_at": t,
		})
	}
	writeData(w, out)
}

func (s *Server) handleIdentityList(w http.ResponseWriter, r *http.Request) {
	role := r.URL.Query().Get("role")
	args := []any{}
	q := `SELECT address, role, status, registered_height, registered_at FROM identity_records`
	if role != "" {
		args = append(args, role)
		q += " WHERE role = $1"
	}
	q += " ORDER BY registered_height DESC LIMIT 500"
	rows, err := s.Store.Pool.Query(r.Context(), q, args...)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			addr, role, status string
			h                  int64
			t                  time.Time
		)
		if err := rows.Scan(&addr, &role, &status, &h, &t); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{
			"address": addr, "role": role, "status": status,
			"registered_height": h, "registered_at": t,
		})
	}
	writeData(w, out)
}

func (s *Server) handleAuditList(w http.ResponseWriter, r *http.Request) {
	actor := r.URL.Query().Get("actor")
	typ := r.URL.Query().Get("type")
	q := `SELECT id, event_type, actor, height, block_time FROM audit_events WHERE 1=1`
	args := []any{}
	if actor != "" {
		args = append(args, actor)
		q += " AND actor = $1"
	}
	if typ != "" {
		args = append(args, typ)
		q += " AND event_type = $" + strconv.Itoa(len(args))
	}
	q += " ORDER BY id DESC LIMIT 200"
	rows, err := s.Store.Pool.Query(r.Context(), q, args...)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			id, h         int64
			etype, actor2 string
			t             time.Time
		)
		if err := rows.Scan(&id, &etype, &actor2, &h, &t); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{
			"id": id, "event_type": etype, "actor": actor2,
			"height": h, "time": t,
		})
	}
	writeData(w, out)
}

// handleSearch routes a single user input to whatever it matches first.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeErr(w, 400, "missing q")
		return
	}
	// Block height (numeric)?
	if h, err := strconv.ParseInt(q, 10, 64); err == nil {
		writeData(w, map[string]any{"kind": "block", "height": h})
		return
	}
	// 0x prefixed: tx hash, address, or contract.
	clean := strings.TrimPrefix(strings.TrimPrefix(q, "0x"), "0X")
	switch len(clean) {
	case 64: // 32-byte tx hash
		writeData(w, map[string]any{"kind": "tx", "hash": "0x" + clean})
		return
	case 40: // 20-byte address
		writeData(w, map[string]any{"kind": "address", "addr": "0x" + clean})
		return
	}
	// bech32 prefix?
	if strings.HasPrefix(q, s.Cfg.Bech32Prefix) {
		writeData(w, map[string]any{"kind": "address", "addr": q})
		return
	}
	if strings.HasPrefix(q, s.Cfg.Bech32Prefix+"valoper") {
		writeData(w, map[string]any{"kind": "validator", "operator": q})
		return
	}
	// fallback fuzzy
	var op string
	_ = s.Store.Pool.QueryRow(r.Context(), `SELECT operator_addr FROM validators WHERE moniker ILIKE $1 LIMIT 1`, "%"+q+"%").Scan(&op)
	if op != "" {
		writeData(w, map[string]any{"kind": "validator", "operator": op})
		return
	}
	writeErr(w, 404, "no match")
}

// ----- helpers ---------------------------------------------------------------

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func hexBytes(s string) ([]byte, error) {
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi := hexDigit(s[i*2])
		lo := hexDigit(s[i*2+1])
		if hi < 0 || lo < 0 {
			return nil, errInvalidHex
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out, nil
}
func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

var errInvalidHex = &httpError{Status: 400, Msg: "invalid hex"}

type httpError struct {
	Status int
	Msg    string
}

func (e *httpError) Error() string { return e.Msg }
