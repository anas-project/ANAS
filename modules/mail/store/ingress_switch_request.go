package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

type ingressSwitchRecord struct {
	id, operation, fingerprint, actor, group, session string
	from, fromGeneration, target, targetGeneration    string
	fromStructure, targetStructure, activationRun     string
	publicationOperation, publicationHandle           string
	binding                                           *application.MailVerificationPublicBinding
	gateVersion, version                              int64
	postgres, created, updated                        time.Time
	state, reason                                     string
}

const ingressSwitchSelect = `SELECT id::text,operation_id,request_fingerprint,original_actor,original_group,original_session::text,from_source::text,from_generation::text,target_source::text,target_generation::text,from_structure,target_structure,target_gate_version,target_activation_run::text,target_publication_operation,target_publication_handle,observed_binding,postgres_started_at,version,state,reason,created_at,updated_at FROM mail.ingress_switch_request`

func scanIngressSwitch(row projectionScanner) (ingressSwitchRecord, error) {
	var v ingressSwitchRecord
	var raw []byte
	e := row.Scan(&v.id, &v.operation, &v.fingerprint, &v.actor, &v.group, &v.session, &v.from, &v.fromGeneration, &v.target, &v.targetGeneration, &v.fromStructure, &v.targetStructure, &v.gateVersion, &v.activationRun, &v.publicationOperation, &v.publicationHandle, &raw, &v.postgres, &v.version, &v.state, &v.reason, &v.created, &v.updated)
	if e != nil {
		return v, ingressSwitchError(e)
	}
	if len(raw) > 32768 || json.Unmarshal(raw, &v.binding) != nil || !ValidateSetupVerificationBinding(v.binding) {
		return ingressSwitchRecord{}, ErrIngressSwitchConflict
	}
	return v, nil
}
func ingressSwitchAdministrator(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority) (string, error) {
	if e := canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return "", e
	}
	return verificationSession(ctx, tx, a, true)
}
func ingressSwitchOperationLock(ctx context.Context, tx *sql.Tx, operation string) error {
	if !VerificationOperationValid(operation) {
		return ErrSetupVerificationInvalid
	}
	_, e := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-source-switch:"+operation)
	return e
}
func ingressSwitchDeploymentValid(r IngressSwitchRequest, d IngressSwitchDeployment, now time.Time) bool {
	c := d.Publication
	if !ingressSwitchSourceValid(d.From) || !ingressSwitchSourceValid(d.Target) || d.From.Mode != "draining" || d.Target.Mode != "active" || d.From.ID != r.FromSource || d.From.Generation != r.FromGeneration || d.Target.ID != r.TargetSource || d.Target.Generation != r.TargetGeneration || c.SourceID != r.TargetSource || c.Generation != r.TargetGeneration || !ingressPublicationHandle.MatchString(c.Handle) || !VerificationOperationValid(c.OperationID) || c.GateVersion < 1 || c.ProbeVersion < 1 || !ValidateSetupVerificationBinding(d.Binding) || !verificationBindingEqual(c.Binding, d.Binding) || d.CheckedAt.IsZero() || d.CheckedAt.After(now) || now.Sub(d.CheckedAt) > 5*time.Second {
		return false
	}
	foundFrom, foundTarget := 0, 0
	for _, s := range d.Binding.Sources {
		if s.ID == d.From.ID && s.Generation == d.From.Generation && s.Mode == d.From.Mode && s.Provider == d.From.Provider && reflect.DeepEqual(s.Domains, d.From.Domains) {
			foundFrom++
		}
		if s.ID == d.Target.ID && s.Generation == d.Target.Generation && s.Mode == d.Target.Mode && s.Provider == d.Target.Provider && reflect.DeepEqual(s.Domains, d.Target.Domains) {
			foundTarget++
		}
	}
	if foundFrom != 1 || foundTarget != 1 {
		return false
	}
	for _, address := range r.Addresses {
		if !ingressSwitchDomain(address, d.From, d.Target) {
			return false
		}
	}
	return true
}
func ingressSwitchStructureMatches(ctx context.Context, tx *sql.Tx, s IngressSwitchSource) error {
	var generation, mode, fp, provenance string
	var raw []byte
	e := tx.QueryRowContext(ctx, `SELECT generation::text,mode,COALESCE(structural_fingerprint,''),domains,provenance FROM mail.ingress_cutover_source WHERE source_id=$1`, s.ID).Scan(&generation, &mode, &fp, &raw, &provenance)
	if e != nil {
		return ingressSwitchError(e)
	}
	var domains []string
	expected := append([]string{}, s.Domains...)
	sort.Strings(expected)
	if json.Unmarshal(raw, &domains) != nil || generation != s.Generation || mode != s.Mode || fp != s.Structure || provenance != "deployed-runtime" || !reflect.DeepEqual(domains, expected) {
		return ErrIngressSwitchConflict
	}
	return nil
}

// Each selected address is resolved from the current directory projection;
// values supplied by a browser never become an owner or claim authority.
type ingressSwitchTarget struct {
	id       string
	route    IngressRoute
	revision string
	epoch    int64
}

func resolveIngressSwitchTargets(ctx context.Context, tx *sql.Tx, addresses []string) ([]ingressSwitchTarget, error) {
	raw, e := json.Marshal(addresses)
	if e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT address,mailbox_id::text FROM mail.address WHERE address IN(SELECT jsonb_array_elements_text($1::jsonb)) AND state='active' AND mailbox_id IS NOT NULL ORDER BY address`, raw)
	if e != nil {
		return nil, e
	}
	byAddress := map[string]string{}
	ids := []string{}
	for rows.Next() {
		var address, id string
		if e = rows.Scan(&address, &id); e != nil {
			rows.Close()
			return nil, e
		}
		byAddress[address] = id
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	if len(byAddress) != len(addresses) {
		return nil, ErrIngressSwitchConflict
	}
	if e = lockIngressTargets(ctx, tx, ids); e != nil {
		return nil, e
	}
	projections := map[string]Projection{}
	out := make([]ingressSwitchTarget, 0, len(addresses))
	for _, address := range addresses {
		id := byAddress[address]
		p, ok := projections[id]
		if !ok {
			p, e = scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 AND p.authorization_epoch=m.authorization_epoch`, id))
			if e != nil {
				return nil, e
			}
			projections[id] = p
		}
		if p.Error == "directory-resource-missing" || p.Resource.State == "pending" || !p.Applied {
			return nil, ErrIngressSwitchConflict
		}
		found := ""
		for _, a := range p.Resource.Addresses {
			if a.Address == address && a.State == "active" && a.OperationState == "complete" {
				if found != "" {
					return nil, ErrIngressSwitchConflict
				}
				found = a.Version
			}
		}
		if !verificationUUID(found) || !verificationUUID(p.Mailbox.OwnerAnchor) || !verificationUUID(p.Revision) || p.Epoch < 1 {
			return nil, ErrIngressSwitchConflict
		}
		out = append(out, ingressSwitchTarget{route: IngressRoute{Address: address, MailboxID: id, OwnerAnchor: p.Mailbox.OwnerAnchor, ClaimVersion: found}, revision: p.Revision, epoch: p.Epoch})
	}
	return out, nil
}

func (s Store) StartIngressSwitch(ctx context.Context, a SetupVerificationAuthority, input IngressSwitchRequest, deployment IngressSwitchDeployment) (IngressSwitchView, bool, error) {
	var zero IngressSwitchView
	r, fingerprint, e := canonicalIngressSwitchRequest(input)
	if e != nil {
		return zero, false, e
	}
	if !ingressSwitchDeploymentValid(r, deployment, time.Now().UTC()) {
		return zero, false, ErrIngressSwitchConflict
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, false, e
	}
	defer tx.Rollback()
	sid, e := ingressSwitchAdministrator(ctx, tx, a)
	if e != nil {
		return zero, false, e
	}
	if e = ingressSwitchOperationLock(ctx, tx, r.OperationID); e != nil {
		return zero, false, e
	}
	existing, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE operation_id=$1 FOR UPDATE`, r.OperationID))
	if e == nil {
		if existing.fingerprint != fingerprint {
			return zero, false, ErrIngressSwitchConflict
		}
		view, e := ingressSwitchView(ctx, tx, existing)
		if e != nil {
			return zero, false, e
		}
		return view, false, tx.Commit()
	}
	if !errors.Is(e, ErrIngressSwitchNotFound) {
		return zero, false, e
	}
	// The bounded retained ledger is serialized before all source/target locks.
	// Other paths never acquire this capacity lock after a source lock.
	if _, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('anas-mail-source-switch-capacity',0))`); e != nil {
		return zero, false, e
	}
	gates, e := lockIngressGates(ctx, tx, []ingressGateKey{{r.FromSource, r.FromGeneration}, {r.TargetSource, r.TargetGeneration}})
	if e != nil {
		return zero, false, e
	}
	target := gates[r.TargetSource]
	if !ingressSwitchDeploymentValid(r, deployment, target.now) || target.policy != "activated" || !ingressGateMayPublish(target) || target.step != "" || target.version != deployment.Publication.GateVersion || target.probeVersion != deployment.Publication.ProbeVersion || !verificationBindingEqual(deployment.Binding, deployment.Publication.Binding) {
		return zero, false, ErrIngressSwitchConflict
	}
	if e = ingressSwitchStructureMatches(ctx, tx, deployment.From); e != nil {
		return zero, false, e
	}
	if e = ingressSwitchStructureMatches(ctx, tx, deployment.Target); e != nil {
		return zero, false, e
	}
	var handle, operation, activationRun string
	var checked *time.Time
	var bindingRaw []byte
	e = tx.QueryRowContext(ctx, `SELECT publication_handle,publication_operation,activated_run_id::text,publication_checked_at,activation_binding FROM mail.ingress_source_activation WHERE source_id=$1`, r.TargetSource).Scan(&handle, &operation, &activationRun, &checked, &bindingRaw)
	if e != nil {
		return zero, false, e
	}
	var binding *application.MailVerificationPublicBinding
	// PostgreSQL keeps microseconds; Core reports nanoseconds.
	if handle != deployment.Publication.Handle || operation != deployment.Publication.OperationID || checked == nil || !checked.Equal(deployment.CheckedAt.Truncate(time.Microsecond)) || json.Unmarshal(bindingRaw, &binding) != nil || !verificationBindingEqual(binding, deployment.Binding) {
		return zero, false, ErrIngressSwitchConflict
	}
	targets, e := resolveIngressSwitchTargets(ctx, tx, r.Addresses)
	if e != nil {
		return zero, false, e
	}
	// The request is not a lease. After every possible lock wait, validate the
	// original Core observation without replacing its timestamp with DB now.
	var now, pg time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return zero, false, e
	}
	currentSession, e := verificationSession(ctx, tx, a, false)
	if e != nil || currentSession != sid {
		return zero, false, ErrSessionDenied
	}
	target.now = now
	if !ingressSwitchDeploymentValid(r, deployment, now) || !target.postgres.Equal(pg) || !ingressGateMayPublish(target) {
		return zero, false, ErrIngressSwitchConflict
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_switch_request`).Scan(&count); e != nil {
		return zero, false, e
	}
	if count >= IngressSwitchMaximumRequests {
		return zero, false, ErrSetupVerificationCapacity
	}
	id, e := mailboxID()
	if e != nil {
		return zero, false, e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_switch_request(id,operation_id,request_fingerprint,original_actor,original_group,original_session,from_source,from_generation,target_source,target_generation,from_structure,target_structure,target_gate_version,target_activation_run,target_publication_operation,target_publication_handle,observed_binding,postgres_started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb,$18)`, id, r.OperationID, fingerprint, a.Owner, a.Group, sid, r.FromSource, r.FromGeneration, r.TargetSource, r.TargetGeneration, deployment.From.Structure, deployment.Target.Structure, target.version, activationRun, operation, handle, bindingRaw, pg)
	if e != nil {
		return zero, false, e
	}
	for _, t := range targets {
		child, e := mailboxID()
		if e != nil {
			return zero, false, e
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_switch_child(id,request_id,address,mailbox_id,owner_anchor,claim_version,projection_revision,authorization_epoch) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, child, id, t.route.Address, t.route.MailboxID, t.route.OwnerAnchor, t.route.ClaimVersion, t.revision, t.epoch)
		if e != nil {
			return zero, false, e
		}
	}
	actual, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, id))
	if e != nil {
		return zero, false, e
	}
	view, e := ingressSwitchView(ctx, tx, actual)
	if e != nil {
		return zero, false, e
	}
	return view, true, tx.Commit()
}
