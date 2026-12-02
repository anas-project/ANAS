package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// This projection contains only same-transaction durable facts. A listed action
// permits requesting its original producer; it does not replace fresh LDAP/A,
// source/provider checks, a lease, or the final CAS. No browser fact enters it.
type inboundActionSnapshot struct {
	run                                           verificationRun
	child                                         *inboundCanary
	gate                                          ingressGate
	current, gateCurrent, sourceBusy              bool
	forward, sourceOpen, publicScope, publicChain bool
	steps                                         []SetupVerificationInboundStep
}

func inboundPermittedActions(x inboundActionSnapshot) ([]string, []string) {
	actions, reconcile := []string{}, []string{}
	steps := map[string]SetupVerificationInboundStep{}
	busy, unknownCreate := false, false
	for _, step := range x.steps {
		if _, duplicate := steps[step.Name]; duplicate {
			return actions, reconcile
		}
		steps[step.Name] = step
		if step.State == "prepared" || step.State == "issued" || step.State == "unknown" {
			busy = true
		}
		if step.State == "issued" || step.State == "unknown" {
			switch step.Name {
			case "source-route", "destination", "public-rule":
				unknownCreate = true
			}
			if x.gateCurrent {
				switch step.Name {
				case "source-route", "destination", "public-rule", "close-source-route", "close-public-rule":
					reconcile = append(reconcile, step.Name)
				}
			}
		}
	}
	observed := func(name string) bool { return steps[name].State == "observed" }
	unseen := func(name string) bool { _, ok := steps[name]; return !ok }
	remaining := func(action string) bool {
		duration := IngressActivationActionBudget(action)
		if duration == 0 || x.run.bindingExpires == nil {
			return false
		}
		until := x.run.expires
		if x.run.bindingExpires.Before(until) {
			until = *x.run.bindingExpires
		}
		if x.child != nil && x.child.expires.Before(until) {
			until = x.child.expires
		}
		return until.Sub(x.run.now) >= duration-time.Second
	}
	if x.child == nil {
		if x.current && x.gateCurrent && !x.sourceBusy && x.run.lease == "" && remaining("prepare") {
			actions = append(actions, "prepare")
		}
		return actions, reconcile
	}
	c := x.child
	if c.closed != nil || c.state == "activated" {
		return actions, reconcile
	}
	// Current-admin cancellation and shrink remain available independently of an
	// expired original receipt. They never create a new route/send permission.
	if x.gateCurrent && x.gate.canary == c.id {
		if c.revoked == nil {
			actions = append(actions, "cancel")
		}
		if !unknownCreate {
			if unseen("close-public-rule") && (c.publicIntroduced || !unseen("public-rule")) {
				actions = append(actions, "close-public-rule")
			}
			if unseen("close-source-route") && (!c.publicIntroduced || observed("close-public-rule")) {
				actions = append(actions, "close-source-route")
			}
		}
	}
	if !x.current || !x.gateCurrent || x.gate.canary != c.id || c.revoked != nil ||
		!x.run.now.Before(c.expires) || !c.postgres.Equal(x.run.livePostgres) ||
		x.run.lease != "" || busy || !observed("prepare") {
		return actions, reconcile
	}
	if c.mode == InboundExternalEML && c.chosen == "" {
		actions = append(actions, "download-message")
	}
	if unseen("source-route") && remaining("source-route") {
		actions = append(actions, "source-route")
	}
	if !x.sourceOpen || !observed("source-route") {
		return actions, reconcile
	}
	if x.forward && unseen("destination") && remaining("destination") {
		actions = append(actions, "destination")
	}
	if unseen("public-rule") && (!x.forward || observed("destination")) && remaining("public-rule") {
		actions = append(actions, "public-rule")
	}
	if c.mode == InboundAutomaticPublic && observed("public-rule") && x.publicScope &&
		unseen("public-send") && remaining("public-send") {
		actions = append(actions, "public-send")
	}
	if c.mode == InboundAutomaticPublic && x.publicChain && observed("public-send") &&
		unseen("activate") && remaining("activate") {
		actions = append(actions, "activate")
	}
	return actions, reconcile
}

func inboundViewAuthority(ctx context.Context, tx *sql.Tx, v verificationRun, a SetupVerificationAuthority) (bool, error) {
	sid, e := verificationSession(ctx, tx, a, false)
	if e != nil {
		return false, e
	}
	if verificationTerminal(v.state) || v.binding == nil || v.receipt == "" || v.bindingExpires == nil || !v.now.Before(*v.bindingExpires) {
		return false, nil
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return false, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, false)
	if e != nil {
		if errors.Is(e, ErrSetupVerificationConflict) || errors.Is(e, ErrProjectionConflict) || errors.Is(e, sql.ErrNoRows) {
			return false, nil
		}
		return false, e
	}
	return verificationStale(v, draft, a, sid, target) == "", nil
}

func inboundView(ctx context.Context, tx *sql.Tx, operation string, a SetupVerificationAuthority) (SetupVerificationInboundView, error) {
	out := SetupVerificationInboundView{Steps: []SetupVerificationInboundStep{}, PermittedActions: []string{}, ReconcilableActions: []string{}}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1`, operation))
	if e != nil {
		return out, e
	}
	if v.owner != a.Owner {
		return out, ErrSetupVerificationNotFound
	}
	consent, ok := verificationEffectConsent(v.request, "inbound-canary")
	if !ok || len(v.request.Effects) != 1 || consent.Sender != v.target.Address || consent.Recipient != v.target.Address ||
		consent.StimulusMode != InboundAutomaticPublic && consent.StimulusMode != InboundExternalEML {
		return out, ErrSetupVerificationNotFound
	}
	current, e := inboundViewAuthority(ctx, tx, v, a)
	if e != nil {
		return out, e
	}
	out.OperationID = v.operation
	out.Version = v.version
	out.RunState = v.state
	out.Mode = consent.StimulusMode
	out.SourceID = v.target.SourceID
	out.CreatedAt = v.created
	out.ExpiresAt = v.expires
	out.CheckedAt = v.now
	out.State = "awaiting-prepare"
	out.Reason = "source-staged"
	out.RequiresRevalidation = !current
	if v.bindingExpires != nil && v.bindingExpires.Before(out.ExpiresAt) {
		out.ExpiresAt = *v.bindingExpires
	}
	if v.binding != nil {
		for _, source := range v.binding.Sources {
			if source.ID == out.SourceID && source.Mode == "active" {
				out.Generation = source.Generation
			}
		}
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE run_id=$1`, v.id))
	hasChild := e == nil
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	if hasChild {
		out.CanaryID = child.id
		out.Mode = child.mode
		out.State = child.state
		out.Reason = safeIngressActivationReason(child.reason)
		out.SourceID = child.source
		out.Generation = child.generation
		out.CreatedAt = child.created
		out.ExpiresAt = child.expires
		out.CandidateCount = child.candidates
		out.StagedCount = child.staged
		out.SourceChainVerified = child.sourceProof != nil
		out.PublicPathVerified = child.publicProof != nil
		out.RequiresRevalidation = out.RequiresRevalidation || !v.now.Before(child.expires) || !child.postgres.Equal(v.livePostgres) || child.revoked != nil
		if child.sourceProof != nil {
			if e = tx.QueryRowContext(ctx, `SELECT native_state FROM mail.setup_verification_inbound_proof WHERE canary_id=$1`, child.id).Scan(&out.NativeState); e != nil {
				return out, e
			}
		}
		rows, e := tx.QueryContext(ctx, `SELECT name,state,reason,started_at,finished_at FROM mail.ingress_activation_step WHERE canary_id=$1 ORDER BY started_at,id LIMIT 16`, child.id)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var step SetupVerificationInboundStep
			if e = rows.Scan(&step.Name, &step.State, &step.Reason, &step.StartedAt, &step.FinishedAt); e != nil {
				rows.Close()
				return out, e
			}
			step.Reason = safeIngressActivationReason(step.Reason)
			out.Steps = append(out.Steps, step)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	g := ingressGate{now: v.now, postgres: v.livePostgres}
	var routeGeneration string
	e = tx.QueryRowContext(ctx, `SELECT g.source_id::text,g.generation::text,s.generation::text,g.policy,g.gate_version,COALESCE(g.canary_id::text,''),COALESCE(g.active_step_id::text,''),b.outstanding FROM mail.ingress_source_activation g JOIN mail.ingress_route_state s USING(source_id) JOIN mail.ingress_source_staged_budget b USING(source_id) WHERE g.source_id=$1`, out.SourceID).Scan(&g.source, &g.generation, &routeGeneration, &g.policy, &g.version, &g.canary, &g.step, &g.outstanding)
	gateCurrent := e == nil && g.generation == out.Generation && routeGeneration == out.Generation
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	out.GateVersion = g.version
	out.SourceOutstanding = g.outstanding
	if !gateCurrent {
		out.RequiresRevalidation = true
	}
	snapshot := inboundActionSnapshot{run: v, gate: g, current: current, gateCurrent: gateCurrent, steps: out.Steps}
	if !hasChild {
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_inbound WHERE source_id=$1 AND closed_at IS NULL)`, out.SourceID).Scan(&snapshot.sourceBusy); e != nil {
			return out, e
		}
	} else {
		snapshot.child = &child
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.forward_source WHERE source_id=$1 AND generation=$2),EXISTS(SELECT 1 FROM mail.ingress_binding WHERE id=$3 AND source_id=$1 AND generation=$2 AND closed_sequence IS NULL)`, child.source, child.generation, child.binding).Scan(&snapshot.forward, &snapshot.sourceOpen); e != nil {
			return out, e
		}
		if current && gateCurrent && v.binding != nil && child.closed == nil && child.revoked == nil {
			_, e = inboundPublicScope(ctx, tx, v, child, nil)
			if e == nil {
				snapshot.publicScope = true
			} else if !errors.Is(e, ErrIngressActivationRequired) && !errors.Is(e, ErrIngressChanged) && !errors.Is(e, sql.ErrNoRows) {
				return out, e
			}
			if snapshot.publicScope && child.sourceProof != nil && child.mode == InboundAutomaticPublic {
				e = validateInboundPublicChain(ctx, tx, SetupVerificationInboundClaim{Mode: child.mode}, child, v.now)
				if e == nil {
					snapshot.publicChain = true
				} else if !errors.Is(e, ErrIngressActivationRequired) && !errors.Is(e, ErrIngressChanged) && !errors.Is(e, sql.ErrNoRows) {
					return out, e
				}
			}
		}
	}
	out.PermittedActions, out.ReconcilableActions = inboundPermittedActions(snapshot)
	if out.RequiresRevalidation {
		out.State = "historical-revalidation-required"
	} else if out.SourceChainVerified && !out.PublicPathVerified {
		out.State = "source-chain-verified-public-pending"
	}
	return out, nil
}
