// TEST_CASES: MAILMOD-T-039
package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func notificationV2StoreNotice(t *testing.T, now time.Time) IngressNotice {
	t.Helper()
	n := IngressNotice{SourceID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222",
		ID: "33333333-3333-4333-8333-333333333333", MessageID: "original-canary-message", MailboxID: "44444444-4444-4444-8444-444444444444"}
	endpoint := "https://mail.example.net/api/ingress/notify"
	raw := []byte(fmt.Sprintf(`{"schema":"anas.mail-notification/v2","source_id":%q,"generation":%q,"notification_id":%q,"message_id":%q,"mailbox_id":%q,"endpoint":%q}`, n.SourceID, n.Generation, n.ID, n.MessageID, n.MailboxID, endpoint))
	ts := strconv.FormatInt(now.Unix(), 10)
	secret := strings.Repeat("c", 64)
	key, _ := hex.DecodeString(secret)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(raw)
	receipt, err := sourceproof.AuthenticateNotificationV2(raw, ts, hex.EncodeToString(mac.Sum(nil)), secret, endpoint, now)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	n.BodySHA256 = hex.EncodeToString(sum[:])
	n.Receipt = &receipt
	return n
}

func TestNotificationV2WriterRequiresOriginalTypedReceipt(t *testing.T) {
	now := time.Now().UTC()
	for _, mode := range []string{"original", "source", "generation", "message", "mailbox", "digest", "notice", "stale", "future", "json-import"} {
		t.Run(mode, func(t *testing.T) {
			n := notificationV2StoreNotice(t, now)
			switch mode {
			case "source":
				n.SourceID = n.MailboxID
			case "generation":
				n.Generation = n.MailboxID
			case "message":
				n.MessageID = "unrelated-message"
			case "mailbox":
				n.MailboxID = n.ID
			case "notice":
				n.ID = n.MailboxID
			case "digest":
				n.BodySHA256 = strings.Repeat("f", 64)
			case "stale":
				n = notificationV2StoreNotice(t, now.Add(-6*time.Second))
			case "future":
				n = notificationV2StoreNotice(t, now.Add(time.Second))
			case "json-import":
				var receipt sourceproof.NotificationReceipt
				if err := json.Unmarshal([]byte(`{"verified":true}`), &receipt); err != nil {
					t.Fatal(err)
				}
				n.Receipt = &receipt
			}
			_, ok := notificationReceiptForNotice(n, now)
			if ok != (mode == "original") {
				t.Fatal("unrelated or imported receipt accepted", mode)
			}
		})
	}
}

// This is a scripted database/sql adapter, not a PostgreSQL observation. It
// verifies that the real writer issues no UPDATE for an existing v1 hint.
type notificationReplayAdapter struct {
	old          notificationStoredHint
	execs, reads int
}
type notificationReplayConnector struct{ d *notificationReplayAdapter }

func (c notificationReplayConnector) Connect(context.Context) (driver.Conn, error) {
	return &notificationReplayConn{c.d}, nil
}
func (c notificationReplayConnector) Driver() driver.Driver { return notificationReplayDriver{} }

type notificationReplayDriver struct{}

func (notificationReplayDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector only")
}

type notificationReplayConn struct{ d *notificationReplayAdapter }

func (*notificationReplayConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*notificationReplayConn) Close() error { return nil }
func (*notificationReplayConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *notificationReplayConn) ExecContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Result, error) {
	c.d.execs++
	if !strings.HasPrefix(q, "INSERT INTO mail.ingress_notice(") || strings.Contains(strings.ToUpper(q), "UPDATE") {
		return nil, errors.New("retry attempted a mutating update")
	}
	return driver.RowsAffected(0), nil
}
func (c *notificationReplayConn) QueryContext(_ context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	c.d.reads++
	return &notificationReplayRows{v: []driver.Value{c.d.old.message, c.d.old.mailbox, c.d.old.digest, c.d.old.endpoint}}, nil
}

type notificationReplayRows struct {
	v    []driver.Value
	done bool
}

func (r *notificationReplayRows) Columns() []string {
	return []string{"message_id", "mailbox_id", "body_sha256", "endpoint"}
}
func (*notificationReplayRows) Close() error { return nil }
func (r *notificationReplayRows) Next(v []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(v, r.v)
	r.done = true
	return nil
}

func TestNotificationV2RetryCannotUpgradeOrRewriteLegacyHint(t *testing.T) {
	for _, mode := range []string{"legacy-retry", "same-v2-retry", "other-message", "other-mailbox", "other-endpoint", "other-body"} {
		t.Run(mode, func(t *testing.T) {
			n := notificationV2StoreNotice(t, time.Now().UTC())
			f, _ := n.Receipt.Fields()
			old := notificationStoredHint{n.MessageID, n.MailboxID, f.LegacyBodySHA256, ""}
			switch mode {
			case "same-v2-retry":
				old.digest, old.endpoint = n.BodySHA256, f.Endpoint
			case "other-message":
				old.message = "another-canary"
			case "other-mailbox":
				old.mailbox = n.ID
			case "other-endpoint":
				old.digest, old.endpoint = n.BodySHA256, "https://foreign.example.net/api/ingress/notify"
			case "other-body":
				old.digest = strings.Repeat("d", 64)
			}
			d := &notificationReplayAdapter{old: old}
			db := sql.OpenDB(notificationReplayConnector{d})
			defer db.Close()
			err := (Store{DB: db}).RecordIngressNotice(t.Context(), n)
			positive := mode == "legacy-retry" || mode == "same-v2-retry"
			if (err == nil) != positive || d.execs != 1 || d.reads != 1 || d.old != old {
				t.Fatal("retry changed immutable history or accepted conflict", mode, err)
			}
			if mode == "legacy-retry" && d.old.endpoint != "" {
				t.Fatal("v1 row was upgraded")
			}
		})
	}
}

func TestNotificationV2ProjectionMatchesOnlyOriginalCanaryMessage(t *testing.T) {
	for _, mode := range []string{"current", "legacy", "source", "generation", "mailbox", "message", "endpoint", "before-canary", "future-receipt", "stale-signature", "pending", "expired", "accepted-error", "bad-completion"} {
		t.Run(mode, func(t *testing.T) {
			state, gate, run, binding := readinessGateFixture()
			state.Draft.NotificationURL = binding.MailOrigin
			state.Draft.NotificationSecretRef = "secrets.MAIL_NOTIFY"
			binding.Sources[0].Notifications = true
			at, complete := run.now.Add(-5*time.Second), run.now.Add(-time.Second)
			e := SetupReadinessEvidence{Setup: state, Binding: binding, SourceID: gate.source, Generation: gate.generation, CheckedAt: run.now,
				Reason: "current-inbound-proof", InboundProofAt: &at, NativeProofAt: &at, OutboundProofAt: &at,
				notificationCreatedAt: run.now.Add(-time.Minute), notificationMessageID: "original-canary-message"}
			e.Public.Scope.MailboxID = "44444444-4444-4444-8444-444444444444"
			n := setupNotificationRow{source: e.SourceID, generation: e.Generation, id: "33333333-3333-4333-8333-333333333333",
				message: e.notificationMessageID, mailbox: e.Public.Scope.MailboxID, endpoint: "https://mail.example.net/api/ingress/notify",
				digest: strings.Repeat("a", 64), state: "accepted", received: at, signed: &at, completed: &complete}
			switch mode {
			case "legacy":
				n.endpoint = ""
				n.signed = nil
			case "source":
				n.source = n.mailbox
			case "generation":
				n.generation = n.mailbox
			case "mailbox":
				n.mailbox = n.id
			case "message":
				n.message = "unrelated-valid-message"
			case "endpoint":
				n.endpoint = "https://mail.example.net:8443/api/ingress/notify"
			case "before-canary":
				n.received = e.notificationCreatedAt.Add(-time.Second)
			case "future-receipt":
				n.received = run.now.Add(time.Second)
			case "stale-signature":
				v := n.received.Add(-301 * time.Second)
				n.signed = &v
			case "pending":
				n.state = "pending"
				n.completed = nil
			case "expired":
				n.state = "expired"
				n.failure = "gone"
			case "accepted-error":
				n.failure = "unconfirmed"
			case "bad-completion":
				v := run.now.Add(time.Second)
				n.completed = &v
			}
			before := e
			projectSetupNotificationRow(&e, n)
			want := "unknown"
			if mode == "current" {
				want = "passed"
			}
			if mode == "expired" {
				want = "failed"
			}
			if e.NotificationState != want || (e.NotificationProofAt != nil) != (mode == "current") {
				t.Fatal("unrelated notice became proof", mode, e.NotificationState)
			}
			e.NotificationState, e.NotificationReason, e.NotificationEndpoint, e.NotificationProofAt = before.NotificationState, before.NotificationReason, before.NotificationEndpoint, before.NotificationProofAt
			if !reflect.DeepEqual(e, before) {
				t.Fatal("notification changed independent delivery evidence")
			}
		})
	}
}
