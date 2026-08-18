package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeOffering handles offering / offering_subscription / offering_tranche /
// offering_return / offering_refund events (including EndBlock auto_close /
// auto_default on the bare `offering` type).
func decodeOffering(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	offeringID := attrStr(a, "offering_id")
	investor := attrStr(a, "investor")
	amount := attrStr(a, "amount")
	units := attrStr(a, "units")
	status := attrStr(a, "status")

	if _, err := tx.Exec(ctx, `
		INSERT INTO offering_events (event_type, action, offering_id, investor, amount, units, status, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		ev.Type, action, offeringID, investor, nnum(amount), nnum(units), status, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "offering":
		switch action {
		case "create":
			m := findMsg(msgs, "MsgCreateOffering")
			_, err := tx.Exec(ctx, `
				INSERT INTO offering_offerings (id, token_id, issuer, unit_price, soft_cap, hard_cap, raised, status, created_height, updated_height, block_time)
				VALUES ($1,$2,$3,$4,$5,$6,0,'OFFERING_STATUS_OPEN',$7,$7,$8)
				ON CONFLICT (id) DO NOTHING`,
				offeringID, msgStr(m, "token_id"), firstNonEmpty(attrStr(a, "issuer"), msgStr(m, "issuer")),
				nnum(msgStr(m, "unit_price")), nnum(msgStr(m, "soft_cap")), nnum(msgStr(m, "hard_cap")), height, blockTime)
			return err
		case "cancel", "close", "default", "auto_close", "auto_default":
			st := status
			switch action {
			case "cancel":
				st = "OFFERING_STATUS_CANCELLED"
			case "default", "auto_default":
				st = "OFFERING_STATUS_DEFAULTED"
			}
			_, err := tx.Exec(ctx, `
				UPDATE offering_offerings SET status=$2, updated_height=$3, block_time=$4 WHERE id=$1`,
				offeringID, st, height, blockTime)
			return err
		}

	case "offering_subscription":
		if action == "subscribe" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO offering_subscriptions (offering_id, investor, contributed, units, updated_height, block_time)
				VALUES ($1,$2,$3,$4,$5,$6)
				ON CONFLICT (offering_id, investor) DO UPDATE SET
				  contributed=COALESCE(offering_subscriptions.contributed,0)+COALESCE(EXCLUDED.contributed,0),
				  units=COALESCE(offering_subscriptions.units,0)+COALESCE(EXCLUDED.units,0),
				  updated_height=EXCLUDED.updated_height,
				  block_time=EXCLUDED.block_time`,
				offeringID, investor, nnum(amount), nnum(units), height, blockTime); err != nil {
				return err
			}
			if amount != "" {
				_, err := tx.Exec(ctx, `
					UPDATE offering_offerings SET raised=COALESCE(raised,0)+$2::numeric, updated_height=$3, block_time=$4 WHERE id=$1`,
					offeringID, amount, height, blockTime)
				return err
			}
		}
	}
	return nil
}
