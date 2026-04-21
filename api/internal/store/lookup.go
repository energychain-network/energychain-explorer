package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// CosmosTxDetail is the JSON wire shape for /tx/cosmos/:hash.
type CosmosTxDetail struct {
	CosmosTxSummary
	RawLog   string                  `json:"raw_log"`
	Memo     string                  `json:"memo"`
	Events   json.RawMessage         `json:"events"`
	Messages []map[string]any        `json:"messages"`
}

func (s *Store) CosmosTxByHash(ctx context.Context, hash []byte) (*CosmosTxDetail, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT hash, height, block_time, code, gas_used, gas_wanted,
		       COALESCE(fee_amount::text,'0'), COALESCE(fee_denom,''),
		       signers, msg_types, COALESCE(memo,''), COALESCE(raw_log,''), events
		  FROM cosmos_txs WHERE hash = $1`, hash)

	var (
		d        CosmosTxDetail
		h        []byte
		rawLog   string
		memo     string
		eventsJS []byte
	)
	if err := row.Scan(&h, &d.Height, &d.Time, &d.Code, &d.GasUsed, &d.GasWanted,
		&d.FeeAmount, &d.FeeDenom, &d.Signers, &d.MsgTypes, &memo, &rawLog, &eventsJS); err != nil {
		return nil, err
	}
	d.Hash = "0x" + bytesToHex(h)
	d.Memo = memo
	d.RawLog = rawLog
	d.Signers = dedupStrings(d.Signers)
	if len(eventsJS) > 0 {
		d.Events = json.RawMessage(eventsJS)
	} else {
		d.Events = json.RawMessage("[]")
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT msg_index, msg_type, COALESCE(signer,''), value
		  FROM cosmos_messages WHERE tx_hash = $1 ORDER BY msg_index`, hash)
	if err != nil {
		return &d, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			idx     int
			mtype   string
			signer  string
			valueRR []byte
		)
		if err := rows.Scan(&idx, &mtype, &signer, &valueRR); err != nil {
			return &d, err
		}
		// `value` is JSONB: emit as raw JSON so the frontend can render
		// nicely typed fields rather than receive a string.
		var v any
		if len(valueRR) > 0 {
			if err := json.Unmarshal(valueRR, &v); err != nil {
				v = string(valueRR)
			}
		}
		d.Messages = append(d.Messages, map[string]any{
			"index":  idx,
			"type":   mtype,
			"signer": signer,
			"value":  v,
		})
	}
	return &d, nil
}

// dedupStrings preserves order while collapsing exact-string duplicates.
// Used so a single-signer tx with N signatures doesn't render N times in the UI.
func dedupStrings(in []string) []string {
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

type EVMTxDetail struct {
	EVMTxSummary
	ContractAddress string                   `json:"contract_address,omitempty"`
	GasLimit        int64                    `json:"gas_limit"`
	GasPrice        string                   `json:"gas_price,omitempty"`
	Nonce           uint64                   `json:"nonce"`
	TxType          int16                    `json:"tx_type"`
	Input           string                   `json:"input"`
	MethodID        string                   `json:"method_id,omitempty"`
	Logs            []map[string]any         `json:"logs"`
	TokenTransfers  []map[string]any         `json:"token_transfers"`
	InternalTxs     []map[string]any         `json:"internal_txs"`
}

func (s *Store) EVMTxByHash(ctx context.Context, hash []byte) (*EVMTxDetail, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT hash, height, block_time, from_addr, to_addr, contract_addr,
		       COALESCE(value::text,'0'), gas_limit, gas_used,
		       COALESCE(gas_price::text,''), nonce, status, tx_type, input, method_id
		  FROM evm_txs WHERE hash = $1`, hash)

	var (
		d         EVMTxDetail
		h, fr, to []byte
		ca        []byte
		gp        string
		mid       []byte
		input     []byte
		status    int16
	)
	if err := row.Scan(&h, &d.Height, &d.Time, &fr, &to, &ca, &d.Value,
		&d.GasLimit, &d.GasUsed, &gp, &d.Nonce, &status, &d.TxType, &input, &mid); err != nil {
		return nil, err
	}
	d.Hash = "0x" + bytesToHex(h)
	d.From = "0x" + bytesToHex(fr)
	if len(to) > 0 {
		d.To = "0x" + bytesToHex(to)
	}
	if len(ca) > 0 {
		d.ContractAddress = "0x" + bytesToHex(ca)
	}
	d.Status = int(status)
	d.GasPrice = gp
	d.Input = "0x" + bytesToHex(input)
	if len(mid) > 0 {
		d.MethodID = "0x" + bytesToHex(mid)
	}

	// logs
	logRows, err := s.Pool.Query(ctx, `
		SELECT log_index, address, topic0, topic1, topic2, topic3, data
		  FROM evm_logs WHERE tx_hash = $1 ORDER BY log_index`, hash)
	if err != nil {
		return &d, err
	}
	defer logRows.Close()
	for logRows.Next() {
		var (
			idx                          int
			addr, t0, t1, t2, t3, data   []byte
		)
		if err := logRows.Scan(&idx, &addr, &t0, &t1, &t2, &t3, &data); err != nil {
			return &d, err
		}
		topics := []string{}
		for _, t := range [][]byte{t0, t1, t2, t3} {
			if len(t) > 0 {
				topics = append(topics, "0x"+bytesToHex(t))
			}
		}
		d.Logs = append(d.Logs, map[string]any{
			"index":   idx,
			"address": "0x" + bytesToHex(addr),
			"topics":  topics,
			"data":    "0x" + bytesToHex(data),
		})
	}

	// token transfers
	ttRows, err := s.Pool.Query(ctx, `
		SELECT log_index, contract, from_addr, to_addr,
		       amount::text, COALESCE(token_id::text,'')
		  FROM token_transfers WHERE tx_hash = $1 ORDER BY log_index`, hash)
	if err == nil {
		defer ttRows.Close()
		for ttRows.Next() {
			var (
				idx                  int
				con, fr2, to2        []byte
				amount, tokenID      string
			)
			if err := ttRows.Scan(&idx, &con, &fr2, &to2, &amount, &tokenID); err != nil {
				return &d, err
			}
			d.TokenTransfers = append(d.TokenTransfers, map[string]any{
				"log_index": idx,
				"contract":  "0x" + bytesToHex(con),
				"from":      "0x" + bytesToHex(fr2),
				"to":        "0x" + bytesToHex(to2),
				"amount":    amount,
				"token_id":  tokenID,
			})
		}
	}

	// internal txs
	itRows, err := s.Pool.Query(ctx, `
		SELECT trace_address, call_type, from_addr, to_addr,
		       value::text, gas, gas_used, COALESCE(error,'')
		  FROM evm_internal_txs WHERE tx_hash = $1
		 ORDER BY trace_address`, hash)
	if err == nil {
		defer itRows.Close()
		for itRows.Next() {
			var (
				path           []int32
				callType       string
				fr3, to3       []byte
				value          string
				gas, gasUsed   *int64
				errStr         string
			)
			if err := itRows.Scan(&path, &callType, &fr3, &to3, &value, &gas, &gasUsed, &errStr); err != nil {
				return &d, err
			}
			row := map[string]any{
				"trace_address": path,
				"type":          callType,
				"from":          "0x" + bytesToHex(fr3),
				"value":         value,
			}
			if len(to3) > 0 {
				row["to"] = "0x" + bytesToHex(to3)
			}
			if gas != nil {
				row["gas"] = *gas
			}
			if gasUsed != nil {
				row["gas_used"] = *gasUsed
			}
			if errStr != "" {
				row["error"] = errStr
			}
			d.InternalTxs = append(d.InternalTxs, row)
		}
	}
	return &d, nil
}

// AddressOverview unifies bech32 + 0x lookups so the frontend doesn't have to.
type AddressOverview struct {
	Address             string             `json:"address"`
	EVMAddress          string             `json:"evm_address,omitempty"`
	Type                string             `json:"type"` // eoa | contract | validator | unknown
	Balances            []map[string]any   `json:"balances"`
	TokenHoldings       []map[string]any   `json:"token_holdings"`
	CosmosTxCount       int64              `json:"cosmos_tx_count"`
	EVMTxCount          int64              `json:"evm_tx_count"`
	TokenTransfersCount int64              `json:"token_transfers_count"`
	IdentityRole        string             `json:"identity_role,omitempty"`
	IdentityStatus      string             `json:"identity_status,omitempty"`
	FirstSeen           *time.Time         `json:"first_seen,omitempty"`
	IsVerified          bool               `json:"is_verified,omitempty"`
	ContractName        string             `json:"contract_name,omitempty"`
}

// LookupAddress accepts either a bech32 string or a 0x-hex string and returns
// the unified overview. Heavy detail lists are paginated separately.
func (s *Store) LookupAddress(ctx context.Context, raw string) (*AddressOverview, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty address")
	}

	o := &AddressOverview{Address: raw, Type: "unknown"}

	if strings.HasPrefix(raw, "0x") || strings.HasPrefix(raw, "0X") {
		addr, err := hexToBytes(strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X"))
		if err != nil {
			return nil, err
		}
		o.EVMAddress = "0x" + bytesToHex(addr)
		// is this a contract?
		var n int
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM evm_txs WHERE contract_addr = $1`, addr).Scan(&n)
		if n > 0 {
			o.Type = "contract"
		} else {
			o.Type = "eoa"
		}
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM evm_txs WHERE from_addr=$1 OR to_addr=$1`, addr).Scan(&o.EVMTxCount)
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM token_transfers WHERE from_addr=$1 OR to_addr=$1`, addr).Scan(&o.TokenTransfersCount)
		// best-effort cross-link to bech32 via identity_records.
		var bech *string
		_ = s.Pool.QueryRow(ctx, `SELECT address FROM identity_records WHERE evm_address=$1`, addr).Scan(&bech)
		if bech != nil {
			o.Address = *bech
		}
		// token holdings (top 50 by balance)
		thRows, err := s.Pool.Query(ctx, `
			SELECT t.contract, t.balance::text, t.token_id::text,
			       COALESCE(tk.symbol,''), COALESCE(tk.name,''), COALESCE(tk.type,''), tk.decimals
			  FROM token_holders t
			  LEFT JOIN tokens tk ON tk.contract = t.contract
			 WHERE t.holder = $1 AND t.balance > 0
			 ORDER BY t.balance DESC LIMIT 50`, addr)
		if err == nil {
			defer thRows.Close()
			for thRows.Next() {
				var (
					con            []byte
					bal, tid       string
					sym, nm, ttype string
					dec            *int16
				)
				if err := thRows.Scan(&con, &bal, &tid, &sym, &nm, &ttype, &dec); err == nil {
					row := map[string]any{
						"contract": "0x" + bytesToHex(con),
						"balance":  bal,
						"symbol":   sym,
						"name":     nm,
						"type":     ttype,
					}
					if tid != "0" {
						row["token_id"] = tid
					}
					if dec != nil {
						row["decimals"] = *dec
					}
					o.TokenHoldings = append(o.TokenHoldings, row)
				}
			}
		}
		// verified contract metadata
		if o.Type == "contract" {
			var nm string
			_ = s.Pool.QueryRow(ctx, `SELECT name FROM verified_contracts WHERE address=$1`, addr).Scan(&nm)
			if nm != "" {
				o.IsVerified = true
				o.ContractName = nm
			}
		}
	} else {
		// bech32
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM cosmos_messages WHERE signer=$1`, raw).Scan(&o.CosmosTxCount)
		// validator?
		var op string
		err := s.Pool.QueryRow(ctx, `SELECT operator_addr FROM validators WHERE account_addr=$1 OR operator_addr=$1`, raw).Scan(&op)
		if err == nil {
			o.Type = "validator"
		}
		// EVM mirror
		var evm []byte
		_ = s.Pool.QueryRow(ctx, `SELECT evm_address FROM account_balances WHERE address=$1 AND evm_address IS NOT NULL LIMIT 1`, raw).Scan(&evm)
		if len(evm) > 0 {
			o.EVMAddress = "0x" + bytesToHex(evm)
			_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM evm_txs WHERE from_addr=$1 OR to_addr=$1`, evm).Scan(&o.EVMTxCount)
		}
	}

	// identity attached?
	var role, status string
	_ = s.Pool.QueryRow(ctx, `SELECT role, status FROM identity_records WHERE address=$1`, o.Address).Scan(&role, &status)
	if role != "" {
		o.IdentityRole = role
		o.IdentityStatus = status
	}

	// balances
	rows, err := s.Pool.Query(ctx, `
		SELECT denom, amount::text FROM account_balances WHERE address=$1`, o.Address)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d, a string
			if err := rows.Scan(&d, &a); err == nil {
				o.Balances = append(o.Balances, map[string]any{"denom": d, "amount": a})
			}
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return o, nil
}
