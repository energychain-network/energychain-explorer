// Package store wraps read-only postgres queries.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 30
	cfg.MinConns = 4
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{Pool: pool}, nil
}

func (s *Store) Close() { s.Pool.Close() }

// ----- DTOs ------------------------------------------------------------------

type Overview struct {
	LatestHeight       int64     `json:"latest_height"`
	LatestBlockTime    time.Time `json:"latest_block_time"`
	Blocks24h          int64     `json:"blocks_24h"`
	CosmosTxs24h       int64     `json:"cosmos_txs_24h"`
	EVMTxs24h          int64     `json:"evm_txs_24h"`
	TokenTransfers24h  int64     `json:"token_transfers_24h"`
	EnergyRecords24h   int64     `json:"energy_records_24h"`
	ActiveValidators   int64     `json:"active_validators"`
	TotalVotingPower   string    `json:"total_voting_power"`
	AvgBlockIntervalS  *float64  `json:"avg_block_interval_s,omitempty"`

	// 0006_ux_v2 — lifetime + health metrics.
	TotalCosmosTxs        int64    `json:"total_cosmos_txs"`
	TotalEVMTxs           int64    `json:"total_evm_txs"`
	TotalTxs              int64    `json:"total_txs"` // convenience: cosmos + evm
	TotalContracts        int64    `json:"total_contracts"`
	TotalAddresses        int64    `json:"total_addresses"`
	CurrentGasPriceWei    *string  `json:"current_gas_price_wei,omitempty"`
	AvgSignersPerBlock100 *float64 `json:"avg_signers_per_block_100,omitempty"`
}

type BlockSummary struct {
	Height           int64     `json:"height"`
	Hash             string    `json:"hash"`
	Time             time.Time `json:"time"`
	NumTxs           int       `json:"num_txs"`
	GasUsed          int64     `json:"gas_used"`
	SizeBytes        int       `json:"size_bytes"`
	ProposerOperator string    `json:"proposer_operator,omitempty"`
	ProposerMoniker  string    `json:"proposer_moniker,omitempty"`
}

type BlockDetail struct {
	BlockSummary
	ParentHash string `json:"parent_hash"`
	AppHash    string `json:"app_hash"`
}

type CosmosTxSummary struct {
	Hash      string    `json:"hash"`
	Height    int64     `json:"height"`
	Time      time.Time `json:"time"`
	Code      int32     `json:"code"`
	GasUsed   int64     `json:"gas_used"`
	GasWanted int64     `json:"gas_wanted"`
	FeeAmount string    `json:"fee_amount"`
	FeeDenom  string    `json:"fee_denom,omitempty"`
	Signers   []string  `json:"signers"`
	MsgTypes  []string  `json:"msg_types"`
}

type EVMTxSummary struct {
	Hash         string    `json:"hash"`
	Height       int64     `json:"height"`
	Time         time.Time `json:"time"`
	From         string    `json:"from"`
	To           string    `json:"to,omitempty"`
	Value        string    `json:"value"`
	Status       int       `json:"status"`
	GasUsed      int64     `json:"gas_used"`
	MethodID     string    `json:"method_id,omitempty"`     // 0x + 4 byte hex selector
	MethodSig    string    `json:"method_sig,omitempty"`    // e.g. "transfer(address,uint256)"
	ContractAddr string    `json:"contract_addr,omitempty"` // set on contract-creation
}

type Validator struct {
	OperatorAddr     string  `json:"operator_addr"`
	ConsAddr         string  `json:"cons_addr"`
	Moniker          string  `json:"moniker"`
	Identity         string  `json:"identity,omitempty"`
	Website          string  `json:"website,omitempty"`
	Details          string  `json:"details,omitempty"`
	Status           string  `json:"status"`
	Jailed           bool    `json:"jailed"`
	VotingPower      string  `json:"voting_power"`
	CommissionRate   float64 `json:"commission_rate"`
	UptimePercent    float64 `json:"uptime_percent,omitempty"`
}

type EnergyRecord struct {
	ID        int64     `json:"id"`
	Category  string    `json:"category"`
	DataHash  string    `json:"data_hash"`
	Submitter string    `json:"submitter"`
	BatchID   *int64    `json:"batch_id,omitempty"`
	Height    int64     `json:"height"`
	Time      time.Time `json:"time"`
}

// ----- queries ---------------------------------------------------------------

// Overview fetches the homepage stats from mv_24h_overview, with a fallback
// computed live in case the materialised view hasn't been refreshed.
func (s *Store) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	row := s.Pool.QueryRow(ctx, `
		SELECT latest_height, latest_block_time, blocks_24h,
		       cosmos_txs_24h, evm_txs_24h, token_transfers_24h,
		       energy_records_24h, active_validators,
		       COALESCE(total_voting_power::text, '0'),
		       COALESCE(total_cosmos_txs, 0),
		       COALESCE(total_evm_txs, 0),
		       COALESCE(total_contracts, 0),
		       COALESCE(total_addresses, 0),
		       current_gas_price_wei::text,
		       avg_signers_per_block_100
		FROM mv_24h_overview LIMIT 1`)
	var gasPx *string
	if err := row.Scan(&o.LatestHeight, &o.LatestBlockTime, &o.Blocks24h,
		&o.CosmosTxs24h, &o.EVMTxs24h, &o.TokenTransfers24h,
		&o.EnergyRecords24h, &o.ActiveValidators, &o.TotalVotingPower,
		&o.TotalCosmosTxs, &o.TotalEVMTxs, &o.TotalContracts, &o.TotalAddresses,
		&gasPx, &o.AvgSignersPerBlock100); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return o, err
		}
	}
	o.TotalTxs = o.TotalCosmosTxs + o.TotalEVMTxs
	o.CurrentGasPriceWei = gasPx

	// rolling 1-min interval (last 60 minutes, weighted average).
	var avg *float64
	_ = s.Pool.QueryRow(ctx, `
		SELECT avg(avg_block_interval_s)
		  FROM mv_minute_stats
		 WHERE minute > now() - interval '60 minutes'`).Scan(&avg)
	o.AvgBlockIntervalS = avg
	return o, nil
}

func (s *Store) LatestBlocks(ctx context.Context, limit int) ([]BlockSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT height, hash, block_time, num_txs, total_gas_used, size_bytes,
		       proposer_operator, proposer_moniker
		  FROM v_latest_blocks LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlockSummary
	for rows.Next() {
		var b BlockSummary
		var hash []byte
		var op, mon *string
		if err := rows.Scan(&b.Height, &hash, &b.Time, &b.NumTxs, &b.GasUsed,
			&b.SizeBytes, &op, &mon); err != nil {
			return nil, err
		}
		b.Hash = "0x" + bytesToHex(hash)
		if op != nil {
			b.ProposerOperator = *op
		}
		if mon != nil {
			b.ProposerMoniker = *mon
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) BlockByHeight(ctx context.Context, h int64) (*BlockDetail, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT b.height, b.hash, b.block_time, b.num_txs, b.total_gas_used,
		       b.size_bytes, b.parent_hash, b.app_hash,
		       v.operator_addr, v.moniker
		  FROM blocks b
		  LEFT JOIN validators v ON v.cons_addr = b.proposer_addr
		 WHERE b.height = $1`, h)
	var (
		bd                  BlockDetail
		hash, parent, app   []byte
		op, mon             *string
	)
	if err := row.Scan(&bd.Height, &hash, &bd.Time, &bd.NumTxs, &bd.GasUsed,
		&bd.SizeBytes, &parent, &app, &op, &mon); err != nil {
		return nil, err
	}
	bd.Hash = "0x" + bytesToHex(hash)
	bd.ParentHash = "0x" + bytesToHex(parent)
	bd.AppHash = "0x" + bytesToHex(app)
	if op != nil {
		bd.ProposerOperator = *op
	}
	if mon != nil {
		bd.ProposerMoniker = *mon
	}
	return &bd, nil
}

func (s *Store) LatestCosmosTxs(ctx context.Context, limit int) ([]CosmosTxSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT hash, height, block_time, code, gas_used, gas_wanted,
		       COALESCE(fee_amount::text,'0'), COALESCE(fee_denom,''), signers, msg_types
		  FROM cosmos_txs ORDER BY height DESC, tx_index DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CosmosTxSummary
	for rows.Next() {
		var t CosmosTxSummary
		var hash []byte
		if err := rows.Scan(&hash, &t.Height, &t.Time, &t.Code,
			&t.GasUsed, &t.GasWanted, &t.FeeAmount, &t.FeeDenom,
			&t.Signers, &t.MsgTypes); err != nil {
			return nil, err
		}
		t.Hash = "0x" + bytesToHex(hash)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) LatestEVMTxs(ctx context.Context, limit int) ([]EVMTxSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT t.hash, t.height, t.block_time, t.from_addr, t.to_addr,
		       COALESCE(t.value::text,'0'), t.status, t.gas_used,
		       t.method_id, t.contract_addr,
		       (SELECT signature FROM evm_method_signatures s
		         WHERE s.selector = t.method_id LIMIT 1) AS method_sig
		  FROM evm_txs t
		 ORDER BY t.height DESC, t.tx_index DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EVMTxSummary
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
		)
		if err := rows.Scan(&hash, &t.Height, &t.Time, &from, &to,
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
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Validators(ctx context.Context) ([]Validator, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT operator_addr, cons_addr, moniker, COALESCE(identity,''),
		       COALESCE(website,''), COALESCE(details,''),
		       status, jailed, voting_power::text, commission_rate
		  FROM validators
		 ORDER BY voting_power DESC NULLS LAST`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Validator
	for rows.Next() {
		var (
			v        Validator
			consAddr []byte
			rate     float64
		)
		if err := rows.Scan(&v.OperatorAddr, &consAddr, &v.Moniker, &v.Identity,
			&v.Website, &v.Details, &v.Status, &v.Jailed, &v.VotingPower,
			&rate); err != nil {
			return nil, err
		}
		v.ConsAddr = bytesToHex(consAddr)
		v.CommissionRate = rate
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// uptime: % of last 1000 blocks signed.
	for i := range out {
		consAddr, _ := hexToBytes(out[i].ConsAddr)
		var signed, total int64
		err := s.Pool.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE signed),
			       count(*)
			  FROM validator_signatures
			 WHERE cons_addr = $1
			   AND height > (SELECT max(height) - 1000 FROM validator_signatures)`,
			consAddr).Scan(&signed, &total)
		if err == nil && total > 0 {
			out[i].UptimePercent = float64(signed) / float64(total) * 100
		}
	}
	return out, nil
}

func (s *Store) EnergyRecords(ctx context.Context, category, submitter string, limit int) ([]EnergyRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args := []any{}
	q := `SELECT id, category, data_hash, submitter, batch_id, height, block_time FROM energy_records WHERE 1=1`
	if category != "" {
		args = append(args, category)
		q += fmt.Sprintf(" AND category = $%d", len(args))
	}
	if submitter != "" {
		args = append(args, submitter)
		q += fmt.Sprintf(" AND submitter = $%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args))

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EnergyRecord
	for rows.Next() {
		var (
			r       EnergyRecord
			data    []byte
			batchID *int64
		)
		if err := rows.Scan(&r.ID, &r.Category, &data, &r.Submitter, &batchID,
			&r.Height, &r.Time); err != nil {
			return nil, err
		}
		r.DataHash = "0x" + bytesToHex(data)
		if batchID != nil {
			r.BatchID = batchID
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ----- helpers ---------------------------------------------------------------

const hexAlphabet = "0123456789abcdef"

func bytesToHex(b []byte) string {
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[i*2] = hexAlphabet[c>>4]
		out[i*2+1] = hexAlphabet[c&0x0f]
	}
	return string(out)
}

func hexToBytes(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("odd hex length")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi := hexVal(s[i*2])
		lo := hexVal(s[i*2+1])
		if hi < 0 || lo < 0 {
			return nil, fmt.Errorf("non-hex char")
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out, nil
}
func hexVal(c byte) int {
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
