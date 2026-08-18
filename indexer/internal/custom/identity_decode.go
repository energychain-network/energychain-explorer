package custom

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// decodeIdentity handles identity_registrar / identity_account /
// identity_sanction / identity_policy events. Each event carries only
// (action, subject); richer fields are pulled from the originating Msg.
func decodeIdentity(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, ev Event, msgs []Msg) error {
	a := ev.Attributes
	action := attrStr(a, "action")
	subject := attrStr(a, "subject")

	if _, err := tx.Exec(ctx, `
		INSERT INTO identity_events (event_type, action, subject, attrs, height, tx_hash, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		ev.Type, action, subject, attrsJSON(a), height, txHash, blockTime); err != nil {
		return err
	}

	switch ev.Type {
	case "identity_account":
		m := findMsg(msgs, "MsgSetAccount", "MsgFreezeAccount", "MsgUnfreezeAccount")
		status := "ACCOUNT_STATUS_ACTIVE"
		if action == "freeze" {
			status = "ACCOUNT_STATUS_FROZEN"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO identity_accounts (address, did, kyc_cleared, accredited, jurisdiction, status, registrar, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (address) DO UPDATE SET
			  did=CASE WHEN EXCLUDED.did<>'' THEN EXCLUDED.did ELSE identity_accounts.did END,
			  kyc_cleared=EXCLUDED.kyc_cleared,
			  accredited=EXCLUDED.accredited,
			  jurisdiction=CASE WHEN EXCLUDED.jurisdiction<>'' THEN EXCLUDED.jurisdiction ELSE identity_accounts.jurisdiction END,
			  status=EXCLUDED.status,
			  registrar=CASE WHEN EXCLUDED.registrar<>'' THEN EXCLUDED.registrar ELSE identity_accounts.registrar END,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "did"), msgBool(m, "kyc_cleared"), msgBool(m, "accredited"),
			msgStr(m, "jurisdiction"), status, msgStr(m, "registrar"), height, blockTime)
		return err

	case "identity_sanction":
		m := findMsg(msgs, "MsgAddSanction", "MsgRemoveSanction")
		_, err := tx.Exec(ctx, `
			INSERT INTO identity_sanctions (address, list_source, reason, active, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (address) DO UPDATE SET
			  list_source=CASE WHEN EXCLUDED.list_source<>'' THEN EXCLUDED.list_source ELSE identity_sanctions.list_source END,
			  reason=CASE WHEN EXCLUDED.reason<>'' THEN EXCLUDED.reason ELSE identity_sanctions.reason END,
			  active=EXCLUDED.active,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "list_source"), msgStr(m, "reason"), action == "add", height, blockTime)
		return err

	case "identity_policy":
		m := findMsg(msgs, "MsgCreatePolicy", "MsgUpdatePolicy", "MsgPausePolicy", "MsgDeletePolicy")
		if action == "delete" {
			_, err := tx.Exec(ctx, `DELETE FROM identity_policies WHERE id=$1`, subject)
			return err
		}
		paused := msgBool(m, "paused")
		if action == "pause_policy" {
			paused = true
		} else if action == "unpause_policy" {
			paused = false
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO identity_policies (id, owner, description, require_kyc, require_accredited, deny_frozen, paused, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET
			  owner=CASE WHEN EXCLUDED.owner<>'' THEN EXCLUDED.owner ELSE identity_policies.owner END,
			  description=CASE WHEN EXCLUDED.description<>'' THEN EXCLUDED.description ELSE identity_policies.description END,
			  require_kyc=EXCLUDED.require_kyc,
			  require_accredited=EXCLUDED.require_accredited,
			  deny_frozen=EXCLUDED.deny_frozen,
			  paused=EXCLUDED.paused,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "owner"), msgStr(m, "description"), msgBool(m, "require_kyc"),
			msgBool(m, "require_accredited"), msgBool(m, "deny_frozen"), paused, height, blockTime)
		return err

	case "identity_registrar":
		m := findMsg(msgs, "MsgAddRegistrar", "MsgRemoveRegistrar")
		_, err := tx.Exec(ctx, `
			INSERT INTO identity_registrars (address, display_name, added_by, active, updated_height, block_time)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (address) DO UPDATE SET
			  display_name=CASE WHEN EXCLUDED.display_name<>'' THEN EXCLUDED.display_name ELSE identity_registrars.display_name END,
			  added_by=CASE WHEN EXCLUDED.added_by<>'' THEN EXCLUDED.added_by ELSE identity_registrars.added_by END,
			  active=EXCLUDED.active,
			  updated_height=EXCLUDED.updated_height,
			  block_time=EXCLUDED.block_time`,
			subject, msgStr(m, "display_name"), msgStr(m, "authority"), action == "add", height, blockTime)
		return err
	}
	return nil
}
