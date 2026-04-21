// Package cosmos talks to a CometBFT RPC + REST endpoint without pulling in
// the full Cosmos SDK. We rely on stable JSON shapes so the indexer remains
// usable across SDK minor versions.
package cosmos

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Client struct {
	rpcURL  string
	restURL string
	hc      *http.Client
}

func NewClient(rpcURL, restURL string) *Client {
	return &Client{
		rpcURL:  rpcURL,
		restURL: restURL,
		hc:      &http.Client{Timeout: 15 * time.Second},
	}
}

// ----- raw shapes (subset) ---------------------------------------------------

type Status struct {
	Result struct {
		SyncInfo struct {
			LatestBlockHeight string `json:"latest_block_height"`
			LatestBlockHash   string `json:"latest_block_hash"`
			CatchingUp        bool   `json:"catching_up"`
		} `json:"sync_info"`
	} `json:"result"`
}

type Block struct {
	Result struct {
		BlockID struct {
			Hash string `json:"hash"`
		} `json:"block_id"`
		Block struct {
			Header struct {
				Height          string    `json:"height"`
				Time            time.Time `json:"time"`
				LastBlockID     struct {
					Hash string `json:"hash"`
				} `json:"last_block_id"`
				ProposerAddress string `json:"proposer_address"`
				DataHash        string `json:"data_hash"`
				AppHash         string `json:"app_hash"`
			} `json:"header"`
			Data struct {
				Txs []string `json:"txs"`
			} `json:"data"`
			LastCommit struct {
				Signatures []struct {
					BlockIDFlag      int    `json:"block_id_flag"`
					ValidatorAddress string `json:"validator_address"`
					Signature        string `json:"signature"`
				} `json:"signatures"`
			} `json:"last_commit"`
		} `json:"block"`
	} `json:"result"`
}

type BlockResults struct {
	Result struct {
		Height            string         `json:"height"`
		TxsResults        []TxResult     `json:"txs_results"`
		FinalizeBlockEvts []TmEvent      `json:"finalize_block_events"`
	} `json:"result"`
}

type TxResult struct {
	Code      int32     `json:"code"`
	Codespace string    `json:"codespace"`
	GasWanted string    `json:"gas_wanted"`
	GasUsed   string    `json:"gas_used"`
	Log       string    `json:"log"`
	Events    []TmEvent `json:"events"`
}

type TmEvent struct {
	Type       string         `json:"type"`
	Attributes []TmAttribute  `json:"attributes"`
}
type TmAttribute struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ----- methods ---------------------------------------------------------------

func (c *Client) Status(ctx context.Context) (*Status, error) {
	var s Status
	if err := c.get(ctx, "/status", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *Client) Block(ctx context.Context, height int64) (*Block, error) {
	var b Block
	if err := c.get(ctx, "/block", url.Values{"height": []string{strconv.FormatInt(height, 10)}}, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (c *Client) BlockResults(ctx context.Context, height int64) (*BlockResults, error) {
	var b BlockResults
	if err := c.get(ctx, "/block_results", url.Values{"height": []string{strconv.FormatInt(height, 10)}}, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// LatestHeight is a convenience wrapper.
func (c *Client) LatestHeight(ctx context.Context) (int64, error) {
	s, err := c.Status(ctx)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(s.Result.SyncInfo.LatestBlockHeight, 10, 64)
}

// REST-side helper for queryable modules (validators, gov, etc.)
func (c *Client) GetREST(ctx context.Context, path string, q url.Values, out any) error {
	full := c.restURL + path
	if len(q) > 0 {
		full += "?" + q.Encode()
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("REST %s: %s — %s", path, resp.Status, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ----- helpers ---------------------------------------------------------------

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	full := c.rpcURL + path
	if len(q) > 0 {
		full += "?" + q.Encode()
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("RPC %s: %s — %s", path, resp.Status, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// HexFromBase64 converts CometBFT's base64-encoded bytes (proposer addr,
// signatures, app hash …) to raw bytes.
func HexFromBase64(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// HexFromHex converts upper/lower-case hex strings to raw bytes.
func HexFromHex(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	return hex.DecodeString(s)
}
