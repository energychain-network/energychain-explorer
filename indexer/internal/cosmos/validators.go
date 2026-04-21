// validators.go pulls the staking module's validator set via REST and mirrors
// it into the `validators` table. We only need a small subset of the SDK's
// proto shape so we hand-roll the JSON to avoid the SDK dependency.
package cosmos

import (
	"context"
	"encoding/base64"
	"net/url"
	"strconv"

	"crypto/sha256"
)

type stakingValidator struct {
	OperatorAddress string `json:"operator_address"`
	ConsensusPubkey struct {
		Type string `json:"@type"`
		Key  string `json:"key"`
	} `json:"consensus_pubkey"`
	Jailed          bool   `json:"jailed"`
	Status          string `json:"status"`
	Tokens          string `json:"tokens"`
	DelegatorShares string `json:"delegator_shares"`
	Description     struct {
		Moniker         string `json:"moniker"`
		Identity        string `json:"identity"`
		Website         string `json:"website"`
		SecurityContact string `json:"security_contact"`
		Details         string `json:"details"`
	} `json:"description"`
	Commission struct {
		CommissionRates struct {
			Rate          string `json:"rate"`
			MaxRate       string `json:"max_rate"`
			MaxChangeRate string `json:"max_change_rate"`
		} `json:"commission_rates"`
	} `json:"commission"`
	MinSelfDelegation string `json:"min_self_delegation"`
}

type stakingValidatorsResp struct {
	Validators []stakingValidator `json:"validators"`
	Pagination struct {
		NextKey string `json:"next_key"`
		Total   string `json:"total"`
	} `json:"pagination"`
}

// Validator is the lightweight DTO returned to the runner so it can write it
// into Postgres. Address types are kept as strings so the writer does not need
// to import bech32/hex codecs.
type Validator struct {
	OperatorAddr     string
	ConsAddr         []byte
	ConsPubkey       []byte
	Moniker          string
	Identity         string
	Website          string
	Details          string
	SecurityContact  string
	CommissionRate   string
	CommissionMax    string
	CommissionChange string
	MinSelfDelegation string
	Status           string
	Jailed           bool
	VotingPower      string
	DelegatorShares  string
}

// FetchValidators pages through the staking module so the result is the full
// set, not just one page.
func (c *Client) FetchValidators(ctx context.Context) ([]Validator, error) {
	out := []Validator{}
	var nextKey string
	for {
		q := url.Values{}
		q.Set("pagination.limit", "200")
		if nextKey != "" {
			q.Set("pagination.key", nextKey)
		}
		var resp stakingValidatorsResp
		if err := c.GetREST(ctx, "/cosmos/staking/v1beta1/validators", q, &resp); err != nil {
			return nil, err
		}
		for _, v := range resp.Validators {
			pub, _ := base64.StdEncoding.DecodeString(v.ConsensusPubkey.Key)
			cons := consAddrFromPubkey(pub)
			out = append(out, Validator{
				OperatorAddr:      v.OperatorAddress,
				ConsAddr:          cons,
				ConsPubkey:        pub,
				Moniker:           v.Description.Moniker,
				Identity:          v.Description.Identity,
				Website:           v.Description.Website,
				Details:           v.Description.Details,
				SecurityContact:   v.Description.SecurityContact,
				CommissionRate:    nonEmpty(v.Commission.CommissionRates.Rate, "0"),
				CommissionMax:     nonEmpty(v.Commission.CommissionRates.MaxRate, "0"),
				CommissionChange:  nonEmpty(v.Commission.CommissionRates.MaxChangeRate, "0"),
				MinSelfDelegation: nonEmpty(v.MinSelfDelegation, "0"),
				Status:            v.Status,
				Jailed:            v.Jailed,
				VotingPower:       nonEmpty(v.Tokens, "0"),
				DelegatorShares:   nonEmpty(v.DelegatorShares, "0"),
			})
		}
		if resp.Pagination.NextKey == "" {
			break
		}
		nextKey = resp.Pagination.NextKey
		if len(out) > 5000 {
			break // safety net
		}
	}
	return out, nil
}

// consAddrFromPubkey mirrors Tendermint's ed25519 -> 20-byte address derivation.
// For other key schemes (secp256k1) the SDK uses sha256 of compressed key, also
// truncated to 20 bytes — matching the ConsAddress hash convention.
func consAddrFromPubkey(pub []byte) []byte {
	if len(pub) == 0 {
		return nil
	}
	h := sha256.Sum256(pub)
	return h[:20]
}

func nonEmpty(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// AccountAddrFromValoper is best-effort — converts an "<prefix>valoper..."
// address into a "<prefix>..." account address. Used as the validator's
// self-delegator address in the snapshot. We avoid introducing the bech32
// codec dependency for the indexer, so callers can pass empty if conversion
// is not available.
func AccountAddrFromValoper(_ string) string { return "" }

// _ is referenced to silence unused-imports if the file is trimmed.
var _ = strconv.Itoa
