// Package evm wraps the EVM JSON-RPC endpoint exposed by the chain. We avoid
// pulling go-ethereum to keep the indexer small; only the methods we actually
// need are implemented.
package evm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	url string
	hc  *http.Client
}

func New(url string) *Client {
	return &Client{url: url, hc: &http.Client{Timeout: 30 * time.Second}}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
	ID      int    `json:"id"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	body, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method, Params: params, ID: 1})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var r rpcResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("decode %s: %w (body=%s)", method, err, string(raw))
	}
	if r.Error != nil {
		return fmt.Errorf("%s: %s (code=%d)", method, r.Error.Message, r.Error.Code)
	}
	if out == nil || len(r.Result) == 0 {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}

// ----- shapes ----------------------------------------------------------------

type Block struct {
	Number       hexUint64    `json:"number"`
	Hash         hexBytes     `json:"hash"`
	ParentHash   hexBytes     `json:"parentHash"`
	Timestamp    hexUint64    `json:"timestamp"`
	GasUsed      hexUint64    `json:"gasUsed"`
	GasLimit     hexUint64    `json:"gasLimit"`
	Size         hexUint64    `json:"size"`
	Transactions []Tx         `json:"transactions"`
	Miner        hexBytes     `json:"miner"`
}

type Tx struct {
	Hash             hexBytes  `json:"hash"`
	BlockNumber      hexUint64 `json:"blockNumber"`
	BlockHash        hexBytes  `json:"blockHash"`
	TransactionIndex hexUint64 `json:"transactionIndex"`
	From             hexBytes  `json:"from"`
	To               *hexBytes `json:"to"`
	Value            hexBig    `json:"value"`
	Gas              hexUint64 `json:"gas"`
	GasPrice         *hexBig   `json:"gasPrice"`
	MaxFeePerGas     *hexBig   `json:"maxFeePerGas"`
	MaxPrioFee       *hexBig   `json:"maxPriorityFeePerGas"`
	Input            hexBytes  `json:"input"`
	Nonce            hexUint64 `json:"nonce"`
	Type             hexUint64 `json:"type"`
}

type Receipt struct {
	TransactionHash   hexBytes  `json:"transactionHash"`
	TransactionIndex  hexUint64 `json:"transactionIndex"`
	BlockHash         hexBytes  `json:"blockHash"`
	BlockNumber       hexUint64 `json:"blockNumber"`
	From              hexBytes  `json:"from"`
	To                *hexBytes `json:"to"`
	GasUsed           hexUint64 `json:"gasUsed"`
	CumulativeGasUsed hexUint64 `json:"cumulativeGasUsed"`
	ContractAddress   *hexBytes `json:"contractAddress"`
	Status            hexUint64 `json:"status"`
	Logs              []Log     `json:"logs"`
}

type Log struct {
	Address     hexBytes   `json:"address"`
	Topics      []hexBytes `json:"topics"`
	Data        hexBytes   `json:"data"`
	BlockNumber hexUint64  `json:"blockNumber"`
	TxHash      hexBytes   `json:"transactionHash"`
	TxIndex     hexUint64  `json:"transactionIndex"`
	BlockHash   hexBytes   `json:"blockHash"`
	LogIndex    hexUint64  `json:"logIndex"`
	Removed     bool       `json:"removed"`
}

// ----- methods ---------------------------------------------------------------

func (c *Client) ChainID(ctx context.Context) (*big.Int, error) {
	var h hexBig
	if err := c.call(ctx, "eth_chainId", []any{}, &h); err != nil {
		return nil, err
	}
	return h.Big(), nil
}

func (c *Client) BlockNumber(ctx context.Context) (uint64, error) {
	var h hexUint64
	if err := c.call(ctx, "eth_blockNumber", []any{}, &h); err != nil {
		return 0, err
	}
	return uint64(h), nil
}

func (c *Client) GetBlockByNumber(ctx context.Context, height uint64) (*Block, error) {
	var b Block
	hex := fmt.Sprintf("0x%x", height)
	if err := c.call(ctx, "eth_getBlockByNumber", []any{hex, true}, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (c *Client) GetBlockReceipts(ctx context.Context, height uint64) ([]Receipt, error) {
	hex := fmt.Sprintf("0x%x", height)
	var rs []Receipt
	if err := c.call(ctx, "eth_getBlockReceipts", []any{hex}, &rs); err != nil {
		// Fallback: not every node implements eth_getBlockReceipts. If absent,
		// caller can iterate per-tx via eth_getTransactionReceipt. We surface
		// the error so the caller can decide.
		return nil, err
	}
	return rs, nil
}

// Call performs a read-only eth_call against the latest block. Returns the
// raw return data (no length prefix) so the caller can ABI-decode whatever
// the function signature dictates.
func (c *Client) Call(ctx context.Context, to []byte, data []byte) ([]byte, error) {
	var out hexBytes
	args := map[string]any{
		"to":   "0x" + hexEncode(to),
		"data": "0x" + hexEncode(data),
	}
	if err := c.call(ctx, "eth_call", []any{args, "latest"}, &out); err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// hexEncode is a tiny no-alloc helper for the eth_call wrapper above.
func hexEncode(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = hexdigits[v>>4]
		out[i*2+1] = hexdigits[v&0x0f]
	}
	return string(out)
}

// TraceBlock invokes debug_traceBlockByNumber with the callTracer. Returns
// the per-tx call trees as raw JSON for the custom decoder layer to walk.
func (c *Client) TraceBlock(ctx context.Context, height uint64) ([]json.RawMessage, error) {
	hex := fmt.Sprintf("0x%x", height)
	type result struct {
		TxHash string          `json:"txHash"`
		Result json.RawMessage `json:"result"`
	}
	var rs []result
	err := c.call(ctx, "debug_traceBlockByNumber", []any{hex, map[string]any{"tracer": "callTracer"}}, &rs)
	if err != nil {
		return nil, err
	}
	out := make([]json.RawMessage, len(rs))
	for i, r := range rs {
		out[i] = r.Result
	}
	return out, nil
}

// ----- hex helpers (zero-alloc-ish) ------------------------------------------

type hexUint64 uint64

func (h *hexUint64) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "0x" || s == "null" {
		return nil
	}
	s = strings.TrimPrefix(s, "0x")
	v := new(big.Int)
	if _, ok := v.SetString(s, 16); !ok {
		return fmt.Errorf("invalid hex uint64: %s", s)
	}
	*h = hexUint64(v.Uint64())
	return nil
}

type hexBig string

func (h *hexBig) UnmarshalJSON(b []byte) error {
	*h = hexBig(strings.Trim(string(b), `"`))
	return nil
}
func (h hexBig) Big() *big.Int {
	if h == "" || h == "0x" || h == "null" {
		return new(big.Int)
	}
	v := new(big.Int)
	v.SetString(strings.TrimPrefix(string(h), "0x"), 16)
	return v
}

type hexBytes []byte

func (h *hexBytes) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*h = nil
		return nil
	}
	s = strings.TrimPrefix(s, "0x")
	if len(s)%2 == 1 {
		s = "0" + s
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		var n byte
		_, err := fmt.Sscanf(s[i:i+2], "%02x", &n)
		if err != nil {
			return err
		}
		out[i/2] = n
	}
	*h = out
	return nil
}
func (h hexBytes) Bytes() []byte { return h }
