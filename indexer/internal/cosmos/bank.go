// bank.go fetches account balances and total supply via the Cosmos REST
// gateway. We avoid pulling the full SDK so this stays a tiny HTTP shim.
package cosmos

import (
	"context"
	"net/url"
)

// Balance is one denom's amount for an address.
type Balance struct {
	Denom  string `json:"denom"`
	Amount string `json:"amount"`
}

type bankBalancesResp struct {
	Balances []Balance `json:"balances"`
}

// AccountBalances returns all denoms held by `addr` (paginated). For local
// dev the page sizes never exceed the default limit; we still loop in case
// a chain holds many denoms (eg. lots of IBC vouchers).
func (c *Client) AccountBalances(ctx context.Context, addr string) ([]Balance, error) {
	out := []Balance{}
	var nextKey string
	for {
		q := url.Values{}
		q.Set("pagination.limit", "200")
		if nextKey != "" {
			q.Set("pagination.key", nextKey)
		}
		var page struct {
			Balances   []Balance `json:"balances"`
			Pagination struct {
				NextKey string `json:"next_key"`
			} `json:"pagination"`
		}
		if err := c.GetREST(ctx, "/cosmos/bank/v1beta1/balances/"+addr, q, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Balances...)
		if page.Pagination.NextKey == "" {
			break
		}
		nextKey = page.Pagination.NextKey
	}
	return out, nil
}

// TotalSupply returns the chain's circulating supply per denom.
func (c *Client) TotalSupply(ctx context.Context) ([]Balance, error) {
	out := []Balance{}
	var nextKey string
	for {
		q := url.Values{}
		q.Set("pagination.limit", "200")
		if nextKey != "" {
			q.Set("pagination.key", nextKey)
		}
		var page struct {
			Supply     []Balance `json:"supply"`
			Pagination struct {
				NextKey string `json:"next_key"`
			} `json:"pagination"`
		}
		if err := c.GetREST(ctx, "/cosmos/bank/v1beta1/supply", q, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Supply...)
		if page.Pagination.NextKey == "" {
			break
		}
		nextKey = page.Pagination.NextKey
	}
	return out, nil
}
