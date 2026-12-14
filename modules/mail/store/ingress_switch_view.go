package store

import (
	"context"
	"database/sql"
	"time"
)

// The public rule is handed over in place: target-public rewrites the old
// source's rule for the address into the target's rule (same Cloudflare rule
// ID, which allows only one rule per address), then close-old-public only
// clears the old source's ledger. The address never falls through to the zone
// catch-all (which may drop mail). Children advanced by an older version closed the old rule
// first; their recorded reason (written atomically with the state by
// ingressSwitchAdvance) keeps them on that order until they finish.
func nextIngressSwitchAction(state, reason string) string {
	switch state {
	case "pending":
		return "target-local"
	case "target-local-confirmed":
		return "destination"
	case "destination-confirmed":
		if reason == "old-public-close-pending" { // older order: close the old rule first
			return "close-old-public"
		}
		return "target-public"
	case "target-public-confirmed":
		if reason == "public-path-pending" { // older order: old rule already closed
			return "verify-public"
		}
		return "close-old-public"
	case "old-public-closed":
		if reason == "target-public-pending" { // older order: target rule not yet created
			return "target-public"
		}
		return "verify-public"
	case "public-path-confirmed":
		return "close-old-local"
	}
	return ""
}

func ingressSwitchView(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord) (IngressSwitchView, error) {
	out := IngressSwitchView{OperationID: r.operation, Version: r.version, FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, OriginalActor: r.actor, State: r.state, Reason: safeIngressSwitchReason(r.reason), CreatedAt: r.created, UpdatedAt: r.updated, Children: []IngressSwitchChildView{}}
	var pg time.Time
	if e := tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&out.CheckedAt, &pg); e != nil {
		return out, e
	}
	epochCurrent := pg.Equal(r.postgres)
	out.RequiresRevalidation = r.state != "complete"
	if !epochCurrent && r.state != "complete" {
		out.State = "blocked"
		out.Reason = "postgres-restarted"
	}
	rows, e := tx.QueryContext(ctx, `SELECT id::text,address,mailbox_id::text,state,reason,updated_at,completed_at FROM mail.ingress_switch_child WHERE request_id=$1 ORDER BY address`, r.id)
	rawReasons := []string{}
	if e != nil {
		return out, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		v := IngressSwitchChildView{AllowedActions: []string{}, Steps: []IngressSwitchStepView{}}
		if e = rows.Scan(&id, &v.Address, &v.MailboxID, &v.State, &v.Reason, &v.UpdatedAt, &v.CompletedAt); e != nil {
			rows.Close()
			return out, e
		}
		rawReasons = append(rawReasons, v.Reason)
		v.Reason = safeIngressSwitchReason(v.Reason)
		ids = append(ids, id)
		out.Children = append(out.Children, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(ids) < 1 || len(ids) > IngressSwitchMaximumAddresses {
		return out, ErrIngressSwitchConflict
	}
	for i, id := range ids {
		rows, e = tx.QueryContext(ctx, `SELECT id::text,client_operation_id,action,actor,state,reason,started_at,finished_at,lease_until FROM mail.ingress_switch_step WHERE child_id=$1 ORDER BY started_at,id`, id)
		if e != nil {
			return out, e
		}
		hasUnresolved, hasLivePrepared := false, false
		for rows.Next() {
			v := IngressSwitchStepView{Readbacks: []IngressSwitchReadbackView{}}
			var lease time.Time
			if e = rows.Scan(&v.ID, &v.OperationID, &v.Action, &v.Actor, &v.State, &v.Reason, &v.StartedAt, &v.FinishedAt, &lease); e != nil {
				rows.Close()
				return out, e
			}
			v.Reason = safeIngressSwitchReason(v.Reason)
			if v.State == "issued" || v.State == "unknown" {
				hasUnresolved = true
			}
			if v.State == "prepared" && epochCurrent && out.CheckedAt.Before(lease) {
				hasLivePrepared = true
			}
			out.Children[i].Steps = append(out.Children[i].Steps, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
		for j := range out.Children[i].Steps {
			v := &out.Children[i].Steps[j]
			readbacks, readErr := ingressSwitchReadbackHistory(ctx, tx, v.ID)
			if readErr != nil {
				return out, readErr
			}
			v.Readbacks = readbacks
		}
		// A read does not settle an operation or renew any authority. The UI
		// can request only the next exact child step, or read-only settlement
		// of an already issued operation. Its POST always revalidates again.
		if hasUnresolved {
			out.Children[i].AllowedActions = []string{"reconcile"}
			continue
		}
		if !epochCurrent || r.state != "pending" || hasLivePrepared {
			continue
		}
		if action := nextIngressSwitchAction(out.Children[i].State, rawReasons[i]); action != "" {
			out.Children[i].AllowedActions = []string{action}
		}
	}
	return out, nil
}

func (s Store) IngressSwitch(ctx context.Context, a SetupVerificationAuthority, operation string) (IngressSwitchView, error) {
	var out IngressSwitchView
	if !VerificationOperationValid(operation) {
		return out, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return out, e
	}
	r, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE operation_id=$1`, operation))
	if e != nil {
		return out, e
	}
	out, e = ingressSwitchView(ctx, tx, r)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// History is bounded by the already recorded operations and never expands the
// request from a new directory listing. The actual current administrator may
// differ from the creator; every new mutating step records that current actor.
func (s Store) IngressSwitchHistory(ctx context.Context, a SetupVerificationAuthority) ([]IngressSwitchView, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, ingressSwitchSelect+` ORDER BY created_at DESC,id DESC LIMIT 100`)
	if e != nil {
		return nil, e
	}
	records := []ingressSwitchRecord{}
	for rows.Next() {
		r, e := scanIngressSwitch(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		records = append(records, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := make([]IngressSwitchView, 0, len(records))
	for _, r := range records {
		v, e := ingressSwitchView(ctx, tx, r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, tx.Commit()
}
