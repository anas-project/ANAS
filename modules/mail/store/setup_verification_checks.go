package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

//go:embed setup_verification_checks.sql
var setupVerificationChecksSchema string

const SetupVerificationChecksLeaseDuration = 120 * time.Second
const SetupVerificationMaximumCheckAttempts = 128

// The opaque receipt and lease are deliberately outside the serializable input.
// Input is reconstructed from the current transaction, never browser JSON.
type SetupVerificationChecksInput struct {
	Owner                 string                              `json:"owner"`
	Draft                 SetupDraft                          `json:"draft"`
	Target                SetupVerificationTarget             `json:"target"`
	ProjectionFingerprint string                              `json:"projection_fingerprint"`
	Source                *application.MailVerificationSource `json:"source"`
	Route                 SetupVerificationRouteObservation   `json:"route"`
}
type SetupVerificationRouteObservation struct {
	Known                bool   `json:"known"`
	Generation           string `json:"generation"`
	Revision             int64  `json:"revision"`
	Sequence             int64  `json:"sequence"`
	Fingerprint          string `json:"fingerprint"`
	BindingID            string `json:"binding_id"`
	FirstSequence        int64  `json:"first_sequence"`
	Worker               string `json:"worker"`
	WorkerRuleID         string `json:"worker_rule_id"`
	WorkerFingerprint    string `json:"worker_fingerprint"`
	ForwardAccount       string `json:"forward_account"`
	ForwardZone          string `json:"forward_zone"`
	ForwardDomain        string `json:"forward_domain"`
	ForwardDestinationID string `json:"forward_destination_id"`
	ForwardRuleID        string `json:"forward_rule_id"`
	ForwardFingerprint   string `json:"forward_fingerprint"`
}
type SetupVerificationChecksClaim struct {
	Host      SetupVerificationClaim       `json:"-"`
	Attempt   int                          `json:"-"`
	StartedAt time.Time                    `json:"-"`
	Input     SetupVerificationChecksInput `json:"-"`
}

func (SetupVerificationChecksClaim) String() string     { return "[private verification checks claim]" }
func (c SetupVerificationChecksClaim) GoString() string { return c.String() }

// Only these typed, safe fields are retained or returned. Error strings, tokens,
// secret digests, protocol payloads and arbitrary provider JSON have no field.
type SetupVerificationCheckObservation struct {
	Name               string     `json:"name"`
	Layer              string     `json:"layer"`
	State              string     `json:"state"`
	Reason             string     `json:"reason"`
	StartedAt          time.Time  `json:"started_at"`
	CheckedAt          time.Time  `json:"checked_at"`
	ObservedAt         *time.Time `json:"observed_at,omitempty"`
	SourceID           string     `json:"source_id,omitempty"`
	Generation         string     `json:"generation,omitempty"`
	RouteRevision      *int64     `json:"route_revision,omitempty"`
	ProjectionRevision string     `json:"projection_revision,omitempty"`
	CapacityBytes      *int64     `json:"capacity_bytes,omitempty"`
	UsedBytes          *int64     `json:"used_bytes,omitempty"`
}

// ObservedChecks is the latest persisted attempt, not current readiness. Its
// result times remain historical even after the enclosing run is invalidated.
// The SELECT deliberately excludes the private input, receipt and lease.
type SetupVerificationChecksView struct {
	Attempt    int                                 `json:"attempt"`
	Version    int64                               `json:"version"`
	State      string                              `json:"state"`
	Reason     string                              `json:"reason"`
	Historical bool                                `json:"historical"`
	StartedAt  time.Time                           `json:"started_at"`
	FinishedAt *time.Time                          `json:"finished_at"`
	Checks     []SetupVerificationCheckObservation `json:"checks"`
}

func verificationChecksView(ctx context.Context, tx *sql.Tx, runID string) (*SetupVerificationChecksView, error) {
	var out SetupVerificationChecksView
	var raw []byte
	e := tx.QueryRowContext(ctx, `SELECT attempt,version,state,reason,started_at,finished_at,results FROM mail.setup_verification_checks WHERE run_id=$1 ORDER BY attempt DESC LIMIT 1`, runID).Scan(&out.Attempt, &out.Version, &out.State, &out.Reason, &out.StartedAt, &out.FinishedAt, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	return verificationChecksPublic(out, raw)
}

func verificationChecksPublic(out SetupVerificationChecksView, raw []byte) (*SetupVerificationChecksView, error) {
	if out.Attempt < 1 || out.Attempt > SetupVerificationMaximumCheckAttempts || out.Version < 1 || out.StartedAt.IsZero() ||
		(out.State != "observing" && out.State != "recorded" && out.State != "unknown") ||
		(out.State == "observing") != (out.FinishedAt == nil) ||
		out.FinishedAt != nil && out.FinishedAt.Before(out.StartedAt) {
		return nil, ErrSetupVerificationInvalid
	}
	out.Reason = verificationReason(out.Reason)
	out.Historical = true
	out.Checks = []SetupVerificationCheckObservation{}
	if len(raw) == 0 {
		if out.State == "recorded" {
			return nil, ErrSetupVerificationInvalid
		}
		return &out, nil
	}
	if out.FinishedAt == nil || !verificationDecode(raw, &out.Checks, 32768) || len(out.Checks) != len(verificationCheckLayers) {
		return nil, ErrSetupVerificationInvalid
	}
	seen := map[string]bool{}
	// Revalidate the public shape independently of any now-expired private
	// binding. No arbitrary persisted string can become browser-facing output.
	for _, x := range out.Checks {
		layer, exists := verificationCheckLayers[x.Name]
		if !exists || layer != x.Layer || seen[x.Name] || !verificationCheckReason(x.Reason) ||
			(x.State != "passed" && x.State != "failed" && x.State != "unknown" && x.State != "not-applicable") ||
			x.StartedAt.IsZero() || x.StartedAt.Before(out.StartedAt.Add(-5*time.Second)) || x.CheckedAt.Before(x.StartedAt) || x.CheckedAt.After(out.FinishedAt.Add(5*time.Second)) ||
			x.ObservedAt != nil && (x.ObservedAt.IsZero() || x.ObservedAt.After(x.CheckedAt)) ||
			(x.SourceID == "") != (x.Generation == "") || x.SourceID != "" && (!verificationUUID(x.SourceID) || !verificationUUID(x.Generation)) ||
			x.RouteRevision != nil && (x.SourceID == "" || *x.RouteRevision < 0 || *x.RouteRevision >= 9007199254740991) ||
			x.ProjectionRevision != "" && !verificationUUID(x.ProjectionRevision) ||
			x.CapacityBytes != nil && (*x.CapacityBytes < 1 || *x.CapacityBytes > 9007199254740991) ||
			x.UsedBytes != nil && (x.CapacityBytes == nil || *x.UsedBytes < 0 || *x.UsedBytes > *x.CapacityBytes) {
			return nil, ErrSetupVerificationInvalid
		}
		seen[x.Name] = true
		if x.State == "passed" {
			expected := map[string]string{"policy": "policy-observed", "source-access": "source-access-observed", "source-status": "source-status-observed", "source-route": "source-route-observed", "provider-route": "provider-route-observed", "native-projection": "native-projection-observed", "dns": "dns-observed", "dependencies": "dependencies-recently-observed", "authorization": "authorization-observed"}
			if expected[x.Name] != x.Reason {
				return nil, ErrSetupVerificationInvalid
			}
		}
	}
	return &out, nil
}

type SetupVerificationChecksResult struct {
	Before application.MailVerificationBindingResult `json:"-"`
	After  application.MailVerificationBindingResult `json:"-"`
	Checks []SetupVerificationCheckObservation       `json:"checks"`
}

func (SetupVerificationChecksResult) String() string     { return "[private verification checks result]" }
func (c SetupVerificationChecksResult) GoString() string { return c.String() }

var verificationCheckLayers = map[string]string{
	"policy": "configuration", "source-access": "authorization", "source-status": "source",
	"source-route": "source", "provider-route": "source", "native-projection": "native",
	"dns": "dns", "dependencies": "dependencies", "authorization": "authorization", "notification": "notification",
}

func verificationCheckReason(reason string) bool {
	switch reason {
	case "checks-pending", "checks-recorded", "checks-unavailable", "checks-input-changed", "checks-response-invalid", "checks-capacity",
		"policy-observed", "policy-mismatch", "limits-unconfirmed", "source-not-selected", "source-config-mismatch", "source-draining",
		"source-authentication", "source-rate-limited", "source-missing", "source-response-invalid", "source-unavailable",
		"source-access-observed", "source-status-observed", "source-storage-pressure", "source-route-observed", "source-route-missing", "source-route-mismatch",
		"provider-route-observed", "provider-route-unrecorded", "provider-route-missing", "provider-route-conflict", "provider-route-unavailable", "provider-route-not-selected",
		"provider-authentication", "provider-rate-limited", "provider-destination-pending", "provider-response-invalid",
		"native-projection-observed", "native-projection-mismatch", "native-projection-unavailable", "target-not-selected",
		"dns-observed", "dns-not-found", "dns-mismatch", "dns-unavailable", "dns-expected-target-unknown",
		"dependencies-recently-observed", "dependencies-unavailable", "dependencies-not-observed", "dependency-observation-stale",
		"authorization-observed", "notification-delivery-unverified", "local-delivery-unverified", "cloud-storage-unverified":
		return true
	}
	return reason == "direct-no-cloud-source" || reason == "notification-not-selected"
}

func checksInput(ctx context.Context, tx *sql.Tx, v verificationRun) (SetupVerificationChecksInput, error) {
	out := SetupVerificationChecksInput{Owner: v.owner, Draft: v.draft, Target: v.target}
	if v.target.MailboxID != "" {
		p, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, v.target.MailboxID))
		if e != nil {
			return out, e
		}
		if !p.Applied || p.Revision != v.target.ProjectionRevision || p.Epoch != v.target.AuthorizationEpoch || p.Mailbox.OwnerAnchor != v.owner {
			return out, ErrSetupVerificationConflict
		}
		out.ProjectionFingerprint = p.Fingerprint
	}
	if v.target.SourceID == "" {
		return out, nil
	}
	for _, source := range v.binding.Sources {
		if source.ID == v.target.SourceID {
			copy := source
			copy.Domains = append([]string{}, source.Domains...)
			out.Source = &copy
		}
	}
	if out.Source == nil {
		return out, ErrSetupVerificationConflict
	}
	q := &out.Route
	var observed sql.NullTime
	e := tx.QueryRowContext(ctx, `SELECT generation::text,revision,sequence,fingerprint,observed_at FROM mail.ingress_route_state WHERE source_id=$1`, v.target.SourceID).Scan(&q.Generation, &q.Revision, &q.Sequence, &q.Fingerprint, &observed)
	if errors.Is(e, sql.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	q.Known = observed.Valid && q.Generation == out.Source.Generation && q.Revision > 0
	if v.target.MailboxID == "" {
		return out, nil
	}
	binding := IngressBinding{SourceID: v.target.SourceID, Generation: out.Source.Generation, Address: v.target.Address, MailboxID: v.target.MailboxID, OwnerAnchor: v.owner, ClaimVersion: v.target.ClaimVersion}
	e = tx.QueryRowContext(ctx, `SELECT id,first_sequence FROM mail.ingress_binding WHERE id=$1 AND closed_sequence IS NULL`, binding.Key()).Scan(&q.BindingID, &q.FirstSequence)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	if q.BindingID == "" {
		return out, nil
	}
	e = tx.QueryRowContext(ctx, `SELECT worker,COALESCE(rule_id,''),COALESCE(fingerprint,'') FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3 AND observed_at IS NOT NULL`, v.target.SourceID, out.Source.Generation, v.target.Address).Scan(&q.Worker, &q.WorkerRuleID, &q.WorkerFingerprint)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `SELECT s.account_id,s.zone_id,s.delivery_domain,COALESCE(d.destination_id,''),COALESCE(r.rule_id,''),COALESCE(r.fingerprint,'') FROM mail.forward_source s JOIN mail.forward_destination d ON d.source_id=s.source_id AND d.binding_id=$3 AND d.state='created' LEFT JOIN mail.forward_rule r ON r.binding_id=d.binding_id AND r.state='created' WHERE s.source_id=$1 AND s.generation=$2`, v.target.SourceID, out.Source.Generation, q.BindingID).Scan(&q.ForwardAccount, &q.ForwardZone, &q.ForwardDomain, &q.ForwardDestinationID, &q.ForwardRuleID, &q.ForwardFingerprint)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	return out, nil
}

func (s Store) ClaimSetupVerificationChecks(ctx context.Context, a SetupVerificationAuthority, operation string, version int64) (SetupVerificationChecksClaim, error) {
	var zero SetupVerificationChecksClaim
	if !VerificationOperationValid(operation) || version < 1 {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return zero, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return zero, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return zero, e
	}
	if v.owner != a.Owner {
		return zero, ErrSetupVerificationNotFound
	}
	if v.version != version {
		return zero, ErrSetupVerificationConflict
	}
	if verificationTerminal(v.state) {
		return zero, ErrSetupVerificationTerminal
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return zero, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
		return zero, e
	}
	stale := verificationStale(v, draft, a, sid, target)
	if stale == "" && (v.receipt == "" || v.binding == nil || v.bindingExpires == nil) {
		return zero, ErrSetupVerificationConflict
	}
	if stale == "" && !v.now.Before(*v.bindingExpires) {
		stale = "receipt_expired"
	}
	var active, expired bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started'),EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started' AND lease_until<=clock_timestamp())`, v.id).Scan(&active, &expired); e != nil {
		return zero, e
	}
	if stale == "" && expired {
		stale = "effect-outcome-unknown"
	}
	if stale != "" {
		if e = verificationInvalidate(ctx, tx, v, verificationTerminalState(stale), stale); e != nil {
			return zero, e
		}
		if e = tx.Commit(); e != nil {
			return zero, e
		}
		return zero, ErrSetupVerificationTerminal
	}
	if v.lease != "" || active {
		return zero, ErrSetupVerificationBusy
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_checks WHERE run_id=$1`, v.id).Scan(&count); e != nil {
		return zero, e
	}
	if count >= SetupVerificationMaximumCheckAttempts {
		return zero, ErrSetupVerificationCapacity
	}
	in, e := checksInput(ctx, tx, v)
	if e != nil {
		return zero, e
	}
	raw, e := json.Marshal(in)
	if e != nil || len(raw) > 24576 {
		return zero, ErrSetupVerificationInvalid
	}
	lease, e := mailboxID()
	if e != nil {
		return zero, e
	}
	until := v.now.Add(SetupVerificationChecksLeaseDuration)
	if until.After(v.expires) {
		until = v.expires
	}
	if until.After(*v.bindingExpires) {
		until = *v.bindingExpires
	}
	until = until.Truncate(time.Microsecond)
	if !until.After(v.now) {
		return zero, ErrSetupVerificationTerminal
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_checks(run_id,attempt,version,lease_token,started_at,lease_until,state,reason,input) VALUES($1,$2,$3,$4,$5,$6,'observing','checks-pending',$7::jsonb)`, v.id, count+1, v.version+1, lease, v.now, until, raw)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='observing',reason='checks-pending',version=version+1,lease_token=$2,lease_until=$3,updated_at=clock_timestamp() WHERE id=$1`, v.id, lease, until)
	if e != nil {
		return zero, e
	}
	claim := SetupVerificationChecksClaim{Host: SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version + 1, Lease: lease, LeaseUntil: until, Action: "revalidate", Receipt: v.receipt, BindingExpiresAt: v.bindingExpires, Binding: v.binding}, Attempt: count + 1, StartedAt: v.now, Input: in}
	// Never return usable private work after an unknown commit acknowledgement.
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return claim, nil
}

func checksAttempt(ctx context.Context, tx *sql.Tx, c SetupVerificationChecksClaim, live bool) error {
	var input []byte
	var started, until time.Time
	var state string
	e := tx.QueryRowContext(ctx, `SELECT input,started_at,lease_until,state FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=$2 AND version=$3 AND lease_token=$4`, c.Host.RunID, c.Attempt, c.Host.Version, c.Host.Lease).Scan(&input, &started, &until, &state)
	if errors.Is(e, sql.ErrNoRows) {
		return ErrSetupVerificationConflict
	}
	if e != nil {
		return e
	}
	var actual SetupVerificationChecksInput
	if !verificationDecode(input, &actual, 32768) || !reflect.DeepEqual(actual, c.Input) || !started.Equal(c.StartedAt) || !until.Equal(c.Host.LeaseUntil) || live && state != "observing" {
		return ErrSetupVerificationConflict
	}
	return nil
}

// Both host observations must prove the original private receipt and immutable
// public binding. The before observation may legitimately be >60s old at commit
// after bounded source reads, but never precedes this exact 120s attempt.
func SetupVerificationChecksHostValid(c SetupVerificationChecksClaim, r application.MailVerificationBindingResult, now time.Time) bool {
	return c.Host.Action == "revalidate" && c.Host.BindingExpiresAt != nil && r.State == "complete" && SetupVerificationBindingResultValid(r, now) && r.Receipt == c.Host.Receipt && r.ExpiresAt.Equal(*c.Host.BindingExpiresAt) && verificationBindingEqual(r.Binding, c.Host.Binding) && !r.CheckedAt.Before(c.StartedAt.Add(-5*time.Second)) && r.CheckedAt.Before(c.Host.LeaseUntil)
}
func ValidateSetupVerificationChecks(c SetupVerificationChecksClaim, r SetupVerificationChecksResult, now time.Time) bool {
	if c.Attempt < 1 || c.Attempt > SetupVerificationMaximumCheckAttempts || !verificationUUID(c.Host.RunID) || !verificationUUID(c.Host.Lease) || !c.StartedAt.Before(c.Host.LeaseUntil) || c.Host.LeaseUntil.After(c.StartedAt.Add(SetupVerificationChecksLeaseDuration)) || !now.Before(c.Host.LeaseUntil) || !SetupVerificationChecksHostValid(c, r.Before, r.Before.CheckedAt) || !SetupVerificationChecksHostValid(c, r.After, now) || r.After.CheckedAt.Before(r.Before.CheckedAt) || len(r.Checks) != len(verificationCheckLayers) {
		return false
	}
	seen := map[string]bool{}
	for _, x := range r.Checks {
		layer, exists := verificationCheckLayers[x.Name]
		if !exists || layer != x.Layer || seen[x.Name] || !verificationCheckReason(x.Reason) || x.StartedAt.IsZero() || x.CheckedAt.Before(x.StartedAt) || x.StartedAt.Before(r.Before.CheckedAt.Add(-5*time.Second)) || x.Name != "authorization" && x.CheckedAt.After(r.After.CheckedAt.Add(5*time.Second)) || x.CheckedAt.After(now.Add(5*time.Second)) {
			return false
		}
		seen[x.Name] = true
		// Administrator proof belongs to the actual fresh check after the
		// second host read. Other observations remain enclosed by those reads.
		if x.Name == "authorization" && x.StartedAt.Before(r.After.CheckedAt.Add(-5*time.Second)) {
			return false
		}
		if x.State != "passed" && x.State != "failed" && x.State != "unknown" && x.State != "not-applicable" {
			return false
		}
		if x.ObservedAt != nil && (x.ObservedAt.IsZero() || x.ObservedAt.After(x.CheckedAt)) {
			return false
		}
		if x.SourceID != "" && (c.Input.Source == nil || x.SourceID != c.Input.Source.ID || x.Generation != c.Input.Source.Generation) || x.SourceID == "" && x.Generation != "" {
			return false
		}
		if x.RouteRevision != nil && (*x.RouteRevision < 0 || *x.RouteRevision >= 9007199254740991 || x.SourceID == "") {
			return false
		}
		if x.ProjectionRevision != "" && x.ProjectionRevision != c.Input.Target.ProjectionRevision {
			return false
		}
		if x.CapacityBytes != nil && (*x.CapacityBytes < 1 || *x.CapacityBytes > 9007199254740991) || x.UsedBytes != nil && (x.CapacityBytes == nil || *x.UsedBytes < 0 || *x.UsedBytes > *x.CapacityBytes) {
			return false
		}
		if x.State == "passed" {
			expected := map[string]string{"policy": "policy-observed", "source-access": "source-access-observed", "source-status": "source-status-observed", "source-route": "source-route-observed", "provider-route": "provider-route-observed", "native-projection": "native-projection-observed", "dns": "dns-observed", "dependencies": "dependencies-recently-observed", "authorization": "authorization-observed"}
			if expected[x.Name] != x.Reason {
				return false
			}
			if strings.HasPrefix(x.Name, "source-") && (c.Input.Source == nil || x.SourceID == "" || c.Input.Source.Mode != "active") {
				return false
			}
			if x.Name == "native-projection" && (c.Input.Target.MailboxID == "" || x.ProjectionRevision == "") {
				return false
			}
			if x.Name == "source-status" && (x.CapacityBytes == nil || x.UsedBytes == nil || *x.CapacityBytes != c.Input.Source.CapacityBytes) {
				return false
			}
			if x.Name == "provider-route" && (c.Input.Source == nil || c.Input.Route.WorkerRuleID == "" && c.Input.Route.ForwardRuleID == "") {
				return false
			}
			if x.Name == "source-route" && (x.RouteRevision == nil || *x.RouteRevision != c.Input.Route.Revision || !c.Input.Route.Known || c.Input.Route.BindingID == "") {
				return false
			}
		}
		if x.State == "not-applicable" {
			valid := c.Input.Draft.Inbound == "direct" && (x.Name == "source-access" || x.Name == "source-status" || x.Name == "source-route" || x.Name == "provider-route") && x.Reason == "direct-no-cloud-source"
			valid = valid || x.Name == "notification" && (c.Input.Draft.Inbound == "direct" || c.Input.Draft.NotificationURL == "") && x.Reason == "notification-not-selected"
			valid = valid || x.Name == "provider-route" && c.Input.Source != nil && c.Input.Source.Provider == "cloud-relay" && c.Input.Route.ForwardDomain == "" && x.Reason == "provider-route-not-selected"
			if !valid {
				return false
			}
		}
	}
	return true
}

func (s Store) RecordSetupVerificationChecks(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationChecksClaim, r SetupVerificationChecksResult) (SetupVerificationView, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationView{}, e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return SetupVerificationView{}, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return SetupVerificationView{}, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.Host.RunID))
	if e != nil {
		return SetupVerificationView{}, e
	}
	if v.owner != a.Owner || !verificationClaimMatches(v, c.Host) {
		return SetupVerificationView{}, ErrSetupVerificationConflict
	}
	if e = checksAttempt(ctx, tx, c, true); e != nil {
		return SetupVerificationView{}, e
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return SetupVerificationView{}, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
		return SetupVerificationView{}, e
	}
	reason := verificationStale(v, draft, a, sid, target)
	if reason == "" {
		current, err := checksInput(ctx, tx, v)
		if err != nil {
			return SetupVerificationView{}, err
		}
		if !reflect.DeepEqual(current, c.Input) {
			reason = "checks-input-changed"
		}
	}
	if reason == "" && (!ValidateSetupVerificationChecks(c, r, v.now) || v.bindingChecked != nil && r.Before.CheckedAt.Before(*v.bindingChecked)) {
		reason = "checks-response-invalid"
	}
	if reason != "" {
		if e = verificationInvalidate(ctx, tx, v, verificationTerminalState(reason), reason); e != nil {
			return SetupVerificationView{}, e
		}
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_checks SET state='unknown',reason=$3,finished_at=clock_timestamp() WHERE run_id=$1 AND attempt=$2`, v.id, c.Attempt, verificationReason(reason))
	} else {
		raw, _ := json.Marshal(r.Checks)
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_checks SET state='recorded',reason='checks-recorded',results=$3::jsonb,host_before_at=$4,host_after_at=$5,finished_at=clock_timestamp() WHERE run_id=$1 AND attempt=$2`, v.id, c.Attempt, raw, r.Before.CheckedAt, r.After.CheckedAt)
		if e == nil {
			_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='waiting-producers',reason='checks-recorded',version=version+1,binding_checked_at=$2,lease_token=NULL,lease_until=NULL,updated_at=clock_timestamp() WHERE id=$1`, v.id, r.After.CheckedAt)
		}
		if e == nil {
			e = verificationStep(ctx, tx, v.id, v.version+1, "passed", "bound", r.After.CheckedAt)
		}
		// Update only checks whose existing B names denote this precise read layer.
		// Storage/import/canary steps remain unknown; a Status or DMS Read is not data.
		for _, x := range r.Checks {
			if e != nil {
				break
			}
			if x.Name != "policy" && x.Name != "source-access" && x.Name != "dns" && x.Name != "dependencies" && x.Name != "authorization" {
				continue
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, v.id, v.version+1, x.Name, x.Layer, x.State, x.Reason, x.CheckedAt)
		}
	}
	if e != nil {
		return SetupVerificationView{}, e
	}
	v, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, v.id))
	if e != nil {
		return SetupVerificationView{}, e
	}
	view, e := verificationView(ctx, tx, v, a)
	if e != nil {
		return view, e
	}
	if e = tx.Commit(); e != nil {
		return SetupVerificationView{}, e
	}
	return view, nil
}

// A delayed negative observation can only terminate this same operation. It
// cannot complete any proof or replay an effect after timeout/restart/revocation.
func (s Store) FailSetupVerificationChecks(ctx context.Context, c SetupVerificationChecksClaim, reason string) error {
	if !verificationUUID(c.Host.RunID) || !verificationUUID(c.Host.Lease) || c.Attempt < 1 {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.Host.RunID))
	if e != nil {
		return e
	}
	if v.operation != c.Host.OperationID {
		return ErrSetupVerificationConflict
	}
	if e = checksAttempt(ctx, tx, c, false); e != nil {
		return e
	}
	if e = verificationInvalidate(ctx, tx, v, "unknown", verificationReason(reason)); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_checks SET state='unknown',reason=$3,finished_at=clock_timestamp() WHERE run_id=$1 AND attempt=$2`, v.id, c.Attempt, verificationReason(reason))
	if e != nil {
		return e
	}
	return tx.Commit()
}
