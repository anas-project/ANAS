package store

// TEST_CASES: MAILMOD-T-113
// This controlled database/sql model executes the real verificationTarget and
// verificationStale functions. It evaluates only the two supported projection
// SELECT forms; it is not PostgreSQL or a substitute for the original fourth PG
// history test, whose body and assertions remain unchanged.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/identity"
)

const liveEpochMailboxLock = `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR SHARE`
const liveEpochProjectionLock = `SELECT mailbox_id::text FROM mail.mailbox_projection WHERE mailbox_id=$1 FOR SHARE`

var errLiveEpochRead = errors.New("controlled projection read unavailable")

type liveEpochSQLModel struct {
	resource                                            identity.MailboxResource
	fingerprint                                         string
	snapshot                                            []byte
	mailboxEpoch, projectionEpoch                       int64
	mailboxExists, projectionExists, applied, readError bool
	queries                                             []string
	begins, commits, rollbacks                          int
}

type liveEpochConnector struct{ model *liveEpochSQLModel }

func (c liveEpochConnector) Connect(context.Context) (driver.Conn, error) {
	return &liveEpochConn{model: c.model}, nil
}
func (c liveEpochConnector) Driver() driver.Driver { return liveEpochDriver{} }

type liveEpochDriver struct{}

func (liveEpochDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector required")
}

type liveEpochConn struct{ model *liveEpochSQLModel }

func (*liveEpochConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared query outside model")
}
func (*liveEpochConn) Close() error { return nil }
func (c *liveEpochConn) Begin() (driver.Tx, error) {
	c.model.begins++
	return &liveEpochTx{c.model}, nil
}
func (c *liveEpochConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.Begin()
}

type liveEpochTx struct{ model *liveEpochSQLModel }

func (x *liveEpochTx) Commit() error   { x.model.commits++; return nil }
func (x *liveEpochTx) Rollback() error { x.model.rollbacks++; return nil }

type liveEpochRows struct {
	columns []string
	values  [][]driver.Value
}

func (r *liveEpochRows) Columns() []string { return r.columns }
func (*liveEpochRows) Close() error        { return nil }
func (r *liveEpochRows) Next(dst []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	copy(dst, r.values[0])
	r.values = r.values[1:]
	return nil
}
func liveEpochOne(present bool, value string) driver.Rows {
	r := &liveEpochRows{columns: []string{"id"}}
	if present {
		r.values = [][]driver.Value{{value}}
	}
	return r
}
func (c *liveEpochConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m := c.model
	if len(args) != 1 || args[0].Ordinal != 1 || args[0].Value != m.resource.ID {
		return nil, errors.New("unexpected target parameters")
	}
	m.queries = append(m.queries, q)
	switch q {
	case liveEpochMailboxLock:
		return liveEpochOne(m.mailboxExists, m.resource.ID), nil
	case liveEpochProjectionLock:
		return liveEpochOne(m.projectionExists, m.resource.ID), nil
	}
	filterLiveEpoch := false
	switch q {
	case projectionSelect + ` WHERE p.mailbox_id=$1`:
		// The old join has no predicate connecting the two epoch columns.
	case projectionSelect + ` WHERE p.mailbox_id=$1 AND p.authorization_epoch=m.authorization_epoch`:
		filterLiveEpoch = true
	default:
		return nil, errors.New("query outside controlled SQL subset")
	}
	if m.readError {
		return nil, errLiveEpochRead
	}
	r := &liveEpochRows{columns: []string{"id", "owner", "login", "storage", "rc", "state", "default", "revision", "fingerprint", "projection_epoch", "snapshot", "applied", "last_error"}}
	// Ordinary SQL inner-join and equality semantics. Independent mailbox and
	// projection rows retain their respective epochs; the model never replaces
	// the projection epoch returned by SELECT with the mailbox's newer value.
	if !m.mailboxExists || !m.projectionExists || filterLiveEpoch && m.mailboxEpoch != m.projectionEpoch {
		return r, nil
	}
	r.values = [][]driver.Value{{m.resource.ID, m.resource.OwnerAnchor, "local-login", "local-storage", "local-rc", "active", m.resource.DefaultAddress, m.resource.Version, m.fingerprint, m.projectionEpoch, m.snapshot, m.applied, ""}}
	return r, nil
}

func TestSetupVerificationTargetRequiresLiveMailboxEpoch(t *testing.T) {
	cases := []struct {
		name                                                                          string
		lock                                                                          bool
		mailboxEpoch, projectionEpoch                                                 int64
		missingMailbox, missingProjection, unapplied, otherOwner, noTarget, readError bool
		wantConflict                                                                  bool
	}{
		{name: "matching-locked", lock: true, mailboxEpoch: 7, projectionEpoch: 7},
		{name: "matching-readonly", mailboxEpoch: 7, projectionEpoch: 7},
		{name: "mailbox-advanced-locked", lock: true, mailboxEpoch: 8, projectionEpoch: 7, wantConflict: true},
		{name: "mailbox-advanced-readonly", mailboxEpoch: 8, projectionEpoch: 7, wantConflict: true},
		{name: "projection-advanced-locked", lock: true, mailboxEpoch: 7, projectionEpoch: 8, wantConflict: true},
		{name: "projection-advanced-readonly", mailboxEpoch: 7, projectionEpoch: 8, wantConflict: true},
		{name: "matching-but-unapplied", lock: true, mailboxEpoch: 7, projectionEpoch: 7, unapplied: true, wantConflict: true},
		{name: "mailbox-missing", lock: true, mailboxEpoch: 7, projectionEpoch: 7, missingMailbox: true, wantConflict: true},
		{name: "projection-missing", mailboxEpoch: 7, projectionEpoch: 7, missingProjection: true, wantConflict: true},
		{name: "current-owner-differs", lock: true, mailboxEpoch: 7, projectionEpoch: 7, otherOwner: true, wantConflict: true},
		{name: "no-target-keeps-existing-path", noTarget: true},
		{name: "read-error-is-not-absence", lock: true, mailboxEpoch: 7, projectionEpoch: 7, readError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := identity.MailboxResource{ID: "11111111-1111-4111-8111-111111111111", OwnerAnchor: "22222222-2222-4222-8222-222222222222", Kind: "primary", DefaultAddress: "epoch@example.test", State: "active", Version: "33333333-3333-4333-8333-333333333333", OperationID: "44444444-4444-4444-8444-444444444444", OperationState: "complete"}
			r.Addresses = []identity.AddressResource{{Address: r.DefaultAddress, Kind: "primary", State: "active", Version: r.Version, OperationID: r.OperationID, OperationState: "complete"}}
			fingerprint, snapshot, err := ProjectionFingerprint(r)
			if err != nil {
				t.Fatal("invalid controlled fixture", err)
			}
			m := &liveEpochSQLModel{resource: r, fingerprint: fingerprint, snapshot: snapshot, mailboxEpoch: tc.mailboxEpoch, projectionEpoch: tc.projectionEpoch, mailboxExists: !tc.missingMailbox, projectionExists: !tc.missingProjection, applied: !tc.unapplied, readError: tc.readError}
			db := sql.OpenDB(liveEpochConnector{m})
			defer db.Close()
			db.SetMaxOpenConns(1)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			a := SetupVerificationAuthority{Owner: r.OwnerAnchor, Group: "55555555-5555-4555-8555-555555555555"}
			if tc.otherOwner {
				a.Owner = "66666666-6666-4666-8666-666666666666"
			}
			req := SetupVerificationRequest{MailboxID: r.ID, Address: r.DefaultAddress}
			if tc.noTarget {
				req.MailboxID = ""
				req.Address = ""
			}
			got, err := verificationTarget(ctx, tx, a, req, tc.lock)
			if tc.readError {
				if !errors.Is(err, errLiveEpochRead) {
					t.Fatalf("read failure was converted into a positive/absence result: %v", err)
				}
			} else if tc.wantConflict {
				if !errors.Is(err, ErrSetupVerificationConflict) {
					t.Errorf("live mailbox/projection mismatch was accepted: %v", err)
				}
				if got.ClaimVersion != "" || got.ProjectionRevision != "" || got.AuthorizationEpoch != 0 {
					t.Error("conflicting current target exposed positive authorization fields")
				}
			} else if err != nil {
				t.Fatal("valid current target rejected", err)
			} else if tc.noTarget {
				if got != (SetupVerificationTarget{}) {
					t.Error("no-target path fabricated a target")
				}
			} else if got.ClaimVersion != r.Version || got.ProjectionRevision != r.Version || got.AuthorizationEpoch != tc.projectionEpoch {
				t.Error("valid current target changed its original projection identity")
			}
			if !tc.noTarget && !tc.readError {
				now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
				epoch := now.Add(-time.Hour)
				oldTarget := SetupVerificationTarget{MailboxID: r.ID, Address: r.DefaultAddress, ClaimVersion: r.Version, ProjectionRevision: r.Version, AuthorizationEpoch: tc.projectionEpoch}
				v := verificationRun{group: a.Group, revision: 1, target: oldTarget, now: now, expires: now.Add(time.Minute), postgresStarted: epoch, livePostgres: epoch}
				want := ""
				if tc.wantConflict {
					want = "target-changed"
				}
				if reason := verificationStale(v, SetupState{Revision: 1}, a, "", got); reason != want {
					t.Errorf("actual stale-target decision = %q, want %q", reason, want)
				}
			}
			var wantQueries []string
			if !tc.noTarget {
				if tc.lock {
					wantQueries = append(wantQueries, liveEpochMailboxLock)
					if !tc.missingMailbox {
						wantQueries = append(wantQueries, liveEpochProjectionLock)
					}
				}
				if !tc.lock || !tc.missingMailbox && !tc.missingProjection {
					// Either old/new projection SELECT may reach this model; assertions
					// above distinguish their semantics, not a textual predicate check.
					if len(m.queries) == 0 {
						t.Fatal("no actual SELECT reached database/sql")
					}
					wantQueries = append(wantQueries, m.queries[len(m.queries)-1])
				}
			}
			if !reflect.DeepEqual(m.queries, wantQueries) {
				t.Error("original mailbox then projection lock/query order changed")
			}
			if err = tx.Rollback(); err != nil {
				t.Fatal(err)
			}
			if m.begins != 1 || m.commits != 0 || m.rollbacks != 1 {
				t.Error("read-only helper changed transaction effects")
			}
		})
	}
}
