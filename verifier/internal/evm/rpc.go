// Package evm is a tiny eth_getCode client. We don't depend on go-ethereum
// for the verifier service to keep the binary small.
package evm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	url string
	hc  *http.Client
}

func New(url string) *Client {
	return &Client{url: url, hc: &http.Client{Timeout: 10 * time.Second}}
}

type rpcReq struct {
	Jsonrpc string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
	ID      int    `json:"id"`
}
type rpcResp struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// GetCode returns the runtime bytecode at addr.
func (c *Client) GetCode(ctx context.Context, addr []byte) ([]byte, error) {
	if c.url == "" {
		return nil, errors.New("evm rpc url not set")
	}
	body, _ := json.Marshal(rpcReq{
		Jsonrpc: "2.0",
		Method:  "eth_getCode",
		Params:  []any{fmt.Sprintf("0x%x", addr), "latest"},
		ID:      1,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var rr rpcResp
	if err := json.Unmarshal(raw, &rr); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if rr.Error != nil {
		return nil, fmt.Errorf("rpc error: %s", rr.Error.Message)
	}
	var hex string
	if err := json.Unmarshal(rr.Result, &hex); err != nil {
		return nil, err
	}
	return decodeHex(hex)
}

func decodeHex(s string) ([]byte, error) {
	if len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
	}
	if len(s)%2 != 0 {
		return nil, errors.New("odd hex length")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi := hexv(s[i*2])
		lo := hexv(s[i*2+1])
		if hi < 0 || lo < 0 {
			return nil, errors.New("non-hex char")
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out, nil
}
func hexv(c byte) int {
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
