package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
)

// IngressNormalRoutes is a read-only maintenance selection, never a permit.
// Stage/Issue still recheck every current gate, claim and original operation.
// PublicHeld prevents a smaller public set becoming an inferred batch delete.
type IngressNormalRoutes struct {
	Local         []IngressRoute `json:"-"`
	Public        []IngressRoute `json:"-"`
	PublicHeld    bool           `json:"-"`
	SwitchPending bool           `json:"-"`
	LocalPending  bool           `json:"-"`
	Reason        string         `json:"-"`
}

// IngressNormalRouteSelection cannot start or resume an explicit switch. The
// authenticated source read is supplied only as an exclusion: a closed remote
// tuple cannot be reopened because a local directory snapshot still contains it.
// No source/provider call, ledger write or advisory/row lock occurs here.
func (s Store) IngressNormalRouteSelection(ctx context.Context, source IngressSwitchSource, ready map[string]string, remoteOpen []IngressRoute) (IngressNormalRoutes, error) {
	out := IngressNormalRoutes{Local: []IngressRoute{}, Public: []IngressRoute{}}
	if !ingressSwitchSourceValid(source) || remoteOpen == nil {
		return out, ErrIngressSwitchConflict
	}
	if _, _, e := IngressRoutesFingerprint(remoteOpen); e != nil {
		return out, e
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var mode, structure, provenance string
	var raw []byte
	e = tx.QueryRowContext(ctx, `SELECT mode,domains,structural_fingerprint,provenance FROM mail.ingress_cutover_source WHERE source_id=$1 AND generation=$2`, source.ID, source.Generation).Scan(&mode, &raw, &structure, &provenance)
	if e != nil {
		return out, ingressSwitchError(e)
	}
	var domains []string
	if json.Unmarshal(raw, &domains) != nil || provenance != "deployed-runtime" || mode != source.Mode || structure != source.Structure || !normalIngressDomainsEqual(domains, source.Domains) {
		return out, ErrIngressSwitchConflict
	}
	var allowed bool
	e = tx.QueryRowContext(ctx, `SELECT active_step_id IS NULL AND (policy='legacy-unverified' OR (policy='activated' AND activated_postgres_at=pg_postmaster_start_time() AND publication_state='observed' AND publication_expires_at>clock_timestamp())) FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, source.ID, source.Generation).Scan(&allowed)
	if e != nil {
		return out, ingressError(e)
	}
	if !allowed {
		return out, ErrIngressActivationRequired
	}
	paired, e := normalIngressDrainingDomains(ctx, tx, source.ID)
	if e != nil {
		return out, e
	}
	known, e := knownIngressRoutes(ctx, tx, source.ID, source.Generation)
	if e != nil {
		return out, e
	}
	published := map[IngressRoute]bool{}
	for _, r := range known {
		published[r] = true
	}
	observed := map[IngressRoute]bool{}
	for _, r := range remoteOpen {
		observed[r] = true
	}
	inDomain := map[string]bool{}
	for _, domain := range domains {
		inDomain[domain] = true
	}
	restricted := func(r IngressRoute) bool {
		_, domain, _ := strings.Cut(r.Address, "@")
		return mode == "draining" || paired[domain]
	}
	// A pending projection or disabled mailbox/person does not revoke an old
	// exact receive claim. Only the existing active/complete address semantics,
	// authoritative absence, ownership or claim changes exclude that tuple.
	current := map[IngressRoute]bool{}
	byAddress := map[string]IngressRoute{}
	rows, e := tx.QueryContext(ctx, projectionSelect+` ORDER BY p.mailbox_id`)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		p, err := scanProjection(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		if p.Error == "directory-resource-missing" {
			continue
		}
		for _, address := range p.Resource.Addresses {
			if address.State != "active" || address.OperationState != "complete" {
				continue
			}
			r := IngressRoute{Address: address.Address, MailboxID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, ClaimVersion: address.Version}
			_, domain, _ := strings.Cut(r.Address, "@")
			if !inDomain[domain] {
				continue
			}
			if previous, exists := byAddress[r.Address]; exists && previous != r {
				rows.Close()
				return out, ErrIngressSwitchConflict
			}
			current[r], byAddress[r.Address] = true, r
			newReady := p.Resource.State != "pending" && (p.Applied || ready[p.Mailbox.ID] == p.Revision)
			if !newReady && !published[r] {
				continue
			}
			if restricted(r) {
				if published[r] && observed[r] {
					out.Local = append(out.Local, r)
				} else if mode == "active" {
					out.LocalPending = true
					out.SwitchPending = true
				}
				continue
			}
			out.Local = append(out.Local, r)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	// A remote tuple unknown to the durable source ledger cannot become a new
	// authority. The normal RouteSync still checks the complete CAS revision.
	for _, r := range remoteOpen {
		if restricted(r) && !published[r] {
			return out, ErrIngressSwitchUnknown
		}
	}
	facts, uncertain, e := normalIngressPublicRoutes(ctx, tx, source, current, byAddress)
	if e != nil {
		return out, e
	}
	local := map[IngressRoute]bool{}
	for _, r := range out.Local {
		local[r] = true
		if !restricted(r) || facts[r] {
			out.Public = append(out.Public, r)
		}
	}
	for r := range facts {
		if !local[r] {
			// A still-valid old public fact may intentionally outlive its local
			// close step. Omitting it from batch desired state cannot delete it.
			out.Public = append(out.Public, r)
		}
	}
	sort.Slice(out.Local, func(i, j int) bool { return out.Local[i].Address < out.Local[j].Address })
	sort.Slice(out.Public, func(i, j int) bool { return out.Public[i].Address < out.Public[j].Address })
	localFP, _, e := IngressRoutesFingerprint(out.Local)
	if e != nil {
		return out, e
	}
	publicFP, _, e := IngressRoutesFingerprint(out.Public)
	if e != nil {
		return out, e
	}
	out.PublicHeld = uncertain || localFP != publicFP
	if out.PublicHeld {
		out.SwitchPending = true
	}
	if out.SwitchPending {
		out.Reason = "explicit-switch-pending"
	}
	if e = tx.Commit(); e != nil {
		return IngressNormalRoutes{}, e
	}
	return out, nil
}

func normalIngressDomainsEqual(a, b []string) bool {
	if a == nil || len(a) != len(b) {
		return false
	}
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func normalIngressDrainingDomains(ctx context.Context, tx *sql.Tx, source string) (map[string]bool, error) {
	rows, e := tx.QueryContext(ctx, `SELECT domains FROM mail.ingress_cutover_source WHERE source_id<>$1 AND mode='draining' AND provenance='deployed-runtime' ORDER BY source_id`, source)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var raw []byte
		var domains []string
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if json.Unmarshal(raw, &domains) != nil || domains == nil {
			return nil, ErrIngressSwitchConflict
		}
		for _, domain := range domains {
			out[domain] = true
		}
	}
	return out, rows.Err()
}

// Existing provider facts are kept separate from local receiving permissions.
// Worker facts bind an address/source/generation; its exact current claim must
// also exist in that source's immutable binding history. Forward facts already
// carry the precise immutable binding tuple. Neither path adopts an unknown ID.
func normalIngressPublicRoutes(ctx context.Context, tx *sql.Tx, source IngressSwitchSource, current map[IngressRoute]bool, byAddress map[string]IngressRoute) (map[IngressRoute]bool, bool, error) {
	facts := map[IngressRoute]bool{}
	uncertain := false
	rows, e := tx.QueryContext(ctx, cloudflareBindingSelect+` WHERE source_id=$1 ORDER BY address`, source.ID)
	if e != nil {
		return nil, false, e
	}
	workers := []CloudflareRuleBinding{}
	for rows.Next() {
		v, err := scanCloudflareBinding(rows)
		if err != nil {
			rows.Close()
			return nil, false, err
		}
		if v.Generation != source.Generation || !v.Fact.valid() {
			rows.Close()
			return nil, false, ErrIngressSwitchConflict
		}
		if v.Fact.ID != "" {
			workers = append(workers, v)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, false, e
	}
	for _, v := range workers {
		if v.ObservedAt == nil {
			uncertain = true
			continue
		}
		r, exists := byAddress[v.Address]
		var known, exact bool
		e = tx.QueryRowContext(ctx, `SELECT count(*)>0,COALESCE(bool_or(mailbox_id::text=$4 AND owner_anchor=$5 AND claim_version::text=$6),false) FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 AND address=$3`, source.ID, source.Generation, v.Address, r.MailboxID, r.OwnerAnchor, r.ClaimVersion).Scan(&known, &exact)
		if e != nil {
			return nil, false, e
		}
		if !known {
			uncertain = true
			continue
		}
		if exists && exact {
			facts[r] = true
		}
		// Known old binding plus no matching current claim is an actual
		// revocation/reassignment; final deletion authorization rechecks it.
	}
	rows, e = tx.QueryContext(ctx, `SELECT b.address,b.mailbox_id::text,b.owner_anchor,b.claim_version::text,r.state,COALESCE(r.rule_id,''),COALESCE(r.fingerprint,''),COALESCE(r.cutover_step_id::text,'') FROM mail.forward_rule r JOIN mail.ingress_binding b ON b.id=r.binding_id WHERE r.source_id=$1 AND b.source_id=$1 AND b.generation=$2 ORDER BY r.binding_id`, source.ID, source.Generation)
	if e != nil {
		return nil, false, e
	}
	for rows.Next() {
		var r IngressRoute
		var state, cutover string
		var fact CloudflareRuleFact
		if e = rows.Scan(&r.Address, &r.MailboxID, &r.OwnerAnchor, &r.ClaimVersion, &state, &fact.ID, &fact.Fingerprint, &cutover); e != nil {
			rows.Close()
			return nil, false, e
		}
		if !fact.valid() {
			rows.Close()
			return nil, false, ErrIngressSwitchConflict
		}
		if state == "created" && fact.ID != "" && current[r] {
			facts[r] = true
		}
		if cutover != "" && state != "created" && state != "removed" && state != "cancelled" {
			uncertain = true
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, false, e
	}
	var unresolved bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.cloudflare_rule_operation WHERE source_id=$1 AND cutover_step_id IS NOT NULL AND state IN ('prepared','issued','superseded'))`, source.ID).Scan(&unresolved)
	return facts, uncertain || unresolved, e
}
