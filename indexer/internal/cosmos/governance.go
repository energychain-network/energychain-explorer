// governance.go enriches the gov_proposals table with title/summary/proposer
// pulled from the canonical Cosmos REST endpoint. SDK gov v1 events do not
// emit those metadata fields so we backfill from chain state on a periodic
// loop. This keeps the explorer's /governance pages human-readable without
// any indexer-side proto dependency.
package cosmos

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
)

// GovProposal is the slim DTO consumed by the runner.
type GovProposal struct {
	ID         int64
	Status     string
	Title      string
	Summary    string
	Proposer   string
	SubmitTime string
	Messages   json.RawMessage
}

type govProposalsResp struct {
	Proposals []struct {
		ID       string          `json:"id"`
		LegacyID string          `json:"proposal_id"` // v1beta1 fallback
		Status   string          `json:"status"`
		Title    string          `json:"title"`
		Summary  string          `json:"summary"`
		Proposer string          `json:"proposer"`
		Submit   string          `json:"submit_time"`
		Messages json.RawMessage `json:"messages"`
		// metadata may be a string (gov v1 — typically an ipfs:// URI) or a
		// nested object (legacy v1beta1 content). We capture the raw bytes
		// and best-effort decode below.
		Metadata json.RawMessage `json:"metadata"`
	} `json:"proposals"`
	Pagination struct {
		NextKey string `json:"next_key"`
	} `json:"pagination"`
}

// parseMetadata extracts {title, summary} from the heterogeneous metadata
// field. Returns ("", "") for unrecognised payloads (eg. an ipfs URI).
func parseMetadata(raw json.RawMessage) (string, string) {
	if len(raw) == 0 {
		return "", ""
	}
	if raw[0] == '"' {
		// plain string — opaque to us
		return "", ""
	}
	var obj struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", ""
	}
	return obj.Title, obj.Summary
}

// FetchGovProposals walks every page of the gov module's proposal list. The
// ordering is ascending by id; we cap at 5000 entries as a safety net.
func (c *Client) FetchGovProposals(ctx context.Context) ([]GovProposal, error) {
	out := make([]GovProposal, 0, 64)
	var nextKey string
	for {
		q := url.Values{}
		q.Set("pagination.limit", "100")
		if nextKey != "" {
			q.Set("pagination.key", nextKey)
		}
		var resp govProposalsResp
		// Try v1 first; fall back to v1beta1 if the node only ships the legacy
		// route. We tolerate either by treating an empty proposal slice + no
		// error as "try the other route".
		if err := c.GetREST(ctx, "/cosmos/gov/v1/proposals", q, &resp); err != nil || len(resp.Proposals) == 0 {
			if err2 := c.GetREST(ctx, "/cosmos/gov/v1beta1/proposals", q, &resp); err2 != nil {
				if err != nil {
					return nil, err
				}
				return nil, err2
			}
		}
		for _, p := range resp.Proposals {
			idStr := p.ID
			if idStr == "" {
				idStr = p.LegacyID
			}
			id, _ := strconv.ParseInt(idStr, 10, 64)
			if id == 0 {
				continue
			}
			title := p.Title
			summary := p.Summary
			if title == "" || summary == "" {
				mt, ms := parseMetadata(p.Metadata)
				if title == "" {
					title = mt
				}
				if summary == "" {
					summary = ms
				}
			}
			out = append(out, GovProposal{
				ID:         id,
				Status:     p.Status,
				Title:      title,
				Summary:    summary,
				Proposer:   p.Proposer,
				SubmitTime: p.Submit,
				Messages:   p.Messages,
			})
		}
		if resp.Pagination.NextKey == "" {
			break
		}
		nextKey = resp.Pagination.NextKey
		if len(out) > 5000 {
			break
		}
	}
	return out, nil
}
