package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

func knownIngressRoutes(ctx context.Context, tx *sql.Tx, source, generation string) ([]IngressRoute, error) {
	rows, e := tx.QueryContext(ctx, `SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 AND closed_sequence IS NULL ORDER BY address`, source, generation)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []IngressRoute{}
	for rows.Next() {
		var r IngressRoute
		if e = rows.Scan(&r.Address, &r.MailboxID, &r.OwnerAnchor, &r.ClaimVersion); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func providerPermission(ctx context.Context, tx *sql.Tx, g ingressGate, address, action, kind string) (IngressRoutePermission, error) {
	return providerBindingPermission(ctx, tx, g, address, action, kind, "")
}

// binding is set only for deleting the forwarding rule of that exact binding.
func providerBindingPermission(ctx context.Context, tx *sql.Tx, g ingressGate, address, action, kind, binding string) (IngressRoutePermission, error) {
	routes, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return IngressRoutePermission{}, e
	}
	if c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim); ok {
		if address != c.Target.Address || (c.Action == "close-old-public") != (action == "delete") || action != "create" && action != "delete" {
			return IngressRoutePermission{}, ErrIngressSwitchConflict
		}
		if e = lockIngressMutationTargets(ctx, tx, g, routes); e != nil {
			return IngressRoutePermission{}, e
		}
		selected := []IngressRoute{}
		for _, r := range routes {
			if c.Action != "close-old-public" || r.Address != c.Target.Address {
				selected = append(selected, r)
			}
		}
		return gateRoutePermission(ctx, tx, g, selected, kind)
	}
	ids := []string{}
	for _, r := range routes {
		ids = append(ids, r.MailboxID)
	}
	// A closed canary binding still belongs to its original mailbox/claim, never
	// a new current occupant of the same textual address.
	var canaryAddress, box string
	if g.canary != "" {
		e = tx.QueryRowContext(ctx, `SELECT address,mailbox_id::text FROM mail.setup_verification_inbound WHERE id=$1`, g.canary).Scan(&canaryAddress, &box)
		if e != nil {
			return IngressRoutePermission{}, e
		}
		ids = append(ids, box)
	}
	extraIDs, e := ingressProviderMailboxIDs(ctx, tx, g.source, g.generation, address)
	if e != nil {
		return IngressRoutePermission{}, e
	}
	ids = append(ids, extraIDs...)
	if e = lockIngressTargets(ctx, tx, ids); e != nil {
		return IngressRoutePermission{}, e
	}
	if claim, ok := ctx.Value(ingressActivationContextKey{}).(SetupVerificationInboundClaim); ok && claim.Action == "close-public-rule" && kind == "public" {
		kept := []IngressRoute{}
		for _, r := range routes {
			if r.Address != canaryAddress {
				kept = append(kept, r)
			}
		}
		routes = kept
	}
	p, e := gateRoutePermission(ctx, tx, g, routes, kind)
	if e != nil {
		return p, e
	}
	if p.Purpose != "normal" && (canaryAddress != address || p.Purpose == "canary" && action != "create" || p.Purpose == "withdraw-canary" && action != "delete") {
		return IngressRoutePermission{}, ErrIngressActivationRequired
	}
	if p.Purpose == "normal" {
		if e = ordinaryIngressProviderGuard(ctx, tx, g, address, action, binding); e != nil {
			return IngressRoutePermission{}, e
		}
	}
	return p, nil
}
func forwardPermission(ctx context.Context, tx *sql.Tx, v ForwardDestinationIntent, kind string) (IngressRoutePermission, error) {
	g, e := lockIngressMutationGate(ctx, tx, v.Source, v.Generation)
	if e != nil {
		return IngressRoutePermission{}, e
	}
	// Acquire the complete sorted target set before checkForwardCurrent takes
	// even the selected binding lock. Later provider permission checks only
	// revisit already-held target rows; they do not expand a locked subset.
	if e = lockForwardProviderTargets(ctx, tx, g, v.Route); e != nil {
		return IngressRoutePermission{}, e
	}
	if e = checkForwardCurrent(ctx, tx, v); e != nil {
		return IngressRoutePermission{}, e
	}
	return providerPermission(ctx, tx, g, v.Route.Address, "create", kind)
}
func storedProviderPermission(ctx context.Context, tx *sql.Tx, table, key string, p IngressRoutePermission) error {
	if table != "forward_destination" && table != "forward_rule" {
		return ErrIngressChanged
	}
	var version, probe int64
	var step, cutover string
	e := tx.QueryRowContext(ctx, `SELECT gate_version,COALESCE(activation_step_id::text,''),publication_probe_version,COALESCE(cutover_step_id::text,'') FROM mail.`+table+` WHERE binding_id=$1 FOR UPDATE`, key).Scan(&version, &step, &probe, &cutover)
	if e != nil {
		return e
	}
	if !ingressOperationGateMatches(version, probe, step, p, cutover) {
		return ErrIngressActivationRequired
	}
	return nil
}

func (s Store) ReadForwardDestination(ctx context.Context, source, generation, account, zone, domain string, route IngressRoute) (ForwardDestinationIntent, error) {
	out := ForwardDestinationIntent{Source: source, Generation: generation, Account: account, Zone: zone, Domain: domain, Route: route}
	target, e := ForwardDestination(source, generation, route, domain)
	if e != nil {
		return out, e
	}
	out.Target = target
	out.BindingID = forwardBinding(source, generation, route).Key()
	if !validateForwardIntent(out) {
		return out, ErrIngressChanged
	}
	e = s.DB.QueryRowContext(ctx, `SELECT d.state,COALESCE(d.destination_id,'') FROM mail.forward_destination d JOIN mail.forward_source s ON s.source_id=d.source_id WHERE d.binding_id=$1 AND d.source_id=$2 AND d.target=$3 AND s.generation=$4 AND s.account_id=$5 AND s.zone_id=$6 AND s.delivery_domain=$7`, out.BindingID, source, target, generation, account, zone, domain).Scan(&out.State, &out.DestinationID)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrIngressIdle
	}
	return out, e
}

// Save a real CREATE's normalized response before its independent GET. It is
// private historical evidence, not a confirmed provider fact or a new permit.
func (s Store) RecordIngressActivationRuleResponse(ctx context.Context, c SetupVerificationInboundClaim, op CloudflareRuleOperation, fact CloudflareRuleFact) error {
	if c.Action != "public-rule" || op.Action != "create" || op.ActivationStepID != c.StepID || op.SourceID != c.SourceID || op.Address != c.Target.Address || !fact.valid() || fact.ID == "" {
		return ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = lockIngressGate(ctx, tx, c.SourceID, c.Generation); e != nil {
		return e
	}
	var id, token, state string
	var raw []byte
	e = tx.QueryRowContext(ctx, `SELECT operation_id::text,lease_token::text,state,scope FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR UPDATE`, c.StepID, c.CanaryID).Scan(&id, &token, &state, &raw)
	if e != nil {
		return e
	}
	if id != op.ID || token != c.Host.Lease || state != "issued" && state != "unknown" {
		return ErrIngressChanged
	}
	var saved struct {
		Rule *CloudflareRuleFact `json:"rule_response,omitempty"`
	}
	if json.Unmarshal(raw, &saved) != nil {
		return ErrIngressChanged
	}
	if saved.Rule != nil {
		if *saved.Rule != fact {
			return ErrIngressChanged
		}
		return tx.Commit()
	}
	saved.Rule = &fact
	raw, e = activationJSON(saved)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET scope=$2 WHERE id=$1`, c.StepID, raw)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (s Store) IngressActivationRuleResponse(ctx context.Context, c SetupVerificationInboundClaim) (string, CloudflareRuleFact, error) {
	var operation string
	var fact CloudflareRuleFact
	var raw []byte
	e := s.DB.QueryRowContext(ctx, `SELECT COALESCE(operation_id::text,''),scope FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 AND lease_token=$3`, c.StepID, c.CanaryID, c.Host.Lease).Scan(&operation, &raw)
	if e != nil {
		return operation, fact, e
	}
	var saved struct {
		Rule *CloudflareRuleFact `json:"rule_response,omitempty"`
	}
	if json.Unmarshal(raw, &saved) != nil || saved.Rule == nil || !saved.Rule.valid() || saved.Rule.ID == "" {
		return operation, fact, ErrIngressChanged
	}
	return operation, *saved.Rule, nil
}

func lockForwardProviderTargets(ctx context.Context, tx *sql.Tx, g ingressGate, selected IngressRoute) error {
	routes, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return e
	}
	ids := []string{selected.MailboxID}
	for _, r := range routes {
		ids = append(ids, r.MailboxID)
	}
	extra, e := ingressProviderMailboxIDs(ctx, tx, g.source, g.generation, selected.Address)
	if e != nil {
		return e
	}
	ids = append(ids, extra...)
	if g.canary != "" {
		var mailbox string
		if e = tx.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.setup_verification_inbound WHERE id=$1`, g.canary).Scan(&mailbox); e != nil {
			return e
		}
		ids = append(ids, mailbox)
	}
	if c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim); ok {
		ids = append(ids, c.Target.MailboxID)
	}
	return lockIngressTargets(ctx, tx, ids)
}
