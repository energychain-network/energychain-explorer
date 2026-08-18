package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeRwatoken handles rwatoken_token / _supply / _transfer / _compliance /
// _snapshot / _distribution / _pool / _redemption events.
func decodeRwatoken(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	tokenID := attrStr(a, "token_id")
	account := attrStr(a, "account")
	from := attrStr(a, "from")
	to := attrStr(a, "to")
	amount := firstNonEmpty(attrStr(a, "amount"), attrStr(a, "payout"))
	refID := firstNonEmpty(attrStr(a, "snapshot_id"), attrStr(a, "distribution_id"), attrStr(a, "redemption_id"))

	if _, err := tx.Exec(ctx, `
		INSERT INTO rwatoken_events (event_type, action, token_id, account, addr_from, addr_to, amount, ref_id, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		ev.Type, action, tokenID, account, from, to, nnum(amount), refID, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "rwatoken_token":
		m := findMsg(msgs, "MsgCreateToken", "MsgUpdateToken", "MsgSetTokenStatus")
		status := ""
		if action == "create" {
			status = "TOKEN_STATUS_ACTIVE"
		} else if action == "set_status" {
			status = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO rwatoken_tokens (id, symbol, name, admin, asset_class, decimals, status, settlement_denom, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (id) DO UPDATE SET
			  symbol=CASE WHEN EXCLUDED.symbol<>'' THEN EXCLUDED.symbol ELSE rwatoken_tokens.symbol END,
			  name=CASE WHEN EXCLUDED.name<>'' THEN EXCLUDED.name ELSE rwatoken_tokens.name END,
			  admin=CASE WHEN EXCLUDED.admin<>'' THEN EXCLUDED.admin ELSE rwatoken_tokens.admin END,
			  asset_class=CASE WHEN EXCLUDED.asset_class<>'' THEN EXCLUDED.asset_class ELSE rwatoken_tokens.asset_class END,
			  decimals=GREATEST(EXCLUDED.decimals, rwatoken_tokens.decimals),
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE rwatoken_tokens.status END,
			  settlement_denom=CASE WHEN EXCLUDED.settlement_denom<>'' THEN EXCLUDED.settlement_denom ELSE rwatoken_tokens.settlement_denom END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			firstNonEmpty(tokenID, attrStr(a, "token_id")), msgStr(m, "symbol"), msgStr(m, "name"),
			msgStr(m, "admin"), msgStr(m, "asset_class"), msgInt(m, "decimals"), status,
			msgStr(m, "settlement_denom"), height, blockTime)
		return err

	case "rwatoken_snapshot":
		_, err := tx.Exec(ctx, `
			INSERT INTO rwatoken_snapshots (id, token_id, total_supply, created_height, block_time)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`,
			attrStr(a, "snapshot_id"), tokenID, nnum(amount), height, blockTime)
		return err

	case "rwatoken_distribution":
		if action == "create" {
			_, err := tx.Exec(ctx, `
				INSERT INTO rwatoken_distributions (id, token_id, snapshot_id, total_amount, created_height, block_time)
				VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (id) DO NOTHING`,
				attrStr(a, "distribution_id"), tokenID, msgStr(findMsg(msgs, "MsgCreateDistribution"), "snapshot_id"),
				nnum(amount), height, blockTime)
			return err
		}

	case "rwatoken_redemption":
		switch action {
		case "request":
			_, err := tx.Exec(ctx, `
				INSERT INTO rwatoken_redemptions (id, token_id, holder, units, payout, status, created_height, block_time)
				VALUES ($1,$2,$3,$4,$5,'REDEMPTION_STATUS_PENDING',$6,$7) ON CONFLICT (id) DO NOTHING`,
				attrStr(a, "redemption_id"), tokenID, account,
				nnum(msgStr(findMsg(msgs, "MsgRequestRedemption"), "units")), nnum(attrStr(a, "payout")), height, blockTime)
			return err
		case "execute":
			_, err := tx.Exec(ctx, `UPDATE rwatoken_redemptions SET status='REDEMPTION_STATUS_SETTLED' WHERE id=$1`, attrStr(a, "redemption_id"))
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE rwatoken_redemptions SET status='REDEMPTION_STATUS_CANCELLED' WHERE id=$1`, attrStr(a, "redemption_id"))
			return err
		}
	}
	return nil
}
