package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeBridge handles bridge_chain / bridge_asset / bridge_lock (outbound) /
// bridge_attest + bridge_release (inbound) events. lock/attest/release carry no
// `action` attribute.
func decodeBridge(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	chainID := attrStr(a, "chain_id")
	assetID := attrStr(a, "asset_id")
	nonce := attrStr(a, "nonce")
	inboundID := attrStr(a, "inbound_id")
	attestor := attrStr(a, "attestor")
	amount := attrStr(a, "amount")
	status := attrStr(a, "status")

	if _, err := tx.Exec(ctx, `
		INSERT INTO bridge_events (event_type, action, chain_id, asset_id, nonce, inbound_id, attestor, amount, status, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		ev.Type, action, chainID, assetID, nonce, inboundID, attestor, nnum(amount), status, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "bridge_chain":
		m := findMsg(msgs, "MsgRegisterChain", "MsgUpdateChain", "MsgSetChainStatus")
		st := ""
		if action == "register" {
			st = "CHAIN_STATUS_ACTIVE"
		} else if action == "status" {
			st = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO bridge_chains (id, name, chain_ref, threshold, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (id) DO UPDATE SET
			  name=CASE WHEN EXCLUDED.name<>'' THEN EXCLUDED.name ELSE bridge_chains.name END,
			  chain_ref=CASE WHEN EXCLUDED.chain_ref<>'' THEN EXCLUDED.chain_ref ELSE bridge_chains.chain_ref END,
			  threshold=GREATEST(EXCLUDED.threshold, bridge_chains.threshold),
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE bridge_chains.status END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			chainID, msgStr(m, "name"), msgStr(m, "chain_ref"), msgInt(m, "threshold"), st, height, blockTime)
		return err

	case "bridge_asset":
		m := findMsg(msgs, "MsgRegisterAsset", "MsgSetAssetStatus")
		st := ""
		if action == "register" {
			st = "ASSET_STATUS_ACTIVE"
		} else if action == "status" {
			st = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO bridge_assets (id, denom, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (id) DO UPDATE SET
			  denom=CASE WHEN EXCLUDED.denom<>'' THEN EXCLUDED.denom ELSE bridge_assets.denom END,
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE bridge_assets.status END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			assetID, firstNonEmpty(attrStr(a, "denom"), msgStr(m, "denom")), st, height, blockTime)
		return err

	case "bridge_lock":
		m := findMsg(msgs, "MsgLock")
		_, err := tx.Exec(ctx, `
			INSERT INTO bridge_outbound (nonce, sender, asset_id, amount, dest_chain_id, dest_addr, created_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (nonce) DO NOTHING`,
			nonce, attrStr(a, "sender"), assetID, nnum(amount), chainID, msgStr(m, "dest_addr"), height, blockTime)
		return err

	case "bridge_attest":
		m := findMsg(msgs, "MsgAttest")
		_, err := tx.Exec(ctx, `
			INSERT INTO bridge_inbound (id, src_chain_id, src_nonce, recipient, asset_id, amount, status, created_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET status=EXCLUDED.status, block_time=EXCLUDED.block_time`,
			inboundID, msgStr(m, "src_chain_id"), msgStr(m, "src_nonce"), msgStr(m, "recipient"),
			msgStr(m, "asset_id"), nnum(msgStr(m, "amount")), firstNonEmpty(status, "INBOUND_STATUS_PENDING"), height, blockTime)
		return err

	case "bridge_release":
		_, err := tx.Exec(ctx, `
			INSERT INTO bridge_inbound (id, recipient, asset_id, amount, status, created_height, block_time)
			VALUES ($1,$2,$3,$4,'INBOUND_STATUS_RELEASED',$5,$6)
			ON CONFLICT (id) DO UPDATE SET
			  recipient=CASE WHEN EXCLUDED.recipient<>'' THEN EXCLUDED.recipient ELSE bridge_inbound.recipient END,
			  asset_id=CASE WHEN EXCLUDED.asset_id<>'' THEN EXCLUDED.asset_id ELSE bridge_inbound.asset_id END,
			  amount=COALESCE(EXCLUDED.amount, bridge_inbound.amount),
			  status='INBOUND_STATUS_RELEASED',
			  block_time=EXCLUDED.block_time`,
			inboundID, attrStr(a, "recipient"), assetID, nnum(amount), height, blockTime)
		return err
	}
	return nil
}
