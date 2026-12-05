package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

//go:embed ingress_activation.sql
var ingressActivationSchema string

const IngressStagedMaximum = 4096
const IngressCanaryMaximumCandidates = 32
const IngressCanaryMaximumBytes int64 = 64 << 20

var ErrIngressActivationRequired = errors.New("mail source activation required")
var ErrIngressStagedCapacity = errors.New("mail source held capacity reached")
var ErrIngressHeld = errors.New("mail source original copy held")

// Permission is a private, versioned capability rechecked inside every stage
// and issue transaction. It is never decoded from an HTTP request.
type IngressRoutePermission struct {
	SourceID, Generation                  string    `json:"-"`
	GateVersion, ProbeVersion             int64     `json:"-"`
	Purpose, CanaryID, StepID, LeaseToken string    `json:"-"`
	CutoverStepID                         string    `json:"-"`
	ExpiresAt                             time.Time `json:"-"`
	RoutesFingerprint                     string    `json:"-"`
}

func (IngressRoutePermission) String() string     { return "[private source route permission]" }
func (p IngressRoutePermission) GoString() string { return p.String() }

// This public view has no receipt, nonce, task ID, raw digest or private policy
// evidence. 'activated' still does not assert external publication/delivery.
type IngressActivationView struct {
	SourceID             string    `json:"source_id"`
	Generation           string    `json:"generation"`
	Policy               string    `json:"policy"`
	GateVersion          int64     `json:"gate_version"`
	State                string    `json:"state"`
	Reason               string    `json:"reason"`
	Held                 int       `json:"held"`
	SourceChainVerified  bool      `json:"source_chain_verified"`
	PublicPathVerified   bool      `json:"public_path_verified"`
	PublicationConfirmed bool      `json:"publication_confirmed"`
	CheckedAt            time.Time `json:"checked_at"`
}

type ingressGate struct {
	source, generation, policy, canary, step, reason, identity string
	version, probeVersion                                      int64
	revision                                                   int64
	outstanding                                                int
	rawBytes                                                   int64
	activatedPG                                                *time.Time
	activationBinding                                          []byte
	publicationState                                           string
	publicationExpires                                         *time.Time
	now, postgres                                              time.Time
}

// sourceRouteLock serializes all E managers, route issue and consumer admission.
// This helper takes ONLY source -> route -> gate -> budget locks. Callers must
// lock mailbox/projection, then binding, then child, then task in that order.
// Consumers must never subsequently acquire a verification run/session lock.
func lockIngressGate(ctx context.Context, tx *sql.Tx, source, generation string) (ingressGate, error) {
	var g ingressGate
	if !verificationUUID(source) || !verificationUUID(generation) {
		return g, ErrIngressChanged
	}
	if e := sourceRouteLock(ctx, tx, source); e != nil {
		return g, e
	}
	return lockIngressGateRows(ctx, tx, source, generation)
}

// The caller already owns this source's advisory lock. Multi-source requests
// obtain every advisory lock before calling this row-locking helper.
func lockIngressGateRows(ctx context.Context, tx *sql.Tx, source, generation string) (ingressGate, error) {
	var g ingressGate
	var actual string
	if e := tx.QueryRowContext(ctx, `SELECT generation::text,revision,COALESCE(source_identity_fingerprint,'') FROM mail.ingress_route_state WHERE source_id=$1 FOR UPDATE`, source).Scan(&actual, &g.revision, &g.identity); e != nil {
		return g, ingressError(e)
	}
	if actual != generation {
		return g, ErrIngressChanged
	}
	e := tx.QueryRowContext(ctx, `SELECT source_id::text,generation::text,policy,gate_version,COALESCE(canary_id::text,''),COALESCE(active_step_id::text,''),reason,activated_postgres_at,activation_binding,publication_probe_version,publication_state,publication_expires_at,clock_timestamp(),pg_postmaster_start_time() FROM mail.ingress_source_activation WHERE source_id=$1 FOR UPDATE`, source).Scan(&g.source, &g.generation, &g.policy, &g.version, &g.canary, &g.step, &g.reason, &g.activatedPG, &g.activationBinding, &g.probeVersion, &g.publicationState, &g.publicationExpires, &g.now, &g.postgres)
	if e != nil {
		return g, ingressError(e)
	}
	if g.generation != generation {
		return g, ErrIngressChanged
	}
	if e = tx.QueryRowContext(ctx, `SELECT outstanding,raw_bytes FROM mail.ingress_source_staged_budget WHERE source_id=$1 FOR UPDATE`, source).Scan(&g.outstanding, &g.rawBytes); e != nil {
		return g, ingressError(e)
	}
	return g, nil
}

// Lock exact mailbox identities in stable order before ANY binding or child.
func lockIngressTargets(ctx context.Context, tx *sql.Tx, ids []string) error {
	sorted := append([]string{}, ids...)
	sort.Strings(sorted)
	previous := ""
	for _, id := range sorted {
		if !verificationUUID(id) {
			return ErrIngressChanged
		}
		if id == previous {
			continue
		}
		previous = id
		var found string
		if e := tx.QueryRowContext(ctx, `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR SHARE`, id).Scan(&found); e != nil {
			return ingressError(e)
		}
		if e := tx.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.mailbox_projection WHERE mailbox_id=$1 FOR SHARE`, id).Scan(&found); e != nil {
			return ingressError(e)
		}
	}
	return nil
}

func registerIngressGate(ctx context.Context, tx *sql.Tx, r IngressReservation) error {
	// Only the append migration can create legacy-unverified. A successful new
	// reservation cannot expose a route-state row without its staged gate.
	if _, e := tx.ExecContext(ctx, `INSERT INTO mail.ingress_source_activation(source_id,generation,policy) VALUES($1,$2,'staged') ON CONFLICT(source_id) DO NOTHING`, r.SourceID, r.Generation); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO mail.ingress_source_staged_budget(source_id) VALUES($1) ON CONFLICT DO NOTHING`, r.SourceID); e != nil {
		return e
	}
	var generation string
	if e := tx.QueryRowContext(ctx, `SELECT generation::text FROM mail.ingress_source_activation WHERE source_id=$1`, r.SourceID).Scan(&generation); e != nil {
		return e
	}
	if generation != r.Generation {
		return ErrIngressChanged
	}
	return nil
}

// Gate versions are checked even on coordinator cache hits. A missing gate is
// never interpreted as an old source; only migration38 writes that provenance.
func (s Store) IngressGateVersion(ctx context.Context, source, generation string) (int64, error) {
	if !verificationUUID(source) || !verificationUUID(generation) {
		return 0, ErrIngressChanged
	}
	var version int64
	e := s.DB.QueryRowContext(ctx, `SELECT gate_version FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&version)
	return version, ingressError(e)
}

func (s Store) IngressActivation(ctx context.Context, source, generation string) (IngressActivationView, error) {
	var out IngressActivationView
	if !verificationUUID(source) || !verificationUUID(generation) {
		return out, ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var activatedPG *time.Time
	var live time.Time
	var childState string
	var revoked, expires, sourceAt, publicAt *time.Time
	e = tx.QueryRowContext(ctx, `SELECT g.source_id::text,g.generation::text,g.policy,g.gate_version,g.reason,b.outstanding,g.activated_postgres_at,pg_postmaster_start_time(),clock_timestamp(),COALESCE(c.state,''),c.revoked_at,c.expires_at,c.source_proof_at,c.public_proof_at FROM mail.ingress_source_activation g JOIN mail.ingress_source_staged_budget b USING(source_id) LEFT JOIN mail.setup_verification_inbound c ON c.id=g.canary_id OR g.canary_id IS NULL AND c.run_id=g.activated_run_id WHERE g.source_id=$1 AND g.generation=$2`, source, generation).Scan(&out.SourceID, &out.Generation, &out.Policy, &out.GateVersion, &out.Reason, &out.Held, &activatedPG, &live, &out.CheckedAt, &childState, &revoked, &expires, &sourceAt, &publicAt)
	if e != nil {
		return out, ingressError(e)
	}
	out.Reason = safeIngressActivationReason(out.Reason)
	out.State = out.Policy
	out.SourceChainVerified = sourceAt != nil
	out.PublicPathVerified = publicAt != nil
	if out.Policy == "activated" && (activatedPG == nil || !activatedPG.Equal(live)) {
		out.State = "revalidation-required"
		out.Reason = "postgres-restarted"
	} else if out.Policy == "staged" {
		if childState != "" {
			out.State = childState
		}
		if sourceAt != nil && publicAt == nil {
			out.State = "source-chain-verified-public-pending"
		}
		if revoked != nil || expires != nil && !out.CheckedAt.Before(*expires) {
			out.State = "closing-canary-route"
		}
	}
	// Route/public-rule publication is a separate observed fact, never inferred
	// from the policy transition. Its exact projection is filled by its observer.
	if e = tx.Commit(); e != nil {
		return IngressActivationView{}, e
	}
	return out, nil
}

func ingressGateOrdinary(g ingressGate) bool {
	return g.policy == "legacy-unverified" || g.policy == "activated"
}

// Receiving an already-confirmed immutable claim survives runtime authorization
// loss; publishing any new ordinary route requires a current machine probe.
func ingressGateMayPublish(g ingressGate) bool {
	return g.policy == "legacy-unverified" || g.policy == "activated" && g.activatedPG != nil && g.activatedPG.Equal(g.postgres) && g.publicationState == "observed" && g.publicationExpires != nil && g.now.Before(*g.publicationExpires)
}

// Snapshot filters only NEW-source authorization. Legacy behavior and every
// old accepted task remain intact. No network runs in this read transaction.
func (s Store) filterIngressRoutes(ctx context.Context, source, generation string, routes []IngressRoute) ([]IngressRoute, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var policy, canary string
	var activatedPG, publicationExpires *time.Time
	var publicationState string
	var live, now time.Time
	e = tx.QueryRowContext(ctx, `SELECT policy,COALESCE(canary_id::text,''),activated_postgres_at,publication_state,publication_expires_at,pg_postmaster_start_time(),clock_timestamp() FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&policy, &canary, &activatedPG, &publicationState, &publicationExpires, &live, &now)
	if e != nil {
		return nil, ingressError(e)
	}
	if policy == "legacy-unverified" || policy == "activated" && activatedPG != nil && activatedPG.Equal(live) && publicationState == "observed" && publicationExpires != nil && now.Before(*publicationExpires) {
		return routes, tx.Commit()
	}
	if policy == "activated" {
		return nil, ErrIngressActivationRequired
	}
	out := []IngressRoute{}
	if canary != "" {
		var selected IngressRoute
		var pg time.Time
		var expires time.Time
		var revoked, closed *time.Time
		var ready bool
		e = tx.QueryRowContext(ctx, `SELECT c.address,c.mailbox_id::text,c.owner_anchor,c.claim_version::text,c.postgres_started_at,c.expires_at,c.revoked_at,c.closed_at,EXISTS(SELECT 1 FROM mail.ingress_activation_step s WHERE s.canary_id=c.id AND s.name='prepare' AND s.state='observed') FROM mail.setup_verification_inbound c WHERE c.id=$1`, canary).Scan(&selected.Address, &selected.MailboxID, &selected.OwnerAnchor, &selected.ClaimVersion, &pg, &expires, &revoked, &closed, &ready)
		if e != nil {
			return nil, ingressError(e)
		}
		if revoked != nil || closed != nil || !pg.Equal(live) || !now.Before(expires) {
			return nil, ErrIngressActivationRequired
		}
		if ready {
			for _, route := range routes {
				if route == selected {
					out = append(out, route)
				}
			}
		}
	}
	return out, tx.Commit()
}

func ingressPermissionEqual(a, b IngressRoutePermission) bool {
	return a.SourceID == b.SourceID && a.Generation == b.Generation && a.GateVersion == b.GateVersion && a.ProbeVersion == b.ProbeVersion && a.Purpose == b.Purpose && a.CanaryID == b.CanaryID && a.StepID == b.StepID && a.CutoverStepID == b.CutoverStepID && a.LeaseToken == b.LeaseToken && a.ExpiresAt.Equal(b.ExpiresAt) && a.RoutesFingerprint == b.RoutesFingerprint
}

// Marshaling internal DB facts is explicit. Permission/public binding structs
// themselves retain json:"-" so they can never leak via a public response.
func activationJSON(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 32768 {
		return nil, ErrSetupVerificationInvalid
	}
	return raw, nil
}

// gateRoutePermission is called after exact target locks, before a binding or
// child can be changed. Normal coordinator code cannot manufacture a canary
// permission: only the active durable administrator step authorizes it.
type ingressActivationContextKey struct{}

// Only the handler that owns a durable private claim may enter a selected
// canary effect. Public bodies contain no lease/receipt/context value. The same
// Store transaction rechecks it; the value alone is never an authorization.
func IngressActivationContext(ctx context.Context, c SetupVerificationInboundClaim) context.Context {
	return context.WithValue(ctx, ingressActivationContextKey{}, c)
}

func gateRoutePermission(ctx context.Context, tx *sql.Tx, g ingressGate, routes []IngressRoute, kind string) (IngressRoutePermission, error) {
	if c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim); ok {
		return cutoverRoutePermission(ctx, tx, g, routes, kind, c)
	}
	var out IngressRoutePermission
	fp, _, e := IngressRoutesFingerprint(routes)
	if e != nil {
		return out, e
	}
	out = IngressRoutePermission{SourceID: g.source, Generation: g.generation, GateVersion: g.version, ProbeVersion: g.probeVersion, Purpose: "normal", RoutesFingerprint: fp}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return out, e
	}
	if ingressGateMayPublish(g) && g.step == "" {
		if kind == "source" {
			if e := normalIngressSourceCutoverGuard(ctx, tx, g, routes); e != nil {
				return IngressRoutePermission{}, e
			}
		}
		return out, nil
	}
	if g.canary == "" || g.step == "" {
		return IngressRoutePermission{}, ErrIngressActivationRequired
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR SHARE`, g.canary))
	if e != nil {
		return IngressRoutePermission{}, e
	}
	var name, state, token string
	var version int64
	var until, pg time.Time
	var authorized *time.Time
	e = tx.QueryRowContext(ctx, `SELECT name,state,lease_token::text,gate_version,lease_until,postgres_started_at,authorized_at FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR SHARE`, g.step, g.canary).Scan(&name, &state, &token, &version, &until, &pg, &authorized)
	if e != nil {
		return IngressRoutePermission{}, e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return IngressRoutePermission{}, e
	}
	if version != g.version || !pg.Equal(g.postgres) || !g.now.Before(until) || state != "prepared" || authorized == nil || g.now.Before(*authorized) || g.now.Sub(*authorized) > 5*time.Second {
		return IngressRoutePermission{}, ErrIngressActivationRequired
	}
	closing := name == "close-source-route" && kind == "source" || name == "close-public-rule" && kind == "public"
	selected := IngressRoute{Address: child.address, MailboxID: child.mailbox, OwnerAnchor: child.owner, ClaimVersion: child.claim}
	// Preserve every unrelated currently published tuple. The permission is an
	// exact add/remove of this child, never a broad replace permission.
	expected := []IngressRoute{}
	rows, e := tx.QueryContext(ctx, `SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 AND closed_sequence IS NULL ORDER BY address`, g.source, g.generation)
	if e != nil {
		return IngressRoutePermission{}, e
	}
	found := false
	for rows.Next() {
		var route IngressRoute
		if e = rows.Scan(&route.Address, &route.MailboxID, &route.OwnerAnchor, &route.ClaimVersion); e != nil {
			rows.Close()
			return IngressRoutePermission{}, e
		}
		if route.Address == selected.Address {
			if route != selected {
				rows.Close()
				return IngressRoutePermission{}, ErrIngressChanged
			}
			found = true
			if closing && (kind == "public" || child.sourceIntroduced) {
				continue
			}
		}
		expected = append(expected, route)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return IngressRoutePermission{}, e
	}
	if closing {
		out.Purpose = "withdraw-canary"
	} else {
		if !child.live(g) || kind == "source" && name != "source-route" || kind == "public" && name != "public-rule" || kind == "destination" && name != "destination" {
			return IngressRoutePermission{}, ErrIngressActivationRequired
		}
		if !found {
			expected = append(expected, selected)
		}
		out.Purpose = "canary"
	}
	expectedFP, _, e := IngressRoutesFingerprint(expected)
	if e != nil || expectedFP != fp {
		return IngressRoutePermission{}, ErrIngressActivationRequired
	}
	claim, ok := ctx.Value(ingressActivationContextKey{}).(SetupVerificationInboundClaim)
	if !ok || claim.SourceID != g.source || claim.Generation != g.generation || claim.CanaryID != child.id || claim.GateVersion != g.version || claim.StepID != g.step || claim.Host.Lease != token || !claim.Host.LeaseUntil.Equal(until) {
		return IngressRoutePermission{}, ErrIngressActivationRequired
	}
	out.CanaryID = child.id
	out.StepID = g.step
	out.LeaseToken = token
	out.ExpiresAt = until
	if e = ingressMutationPermissionCurrent(ctx, tx, out); e != nil {
		return IngressRoutePermission{}, e
	}
	return out, nil
}

func issueIngressPermission(ctx context.Context, tx *sql.Tx, p IngressRoutePermission, operationID string) error {
	if e := ingressMutationPermissionCurrent(ctx, tx, p); e != nil {
		return e
	}
	if p.CutoverStepID != "" {
		return issueIngressSwitchPermission(ctx, tx, p, operationID)
	}
	if p.Purpose == "normal" {
		return nil
	}
	if !verificationUUID(operationID) || !verificationUUID(p.StepID) || !verificationUUID(p.LeaseToken) {
		return ErrIngressChanged
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state='issued',issued_at=clock_timestamp(),operation_id=$2,reason='external-outcome-pending' WHERE id=$1 AND state='prepared' AND operation_id IS NULL AND lease_token=$3 AND lease_until>clock_timestamp() AND authorized_at<=clock_timestamp() AND authorized_at>=clock_timestamp()-interval '5 seconds' AND gate_version=$4 AND postgres_started_at=pg_postmaster_start_time()`, p.StepID, operationID, p.LeaseToken, p.GateVersion)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrIngressActivationRequired
	}
	// The intent says this arm may have introduced the exact tuple; it is not
	// proof of external success. Unknown completion still needs original readback.
	var name string
	if e = tx.QueryRowContext(ctx, `SELECT name FROM mail.ingress_activation_step WHERE id=$1`, p.StepID).Scan(&name); e != nil {
		return e
	}
	if p.Purpose == "canary" && name == "source-route" {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound c SET source_introduced=true WHERE c.id=$1 AND NOT EXISTS(SELECT 1 FROM mail.ingress_binding b WHERE b.id=c.binding_id AND b.closed_sequence IS NULL)`, p.CanaryID)
	} else if p.Purpose == "canary" && name == "public-rule" {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET public_introduced=true WHERE id=$1`, p.CanaryID)
	}
	return e
}

// This local predicate is for replacement/cutover eligibility, not a proof of
// current provider status. A source-chain-only canary can never withdraw an old
// draining source even when its exact single receive binding is functioning.
// IngressNormalPublicationAllowed reports whether ordinary synchronization may
// run for the source. A draining source only keeps or withdraws routes it has
// already published, so its activation suffices; a lapsed publication probe
// (Core apply, restart) must not stop it from withdrawing revoked addresses.
func (s Store) IngressNormalPublicationAllowed(ctx context.Context, source, generation string, draining bool) (bool, error) {
	if !verificationUUID(source) || !verificationUUID(generation) {
		return false, ErrIngressChanged
	}
	var allowed bool
	e := s.DB.QueryRowContext(ctx, ingressNormalGateQuery, source, generation, draining).Scan(&allowed)
	return allowed, ingressError(e)
}

const ingressNormalGateQuery = `SELECT active_step_id IS NULL AND (policy='legacy-unverified' OR (policy='activated' AND ($3 OR (activated_postgres_at=pg_postmaster_start_time() AND publication_state='observed' AND publication_expires_at>clock_timestamp())))) FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`

func ingressOperationGateMatches(version, probe int64, step string, p IngressRoutePermission, cutover ...string) bool {
	actual := ""
	if len(cutover) > 1 {
		return false
	}
	if len(cutover) == 1 {
		actual = cutover[0]
	}
	return (version == p.GateVersion || version == 0 && p.Purpose == "normal" && p.ProbeVersion == 0) && probe == p.ProbeVersion && step == p.StepID && actual == p.CutoverStepID
}

func ingressActivationReason(reason string) bool {
	if ingressStepFailureReason(reason) == reason {
		return true
	}
	switch reason {
	case "original-verification-terminal", "source-staged", "legacy-provenance-unverified", "canary-prepared", "step-prepared", "inbound-step-pending", "selected-external-readback-observed", "public-mx-accepted-awaiting-source", "public-mx-accepted", "source-public-path-activated", "canary-permission-closed-original-rule-retained", "owned-canary-withdrawal-observed", "historical-owned-withdrawal-observed", "historical-external-readback-observed", "source-chain-verified-public-pending", "native-processed-not-stored", "canary-closing", "canary-cancelled", "source-copy-retained", "canary-challenge-matched", "canary-challenge-not-matched", "canary-candidate", "source-not-activated", "original-task-complete", "source-activated-original-target", "awaiting-source-copy", "external-outcome-pending", "public-smtp-outcome-pending", "canary-route-withdrawn", "canary-cancelled-cleanup-required":
		return true
	}
	return false
}
func safeIngressActivationReason(reason string) string {
	if ingressActivationReason(reason) {
		return reason
	}
	return "observation-unavailable"
}
