package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"time"
)

// Admission is private Consumer control, never HTTP proof. Missing means an
// original legacy/ordinary task; an existing held row can never be skipped.
type IngressAdmission struct {
	State, CanaryID, RawSHA256   string    `json:"-"`
	Download, Native, DiscardRaw bool      `json:"-"`
	NativeUntil                  time.Time `json:"-"`
}

func (IngressAdmission) String() string     { return "[private ingress admission]" }
func (x IngressAdmission) GoString() string { return x.String() }

type ingressStageAdmission struct {
	g             ingressGate
	child         *inboundCanary
	state, reason string
	chargeRaw     bool
	existing      bool
}

// Called before any binding/child/task lock. Acquiring the mailbox/projection
// pair before binding also fixes the old Stage-only lock-order asymmetry.
func prepareIngressAdmission(ctx context.Context, tx *sql.Tx, o IngressObservation) (ingressStageAdmission, error) {
	var out ingressStageAdmission
	g, e := lockIngressGate(ctx, tx, o.SourceID, o.Generation)
	if e != nil {
		return out, e
	}
	out.g = g
	if e = lockIngressTargets(ctx, tx, []string{o.MailboxID}); e != nil {
		if errors.Is(e, ErrIngressChanged) {
			return out, ErrIngressTarget
		}
		return out, e
	}
	return out, nil
}

// Called after the original binding/current-claim checks and before task INSERT.
func decideIngressAdmission(ctx context.Context, tx *sql.Tx, o IngressObservation, a *ingressStageAdmission) error {
	var exists bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_message WHERE id=$1)`, o.Key()).Scan(&exists); e != nil {
		return e
	}
	if exists {
		a.existing = true
		return nil
	}
	ordinary := ingressGateOrdinary(a.g)
	if ordinary && a.g.canary == "" {
		return nil
	}
	if a.g.policy != "staged" && a.g.policy != "activated" && a.g.policy != "legacy-unverified" {
		return ErrIngressChanged
	}
	if !ordinary {
		if a.g.outstanding >= IngressStagedMaximum {
			return ErrIngressStagedCapacity
		}
		a.state = "held"
		a.reason = "source-not-activated"
	}
	if a.g.canary == "" {
		return nil
	}
	c, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, a.g.canary))
	if e != nil {
		return e
	}
	if !ordinary {
		a.child = &c
	}
	// All new staged metadata during this arm consumes its lifetime total, even
	// for another address. Re-arm does not release the source aggregate counter.
	if c.staged >= IngressStagedMaximum {
		if ordinary {
			return nil
		}
		return ErrIngressStagedCapacity
	}
	if e = refreshIngressGateClock(ctx, tx, &a.g); e != nil {
		return e
	}
	if !c.live(a.g) || c.chosen != "" {
		return nil
	}
	expected := IngressBinding{SourceID: c.source, Generation: c.generation, Address: c.address, ClaimVersion: c.claim, MailboxID: c.mailbox, OwnerAnchor: c.owner, FirstSequence: 1}
	if o.binding().Key() != expected.Key() || o.ReceivedAt.Before(c.created) || o.ReceivedAt.After(c.expires) {
		return nil
	}
	if c.mode == InboundAutomaticPublic {
		var started *time.Time
		e = tx.QueryRowContext(ctx, `SELECT started_at FROM mail.setup_verification_public_ingress WHERE canary_id=$1 AND state IN ('started','accepted','unknown')`, c.id).Scan(&started)
		if errors.Is(e, sql.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		if started == nil || o.ReceivedAt.Before(*started) {
			return nil
		}
	}
	if c.candidates >= IngressCanaryMaximumCandidates || c.candidateBytes+o.Bytes > IngressCanaryMaximumBytes || a.g.rawBytes+o.Bytes > IngressCanaryMaximumBytes || a.g.outstanding >= IngressStagedMaximum {
		if ordinary {
			return nil
		}
		return ErrIngressStagedCapacity
	}
	a.child = &c
	a.state = "candidate"
	a.reason = "canary-candidate"
	a.chargeRaw = true
	return nil
}
func commitIngressAdmission(ctx context.Context, tx *sql.Tx, o IngressObservation, a ingressStageAdmission) error {
	if a.existing || a.state == "" {
		return nil
	}
	if a.state == "candidate" {
		if e := refreshIngressGateClock(ctx, tx, &a.g); e != nil {
			return e
		}
		if a.child == nil || !a.child.live(a.g) {
			if ingressGateOrdinary(a.g) {
				return nil
			}
			a.state, a.reason, a.chargeRaw = "held", "source-not-activated", false
		}
	}
	child := ""
	if a.child != nil {
		child = a.child.id
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO mail.ingress_admission(task_id,source_id,generation,gate_version,canary_id,state,reason,raw_charged) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6,$7,$8)`, o.Key(), o.SourceID, o.Generation, a.g.version, child, a.state, a.reason, a.chargeRaw)
	if e != nil {
		return e
	}
	bytes := int64(0)
	count := 0
	if a.chargeRaw {
		bytes = o.Bytes
		count = 1
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_staged_budget SET outstanding=outstanding+1,raw_bytes=raw_bytes+$2 WHERE source_id=$1`, o.SourceID, bytes)
	if e != nil {
		return e
	}
	if child != "" {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET staged_count=staged_count+1,candidate_count=candidate_count+$2,candidate_bytes=candidate_bytes+$3 WHERE id=$1`, child, count, bytes)
	}
	return e
}

func (s Store) IngressTaskAdmission(ctx context.Context, t IngressTask) (IngressAdmission, error) {
	var out IngressAdmission
	if !ingressDigest.MatchString(t.ID) || !verificationUUID(t.Lease) {
		return out, ErrIngressChanged
	}
	if e := s.resumeActivatedIngressHeld(ctx, t); e != nil {
		return out, e
	}
	var state, child, digest string
	var raw bool
	var expires, revoked, closed, nativeAt *time.Time
	var pg *time.Time
	var live, now time.Time
	e := s.DB.QueryRowContext(ctx, `SELECT a.state,COALESCE(a.canary_id::text,''),COALESCE(a.raw_sha256,''),a.raw_charged,c.expires_at,c.revoked_at,c.closed_at,c.native_started_at,c.postgres_started_at,pg_postmaster_start_time(),clock_timestamp() FROM mail.ingress_message m LEFT JOIN mail.ingress_admission a ON a.task_id=m.id LEFT JOIN mail.setup_verification_inbound c ON c.id=a.canary_id WHERE m.id=$1 AND m.lease_token=$2 AND m.lease_until>clock_timestamp()`, t.ID, t.Lease).Scan(&state, &child, &digest, &raw, &expires, &revoked, &closed, &nativeAt, &pg, &live, &now)
	// A missing LEFT row is scanned explicitly below rather than trusting a NULL
	// conversion error as a legacy grant.
	if e != nil {
		var ordinary bool
		x := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_message m WHERE m.id=$1 AND m.lease_token=$2 AND m.lease_until>clock_timestamp() AND NOT EXISTS(SELECT 1 FROM mail.ingress_admission a WHERE a.task_id=m.id))`, t.ID, t.Lease).Scan(&ordinary)
		if x == nil && ordinary {
			return IngressAdmission{State: "ordinary", Download: true, Native: true}, nil
		}
		if x != nil {
			return out, x
		}
		return out, ingressError(e)
	}
	out.State = state
	out.CanaryID = child
	out.RawSHA256 = digest
	livePermit := expires != nil && now.Before(*expires) && revoked == nil && closed == nil && pg != nil && pg.Equal(live)
	switch state {
	case "released":
		out.Download = true
		out.Native = true
	case "candidate":
		out.Download = livePermit
		out.DiscardRaw = !livePermit && raw
	case "held":
		out.DiscardRaw = raw
	case "chosen":
		// After an actual persisted native intent, read/status/old-ID reconciliation
		// remains historical work. The first new POST still needs Begin below.
		out.Native = livePermit || nativeAt != nil
		out.Download = out.Native
		if livePermit {
			out.NativeUntil = *expires
		}
		if !out.Native && nativeAt == nil {
			out.DiscardRaw = raw
		}
	default:
		return IngressAdmission{}, ErrIngressChanged
	}
	return out, nil
}

// Only the trusted Consumer supplies bytes from its full-byte verified private
// Source.Download result. The Store computes the digest and exact body match;
// there is no endpoint accepting a boolean, a hash or a caller-provided proof.
func (s Store) ChooseIngressCanary(ctx context.Context, t IngressTask, body io.Reader) (IngressAdmission, error) {
	var zero IngressAdmission
	if body == nil || !t.Observation.valid() || t.Phase != "download" || !verificationUUID(t.Lease) {
		return zero, ErrIngressChanged
	}
	raw, e := io.ReadAll(io.LimitReader(body, t.Observation.Bytes+1))
	if e != nil || int64(len(raw)) != t.Observation.Bytes {
		return zero, ErrIngressChanged
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if t.Observation.ExpectedSHA256 != "" && t.Observation.ExpectedSHA256 != digest {
		return zero, ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return zero, e
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return zero, e
	}
	// Binding rank precedes child and task. Sequence/current claim was already
	// fixed by Stage, and is checked again without retargeting on a new owner.
	var bid string
	if e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_binding WHERE id=$1 FOR SHARE`, t.Observation.binding().Key()).Scan(&bid); e != nil {
		return zero, e
	}
	var childID string
	e = tx.QueryRowContext(ctx, `SELECT COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&childID)
	if errors.Is(e, sql.ErrNoRows) {
		return IngressAdmission{State: "ordinary", Download: true, Native: true}, tx.Commit()
	}
	if e != nil {
		return zero, e
	}
	if childID == "" {
		return zero, ErrIngressHeld
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, childID))
	if e != nil {
		return zero, e
	}
	actual, e := scanIngress(tx.QueryRowContext(ctx, ingressSelect+` WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() FOR UPDATE`, t.ID, t.Lease))
	if e != nil {
		return zero, ingressError(e)
	}
	if actual.Phase != "download" || actual.Observation.Key() != t.Observation.Key() {
		return zero, ErrIngressChanged
	}
	var state string
	e = tx.QueryRowContext(ctx, `SELECT state FROM mail.ingress_admission WHERE task_id=$1 FOR UPDATE`, t.ID).Scan(&state)
	if e != nil {
		return zero, e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return zero, e
	}
	if e = ingressTaskLeaseCurrent(ctx, tx, t); e != nil {
		return zero, e
	}
	if state == "released" {
		return IngressAdmission{State: state, Download: true, Native: true}, tx.Commit()
	}
	if state != "candidate" && state != "chosen" && state != "held" {
		return zero, ErrIngressHeld
	}
	match := state != "held" && child.live(g) && child.binding == t.Observation.binding().Key() && t.Observation.ReceivedAt.Compare(child.created) >= 0 && t.Observation.ReceivedAt.Compare(child.expires) <= 0 && inboundChallengeMatch(raw, child.id, child.nonce) && (child.chosen == "" || child.chosen == t.ID)
	next, reason := "held", "canary-challenge-not-matched"
	if match {
		next, reason = "chosen", "canary-challenge-matched"
	}
	if !match && ingressGateOrdinary(g) {
		next, reason = "released", "original-receiving-permission"
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_admission SET state=$2,reason=$3,raw_sha256=$4,released_at=CASE WHEN $2='released' THEN clock_timestamp() ELSE NULL END,charged=CASE WHEN $2='released' THEN false ELSE charged END WHERE task_id=$1`, t.ID, next, reason, digest)
	if e != nil {
		return zero, e
	}
	if next == "released" {
		r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_source_staged_budget SET outstanding=outstanding-1 WHERE source_id=$1 AND outstanding>0`, g.source)
		if e != nil {
			return zero, e
		}
		n, e := r.RowsAffected()
		if e != nil || n != 1 {
			return zero, ErrIngressChanged
		}
	}
	if match {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET chosen_task_id=$2,state='chosen',reason='canary-challenge-matched' WHERE id=$1 AND (chosen_task_id IS NULL OR chosen_task_id=$2)`, child.id, t.ID)
		if e != nil {
			return zero, e
		}
	}
	if match {
		if e = ingressCanaryPermissionCurrent(ctx, tx, t, child.id); e != nil {
			return zero, e
		}
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return IngressAdmission{State: next, CanaryID: child.id, RawSHA256: digest, Download: match || next == "released", Native: match || next == "released", DiscardRaw: next == "held", NativeUntil: child.expires}, nil
}

// Before the first new native POST, persist its exact once intent. Expired or
// restored authority can perform status-only reconciliation, never start a new
// import. The normal DMS deterministic intake ID still owns retry semantics.
func (s Store) BeginIngressCanaryNative(ctx context.Context, t IngressTask) (time.Time, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return time.Time{}, e
	}
	defer tx.Rollback()
	var admission string
	var childID string
	e = tx.QueryRowContext(ctx, `SELECT state,COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&admission, &childID)
	if errors.Is(e, sql.ErrNoRows) || e == nil && admission == "released" {
		return time.Time{}, tx.Commit()
	}
	if e != nil {
		return time.Time{}, e
	}
	if admission != "chosen" || childID == "" {
		return time.Time{}, ErrIngressHeld
	}
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return time.Time{}, e
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return time.Time{}, e
	}
	var id string
	if e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_binding WHERE id=$1 FOR SHARE`, t.Observation.binding().Key()).Scan(&id); e != nil {
		return time.Time{}, e
	}
	c, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, childID))
	if e != nil {
		return time.Time{}, e
	}
	if c.chosen != t.ID || c.binding != t.Observation.binding().Key() {
		return time.Time{}, ErrIngressHeld
	}
	actual, e := scanIngress(tx.QueryRowContext(ctx, ingressSelect+` WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() FOR UPDATE`, t.ID, t.Lease))
	if e != nil {
		return time.Time{}, e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return time.Time{}, e
	}
	if !c.live(g) {
		return time.Time{}, ErrIngressHeld
	}
	if e = ingressTaskLeaseCurrent(ctx, tx, t); e != nil {
		return time.Time{}, e
	}
	if actual.SHA256 != t.SHA256 || actual.Phase != "native" && actual.Phase != "ack" {
		return time.Time{}, ErrIngressChanged
	}
	if c.nativeStarted == nil {
		r, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET native_started_at=clock_timestamp() WHERE id=$1 AND native_started_at IS NULL AND expires_at>clock_timestamp() AND revoked_at IS NULL AND closed_at IS NULL AND postgres_started_at=pg_postmaster_start_time() AND EXISTS(SELECT 1 FROM mail.ingress_message WHERE id=$2 AND lease_token=$3 AND lease_until>clock_timestamp())`, c.id, t.ID, t.Lease)
		if e != nil {
			return time.Time{}, e
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return time.Time{}, ErrIngressHeld
		}
	}
	if e = ingressCanaryPermissionCurrent(ctx, tx, t, c.id); e != nil {
		return time.Time{}, e
	}
	if e = tx.Commit(); e != nil {
		return time.Time{}, e
	}
	return c.expires, nil
}

// Called only after the Consumer verified/removes its exact private file and
// fsyncs that directory, or proved that exact file absent. The source object and
// metadata charge remain; only the bounded local raw allocation is released.
func (s Store) ReleaseIngressHeldRaw(ctx context.Context, t IngressTask) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return e
	}
	var childID string
	e = tx.QueryRowContext(ctx, `SELECT COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&childID)
	if e != nil {
		return e
	}
	if childID != "" {
		c, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, childID))
		if e != nil {
			return e
		}
		if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
			return e
		}
		if c.chosen == t.ID && (c.live(g) || c.nativeStarted != nil) {
			return ErrIngressChanged
		}
	}
	var id string
	if e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_message WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() AND phase IN ('download','native') FOR UPDATE`, t.ID, t.Lease).Scan(&id); e != nil {
		return e
	}
	var state string
	var charged bool
	e = tx.QueryRowContext(ctx, `SELECT state,raw_charged FROM mail.ingress_admission WHERE task_id=$1 FOR UPDATE`, t.ID).Scan(&state, &charged)
	if e != nil {
		return e
	}
	if e = ingressTaskLeaseCurrent(ctx, tx, t); e != nil {
		return e
	}
	if state != "held" && state != "candidate" && state != "chosen" {
		return ErrIngressChanged
	}
	if charged {
		r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_source_staged_budget SET raw_bytes=raw_bytes-$2 WHERE source_id=$1 AND raw_bytes>=$2`, g.source, t.Observation.Bytes)
		if e != nil {
			return e
		}
		n, e := r.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrIngressChanged
		}
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_admission SET state='held',reason='source-copy-retained',raw_charged=false WHERE task_id=$1`, t.ID)
	if e != nil {
		return e
	}
	// Removing only a never-issued canary raw may leave the old phase at native.
	// Return it to download while preserving its immutable task/hash/lease; an
	// issued native intent was rejected above and can never enter this rewind.
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_message SET phase='download',native_state='',updated_at=clock_timestamp() WHERE id=$1 AND phase='native'`, t.ID); e != nil {
		return e
	}
	return tx.Commit()
}

// Held copies are released only by an actual, current activation and retain the
// original accepted tuple. No current address owner is substituted. The source
// lock serializes activation and this release; no run/session lock is acquired.
func (s Store) resumeActivatedIngressHeld(ctx context.Context, t IngressTask) error {
	if t.Phase != "download" {
		return nil
	}
	var eligible bool
	if e := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_admission a JOIN mail.ingress_source_activation g USING(source_id,generation) WHERE a.task_id=$1 AND a.state='held' AND g.policy='activated' AND g.activated_postgres_at=pg_postmaster_start_time() AND g.publication_state='observed' AND g.publication_expires_at>clock_timestamp())`, t.ID).Scan(&eligible); e != nil {
		return e
	}
	if !eligible {
		return nil
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return e
	}
	if !ingressGateMayPublish(g) || g.policy != "activated" {
		return ErrIngressHeld
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return e
	}
	var first int64
	var last *int64
	var owner string
	if e = tx.QueryRowContext(ctx, `SELECT first_sequence,closed_sequence,owner_anchor FROM mail.ingress_binding WHERE id=$1 AND mailbox_id=$2 FOR SHARE`, t.Observation.binding().Key(), t.Observation.MailboxID).Scan(&first, &last, &owner); e != nil {
		return e
	}
	if owner != t.Observation.OwnerAnchor || t.Observation.Sequence < first || last != nil && t.Observation.Sequence > *last {
		return ErrIngressChanged
	}
	var childID string
	if e = tx.QueryRowContext(ctx, `SELECT COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&childID); e != nil {
		return e
	}
	if childID != "" {
		var nativeAt *time.Time
		var chosen string
		if e = tx.QueryRowContext(ctx, `SELECT native_started_at,COALESCE(chosen_task_id,'') FROM mail.setup_verification_inbound WHERE id=$1 FOR SHARE`, childID).Scan(&nativeAt, &chosen); e != nil {
			return e
		}
		if chosen == t.ID && nativeAt != nil {
			return ErrIngressChanged
		}
	}
	actual, e := scanIngress(tx.QueryRowContext(ctx, ingressSelect+` WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() FOR UPDATE`, t.ID, t.Lease))
	if e != nil {
		return ingressError(e)
	}
	if actual.Observation.Key() != t.Observation.Key() || actual.Phase != t.Phase || actual.Phase != "download" {
		return ErrIngressChanged
	}
	var state string
	var charged bool
	if e = tx.QueryRowContext(ctx, `SELECT state,charged FROM mail.ingress_admission WHERE task_id=$1 FOR UPDATE`, t.ID).Scan(&state, &charged); e != nil {
		return e
	}
	if state == "released" {
		return tx.Commit()
	}
	if state != "held" {
		return ErrIngressChanged
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return e
	}
	if !ingressGateMayPublish(g) || g.policy != "activated" {
		return ErrIngressHeld
	}
	if e = ingressTaskLeaseCurrent(ctx, tx, t); e != nil {
		return e
	}
	if charged {
		r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_source_staged_budget SET outstanding=outstanding-1 WHERE source_id=$1 AND outstanding>0`, g.source)
		if e != nil {
			return e
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return ErrIngressChanged
		}
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_admission SET state='released',reason='source-activated-original-target',charged=false,released_at=clock_timestamp() WHERE task_id=$1`, t.ID); e != nil {
		return e
	}
	if e = ingressPermissionCurrent(ctx, tx, IngressRoutePermission{SourceID: g.source, Generation: g.generation, GateVersion: g.version, ProbeVersion: g.probeVersion, Purpose: "normal"}); e != nil {
		return e
	}
	return tx.Commit()
}
