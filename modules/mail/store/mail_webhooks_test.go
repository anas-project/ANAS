// TEST_CASES: MAILACCESS-T-004, MAILACCESS-T-007
package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const webhookTestDomain = "ldap-dn:dc=example,dc=test"

func webhookTestDeclaration(instance string) WebhookDeclaration {
	return WebhookDeclaration{InstanceKey: instance, DisplayName: "Test receiver", IdentityDomain: webhookTestDomain, WebhookURI: "https://receiver.example.test/webhooks/mail", ConfigurationEntryURI: "https://receiver.example.test/settings/mail", EventVersion: "anas.mail.event/v1", DeliveryModes: []string{"notification", "body"}, Interfaces: []string{"message_content", "attachments", "raw_mime", "pagination"}, RequiredInterfaces: []string{}, SupportsHistory: true}
}
func webhookFixture(t *testing.T) (Store, context.Context, MailboxGrant, string, WebhookRegistration) {
	t.Helper()
	s, ctx, g, cookie := credentialFixture(t)
	a, err := s.RegisterWebhookApplication(ctx, webhookTestDeclaration("webhook/"+g.MailboxID))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM mail.webhook_subscription WHERE application_id=$1`, `DELETE FROM mail.webhook_binding WHERE application_id=$1`, `DELETE FROM mail.webhook_link WHERE application_id=$1`, `DELETE FROM mail.webhook_application WHERE id=$1`} {
			if _, err := s.DB.ExecContext(context.Background(), q, a.Application.ID); err != nil {
				t.Error(err)
			}
		}
	})
	return s, ctx, g, cookie, a
}
func webhookRequest(g MailboxGrant, a WebhookRegistration) SaveWebhookSubscription {
	return SaveWebhookSubscription{ApplicationID: a.Application.ID, MailboxID: g.MailboxID, Configuration: WebhookConfiguration{DeliveryMode: "notification", AddressScope: "mailbox", History: "none"}}
}
func webhookLink(t *testing.T, s Store, ctx context.Context, g MailboxGrant, a WebhookRegistration) WebhookLink {
	t.Helper()
	link, err := s.CreateWebhookLink(ctx, a.Application.ID, a.Secret, webhookTestDomain, g.OwnerAnchor, strings.Repeat("s", 43))
	if err != nil {
		t.Fatal(err)
	}
	return link
}
func webhookSave(t *testing.T, s Store, ctx context.Context, g MailboxGrant, a WebhookRegistration) WebhookSubscription {
	t.Helper()
	link := webhookLink(t, s, ctx, g, a)
	out, state, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, link.Request, webhookRequest(g, a))
	if err != nil || state != strings.Repeat("s", 43) {
		t.Fatal("save", err)
	}
	return out
}
func TestWebhookValidation(t *testing.T) {
	d := webhookTestDeclaration("receiver/one")
	for name, change := range map[string]func(*WebhookDeclaration){
		"http":        func(d *WebhookDeclaration) { d.WebhookURI = "http://receiver.example.test/hook" },
		"destination": func(d *WebhookDeclaration) { d.WebhookURI = "https://other.example.test/hook" },
		"query":       func(d *WebhookDeclaration) { d.WebhookURI += "?secret=x" },
		"version":     func(d *WebhookDeclaration) { d.EventVersion = "unknown" },
		"mode":        func(d *WebhookDeclaration) { d.RequiredDeliveryMode = "raw" },
		"interface":   func(d *WebhookDeclaration) { d.RequiredInterfaces = []string{"imap"} },
		"domain":      func(d *WebhookDeclaration) { d.IdentityDomain = "email@example.test" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := d
			change(&bad)
			if _, err := (Store{}).RegisterWebhookApplication(t.Context(), bad); !errors.Is(err, ErrMailAPIDenied) {
				t.Fatal(err)
			}
		})
	}
	normalized, err := d.normalized()
	if err != nil {
		t.Fatal(err)
	}
	good := WebhookConfiguration{DeliveryMode: "notification", AddressScope: "mailbox", History: "none"}
	for name, change := range map[string]func(*WebhookConfiguration){
		"mode":             func(c *WebhookConfiguration) { c.DeliveryMode = "imap" },
		"interface":        func(c *WebhookConfiguration) { c.Interfaces = []string{"mailbox.read"} },
		"empty-filter":     func(c *WebhookConfiguration) { c.AddressScope = "addresses" },
		"ambiguous-filter": func(c *WebhookConfiguration) { c.Addresses = []string{"a@example.test"} },
		"history":          func(c *WebhookConfiguration) { c.History = "since" },
		"future": func(c *WebhookConfiguration) {
			v := time.Now().Add(time.Hour)
			c.History = "since"
			c.HistorySince = &v
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := good
			change(&bad)
			if _, err := bad.normalized(normalized); !errors.Is(err, ErrMailAPIDenied) {
				t.Fatal(err)
			}
		})
	}
	normalized.SupportsHistory = false
	good.History = "all"
	if _, err := good.normalized(normalized); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("unsupported history")
	}
}
func TestPostgreSQLWebhookRegistration(t *testing.T) {
	s, ctx, g, _, a := webhookFixture(t)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			out, err := s.RegisterWebhookApplication(ctx, a.Application.Declaration)
			if err != nil || out.Created || out.Secret != "" || out.Application.ID != a.Application.ID {
				t.Error("registration retry", err)
			}
		})
	}
	wg.Wait()
	subs, err := s.WebhookSubscriptions(ctx, webhookTestDomain, g.OwnerAnchor, "")
	if err != nil || len(subs) != 0 {
		t.Fatal("registration authorized mail", err)
	}
	apps, err := s.WebhookApplications(ctx, webhookTestDomain, g.OwnerAnchor)
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range apps {
		if app.ID == a.Application.ID && app.Bound {
			t.Fatal("registration bound person")
		}
	}
	changed := a.Application.Declaration
	changed.WebhookURI = "https://receiver.example.test/other"
	if _, err = s.RegisterWebhookApplication(ctx, changed); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("changed destination accepted", err)
	}
	if _, err = s.AuthenticateWebhookApplication(ctx, a.Application.ID, "map_"+strings.Repeat("a", 64)); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("legacy credential accepted", err)
	}
	link := webhookLink(t, s, ctx, g, a)
	rotated, err := s.RotateWebhookApplicationSecret(ctx, a.Application.ID)
	if err != nil || rotated.Secret == a.Secret {
		t.Fatal("rotation", err)
	}
	if _, err = s.AuthenticateWebhookApplication(ctx, a.Application.ID, a.Secret); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("old secret", err)
	}
	if _, err = s.WebhookLinkApplication(ctx, link.Request, webhookTestDomain, g.OwnerAnchor); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("old link survived rotation", err)
	}
	if err = s.RevokeWebhookApplication(ctx, a.Application.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterWebhookApplication(ctx, a.Application.Declaration); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("reinstall revived instance", err)
	}
}
func TestPostgreSQLWebhookBindingAndConsent(t *testing.T) {
	s, ctx, g, _, a := webhookFixture(t)
	_, _, other, _, otherApp := webhookFixture(t)
	req := webhookRequest(g, a)
	if _, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("same anchor alone authorized", err)
	}
	link := webhookLink(t, s, ctx, g, a)
	if _, err := s.WebhookLinkApplication(ctx, link.Request, webhookTestDomain, other.OwnerAnchor); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("wrong person", err)
	}
	if _, _, err := s.SaveWebhookSubscription(ctx, g, "ldap-dn:dc=other", link.Request, req); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("wrong domain", err)
	}
	wrong := req
	wrong.ApplicationID = otherApp.Application.ID
	if _, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, link.Request, wrong); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("wrong app", err)
	}
	wrong = req
	wrong.MailboxID = other.MailboxID
	if _, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, link.Request, wrong); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("wrong mailbox", err)
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			out, state, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, link.Request, req)
			if err == nil {
				successes.Add(1)
				if out.ProviderID != a.Application.ProviderID || out.OwnerAnchor != g.OwnerAnchor || out.Configuration.History != "none" || out.Version != 1 || state != strings.Repeat("s", 43) {
					t.Error("binding mismatch")
				}
			} else if !errors.Is(err, ErrMailAPIDenied) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("link consumed more than once", successes.Load())
	}
	if _, err := s.WebhookLinkApplication(ctx, link.Request, webhookTestDomain, g.OwnerAnchor); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("consumed link still valid", err)
	}
	subs, err := s.WebhookSubscriptions(ctx, webhookTestDomain, g.OwnerAnchor, otherApp.Application.ID)
	if err != nil || len(subs) != 0 {
		t.Fatal("app scope leak", err)
	}
	expired := webhookLink(t, s, ctx, g, a)
	hash, _ := protocolHash(expired.Request, "mwl_")
	if _, err = s.DB.ExecContext(ctx, `UPDATE mail.webhook_link SET expires_at=clock_timestamp()-interval '1 second' WHERE request_hash=$1`, hash); err != nil {
		t.Fatal(err)
	}
	if _, err = s.WebhookLinkApplication(ctx, expired.Request, webhookTestDomain, g.OwnerAnchor); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("expired link", err)
	}
}
func TestPostgreSQLWebhookConfigurationAndVersion(t *testing.T) {
	s, ctx, g, cookie, a := webhookFixture(t)
	sub := webhookSave(t, s, ctx, g, a)
	req := webhookRequest(g, a)
	req.ID = sub.ID
	req.Version = sub.Version
	req.Configuration.DeliveryMode = "body"
	req.Configuration.Interfaces = []string{"attachments", "raw_mime", "pagination"}
	req.Configuration.AddressScope = "addresses"
	req.Configuration.Addresses = []string{g.DefaultAddress}
	req.Configuration.History = "all"
	updated, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req)
	if err != nil || updated.Version != 2 || updated.Configuration.History != "all" || len(updated.Configuration.Interfaces) != 3 {
		t.Fatal("configuration update", err)
	}
	if _, _, err = s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("stale update", err)
	}
	req.Version = 2
	req.Configuration.Addresses = []string{"foreign@example.test"}
	if _, _, err = s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("foreign filter", err)
	}
	if err = s.RevokeWebhookSubscription(ctx, g.OwnerAnchor, sub.ID, 1); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("stale revoke", err)
	}
	if err = s.RevokeWebhookSubscription(ctx, g.OwnerAnchor, sub.ID, 2); err != nil {
		t.Fatal(err)
	}
	req.Configuration.Addresses = []string{g.DefaultAddress}
	req.Version = 3
	if _, _, err = s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("revoked subscription resurrected", err)
	}
	if _, err = s.Session(ctx, cookie); err != nil {
		t.Fatal("revocation ended webmail", err)
	}
	// Fresh consent creates a new subscription ID, never reuses a tombstone.
	req.ID = ""
	req.Version = 0
	fresh, _, err := s.SaveWebhookSubscription(ctx, g, webhookTestDomain, "", req)
	if err != nil || fresh.ID == sub.ID {
		t.Fatal("fresh subscription", err)
	}
	if err = s.RevokeSession(ctx, cookie); err != nil {
		t.Fatal(err)
	}
	subs, err := s.WebhookSubscriptions(ctx, webhookTestDomain, g.OwnerAnchor, a.Application.ID)
	if err != nil || len(subs) != 2 || subs[1].Revoked {
		t.Fatal("logout revoked subscription", err)
	}
}
func TestPostgreSQLWebhookRevocation(t *testing.T) {
	for _, reason := range []string{"person", "mailbox", "application"} {
		t.Run(reason, func(t *testing.T) {
			s, ctx, g, _, a := webhookFixture(t)
			sub := webhookSave(t, s, ctx, g, a)
			var err error
			switch reason {
			case "person":
				err = s.DenyPerson(ctx, g.OwnerAnchor)
				if err == nil {
					_, err = s.DB.ExecContext(ctx, `UPDATE mail.person SET directory_state='enabled' WHERE anchor=$1`, g.OwnerAnchor)
				}
			case "mailbox":
				_, err = s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state='disabled' WHERE id=$1`, g.MailboxID)
				if err == nil {
					_, err = s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state='active' WHERE id=$1`, g.MailboxID)
				}
			case "application":
				err = s.RevokeWebhookApplication(ctx, a.Application.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			subs, err := (Store{DB: s.DB}).WebhookSubscriptions(ctx, webhookTestDomain, g.OwnerAnchor, a.Application.ID)
			if err != nil || len(subs) != 1 || !subs[0].Revoked || subs[0].Version != sub.Version+1 {
				t.Fatal("revocation lost on recovery", err)
			}
		})
	}
}

// This fixture deliberately starts on a separate empty database. It freezes
// v27 checksums and verifies that upgrading never converts old grants to consent.
func TestPostgreSQLWebhookUpgradeFrom27(t *testing.T) {
	if os.Getenv("MAIL_WEBHOOK_UPGRADE_TEST") != "1" {
		t.Skip("requires a separate empty fixture database")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	var exists bool
	if db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&exists) != nil || exists {
		t.Fatal("fresh v27 fixture required")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 28 {
		t.Fatal("review v27 fixture")
	}
	for i, migration := range migrations[:27] {
		if _, err = tx.ExecContext(ctx, migration); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration VALUES($1,$2)`, i+1, migrationChecksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	owner, _ := mailboxID()
	box, err := s.EnsurePrimary(ctx, owner, "upgrade-webhook@example.test")
	if err != nil {
		t.Fatal(err)
	}
	app, err := s.RegisterAPIApplication(ctx, "upgrade/legacy", "Legacy", apiTestRedirect)
	if err != nil {
		t.Fatal(err)
	}
	grant, _ := mailboxID()
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.api_grant(id,application_id,owner_anchor,mailbox_id,authorization_epoch,scope) VALUES($1,$2,$3,$4,1,'mailbox.read')`, grant, app.Application.ID, owner, box.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if db.QueryRowContext(ctx, `SELECT count(*) FROM mail.webhook_subscription`).Scan(&count) != nil || count != 0 {
		t.Fatal("upgrade manufactured subscriptions")
	}
	if db.QueryRowContext(ctx, `SELECT count(*) FROM mail.api_grant WHERE id=$1 AND application_id=$2 AND owner_anchor=$3 AND mailbox_id=$4 AND scope='mailbox.read'`, grant, app.Application.ID, owner, box.ID).Scan(&count) != nil || count != 1 {
		t.Fatal("legacy grant changed")
	}
	after, err := s.EnsurePrimary(ctx, owner, "upgrade-webhook@example.test")
	if err != nil || after != box {
		t.Fatal("mailbox identity changed", err)
	}
}

func TestPostgreSQLWebhookManagedRegistration(t *testing.T) {
	s, ctx, g, _, _ := webhookFixture(t)
	id, _ := mailboxID()
	secret, _, _ := protocolSecret("mwa_")
	d := webhookTestDeclaration("anas/" + id)
	t.Cleanup(func() { s.DB.ExecContext(ctx, `DELETE FROM mail.webhook_application WHERE id=$1`, id) })
	first, err := s.EnsureWebhookApplication(ctx, d, id, secret)
	if err != nil || !first.Created || first.Secret != "" || first.Application.ID != id {
		t.Fatal("ensure", err)
	}
	again, err := s.EnsureWebhookApplication(ctx, d, id, secret)
	if err != nil || again.Created || again.Secret != "" {
		t.Fatal("retry", err)
	}
	if apps, err := s.WebhookApplications(ctx, webhookTestDomain, g.OwnerAnchor); err != nil {
		t.Fatal(err)
	} else {
		for _, a := range apps {
			if a.ID == id && a.Bound {
				t.Fatal("registration granted consent")
			}
		}
	}
	wrong, _, _ := protocolSecret("mwa_")
	if _, err = s.EnsureWebhookApplication(ctx, d, id, wrong); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("replaced credential", err)
	}
	changed := d
	changed.WebhookURI = "https://receiver.example.test/changed"
	if _, err = s.EnsureWebhookApplication(ctx, changed, id, secret); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("changed destination", err)
	}
	if err = s.RevokeWebhookApplication(ctx, id); err != nil {
		t.Fatal(err)
	}
	if a, err := s.InspectManagedWebhookApplication(ctx, d, id, secret); err != nil || !a.Revoked {
		t.Fatal("revoked inspect", err)
	}
	if _, err = s.EnsureWebhookApplication(ctx, d, id, secret); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("revived", err)
	}
	if _, err = s.InspectManagedWebhookApplication(ctx, d, id, wrong); err == nil {
		t.Fatal("wrong credential inspected")
	}
}
