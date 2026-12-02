// TEST_CASES: MAILMOD-T-106, MAILMOD-T-107
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var legacyIngressMigrationChecksums = []string{
	"17e72354a801bd8b1ed0539243ea1a849490703a5e8cfcec1b0cfa54d67f3b2b", // schema.sql
	"10ee5657b1d1f236cd1195913c6988ceb954539436b633c48dd84c03c6f183a2", // sessions.sql
	"13bf022c0dcccf7fada4b7f9ea840e3b8a230ce2f74cdcf5ea012594d2be902f", // login_flows.sql
	"9fb7e09e939bb6914e9d18098f1d6ee789b8e7e49907503aa7ed0e6efad516ab", // iam_logout.sql
	"1d8808be55afbf05b49360ce78d0b483cdf20a9fcb73f8d42d0de921d5365c1a", // webmail_handoffs.sql
	"7681cf86c5a8935eac68b9c3347984cf503ea7d24f23b5837426f8cabff88025", // mailbox_projection.sql
	"a1846af00f4788fab6525ed6297f30ee923da021e725e20ed95432cb5556c025", // protocol_credentials.sql
	"f256ad484da21bdc49705f0e0e729f0879130eb0e5d0c5b3813afe0e70c7cf37", // submissions.sql
	"8faae7b76bee1e3f19b18c5dcd4acf8ba6d141acd41ac662fb9b4558fbba7e84", // revocation_tasks.sql
	"9c45a3a727a0b8a9a16849aff19f4f388a2bf802363886f031e3b3ff301ff993", // submission_identity.sql
	"2f3b5b71bb0514eb8c668f4396a79df764d7fa1019869933bdac365c6e237d49", // logout_flows.sql
	"6ce3d83fbb87f18a4964355a9227a0b8ecf7e87969947e292a2fd6c8c95f617a", // directory_cursor.sql
	"b089d4e61cfbcc35e4a0b521ea99ac0e4e157c4576eb130e3586e2657bc8c28e", // company.sql
	"18354ebc0999df97d24b58de32e3b327ed50062a6378bfa80bed1d873a4e9d7a", // admission_groups.sql
	"040a3af7616efd2334ec1987f597b73cb027697dd791df8640e72d7b85e74935", // runtime_start.sql
	"6e68430a29a9b46a663c532644d91d556fe7f85790e933e822d3607f22fbf984", // setup.sql
	"3f408a6d6e88422b68a98adfc56d822961ea6042ead01ffc5ab287ebf865ff37", // ingress.sql
	"b69709ca90d3793073af5a60c41a1711e7d0e2191d974de1b626498d6177618a", // ingress_notifications.sql
	"1edf5353a92c6ef9745d6e4c218c6a0576dc83ca5903bdec0fad000a06eb56be", // ingress_routes.sql
	"1caf1bbc4b2deabda0e9b82ea9c74e410a24f16211960daa3a384db6160bb2b9", // cloudflare_rules.sql
	"feb20e9f3c5382e4dcdc3d056cd9debbc12037879e15ad28580533f2e7092edf", // ingress_reservations.sql
	"831ec8e776ce0a2fa1951c921bfd3a1408aaf41f5562059e2860c201f88d9056", // address_transfer.sql
	"f8a338568176edb6ab153476cd457e45c90db61953f10bd547c035fd98078133", // forward_destinations.sql
	"7fc9dd3cd307769fa131788209210944893a4fcbb4dada64af659d85ad461676", // forward_rules.sql
	"8ab7157770cb715e55f35d2c1f6afff7fee7d9b204243986a400230cb22a1601", // submission_request.sql
	"c0551ed435f7408c8e7643448a674abf8c7e72e1b8240b6793d62ff063461ca6", // address_audit.sql
	"155ae691a23482120f220ed33184be38ad8d97614eaaff234be111f978b21ebc", // mail_api.sql
	"803153da2cbf6b425575c80230c29d219556dd1e6fb06d36731f12424c78c366", // mail_webhooks.sql
	"cbc363aff50814ebcd1d3e729f42870735b73afcc10ffa710f21692fb3849364", // mail_delivery.sql
	"ef2c8f335f8222e5d0c56b6f6e99f539705968ef41efcd0c1ee03f535202693b", // ingress_poll_backoff.sql
}

func TestIngressObservationAppendOnlyMigrationAndSafeInput(t *testing.T) {
	if len(migrations) < 31 || migrations[30] != ingressObservationSchema {
		t.Fatal("history must be migration31")
	}
	for i, want := range legacyIngressMigrationChecksums {
		if migrationChecksum(migrations[i]) != want {
			t.Fatal("an existing migration changed", i+1)
		}
	}
	for _, filter := range []IngressHistoryFilter{
		{Limit: 0}, {Limit: 101}, {Limit: 25, SourceID: "private-untrusted-id"}, {Limit: 25, Generation: "11111111-1111-4111-8111-111111111111"},
		{Limit: 25, Before: "01"}, {Limit: 25, Before: "-1"}, {Limit: 25, Before: "9223372036854775808"},
	} {
		if _, err := (Store{}).IngressHistory(t.Context(), filter); !errors.Is(err, ErrIngressChanged) {
			t.Fatal("invalid query reached database")
		}
	}
	now := time.Now().UTC()
	for _, detail := range []IngressFailureDetails{
		{}, {Reason: "private-untrusted-reason", OccurredAt: &now}, {Reason: "retention-window-elapsed"},
	} {
		reason, at := ingressObservationReason(detail, now)
		if reason != "unknown" || at != nil {
			t.Fatal("unknown history reason invented")
		}
	}
}

func observationHistory(t *testing.T, s Store, ctx context.Context, source, generation string) []IngressHistoryEntry {
	t.Helper()
	page, err := s.IngressHistory(ctx, IngressHistoryFilter{SourceID: source, Generation: generation, Limit: 100})
	if err != nil || !page.PreMigrationHistoryUnknown || page.NextBefore != "" {
		t.Fatal("history query", err)
	}
	return page.Entries
}

func observationCleanup(t *testing.T, s Store, source string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, query := range []string{
			`DELETE FROM mail.ingress_observation WHERE source_id=$1`,
			`DELETE FROM mail.ingress_notice WHERE source_id=$1`,
			`DELETE FROM mail.ingress_message WHERE source_id=$1`,
			`DELETE FROM mail.ingress_binding WHERE source_id=$1`,
			`DELETE FROM mail.ingress_poll WHERE source_id=$1`,
		} {
			if _, err := s.DB.ExecContext(ctx, query, source); err != nil {
				t.Error("isolated history fixture cleanup", err)
				return
			}
		}
	})
}

func TestPostgreSQLIngressObservationStatusNoticeAndGenerationHistory(t *testing.T) {
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	older, _ := mailboxID()
	observationCleanup(t, s, source)
	early := time.Now().UTC()
	if err := s.RecordIngressStatus(ctx, source, generation, early, "source-authentication", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	// A delayed success begun before the failure cannot erase it.
	if err := s.RecordIngressStatus(ctx, source, generation, early, "", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	entries := observationHistory(t, s, ctx, source, generation)
	if len(entries) != 1 || entries[0].RecoveredAt != nil || entries[0].Category != "source-authentication" {
		t.Fatal("late status success erased a newer fault")
	}
	if err := s.RecordIngressStatus(ctx, source, older, time.Now(), "source-missing", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordIngressStatus(ctx, source, generation, time.Now(), "", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	current := observationHistory(t, s, ctx, source, generation)
	previous := observationHistory(t, s, ctx, source, older)
	if len(current) != 1 || current[0].RecoveredAt == nil || len(previous) != 1 || previous[0].RecoveredAt != nil {
		t.Fatal("source generation recovery scope differs")
	}
	until := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	if err := s.DeferIngressSource(ctx, source, generation, until); err != nil {
		t.Fatal(err)
	}
	if err := s.DeferIngressSource(ctx, source, generation, until); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordIngressStatus(ctx, source, generation, time.Now(), "source-rate-limited", IngressFailureDetails{LocalRetryWait: true}); err != nil {
		t.Fatal(err)
	}
	entries = observationHistory(t, s, ctx, source, generation)
	if len(entries) != 2 || entries[0].Stage != "retry-deadline" || entries[0].Observations != 1 || entries[0].RetryUntil == nil || !entries[0].RetryUntil.Equal(until) {
		t.Fatal("same deadline/local wait became another remote rejection")
	}
	// This fixture tests ledger ordering, not elapsed-time scheduling; T011 is separate.
	if _, err := db.ExecContext(ctx, `UPDATE mail.ingress_poll SET retry_after=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	poll, err := s.ClaimIngressPoll(ctx, source, generation)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseIngressPoll(ctx, poll, "source-unavailable"); err != nil {
		t.Fatal(err)
	}
	before := observationHistory(t, s, ctx, source, generation)
	if err = s.ReleaseIngressPoll(ctx, poll, ""); !errors.Is(err, ErrIngressChanged) {
		t.Fatal("released lease wrote a recovery")
	}
	if !reflect.DeepEqual(before, observationHistory(t, s, ctx, source, generation)) {
		t.Fatal("stale lease modified history")
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_poll SET next_poll=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	poll, err = s.ClaimIngressPoll(ctx, source, generation)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseIngressPoll(ctx, poll, ""); err != nil {
		t.Fatal(err)
	}
	for _, entry := range observationHistory(t, s, ctx, source, generation) {
		if (entry.Stage == "list" || entry.Stage == "retry-deadline") && entry.RecoveredAt == nil {
			t.Fatal("real successful poll did not reconcile its earlier observations")
		}
	}
	noticeID, _ := mailboxID()
	target, _ := mailboxID()
	notice := IngressNotice{SourceID: source, Generation: generation, ID: noticeID, MessageID: "notice-one", MailboxID: target, BodySHA256: strings.Repeat("a", 64)}
	if err = s.RecordIngressNotice(ctx, notice); err != nil {
		t.Fatal(err)
	}
	task, err := s.ClaimIngressNotice(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FinishIngressNotice(ctx, task, "pending", "source-missing"); err != nil {
		t.Fatal(err)
	}
	status, err := s.IngressSummary(ctx, source, generation)
	if err != nil || status.NoticeErrorCounts["source-missing"] != 1 || len(status.ErrorCounts) != 0 {
		t.Fatal("notice404 classification missing or mixed with tasks", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_notice SET next_attempt=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	task, err = s.ClaimIngressNotice(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now().UTC()
	task.Failure.StartedAt = &started
	if err = s.FinishIngressNotice(ctx, task, "accepted", ""); err != nil {
		t.Fatal(err)
	}
	status, err = s.IngressSummary(ctx, source, generation)
	if err != nil || len(status.NoticeErrorCounts) != 0 {
		t.Fatal("accepted notice remained a current error", err)
	}
	found := false
	for _, entry := range observationHistory(t, s, ctx, source, generation) {
		if entry.SubjectKind == "notice" {
			found = true
			if entry.Category != "source-missing" || entry.RecoveredAt == nil {
				t.Fatal("notice history erased or recovery unobserved")
			}
		}
	}
	if !found {
		t.Fatal("notice history missing")
	}
	page, err := s.IngressHistory(ctx, IngressHistoryFilter{SourceID: source, Limit: 1})
	if err != nil || len(page.Entries) != 1 || page.NextBefore != page.Entries[0].ID {
		t.Fatal("bounded first page", err)
	}
	second, err := s.IngressHistory(ctx, IngressHistoryFilter{SourceID: source, Limit: 1, Before: page.NextBefore})
	if err != nil || len(second.Entries) != 1 || second.Entries[0].ID == page.Entries[0].ID {
		t.Fatal("keyset page repeated a row", err)
	}
	// Reopening the database must retain both fault and recovery records.
	nextDB, _ := testDatabase(t)
	restarted := Store{DB: nextDB}
	if !reflect.DeepEqual(observationHistory(t, s, ctx, source, generation), observationHistory(t, restarted, ctx, source, generation)) {
		t.Fatal("reopened ledger lost history")
	}
}

func TestPostgreSQLIngressObservationTaskRecoveryDoesNotSkipACK(t *testing.T) {
	s, ctx, resource := projectionStore(t)
	projection, err := s.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, resource.ID, projection.Revision, projection.Fingerprint); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	seedUpgradedIngressSource(t, s, ctx, source, generation)
	observationCleanup(t, s, source)
	binding := IngressBinding{SourceID: source, Generation: generation, Address: resource.DefaultAddress, ClaimVersion: resource.Addresses[0].Version, MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, FirstSequence: 1}
	if err = s.ConfirmIngressBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	o := IngressObservation{SourceID: source, Generation: generation, MessageID: "history-one", MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, AcceptedAddress: resource.DefaultAddress, ClaimVersion: binding.ClaimVersion, Sequence: 1, Bytes: 20, ETag: "history-one", ReceivedAt: time.Now().UTC().Add(-time.Hour)}
	if _, err = s.StageIngress(ctx, o); err != nil {
		t.Fatal(err)
	}
	claim := func() IngressTask {
		t.Helper()
		if _, e := s.DB.ExecContext(ctx, `UPDATE mail.ingress_message SET next_attempt=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); e != nil {
			t.Fatal(e)
		}
		task, e := s.ClaimIngress(ctx, source)
		if e != nil {
			t.Fatal(e)
		}
		return task
	}
	task := claim()
	at := time.Now().UTC().Add(-time.Minute)
	task.Failure = IngressFailureDetails{Reason: "retention-window-elapsed", OccurredAt: &at}
	if err = s.ReleaseIngress(ctx, task, "source-copy-expired"); err != nil {
		t.Fatal(err)
	}
	task = claim()
	digest := strings.Repeat("a", 64)
	task, err = s.AdvanceIngress(ctx, task, "native", digest, "")
	if err != nil {
		t.Fatal(err)
	}
	rows := observationHistory(t, s, ctx, source, generation)
	if len(rows) != 1 || rows[0].Reason != "retention-window-elapsed" || rows[0].SourceReasonAt == nil || rows[0].RecoveredAt == nil {
		t.Fatal("confirmed download did not retain and close its reason")
	}
	if err = s.ReleaseIngress(ctx, task, "native-unconfirmed"); err != nil {
		t.Fatal(err)
	}
	task = claim()
	task, err = s.AdvanceIngress(ctx, task, "native", digest, "queued")
	if err != nil {
		t.Fatal(err)
	}
	rows = observationHistory(t, s, ctx, source, generation)
	if rows[0].RecoveredAt != nil {
		t.Fatal("queue acceptance was called recovery")
	}
	// A failed history update rolls back the phase CAS; the same receipt/key
	// remains subject to the original reconciliation, never a second task.
	name := "history_fail_" + strings.ReplaceAll(source, "-", "")
	if _, err = s.DB.ExecContext(ctx, `CREATE FUNCTION mail.`+name+`() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'controlled history write failure';END$$`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.ExecContext(ctx, `CREATE TRIGGER `+name+` BEFORE UPDATE ON mail.ingress_observation FOR EACH ROW WHEN (NEW.source_id='`+source+`'::uuid) EXECUTE FUNCTION mail.`+name+`() `); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.DB.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS `+name+` ON mail.ingress_observation`)
		_, _ = s.DB.ExecContext(context.Background(), `DROP FUNCTION IF EXISTS mail.`+name+`()`)
	})
	if _, err = s.AdvanceIngress(ctx, task, "ack", digest, "stored"); err == nil {
		t.Fatal("history write failure was ignored")
	}
	unchanged, readErr := s.IngressTask(ctx, task.ID)
	if readErr != nil || unchanged.Phase != "native" || unchanged.NativeState != "queued" || unchanged.Lease != task.Lease {
		t.Fatal("failed history transaction advanced native state", readErr)
	}
	if _, err = s.DB.ExecContext(ctx, `DROP TRIGGER `+name+` ON mail.ingress_observation`); err != nil {
		t.Fatal(err)
	}
	task, err = s.AdvanceIngress(ctx, task, "ack", digest, "stored")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseIngress(ctx, task, "source-unavailable"); err != nil {
		t.Fatal(err)
	}
	task = claim()
	task, err = s.AdvanceIngress(ctx, task, "ack", digest, "stored")
	if err != nil {
		t.Fatal(err)
	}
	rows = observationHistory(t, s, ctx, source, generation)
	if rows[0].Stage != "ack" || rows[0].RecoveredAt != nil {
		t.Fatal("unknown ACK was called successful")
	}
	task, err = s.AdvanceIngress(ctx, task, "cleanup", digest, "stored")
	if err != nil {
		t.Fatal(err)
	}
	task, err = s.AdvanceIngress(ctx, task, "complete", digest, "stored")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseIngress(ctx, task, ""); err != nil {
		t.Fatal(err)
	}
	for _, row := range observationHistory(t, s, ctx, source, generation) {
		if row.RecoveredAt == nil {
			t.Fatal("confirmed phase recovery missing")
		}
	}
	var count int
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_message WHERE source_id=$1`, source).Scan(&count); err != nil || count != 1 {
		t.Fatal("history created another delivery task", err)
	}
}

func snapshotHistoryUpgradeTables(t *testing.T, db *sql.DB, ctx context.Context) map[string][]string {
	t.Helper()
	names := []string{}
	rows, err := db.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname='mail' AND tablename<>'ingress_observation' ORDER BY tablename`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`^[a-z_]+$`).MatchString(name) {
			t.Fatal("unsafe fixture table name")
		}
		names = append(names, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, name := range names {
		where := ""
		if name == "schema_migration" {
			where = " WHERE version<=30"
		}
		values, e := db.QueryContext(ctx, `SELECT to_jsonb(t)::text FROM mail."`+name+`" t`+where+` ORDER BY to_jsonb(t)::text`)
		if e != nil {
			t.Fatal(e)
		}
		out[name] = []string{}
		for values.Next() {
			var v string
			if e = values.Scan(&v); e != nil {
				values.Close()
				t.Fatal(e)
			}
			out[name] = append(out[name], v)
		}
		e = values.Err()
		values.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	return out
}

// Compare every pre-upgrade table, row, column and checksum unchanged.
// Later appended migrations may add unrelated tables. Require their exact
// declared table names, without treating their new initial rows as old data.
// Full raw snapshots are retained by the upgrade fixture before this check.
func upgradeSnapshotsPreserveExistingRows(before, after map[string][]string, added []string, omitted ...string) bool {
	expected := map[string]bool{}
	for name, rows := range before {
		actual, exists := after[name]
		if !exists || !reflect.DeepEqual(rows, actual) {
			return false
		}
		expected[name] = true
	}
	omit := map[string]bool{}
	for _, name := range omitted {
		omit[name] = true
	}
	declaration := regexp.MustCompile(`(?mi)^\s*CREATE TABLE\s+mail\.([a-z_]+)\s*\(`)
	for _, migration := range added {
		for _, match := range declaration.FindAllStringSubmatch(migration, -1) {
			name := match[1]
			if _, existed := before[name]; existed {
				return false
			}
			if !omit[name] {
				expected[name] = true
			}
		}
	}
	if len(expected) != len(after) {
		return false
	}
	for name := range expected {
		if _, exists := after[name]; !exists {
			return false
		}
	}
	return true
}

// Preserve complete operands in the already private, owned PG fixture
// directory. Never put rows or private inputs in the ordinary test stdout.
func saveHistoryUpgradeSnapshot(t *testing.T, label string, value any) {
	t.Helper()
	config := os.Getenv("MAIL_STORE_TEST_CONFIG")
	if !filepath.IsAbs(config) {
		t.Fatal("private PG fixture config path required for snapshot evidence")
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal("encode private upgrade snapshot")
	}
	file, err := os.OpenFile(filepath.Join(filepath.Dir(config), "ingress-upgrade-"+label+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal("create private upgrade snapshot")
	}
	n, writeErr := file.Write(append(raw, '\n'))
	closeErr := file.Close()
	if writeErr != nil || n != len(raw)+1 || closeErr != nil {
		t.Fatal("write private upgrade snapshot")
	}
}

func TestPostgreSQLIngressObservationUpgradeFromV30(t *testing.T) {
	if os.Getenv("MAIL_INGRESS_OBSERVATION_UPGRADE") != "1" {
		t.Skip("requires the explicitly isolated fresh v30 upgrade database")
	}
	db, ctx := testDatabase(t)
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&exists); err != nil || exists {
		t.Fatal("fresh isolated database required", err)
	}
	if len(migrations) < 39 {
		t.Fatal("review v30-to31 contract")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail;CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range migrations[:30] {
		if migrationChecksum(migration) != legacyIngressMigrationChecksums[i] {
			t.Fatal("legacy schema changed")
		}
		if _, err = tx.ExecContext(ctx, migration); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, i+1, migrationChecksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	// A running v30 service has already recorded its actual PostgreSQL
	// start. Seed that real startup state before comparing every old row;
	// keep runtime_start inside both complete snapshots and keep the fence.
	if _, err = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start(singleton,postgres_started_at) VALUES(true,pg_postmaster_start_time())`); err != nil {
		t.Fatal(err)
	}
	var liveStartRows int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.runtime_start WHERE singleton AND postgres_started_at=pg_postmaster_start_time()`).Scan(&liveStartRows); err != nil || liveStartRows != 1 {
		t.Fatal("old runtime startup fixture missing", err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db}
	resource := projectionResource(t, "primary")
	cleanupProjectionOwner(t, db, resource.OwnerAnchor)
	projection, err := s.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, resource.ID, projection.Revision, projection.Fingerprint); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	lease, _ := mailboxID()
	notice, _ := mailboxID()
	observationCleanup(t, s, source)
	binding := IngressBinding{SourceID: source, Generation: generation, Address: resource.DefaultAddress, ClaimVersion: resource.Addresses[0].Version, MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, FirstSequence: 1}
	// Current Store methods require newer gate tables, so insert v30 rows directly.
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.ingress_binding(id,source_id,generation,address,claim_version,mailbox_id,owner_anchor,first_sequence) VALUES($1,$2,$3,$4,$5,$6,$7,1)`, binding.Key(), source, generation, binding.Address, binding.ClaimVersion, binding.MailboxID, binding.OwnerAnchor); err != nil {
		t.Fatal(err)
	}
	o := IngressObservation{SourceID: source, Generation: generation, MessageID: "before-history", MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, AcceptedAddress: resource.DefaultAddress, ClaimVersion: binding.ClaimVersion, Sequence: 1, Bytes: 20, ETag: "before-history", ReceivedAt: time.Now().UTC().Add(-time.Hour)}
	observed, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.ingress_message(id,binding_id,source_id,generation,message_id,mailbox_id,observation) VALUES($1,$2,$3,$4,$5,$6,$7)`, o.Key(), binding.Key(), source, generation, o.MessageID, o.MailboxID, observed); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_message SET phase='ack',sha256=$2,native_state='stored',last_error='source-unavailable',lease_token=$3,lease_until=clock_timestamp()+interval '1 minute' WHERE source_id=$1`, source, strings.Repeat("a", 64), lease); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_success,last_attempt,last_error,failure_count,next_poll,retry_after,last_interval_seconds) VALUES($1,$2,'old-cursor',11,$3,clock_timestamp()+interval '1 minute',clock_timestamp()-interval '5 minutes',clock_timestamp()-interval '1 minute','source-rate-limited',3,clock_timestamp()+interval '4 minutes',clock_timestamp()+interval '1 hour',180)`, source, generation, lease); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.ingress_notice(source_id,generation,notification_id,message_id,mailbox_id,body_sha256) VALUES($1,$2,$3,'missing-before-history',$4,$5)`, source, generation, notice, resource.ID, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_notice SET last_error='source-missing',attempts=2 WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	before := snapshotHistoryUpgradeTables(t, db, ctx)
	saveHistoryUpgradeSnapshot(t, "before", before)
	migrateThrough(t, s, ctx, 31)
	after := snapshotHistoryUpgradeTables(t, db, ctx)
	saveHistoryUpgradeSnapshot(t, "after", after)
	if !upgradeSnapshotsPreserveExistingRows(before, after, migrations[30:31], "ingress_observation") {
		t.Fatal("migration changed an existing table row or checksum")
	}
	// Later migrations add nullable columns. Their exact additions have their
	// own upgrade tests; here they only supply the schema current code needs.
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("continue to the current schema", err)
	}
	currentSchema := snapshotHistoryUpgradeTables(t, db, ctx)
	entries := observationHistory(t, s, ctx, source, generation)
	if len(entries) != 0 {
		t.Fatal("migration fabricated preexisting fault history")
	}
	if _, err = s.ClaimIngress(ctx, source); !errors.Is(err, ErrIngressIdle) {
		t.Fatal("upgrade invalidated active task lease", err)
	}
	if _, err = s.ClaimIngressPoll(ctx, source, generation); !errors.Is(err, ErrIngressIdle) {
		t.Fatal("upgrade bypassed existing source deadline", err)
	}
	if err = s.RecordIngressStatus(ctx, source, generation, time.Now(), "source-authentication", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	recorded := observationHistory(t, s, ctx, source, generation)
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	retained := observationHistory(t, s, ctx, source, generation)
	afterRepeat := snapshotHistoryUpgradeTables(t, db, ctx)
	saveHistoryUpgradeSnapshot(t, "after-repeat", afterRepeat)
	saveHistoryUpgradeSnapshot(t, "history-before-repeat", recorded)
	saveHistoryUpgradeSnapshot(t, "history-after-repeat", retained)
	if !reflect.DeepEqual(recorded, retained) || !reflect.DeepEqual(currentSchema, afterRepeat) {
		t.Fatal("repeat migration changed old rows or new observed history")
	}
}
