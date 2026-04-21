// handlers_extra.go provides governance / staking / ibc / token handlers that
// the new explorer pages need but are too narrow to live in the main router
// file. Keeping them here lets us add more without bloating router.go.
package rest

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// ---- validators -------------------------------------------------------------

func (s *Server) handleValidatorDetail(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT operator_addr, cons_addr, COALESCE(account_addr,''),
		       COALESCE(moniker,''), COALESCE(identity,''), COALESCE(website,''),
		       COALESCE(details,''), COALESCE(security_contact,''),
		       status, jailed, voting_power::text, commission_rate,
		       commission_max, commission_change, min_self_deleg::text,
		       updated_height
		  FROM validators WHERE operator_addr=$1`, op)
	var (
		opAddr, accAddr, mon, idt, web, det, sec, status string
		consAddr                                          []byte
		jailed                                            bool
		vp, msd                                           string
		rate, maxRate, change                             float64
		updHeight                                         int64
	)
	if err := row.Scan(&opAddr, &consAddr, &accAddr, &mon, &idt, &web, &det, &sec,
		&status, &jailed, &vp, &rate, &maxRate, &change, &msd, &updHeight); err != nil {
		writeErr(w, 404, "validator not found")
		return
	}
	// uptime over last 1k blocks
	var signed, total int64
	_ = s.Store.Pool.QueryRow(r.Context(), `
		SELECT count(*) FILTER (WHERE signed), count(*)
		  FROM validator_signatures
		 WHERE cons_addr=$1
		   AND height > (SELECT max(height)-1000 FROM validator_signatures)`,
		consAddr).Scan(&signed, &total)
	uptime := 0.0
	if total > 0 {
		uptime = float64(signed) / float64(total) * 100
	}
	writeData(w, map[string]any{
		"operator_addr":       opAddr,
		"cons_addr":           "0x" + bytesHex(consAddr),
		"account_addr":        accAddr,
		"moniker":             mon,
		"identity":            idt,
		"website":             web,
		"details":             det,
		"security_contact":    sec,
		"status":              status,
		"jailed":              jailed,
		"voting_power":        vp,
		"commission_rate":     rate,
		"commission_max":      maxRate,
		"commission_change":   change,
		"min_self_delegation": msd,
		"updated_height":      updHeight,
		"uptime_percent":      uptime,
	})
}

// ---- governance -------------------------------------------------------------

func (s *Server) handleProposals(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT proposal_id, status, COALESCE(title,''), COALESCE(summary,''),
		       COALESCE(proposer,''), submit_time, voting_end,
		       yes::text, no::text, abstain::text, no_with_veto::text,
		       total_deposit::text
		  FROM gov_proposals ORDER BY proposal_id DESC LIMIT 200`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			id                    int64
			status, title, sum    string
			proposer              string
			submit, vend          *time.Time
			y, n, a, v, dep       string
		)
		if err := rows.Scan(&id, &status, &title, &sum, &proposer, &submit, &vend,
			&y, &n, &a, &v, &dep); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, map[string]any{
			"id":              id,
			"status":          status,
			"title":           title,
			"summary":         sum,
			"proposer":        proposer,
			"submit_time":     submit,
			"voting_end_time": vend,
			"yes":             y, "no": n, "abstain": a, "no_with_veto": v,
			"total_deposit": dep,
		})
	}
	writeData(w, out)
}

func (s *Server) handleProposalDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT proposal_id, status, COALESCE(title,''), COALESCE(summary,''),
		       COALESCE(proposer,''), submit_time, voting_end,
		       yes::text, no::text, abstain::text, no_with_veto::text,
		       total_deposit::text, msgs::text
		  FROM gov_proposals WHERE proposal_id=$1`, id)
	var (
		pid                   int64
		status, title, sum    string
		proposer              string
		submit, vend          *time.Time
		y, n, a, v, dep, msgs string
	)
	if err := row.Scan(&pid, &status, &title, &sum, &proposer, &submit, &vend,
		&y, &n, &a, &v, &dep, &msgs); err != nil {
		writeErr(w, 404, "proposal not found")
		return
	}
	// votes
	vRows, _ := s.Store.Pool.Query(r.Context(), `
		SELECT voter, options::text, height
		  FROM gov_votes WHERE proposal_id=$1 ORDER BY height DESC LIMIT 200`, id)
	votes := []map[string]any{}
	if vRows != nil {
		defer vRows.Close()
		for vRows.Next() {
			var voter, opts string
			var h int64
			if err := vRows.Scan(&voter, &opts, &h); err == nil {
				votes = append(votes, map[string]any{"voter": voter, "options": opts, "height": h})
			}
		}
	}
	writeData(w, map[string]any{
		"id":              pid,
		"status":          status,
		"title":           title,
		"summary":         sum,
		"proposer":        proposer,
		"submit_time":     submit,
		"voting_end_time": vend,
		"yes":             y, "no": n, "abstain": a, "no_with_veto": v,
		"total_deposit": dep,
		"messages":      msgs,
		"votes":         votes,
	})
}

// ---- staking ----------------------------------------------------------------

func (s *Server) handleDelegations(w http.ResponseWriter, r *http.Request) {
	deleg := chi.URLParam(r, "delegator")
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT validator, amount::text, updated_height
		  FROM delegations WHERE delegator=$1 ORDER BY amount DESC`, deleg)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var val, amt string
		var h int64
		if err := rows.Scan(&val, &amt, &h); err == nil {
			out = append(out, map[string]any{"validator": val, "amount": amt, "updated_height": h})
		}
	}
	writeData(w, out)
}

func (s *Server) handleValidatorDelegations(w http.ResponseWriter, r *http.Request) {
	op := chi.URLParam(r, "operator")
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT delegator, amount::text, updated_height
		  FROM delegations WHERE validator=$1 ORDER BY amount DESC LIMIT 200`, op)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var d, amt string
		var h int64
		if err := rows.Scan(&d, &amt, &h); err == nil {
			out = append(out, map[string]any{"delegator": d, "amount": amt, "updated_height": h})
		}
	}
	writeData(w, out)
}

// ---- IBC --------------------------------------------------------------------

func (s *Server) handleIBCTransfers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT height, src_channel, src_port, dst_channel, dst_port,
		       COALESCE(sender,''), COALESCE(receiver,''),
		       COALESCE(denom,''), COALESCE(amount::text,'0'),
		       status, block_time
		  FROM ibc_transfers ORDER BY height DESC LIMIT 200`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			h               int64
			sc, sp, dc, dp  string
			sender, receiver, denom, amt, status string
			t               time.Time
		)
		if err := rows.Scan(&h, &sc, &sp, &dc, &dp, &sender, &receiver, &denom, &amt, &status, &t); err == nil {
			out = append(out, map[string]any{
				"height": h, "src_channel": sc, "src_port": sp,
				"dst_channel": dc, "dst_port": dp,
				"sender": sender, "receiver": receiver,
				"denom": denom, "amount": amt, "status": status, "time": t,
			})
		}
	}
	writeData(w, out)
}

func (s *Server) handleIBCChannels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT channel_id, port_id, state, COALESCE(counterparty_channel,''),
		       COALESCE(connection_id,''), COALESCE(client_id,''),
		       COALESCE(counterparty_chain_id,'')
		  FROM ibc_channels ORDER BY channel_id`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			ch, port, state, cpch, conn, client, cchain string
		)
		if err := rows.Scan(&ch, &port, &state, &cpch, &conn, &client, &cchain); err == nil {
			out = append(out, map[string]any{
				"channel_id": ch, "port_id": port, "state": state,
				"counterparty_channel": cpch, "connection_id": conn,
				"client_id": client, "counterparty_chain_id": cchain,
			})
		}
	}
	writeData(w, out)
}

// ---- tokens -----------------------------------------------------------------

func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT contract, type, COALESCE(name,''), COALESCE(symbol,''),
		       decimals, COALESCE(total_supply::text,'0'), holders
		  FROM tokens ORDER BY holders DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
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
			"address": "0x" + bytesHex(con), "type": ttype,
			"name": name, "symbol": sym,
			"total_supply": supply, "holders": holders,
		}
		if dec != nil {
			row["decimals"] = *dec
		}
		out = append(out, row)
	}
	writeData(w, out)
}

func (s *Server) handleTokenDetail(w http.ResponseWriter, r *http.Request) {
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
		"address": "0x" + bytesHex(bs), "type": ttype,
		"name": name, "symbol": sym,
		"total_supply": supply, "holders": holders,
	}
	if dec != nil {
		out["decimals"] = *dec
	}
	writeData(w, out)
}

func (s *Server) handleTokenHolders(w http.ResponseWriter, r *http.Request) {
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
	limit := atoiDefault(r.URL.Query().Get("limit"), 100)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT holder, balance::text, token_id::text, updated_height
		  FROM token_holders WHERE contract=$1 AND balance>0
		 ORDER BY balance DESC LIMIT $2`, b, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			h        []byte
			bal, tid string
			uh       int64
		)
		if err := rows.Scan(&h, &bal, &tid, &uh); err == nil {
			row := map[string]any{
				"holder":         "0x" + bytesHex(h),
				"balance":        bal,
				"updated_height": uh,
			}
			if tid != "0" {
				row["token_id"] = tid
			}
			out = append(out, row)
		}
	}
	writeData(w, out)
}

func (s *Server) handleTokenTransfers(w http.ResponseWriter, r *http.Request) {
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
	limit := atoiDefault(r.URL.Query().Get("limit"), 100)
	rows, err := s.Store.Pool.Query(r.Context(), `
		SELECT tx_hash, height, log_index, from_addr, to_addr,
		       amount::text, COALESCE(token_id::text,'0'), block_time
		  FROM token_transfers WHERE contract=$1
		 ORDER BY height DESC, log_index DESC LIMIT $2`, b, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			hash, fr, to []byte
			h            int64
			idx          int
			amt, tid     string
			t            time.Time
		)
		if err := rows.Scan(&hash, &h, &idx, &fr, &to, &amt, &tid, &t); err == nil {
			row := map[string]any{
				"tx_hash":   "0x" + bytesHex(hash),
				"height":    h,
				"log_index": idx,
				"from":      "0x" + bytesHex(fr),
				"to":        "0x" + bytesHex(to),
				"amount":    amt,
				"time":      t,
			}
			if tid != "0" {
				row["token_id"] = tid
			}
			out = append(out, row)
		}
	}
	writeData(w, out)
}

// bytesHex formats bytes as a lowercase hex string (no 0x prefix), matching
// the helper that already exists in store/store.go but exported here.
func bytesHex(b []byte) string {
	const h = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = h[c>>4]
		out[i*2+1] = h[c&0x0f]
	}
	return string(out)
}

func init() { _ = strconv.Itoa(0) } // keep strconv import alive when unused above
