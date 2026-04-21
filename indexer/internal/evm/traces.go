// traces.go walks the call-tracer JSON output of debug_traceBlockByNumber and
// flattens the per-tx call tree into rows of evm_internal_txs.
//
// Trace format (geth callTracer):
//   { "type":"CALL", "from":"0x..", "to":"0x..", "value":"0x..",
//     "gas":"0x..", "gasUsed":"0x..", "input":"0x..", "output":"0x..",
//     "error":"...", "calls":[ ... ] }
package evm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/jackc/pgx/v5"
)

type traceCall struct {
	Type    string      `json:"type"`
	From    string      `json:"from"`
	To      string      `json:"to"`
	Value   string      `json:"value"`
	Gas     string      `json:"gas"`
	GasUsed string      `json:"gasUsed"`
	Input   string      `json:"input"`
	Output  string      `json:"output"`
	Error   string      `json:"error"`
	Calls   []traceCall `json:"calls"`
}

// IngestTraces fetches debug_traceBlockByNumber for `height` and inserts every
// non-root sub-call into evm_internal_txs. The top-level call is the tx itself
// and is skipped (already represented in evm_txs).
//
// Errors are logged by the caller — node may not expose debug_*; in that case
// we silently no-op.
func IngestTraces(ctx context.Context, c *Client, tx pgx.Tx, height uint64, txHashes [][]byte) error {
	traces, err := c.TraceBlock(ctx, height)
	if err != nil {
		return fmt.Errorf("trace_block: %w", err)
	}
	if len(traces) != len(txHashes) {
		// some nodes return only successful txs; still insert what we can by
		// position when counts match — otherwise just bail.
		return nil
	}
	for i, raw := range traces {
		var root traceCall
		if err := json.Unmarshal(raw, &root); err != nil {
			continue
		}
		if err := walk(ctx, tx, int64(height), txHashes[i], []int{}, root, true); err != nil {
			return err
		}
	}
	return nil
}

func walk(ctx context.Context, tx pgx.Tx, height int64, txHash []byte, path []int, n traceCall, isRoot bool) error {
	if !isRoot {
		from, _ := hex.DecodeString(strings.TrimPrefix(n.From, "0x"))
		var to []byte
		if n.To != "" {
			to, _ = hex.DecodeString(strings.TrimPrefix(n.To, "0x"))
		}
		val := new(big.Int)
		val.SetString(strings.TrimPrefix(n.Value, "0x"), 16)
		if val.Sign() == 0 && n.Value == "" {
			val = new(big.Int)
		}
		gas := hexInt(n.Gas)
		gasUsed := hexInt(n.GasUsed)
		input, _ := hex.DecodeString(strings.TrimPrefix(n.Input, "0x"))
		output, _ := hex.DecodeString(strings.TrimPrefix(n.Output, "0x"))
		// trace_address is an array; pgx maps Go []int directly into Postgres'
		// integer[].
		_, err := tx.Exec(ctx, `
			INSERT INTO evm_internal_txs (height, tx_hash, trace_address, call_type,
			                              from_addr, to_addr, value, gas, gas_used,
			                              input, output, error)
			VALUES ($1,$2,$3,$4,$5,$6,$7::numeric,$8,$9,$10,$11, NULLIF($12,''))`,
			height, txHash, path, strings.ToLower(n.Type),
			from, to, val.String(), gas, gasUsed, input, output, n.Error)
		if err != nil {
			return fmt.Errorf("insert internal tx: %w", err)
		}
	}
	for i, child := range n.Calls {
		next := append(append([]int{}, path...), i)
		if err := walk(ctx, tx, height, txHash, next, child, false); err != nil {
			return err
		}
	}
	return nil
}

func hexInt(s string) int64 {
	if s == "" || s == "0x" {
		return 0
	}
	v := new(big.Int)
	v.SetString(strings.TrimPrefix(s, "0x"), 16)
	return v.Int64()
}
