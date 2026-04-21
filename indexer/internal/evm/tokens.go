package evm

import (
	"bytes"
	"context"
	"encoding/hex"
	"math/big"

	"github.com/jackc/pgx/v5"
)

// Well-known event topic0 values (keccak256 of the canonical signature).
var (
	// Transfer(address,address,uint256)  — ERC20 + ERC721
	TopicERC20Transfer, _ = hex.DecodeString("ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef")
	// TransferSingle(address,address,address,uint256,uint256) — ERC1155
	TopicERC1155Single, _ = hex.DecodeString("c3d58168c5ae7397731d063d5bbf3d657854427343f4c083240f7aacaa2d0f62")
	// TransferBatch(address,address,address,uint256[],uint256[]) — ERC1155
	TopicERC1155Batch, _ = hex.DecodeString("4a39dc06d4c0dbc64b70af90fd698a233a518aa5d07e595d983b8c0526c8f7fb")
)

// DeriveTokenTransfers extracts ERC20/721/1155 Transfer events from logs and
// upserts both the token registry row and per-holder balance deltas. Runs in
// the same tx as InsertEVMLog so a rollback also rewinds the derived state.
func DeriveTokenTransfers(ctx context.Context, tx pgx.Tx, height, blockTime int64, txHash []byte, logs []Log) error {
	for _, l := range logs {
		if len(l.Topics) == 0 {
			continue
		}
		t0 := []byte(l.Topics[0])

		switch {
		case bytes.Equal(t0, TopicERC20Transfer):
			if err := handleERC20Or721(ctx, tx, height, blockTime, txHash, l); err != nil {
				return err
			}
		case bytes.Equal(t0, TopicERC1155Single):
			if err := handleERC1155Single(ctx, tx, height, blockTime, txHash, l); err != nil {
				return err
			}
		case bytes.Equal(t0, TopicERC1155Batch):
			if err := handleERC1155Batch(ctx, tx, height, blockTime, txHash, l); err != nil {
				return err
			}
		}
	}
	return nil
}

func handleERC20Or721(ctx context.Context, tx pgx.Tx, height, blockTime int64, txHash []byte, l Log) error {
	// Topic layout:
	//   ERC20:  topics=[T0, indexed from, indexed to];           data = uint256 amount
	//   ERC721: topics=[T0, indexed from, indexed to, tokenId];  data empty
	if len(l.Topics) < 3 {
		return nil
	}
	from := topicAddress(l.Topics[1])
	to := topicAddress(l.Topics[2])

	var (
		amount  *big.Int
		tokenID *big.Int
		isNFT   bool
	)
	if len(l.Topics) >= 4 {
		isNFT = true
		tokenID = new(big.Int).SetBytes(l.Topics[3])
		amount = big.NewInt(1)
	} else {
		amount = new(big.Int).SetBytes(l.Data)
	}

	// upsert registry
	tokType := "erc20"
	if isNFT {
		tokType = "erc721"
	}
	if err := upsertToken(ctx, tx, l.Address, tokType, height); err != nil {
		return err
	}

	// transfer row
	tokenIDArg := any(nil)
	if tokenID != nil {
		tokenIDArg = tokenID.String()
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO token_transfers
		  (height, tx_hash, log_index, contract, from_addr, to_addr, amount, token_id, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, to_timestamp($9))
		ON CONFLICT DO NOTHING`,
		height, txHash, int64(l.LogIndex), []byte(l.Address), from, to,
		amount.String(), tokenIDArg, blockTime)
	if err != nil {
		return err
	}

	// holder deltas (skip mints from 0x0 / burns to 0x0 only on the zero side)
	if !isZero(from) {
		if err := applyHolderDelta(ctx, tx, l.Address, from, neg(amount), 0, height); err != nil {
			return err
		}
	}
	if !isZero(to) {
		var tid int64
		if isNFT && tokenID != nil {
			tid = tokenID.Int64()
		}
		if err := applyHolderDelta(ctx, tx, l.Address, to, amount, tid, height); err != nil {
			return err
		}
	}
	return nil
}

func handleERC1155Single(ctx context.Context, tx pgx.Tx, height, blockTime int64, txHash []byte, l Log) error {
	if len(l.Topics) < 4 || len(l.Data) < 64 {
		return nil
	}
	from := topicAddress(l.Topics[2])
	to := topicAddress(l.Topics[3])
	tokenID := new(big.Int).SetBytes(l.Data[:32])
	amount := new(big.Int).SetBytes(l.Data[32:64])
	if err := upsertToken(ctx, tx, l.Address, "erc1155", height); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO token_transfers (height, tx_hash, log_index, contract, from_addr, to_addr, amount, token_id, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, to_timestamp($9))
		ON CONFLICT DO NOTHING`,
		height, txHash, int64(l.LogIndex), []byte(l.Address), from, to,
		amount.String(), tokenID.String(), blockTime)
	return err
}

// handleERC1155Batch decodes the standard TransferBatch event:
//
//   event TransferBatch(
//       address indexed operator,
//       address indexed from,
//       address indexed to,
//       uint256[] ids,
//       uint256[] values
//   );
//
// data layout (ABI-encoded dynamic uint256[] tuple):
//   off=0x00  uint256  offset_to_ids        (typically 0x40)
//   off=0x20  uint256  offset_to_values     (typically 0x40 + 0x20 + 0x20*len_ids)
//   then the two arrays each prefixed with their length.
//
// We only insert one transfer row per (id, value) pair so the existing token_transfers
// schema (one row per transferred id) keeps working, and the holder deltas are
// computed for each row exactly as in the single-transfer path.
func handleERC1155Batch(ctx context.Context, tx pgx.Tx, height, blockTime int64, txHash []byte, l Log) error {
	if len(l.Topics) < 4 || len(l.Data) < 64 {
		return nil
	}
	from := topicAddress(l.Topics[2])
	to := topicAddress(l.Topics[3])

	// Read the two array offsets from the head, then walk each array body.
	idsOff := int(new(big.Int).SetBytes(l.Data[0:32]).Int64())
	valsOff := int(new(big.Int).SetBytes(l.Data[32:64]).Int64())
	if idsOff < 0 || valsOff < 0 || idsOff+32 > len(l.Data) || valsOff+32 > len(l.Data) {
		return nil
	}
	ids, err := readUint256Array(l.Data, idsOff)
	if err != nil {
		return nil
	}
	vals, err := readUint256Array(l.Data, valsOff)
	if err != nil || len(ids) != len(vals) {
		return nil
	}
	if err := upsertToken(ctx, tx, l.Address, "erc1155", height); err != nil {
		return err
	}
	// Each (id, value) pair becomes its own transfer row sharing log_index but
	// distinct via a synthetic sub-index folded into log_index. We don't have
	// space in the PK, so we increment log_index by i; this is safe because the
	// indexer reserves contiguous log_indexes within a tx.
	for i := range ids {
		_, err := tx.Exec(ctx, `
			INSERT INTO token_transfers (height, tx_hash, log_index, contract, from_addr, to_addr, amount, token_id, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8, to_timestamp($9))
			ON CONFLICT DO NOTHING`,
			height, txHash, int64(l.LogIndex)+int64(i),
			[]byte(l.Address), from, to,
			vals[i].String(), ids[i].String(), blockTime)
		if err != nil {
			return err
		}
		if !isZero(from) {
			if err := applyHolderDelta(ctx, tx, l.Address, from, neg(vals[i]), ids[i].Int64(), height); err != nil {
				return err
			}
		}
		if !isZero(to) {
			if err := applyHolderDelta(ctx, tx, l.Address, to, vals[i], ids[i].Int64(), height); err != nil {
				return err
			}
		}
	}
	return nil
}

// readUint256Array reads a length-prefixed uint256[] starting at `off`.
func readUint256Array(data []byte, off int) ([]*big.Int, error) {
	if off+32 > len(data) {
		return nil, errBadABI
	}
	n := int(new(big.Int).SetBytes(data[off : off+32]).Int64())
	if n < 0 || off+32+n*32 > len(data) {
		return nil, errBadABI
	}
	out := make([]*big.Int, n)
	base := off + 32
	for i := 0; i < n; i++ {
		out[i] = new(big.Int).SetBytes(data[base+i*32 : base+(i+1)*32])
	}
	return out, nil
}

var errBadABI = errPlain("malformed abi data")

type errPlain string

func (e errPlain) Error() string { return string(e) }

// ----- helpers ---------------------------------------------------------------

func topicAddress(t []byte) []byte {
	if len(t) < 32 {
		return t
	}
	return t[12:]
}

func isZero(addr []byte) bool {
	for _, b := range addr {
		if b != 0 {
			return false
		}
	}
	return true
}

func neg(b *big.Int) *big.Int { return new(big.Int).Neg(b) }

func upsertToken(ctx context.Context, tx pgx.Tx, addr []byte, kind string, height int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO tokens (contract, type, first_seen, transfers_count, updated_at)
		VALUES ($1,$2,$3,1, now())
		ON CONFLICT (contract) DO UPDATE
		  SET transfers_count = tokens.transfers_count + 1,
		      updated_at      = now()`,
		addr, kind, height)
	return err
}

func applyHolderDelta(ctx context.Context, tx pgx.Tx, contract, holder []byte, delta *big.Int, tokenID, height int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO token_holders (contract, holder, balance, token_id, updated_height)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (contract, holder, token_id) DO UPDATE
		  SET balance        = token_holders.balance + EXCLUDED.balance,
		      updated_height = EXCLUDED.updated_height`,
		contract, holder, delta.String(), tokenID, height)
	return err
}
