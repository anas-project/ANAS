// TEST_CASES: MAILACCESS-T-013
package ledger

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/access"
)

func mailDeliveryFixture(t *testing.T) (*Store, context.Context, Session, access.Event) {
	t.Helper()
	s := testStore(t)
	ctx := context.Background()
	token, user := authenticated(t, s, mailTestID())
	b := MailBinding{ProviderID: mailTestID(), ApplicationID: mailTestID(), IdentityDomain: "ldap-dn:dc=example,dc=test", OwnerAnchor: user.Subject}
	state, err := s.BeginMailFlow(ctx, token, b)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteMailFlow(ctx, token, state, b); err != nil {
		t.Fatal(err)
	}
	e := access.Event{Version: access.Version, ProviderID: b.ProviderID, ApplicationID: b.ApplicationID, IdentityDomain: b.IdentityDomain, OwnerAnchor: b.OwnerAnchor, SubscriptionID: mailTestID(), MailboxID: mailTestID(), MessageID: mailTestID(), EventID: mailTestID(), AuthorizationVersion: 1, Sequence: 1, Mode: "notification", ContentStatus: "pending_fetch"}
	t.Cleanup(func() {
		_, err := s.pool.Exec(context.Background(), `SELECT lo_unlink(content_oid) FROM bk_mail_source`)
		if err != nil {
			t.Error(err)
		}
	})
	return s, ctx, user, e
}
func TestPostgresMailReceiptAndOriginalRemainUserScopedAndIdempotent(t *testing.T) {
	s, ctx, user, e := mailDeliveryFixture(t)
	if err := s.EnqueueMail(ctx, e); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueMail(ctx, e); err != nil {
		t.Fatal("duplicate valid event", err)
	}
	wrong := e
	wrong.OwnerAnchor = mailTestID()
	if err := s.EnqueueMail(ctx, wrong); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("unknown owner imported", err)
	}
	r, err := s.ClaimMail(ctx)
	if err != nil || r.Event.EventID != e.EventID || r.LedgerID != user.LedgerID {
		t.Fatal("claim", err)
	}
	const raw = "From: sender@example.test\r\nContent-Type: text/plain\r\n\r\nexact raw\x00\xff"
	if err = s.SaveMailSource(ctx, r, strings.NewReader(raw), int64(len(raw))-1, "box@example.test"); !errors.Is(err, ErrTooLarge) {
		t.Fatal("size overflow accepted", err)
	}
	if found, err := s.MailSourceExists(ctx, user.LedgerID, e.ProviderID, e.MessageID); err != nil || found {
		t.Fatal("failed raw created success state", err)
	}
	if err = s.SaveMailSource(ctx, r, strings.NewReader(raw), int64(len(raw)), "box@example.test"); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishMail(ctx, r, ""); err != nil {
		t.Fatal(err)
	}
	copy, info, err := s.OpenMailSource(ctx, user.LedgerID, e.ProviderID, e.MessageID)
	if err != nil || info.Size != int64(len(raw)) {
		t.Fatal(err)
	}
	got, err := io.ReadAll(copy)
	copy.Close()
	if err != nil || string(got) != raw {
		t.Fatal("original bytes changed", err)
	}
	other := e
	other.EventID = mailTestID()
	other.SubscriptionID = mailTestID()
	if err = s.EnqueueMail(ctx, other); err != nil {
		t.Fatal(err)
	}
	overlap, err := s.ClaimMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveMailSource(ctx, overlap, strings.NewReader("must not overwrite"), 100, "box@example.test"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.pool.QueryRow(ctx, `SELECT count(*) FROM bk_mail_source`).Scan(&count); err != nil || count != 1 {
		t.Fatal("overlapping subscription duplicated material", err)
	}
	if _, _, err = s.OpenMailSource(ctx, NewID(), e.ProviderID, e.MessageID); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrUnauthorized) {
		t.Fatal("cross-ledger source not denied", err)
	}
	if _, err = s.pool.Exec(ctx, `UPDATE bk_mail_source SET sha256='bad'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.OpenMailSource(ctx, user.LedgerID, e.ProviderID, e.MessageID); !errors.Is(err, ErrInvalid) {
		t.Fatal("corrupt source was downloaded", err)
	}
}
func TestPostgresMailPageProgressRequiresDurableReceiptsForEveryUserItem(t *testing.T) {
	s, ctx, user, e := mailDeliveryFixture(t)
	b := MailBinding{ProviderID: e.ProviderID, ApplicationID: e.ApplicationID, IdentityDomain: e.IdentityDomain, OwnerAnchor: e.OwnerAnchor}
	bad := e
	bad.EventID = mailTestID()
	bad.OwnerAnchor = mailTestID()
	if err := s.EnqueueMailPage(ctx, b, e.SubscriptionID, 1, []access.Event{e, bad}, "next", 3); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("cross-user page accepted", err)
	}
	items, err := s.MailReceipts(ctx, user.LedgerID)
	if err != nil || len(items) != 0 {
		t.Fatal("failed page partially committed", err)
	}
	if err = s.EnqueueMailPage(ctx, b, e.SubscriptionID, 1, []access.Event{e}, "next", 1); err != nil {
		t.Fatal(err)
	}
	cursor, through, err := s.MailProgress(ctx, b, e.SubscriptionID, 1)
	if err != nil || cursor != "next" || through != 1 {
		t.Fatal("durable cursor", err)
	}
	items, err = s.MailReceipts(ctx, user.LedgerID)
	if err != nil || len(items) != 1 || items[0].Status != "pending" {
		t.Fatal("progress skipped unsaved material without a job", err)
	}
}
