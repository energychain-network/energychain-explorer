package rest

import (
	"net/http"
	"strings"
	"time"
)

// chartRange describes a (?range=) selection on the charts endpoints. The
// interval is fed verbatim to a `now() - interval $1` clause; the bucket name
// is consumed by date_trunc().
//
// Defaults to 6h to keep the existing /charts/* responses backward-compatible
// with the old single-shape clients.
type chartRange struct {
	interval string // e.g. "6 hours"
	bucket   string // e.g. "minute"
	points   int    // expected number of points (used for sanity log/limit)
}

func parseChartRange(r *http.Request) chartRange {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("range"))) {
	case "1h":
		return chartRange{interval: "1 hour", bucket: "minute", points: 60}
	case "24h", "1d":
		return chartRange{interval: "24 hours", bucket: "5 minutes", points: 288}
	case "7d":
		return chartRange{interval: "7 days", bucket: "hour", points: 168}
	default: // "6h" or unknown → keep legacy default
		return chartRange{interval: "6 hours", bucket: "minute", points: 360}
	}
}

// handleChartBlocksPerMin: blocks/minute over the requested range.
// Uses mv_minute_stats so it's effectively free.
func (s *Server) handleChartBlocksPerMin(w http.ResponseWriter, r *http.Request) {
	rng := parseChartRange(r)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT date_trunc($1, minute) AS bucket,
		       sum(blocks)::bigint AS blocks,
		       sum(txs)::bigint    AS txs,
		       avg(avg_block_interval_s)::float8 AS avg_interval_s
		  FROM mv_minute_stats
		 WHERE minute > now() - $2::interval
		 GROUP BY 1 ORDER BY 1`, rng.bucket, rng.interval)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var t time.Time
		var blocks, txs int64
		var avgI float64
		if err := rows.Scan(&t, &blocks, &txs, &avgI); err == nil {
			out = append(out, map[string]any{
				"time": t, "blocks": blocks, "txs": txs,
				"avg_interval_s": avgI,
			})
		}
	}
	writeData(w, out)
}

// handleChartGasPerBlock: per-bucket gas-used distribution (avg/min/max/p95).
// Used as a "scatter" on the charts page to spot heavy blocks.
func (s *Server) handleChartGasPerBlock(w http.ResponseWriter, r *http.Request) {
	rng := parseChartRange(r)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT date_trunc($1, block_time) AS bucket,
		       avg(total_gas_used)::bigint AS avg_gas,
		       max(total_gas_used)::bigint AS max_gas,
		       min(total_gas_used)::bigint AS min_gas,
		       percentile_disc(0.95) WITHIN GROUP (ORDER BY total_gas_used)::bigint AS p95_gas,
		       count(*)::bigint AS blocks
		  FROM blocks
		 WHERE block_time > now() - $2::interval
		 GROUP BY 1 ORDER BY 1`, rng.bucket, rng.interval)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var t time.Time
		var avgG, maxG, minG, p95, blocks int64
		if err := rows.Scan(&t, &avgG, &maxG, &minG, &p95, &blocks); err == nil {
			out = append(out, map[string]any{
				"time":    t,
				"avg_gas": avgG,
				"max_gas": maxG,
				"min_gas": minG,
				"p95_gas": p95,
				"blocks":  blocks,
			})
		}
	}
	writeData(w, out)
}

// handleChartActiveAddresses: distinct from_addrs per bucket. Useful as a
// proxy for "active addresses". Cosmos signers + EVM from_addrs are unioned.
func (s *Server) handleChartActiveAddresses(w http.ResponseWriter, r *http.Request) {
	rng := parseChartRange(r)
	rows, err := s.Store.Pool.Query(r.Context(), `
		WITH evm AS (
		  SELECT date_trunc($1, block_time) AS bucket, from_addr::text AS who
		    FROM evm_txs
		   WHERE block_time > now() - $2::interval
		),
		cos AS (
		  SELECT date_trunc($1, block_time) AS bucket, unnest(signers) AS who
		    FROM cosmos_txs
		   WHERE block_time > now() - $2::interval
		)
		SELECT bucket, count(DISTINCT who)::bigint
		  FROM (SELECT * FROM evm UNION ALL SELECT * FROM cos) u
		 GROUP BY bucket ORDER BY bucket`, rng.bucket, rng.interval)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var t time.Time
		var n int64
		if err := rows.Scan(&t, &n); err == nil {
			out = append(out, map[string]any{"time": t, "active_addresses": n})
		}
	}
	writeData(w, out)
}
