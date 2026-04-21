package evm

import (
	"context"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"

	"energychain/explorer/indexer/internal/storage"
)

type Ingester struct {
	traceEnabled bool
}

func NewIngester(traceEnabled bool) *Ingester { return &Ingester{traceEnabled: traceEnabled} }

// EVMTxSummary mirrors the API /v1/txs/evm shape and is used for live WS push.
type EVMTxSummary struct {
	Hash    string `json:"hash"`
	Height  int64  `json:"height"`
	Time    int64  `json:"time"`
	From    string `json:"from"`
	To      string `json:"to,omitempty"`
	Value   string `json:"value"`
	Status  int    `json:"status"`
	GasUsed int64  `json:"gas_used"`
}

// Ingest pulls (block, receipts, [traces]) for `height` and writes everything.
// Caller passes the cosmos block_time so the EVM rows share it (cosmos block_time
// is canonical for the chain since EVM tx is wrapped inside cosmos tx).
// Returns per-tx summaries for live publishing after commit.
func (i *Ingester) Ingest(ctx context.Context, c *Client, tx pgx.Tx, height uint64, blockTime int64) ([]EVMTxSummary, error) {
	blk, err := c.GetBlockByNumber(ctx, height)
	if err != nil {
		return nil, fmt.Errorf("eth_getBlockByNumber(%d): %w", height, err)
	}
	if blk == nil || len(blk.Transactions) == 0 {
		return nil, nil
	}

	receipts, err := c.GetBlockReceipts(ctx, height)
	if err != nil {
		// Not fatal — node might lack the method. Skip EVM ingest for this block.
		return nil, fmt.Errorf("eth_getBlockReceipts(%d): %w", height, err)
	}
	rcptByHash := make(map[string]*Receipt, len(receipts))
	for k := range receipts {
		r := &receipts[k]
		rcptByHash[string(r.TransactionHash)] = r
	}

	summaries := make([]EVMTxSummary, 0, len(blk.Transactions))
	for _, t := range blk.Transactions {
		var (
			to, contract []byte
			status       int16 = 1
			gasUsed      int64
		)
		if t.To != nil {
			to = *t.To
		}
		if r, ok := rcptByHash[string(t.Hash)]; ok {
			gasUsed = int64(r.GasUsed)
			if r.Status == 0 {
				status = 0
			}
			if r.ContractAddress != nil {
				contract = *r.ContractAddress
			}
		}

		var methodID []byte
		if len(t.Input) >= 4 {
			methodID = t.Input[:4]
		}

		row := &storage.EVMTx{
			Hash:         t.Hash,
			Height:       int64(height),
			Index:        int(t.TransactionIndex),
			Time:         blockTime,
			From:         t.From,
			To:           to,
			ContractAddr: contract,
			Value:        t.Value.Big(),
			GasLimit:     int64(t.Gas),
			GasUsed:      gasUsed,
			Nonce:        uint64(t.Nonce),
			Status:       status,
			TxType:       int16(t.Type),
			Input:        t.Input,
			MethodID:     methodID,
		}
		if t.GasPrice != nil {
			row.GasPrice = t.GasPrice.Big()
		}
		if t.MaxFeePerGas != nil {
			row.MaxFee = t.MaxFeePerGas.Big()
		}
		if t.MaxPrioFee != nil {
			row.MaxPrio = t.MaxPrioFee.Big()
		}
		if err := storage.InsertEVMTx(ctx, tx, row); err != nil {
			return nil, fmt.Errorf("insert evm tx: %w", err)
		}
		sum := EVMTxSummary{
			Hash:    "0x" + hex.EncodeToString(t.Hash),
			Height:  int64(height),
			Time:    blockTime,
			From:    "0x" + hex.EncodeToString(t.From),
			Value:   row.Value.String(),
			Status:  int(status),
			GasUsed: gasUsed,
		}
		if len(to) > 0 {
			sum.To = "0x" + hex.EncodeToString(to)
		}
		summaries = append(summaries, sum)

		if r, ok := rcptByHash[string(t.Hash)]; ok {
			for _, l := range r.Logs {
				row := &storage.EVMLog{
					Height:   int64(height),
					TxHash:   l.TxHash,
					LogIndex: int(l.LogIndex),
					Address:  l.Address,
					Data:     l.Data,
					Time:     blockTime,
				}
				if len(l.Topics) > 0 {
					row.Topic0 = l.Topics[0]
				}
				if len(l.Topics) > 1 {
					row.Topic1 = l.Topics[1]
				}
				if len(l.Topics) > 2 {
					row.Topic2 = l.Topics[2]
				}
				if len(l.Topics) > 3 {
					row.Topic3 = l.Topics[3]
				}
				if err := storage.InsertEVMLog(ctx, tx, row); err != nil {
					return nil, fmt.Errorf("insert evm log: %w", err)
				}
			}
			// Token-transfer derivation lives in internal/evm/tokens.go; it
			// reads the just-inserted logs out of `tx` so we keep one tx scope.
			if err := DeriveTokenTransfers(ctx, tx, int64(height), blockTime, t.Hash, r.Logs); err != nil {
				return nil, err
			}
		}
	}

	return summaries, nil
}

// TraceEnabled reports whether the runner asked us to fetch internal txs.
func (i *Ingester) TraceEnabled() bool { return i.traceEnabled }
