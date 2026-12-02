// TEST_CASES: MAILMOD-T-102
package store

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestPostgreSQLIngressRetryUpgradeFromV29(t *testing.T) {
	if os.Getenv("MAIL_INGRESS_RETRY_UPGRADE") != "1" {
		t.Skip("requires a fresh isolated v29 database")
	}
	db, ctx := testDatabase(t)
	var existing bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&existing); err != nil || existing {
		t.Fatal("fresh isolated database required", err)
	}
	if len(migrations) < 39 {
		t.Fatal("review v29 retry upgrade fixture")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range migrations[:29] {
		if _, err = tx.ExecContext(ctx, migration); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, i+1, migrationChecksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	lease, _ := mailboxID()
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err = tx.ExecContext(ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_success,last_error,updated_at)
 VALUES($1,$2,'legacy-cursor',12,$3,$4,$5,'source-unavailable',$6)`, source, generation, lease, now.Add(90*time.Second), now.Add(-5*time.Minute), now.Add(-3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var before string
	if err = tx.QueryRowContext(ctx, `SELECT to_jsonb(p)::text FROM mail.ingress_poll p WHERE source_id=$1`, source).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("v29 upgrade", err)
	}
	var after string
	if err = db.QueryRowContext(ctx, `SELECT (to_jsonb(p)-ARRAY['failure_count','last_attempt','next_poll','retry_after','last_interval_seconds'])::text FROM mail.ingress_poll p WHERE source_id=$1`, source).Scan(&after); err != nil || before != after {
		t.Fatal("upgrade changed legacy poll/cursor/lease/error fields", err)
	}
	var defaults bool
	if err = db.QueryRowContext(ctx, `SELECT failure_count=0 AND last_attempt IS NULL AND next_poll IS NULL AND retry_after IS NULL AND last_interval_seconds IS NULL FROM mail.ingress_poll WHERE source_id=$1`, source).Scan(&defaults); err != nil || !defaults {
		t.Fatal("upgrade invented retry history", err)
	}
	if _, err = s.ClaimIngressPoll(ctx, source, generation); !errors.Is(err, ErrIngressChanged) {
		t.Fatal("upgrade released an active legacy lease", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_poll SET lease_until=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	p, err := s.ClaimIngressPoll(ctx, source, generation)
	if err != nil || p.Cursor != "legacy-cursor" || p.RouteRevision != 12 || p.Lease == lease || p.Failures != 0 {
		t.Fatal("expired legacy lease did not safely resume", err)
	}
	if err = s.ReleaseIngressPoll(ctx, p, "source-unavailable"); err != nil {
		t.Fatal(err)
	}
	status, err := s.IngressSummary(ctx, source, generation)
	if err != nil || status.FailureCount != 1 || status.NextPoll == nil || status.LastPoll == nil || !status.LastPoll.Equal(now.Add(-5*time.Minute)) {
		t.Fatal("upgraded poll lost old success or new backoff", err)
	}
	if err = db.QueryRowContext(ctx, `SELECT to_jsonb(p)::text FROM mail.ingress_poll p WHERE source_id=$1`, source).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("repeat v29 upgrade", err)
	}
	if err = db.QueryRowContext(ctx, `SELECT to_jsonb(p)::text FROM mail.ingress_poll p WHERE source_id=$1`, source).Scan(&after); err != nil || before != after {
		t.Fatal("repeat migration changed retry state", err)
	}
}
