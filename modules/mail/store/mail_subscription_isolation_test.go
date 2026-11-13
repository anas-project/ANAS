// TEST_CASES: MAILACCESS-T-021
package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestPostgreSQLDeliveryNullBoundaryDoesNotBlockOtherScopes(t *testing.T) {
	s, ctx, primary, cookie, app := webhookFixture(t)
	legacy := webhookSave(t, s, ctx, primary, app)
	additional := additionalWebhookGrant(t, s, ctx, primary.OwnerAnchor, cookie)
	req := webhookRequest(additional, app)
	req.Boundary = json.RawMessage(`{"at":"2026-11-03T00:00:00Z","existing_guids":[]}`)
	current, _, err := s.SaveWebhookSubscription(ctx, additional, webhookTestDomain, "", req)
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := s.DeliveryScopes(ctx)
	if err != nil {
		t.Fatal("legacy null boundary stopped all subscriptions", err)
	}
	foundLegacy, foundCurrent := false, false
	for _, scope := range scopes {
		switch scope.Subscription.ID {
		case legacy.ID:
			foundLegacy = true
			if len(scope.Boundary) != 0 || scope.ScanStatus != "needs_boundary" {
				t.Fatal("legacy subscription silently acquired a boundary")
			}
		case current.ID:
			foundCurrent = true
			if len(scope.Boundary) == 0 {
				t.Fatal("other subscription lost its consent boundary")
			}
		}
	}
	if !foundLegacy || !foundCurrent {
		t.Fatal("one subscription hid another subscription")
	}
}

func additionalWebhookGrant(t *testing.T, s Store, ctx context.Context, owner, cookie string) MailboxGrant {
	t.Helper()
	resource := projectionResource(t, "additional")
	resource.OwnerAnchor = owner
	projected, err := s.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, resource.ID, projected.Revision, projected.Fingerprint); err != nil {
		t.Fatal(err)
	}
	grant, err := s.MailboxForSession(ctx, cookie, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	return grant
}

func TestPostgreSQLWebhookRevocationIsolatesMailboxAndApplication(t *testing.T) {
	s, ctx, primary, cookie, app := webhookFixture(t)
	first := webhookSave(t, s, ctx, primary, app)
	additional := additionalWebhookGrant(t, s, ctx, primary.OwnerAnchor, cookie)
	subscriptions, err := s.WebhookSubscriptions(ctx, webhookTestDomain, primary.OwnerAnchor, app.Application.ID)
	if err != nil || len(subscriptions) != 1 {
		t.Fatal("new mailbox inherited consent", err)
	}
	second := webhookSave(t, s, ctx, additional, app)
	other, err := s.RegisterWebhookApplication(ctx, webhookTestDeclaration("isolated-peer/"+primary.MailboxID))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM mail.webhook_subscription WHERE application_id=$1`, `DELETE FROM mail.webhook_binding WHERE application_id=$1`, `DELETE FROM mail.webhook_link WHERE application_id=$1`, `DELETE FROM mail.webhook_application WHERE id=$1`} {
			if _, err := s.DB.ExecContext(context.Background(), q, other.Application.ID); err != nil {
				t.Error(err)
			}
		}
	})
	peer := webhookSave(t, s, ctx, primary, other)
	if _, err = s.DeliveryScope(ctx, other.Application.ID, second.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("another application reused mailbox consent", err)
	}
	if err = s.RevokeWebhookSubscription(ctx, primary.OwnerAnchor, first.ID, first.Version); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DeliveryScope(ctx, app.Application.ID, first.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked mailbox still accessible", err)
	}
	for _, pair := range [][2]string{{app.Application.ID, second.ID}, {other.Application.ID, peer.ID}} {
		if _, err = s.DeliveryScope(ctx, pair[0], pair[1]); err != nil {
			t.Fatal("single revoke affected another subscription", err)
		}
	}
	if _, err = s.Session(ctx, cookie); err != nil {
		t.Fatal("subscription revoke ended normal session", err)
	}
	if _, err = s.IssueCredentials(ctx, primary); err != nil {
		t.Fatal("subscription revoke affected normal mailbox credentials", err)
	}
	if err = s.RevokeWebhookApplication(ctx, app.Application.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DeliveryScope(ctx, app.Application.ID, second.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("application revoke left a subscription active", err)
	}
	if _, err = s.DeliveryScope(ctx, other.Application.ID, peer.ID); err != nil {
		t.Fatal("application revoke affected peer application", err)
	}
}

func TestPostgreSQLWebhookMailboxLossCannotReviveConsent(t *testing.T) {
	for _, reason := range []string{"disabled", "retained", "reassigned"} {
		t.Run(reason, func(t *testing.T) {
			s, ctx, primary, cookie, app := webhookFixture(t)
			additional := additionalWebhookGrant(t, s, ctx, primary.OwnerAnchor, cookie)
			sub := webhookSave(t, s, ctx, additional, app)
			if reason == "reassigned" {
				otherOwner, _ := mailboxID()
				other, err := s.EnsurePrimary(ctx, otherOwner, "other-"+otherOwner+"@example.test")
				if err != nil {
					t.Fatal(err)
				}
				cleanupProjectionOwner(t, s.DB, other.OwnerAnchor)
				// Restore before cleanup runs, even if a later assertion fails.
				t.Cleanup(func() {
					if _, err := s.DB.ExecContext(context.Background(), `UPDATE mail.mailbox SET owner_anchor=$2 WHERE id=$1`, additional.MailboxID, primary.OwnerAnchor); err != nil {
						t.Error(err)
					}
				})
				if _, err = s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET owner_anchor=$2 WHERE id=$1`, additional.MailboxID, otherOwner); err != nil {
					t.Fatal(err)
				}
				if _, err = s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET owner_anchor=$2 WHERE id=$1`, additional.MailboxID, primary.OwnerAnchor); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state=$2 WHERE id=$1`, additional.MailboxID, reason); err != nil {
					t.Fatal(err)
				}
				if _, err := s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state='active' WHERE id=$1`, additional.MailboxID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.DeliveryScope(ctx, app.Application.ID, sub.ID); !errors.Is(err, ErrMailAPIDenied) {
				t.Fatal("restoring mailbox revived old consent", err)
			}
			if _, err := s.MailboxForSession(ctx, cookie, primary.MailboxID); err != nil {
				t.Fatal("additional mailbox loss affected primary mailbox", err)
			}
			fresh := webhookSave(t, s, ctx, additional, app)
			if fresh.ID == sub.ID {
				t.Fatal("new consent reused revoked subscription identity")
			}
		})
	}
}
