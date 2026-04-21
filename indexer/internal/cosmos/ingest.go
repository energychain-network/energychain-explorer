package cosmos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"energychain/explorer/indexer/internal/storage"
)

// Ingester turns a raw (Block, BlockResults) pair into row objects.
//
// We don't decode message contents proto-wise here (that would require pulling
// the full app codec). Instead we keep base64 payloads + parsed events; the
// custom-module ingester layer (internal/custom) extracts what it needs from
// the events emitted at finalize time, which is sufficient for ping.pub-class
// browsing. A follow-up pass can add full proto decoding when needed.
type Ingester struct{}

func New() *Ingester { return &Ingester{} }

// CosmosTxSummary is a wire-shape used both as a return value from the ingester
// (for live WS push) and matches the API's /v1/txs/cosmos schema.
type CosmosTxSummary struct {
	Hash     string   `json:"hash"`
	Height   int64    `json:"height"`
	Time     int64    `json:"time"`
	Code     int32    `json:"code"`
	GasUsed  int64    `json:"gas_used"`
	Signers  []string `json:"signers"`
	MsgTypes []string `json:"msg_types"`
}

// IngestResult bundles everything the runner needs to publish + checkpoint
// after the underlying transaction commits.
type IngestResult struct {
	Block storage.Block
	Txs   []CosmosTxSummary
}

// IngestBlock writes everything for one block within a single transaction.
func (i *Ingester) IngestBlock(ctx context.Context, tx pgx.Tx, b *Block, br *BlockResults) (IngestResult, error) {
	height, err := strconv.ParseInt(b.Result.Block.Header.Height, 10, 64)
	if err != nil {
		return IngestResult{}, fmt.Errorf("parse height: %w", err)
	}
	hash, _ := HexFromHex(b.Result.BlockID.Hash)
	parentHash, _ := HexFromHex(b.Result.Block.Header.LastBlockID.Hash)
	proposer, _ := HexFromHex(b.Result.Block.Header.ProposerAddress)
	appHash, _ := HexFromHex(b.Result.Block.Header.AppHash)
	dataHash, _ := HexFromHex(b.Result.Block.Header.DataHash)

	totalGasWanted := int64(0)
	totalGasUsed := int64(0)
	for _, r := range br.Result.TxsResults {
		gw, _ := strconv.ParseInt(r.GasWanted, 10, 64)
		gu, _ := strconv.ParseInt(r.GasUsed, 10, 64)
		totalGasWanted += gw
		totalGasUsed += gu
	}

	// approximate size as sum of base64-decoded tx lengths (cheap and stable enough)
	sizeBytes := 0
	for _, t := range b.Result.Block.Data.Txs {
		decoded, err := HexFromBase64(t)
		if err == nil {
			sizeBytes += len(decoded)
		}
	}

	blk := storage.Block{
		Height:         height,
		Hash:           hash,
		ParentHash:     parentHash,
		ProposerAddr:   proposer,
		Time:           b.Result.Block.Header.Time.Unix(),
		NumTxs:         len(b.Result.Block.Data.Txs),
		TotalGasUsed:   totalGasUsed,
		TotalGasWanted: totalGasWanted,
		SizeBytes:      sizeBytes,
		AppHash:        appHash,
		DataHash:       dataHash,
	}
	if err := storage.InsertBlock(ctx, tx, &blk); err != nil {
		return IngestResult{Block: blk}, fmt.Errorf("insert block: %w", err)
	}

	// signatures — used for uptime calc.
	for _, sig := range b.Result.Block.LastCommit.Signatures {
		consAddr, _ := HexFromHex(sig.ValidatorAddress)
		signed := sig.BlockIDFlag == 2 // BLOCK_ID_FLAG_COMMIT
		if len(consAddr) == 0 {
			continue
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO validator_signatures (height, cons_addr, signed, block_time)
			VALUES ($1,$2,$3, to_timestamp($4))
			ON CONFLICT (height, cons_addr) DO NOTHING`,
			height-1, consAddr, signed, b.Result.Block.Header.Time.Unix())
		if err != nil {
			return IngestResult{Block: blk}, fmt.Errorf("insert signature: %w", err)
		}
	}

	summaries := make([]CosmosTxSummary, 0, len(b.Result.Block.Data.Txs))
	// txs + their events.
	for idx, txB64 := range b.Result.Block.Data.Txs {
		if idx >= len(br.Result.TxsResults) {
			break
		}
		raw, _ := HexFromBase64(txB64)
		txHash := sha256Bytes(raw)

		r := br.Result.TxsResults[idx]
		events := normaliseEvents(r.Events)
		eventsJSON, _ := json.Marshal(events)

		signers, msgTypes := extractSignersMsgTypes(events)

		ct := &storage.CosmosTx{
			Hash:      txHash,
			Height:    height,
			Index:     idx,
			Time:      blk.Time,
			Code:      r.Code,
			Codespace: r.Codespace,
			GasWanted: parseInt(r.GasWanted),
			GasUsed:   parseInt(r.GasUsed),
			RawLog:    r.Log,
			Signers:   signers,
			MsgTypes:  msgTypes,
			Events:    eventsJSON,
		}
		if err := storage.InsertCosmosTx(ctx, tx, ct); err != nil {
			return IngestResult{Block: blk}, fmt.Errorf("insert cosmos tx: %w", err)
		}
		summaries = append(summaries, CosmosTxSummary{
			Hash:     "0x" + hex.EncodeToString(txHash),
			Height:   height,
			Time:     blk.Time,
			Code:     r.Code,
			GasUsed:  parseInt(r.GasUsed),
			Signers:  signers,
			MsgTypes: msgTypes,
		})

		// One synthetic message row per `message.action` event so the UI has
		// per-msg lists without proto decoding.
		for mIdx, mt := range msgTypes {
			signer := ""
			if mIdx < len(signers) {
				signer = signers[mIdx]
			}
			vRaw, _ := json.Marshal(map[string]any{"type": mt, "events": filterEventsForMsg(events, mIdx)})
			cm := &storage.CosmosMessage{
				Height:   height,
				TxHash:   txHash,
				Index:    mIdx,
				MsgType:  mt,
				Signer:   signer,
				ValueRaw: vRaw,
			}
			if err := storage.InsertCosmosMessage(ctx, tx, cm); err != nil {
				return IngestResult{Block: blk}, fmt.Errorf("insert cosmos msg: %w", err)
			}
		}
	}

	return IngestResult{Block: blk, Txs: summaries}, nil
}

// normaliseEvents converts CometBFT's event format to a JSON-friendly shape.
// Newer SDK versions already use plain UTF-8 keys/values, but older versions
// base64-encoded them — handle both transparently.
func normaliseEvents(in []TmEvent) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for _, e := range in {
		attrs := make(map[string]string, len(e.Attributes))
		for _, a := range e.Attributes {
			k := tryB64(a.Key)
			v := tryB64(a.Value)
			attrs[k] = v
		}
		out = append(out, map[string]any{"type": e.Type, "attributes": attrs})
	}
	return out
}

func tryB64(s string) string {
	d, err := HexFromBase64(s)
	if err == nil && isPrintable(d) && len(d) > 0 {
		return string(d)
	}
	return s
}

// isPrintable accepts only strictly printable ASCII (plus tabs/newlines),
// rejecting any byte ≥ 0x80. This matters for tryB64: many UTF-8 attribute
// names like "category" are valid base64 inputs that decode to high-byte
// garbage; treating that garbage as "printable" silently corrupts the
// attribute map.
func isPrintable(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
		if c < 0x09 || (c > 0x0d && c < 0x20) {
			return false
		}
	}
	return true
}

func parseInt(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func sha256Bytes(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

// extractSignersMsgTypes walks the events of a tx and pulls every `message.action`
// (msg type) and `message.sender` (signer). Order-preserving.
func extractSignersMsgTypes(events []map[string]any) ([]string, []string) {
	signers := []string{}
	msgTypes := []string{}
	for _, e := range events {
		if e["type"] != "message" {
			continue
		}
		attrs, _ := e["attributes"].(map[string]string)
		if v, ok := attrs["action"]; ok {
			msgTypes = append(msgTypes, v)
		}
		if v, ok := attrs["sender"]; ok {
			signers = append(signers, v)
		}
	}
	return signers, msgTypes
}

// filterEventsForMsg approximates the events that belong to message #i. The
// SDK emits events sequentially per message; we slice by position of "message.action".
func filterEventsForMsg(events []map[string]any, i int) []map[string]any {
	idxs := []int{}
	for k, e := range events {
		if e["type"] == "message" {
			if attrs, _ := e["attributes"].(map[string]string); attrs != nil {
				if _, ok := attrs["action"]; ok {
					idxs = append(idxs, k)
				}
			}
		}
	}
	if i >= len(idxs) {
		return nil
	}
	from := idxs[i]
	to := len(events)
	if i+1 < len(idxs) {
		to = idxs[i+1]
	}
	return events[from:to]
}

// HexHash turns 0xABC… or ABC… into raw bytes for downstream lookups.
func HexHash(s string) ([]byte, error) {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	return hex.DecodeString(s)
}
