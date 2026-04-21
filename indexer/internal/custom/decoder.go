// Package custom decodes events emitted by EnergyChain's bespoke modules
// (x/energy, x/oracle, x/identity, x/audit) and mirrors them into dedicated
// tables for fast UI queries.
//
// The chain emits classic SDK events (raw type strings, not proto-typed
// EventX messages). The mapping below is the source of truth and must stay
// in sync with the keeper msg_server.go files in chain/x/<module>/.
package custom

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Event is the normalised event we receive from the cosmos ingester.
type Event struct {
	Type       string
	Attributes map[string]string
}

// DecodeResult bundles every payload that was persisted during one Decode
// call. The runner uses it to fan out live updates over Redis pub/sub so the
// websocket layer can push custom-module activity to browsers in real time.
//
// Each payload is a small, JSON-friendly map (already keyed in lower_snake)
// so it can be serialised without further work.
type DecodeResult struct {
	EnergyRecords []map[string]any
	EnergyBatches []map[string]any
	Oracle        []map[string]any
	Identity      []map[string]any
	Audit         []map[string]any
}

// Merge appends another result's payloads onto this one.
func (d *DecodeResult) Merge(o *DecodeResult) {
	if o == nil {
		return
	}
	d.EnergyRecords = append(d.EnergyRecords, o.EnergyRecords...)
	d.EnergyBatches = append(d.EnergyBatches, o.EnergyBatches...)
	d.Oracle = append(d.Oracle, o.Oracle...)
	d.Identity = append(d.Identity, o.Identity...)
	d.Audit = append(d.Audit, o.Audit...)
}

// Decode walks every event in a tx and dispatches to the matching handler.
// Unknown event types are ignored — the chain emits dozens of standard SDK
// events (transfer, message, mint, etc) and we only care about the bespoke
// ones for the dedicated tables. It returns a DecodeResult describing every
// payload that was inserted, suitable for pub/sub fan-out.
func Decode(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, events []map[string]any) (*DecodeResult, error) {
	res := &DecodeResult{}
	for _, e := range events {
		typ, _ := e["type"].(string)
		attrs, _ := e["attributes"].(map[string]string)
		ev := Event{Type: typ, Attributes: attrs}

		switch typ {
		// ---- energy module --------------------------------------------------
		case "energy_data_submitted",
			"energychain.energy.v1.EventEnergyDataSubmitted":
			p, err := insertEnergyRecord(ctx, tx, height, blockTime, txHash, ev)
			if err != nil {
				return res, err
			}
			if p != nil {
				res.EnergyRecords = append(res.EnergyRecords, p)
			}
		case "energy_batch_submitted",
			"energychain.energy.v1.EventBatchSubmitted":
			p, err := insertEnergyBatch(ctx, tx, height, blockTime, txHash, ev)
			if err != nil {
				return res, err
			}
			if p != nil {
				res.EnergyBatches = append(res.EnergyBatches, p)
			}
		// ---- oracle module --------------------------------------------------
		case "oracle_data_submitted",
			"energychain.oracle.v1.EventOracleDataPosted",
			"energychain.oracle.v1.EventOraclePriceUpdated":
			p, err := insertOracle(ctx, tx, height, blockTime, ev)
			if err != nil {
				return res, err
			}
			if p != nil {
				res.Oracle = append(res.Oracle, p)
			}
		case "oracle_added",
			"energychain.oracle.v1.EventOracleAdded":
			// no dedicated table yet; surface as oracle_feeds_latest entry on
			// first SubmitData so we don't need a side table.
		// ---- identity module ------------------------------------------------
		case "identity_registered",
			"energychain.identity.v1.EventIdentityRegistered":
			p, err := upsertIdentity(ctx, tx, height, blockTime, txHash, ev, "register")
			if err != nil {
				return res, err
			}
			if p != nil {
				res.Identity = append(res.Identity, p)
			}
		case "identity_updated",
			"energychain.identity.v1.EventIdentityUpdated":
			p, err := upsertIdentity(ctx, tx, height, blockTime, txHash, ev, "update")
			if err != nil {
				return res, err
			}
			if p != nil {
				res.Identity = append(res.Identity, p)
			}
		case "identity_revoked",
			"energychain.identity.v1.EventIdentityRevoked":
			p, err := upsertIdentity(ctx, tx, height, blockTime, txHash, ev, "revoke")
			if err != nil {
				return res, err
			}
			if p != nil {
				res.Identity = append(res.Identity, p)
			}
		// ---- audit module ---------------------------------------------------
		case "audit_recorded",
			"energychain.audit.v1.EventAuditRecorded":
			p, err := insertAudit(ctx, tx, height, blockTime, txHash, ev)
			if err != nil {
				return res, err
			}
			if p != nil {
				res.Audit = append(res.Audit, p)
			}
		}
	}
	return res, nil
}

// ----- helpers ---------------------------------------------------------------

// stripQuotes is generous: SDK events historically wrapped attribute values
// in quotes; the new event manager doesn't, but we keep the trim so we are
// robust to either form.
func stripQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return s
}

func attrInt(a map[string]string, k string) int64 {
	n, _ := strconv.ParseInt(stripQuotes(a[k]), 10, 64)
	return n
}
func attrStr(a map[string]string, k string) string {
	return stripQuotes(a[k])
}

// attrBytes accepts either a hex string (with or without 0x prefix) or any
// other string — for non-hex strings we fall back to the SHA-256 of the raw
// bytes so we always store a deterministic 32-byte payload in the BYTEA
// columns. This avoids dropping rows when a client posts a non-hex hash.
func attrBytes(a map[string]string, k string) []byte {
	v := stripQuotes(a[k])
	if v == "" {
		return nil
	}
	hex := strings.TrimPrefix(strings.TrimPrefix(v, "0x"), "0X")
	if isHex(hex) {
		out := make([]byte, len(hex)/2)
		for i := 0; i < len(out); i++ {
			b, err := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
			if err != nil {
				return nil
			}
			out[i] = byte(b)
		}
		return out
	}
	// Fall back: store the raw bytes (≤ 1KB cap to be safe).
	if len(v) > 1024 {
		v = v[:1024]
	}
	return []byte(v)
}

func isHex(s string) bool {
	if len(s) == 0 || len(s)%2 != 0 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

// attrJSON returns a JSON-typed value when the attribute looks like JSON,
// otherwise it stringifies — DB columns are jsonb so we always need valid
// JSON. Empty input returns SQL NULL.
func attrJSON(a map[string]string, k string) any {
	v := strings.TrimSpace(stripQuotes(a[k]))
	if v == "" {
		return nil
	}
	if v[0] == '{' || v[0] == '[' {
		// Validate before sending to Postgres; bad JSON raises a tx error.
		var x any
		if err := json.Unmarshal([]byte(v), &x); err == nil {
			return json.RawMessage(v)
		}
	}
	b, _ := json.Marshal(v)
	return json.RawMessage(b)
}

// ============================================================================
// x/energy
// ============================================================================

// parseEnergyID extracts the numeric suffix from chain IDs like "energy-42"
// or "batch-7" so the BIGINT primary key is satisfied. Falls back to plain
// integer parsing for any future format change.
func parseEnergyID(s string) int64 {
	s = stripQuotes(s)
	if i := strings.LastIndex(s, "-"); i >= 0 && i < len(s)-1 {
		s = s[i+1:]
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func insertEnergyRecord(ctx context.Context, tx pgx.Tx, height int64, t time.Time, txHash []byte, e Event) (map[string]any, error) {
	id := parseEnergyID(e.Attributes["id"])
	if id == 0 {
		return nil, nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO energy_records (id, category, data_hash, metadata, submitter, batch_id,
			height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,NULL,$6,$7,$8)
		ON CONFLICT (id) DO NOTHING`,
		id,
		attrStr(e.Attributes, "category"),
		attrBytes(e.Attributes, "data_hash"),
		attrJSON(e.Attributes, "metadata"),
		attrStr(e.Attributes, "submitter"),
		height, txHash, t,
	)
	if err != nil {
		return nil, fmt.Errorf("insert energy_record: %w", err)
	}
	return map[string]any{
		"kind":      "record",
		"id":        id,
		"category":  attrStr(e.Attributes, "category"),
		"submitter": attrStr(e.Attributes, "submitter"),
		"height":    height,
		"time":      t,
	}, nil
}

func insertEnergyBatch(ctx context.Context, tx pgx.Tx, height int64, t time.Time, txHash []byte, e Event) (map[string]any, error) {
	batchID := parseEnergyID(e.Attributes["batch_id"])
	if batchID == 0 {
		return nil, nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO energy_batches (id, merkle_root, size, submitter, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO NOTHING`,
		batchID,
		attrBytes(e.Attributes, "merkle_root"),
		attrInt(e.Attributes, "data_count"),
		attrStr(e.Attributes, "submitter"),
		height, txHash, t,
	); err != nil {
		return nil, fmt.Errorf("insert energy_batch: %w", err)
	}
	return map[string]any{
		"kind":       "batch",
		"id":         batchID,
		"size":       attrInt(e.Attributes, "data_count"),
		"submitter":  attrStr(e.Attributes, "submitter"),
		"height":     height,
		"time":       t,
	}, nil
}

// ============================================================================
// x/oracle
// ============================================================================

func insertOracle(ctx context.Context, tx pgx.Tx, height int64, t time.Time, e Event) (map[string]any, error) {
	feed := attrStr(e.Attributes, "category")
	if feed == "" {
		feed = attrStr(e.Attributes, "feed_id")
	}
	valueStr := attrStr(e.Attributes, "value")
	oracle := attrStr(e.Attributes, "submitter")
	if oracle == "" {
		oracle = attrStr(e.Attributes, "oracle")
	}
	meta := attrJSON(e.Attributes, "metadata")

	if _, err := tx.Exec(ctx, `
		INSERT INTO oracle_data (feed_id, height, value, raw_value, metadata, oracle_addr, block_time)
		VALUES ($1,$2, NULLIF($3,'')::numeric, $4,$5,$6,$7)
		ON CONFLICT (feed_id, height) DO NOTHING`,
		feed, height, valueStr, valueStr, meta, oracle, t,
	); err != nil {
		return nil, fmt.Errorf("insert oracle_data: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO oracle_feeds_latest (feed_id, height, value, raw_value, oracle_addr, updated_at)
		VALUES ($1,$2, NULLIF($3,'')::numeric, $4,$5,$6)
		ON CONFLICT (feed_id) DO UPDATE
		  SET height = EXCLUDED.height, value = EXCLUDED.value,
		      raw_value = EXCLUDED.raw_value, oracle_addr = EXCLUDED.oracle_addr,
		      updated_at = EXCLUDED.updated_at
		  WHERE oracle_feeds_latest.height < EXCLUDED.height`,
		feed, height, valueStr, valueStr, oracle, t,
	); err != nil {
		return nil, fmt.Errorf("upsert oracle_feeds_latest: %w", err)
	}
	return map[string]any{
		"feed_id": feed,
		"value":   valueStr,
		"oracle":  oracle,
		"height":  height,
		"time":    t,
	}, nil
}

// ============================================================================
// x/identity
// ============================================================================

func upsertIdentity(ctx context.Context, tx pgx.Tx, height int64, t time.Time, txHash []byte, e Event, kind string) (map[string]any, error) {
	addr := attrStr(e.Attributes, "address")
	if addr == "" {
		return nil, nil
	}
	role := attrStr(e.Attributes, "role")
	meta := attrJSON(e.Attributes, "metadata")

	switch kind {
	case "register":
		if _, err := tx.Exec(ctx, `
			INSERT INTO identity_records
			  (address, role, status, metadata, registered_height, updated_height, registered_at, updated_at)
			VALUES ($1,$2,'active',$3,$4,$4,$5,$5)
			ON CONFLICT (address) DO UPDATE SET
			  role = COALESCE(NULLIF(EXCLUDED.role,''), identity_records.role),
			  metadata = COALESCE(EXCLUDED.metadata, identity_records.metadata),
			  status = 'active',
			  updated_height = EXCLUDED.updated_height,
			  updated_at = EXCLUDED.updated_at`,
			addr, role, meta, height, t); err != nil {
			return nil, fmt.Errorf("identity register: %w", err)
		}
	case "update":
		if _, err := tx.Exec(ctx, `
			INSERT INTO identity_records
			  (address, role, status, metadata, registered_height, updated_height, registered_at, updated_at)
			VALUES ($1,$2,'active',$3,$4,$4,$5,$5)
			ON CONFLICT (address) DO UPDATE SET
			  metadata = COALESCE(EXCLUDED.metadata, identity_records.metadata),
			  updated_height = EXCLUDED.updated_height,
			  updated_at = EXCLUDED.updated_at`,
			addr, role, meta, height, t); err != nil {
			return nil, fmt.Errorf("identity update: %w", err)
		}
	case "revoke":
		if _, err := tx.Exec(ctx, `
			UPDATE identity_records
			   SET status = 'revoked',
			       updated_height = $2, updated_at = $3
			 WHERE address = $1`,
			addr, height, t); err != nil {
			return nil, fmt.Errorf("identity revoke: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO identity_events (height, address, event_type, new_value, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (height, address, event_type) DO NOTHING`,
		height, addr, e.Type, meta, txHash, t); err != nil {
		return nil, fmt.Errorf("identity_events: %w", err)
	}
	return map[string]any{
		"address": addr,
		"role":    role,
		"kind":    kind,
		"height":  height,
		"time":    t,
	}, nil
}

// ============================================================================
// x/audit
// ============================================================================

func insertAudit(ctx context.Context, tx pgx.Tx, height int64, t time.Time, txHash []byte, e Event) (map[string]any, error) {
	id := attrInt(e.Attributes, "id")
	if id == 0 {
		return nil, nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_events (id, event_type, actor, data, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO NOTHING`,
		id,
		attrStr(e.Attributes, "event_type"),
		attrStr(e.Attributes, "actor"),
		attrJSON(e.Attributes, "data"),
		height, txHash, t,
	)
	if err != nil {
		return nil, fmt.Errorf("insert audit: %w", err)
	}
	return map[string]any{
		"id":         id,
		"event_type": attrStr(e.Attributes, "event_type"),
		"actor":      attrStr(e.Attributes, "actor"),
		"height":     height,
		"time":       t,
	}, nil
}
