package storage

import (
	"context"
	"encoding/json"
	"math/big"

	"github.com/jackc/pgx/v5"
)

// Block is the wire-shape the indexer hands to the storage layer.
type Block struct {
	Height         int64
	Hash           []byte
	ParentHash     []byte
	ProposerAddr   []byte
	Time           int64 // unix
	NumTxs         int
	TotalGasUsed   int64
	TotalGasWanted int64
	SizeBytes      int
	AppHash        []byte
	DataHash       []byte
}

type CosmosTx struct {
	Hash       []byte
	Height     int64
	Index      int
	Time       int64
	Code       int32
	Codespace  string
	GasWanted  int64
	GasUsed    int64
	FeeAmount  *big.Int
	FeeDenom   string
	FeePayer   string
	FeeGranter string
	Memo       string
	RawLog     string
	Signers    []string
	MsgTypes   []string
	Events     json.RawMessage
}

type CosmosMessage struct {
	Height   int64
	TxHash   []byte
	Index    int
	MsgType  string
	Signer   string
	ValueRaw json.RawMessage
}

type EVMTx struct {
	Hash         []byte
	Height       int64
	Index        int
	Time         int64
	From         []byte
	To           []byte // nil if creation
	ContractAddr []byte
	Value        *big.Int
	GasLimit     int64
	GasUsed      int64
	GasPrice     *big.Int
	MaxFee       *big.Int
	MaxPrio      *big.Int
	Nonce        uint64
	Status       int16
	TxType       int16
	Input        []byte
	MethodID     []byte
	Error        string
}

type EVMLog struct {
	Height   int64
	TxHash   []byte
	LogIndex int
	Address  []byte
	Topic0   []byte
	Topic1   []byte
	Topic2   []byte
	Topic3   []byte
	Data     []byte
	Time     int64
}

// InsertBlock writes the block row. Caller is responsible for txs/messages
// being inserted in the same transaction.
func InsertBlock(ctx context.Context, tx pgx.Tx, b *Block) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO blocks (height, hash, parent_hash, proposer_addr, block_time,
			num_txs, total_gas_used, total_gas_wanted, size_bytes, app_hash, data_hash)
		VALUES ($1,$2,$3,$4, to_timestamp($5),$6,$7,$8,$9,$10,$11)
		ON CONFLICT (height) DO NOTHING`,
		b.Height, b.Hash, b.ParentHash, b.ProposerAddr, b.Time,
		b.NumTxs, b.TotalGasUsed, b.TotalGasWanted, b.SizeBytes, b.AppHash, b.DataHash,
	)
	return err
}

func InsertCosmosTx(ctx context.Context, tx pgx.Tx, t *CosmosTx) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO cosmos_txs (hash, height, tx_index, block_time, code, codespace,
			gas_wanted, gas_used, fee_amount, fee_denom, fee_payer, fee_granter,
			memo, raw_log, signers, msg_types, events)
		VALUES ($1,$2,$3, to_timestamp($4),$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb)
		ON CONFLICT (height, hash) DO NOTHING`,
		t.Hash, t.Height, t.Index, t.Time, t.Code, t.Codespace,
		t.GasWanted, t.GasUsed, bigOrZero(t.FeeAmount), t.FeeDenom, t.FeePayer, t.FeeGranter,
		t.Memo, t.RawLog, t.Signers, t.MsgTypes, jsonOrEmpty(t.Events),
	)
	return err
}

func InsertCosmosMessage(ctx context.Context, tx pgx.Tx, m *CosmosMessage) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO cosmos_messages (height, tx_hash, msg_index, msg_type, signer, value)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb)
		ON CONFLICT (height, tx_hash, msg_index) DO NOTHING`,
		m.Height, m.TxHash, m.Index, m.MsgType, m.Signer, jsonOrEmpty(m.ValueRaw),
	)
	return err
}

func InsertEVMTx(ctx context.Context, tx pgx.Tx, e *EVMTx) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO evm_txs (hash, height, tx_index, block_time, from_addr, to_addr, contract_addr,
			value, gas_limit, gas_used, gas_price, max_fee_per_gas, max_prio_fee, nonce,
			status, tx_type, input, method_id, error)
		VALUES ($1,$2,$3, to_timestamp($4),$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (height, hash) DO NOTHING`,
		e.Hash, e.Height, e.Index, e.Time, e.From, e.To, e.ContractAddr,
		bigOrZero(e.Value), e.GasLimit, e.GasUsed, nullableBig(e.GasPrice),
		nullableBig(e.MaxFee), nullableBig(e.MaxPrio), e.Nonce,
		e.Status, e.TxType, e.Input, e.MethodID, nullStr(e.Error),
	)
	return err
}

func InsertEVMLog(ctx context.Context, tx pgx.Tx, l *EVMLog) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO evm_logs (height, tx_hash, log_index, address,
			topic0, topic1, topic2, topic3, data, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9, to_timestamp($10))
		ON CONFLICT (height, tx_hash, log_index) DO NOTHING`,
		l.Height, l.TxHash, l.LogIndex, l.Address,
		l.Topic0, l.Topic1, l.Topic2, l.Topic3, l.Data, l.Time,
	)
	return err
}

// DeleteAtHeight wipes every height-keyed row at H — used by the reorg handler.
// Order matters: child tables first.
func DeleteAtHeight(ctx context.Context, tx pgx.Tx, height int64) error {
	stmts := []string{
		`DELETE FROM cosmos_messages         WHERE height = $1`,
		`DELETE FROM cosmos_txs              WHERE height = $1`,
		`DELETE FROM evm_logs                WHERE height = $1`,
		`DELETE FROM evm_internal_txs        WHERE height = $1`,
		`DELETE FROM token_transfers         WHERE height = $1`,
		`DELETE FROM evm_txs                 WHERE height = $1`,
		`DELETE FROM validator_signatures    WHERE height = $1`,
		`DELETE FROM blocks                  WHERE height = $1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, height); err != nil {
			return err
		}
	}
	return nil
}

// helpers ---------------------------------------------------------------------

func bigOrZero(b *big.Int) string {
	if b == nil {
		return "0"
	}
	return b.String()
}
func nullableBig(b *big.Int) any {
	if b == nil {
		return nil
	}
	return b.String()
}
func jsonOrEmpty(j json.RawMessage) string {
	if len(j) == 0 {
		return "{}"
	}
	return string(j)
}
func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
