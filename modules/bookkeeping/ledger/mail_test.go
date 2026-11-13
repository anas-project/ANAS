// TEST_CASES: BOOK-T-008
package ledger

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPostgresMailBinding(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	token, a := authenticated(t, s, mailTestID())
	other, _ := authenticated(t, s, mailTestID())
	b := MailBinding{ProviderID: mailTestID(), ApplicationID: mailTestID(), IdentityDomain: "ldap-dn:dc=example,dc=test", OwnerAnchor: a.Subject}
	state, err := s.BeginMailFlow(ctx, token, b)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteMailFlow(ctx, other, state, b); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("account switch", err)
	}
	for _, bad := range []MailBinding{{mailTestID(), b.ApplicationID, b.IdentityDomain, b.OwnerAnchor}, {b.ProviderID, mailTestID(), b.IdentityDomain, b.OwnerAnchor}, {b.ProviderID, b.ApplicationID, "ldap-dn:dc=other", b.OwnerAnchor}, {b.ProviderID, b.ApplicationID, b.IdentityDomain, mailTestID()}} {
		if err = s.CompleteMailFlow(ctx, token, state, bad); !errors.Is(err, ErrUnauthorized) {
			t.Fatal("identity mismatch", err)
		}
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.CompleteMailFlow(ctx, token, state, b) == nil {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("callback was not one-use", accepted.Load())
	}
	var owner string
	if err = s.pool.QueryRow(ctx, `SELECT ledger_id FROM bk_mail_binding WHERE provider_id=$1`, b.ProviderID).Scan(&owner); err != nil || owner != a.LedgerID {
		t.Fatal("wrong ledger binding", err)
	}
	expired, _ := s.BeginMailFlow(ctx, token, b)
	s.pool.Exec(ctx, `UPDATE bk_mail_flow SET expires_at=now()-interval '1 second'`)
	if s.CompleteMailFlow(ctx, token, expired, b) == nil {
		t.Fatal("expired state accepted")
	}
	pending, _ := s.BeginMailFlow(ctx, token, b)
	if err = s.RevokeSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	if s.CompleteMailFlow(ctx, token, pending, b) == nil {
		t.Fatal("logout retained pending binding")
	}
}
func TestPostgresMailMigration(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	token, a := authenticated(t, s, mailTestID())
	if _, err := s.pool.Exec(ctx, `DROP TABLE bk_mail_inbox,bk_mail_source,bk_mail_progress,bk_mail_flow,bk_mail_binding; DELETE FROM bk_schema WHERE version>=3`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := s.CurrentSession(ctx, token); err != nil || got.LedgerID != a.LedgerID {
		t.Fatal("upgrade changed existing session", err)
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatal("repeat migration", err)
	}
}

func mailTestID() string {
	s := NewID()
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
