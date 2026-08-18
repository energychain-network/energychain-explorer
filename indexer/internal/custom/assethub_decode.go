package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeAssethub handles assethub_provider / assethub_device / assethub_reading
// / assethub_topic events.
func decodeAssethub(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	subject := attrStr(a, "subject")

	if _, err := tx.Exec(ctx, `
		INSERT INTO assethub_events (event_type, action, subject, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		ev.Type, action, subject, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "assethub_provider":
		m := findMsg(msgs, "MsgRegisterProvider", "MsgIncreaseBond", "MsgWithdrawBond",
			"MsgDeregisterProvider", "MsgSlashProvider", "MsgUnjailProvider")
		status := ""
		switch action {
		case "register", "increase_bond", "withdraw_bond", "unjail":
			status = "PROVIDER_STATUS_ACTIVE"
		case "slash":
			if attrBool(a, "jailed") {
				status = "PROVIDER_STATUS_JAILED"
			}
		case "deregister":
			status = "PROVIDER_STATUS_BANNED"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO assethub_providers (address, role, display_name, bond, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (address) DO UPDATE SET
			  role=CASE WHEN EXCLUDED.role<>'' THEN EXCLUDED.role ELSE assethub_providers.role END,
			  display_name=CASE WHEN EXCLUDED.display_name<>'' THEN EXCLUDED.display_name ELSE assethub_providers.display_name END,
			  bond=COALESCE(EXCLUDED.bond, assethub_providers.bond),
			  status=CASE WHEN EXCLUDED.status<>'' THEN EXCLUDED.status ELSE assethub_providers.status END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "role"), msgStr(m, "display_name"), nnum(msgStr(m, "bond")), status, height, blockTime)
		return err

	case "assethub_device":
		m := findMsg(msgs, "MsgRegisterDevice", "MsgUpdateDevice", "MsgAttestDevice", "MsgRevokeDevice")
		status := "DEVICE_STATUS_ACTIVE"
		if action == "revoke" {
			status = "DEVICE_STATUS_REVOKED"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO assethub_devices (id, operator, device_type, jurisdiction, status, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (id) DO UPDATE SET
			  operator=CASE WHEN EXCLUDED.operator<>'' THEN EXCLUDED.operator ELSE assethub_devices.operator END,
			  device_type=CASE WHEN EXCLUDED.device_type<>'' THEN EXCLUDED.device_type ELSE assethub_devices.device_type END,
			  jurisdiction=CASE WHEN EXCLUDED.jurisdiction<>'' THEN EXCLUDED.jurisdiction ELSE assethub_devices.jurisdiction END,
			  status=EXCLUDED.status,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "operator"), msgStr(m, "device_type"), msgStr(m, "jurisdiction"), status, height, blockTime)
		return err

	case "assethub_reading":
		// subject is the device_id; the reading id is chain-assigned (not in the
		// event), so we use a local BIGSERIAL id. Values come from the Msg.
		m := findMsg(msgs, "MsgSubmitReading")
		_, err := tx.Exec(ctx, `
			INSERT INTO assethub_readings (device_id, provider, period_start, period_end, unit, iot_value, operational_value, verified, height, tx_hash, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			subject, msgStr(m, "provider"), msgInt(m, "period_start"), msgInt(m, "period_end"),
			msgStr(m, "unit"), nnum(msgStr(m, "iot_value")), nnum(msgStr(m, "operational_value")),
			attrBool(a, "verified"), height, txHash, blockTime)
		return err

	case "assethub_topic":
		m := findMsg(msgs, "MsgCreateTopic", "MsgSubmitValue")
		_, err := tx.Exec(ctx, `
			INSERT INTO assethub_topics (id, description, min_sources, value, source_count, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (id) DO UPDATE SET
			  description=CASE WHEN EXCLUDED.description<>'' THEN EXCLUDED.description ELSE assethub_topics.description END,
			  min_sources=GREATEST(EXCLUDED.min_sources, assethub_topics.min_sources),
			  value=COALESCE(EXCLUDED.value, assethub_topics.value),
			  source_count=assethub_topics.source_count + CASE WHEN EXCLUDED.value IS NOT NULL THEN 1 ELSE 0 END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "description"), msgInt(m, "min_sources"), nnum(msgStr(m, "value")),
			0, height, blockTime)
		return err
	}
	return nil
}
