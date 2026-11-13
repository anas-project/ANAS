// TEST_CASES: MAILACCESS-T-012 MAILACCESS-T-018 MAILACCESS-T-019
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
)

func deliveryFixture(t *testing.T) (Store, context.Context, MailboxGrant, WebhookRegistration, DeliveryScope) {
	t.Helper()
	s, ctx, g, _, a := webhookFixture(t)
	t.Cleanup(func() {
		for _, q := range []string{`SELECT lo_unlink(content_oid) FROM mail.access_snapshot WHERE application_id=$1`, `DELETE FROM mail.access_snapshot WHERE application_id=$1`, `DELETE FROM mail.access_scan_gap WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`, `DELETE FROM mail.access_scan WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`, `DELETE FROM mail.access_event WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`} {
			if _, err := s.DB.ExecContext(context.Background(), q, a.Application.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := s.DB.ExecContext(context.Background(), `DELETE FROM mail.access_message WHERE mailbox_id=$1`, g.MailboxID); err != nil {
			t.Error(err)
		}
	})
	req := webhookRequest(g, a)
	req.Configuration.DeliveryMode = "body"
	req.Configuration.History = "all"
	req.Configuration.Interfaces = []string{"attachments", "message_content", "pagination", "raw_mime"}
	req.Boundary = json.RawMessage(`{"at":"2020-01-01T00:00:00Z","folders":[]}`)
	link := webhookLink(t, s, ctx, g, a)
	sub, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, link.Request, req)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := s.DeliveryScope(ctx, a.Application.ID, sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, ctx, g, a, scope
}
func observeTestMessage(t *testing.T, s Store, ctx context.Context, box, guid string) DeliveryMessage {
	t.Helper()
	m, err := s.ObserveDeliveryMessage(ctx, box, time.Now().UTC(), MessageFacts{GUID: guid, Addresses: []string{}, AddressFactsKnown: false, FolderGUID: strings.Repeat("a", 32), UID: 1, UIDValidity: 123})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestPostgreSQLDeliveryStableIdentitySequenceAndCursor(t *testing.T) {
	s, ctx, g, a, scope := deliveryFixture(t)
	m := observeTestMessage(t, s, ctx, g.MailboxID, "native-unique-a")
	f := m.Facts
	f.FolderGUID = strings.Repeat("b", 32)
	f.UIDValidity = 999
	f.UID = 90
	moved, err := s.ObserveDeliveryMessage(ctx, g.MailboxID, m.Received, f)
	if err != nil || moved.ID != m.ID {
		t.Fatal("move or UID validity changed identity", err)
	}
	independent := observeTestMessage(t, s, ctx, g.MailboxID, "native-unique-b")
	if independent.ID == m.ID {
		t.Fatal("independent delivery merged")
	}
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { e, err := s.EnsureDeliveryEvent(ctx, scope, m); ids <- e.ID; errs <- err })
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		}
		if id != first {
			t.Fatal("duplicate observation made new event")
		}
	}
	if _, err = s.EnsureDeliveryEvent(ctx, scope, independent); err != nil {
		t.Fatal(err)
	}
	scope, err = s.DeliveryScope(ctx, a.Application.ID, scope.Subscription.ID)
	if err != nil || scope.Through != 2 {
		t.Fatal("noncontiguous committed sequence", err, scope.Through)
	}
	page, err := s.DeliveryPage(ctx, scope, "", 1)
	if err != nil || len(page.Items) != 1 || page.Next == "" || page.Through != 2 {
		t.Fatal("first page", err)
	}
	otherStore, otherCtx, otherGrant, _, otherScope := deliveryFixture(t)
	copied, err := otherStore.ObserveDeliveryMessage(otherCtx, otherGrant.MailboxID, m.Received, m.Facts)
	if err != nil || copied.ID == m.ID {
		t.Fatal("native GUID copied across resource was merged", err)
	}
	if _, err = otherStore.DeliveryPage(otherCtx, otherScope, page.Next, 1); !errors.Is(err, ErrCursorExpired) {
		t.Fatal("another application reused cursor", err)
	}
	third := observeTestMessage(t, s, ctx, g.MailboxID, "native-unique-c")
	if _, err = s.EnsureDeliveryEvent(ctx, scope, third); err != nil {
		t.Fatal(err)
	}
	current, _ := s.DeliveryScope(ctx, a.Application.ID, scope.Subscription.ID)
	next, err := s.DeliveryPage(ctx, current, page.Next, 1)
	if err != nil || len(next.Items) != 1 || next.Items[0].Sequence != 2 || next.Next != "" || next.Resume == "" || next.Through != 2 {
		t.Fatal("window changed during pagination", err)
	}
	later, err := s.DeliveryPage(ctx, current, next.Resume, 50)
	if err != nil || len(later.Items) != 1 || later.Items[0].Sequence != 3 {
		t.Fatal("resume skipped new event", err)
	}
	bad := page.Next[:len(page.Next)-1] + "!"
	if _, err = s.DeliveryPage(ctx, current, bad, 1); !errors.Is(err, ErrCursorExpired) {
		t.Fatal("modified cursor accepted")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE mail.webhook_subscription SET committed_sequence=committed_sequence+1 WHERE id=$1`, scope.Subscription.ID); err != nil {
		t.Fatal(err)
	}
	uncommitted, err := s.DeliveryScope(ctx, a.Application.ID, scope.Subscription.ID)
	if err != nil || uncommitted.Through != 3 {
		t.Fatal("uncommitted sequence escaped", err)
	}
	tx.Rollback()
	if err = s.RevokeWebhookSubscription(ctx, g.OwnerAnchor, scope.Subscription.ID, scope.Subscription.Version); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DeliveryScope(ctx, a.Application.ID, scope.Subscription.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked scope remained readable", err)
	}
}

type interruptedMIME struct{ done bool }

func (r *interruptedMIME) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.ErrUnexpectedEOF
	}
	r.done = true
	return copy(p, []byte("first bytes")), nil
}
func TestPostgreSQLDeliverySnapshotsQuotaExpiryAndRollback(t *testing.T) {
	s, ctx, g, a, scope := deliveryFixture(t)
	m := observeTestMessage(t, s, ctx, g.MailboxID, "snapshot-a")
	if _, err := s.EnsureDeliveryEvent(ctx, scope, m); err != nil {
		t.Fatal(err)
	}
	limits := access.DefaultLimits()
	limits.SnapshotBytes = 64
	var before, after int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM pg_largeobject_metadata`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := s.StoreDeliverySnapshot(ctx, a.Application.ID, m.ID, &interruptedMIME{}, limits); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("interrupted content accepted", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM pg_largeobject_metadata`).Scan(&after); err != nil || after != before {
		t.Fatal("failed blob leaked", err)
	}
	content := []byte("complete\x00\xff MIME")
	if err := s.StoreDeliverySnapshot(ctx, a.Application.ID, m.ID, bytes.NewReader(content), limits); err != nil {
		t.Fatal(err)
	}
	r, size, hash, _, err := s.OpenDeliverySnapshot(ctx, a.Application.ID, m.ID)
	if err != nil || size != int64(len(content)) || len(hash) != 64 {
		t.Fatal("open snapshot", err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || !bytes.Equal(got, content) {
		t.Fatal("snapshot bytes changed", err)
	}
	m2 := observeTestMessage(t, s, ctx, g.MailboxID, "snapshot-b")
	if err = s.StoreDeliverySnapshot(ctx, a.Application.ID, m2.ID, strings.NewReader(strings.Repeat("a", 65)), limits); !errors.Is(err, ErrSnapshotCapacity) {
		t.Fatal("quota accepted incomplete content", err)
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE mail.access_snapshot SET expires_at=clock_timestamp()-interval '1 second' WHERE application_id=$1`, a.Application.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.CleanupDeliverySnapshots(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM pg_largeobject_metadata`).Scan(&after); err != nil || after != before {
		t.Fatal("expired blob retained", err)
	}
	if err = s.StoreDeliverySnapshot(ctx, a.Application.ID, m.ID, bytes.NewReader(content), limits); err != nil {
		t.Fatal("source recovery did not reuse identity", err)
	}
}
func TestDeliveryAddressFactsFailClosed(t *testing.T) {
	c := WebhookConfiguration{AddressScope: "addresses", Addresses: []string{"a@example.test"}, History: "all"}
	m := DeliveryMessage{Facts: MessageFacts{Addresses: []string{"a@example.test"}}}
	if match, known := DeliveryMatches(c, m); match || known {
		t.Fatal("untrusted header granted address")
	}
	m.Facts.AddressFactsKnown = true
	if match, known := DeliveryMatches(c, m); match || known {
		t.Fatal("legacy fact without a content witness granted an address")
	}
	m.Facts.SourceSHA256 = strings.Repeat("a", 64)
	if match, known := DeliveryMatches(c, m); !match || !known {
		t.Fatal("trusted fact rejected")
	}
	m.Facts.Addresses = []string{"other@example.test"}
	if match, known := DeliveryMatches(c, m); match || !known {
		t.Fatal("other address admitted")
	}
}

func TestDeliveryHistoryAndAddressIntersection(t *testing.T) {
	cutoff := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	config := WebhookConfiguration{AddressScope: "addresses", Addresses: []string{"alias@example.test"}, History: "since", HistorySince: &cutoff}
	for _, tc := range []struct {
		name            string
		when            time.Time
		known           bool
		addresses       []string
		match, resolved bool
	}{
		{"older unknown mail is outside the selected history", cutoff.Add(-time.Nanosecond), false, nil, false, true},
		{"cutoff is inclusive", cutoff, true, []string{"alias@example.test"}, true, true},
		{"new matching alias", cutoff.Add(time.Second), true, []string{"primary@example.test", "alias@example.test"}, true, true},
		{"other trusted address", cutoff, true, []string{"other@example.test"}, false, true},
		{"unproved selected mail remains a gap", cutoff, false, []string{"alias@example.test"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := DeliveryMessage{Received: tc.when, Facts: MessageFacts{Addresses: tc.addresses, AddressFactsKnown: tc.known, SourceSHA256: strings.Repeat("a", 64)}}
			match, known := DeliveryMatches(config, message)
			if match != tc.match || known != tc.resolved {
				t.Fatalf("match=%v resolved=%v, want %v/%v", match, known, tc.match, tc.resolved)
			}
		})
	}
}

func TestPostgreSQLDeliveryRotationPreservesConsentAndExpiresOldKeys(t *testing.T) {
	s, ctx, g, app, scope := deliveryFixture(t)
	for _, guid := range []string{"rotation-mail-a", "rotation-mail-b"} {
		m := observeTestMessage(t, s, ctx, g.MailboxID, guid)
		if _, err := s.EnsureDeliveryEvent(ctx, scope, m); err != nil {
			t.Fatal(err)
		}
	}
	scope, err := s.DeliveryScope(ctx, app.Application.ID, scope.Subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.DeliveryPage(ctx, scope, "", 1)
	if err != nil || len(page.Items) != 1 || page.Next == "" {
		t.Fatal("initial page", err)
	}
	before, oldKeys, err := s.DeliverySigningKeys(ctx, app.Application.ID)
	if err != nil || len(oldKeys) != 1 {
		t.Fatal("initial signing key", err)
	}
	rotated, err := s.RotateWebhookApplicationSecret(ctx, app.Application.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AuthenticateWebhookApplication(ctx, app.Application.ID, app.Secret); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("old application secret remains active", err)
	}
	if _, err = s.AuthenticateWebhookApplication(ctx, app.Application.ID, rotated.Secret); err != nil {
		t.Fatal("new application secret rejected", err)
	}
	after, keys, err := s.DeliverySigningKeys(ctx, app.Application.ID)
	if err != nil || bytes.Equal(before, after) || len(keys) != 2 {
		t.Fatal("rotation did not publish new and grace-period keys", err)
	}
	for id, key := range oldKeys {
		if keys[id] != key {
			t.Fatal("in-flight signature lost its verification key")
		}
	}
	current, err := s.DeliveryScope(ctx, app.Application.ID, scope.Subscription.ID)
	oldConsent, _ := json.Marshal(scope.Subscription.Configuration)
	newConsent, _ := json.Marshal(current.Subscription.Configuration)
	if err != nil || current.Subscription.Version != scope.Subscription.Version || !bytes.Equal(oldConsent, newConsent) {
		t.Fatal("rotation changed user consent", err)
	}
	if _, err = s.DeliveryPage(ctx, current, page.Next, 1); !errors.Is(err, ErrCursorExpired) {
		t.Fatal("old cursor must explicitly restart after signing rotation", err)
	}
	restarted, err := s.DeliveryPage(ctx, current, "", 1)
	if err != nil || len(restarted.Items) != 1 || restarted.Items[0].ID != page.Items[0].ID || restarted.Items[0].Message.ID != page.Items[0].Message.ID {
		t.Fatal("restarting traversal changed business identity", err)
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE mail.webhook_application SET previous_signing_until=clock_timestamp()-interval '1 second' WHERE id=$1`, app.Application.ID); err != nil {
		t.Fatal(err)
	}
	_, keys, err = s.DeliverySigningKeys(ctx, app.Application.ID)
	if err != nil || len(keys) != 1 {
		t.Fatal("old verification key did not expire", err)
	}
	for id := range oldKeys {
		if _, exists := keys[id]; exists {
			t.Fatal("expired old key is still published")
		}
	}
	if err = s.RevokeWebhookApplication(ctx, app.Application.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RotateWebhookApplicationSecret(ctx, app.Application.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked application rotated a credential", err)
	}
	if _, err = s.DeliveryScope(ctx, app.Application.ID, scope.Subscription.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked application retained subscription access", err)
	}
}

func TestPostgreSQLDeliveryUpgradeFromV28(t *testing.T) {
	if os.Getenv("MAIL_DELIVERY_UPGRADE") != "1" {
		t.Skip("explicit fresh v28 database required")
	}
	db, ctx := testDatabase(t)
	var exists bool
	if db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&exists) != nil || exists {
		t.Fatal("fresh isolated v28 database required")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 29 {
		t.Fatal("review v28 fixture")
	}
	for i, m := range migrations[:28] {
		if _, err = tx.ExecContext(ctx, m); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration VALUES($1,$2)`, i+1, migrationChecksum(m)); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db}
	owner, _ := mailboxID()
	box, err := s.EnsurePrimary(ctx, owner, "upgrade-delivery@example.test")
	if err != nil {
		t.Fatal(err)
	}
	app, err := s.RegisterWebhookApplication(ctx, webhookTestDeclaration("upgrade/delivery"))
	if err != nil {
		t.Fatal(err)
	}
	subID, _ := mailboxID()
	config := WebhookConfiguration{DeliveryMode: "notification", Interfaces: []string{}, AddressScope: "mailbox", Addresses: []string{}, History: "none"}
	raw, _ := json.Marshal(config)
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.webhook_binding(application_id,identity_domain,owner_anchor) VALUES($1,$2,$3)`, app.Application.ID, webhookTestDomain, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.webhook_subscription(id,application_id,identity_domain,owner_anchor,mailbox_id,configuration) VALUES($1,$2,$3,$4,$5,$6)`, subID, app.Application.ID, webhookTestDomain, owner, box.ID, raw); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("v28 upgrade", err)
	}
	if _, err = s.AuthenticateWebhookApplication(ctx, app.Application.ID, app.Secret); err != nil {
		t.Fatal("upgrade changed credentials", err)
	}
	first, _, err := s.DeliverySigningKeys(ctx, app.Application.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(first)
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	second, _, err := s.DeliverySigningKeys(ctx, app.Application.ID)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("restart changed signing identity", err)
	}
	clear(second)
	subs, err := s.WebhookSubscriptions(ctx, webhookTestDomain, owner, app.Application.ID)
	if err != nil || len(subs) != 1 || subs[0].ID != subID || subs[0].Configuration.History != "none" {
		t.Fatal("upgrade changed consent", err)
	}
	var pending bool
	if err = db.QueryRowContext(ctx, `SELECT source_boundary IS NULL AND scan_status='needs_boundary' AND committed_sequence=0 FROM mail.webhook_subscription WHERE id=$1`, subID).Scan(&pending); err != nil || !pending {
		t.Fatal("unknown old boundary was silently authorized", err)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.access_event`).Scan(&count); err != nil || count != 0 {
		t.Fatal("upgrade invented delivery events", err)
	}
}

func TestPostgreSQLDeliveryScanResumesAndRetryWindowRestartsOnlyExplicitly(t *testing.T) {
	s, ctx, g, _, scope := deliveryFixture(t)
	folder := strings.Repeat("c", 32)
	next, err := s.DeliveryScanPosition(ctx, scope.Subscription.ID, folder, 1)
	if err != nil || next != 1 {
		t.Fatal("first scan", next, err)
	}
	if err = s.AdvanceDeliveryScan(ctx, scope.Subscription.ID, g.MailboxID, folder, 1, 100, 101); err != nil {
		t.Fatal("scan commit", err)
	}
	next, err = s.DeliveryScanPosition(ctx, scope.Subscription.ID, folder, 1)
	if err != nil || next != 101 {
		t.Fatal("scan restart lost position", next, err)
	}
	next, err = s.DeliveryScanPosition(ctx, scope.Subscription.ID, folder, 2)
	if err != nil || next != 1 {
		t.Fatal("UID validity did not restart observation", next, err)
	}
	m := observeTestMessage(t, s, ctx, g.MailboxID, "retry-window")
	event, err := s.EnsureDeliveryEvent(ctx, scope, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE mail.access_event SET retry_started_at=clock_timestamp()-interval '8 days' WHERE id=$1`, event.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.ExpireDeliveryRetries(ctx, access.DefaultLimits().RetryStopSeconds); err != nil {
		t.Fatal(err)
	}
	var stopped bool
	if err = s.DB.QueryRowContext(ctx, `SELECT stopped_at IS NOT NULL FROM mail.access_event WHERE id=$1`, event.ID).Scan(&stopped); err != nil || !stopped {
		t.Fatal("expired retry not stopped", err)
	}
	if err = s.RetryDelivery(ctx, g.OwnerAnchor, scope.Subscription.ID, scope.Subscription.Version); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimDelivery(ctx, scope.Subscription.ID); err != nil {
		t.Fatal("explicit recovery unavailable", err)
	}
	if err = s.RevokeWebhookSubscription(ctx, g.OwnerAnchor, scope.Subscription.ID, scope.Subscription.Version); err != nil {
		t.Fatal(err)
	}
	if err = s.RetryDelivery(ctx, g.OwnerAnchor, scope.Subscription.ID, scope.Subscription.Version+1); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked retry revived", err)
	}
	jobs, err := s.DeliveryCleanups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, job := range jobs {
		if job.ID == scope.Subscription.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("revocation cleanup lost across restart")
	}
}
