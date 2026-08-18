package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeMincast handles mincast_market / _trade / _transfer / _treasury /
// _invest events.
func decodeMincast(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	marketID := attrStr(a, "market_id")
	account := attrStr(a, "account")
	from := attrStr(a, "from")
	to := attrStr(a, "to")
	amount := firstNonEmpty(attrStr(a, "amount"), attrStr(a, "settlement"))
	units := attrStr(a, "units")
	investID := attrStr(a, "invest_id")

	if _, err := tx.Exec(ctx, `
		INSERT INTO mincast_events (event_type, action, market_id, account, addr_from, addr_to, amount, units, invest_id, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		ev.Type, action, marketID, account, from, to, nnum(amount), nnum(units), investID, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "mincast_market":
		m := findMsg(msgs, "MsgCreateMarket", "MsgUpdateMarket", "MsgSetMarketStatus")
		status := ""
		if action == "create" {
			status = "MARKET_STATUS_ACTIVE"
		} else if action == "status" {
			status = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO mincast_markets (id, denom, name, admin, settlement_denom, floor_price, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET
			  denom=CASE WHEN EXCLUDED.denom<>'' THEN EXCLUDED.denom ELSE mincast_markets.denom END,
			  name=CASE WHEN EXCLUDED.name<>'' THEN EXCLUDED.name ELSE mincast_markets.name END,
			  admin=CASE WHEN EXCLUDED.admin<>'' THEN EXCLUDED.admin ELSE mincast_markets.admin END,
			  settlement_denom=CASE WHEN EXCLUDED.settlement_denom<>'' THEN EXCLUDED.settlement_denom ELSE mincast_markets.settlement_denom END,
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE mincast_markets.status END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			firstNonEmpty(marketID, attrStr(a, "denom")), firstNonEmpty(attrStr(a, "denom"), msgStr(m, "denom")),
			msgStr(m, "name"), msgStr(m, "admin"), msgStr(m, "settlement_denom"),
			nnum(msgStr(m, "initial_price")), status, height, blockTime)
		return err

	case "mincast_trade", "mincast_treasury":
		if fp := attrStr(a, "floor_price"); fp != "" && marketID != "" {
			_, err := tx.Exec(ctx, `
				UPDATE mincast_markets SET floor_price=$2::numeric, updated_height=$3, block_time=$4 WHERE id=$1`,
				marketID, fp, height, blockTime)
			return err
		}

	case "mincast_invest":
		switch action {
		case "open":
			m := findMsg(msgs, "MsgOpenInvest")
			_, err := tx.Exec(ctx, `
				INSERT INTO mincast_invests (id, market_id, investor, principal_units, yield, apy_bps, status, opened_height, block_time)
				VALUES ($1,$2,$3,$4,$5,$6,'INVEST_STATUS_ACTIVE',$7,$8) ON CONFLICT (id) DO NOTHING`,
				investID, marketID, account, nnum(units), nnum(attrStr(a, "yield")), msgInt(m, "apy_bps"), height, blockTime)
			return err
		case "close":
			_, err := tx.Exec(ctx, `UPDATE mincast_invests SET status='INVEST_STATUS_REDEEMED' WHERE id=$1`, investID)
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE mincast_invests SET status='INVEST_STATUS_CANCELLED' WHERE id=$1`, investID)
			return err
		}
	}
	return nil
}
