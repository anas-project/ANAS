package ledger

// TEST_CASES: BOOK-T-003

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run only against an explicitly supplied disposable test database. Every run
// creates and cleans its own schema; no production/default database is allowed.
func testStore(t *testing.T) *Store {
	t.Helper()
	path := os.Getenv("BOOKKEEPING_TEST_CONFIG")
	if path == "" {
		t.Skip("real PostgreSQL not configured: BOOKKEEPING_TEST_CONFIG")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Fatal("test configuration must be a private regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("test configuration unreadable")
	}
	var c struct {
		DatabaseURL string `json:"database_url"`
	}
	if json.Unmarshal(raw, &c) != nil {
		t.Fatal("invalid test configuration")
	}
	cfg, err := pgx.ParseConfig(c.DatabaseURL)
	if err != nil || !strings.HasPrefix(cfg.Database, "bookkeeping_test_") {
		t.Fatal("requires explicit bookkeeping_test_* database")
	}
	ctx := context.Background()
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal("test database unavailable")
	}
	name := "bk_test_" + NewID()
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close(ctx)
		t.Fatal("create isolated test schema failed")
	}
	t.Cleanup(func() {
		_, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE")
		admin.Close(ctx)
		if err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	poolConfig, err := pgxpool.ParseConfig(c.DatabaseURL)
	if err != nil {
		t.Fatal("invalid test pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("test pool unavailable")
	}
	s := &Store{pool: pool}
	t.Cleanup(s.Close)
	if err := s.migrate(ctx); err != nil {
		t.Fatal("test migration failed")
	}
	return s
}
func authenticated(t *testing.T, s *Store, subject string) (string, Session) {
	t.Helper()
	token, session, err := s.CreateSession(context.Background(), Authentication{Issuer: "https://iam.example", Subject: subject, SID: "sid-" + subject, IssuedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return token, session
}

func TestPostgresOwnershipAndRollback(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, a := authenticated(t, s, "person-a")
	_, b := authenticated(t, s, "person-b")
	x := fixture()
	x.Funds[1].Money.Amount = "9007199254740993.12345678901234567890123456789012"
	materials := map[string]bool{}
	for _, e := range x.Evidence {
		materials[e.MaterialID] = true
		for _, id := range e.AttachmentIDs {
			materials[id] = true
		}
	}
	for id := range materials {
		if err := s.RegisterMaterial(ctx, a.LedgerID, Material{ID: id, Origin: "upload", Name: "synthetic.txt", MediaType: "text/plain", SourceLocator: "upload:" + id}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.Save(ctx, a.LedgerID, x, 0)
	if err != nil || v != 1 {
		t.Fatal(v, err)
	}
	y, err := s.Get(ctx, a.LedgerID, x.ID)
	if err != nil || len(y.Funds) != 3 || len(y.Evidence) != 2 {
		t.Fatal("read-back lost fund/evidence", err)
	}
	for _, expected := range x.Evidence {
		found := false
		for _, actual := range y.Evidence {
			if actual.ID != expected.ID {
				continue
			}
			// JSONB may reorder whitespace, so compare decoded values.
			for name, raw := range expected.Fields {
				var a, b any
				if json.Unmarshal(raw, &a) != nil || json.Unmarshal(actual.Fields[name], &b) != nil || !reflect.DeepEqual(a, b) {
					t.Fatal("structured value changed")
				}
			}
			if actual.Category != expected.Category || len(actual.AttachmentIDs) != len(expected.AttachmentIDs) {
				t.Fatal("source structure changed")
			}
			found = true
		}
		if !found {
			t.Fatal("evidence missing")
		}
	}
	for _, expected := range x.Funds {
		for _, actual := range y.Funds {
			if actual.ID == expected.ID && actual.Money != expected.Money {
				t.Fatal("decimal amount changed")
			}
		}
	}
	if _, err = s.Get(ctx, b.LedgerID, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-user read accepted", err)
	}
	if list, err := s.List(ctx, b.LedgerID, 100); err != nil || len(list) != 0 {
		t.Fatal("cross-user list leak", err)
	}
	if _, err = s.Material(ctx, b.LedgerID, x.Evidence[0].MaterialID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-user material read", err)
	}
	if _, err = s.Save(ctx, b.LedgerID, x, 0); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-user reference accepted", err)
	}
	if _, err = s.Get(ctx, b.LedgerID, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("failed write left a transaction")
	}
	x.Description = "must roll back"
	x.Evidence[0].MaterialID = NewID()
	if _, err = s.Save(ctx, a.LedgerID, x, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal("missing reference accepted", err)
	}
	z, err := s.Get(ctx, a.LedgerID, x.ID)
	if err != nil || z.Description == x.Description || z.Version != 1 || len(z.Evidence) != 2 {
		t.Fatal("failed write damaged original", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Save(ctx, a.LedgerID, y, 1); results <- err }()
	}
	wg.Wait()
	close(results)
	passed, conflict := 0, 0
	for err := range results {
		if err == nil {
			passed++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if passed != 1 || conflict != 1 {
		t.Fatalf("concurrent write results %d/%d", passed, conflict)
	}
}
func TestPostgresLoginFlowsAndRevocation(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	f, err := s.BeginFlow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConsumeFlow(ctx, f.State, Secret()); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("wrong browser accepted", err)
	}
	if got, err := s.ConsumeFlow(ctx, f.State, f.Browser); err != nil || got.Verifier != f.Verifier || got.Nonce != f.Nonce {
		t.Fatal("flow data lost", err)
	}
	if _, err = s.ConsumeFlow(ctx, f.State, f.Browser); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("flow replay accepted")
	}
	token, a := authenticated(t, s, "person-a")
	other, b := authenticated(t, s, "person-b")
	_, again := authenticated(t, s, "person-a")
	if a.LedgerID != again.LedgerID || a.LedgerID == b.LedgerID {
		t.Fatal("identity mapping not stable")
	}
	if _, current, err := s.CreateSession(ctx, Authentication{Issuer: "https://different.example", Subject: "person-a", IssuedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)}); err != nil || current.LedgerID == a.LedgerID {
		t.Fatal("issuer identities conflated", err)
	}
	l := Logout{Issuer: a.Issuer, JTI: NewID(), Subject: a.Subject, SID: "sid-person-a", IssuedAt: time.Now()}
	if err = s.ApplyLogout(ctx, l); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CurrentSession(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("revoked session usable")
	}
	if _, err = s.CurrentSession(ctx, other); err != nil {
		t.Fatal("other person revoked", err)
	}
	if err = s.ApplyLogout(ctx, l); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("logout replay accepted")
	}
	if _, _, err = s.CreateSession(ctx, Authentication{Issuer: a.Issuer, Subject: a.Subject, SID: "sid-person-a", IssuedAt: l.IssuedAt.Add(-time.Second), Expires: time.Now().Add(time.Hour)}); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("late callback recreated revoked session", err)
	}
	if _, err = s.pool.Exec(ctx, `UPDATE bk_session SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, digest(other)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CurrentSession(ctx, other); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("expired session usable")
	}
}
func TestPostgresMigrationDrift(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE bk_schema SET checksum='changed'`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(ctx); err == nil {
		t.Fatal("schema drift accepted")
	}
}
