package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeAutomation handles automation_schedule / automation_tick (EndBlock cron)
// / automation_stream events.
//
// Gotcha: for automation_stream action=cancel the chain stores the receiver and
// sender PAYOUT AMOUNTS (not addresses) in the `receiver`/`sender` attributes,
// so we never treat those as addresses for cancel.
func decodeAutomation(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	scheduleID := attrStr(a, "schedule_id")
	streamID := attrStr(a, "stream_id")
	status := attrStr(a, "status")
	errStr := attrStr(a, "error")

	var addrFrom, addrTo, amount string
	if ev.Type == "automation_stream" && action != "cancel" {
		addrFrom = attrStr(a, "sender")
		addrTo = attrStr(a, "receiver")
		amount = attrStr(a, "amount")
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO automation_events (event_type, action, schedule_id, stream_id, addr_from, addr_to, amount, status, error, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		ev.Type, action, scheduleID, streamID, addrFrom, addrTo, nnum(amount), status, errStr, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "automation_schedule":
		switch action {
		case "create":
			m := findMsg(msgs, "MsgCreateSchedule")
			_, err := tx.Exec(ctx, `
				INSERT INTO automation_schedules (id, creator, action_kind, target_id, next_run, status, runs_done, updated_height, block_time)
				VALUES ($1,$2,$3,$4,$5,'SCHEDULE_STATUS_ACTIVE',0,$6,$7)
				ON CONFLICT (id) DO NOTHING`,
				scheduleID, firstNonEmpty(attrStr(a, "creator"), msgStr(m, "creator")),
				msgStr(m, "action"), msgStr(m, "target_id"), attrInt(a, "next_run"), height, blockTime)
			return err
		case "pause":
			_, err := tx.Exec(ctx, `UPDATE automation_schedules SET status='SCHEDULE_STATUS_PAUSED', updated_height=$2 WHERE id=$1`, scheduleID, height)
			return err
		case "resume":
			_, err := tx.Exec(ctx, `UPDATE automation_schedules SET status='SCHEDULE_STATUS_ACTIVE', next_run=$2, updated_height=$3 WHERE id=$1`, scheduleID, attrInt(a, "next_run"), height)
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE automation_schedules SET status='SCHEDULE_STATUS_COMPLETED', updated_height=$2 WHERE id=$1`, scheduleID, height)
			return err
		}

	case "automation_tick":
		if scheduleID == "" {
			return nil
		}
		if action == "ok" {
			_, err := tx.Exec(ctx, `
				UPDATE automation_schedules SET runs_done=runs_done+1, next_run=$2, updated_height=$3, block_time=$4 WHERE id=$1`,
				scheduleID, attrInt(a, "next_run"), height, blockTime)
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE automation_schedules SET runs_done=runs_done+1, updated_height=$2, block_time=$3 WHERE id=$1`, scheduleID, height, blockTime)
		return err

	case "automation_stream":
		switch action {
		case "create":
			m := findMsg(msgs, "MsgCreateStream")
			_, err := tx.Exec(ctx, `
				INSERT INTO automation_streams (id, sender, receiver, denom, deposit, withdrawn, status, updated_height, block_time)
				VALUES ($1,$2,$3,$4,$5,0,'STREAM_STATUS_ACTIVE',$6,$7)
				ON CONFLICT (id) DO NOTHING`,
				streamID, firstNonEmpty(addrFrom, msgStr(m, "sender")), firstNonEmpty(addrTo, msgStr(m, "receiver")),
				msgStr(m, "denom"), nnum(firstNonEmpty(amount, msgStr(m, "deposit"))), height, blockTime)
			return err
		case "withdraw":
			_, err := tx.Exec(ctx, `
				UPDATE automation_streams SET withdrawn=COALESCE(withdrawn,0)+COALESCE($2::numeric,0), updated_height=$3, block_time=$4 WHERE id=$1`,
				streamID, nnum(amount), height, blockTime)
			return err
		case "finalize":
			_, err := tx.Exec(ctx, `
				UPDATE automation_streams SET withdrawn=COALESCE(withdrawn,0)+COALESCE($2::numeric,0), status='STREAM_STATUS_COMPLETED', updated_height=$3, block_time=$4 WHERE id=$1`,
				streamID, nnum(attrStr(a, "amount")), height, blockTime)
			return err
		case "cancel":
			_, err := tx.Exec(ctx, `UPDATE automation_streams SET status='STREAM_STATUS_CANCELLED', updated_height=$2, block_time=$3 WHERE id=$1`, streamID, height, blockTime)
			return err
		}
	}
	return nil
}
