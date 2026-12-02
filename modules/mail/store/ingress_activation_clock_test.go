// TEST_CASES: MAILMOD-T-119
// These tests call actual Store methods through database/sql with a deliberately
// bounded controlled driver. They demonstrate a later lock wait crossing an
// original deadline; they do not execute PostgreSQL or claim PostgreSQL locking.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

const clockSession = "a0000000-0000-4000-8000-000000000001"
const clockGroup = "b0000000-0000-4000-8000-000000000001"
const clockProjection = "c0000000-0000-4000-8000-000000000001"

type activationClockDB struct {
	claim                                                         SetupVerificationInboundClaim
	authority                                                     SetupVerificationAuthority
	task                                                          IngressTask
	child                                                         inboundCanary
	gateAt, postgres, actualPostgres, publicationUntil, checked   time.Time
	policy, blockKind                                             string
	blockUntil                                                    time.Time
	entered, release                                              chan struct{}
	blocked                                                       bool
	authorized, nativeWrites, operationWrites, commits, rollbacks int
}
type activationClockConnector struct{ state *activationClockDB }

func (c activationClockConnector) Connect(context.Context) (driver.Conn, error) {
	return &activationClockConn{c.state}, nil
}
func (c activationClockConnector) Driver() driver.Driver { return activationClockDriver{} }

type activationClockDriver struct{}

func (activationClockDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector only")
}

type activationClockConn struct{ d *activationClockDB }

func (*activationClockConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*activationClockConn) Close() error                { return nil }
func (c *activationClockConn) Begin() (driver.Tx, error) { return &activationClockTx{c.d}, nil }
func (c *activationClockConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

type activationClockTx struct{ d *activationClockDB }

func (x *activationClockTx) Commit() error   { x.d.commits++; return nil }
func (x *activationClockTx) Rollback() error { x.d.rollbacks++; return nil }

type activationClockRows struct {
	values []driver.Value
	done   bool
}

func (r *activationClockRows) Columns() []string {
	out := make([]string, len(r.values))
	for i := range out {
		out[i] = fmt.Sprintf("c%d", i)
	}
	return out
}
func (*activationClockRows) Close() error { return nil }
func (r *activationClockRows) Next(out []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(out, r.values)
	r.done = true
	return nil
}
func clockRows(v ...driver.Value) (driver.Rows, error) { return &activationClockRows{values: v}, nil }
func clockNullable(v *time.Time) driver.Value {
	if v == nil {
		return nil
	}
	return *v
}
func (d *activationClockDB) wait(ctx context.Context, kind string) error {
	if d.blockKind != kind || d.blocked {
		return nil
	}
	d.blocked = true
	close(d.entered)
	select {
	case <-d.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (d *activationClockDB) childValues() []driver.Value {
	c := d.child
	return []driver.Value{c.id, c.run, c.source, c.generation, c.owner, c.mailbox, c.address, c.claim, c.projection, c.epoch, c.binding, c.mode, c.sender, c.nonce, c.raw, c.digest, c.state, c.reason, c.chosen, c.created, c.expires, c.postgres, clockNullable(c.nativeStarted), clockNullable(c.sourceProof), clockNullable(c.publicProof), clockNullable(c.revoked), clockNullable(c.closed), int64(c.staged), int64(c.candidates), c.candidateBytes, c.sourceIntroduced, c.publicIntroduced}
}
func (d *activationClockDB) taskValues(phase string) []driver.Value {
	raw, _ := json.Marshal(d.task.Observation)
	return []driver.Value{d.task.ID, d.task.Lease, d.task.SHA256, phase, d.task.NativeState, "", raw, int64(d.task.Attempts), d.task.Observation.ExpectedSHA256}
}
func (c *activationClockConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	d := c.d
	switch {
	case strings.HasPrefix(q, "SELECT s.id"):
		return clockRows(clockSession)
	case strings.HasPrefix(q, "SELECT generation::text,revision"):
		return clockRows(d.claim.Generation, int64(1), strings.Repeat("d", 64))
	case strings.HasPrefix(q, "SELECT source_id::text,generation::text,policy"):
		d.gateAt = time.Now().UTC()
		child, step := d.claim.CanaryID, d.claim.StepID
		var activated, expires driver.Value
		probe := int64(0)
		publication := "unbound"
		if d.policy == "activated" {
			child, step = "", ""
			activated = d.postgres
			expires = d.publicationUntil
			probe = 3
			publication = "observed"
		}
		return clockRows(d.claim.SourceID, d.claim.Generation, d.policy, d.claim.GateVersion, child, step, "source-staged", activated, []byte("{}"), probe, publication, expires, d.gateAt, d.postgres)
	case strings.HasPrefix(q, "SELECT outstanding,raw_bytes"):
		return clockRows(int64(1), int64(0))
	case strings.HasPrefix(q, "SELECT id::text FROM mail.mailbox WHERE"):
		if e := d.wait(ctx, "target"); e != nil {
			return nil, e
		}
		return clockRows(d.claim.Target.MailboxID)
	case strings.HasPrefix(q, "SELECT mailbox_id::text FROM mail.mailbox_projection"):
		return clockRows(d.claim.Target.MailboxID)
	case strings.HasPrefix(q, "SELECT clock_timestamp(),pg_postmaster_start_time()"):
		return clockRows(time.Now().UTC(), d.actualPostgres)
	case strings.HasPrefix(q, inboundCanarySelect):
		return clockRows(d.childValues()...)
	case strings.HasPrefix(q, "SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step"):
		valid := true
		if strings.Contains(q, "lease_until>clock_timestamp()") {
			valid = time.Now().Before(d.claim.Host.LeaseUntil)
		}
		return clockRows(valid)
	case strings.HasPrefix(q, "SELECT EXISTS(SELECT 1 FROM mail.ingress_source_activation g"):
		return clockRows(d.policy == "activated" && d.actualPostgres.Equal(d.postgres) && time.Now().Before(d.publicationUntil))
	case strings.HasPrefix(q, "SELECT EXISTS(SELECT 1 FROM mail.ingress_message WHERE"):
		return clockRows(time.Now().Before(d.claim.Host.LeaseUntil))
	case strings.HasPrefix(q, "SELECT EXISTS(SELECT 1 FROM mail.ingress_admission a JOIN mail.setup_verification_inbound"):
		return clockRows(time.Now().Before(d.child.expires) && d.child.revoked == nil && d.child.closed == nil && d.actualPostgres.Equal(d.child.postgres) && time.Now().Before(d.claim.Host.LeaseUntil))
	case strings.HasPrefix(q, "SELECT state,COALESCE(canary_id::text,'') FROM mail.ingress_admission"):
		return clockRows("chosen", d.child.id)
	case strings.HasPrefix(q, "SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding"):
		// This publication fixture has no currently published routes.
		return &activationClockRows{done: true}, nil
	case strings.HasPrefix(q, "SELECT id FROM mail.ingress_binding"):
		return clockRows(d.child.binding)
	case strings.HasPrefix(q, ingressSelect):
		if e := d.wait(ctx, "task"); e != nil {
			return nil, e
		}
		return clockRows(d.taskValues(d.task.Phase)...)
	case strings.HasPrefix(q, "SELECT EXISTS(SELECT 1 FROM mail.setup_verification_inbound_proof"):
		return clockRows(true)
	case strings.HasPrefix(q, "UPDATE mail.ingress_message SET phase="):
		if e := d.wait(ctx, "task"); e != nil {
			return nil, e
		}
		return clockRows(d.taskValues(args[3].Value.(string))...)
	default:
		return nil, fmt.Errorf("controlled query not modeled: %.120s", q)
	}
}
func (c *activationClockConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	d := c.d
	switch {
	case strings.HasPrefix(q, "SELECT pg_advisory_xact_lock"):
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(q, "UPDATE mail.ingress_activation_step SET authorized_at="):
		if strings.Contains(q, "interval '5 seconds'") && time.Since(d.checked) > 5*time.Second {
			return driver.RowsAffected(0), nil
		}
		d.authorized++
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(q, "UPDATE mail.ingress_route_operation SET state='issued'"):
		if e := d.wait(ctx, "operation"); e != nil {
			return nil, e
		}
		d.operationWrites++
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(q, "UPDATE mail.setup_verification_inbound SET native_started_at="):
		if strings.Contains(q, "expires_at>clock_timestamp()") && !time.Now().Before(d.child.expires) {
			return driver.RowsAffected(0), nil
		}
		d.nativeWrites++
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(q, "UPDATE mail.ingress_observation"):
		return driver.RowsAffected(0), nil
	default:
		return nil, fmt.Errorf("controlled exec not modeled: %.120s", q)
	}
}
func newActivationClockStore(t *testing.T) (Store, *activationClockDB) {
	t.Helper()
	now := time.Now().UTC()
	claim := activationPrivateClaim(now.Add(-time.Minute))
	claim.Action = "close-source-route"
	claim.Host.Action = "cleanup"
	claim.Host.LeaseUntil = now.Add(time.Minute)
	claim.Target.SourceID = claim.SourceID
	claim.Target.ProjectionRevision = clockProjection
	nonce, raw, digest, e := inboundMaterial(claim.CanaryID, claim.Target.Address, claim.Target.Address, now.Add(-time.Minute))
	if e != nil {
		t.Fatal(e)
	}
	pg := now.Add(-time.Hour)
	binding := IngressBinding{SourceID: claim.SourceID, Generation: claim.Generation, Address: claim.Target.Address, ClaimVersion: claim.Target.ClaimVersion, MailboxID: claim.Target.MailboxID, OwnerAnchor: claim.Owner, FirstSequence: 1}
	child := inboundCanary{id: claim.CanaryID, run: claim.Host.RunID, source: claim.SourceID, generation: claim.Generation, owner: claim.Owner, mailbox: claim.Target.MailboxID, address: claim.Target.Address, claim: claim.Target.ClaimVersion, projection: clockProjection, binding: binding.Key(), mode: claim.Mode, sender: claim.Target.Address, nonce: nonce, raw: raw, digest: digest, state: "chosen", reason: "canary-challenge-matched", epoch: 1, created: now.Add(-time.Minute), expires: now.Add(time.Minute), postgres: pg}
	obs := IngressObservation{SourceID: claim.SourceID, Generation: claim.Generation, MailboxID: claim.Target.MailboxID, OwnerAnchor: claim.Owner, AcceptedAddress: claim.Target.Address, ClaimVersion: claim.Target.ClaimVersion, MessageID: "clock-canary-message", Sequence: 1, Bytes: int64(len(raw)), ETag: "clock-fixture", ReceivedAt: now.Add(-time.Second)}
	task := IngressTask{ID: obs.Key(), Lease: claim.Host.Lease, SHA256: digest, Phase: "native", Observation: obs, Attempts: 1}
	child.chosen = task.ID
	d := &activationClockDB{claim: claim, child: child, task: task, authority: SetupVerificationAuthority{Session: "ses_" + strings.Repeat("a", 64), Owner: claim.Owner, Group: clockGroup}, postgres: pg, actualPostgres: pg, publicationUntil: now.Add(time.Minute), checked: now.Add(-time.Second), policy: "staged", entered: make(chan struct{}), release: make(chan struct{})}
	db := sql.OpenDB(activationClockConnector{d})
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return Store{DB: db}, d
}
func activationClockCall(t *testing.T, d *activationClockDB, fn func(context.Context) error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if d.blockKind == "" {
		return fn(ctx)
	}
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	select {
	case <-d.entered:
	case e := <-done:
		t.Fatalf("did not reach modeled lock wait: %v", e)
	case <-ctx.Done():
		t.Fatal("did not enter bounded wait")
	}
	delay := time.Until(d.blockUntil)
	if delay < 0 {
		delay = 0
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		close(d.release)
	case <-ctx.Done():
		t.Fatal("fixture wait exceeded unchanged 3s ledger budget")
	}
	e := <-done
	if !d.blocked {
		t.Fatal("no actual driver wait observed")
	}
	return e
}
func TestIngressActivationPostLockCleanupClock(t *testing.T) {
	t.Run("fresh-current-proof-allows-independent-expired-child-shrink", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.child.expires = time.Now().Add(-time.Minute)
		e := activationClockCall(t, d, func(ctx context.Context) error {
			return s.AuthorizeIngressCanaryCleanup(ctx, d.authority, d.claim, d.checked)
		})
		if e != nil || d.authorized != 1 || d.commits != 1 {
			t.Fatalf("fresh cleanup failed: %v writes=%d commits=%d", e, d.authorized, d.commits)
		}
	})
	t.Run("target-wait-crosses-original-five-second-proof", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.checked = time.Now().Add(-4 * time.Second)
		d.blockKind = "target"
		d.blockUntil = d.checked.Add(5*time.Second + 100*time.Millisecond)
		e := activationClockCall(t, d, func(ctx context.Context) error {
			return s.AuthorizeIngressCanaryCleanup(ctx, d.authority, d.claim, d.checked)
		})
		if e == nil || d.authorized != 0 || d.commits != 0 {
			t.Fatalf("stale proof authorized after target wait: err=%v writes=%d commits=%d", e, d.authorized, d.commits)
		}
		if !d.gateAt.Before(d.checked.Add(5 * time.Second)) {
			t.Fatal("counterexample failed to capture previously-fresh gate clock")
		}
	})
	t.Run("original-cleanup-lease-not-renewed-after-wait", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.claim.Host.LeaseUntil = time.Now().Add(200 * time.Millisecond)
		d.blockKind = "target"
		d.blockUntil = d.claim.Host.LeaseUntil.Add(50 * time.Millisecond)
		e := activationClockCall(t, d, func(ctx context.Context) error {
			return s.AuthorizeIngressCanaryCleanup(ctx, d.authority, d.claim, d.checked)
		})
		if e == nil || d.authorized != 0 || d.commits != 0 {
			t.Fatalf("expired original lease authorized: %v", e)
		}
	})
	t.Run("database-epoch-mismatch-not-substituted", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.actualPostgres = d.postgres.Add(time.Second)
		e := activationClockCall(t, d, func(ctx context.Context) error {
			return s.AuthorizeIngressCanaryCleanup(ctx, d.authority, d.claim, d.checked)
		})
		if e == nil || d.authorized != 0 || d.commits != 0 {
			t.Fatalf("old epoch authorized: %v", e)
		}
	})
}
func TestIngressActivationPostLockPublicationIssue(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		name := "current-publication-issue"
		if blocked {
			name = "operation-wait-expires-publication"
		}
		t.Run(name, func(t *testing.T) {
			s, d := newActivationClockStore(t)
			d.policy = "activated"
			if blocked {
				d.publicationUntil = time.Now().Add(200 * time.Millisecond)
				d.blockKind = "operation"
				d.blockUntil = d.publicationUntil.Add(50 * time.Millisecond)
			}
			fp, _, e := IngressRoutesFingerprint([]IngressRoute{})
			if e != nil {
				t.Fatal(e)
			}
			op := IngressRouteOperation{ID: d.claim.StepID, SourceID: d.claim.SourceID, Generation: d.claim.Generation, ExpectedRevision: 1, Fingerprint: fp, Routes: []IngressRoute{}, GateVersion: d.claim.GateVersion, ProbeVersion: 3}
			e = activationClockCall(t, d, func(ctx context.Context) error { return s.IssueSourceRoutes(ctx, op) })
			if blocked {
				if e == nil || d.commits != 0 || d.operationWrites != 1 {
					t.Fatalf("expired publication issue committed: %v commits=%d updates=%d", e, d.commits, d.operationWrites)
				}
			} else if e != nil || d.commits != 1 {
				t.Fatalf("current publication rejected: %v", e)
			}
		})
	}
}
func TestIngressActivationPostLockNativeIntent(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		name := "live-child-original-once-intent"
		if blocked {
			name = "task-wait-expires-child-before-new-post"
		}
		t.Run(name, func(t *testing.T) {
			s, d := newActivationClockStore(t)
			if blocked {
				d.child.expires = time.Now().Add(200 * time.Millisecond)
				d.blockKind = "task"
				d.blockUntil = d.child.expires.Add(50 * time.Millisecond)
			}
			e := activationClockCall(t, d, func(ctx context.Context) error { _, e := s.BeginIngressCanaryNative(ctx, d.task); return e })
			if blocked {
				if e == nil || d.nativeWrites != 0 || d.commits != 0 {
					t.Fatalf("expired child issued native intent: %v writes=%d commits=%d", e, d.nativeWrites, d.commits)
				}
			} else if e != nil || d.nativeWrites != 1 || d.commits != 1 {
				t.Fatalf("live once intent failed: %v writes=%d commits=%d", e, d.nativeWrites, d.commits)
			}
		})
	}
}
func TestIngressActivationPostLockHistoricalACK(t *testing.T) {
	t.Run("expired-child-keeps-actual-previous-native-proof", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.child.expires = time.Now().Add(-time.Minute)
		at := time.Now().Add(-2 * time.Minute)
		d.child.nativeStarted = &at
		d.task.NativeState = "stored"
		e := activationClockCall(t, d, func(ctx context.Context) error {
			_, e := s.AdvanceIngress(ctx, d.task, "ack", d.task.SHA256, "stored")
			return e
		})
		if e != nil || d.commits != 1 || d.nativeWrites != 0 {
			t.Fatalf("historical proof/ACK rejected or new intent: %v commits=%d native=%d", e, d.commits, d.nativeWrites)
		}
	})

	t.Run("expired-task-lease-cannot-advance-historical-ack", func(t *testing.T) {
		s, d := newActivationClockStore(t)
		d.child.expires = time.Now().Add(-time.Minute)
		at := time.Now().Add(-2 * time.Minute)
		d.child.nativeStarted = &at
		d.task.NativeState = "stored"
		d.claim.Host.LeaseUntil = time.Now().Add(200 * time.Millisecond)
		d.blockKind = "task"
		d.blockUntil = d.claim.Host.LeaseUntil.Add(50 * time.Millisecond)
		e := activationClockCall(t, d, func(ctx context.Context) error {
			_, e := s.AdvanceIngress(ctx, d.task, "ack", d.task.SHA256, "stored")
			return e
		})
		if e == nil || d.commits != 0 || d.nativeWrites != 0 {
			t.Fatalf("expired task lease advanced old native fact: %v commits=%d native=%d", e, d.commits, d.nativeWrites)
		}
	})
}
