package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeStableusd handles stableusd_denom / _supply / _transfer / _compliance /
// _redemption events.
func decodeStableusd(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	denom := attrStr(a, "denom")
	account := attrStr(a, "account")
	from := attrStr(a, "from")
	to := attrStr(a, "to")
	amount := attrStr(a, "amount")
	redeemID := attrStr(a, "redemption_id")

	if _, err := tx.Exec(ctx, `
		INSERT INTO stableusd_events (event_type, action, denom, account, addr_from, addr_to, amount, redemption_id, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		ev.Type, action, denom, account, from, to, nnum(amount), redeemID, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "stableusd_denom":
		m := findMsg(msgs, "MsgCreateDenom", "MsgSetDenomStatus", "MsgBindReserve",
			"MsgAddMinter", "MsgRemoveMinter")
		status := ""
		if action == "create" {
			status = "DENOM_STATUS_ACTIVE"
		} else if action == "set_status" {
			status = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO stableusd_denoms (id, symbol, decimals, peg_currency, admin, status, policy_id, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET
			  symbol=CASE WHEN EXCLUDED.symbol<>'' THEN EXCLUDED.symbol ELSE stableusd_denoms.symbol END,
			  decimals=GREATEST(EXCLUDED.decimals, stableusd_denoms.decimals),
			  peg_currency=CASE WHEN EXCLUDED.peg_currency<>'' THEN EXCLUDED.peg_currency ELSE stableusd_denoms.peg_currency END,
			  admin=CASE WHEN EXCLUDED.admin<>'' THEN EXCLUDED.admin ELSE stableusd_denoms.admin END,
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE stableusd_denoms.status END,
			  policy_id=CASE WHEN EXCLUDED.policy_id<>'' THEN EXCLUDED.policy_id ELSE stableusd_denoms.policy_id END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			firstNonEmpty(denom, msgStr(m, "id")), msgStr(m, "symbol"), msgInt(m, "decimals"),
			msgStr(m, "peg_currency"), msgStr(m, "admin"), status, msgStr(m, "policy_id"), height, blockTime)
		return err

	case "stableusd_redemption":
		switch action {
		case "request":
			m := findMsg(msgs, "MsgRequestRedemption")
			_, err := tx.Exec(ctx, `
				INSERT INTO stableusd_redemptions (id, denom_id, holder, amount, status, memo, created_height, block_time)
				VALUES ($1,$2,$3,$4,'REDEMPTION_STATUS_PENDING',$5,$6,$7)
				ON CONFLICT (id) DO NOTHING`,
				redeemID, firstNonEmpty(denom, msgStr(m, "denom_id")), firstNonEmpty(account, msgStr(m, "holder")),
				nnum(msgStr(m, "amount")), msgStr(m, "memo"), height, blockTime)
			return err
		case "settle":
			_, err := tx.Exec(ctx, `UPDATE stableusd_redemptions SET status='REDEMPTION_STATUS_SETTLED' WHERE id=$1`, redeemID)
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE stableusd_redemptions SET status='REDEMPTION_STATUS_CANCELLED' WHERE id=$1`, redeemID)
			return err
		}
	}
	return nil
}
