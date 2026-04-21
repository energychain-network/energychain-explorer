// staking_events.go decodes the SDK's staking, distribution, gov and IBC
// events into dedicated tables.
//
// We rely on the well-known event types and attribute keys defined by the
// upstream Cosmos SDK so the indexer doesn't need the proto codec.
package cosmos

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// DecodeStakingGov walks a single tx's events and writes any staking,
// distribution, governance or IBC entries we recognise. Unknown events are
// silently skipped.
//
// `events` is the same shape the runner builds for custom.Decode (i.e. one
// dict per event with `type` and `attributes` keys).
func DecodeStakingGov(ctx context.Context, tx pgx.Tx, height int64, blockTime time.Time, txHash []byte, events []map[string]any) error {
	for _, e := range events {
		typ, _ := e["type"].(string)
		attrs, _ := e["attributes"].(map[string]string)
		switch typ {
		case "delegate":
			if err := upsertDelegation(ctx, tx, height, attrs); err != nil {
				return err
			}
		case "unbond":
			// unbonding entries have a completion time we record so the UI can
			// show the lockup. Falls through to delegation reduce as well.
			if err := insertUnbonding(ctx, tx, height, attrs); err != nil {
				return err
			}
			if err := decreaseDelegation(ctx, tx, height, attrs); err != nil {
				return err
			}
		case "redelegate":
			// best-effort: SDK emits two attribute keys (source/dest) — write
			// both delegation rows.
			if err := redelegate(ctx, tx, height, attrs); err != nil {
				return err
			}
		case "submit_proposal":
			if err := upsertProposal(ctx, tx, height, blockTime, attrs); err != nil {
				return err
			}
		case "proposal_vote":
			if err := insertVote(ctx, tx, height, attrs); err != nil {
				return err
			}
		case "active_proposal", "inactive_proposal":
			if err := setProposalStatus(ctx, tx, attrs, typ); err != nil {
				return err
			}
		case "slash":
			if err := insertSlash(ctx, tx, height, attrs); err != nil {
				return err
			}
		case "send_packet", "ibc_transfer":
			if err := insertIBCTransfer(ctx, tx, height, blockTime, txHash, attrs, "sent"); err != nil {
				return err
			}
		case "recv_packet":
			if err := insertIBCTransfer(ctx, tx, height, blockTime, txHash, attrs, "received"); err != nil {
				return err
			}
		case "acknowledge_packet":
			if err := updateIBCStatus(ctx, tx, attrs, "acknowledged"); err != nil {
				return err
			}
		case "timeout_packet":
			if err := updateIBCStatus(ctx, tx, attrs, "timeout"); err != nil {
				return err
			}
		}
	}
	return nil
}

func attrI64(a map[string]string, k string) int64 {
	v := strings.TrimSpace(a[k])
	v = strings.Trim(v, `"`)
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}
func attrS(a map[string]string, k string) string {
	return strings.Trim(strings.TrimSpace(a[k]), `"`)
}

// parseAmount accepts the SDK's "<amount><denom>" combined form (e.g.
// "1000uecy") and returns just the numeric part. We don't store denom
// inline because the staking module only emits one. Returns 0 on parse fail.
func parseAmount(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if s == "" {
		return "0"
	}
	for i, c := range s {
		if c < '0' || c > '9' {
			if i == 0 {
				return "0"
			}
			return s[:i]
		}
	}
	return s
}

// ---- staking ----------------------------------------------------------------

func upsertDelegation(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	val := attrS(a, "validator")
	deleg := attrS(a, "delegator")
	amt := parseAmount(a["amount"])
	if val == "" || deleg == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO delegations (delegator, validator, shares, amount, updated_height)
		VALUES ($1,$2,0,$3,$4)
		ON CONFLICT (delegator, validator) DO UPDATE SET
		  amount = delegations.amount + EXCLUDED.amount,
		  updated_height = EXCLUDED.updated_height`,
		deleg, val, amt, height)
	return err
}

func decreaseDelegation(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	val := attrS(a, "validator")
	deleg := attrS(a, "delegator")
	amt := parseAmount(a["amount"])
	if val == "" || deleg == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE delegations
		   SET amount = GREATEST(0, amount - $3::numeric),
		       updated_height = $4
		 WHERE delegator = $1 AND validator = $2`,
		deleg, val, amt, height)
	return err
}

func insertUnbonding(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	val := attrS(a, "validator")
	deleg := attrS(a, "delegator")
	completion := attrS(a, "completion_time")
	amt := parseAmount(a["amount"])
	if val == "" || deleg == "" {
		return nil
	}
	t, _ := time.Parse(time.RFC3339, completion)
	if t.IsZero() {
		t = time.Now().Add(21 * 24 * time.Hour)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO unbonding_entries (delegator, validator, creation_height, completion_time, initial_balance, balance)
		VALUES ($1,$2,$3,$4,$5,$5)
		ON CONFLICT (delegator, validator, creation_height) DO NOTHING`,
		deleg, val, height, t, amt)
	return err
}

func redelegate(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	src := attrS(a, "source_validator")
	dst := attrS(a, "destination_validator")
	deleg := attrS(a, "delegator")
	amt := parseAmount(a["amount"])
	if src != "" && deleg != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE delegations
			   SET amount = GREATEST(0, amount - $3::numeric),
			       updated_height = $4
			 WHERE delegator = $1 AND validator = $2`,
			deleg, src, amt, height); err != nil {
			return err
		}
	}
	if dst != "" && deleg != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO delegations (delegator, validator, shares, amount, updated_height)
			VALUES ($1,$2,0,$3,$4)
			ON CONFLICT (delegator, validator) DO UPDATE SET
			  amount = delegations.amount + EXCLUDED.amount,
			  updated_height = EXCLUDED.updated_height`,
			deleg, dst, amt, height); err != nil {
			return err
		}
	}
	return nil
}

func insertSlash(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	cons := attrS(a, "address")
	if cons == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO slashing_events (height, cons_addr, reason, power, burned, jailed)
		VALUES ($1, decode($2,'hex'), $3, NULLIF($4,'')::numeric, NULLIF($5,'')::numeric, $6)
		ON CONFLICT DO NOTHING`,
		height, strings.ToLower(strings.TrimPrefix(cons, "0x")),
		attrS(a, "reason"),
		parseAmount(a["power"]),
		parseAmount(a["burned_coins"]),
		attrS(a, "jailed") != "")
	return err
}

// ---- gov --------------------------------------------------------------------

func upsertProposal(ctx context.Context, tx pgx.Tx, height int64, t time.Time, a map[string]string) error {
	pid := attrI64(a, "proposal_id")
	if pid == 0 {
		return nil
	}
	msgs := attrS(a, "proposal_messages")
	msgsJSON := json.RawMessage(`[]`)
	if msgs != "" {
		if jb, err := json.Marshal(strings.Split(msgs, ",")); err == nil {
			msgsJSON = jb
		}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO gov_proposals (proposal_id, proposer, title, summary, status, msgs, submit_time, updated_height)
		VALUES ($1, $2, COALESCE(NULLIF($3,''),'(untitled)'), $4, COALESCE(NULLIF($5,''),'deposit_period'), $6, $7, $8)
		ON CONFLICT (proposal_id) DO UPDATE SET
		  status = EXCLUDED.status,
		  updated_height = EXCLUDED.updated_height`,
		pid,
		attrS(a, "proposer"),
		attrS(a, "title"),
		attrS(a, "summary"),
		attrS(a, "proposal_type"),
		msgsJSON,
		t,
		height)
	return err
}

func setProposalStatus(ctx context.Context, tx pgx.Tx, a map[string]string, evType string) error {
	pid := attrI64(a, "proposal_id")
	if pid == 0 {
		return nil
	}
	status := attrS(a, "proposal_result")
	if status == "" {
		switch evType {
		case "active_proposal":
			status = "voting_period"
		case "inactive_proposal":
			status = "rejected"
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE gov_proposals
		   SET status = $2, updated_height = (SELECT last_height FROM indexer_state LIMIT 1)
		 WHERE proposal_id = $1`,
		pid, status)
	return err
}

func insertVote(ctx context.Context, tx pgx.Tx, height int64, a map[string]string) error {
	pid := attrI64(a, "proposal_id")
	voter := attrS(a, "voter")
	option := attrS(a, "option")
	if pid == 0 || voter == "" {
		return nil
	}
	if option == "" {
		option = "[]"
	}
	if option[0] != '[' {
		// SDK sometimes emits a single option text; wrap it in a JSON array for
		// consistent storage.
		jb, _ := json.Marshal([]map[string]any{{"option": option, "weight": "1.0"}})
		option = string(jb)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO gov_votes (proposal_id, voter, options, height)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (proposal_id, voter) DO UPDATE SET options = EXCLUDED.options, height = EXCLUDED.height`,
		pid, voter, option, height)
	return err
}

// ---- ibc --------------------------------------------------------------------

func insertIBCTransfer(ctx context.Context, tx pgx.Tx, height int64, t time.Time, txHash []byte, a map[string]string, status string) error {
	seq := attrI64(a, "packet_sequence")
	srcPort := attrS(a, "packet_src_port")
	srcCh := attrS(a, "packet_src_channel")
	if seq == 0 || srcPort == "" {
		return nil
	}
	dstPort := attrS(a, "packet_dst_port")
	dstCh := attrS(a, "packet_dst_channel")
	denom := attrS(a, "denom")
	amt := parseAmount(a["amount"])
	sender := attrS(a, "sender")
	receiver := attrS(a, "receiver")
	_, err := tx.Exec(ctx, `
		INSERT INTO ibc_transfers (height, tx_hash, sequence, src_channel, src_port, dst_channel, dst_port,
		                           sender, receiver, denom, amount, status, block_time)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10, NULLIF($11,'')::numeric, $12, $13)
		ON CONFLICT (src_port, src_channel, sequence) DO UPDATE SET
		  status = EXCLUDED.status, height = EXCLUDED.height`,
		height, txHash, seq, srcCh, srcPort, dstCh, dstPort,
		sender, receiver, denom, amt, status, t)
	return err
}

func updateIBCStatus(ctx context.Context, tx pgx.Tx, a map[string]string, status string) error {
	seq := attrI64(a, "packet_sequence")
	srcPort := attrS(a, "packet_src_port")
	srcCh := attrS(a, "packet_src_channel")
	if seq == 0 || srcPort == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE ibc_transfers
		   SET status = $4
		 WHERE src_port = $1 AND src_channel = $2 AND sequence = $3`,
		srcPort, srcCh, seq, status)
	return err
}
