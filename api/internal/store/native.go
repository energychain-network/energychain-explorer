package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// qmaps runs a query and returns each row as a name->value map. Columns named
// "tx_hash" (BYTEA) are hex-encoded; a column named "attrs" (selected as text)
// is parsed back into a JSON object. NUMERIC columns should be cast ::text in
// the SQL so they serialise cleanly.
func (s *Store) qmaps(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := rows.FieldDescriptions()
	out := []map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			name := string(c.Name)
			v := vals[i]
			switch name {
			case "tx_hash":
				if b, ok := v.([]byte); ok && len(b) > 0 {
					m["tx_hash"] = "0x" + bytesToHex(b)
				}
				continue
			case "attrs":
				if str, ok := v.(string); ok && str != "" {
					var a map[string]any
					if json.Unmarshal([]byte(str), &a) == nil {
						m["attrs"] = a
						continue
					}
				}
				m["attrs"] = v
				continue
			}
			m[name] = v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// nativeQueries are the whitelisted single-parameter ($1 = limit) list queries
// for the 9 native modules. State tables power the list pages; *_events power
// the activity feeds.
var nativeQueries = map[string]string{
	// identity
	"identity/accounts":   `SELECT address, did, kyc_cleared, accredited, jurisdiction, status, registrar, updated_height, block_time FROM identity_accounts ORDER BY updated_height DESC LIMIT $1`,
	"identity/sanctions":  `SELECT address, list_source, reason, active, updated_height, block_time FROM identity_sanctions ORDER BY updated_height DESC LIMIT $1`,
	"identity/policies":   `SELECT id, owner, description, require_kyc, require_accredited, deny_frozen, paused, updated_height, block_time FROM identity_policies ORDER BY updated_height DESC LIMIT $1`,
	"identity/registrars": `SELECT address, display_name, added_by, active, updated_height, block_time FROM identity_registrars ORDER BY updated_height DESC LIMIT $1`,
	"identity/activity":   `SELECT id, event_type, action, subject, attrs::text AS attrs, height, block_time, tx_hash FROM identity_events ORDER BY height DESC LIMIT $1`,

	// assethub
	"assethub/providers": `SELECT address, role, display_name, bond::text AS bond, status, updated_height, block_time FROM assethub_providers ORDER BY updated_height DESC LIMIT $1`,
	"assethub/devices":   `SELECT id, operator, device_type, jurisdiction, status, updated_height, block_time FROM assethub_devices ORDER BY updated_height DESC LIMIT $1`,
	"assethub/readings":  `SELECT id, device_id, provider, period_start, period_end, unit, iot_value::text AS iot_value, operational_value::text AS operational_value, verified, height, block_time, tx_hash FROM assethub_readings ORDER BY height DESC LIMIT $1`,
	"assethub/topics":    `SELECT id, description, min_sources, value::text AS value, source_count, updated_height, block_time FROM assethub_topics ORDER BY updated_height DESC LIMIT $1`,
	"assethub/activity":  `SELECT id, event_type, action, subject, attrs::text AS attrs, height, block_time, tx_hash FROM assethub_events ORDER BY height DESC LIMIT $1`,

	// stableusd
	"stableusd/denoms":      `SELECT id, symbol, decimals, peg_currency, admin, status, policy_id, updated_height, block_time FROM stableusd_denoms ORDER BY updated_height DESC LIMIT $1`,
	"stableusd/redemptions": `SELECT id, denom_id, holder, amount::text AS amount, status, memo, created_height, block_time FROM stableusd_redemptions ORDER BY created_height DESC LIMIT $1`,
	"stableusd/events":      `SELECT id, event_type, action, denom, account, addr_from, addr_to, amount::text AS amount, redemption_id, height, block_time, tx_hash FROM stableusd_events ORDER BY height DESC LIMIT $1`,
	"stableusd/activity":    `SELECT id, event_type, action, denom, account, addr_from, addr_to, amount::text AS amount, redemption_id, height, block_time, tx_hash FROM stableusd_events ORDER BY height DESC LIMIT $1`,

	// rwatoken
	"rwatoken/tokens":        `SELECT id, symbol, name, admin, asset_class, decimals, status, settlement_denom, updated_height, block_time FROM rwatoken_tokens ORDER BY updated_height DESC LIMIT $1`,
	"rwatoken/distributions": `SELECT id, token_id, snapshot_id, total_amount::text AS total_amount, created_height, block_time FROM rwatoken_distributions ORDER BY created_height DESC LIMIT $1`,
	"rwatoken/redemptions":   `SELECT id, token_id, holder, units::text AS units, payout::text AS payout, status, created_height, block_time FROM rwatoken_redemptions ORDER BY created_height DESC LIMIT $1`,
	"rwatoken/activity":      `SELECT id, event_type, action, token_id, account, addr_from, addr_to, amount::text AS amount, ref_id, attrs::text AS attrs, height, block_time, tx_hash FROM rwatoken_events ORDER BY height DESC LIMIT $1`,

	// offering
	"offering/offerings":     `SELECT id, token_id, issuer, unit_price::text AS unit_price, soft_cap::text AS soft_cap, hard_cap::text AS hard_cap, raised::text AS raised, status, created_height, block_time FROM offering_offerings ORDER BY created_height DESC LIMIT $1`,
	"offering/subscriptions": `SELECT offering_id, investor, contributed::text AS contributed, units::text AS units, updated_height, block_time FROM offering_subscriptions ORDER BY updated_height DESC LIMIT $1`,
	"offering/activity":      `SELECT id, event_type, action, offering_id, investor, amount::text AS amount, units::text AS units, status, height, block_time, tx_hash FROM offering_events ORDER BY height DESC LIMIT $1`,

	// mincast
	"mincast/markets":  `SELECT id, denom, name, admin, settlement_denom, floor_price::text AS floor_price, status, updated_height, block_time FROM mincast_markets ORDER BY updated_height DESC LIMIT $1`,
	"mincast/invests":  `SELECT id, market_id, investor, principal_units::text AS principal_units, yield::text AS yield, apy_bps, status, opened_height, block_time FROM mincast_invests ORDER BY opened_height DESC LIMIT $1`,
	"mincast/activity": `SELECT id, event_type, action, market_id, account, addr_from, addr_to, amount::text AS amount, units::text AS units, invest_id, attrs::text AS attrs, height, block_time, tx_hash FROM mincast_events ORDER BY height DESC LIMIT $1`,

	// market
	"market/markets":  `SELECT id, base_denom, quote_denom, fee_bps, status, last_clearing_price::text AS last_clearing_price, updated_height, block_time FROM market_markets ORDER BY updated_height DESC LIMIT $1`,
	"market/orders":   `SELECT id, market_id, owner, side, price::text AS price, quantity::text AS quantity, filled::text AS filled, status, created_height, block_time FROM market_orders ORDER BY created_height DESC LIMIT $1`,
	"market/clears":   `SELECT id, market_id, price::text AS price, qty::text AS qty, height, block_time FROM market_clears ORDER BY height DESC LIMIT $1`,
	"market/activity": `SELECT id, event_type, action, market_id, order_id, owner, side, price::text AS price, qty::text AS qty, height, block_time, tx_hash FROM market_events ORDER BY height DESC LIMIT $1`,

	// automation
	"automation/schedules": `SELECT id, creator, action_kind, target_id, next_run, status, runs_done, updated_height, block_time FROM automation_schedules ORDER BY updated_height DESC LIMIT $1`,
	"automation/streams":   `SELECT id, sender, receiver, denom, deposit::text AS deposit, withdrawn::text AS withdrawn, status, updated_height, block_time FROM automation_streams ORDER BY updated_height DESC LIMIT $1`,
	"automation/activity":  `SELECT id, event_type, action, schedule_id, stream_id, addr_from, addr_to, amount::text AS amount, status, error, height, block_time, tx_hash FROM automation_events ORDER BY height DESC LIMIT $1`,

	// bridge
	"bridge/chains":   `SELECT id, name, chain_ref, threshold, status, updated_height, block_time FROM bridge_chains ORDER BY updated_height DESC LIMIT $1`,
	"bridge/assets":   `SELECT id, denom, status, updated_height, block_time FROM bridge_assets ORDER BY updated_height DESC LIMIT $1`,
	"bridge/inbound":  `SELECT id, src_chain_id, src_nonce, recipient, asset_id, amount::text AS amount, status, created_height, block_time FROM bridge_inbound ORDER BY created_height DESC LIMIT $1`,
	"bridge/outbound": `SELECT nonce, sender, asset_id, amount::text AS amount, dest_chain_id, dest_addr, created_height, block_time FROM bridge_outbound ORDER BY created_height DESC LIMIT $1`,
	"bridge/activity": `SELECT id, event_type, action, chain_id, asset_id, nonce, inbound_id, attestor, amount::text AS amount, status, height, block_time, tx_hash FROM bridge_events ORDER BY height DESC LIMIT $1`,
}

// NativeList runs a whitelisted native-module list query.
func (s *Store) NativeList(ctx context.Context, key string, limit int) ([]map[string]any, error) {
	sql, ok := nativeQueries[key]
	if !ok {
		return nil, fmt.Errorf("unknown native list %q", key)
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	return s.qmaps(ctx, sql, limit)
}

// nativeEntity describes how to fetch one entity's state row + event timeline.
type nativeEntity struct {
	infoSQL   string // $1 = id; returns a single state row (may be empty)
	eventsSQL string // $1 = id; ordered ascending timeline
	extraSQL  string // optional secondary list (e.g. readings, clears); $1 = id
	extraKey  string // JSON key for the extra list
}

var nativeEntities = map[string]nativeEntity{
	"identity": {
		infoSQL:   `SELECT address, did, kyc_cleared, accredited, jurisdiction, status, registrar, updated_height, block_time FROM identity_accounts WHERE address=$1`,
		eventsSQL: `SELECT id, event_type, action, subject, attrs::text AS attrs, height, block_time, tx_hash FROM identity_events WHERE subject=$1 ORDER BY height ASC LIMIT 500`,
	},
	"assethub_device": {
		infoSQL:   `SELECT id, operator, device_type, jurisdiction, status, updated_height, block_time FROM assethub_devices WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, subject, attrs::text AS attrs, height, block_time, tx_hash FROM assethub_events WHERE subject=$1 ORDER BY height ASC LIMIT 500`,
		extraSQL:  `SELECT id, device_id, provider, period_start, period_end, unit, iot_value::text AS iot_value, operational_value::text AS operational_value, verified, height, block_time, tx_hash FROM assethub_readings WHERE device_id=$1 ORDER BY height DESC LIMIT 200`,
		extraKey:  "readings",
	},
	"assethub_provider": {
		infoSQL:   `SELECT address, role, display_name, bond::text AS bond, status, updated_height, block_time FROM assethub_providers WHERE address=$1`,
		eventsSQL: `SELECT id, event_type, action, subject, attrs::text AS attrs, height, block_time, tx_hash FROM assethub_events WHERE subject=$1 ORDER BY height ASC LIMIT 500`,
	},
	"stableusd_denom": {
		infoSQL:   `SELECT id, symbol, decimals, peg_currency, admin, status, policy_id, updated_height, block_time FROM stableusd_denoms WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, denom, account, addr_from, addr_to, amount::text AS amount, redemption_id, height, block_time, tx_hash FROM stableusd_events WHERE denom=$1 ORDER BY height ASC LIMIT 500`,
	},
	"rwatoken": {
		infoSQL:   `SELECT id, symbol, name, admin, asset_class, decimals, status, settlement_denom, updated_height, block_time FROM rwatoken_tokens WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, token_id, account, addr_from, addr_to, amount::text AS amount, ref_id, attrs::text AS attrs, height, block_time, tx_hash FROM rwatoken_events WHERE token_id=$1 ORDER BY height ASC LIMIT 500`,
	},
	"offering": {
		infoSQL:   `SELECT id, token_id, issuer, unit_price::text AS unit_price, soft_cap::text AS soft_cap, hard_cap::text AS hard_cap, raised::text AS raised, status, created_height, block_time FROM offering_offerings WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, offering_id, investor, amount::text AS amount, units::text AS units, status, height, block_time, tx_hash FROM offering_events WHERE offering_id=$1 ORDER BY height ASC LIMIT 500`,
		extraSQL:  `SELECT offering_id, investor, contributed::text AS contributed, units::text AS units, updated_height, block_time FROM offering_subscriptions WHERE offering_id=$1 ORDER BY updated_height DESC LIMIT 200`,
		extraKey:  "subscriptions",
	},
	"mincast": {
		infoSQL:   `SELECT id, denom, name, admin, settlement_denom, floor_price::text AS floor_price, status, updated_height, block_time FROM mincast_markets WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, market_id, account, addr_from, addr_to, amount::text AS amount, units::text AS units, invest_id, attrs::text AS attrs, height, block_time, tx_hash FROM mincast_events WHERE market_id=$1 ORDER BY height ASC LIMIT 500`,
	},
	"market": {
		infoSQL:   `SELECT id, base_denom, quote_denom, fee_bps, status, last_clearing_price::text AS last_clearing_price, updated_height, block_time FROM market_markets WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, market_id, order_id, owner, side, price::text AS price, qty::text AS qty, height, block_time, tx_hash FROM market_events WHERE market_id=$1 ORDER BY height ASC LIMIT 500`,
		extraSQL:  `SELECT id, market_id, price::text AS price, qty::text AS qty, height, block_time FROM market_clears WHERE market_id=$1 ORDER BY height DESC LIMIT 200`,
		extraKey:  "clears",
	},
	"automation_stream": {
		infoSQL:   `SELECT id, sender, receiver, denom, deposit::text AS deposit, withdrawn::text AS withdrawn, status, updated_height, block_time FROM automation_streams WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, schedule_id, stream_id, addr_from, addr_to, amount::text AS amount, status, error, height, block_time, tx_hash FROM automation_events WHERE stream_id=$1 ORDER BY height ASC LIMIT 500`,
	},
	"automation_schedule": {
		infoSQL:   `SELECT id, creator, action_kind, target_id, next_run, status, runs_done, updated_height, block_time FROM automation_schedules WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, schedule_id, stream_id, addr_from, addr_to, amount::text AS amount, status, error, height, block_time, tx_hash FROM automation_events WHERE schedule_id=$1 ORDER BY height ASC LIMIT 500`,
	},
	"bridge_inbound": {
		infoSQL:   `SELECT id, src_chain_id, src_nonce, recipient, asset_id, amount::text AS amount, status, created_height, block_time FROM bridge_inbound WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, chain_id, asset_id, nonce, inbound_id, attestor, amount::text AS amount, status, height, block_time, tx_hash FROM bridge_events WHERE inbound_id=$1 ORDER BY height ASC LIMIT 500`,
	},
	"bridge_chain": {
		infoSQL:   `SELECT id, name, chain_ref, threshold, status, updated_height, block_time FROM bridge_chains WHERE id=$1`,
		eventsSQL: `SELECT id, event_type, action, chain_id, asset_id, nonce, inbound_id, attestor, amount::text AS amount, status, height, block_time, tx_hash FROM bridge_events WHERE chain_id=$1 ORDER BY height ASC LIMIT 500`,
	},
}

// NativeEntity returns {info, events, [extra]} for a native-module entity.
func (s *Store) NativeEntity(ctx context.Context, kind, id string) (map[string]any, error) {
	def, ok := nativeEntities[kind]
	if !ok {
		return nil, fmt.Errorf("unknown entity kind %q", kind)
	}
	info, err := s.qmaps(ctx, def.infoSQL, id)
	if err != nil {
		return nil, err
	}
	events, err := s.qmaps(ctx, def.eventsSQL, id)
	if err != nil {
		return nil, err
	}
	if len(info) == 0 && len(events) == 0 {
		return nil, fmt.Errorf("not found")
	}
	out := map[string]any{"id": id, "events": events}
	if len(info) > 0 {
		out["info"] = info[0]
	}
	if def.extraSQL != "" {
		extra, err := s.qmaps(ctx, def.extraSQL, id)
		if err == nil {
			out[def.extraKey] = extra
		}
	}
	return out, nil
}
