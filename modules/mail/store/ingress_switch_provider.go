package store

import (
	"context"
	"database/sql"
)

// E and a source switch retain separate durable step identities. Ordinary
// publication has no human-step operation ID and keeps its existing ledger.
func ingressPermissionOperation(p IngressRoutePermission) string {
	if p.CutoverStepID != "" {
		return p.CutoverStepID
	}
	return p.StepID
}

// A background coordinator can maintain an already proven public fact. It may
// not infer a new target publication or valid old-source withdrawal from modes.
// Independent cleanup of an actually revoked/reassigned claim remains allowed.
// A forwarding rule belongs to one binding. Its cleanup checks that binding
// only, so a later claim for the same address cannot keep the old rule in
// place. Address-owned rules pass no binding and check every claim.
func ordinaryIngressProviderGuard(ctx context.Context, tx *sql.Tx, g ingressGate, address, action, binding string) error {
	if action != "create" && action != "delete" {
		return ErrIngressChanged
	}
	if action == "create" {
		allowed, e := ordinaryNewIngressRoute(ctx, tx, g.source, g.generation, address)
		if e != nil {
			return e
		}
		if allowed {
			return nil
		}
		var present bool
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3 AND rule_id IS NOT NULL AND observed_at IS NOT NULL) OR EXISTS(SELECT 1 FROM mail.forward_rule r JOIN mail.ingress_binding b ON b.id=r.binding_id WHERE r.source_id=$1 AND b.generation=$2 AND r.address=$3 AND r.state='created' AND r.rule_id IS NOT NULL AND b.closed_sequence IS NULL)`, g.source, g.generation, address).Scan(&present)
		if e != nil {
			return e
		}
		if !present {
			return ErrIngressSwitchRequired
		}
		return nil
	}
	rows, e := tx.QueryContext(ctx, `SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 AND address=$3 AND ($4='' OR id=$4) ORDER BY id`, g.source, g.generation, address, binding)
	if e != nil {
		return e
	}
	routes := []IngressRoute{}
	for rows.Next() {
		var r IngressRoute
		if e = rows.Scan(&r.Address, &r.MailboxID, &r.OwnerAnchor, &r.ClaimVersion); e != nil {
			rows.Close()
			return e
		}
		routes = append(routes, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, r := range routes {
		valid, e := currentIngressRouteClaim(ctx, tx, r)
		if e != nil {
			return e
		}
		if valid {
			return ErrIngressSwitchRequired
		}
	}
	return nil
}

func ingressProviderMailboxIDs(ctx context.Context, tx *sql.Tx, source, generation, address string) ([]string, error) {
	rows, e := tx.QueryContext(ctx, `SELECT DISTINCT mailbox_id::text FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 AND address=$3 ORDER BY mailbox_id::text`, source, generation, address)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
