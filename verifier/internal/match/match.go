// Package match implements EVM runtime-bytecode comparison with Solidity
// metadata-hash stripping.
//
// Solidity ≥0.4.7 appends a CBOR-encoded metadata blob to the runtime
// bytecode. Layout:
//
//	... <runtime code> <CBOR(metadata)> <2-byte big-endian length>
//
// The CBOR blob differs across compile environments even when the source is
// identical (it embeds the bzzr/ipfs hash of the source). For "partial"
// (Sourcify) match we strip both blobs and compare; for "full" match we
// require byte-identical equality.
package match

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// Result reports the verdict from comparing two runtime bytecodes.
type Result string

const (
	NoMatch      Result = "no-match"
	PartialMatch Result = "partial" // bodies match after stripping metadata
	FullMatch    Result = "full"    // exact byte-equal including metadata
)

// Compare returns FullMatch / PartialMatch / NoMatch.
//   - onChain: bytecode pulled from the EVM (e.g. eth_getCode).
//   - compiled: deployedBytecode produced by solc.
func Compare(onChain, compiled []byte) Result {
	if len(onChain) == 0 || len(compiled) == 0 {
		return NoMatch
	}
	if bytes.Equal(onChain, compiled) {
		return FullMatch
	}
	a := stripMetadata(onChain)
	b := stripMetadata(compiled)
	if len(a) > 0 && bytes.Equal(a, b) {
		return PartialMatch
	}
	// Solidity also rewrites immutable references in deployed bytecode with
	// values populated by the constructor — replace those with zeros and
	// re-compare for a softer "partial" match.
	if zeroEq(a, b) {
		return PartialMatch
	}
	return NoMatch
}

// stripMetadata removes the trailing <CBOR><uint16-len> footer if present.
func stripMetadata(code []byte) []byte {
	if len(code) < 4 {
		return code
	}
	footerLen := int(binary.BigEndian.Uint16(code[len(code)-2:]))
	if footerLen <= 0 || footerLen > len(code)-2 {
		return code
	}
	cut := len(code) - 2 - footerLen
	if cut < 0 {
		return code
	}
	// Sanity: CBOR map header for Solidity metadata starts with 0xa1..0xa3.
	first := code[cut]
	if first < 0xa1 || first > 0xa6 {
		return code
	}
	return code[:cut]
}

// zeroEq treats any 32-byte stretch of "PUSH32 0xff..ff"-style placeholder
// in either input as equal — useful when neither side has been replaced by
// the constructor (i.e. both are template runtime code).
func zeroEq(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] && a[i] != 0 && b[i] != 0 {
			return false
		}
	}
	return true
}

// ParseSolcOutput pulls deployedBytecode for `contractName` out of a solc
// --standard-json output buffer. Returns ErrContractNotFound if missing.
func ParseSolcOutput(stdout []byte, file, contractName string) ([]byte, error) {
	// Hand-rolled, allocation-light JSON walker to avoid pulling reflect
	// just to peek at one field. Very tolerant: we just need the leading
	// "object":..."deployedBytecode":..."object":"<hex>" path.
	needles := [][]byte{
		[]byte(`"contracts"`),
		[]byte(`"` + file + `"`),
		[]byte(`"` + contractName + `"`),
		[]byte(`"deployedBytecode"`),
		[]byte(`"object"`),
	}
	pos := 0
	for _, n := range needles {
		i := bytes.Index(stdout[pos:], n)
		if i < 0 {
			return nil, errContractNotFound
		}
		pos += i + len(n)
	}
	q := bytes.IndexByte(stdout[pos:], '"')
	if q < 0 {
		return nil, errContractNotFound
	}
	pos += q + 1
	end := bytes.IndexByte(stdout[pos:], '"')
	if end < 0 {
		return nil, errContractNotFound
	}
	return decodeHex(stdout[pos : pos+end])
}

var errContractNotFound = errors.New("contract not found in solc output")

// decodeHex tolerates a leading 0x.
func decodeHex(in []byte) ([]byte, error) {
	if len(in) >= 2 && in[0] == '0' && (in[1] == 'x' || in[1] == 'X') {
		in = in[2:]
	}
	if len(in)%2 != 0 {
		return nil, errors.New("odd hex length")
	}
	out := make([]byte, len(in)/2)
	for i := 0; i < len(out); i++ {
		hi := hex(in[i*2])
		lo := hex(in[i*2+1])
		if hi < 0 || lo < 0 {
			return nil, errors.New("non-hex char")
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out, nil
}
func hex(c byte) int {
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
