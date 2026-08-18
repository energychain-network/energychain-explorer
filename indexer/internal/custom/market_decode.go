package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeMarket handles market_market / market_order / market_clear events.
// market_clear is emitted in EndBlock (no tx, no action) when an FBA batch
// crosses; individual fills have no per-order event.
func decodeMarket(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	marketID := attrStr(a, "market_id")
	orderID := attrStr(a, "order_id")
	owner := attrStr(a, "owner")
	side := attrStr(a, "side")
	price := attrStr(a, "price")
	qty := attrStr(a, "qty")

	if ev.Type != "market_clear" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO market_events (event_type, action, market_id, order_id, owner, side, price, qty, attrs, height, tx_hash, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			ev.Type, action, marketID, orderID, owner, side, nnum(price), nnum(qty), attrsJSON(a), height, txHash, blockTime); err != nil {
			return err
		}
	}

	switch ev.Type {
	case "market_market":
		m := findMsg(msgs, "MsgCreateMarket", "MsgSetMarketStatus")
		status := ""
		if action == "create" {
			status = "MARKET_STATUS_ACTIVE"
		} else if action == "status" {
			status = msgStr(m, "status")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO market_markets (id, base_denom, quote_denom, fee_bps, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (id) DO UPDATE SET
			  base_denom=CASE WHEN EXCLUDED.base_denom<>'' THEN EXCLUDED.base_denom ELSE market_markets.base_denom END,
			  quote_denom=CASE WHEN EXCLUDED.quote_denom<>'' THEN EXCLUDED.quote_denom ELSE market_markets.quote_denom END,
			  fee_bps=GREATEST(EXCLUDED.fee_bps, market_markets.fee_bps),
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE market_markets.status END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			marketID, msgStr(m, "base_denom"), msgStr(m, "quote_denom"), msgInt(m, "fee_bps"), status, height, blockTime)
		return err

	case "market_order":
		switch action {
		case "place":
			_, err := tx.Exec(ctx, `
				INSERT INTO market_orders (id, market_id, owner, side, price, quantity, filled, status, created_height, block_time)
				VALUES ($1,$2,$3,$4,$5,$6,0,'ORDER_STATUS_OPEN',$7,$8)
				ON CONFLICT (id) DO UPDATE SET
				  market_id=EXCLUDED.market_id, owner=EXCLUDED.owner, side=EXCLUDED.side,
				  price=EXCLUDED.price, quantity=EXCLUDED.quantity, block_time=EXCLUDED.block_time`,
				orderID, marketID, owner, side, nnum(price), nnum(qty), height, blockTime)
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE market_orders SET status='ORDER_STATUS_CANCELLED' WHERE id=$1`, orderID)
			return err
		}

	case "market_clear":
		if _, err := tx.Exec(ctx, `
			INSERT INTO market_clears (market_id, price, qty, height, block_time)
			VALUES ($1,$2,$3,$4,$5)`,
			marketID, nnum(price), nnum(qty), height, blockTime); err != nil {
			return err
		}
		if price != "" && marketID != "" {
			_, err := tx.Exec(ctx, `
				UPDATE market_markets SET last_clearing_price=$2::numeric, updated_height=$3, block_time=$4 WHERE id=$1`,
				marketID, price, height, blockTime)
			return err
		}
	}
	return nil
}
