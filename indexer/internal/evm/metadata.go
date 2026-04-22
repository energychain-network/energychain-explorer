package evm

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Selectors for the ERC-20 metadata view functions. We pre-decode them once
// to avoid string parsing on every call. Names are intentionally short so the
// caller can read at a glance which call is being issued.
var (
	selName, _        = hex.DecodeString("06fdde03") // name()
	selSymbol, _      = hex.DecodeString("95d89b41") // symbol()
	selDecimals, _    = hex.DecodeString("313ce567") // decimals()
	selTotalSupply, _ = hex.DecodeString("18160ddd") // totalSupply()
)

// TokenMeta is the minimal set of on-chain metadata we display in the explorer
// UI. Fields are pointer-typed so the caller can distinguish "not set" (call
// reverted / non-compliant) from a legitimate zero value (e.g. decimals == 0).
type TokenMeta struct {
	Name        *string
	Symbol      *string
	Decimals    *int16
	TotalSupply *big.Int
}

// FetchTokenMetadata performs the four standard ERC-20 view calls against
// `contract`. Failures on individual calls are non-fatal; the corresponding
// fields stay nil and we still return whatever did succeed.
func FetchTokenMetadata(ctx context.Context, c *Client, contract []byte) (*TokenMeta, error) {
	if len(contract) != 20 {
		return nil, fmt.Errorf("bad contract address len=%d", len(contract))
	}
	out := &TokenMeta{}

	if data, err := c.Call(ctx, contract, selName); err == nil {
		if s, ok := decodeStringOrBytes32(data); ok {
			out.Name = &s
		}
	}
	if data, err := c.Call(ctx, contract, selSymbol); err == nil {
		if s, ok := decodeStringOrBytes32(data); ok {
			out.Symbol = &s
		}
	}
	if data, err := c.Call(ctx, contract, selDecimals); err == nil && len(data) >= 32 {
		// uint8 decoded from 32-byte word, big-endian. The interesting byte is
		// at index 31; anything wider would be a non-compliant token.
		d := int16(data[31])
		out.Decimals = &d
	}
	if data, err := c.Call(ctx, contract, selTotalSupply); err == nil && len(data) >= 32 {
		out.TotalSupply = new(big.Int).SetBytes(data[:32])
	}
	return out, nil
}

// decodeStringOrBytes32 tolerates both compliant ERC-20s (returns dynamic
// string -> [offset (32B), length (32B), data...]) and the non-compliant ones
// like MakerDAO MKR that just return a fixed bytes32. Returns trimmed UTF-8
// text or (false) if the response cannot be sensibly interpreted.
func decodeStringOrBytes32(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}

	// Compliant case: dynamic string. Offset is usually 0x20.
	if len(data) >= 64 {
		offset := new(big.Int).SetBytes(data[:32]).Int64()
		if offset >= 0 && offset+32 <= int64(len(data)) {
			length := new(big.Int).SetBytes(data[offset : offset+32]).Int64()
			if length >= 0 && offset+32+length <= int64(len(data)) {
				raw := data[offset+32 : offset+32+length]
				s := strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", ""))
				if s != "" && utf8.ValidString(s) {
					return s, true
				}
			}
		}
	}

	// Fallback: bytes32 (only first 32 bytes are meaningful). Trim trailing
	// NULs which is how Solidity right-pads short strings.
	if len(data) >= 32 {
		raw := bytes.TrimRight(data[:32], "\x00")
		s := strings.TrimSpace(string(raw))
		if s != "" && utf8.ValidString(s) {
			return s, true
		}
	}
	return "", false
}
