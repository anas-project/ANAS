// TEST_CASES: MAILACCESS-T-001, MAILACCESS-T-002
package store

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const apiTestRedirect = "https://bookkeeping.example.test/mail/callback"

var apiTestVerifier = strings.Repeat("a", 43)

func apiTestChallenge() string {
	sum := sha256.Sum256([]byte(apiTestVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
func apiFixture(t *testing.T) (Store, context.Context, MailboxGrant, string, APIRegistration) {
	t.Helper()
	s, ctx, g, cookie := credentialFixture(t)
	app, err := s.RegisterAPIApplication(ctx, "test/"+g.MailboxID, "Bookkeeping", apiTestRedirect)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM mail.api_code WHERE grant_id IN(SELECT id FROM mail.api_grant WHERE owner_anchor=$1)`, `DELETE FROM mail.api_token WHERE grant_id IN(SELECT id FROM mail.api_grant WHERE owner_anchor=$1)`, `DELETE FROM mail.api_grant WHERE owner_anchor=$1`, `DELETE FROM mail.api_application WHERE instance_key LIKE '%' || $1 || '%'`} {
			var err error
			if strings.Contains(q, "instance_key") {
				_, err = s.DB.ExecContext(context.Background(), q, g.MailboxID)
			} else {
				_, err = s.DB.ExecContext(context.Background(), q, g.OwnerAnchor)
			}
			if err != nil {
				t.Error(err)
			}
		}
	})
	return s, ctx, g, cookie, app
}
func apiAuthorize(t *testing.T, s Store, ctx context.Context, g MailboxGrant, app APIRegistration) APIToken {
	t.Helper()
	code, err := s.AuthorizeAPIApplication(ctx, g, app.Application.ID, apiTestRedirect, apiTestChallenge())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.ExchangeAPICode(ctx, app.Application.ID, app.Secret, code.Code, apiTestRedirect, apiTestVerifier)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
func TestMailAPIRejectsMalformedInputBeforeDatabase(t *testing.T) {
	s := Store{}
	for _, value := range []string{"", "https://app.example.test", "http://app.example.test/cb", "https://a@b.test/cb", "https://a.test/cb?x=1", "https://a.test/cb#x"} {
		if _, err := s.RegisterAPIApplication(t.Context(), "app", "App", value); !errors.Is(err, ErrMailAPIDenied) {
			t.Fatal("invalid redirect reached database", err)
		}
	}
	for _, secret := range []string{"", "map_" + strings.Repeat("a", 64), "acc_" + strings.Repeat("a", 64)} {
		if _, err := s.CheckAPIToken(t.Context(), secret); !errors.Is(err, ErrMailAPIDenied) {
			t.Fatal("cross-purpose secret accepted", err)
		}
	}
}
func TestPostgreSQLMailAPIRegistration(t *testing.T) {
	s, ctx, g, _, app := apiFixture(t)
	if !app.Created || app.Secret == "" {
		t.Fatal("initial secret missing")
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			a, err := s.RegisterAPIApplication(ctx, app.Application.InstanceKey, "Bookkeeping", apiTestRedirect)
			if err != nil || a.Created || a.Secret != "" || a.Application.ID != app.Application.ID {
				t.Error("registration not idempotent", err)
			}
		})
	}
	wg.Wait()
	grants, err := s.APIGrants(ctx, g.OwnerAnchor)
	if err != nil || len(grants) != 0 {
		t.Fatal("registration granted mailbox access", err)
	}
	if _, err = s.RegisterAPIApplication(ctx, app.Application.InstanceKey, "Changed", apiTestRedirect); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("retry changed registration", err)
	}
	if err = s.RevokeAPIApplication(ctx, app.Application.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterAPIApplication(ctx, app.Application.InstanceKey, "Bookkeeping", apiTestRedirect); !errors.Is(err, ErrMailAPIConflict) {
		t.Fatal("reinstall revived app", err)
	}
}
func TestPostgreSQLMailAPICodeBindingAndConcurrentExchange(t *testing.T) {
	s, ctx, g, _, app := apiFixture(t)
	_, _, otherGrant, _, otherApp := apiFixture(t)
	code, err := s.AuthorizeAPIApplication(ctx, g, app.Application.ID, apiTestRedirect, apiTestChallenge())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ app, secret, redirect, verifier string }{
		{otherApp.Application.ID, otherApp.Secret, apiTestRedirect, apiTestVerifier},
		{app.Application.ID, "map_" + strings.Repeat("b", 64), apiTestRedirect, apiTestVerifier},
		{app.Application.ID, app.Secret, "https://bookkeeping.example.test/other", apiTestVerifier},
		{app.Application.ID, app.Secret, apiTestRedirect, strings.Repeat("b", 43)},
	} {
		if _, err = s.ExchangeAPICode(ctx, bad.app, bad.secret, code.Code, bad.redirect, bad.verifier); !errors.Is(err, ErrMailAPIDenied) {
			t.Fatal("binding bypass", err)
		}
	}
	var passed atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := s.ExchangeAPICode(ctx, app.Application.ID, app.Secret, code.Code, apiTestRedirect, apiTestVerifier)
			if err == nil {
				passed.Add(1)
			} else if !errors.Is(err, ErrMailAPIDenied) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if passed.Load() != 1 {
		t.Fatal("code did not have one winner", passed.Load())
	}
	for _, mutate := range []func(*MailboxGrant){
		func(v *MailboxGrant) { v.OwnerAnchor = otherGrant.OwnerAnchor }, func(v *MailboxGrant) { v.MailboxID = otherGrant.MailboxID }, func(v *MailboxGrant) { v.SessionID = otherGrant.SessionID }, func(v *MailboxGrant) { v.AuthorizationEpoch++ }, func(v *MailboxGrant) { v.Issuer = "https://foreign.example.test" },
	} {
		bad := g
		mutate(&bad)
		if _, err = s.AuthorizeAPIApplication(ctx, bad, app.Application.ID, apiTestRedirect, apiTestChallenge()); !errors.Is(err, ErrMailAPIDenied) {
			t.Fatal("identity or mailbox substitution accepted", err)
		}
	}
	if _, err = s.IssueAPIToken(ctx, app.Application.ID, app.Secret, g.MailboxID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("ungranted box accepted", err)
	}
}
func TestPostgreSQLMailAPILongTermAndSelectiveRevocation(t *testing.T) {
	s, ctx, g, cookie, app := apiFixture(t)
	token := apiAuthorize(t, s, ctx, g, app)
	app2, err := s.RegisterAPIApplication(ctx, "second/"+g.MailboxID, "Second", apiTestRedirect)
	if err != nil {
		t.Fatal(err)
	}
	token2 := apiAuthorize(t, s, ctx, g, app2)
	normal, err := s.IssueCredentials(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevokeAPIGrant(ctx, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", token.Grant.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("foreign revoke accepted", err)
	}
	if err = s.RevokeAPIGrant(ctx, g.OwnerAnchor, token.Grant.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CheckAPIToken(ctx, token.AccessToken); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked access survived", err)
	}
	if _, err = s.IssueAPIToken(ctx, app.Application.ID, app.Secret, token.Grant.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("revoked grant renewed", err)
	}
	if _, err = s.CheckAPIToken(ctx, token2.AccessToken); err != nil {
		t.Fatal("other app revoked", err)
	}
	if _, err = s.IntrospectCredential(ctx, normal.AccessToken, "imap"); err != nil {
		t.Fatal("normal Webmail affected", err)
	}
	if err = s.RevokeSession(ctx, cookie); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	restarted := Store{DB: s.DB}
	if _, err = restarted.CheckAPIToken(ctx, token2.AccessToken); err != nil {
		t.Fatal("logout or service restart revoked long-term grant", err)
	}
	if _, err = restarted.IssueAPIToken(ctx, app2.Application.ID, app2.Secret, token2.Grant.ID); err != nil {
		t.Fatal("long-term grant cannot renew", err)
	}
}
func TestPostgreSQLMailAPIRevocationDoesNotResurrect(t *testing.T) {
	for _, reason := range []string{"person", "mailbox", "application"} {
		t.Run(reason, func(t *testing.T) {
			s, ctx, g, _, app := apiFixture(t)
			tok := apiAuthorize(t, s, ctx, g, app)
			switch reason {
			case "person":
				if err := s.DenyPerson(ctx, g.OwnerAnchor); err != nil {
					t.Fatal(err)
				}
				if _, err := s.DB.ExecContext(ctx, `UPDATE mail.person SET directory_state='enabled' WHERE anchor=$1`, g.OwnerAnchor); err != nil {
					t.Fatal(err)
				}
			case "mailbox":
				if _, err := s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state='disabled' WHERE id=$1`, g.MailboxID); err != nil {
					t.Fatal(err)
				}
				if _, err := s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET state='active' WHERE id=$1`, g.MailboxID); err != nil {
					t.Fatal(err)
				}
			case "application":
				if err := s.RevokeAPIApplication(ctx, app.Application.ID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.CheckAPIToken(ctx, tok.AccessToken); !errors.Is(err, ErrMailAPIDenied) {
				t.Fatal("old token resurrected", err)
			}
			if _, err := s.IssueAPIToken(ctx, app.Application.ID, app.Secret, tok.Grant.ID); !errors.Is(err, ErrMailAPIDenied) {
				t.Fatal("old grant resurrected", err)
			}
		})
	}
}
func TestPostgreSQLMailAPIExpiryAndProtocolSeparation(t *testing.T) {
	s, ctx, g, _, app := apiFixture(t)
	tok := apiAuthorize(t, s, ctx, g, app)
	if tok.Expires.After(time.Now().Add(301*time.Second)) || tok.Grant.Scope != "mailbox.read" {
		t.Fatal("bad token lifetime or scope")
	}
	for _, protocol := range []string{"imap", "smtp"} {
		for _, secret := range []string{app.Secret, tok.AccessToken} {
			if _, err := s.IntrospectCredential(ctx, secret, protocol); !errors.Is(err, ErrCredentialDenied) {
				t.Fatal("API secret accepted as protocol credential", err)
			}
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE mail.api_token SET expires_at=clock_timestamp()-interval '1 second' WHERE grant_id=$1`, tok.Grant.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckAPIToken(ctx, tok.AccessToken); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("expired token accepted", err)
	}
	code, err := s.AuthorizeAPIApplication(ctx, g, app.Application.ID, apiTestRedirect, apiTestChallenge())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE mail.api_code SET expires_at=clock_timestamp()-interval '1 second' WHERE grant_id=$1`, tok.Grant.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExchangeAPICode(ctx, app.Application.ID, app.Secret, code.Code, apiTestRedirect, apiTestVerifier); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("expired code accepted", err)
	}
	var leaked bool
	if err = s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.api_application WHERE secret_hash=convert_to($1,'UTF8')) OR EXISTS(SELECT 1 FROM mail.api_token WHERE token_hash=convert_to($2,'UTF8'))`, app.Secret, tok.AccessToken).Scan(&leaked); err != nil || leaked {
		t.Fatal("plaintext secret persisted", err)
	}
}

func TestPostgreSQLMailAPIProjectionUpdateRetainsConsent(t *testing.T) {
	s, ctx, g, _, app := apiFixture(t)
	tok := apiAuthorize(t, s, ctx, g, app)
	current, err := s.MailboxProjection(ctx, g.MailboxID)
	if err != nil {
		t.Fatal(err)
	}
	resource := current.Resource
	resource.Version, _ = mailboxID()
	resource.OperationID = resource.Version
	resource.Addresses = append(resource.Addresses, resource.Addresses[0])
	alias := &resource.Addresses[len(resource.Addresses)-1]
	alias.Address = "new-" + resource.DefaultAddress
	alias.Kind = "alias"
	alias.Version = resource.Version
	alias.OperationID = resource.OperationID
	next, err := s.StageMailbox(ctx, resource, current.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueAPIToken(ctx, app.Application.ID, app.Secret, tok.Grant.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("unconfirmed projection admitted", err)
	}
	if _, err = s.ConfirmMailbox(ctx, g.MailboxID, next.Revision, next.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CheckAPIToken(ctx, tok.AccessToken); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("stale token retained config version", err)
	}
	fresh, err := s.IssueAPIToken(ctx, app.Application.ID, app.Secret, tok.Grant.ID)
	if err != nil || fresh.Grant.ID != tok.Grant.ID || fresh.Grant.Epoch == tok.Grant.Epoch {
		t.Fatal("ordinary config change destroyed long-term consent", err)
	}
	rotated, err := s.RotateAPIApplicationSecret(ctx, app.Application.ID)
	if err != nil || rotated.Secret == app.Secret {
		t.Fatal("rotation failed", err)
	}
	if _, err = s.CheckAPIToken(ctx, fresh.AccessToken); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("rotation retained old token", err)
	}
	if _, err = s.IssueAPIToken(ctx, app.Application.ID, app.Secret, tok.Grant.ID); !errors.Is(err, ErrMailAPIDenied) {
		t.Fatal("old app secret survived", err)
	}
	if _, err = s.IssueAPIToken(ctx, app.Application.ID, rotated.Secret, tok.Grant.ID); err != nil {
		t.Fatal("rotation lost user grant", err)
	}
}

func TestPostgreSQLMailAPIUpgradeFromV26(t *testing.T) {
	if os.Getenv("MAIL_API_UPGRADE") != "1" {
		t.Skip("requires separate fresh v26 fixture")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	var exists bool
	if db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&exists) != nil || exists {
		t.Fatal("fresh isolated v26 fixture required")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if len(migrations) < 39 {
		t.Fatal("review version-26 fixture")
	}
	for i, migration := range migrations[:26] {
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
	before, err := s.EnsurePrimary(ctx, owner, "upgrade-api@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("repeat upgrade", err)
	}
	after, err := s.EnsurePrimary(ctx, owner, "upgrade-api@example.test")
	if err != nil || before != after {
		t.Fatal("upgrade changed mailbox identity", err)
	}
	var version, grants int
	if db.QueryRowContext(ctx, `SELECT max(version) FROM mail.schema_migration`).Scan(&version) != nil || version != len(migrations) {
		t.Fatal("current schema absent")
	}
	if db.QueryRowContext(ctx, `SELECT count(*) FROM mail.api_grant`).Scan(&grants) != nil || grants != 0 {
		t.Fatal("upgrade manufactured consent")
	}
}
