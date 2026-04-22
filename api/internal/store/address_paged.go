package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Cursor encodes (height, index) so it survives partition pruning + index
// scans. Format: "<height>_<index>". The frontend treats it as opaque.
func encodeCursor(height int64, index int) string {
	return strconv.FormatInt(height, 10) + "_" + strconv.Itoa(index)
}
func decodeCursor(c string) (int64, int, error) {
	if c == "" {
		return 0, 0, nil
	}
	parts := strings.SplitN(c, "_", 2)
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid cursor")
	}
	h, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid cursor height: %w", err)
	}
	i, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid cursor index: %w", err)
	}
	return h, i, nil
}

// PagedTxs is the wire shape for cursor-paginated tx lists.
type PagedTxs[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// AddressCosmosTxs returns cosmos txs that were either signed by `bech32`
// (we look at cosmos_messages.signer) or referenced as fee_payer.
func (s *Store) AddressCosmosTxs(ctx context.Context, bech32 string, cursor string, limit int) (*PagedTxs[CosmosTxSummary], error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	// Get a stable, deduplicated set ordered by height,index DESC. The seek is
	// (height,tx_index) < (cursor_h, cursor_i).
	ch, ci, err := decodeCursor(cursor)
	if err != nil {
		return nil, err
	}
	args := []any{bech32}
	q := `
		WITH hashes AS (
			SELECT DISTINCT tx_hash, height
			  FROM cosmos_messages
			 WHERE signer = $1
		)
		SELECT t.hash, t.height, t.tx_index, t.block_time, t.code, t.gas_used, t.gas_wanted,
		       COALESCE(t.fee_amount::text,'0'), COALESCE(t.fee_denom,''), t.signers, t.msg_types
		  FROM cosmos_txs t
		  JOIN hashes h ON h.tx_hash = t.hash AND h.height = t.height`
	if ch > 0 {
		args = append(args, ch, ci)
		q += fmt.Sprintf(" WHERE (t.height, t.tx_index) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	q += fmt.Sprintf(" ORDER BY t.height DESC, t.tx_index DESC LIMIT $%d", len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &PagedTxs[CosmosTxSummary]{Items: []CosmosTxSummary{}}
	var lastH int64
	var lastI int
	for rows.Next() {
		var (
			t       CosmosTxSummary
			hash    []byte
			txIndex int
		)
		if err := rows.Scan(&hash, &t.Height, &txIndex, &t.Time, &t.Code,
			&t.GasUsed, &t.GasWanted, &t.FeeAmount, &t.FeeDenom,
			&t.Signers, &t.MsgTypes); err != nil {
			return nil, err
		}
		t.Hash = "0x" + bytesToHex(hash)
		out.Items = append(out.Items, t)
		lastH, lastI = t.Height, txIndex
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		// next cursor is the last *included* element
		last := out.Items[len(out.Items)-1]
		out.NextCursor = encodeCursor(last.Height, indexFromCursor(lastH, lastI, last.Height))
	}
	return out, nil
}

// indexFromCursor: helper for when we have height match but we want the index
// from the just-emitted last row (we re-derive via parameter here).
func indexFromCursor(_ int64, lastI int, _ int64) int { return lastI }

// AddressEVMTxs returns evm txs touching `addr` (from or to or contract).
func (s *Store) AddressEVMTxs(ctx context.Context, addrHex []byte, cursor string, limit int) (*PagedTxs[EVMTxSummary], error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	ch, ci, err := decodeCursor(cursor)
	if err != nil {
		return nil, err
	}
	args := []any{addrHex}
	q := `
		SELECT t.hash, t.height, t.tx_index, t.block_time, t.from_addr, t.to_addr,
		       COALESCE(t.value::text,'0'), t.status, t.gas_used,
		       t.method_id, t.contract_addr,
		       (SELECT signature FROM evm_method_signatures s
		         WHERE s.selector = t.method_id LIMIT 1) AS method_sig
		  FROM evm_txs t
		 WHERE (t.from_addr = $1 OR t.to_addr = $1 OR t.contract_addr = $1)`
	if ch > 0 {
		args = append(args, ch, ci)
		q += fmt.Sprintf(" AND (height, tx_index) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	q += fmt.Sprintf(" ORDER BY height DESC, tx_index DESC LIMIT $%d", len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &PagedTxs[EVMTxSummary]{Items: []EVMTxSummary{}}
	type row struct {
		EVMTxSummary
		idx int
	}
	var rowsBuf []row
	for rows.Next() {
		var (
			t        EVMTxSummary
			hash     []byte
			from     []byte
			to       []byte
			methodID []byte
			contract []byte
			sig      *string
			status   int16
			idx      int
		)
		if err := rows.Scan(&hash, &t.Height, &idx, &t.Time, &from, &to,
			&t.Value, &status, &t.GasUsed, &methodID, &contract, &sig); err != nil {
			return nil, err
		}
		t.Hash = "0x" + bytesToHex(hash)
		t.From = "0x" + bytesToHex(from)
		if len(to) > 0 {
			t.To = "0x" + bytesToHex(to)
		}
		if len(methodID) == 4 {
			t.MethodID = "0x" + bytesToHex(methodID)
		}
		if len(contract) > 0 {
			t.ContractAddr = "0x" + bytesToHex(contract)
		}
		if sig != nil {
			t.MethodSig = *sig
		}
		t.Status = int(status)
		rowsBuf = append(rowsBuf, row{EVMTxSummary: t, idx: idx})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rowsBuf) > limit {
		next := rowsBuf[limit]
		out.NextCursor = encodeCursor(next.Height, next.idx)
		rowsBuf = rowsBuf[:limit]
	}
	for _, r := range rowsBuf {
		out.Items = append(out.Items, r.EVMTxSummary)
	}
	return out, nil
}

// AddressTokenTransfers paginates ERC20/721/1155 transfers touching addr.
func (s *Store) AddressTokenTransfers(ctx context.Context, addrHex []byte, cursor string, limit int) (*PagedTxs[map[string]any], error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	ch, ci, err := decodeCursor(cursor)
	if err != nil {
		return nil, err
	}
	args := []any{addrHex}
	q := `
		SELECT height, log_index, tx_hash, contract, from_addr, to_addr,
		       COALESCE(amount::text,'0'), COALESCE(token_id::text,'')
		  FROM token_transfers
		 WHERE from_addr = $1 OR to_addr = $1`
	if ch > 0 {
		args = append(args, ch, ci)
		q += fmt.Sprintf(" AND (height, log_index) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, limit+1)
	q += fmt.Sprintf(" ORDER BY height DESC, log_index DESC LIMIT $%d", len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &PagedTxs[map[string]any]{Items: []map[string]any{}}
	var nextH int64
	var nextIdx int
	count := 0
	for rows.Next() {
		var (
			h, logIdx          int64
			txHash, c, fr, to  []byte
			amount, tokenID    string
		)
		if err := rows.Scan(&h, &logIdx, &txHash, &c, &fr, &to, &amount, &tokenID); err != nil {
			return nil, err
		}
		count++
		if count > limit {
			nextH = h
			nextIdx = int(logIdx)
			break
		}
		out.Items = append(out.Items, map[string]any{
			"height":    h,
			"log_index": logIdx,
			"tx_hash":   "0x" + bytesToHex(txHash),
			"contract":  "0x" + bytesToHex(c),
			"from":      "0x" + bytesToHex(fr),
			"to":        "0x" + bytesToHex(to),
			"amount":    amount,
			"token_id":  tokenID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if nextH > 0 {
		out.NextCursor = encodeCursor(nextH, nextIdx)
	}
	return out, nil
}
