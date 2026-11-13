// TEST_CASES: MAILACCESS-T-029 MAILACCESS-T-033
package store

import (
	"errors"
	"testing"
)

func TestPostgreSQLProjectionReadinessLossPreservesSubscription(t *testing.T) {
	s, ctx, grant, app, scope := deliveryFixture(t)
	previous, err := s.MailboxProjection(ctx, grant.MailboxID)
	if err != nil {
		t.Fatal(err)
	}
	var epochBefore int64
	if err = s.DB.QueryRowContext(ctx, `SELECT authorization_epoch FROM mail.mailbox WHERE id=$1`, grant.MailboxID).Scan(&epochBefore); err != nil {
		t.Fatal(err)
	}
	credential, err := s.IssueCredentials(ctx, grant)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.InvalidateMailboxProjection(ctx, grant.MailboxID); err != nil {
		t.Fatal(err)
	}
	pending, err := s.MailboxProjection(ctx, grant.MailboxID)
	if err != nil || pending.Applied || pending.Mailbox.State != "active" || pending.Mailbox.State != previous.Mailbox.State {
		t.Fatal("readiness suspension changed directory state or failed to fence old grants", err)
	}
	if err = s.InvalidateMailboxProjection(ctx, grant.MailboxID); err != nil {
		t.Fatal(err)
	}
	repeated, err := s.MailboxProjection(ctx, grant.MailboxID)
	if err != nil || repeated.Mailbox.State != pending.Mailbox.State {
		t.Fatal("repeated suspension changed epoch", err)
	}
	if _, err = s.CheckMailboxGrant(ctx, grant); !errors.Is(err, ErrHandoffDenied) {
		t.Fatal("old grant usable while downstream unconfirmed", err)
	}
	if _, err = s.IntrospectCredential(ctx, credential.AccessToken, "imap"); !errors.Is(err, ErrCredentialDenied) {
		t.Fatal("old protocol credential still usable", err)
	}
	var epochAfter int64
	if err = s.DB.QueryRowContext(ctx, `SELECT authorization_epoch FROM mail.mailbox WHERE id=$1`, grant.MailboxID).Scan(&epochAfter); err != nil || epochAfter != epochBefore+1 {
		t.Fatal("readiness epoch was not advanced once", err)
	}
	subscriptions, err := s.WebhookSubscriptions(ctx, scope.Subscription.IdentityDomain, grant.OwnerAnchor, app.Application.ID)
	if err != nil || len(subscriptions) != 1 || subscriptions[0].Revoked || subscriptions[0].Version != scope.Subscription.Version {
		t.Fatal("transient readiness loss revoked consent", err)
	}
	if _, err = s.DeliveryScope(ctx, app.Application.ID, scope.Subscription.ID); !errors.Is(err, ErrDeliveryUnavailable) {
		t.Fatal("unconfirmed projection authorized content", err)
	}
	_, _, _, _, peer := deliveryFixture(t)
	scopes, err := s.DeliveryScopes(ctx)
	if err != nil {
		t.Fatal("one unavailable projection stopped other subscriptions", err)
	}
	foundPeer := false
	for _, current := range scopes {
		if current.Subscription.ID == scope.Subscription.ID {
			t.Fatal("unconfirmed projection entered delivery work")
		}
		foundPeer = foundPeer || current.Subscription.ID == peer.Subscription.ID
	}
	if !foundPeer {
		t.Fatal("healthy peer subscription missing")
	}
	var tasks int
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.revocation_task WHERE mailbox_id=$1 AND completed_at IS NULL`, grant.MailboxID).Scan(&tasks); err != nil || tasks == 0 {
		t.Fatal("downstream protocol withdrawal not durable", err)
	}
	staged, err := s.StageMailbox(ctx, previous.Resource, previous.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, grant.MailboxID, staged.Revision, staged.Fingerprint); err != nil {
		t.Fatal(err)
	}
	restored, err := s.DeliveryScope(ctx, app.Application.ID, scope.Subscription.ID)
	if err != nil || restored.Subscription.ID != scope.Subscription.ID || restored.Subscription.Version != scope.Subscription.Version {
		t.Fatal("confirmed recovery lost original consent", err)
	}
	if _, err = s.IntrospectCredential(ctx, credential.AccessToken, "imap"); !errors.Is(err, ErrCredentialDenied) {
		t.Fatal("old protocol credential revived after recovery", err)
	}
}
