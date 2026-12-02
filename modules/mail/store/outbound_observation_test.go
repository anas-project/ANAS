// TEST_CASES: MAILMOD-T-107
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const outboundTestSource = "aaaaaaaa-1111-4111-8111-111111111111"
const outboundTestSegment = "bbbbbbbb-2222-4222-8222-222222222222"

func outboundTestEvent(at time.Time, offset int64) OutboundObservationEvent {
	code, dsn := 250, "2.0.0"
	return OutboundObservationEvent{Offset: offset, NativeAt: &at, Kind: "upstream-accepted", Category: "upstream-accepted", SMTPCode: &code, EnhancedStatus: &dsn, ClassificationSource: "native-result"}
}
func outboundTestBatch(now time.Time) OutboundObservationBatch {
	return OutboundObservationBatch{Schema: OutboundObservationSchema, SourceID: outboundTestSource, SegmentID: outboundTestSegment,
		SourceStartedAt: now.Add(-2 * time.Hour), CursorAfter: "opaque-cursor-1", ReadStartedAt: now.Add(-30 * time.Second), CheckedAt: now.Add(-20 * time.Second),
		Coverage: "gap", GapReason: "observer-started", Events: []OutboundObservationEvent{outboundTestEvent(now.Add(-time.Minute), 10)}}
}

func TestOutboundObservationBatchStrictContract(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !outboundTestBatch(now).valid(now) {
		t.Fatal("valid native result rejected")
	}
	cases := []struct {
		name   string
		change func(*OutboundObservationBatch)
	}{
		{"schema", func(b *OutboundObservationBatch) { b.Schema = "unknown" }},
		{"uppercase-source", func(b *OutboundObservationBatch) { b.SourceID = strings.ToUpper(b.SourceID) }},
		{"noncanonical-segment", func(b *OutboundObservationBatch) { b.SegmentID = "segment" }},
		{"nil-uuid-source", func(b *OutboundObservationBatch) { b.SourceID = "00000000-0000-0000-0000-000000000000" }},
		{"empty-after-cursor", func(b *OutboundObservationBatch) { b.CursorAfter = "" }},
		{"oversize-cursor", func(b *OutboundObservationBatch) { b.CursorAfter = strings.Repeat("x", 2049) }},
		{"nul-cursor", func(b *OutboundObservationBatch) { b.CursorBefore = "x\x00y" }},
		{"invalid-utf8-cursor", func(b *OutboundObservationBatch) { b.CursorAfter = string([]byte{255}) }},
		{"zero-source-start", func(b *OutboundObservationBatch) { b.SourceStartedAt = time.Time{} }},
		{"source-after-read", func(b *OutboundObservationBatch) { b.SourceStartedAt = b.ReadStartedAt.Add(time.Second) }},
		{"read-after-check", func(b *OutboundObservationBatch) { b.ReadStartedAt = b.CheckedAt.Add(time.Second) }},
		{"future-check", func(b *OutboundObservationBatch) { b.CheckedAt = now.Add(time.Hour) }},
		{"continuous-with-gap", func(b *OutboundObservationBatch) { b.Coverage = "continuous" }},
		{"gap-without-reason", func(b *OutboundObservationBatch) { b.GapReason = "" }},
		{"unknown-gap", func(b *OutboundObservationBatch) { b.GapReason = "private-reply-text" }},
		{"retention-not-native-gap", func(b *OutboundObservationBatch) { b.GapReason = "retained-history-limit" }},
		{"unknown-coverage", func(b *OutboundObservationBatch) { b.Coverage = "complete" }},
		{"negative-offset", func(b *OutboundObservationBatch) { b.Events[0].Offset = -1 }},
		{"duplicate-offset", func(b *OutboundObservationBatch) { b.Events = append(b.Events, b.Events[0]) }},
		{"decreasing-offset", func(b *OutboundObservationBatch) {
			b.Events = append(b.Events, outboundTestEvent(now.Add(-time.Minute), 9))
		}},
		{"nil-native-time", func(b *OutboundObservationBatch) { b.Events[0].NativeAt = nil }},
		{"future-native-time", func(b *OutboundObservationBatch) { v := now.Add(time.Hour); b.Events[0].NativeAt = &v }},
		{"false-inbox-kind", func(b *OutboundObservationBatch) { b.Events[0].Kind = "recipient-delivered" }},
		{"unknown-category", func(b *OutboundObservationBatch) { b.Events[0].Category = "private-reply-text" }},
		{"wrong-category-pair", func(b *OutboundObservationBatch) { b.Events[0].Category = "connection-failed" }},
		{"missing-native-dsn", func(b *OutboundObservationBatch) { b.Events[0].EnhancedStatus = nil }},
		{"wrong-native-dsn-family", func(b *OutboundObservationBatch) { v := "5.1.1"; b.Events[0].EnhancedStatus = &v }},
		{"wrong-smtp-family", func(b *OutboundObservationBatch) { v := 451; b.Events[0].SMTPCode = &v }},
		{"false-classification", func(b *OutboundObservationBatch) { b.Events[0].ClassificationSource = "upstream-reported" }},
		{"too-many-events", func(b *OutboundObservationBatch) {
			for len(b.Events) <= OutboundObservationMaximumEvents {
				b.Events = append(b.Events, outboundTestEvent(now.Add(-time.Minute), int64(len(b.Events)+10)))
			}
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			b := outboundTestBatch(now)
			test.change(&b)
			if b.valid(now) {
				t.Fatal("invalid native batch accepted")
			}
		})
	}
	t.Run("bounded-opaque-cursor-and-200-events", func(t *testing.T) {
		b := outboundTestBatch(now)
		b.CursorBefore = strings.Repeat("a", 2048)
		b.CursorAfter = strings.Repeat("b", 2048)
		b.Events = nil
		for i := range OutboundObservationMaximumEvents {
			b.Events = append(b.Events, outboundTestEvent(now.Add(-time.Minute), int64(i)))
		}
		if !b.valid(now) {
			t.Fatal("maximum bounded batch rejected")
		}
	})
	t.Run("native-classifications-retain-their-meaning", func(t *testing.T) {
		for _, v := range []struct {
			kind, category, origin, dsn string
			code                        int
		}{
			{"temporary-failure", "temporary-rejection", "native-result", "4.7.1", 451},
			{"permanent-failure", "permanent-rejection", "native-result", "5.1.1", 550},
			{"temporary-failure", "connection-failed", "native-result", "4.4.1", 0},
			{"temporary-failure", "rate-limit-reported", "upstream-reported", "4.7.0", 451},
			{"permanent-failure", "account-quota-exhausted-reported", "upstream-reported", "5.7.0", 550},
		} {
			e := outboundTestEvent(now.Add(-time.Minute), 1)
			e.Kind = v.kind
			e.Category = v.category
			e.ClassificationSource = v.origin
			e.EnhancedStatus = &v.dsn
			e.SMTPCode = nil
			if v.code != 0 {
				e.SMTPCode = &v.code
			}
			if !e.valid(now, now) {
				t.Fatal("valid classified native result rejected", v.category)
			}
			if v.origin == "upstream-reported" {
				e.SMTPCode = nil
				if e.valid(now, now) {
					t.Fatal("reported rate/quota without actual SMTP code accepted")
				}
			}
		}
		e := outboundTestEvent(now, 0)
		e.Kind = "unknown-outcome"
		e.Category = "native-result-inconsistent"
		e.ClassificationSource = "unknown"
		e.SMTPCode = nil
		e.EnhancedStatus = nil
		if !e.valid(now, now) {
			t.Fatal("safe inconsistent native result rejected")
		}
		v := 250
		e.SMTPCode = &v
		if e.valid(now, now) {
			t.Fatal("unknown result acquired SMTP certainty")
		}
	})
}

func TestOutboundObservationUnknownAndSafeProjection(t *testing.T) {
	if outboundGapMerge("observer-started", "native-log-rewritten") != "multiple-gaps" || outboundGapMerge("observer-restarted", "observer-restarted") != "observer-restarted" || outboundGapMerge("", "observer-started") != "observer-started" {
		t.Fatal("gap history lost")
	}
	if outboundFailureCode("private-error-containing-credential") != "unknown-error" {
		t.Fatal("unsafe error exposed")
	}
	if _, err := (Store{}).ClaimOutboundObservation(t.Context()); !errors.Is(err, ErrOutboundObservationUnavailable) {
		t.Fatal("nil database claim")
	}
	summary, err := (Store{}).OutboundObservationSummary(t.Context())
	if !errors.Is(err, ErrOutboundObservationUnavailable) || summary.Counts != nil || summary.ErrorCounts != nil || summary.Freshness != "unknown" || summary.Coverage.State != "unknown" || summary.RecipientInboxArrival != "unverified" || summary.RetryOwner != "postfix" {
		t.Fatal("absence became zero/success")
	}
	if err := (Store{}).CommitOutboundObservation(t.Context(), OutboundObservationClaim{}, OutboundObservationBatch{}); !errors.Is(err, ErrOutboundObservationInvalid) {
		t.Fatal("invalid input reached store")
	}
	now := time.Now().UTC()
	summary.LastAttempt = &now
	summary.LastSuccess = &now
	summary.Coverage.From = &now
	summary.Coverage.Through = &now
	summary.SourceID = "private-source"
	summary.SegmentID = "private-segment"
	raw, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private-source") || strings.Contains(string(raw), "private-segment") {
		t.Fatal("private cursor identity exposed")
	}
	var v map[string]any
	if json.Unmarshal(raw, &v) != nil {
		t.Fatal("projection json")
	}
	if v["last_attempt"] == nil || v["last_success"] == nil || v["coverage"].(map[string]any)["from"] == nil || v["coverage"].(map[string]any)["through"] == nil {
		t.Fatal("actual observation times absent")
	}
}

// Every PG top-level test requires a fresh dedicated database. No production or
// existing acceptance database is reset; the sole owner creates/drops this DB.
func outboundObservationDatabase(t *testing.T, migrate bool) (Store, context.Context) {
	t.Helper()
	if os.Getenv("MAIL_OUTBOUND_OBSERVATION_TEST") != "1" {
		t.Skip("requires explicitly isolated outbound observation PostgreSQL; not an actual pass")
	}
	db, ctx := testDatabase(t)
	var name string
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT current_database(),EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&name, &exists); err != nil || name != "anas_mail_model_1025" || exists {
		t.Fatal("fresh dedicated model database required", err)
	}
	if len(migrations) < 39 || migrations[31] != outboundObservationSchema {
		t.Fatal("outbound observation must be registered as migration32 after unchanged history31")
	}
	s := Store{DB: db}
	if migrate {
		if err := s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return s, ctx
}
func outboundObservationCleanup(t *testing.T, s Store) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			t.Error("observation cleanup unavailable")
			return
		}
		defer tx.Rollback()
		for _, q := range []string{`DELETE FROM mail.outbound_observation`, `DELETE FROM mail.outbound_observer_state`, `INSERT INTO mail.outbound_observer_state(singleton) VALUES(true)`} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				t.Error("observation cleanup failed", err)
				return
			}
		}
		if err = tx.Commit(); err != nil {
			t.Error("observation cleanup commit", err)
		}
	})
}
func outboundObservationClaim(t *testing.T, s Store, ctx context.Context) OutboundObservationClaim {
	t.Helper()
	v, err := s.ClaimOutboundObservation(ctx)
	if err != nil {
		t.Fatal("claim", err)
	}
	return v
}
func outboundObservationRead(t *testing.T, s Store, ctx context.Context) OutboundObservationSummary {
	t.Helper()
	v, err := s.OutboundObservationSummary(ctx)
	if err != nil {
		t.Fatal("summary", err)
	}
	return v
}
func outboundObservationRowCount(t *testing.T, s Store, ctx context.Context) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.outbound_observation`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPostgreSQLOutboundObservationAtomicLeaseReplayAndSourceIsolation(t *testing.T) {
	s, ctx := outboundObservationDatabase(t, true)
	outboundObservationCleanup(t, s)
	unknown := outboundObservationRead(t, s, ctx)
	if unknown.Counts != nil || unknown.LastSuccess != nil || unknown.Freshness != "unknown" {
		t.Fatal("fresh schema fabricated observations")
	}
	c := outboundObservationClaim(t, s, ctx)
	if _, err := s.ClaimOutboundObservation(ctx); !errors.Is(err, ErrOutboundObservationBusy) {
		t.Fatal("overlapping collector acquired lease")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	b := outboundTestBatch(now)
	continuous := b
	continuous.Coverage = "continuous"
	continuous.GapReason = ""
	if err := s.CommitOutboundObservation(ctx, c, continuous); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("initial source silently continuous", err)
	}
	if err := s.CommitOutboundObservation(ctx, c, b); err != nil {
		t.Fatal(err)
	}
	got := outboundObservationRead(t, s, ctx)
	if got.Counts == nil || got.Counts.NativeResultRecords != 1 || got.Counts.UpstreamAccepted != 1 || got.Coverage.State != "partial" || got.Coverage.GapReason != "observer-started" || got.Freshness != "fresh" {
		t.Fatal("actual record/coverage missing")
	}
	if err := s.FailOutboundObservation(ctx, c, "native-read-unavailable"); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("consumed claim wrote a failure")
	}
	otherDB, otherCtx := testDatabase(t)
	restarted := Store{DB: otherDB}
	if err := restarted.Migrate(otherCtx); err != nil {
		t.Fatal(err)
	}
	c2 := outboundObservationClaim(t, restarted, ctx)
	if c2.Cursor != b.CursorAfter || c2.SourceID != b.SourceID || c2.SegmentID != b.SegmentID || c2.SourceStartedAt == nil || !c2.SourceStartedAt.Equal(b.SourceStartedAt) {
		t.Fatal("reopened store lost durable cursor identity")
	}
	if _, err := s.ClaimOutboundObservation(ctx); !errors.Is(err, ErrOutboundObservationBusy) {
		t.Fatal("other connection bypassed durable lease")
	}
	var observedBefore time.Time
	if err := s.DB.QueryRowContext(ctx, `SELECT observed_at FROM mail.outbound_observation`).Scan(&observedBefore); err != nil {
		t.Fatal(err)
	}
	replay := b
	replay.CursorBefore = c2.Cursor
	replay.CursorAfter = "opaque-cursor-2"
	replay.Coverage = "continuous"
	replay.GapReason = ""
	if err := restarted.CommitOutboundObservation(ctx, c2, replay); err != nil {
		t.Fatal("identical event replay", err)
	}
	var observedAfter time.Time
	if err := s.DB.QueryRowContext(ctx, `SELECT observed_at FROM mail.outbound_observation`).Scan(&observedAfter); err != nil {
		t.Fatal(err)
	}
	if outboundObservationRowCount(t, s, ctx) != 1 || !observedBefore.Equal(observedAfter) {
		t.Fatal("replay duplicated or rewrote existing record")
	}
	c3 := outboundObservationClaim(t, s, ctx)
	conflict := replay
	conflict.CursorBefore = c3.Cursor
	conflict.CursorAfter = "must-not-commit"
	changed := conflict.Events[0]
	at := changed.NativeAt.Add(time.Nanosecond)
	changed.NativeAt = &at
	conflict.Events = []OutboundObservationEvent{outboundTestEvent(now.Add(-time.Minute), 1), changed}
	if err := s.CommitOutboundObservation(ctx, c3, conflict); !errors.Is(err, ErrOutboundObservationConflict) {
		t.Fatal("different retained payload accepted", err)
	}
	var cursor string
	var lease string
	if err := s.DB.QueryRowContext(ctx, `SELECT cursor,lease_token::text FROM mail.outbound_observer_state`).Scan(&cursor, &lease); err != nil {
		t.Fatal(err)
	}
	if outboundObservationRowCount(t, s, ctx) != 1 || cursor != c3.Cursor || lease != c3.Token {
		t.Fatal("conflict failed to roll back inserted event/cursor/lease")
	}
	if err := s.FailOutboundObservation(ctx, c3, "private-error-must-not-leak"); err != nil {
		t.Fatal(err)
	}
	failed := outboundObservationRead(t, s, ctx)
	if failed.LastError != "unknown-error" || failed.Freshness != "stale" || failed.Counts == nil || failed.Counts.NativeResultRecords != 1 {
		t.Fatal("failed read hid prior observation or fabricated fresh zero")
	}
	stale := outboundObservationClaim(t, s, ctx)
	// Controlled fixture deadline, not a real elapsed-time/retry claim.
	if _, err := s.DB.ExecContext(ctx, `UPDATE mail.outbound_observer_state SET lease_until=clock_timestamp()-interval '1 second' WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	expired := replay
	expired.CursorBefore = stale.Cursor
	if err := s.CommitOutboundObservation(ctx, stale, expired); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("expired claim committed", err)
	}
	if err := s.FailOutboundObservation(ctx, stale, "native-read-unavailable"); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("expired claim released newer state", err)
	}
	current := outboundObservationClaim(t, s, ctx)
	if current.Version <= stale.Version || current.Token == stale.Token || current.Cursor != stale.Cursor {
		t.Fatal("claim fencing lost")
	}
	if err := s.FailOutboundObservation(ctx, stale, "native-read-unavailable"); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("old token affected current lease")
	}
	caughtUp := replay
	caughtUp.CursorBefore = current.Cursor
	caughtUp.CursorAfter = "opaque-cursor-3"
	caughtUp.Events = nil
	caughtUp.HasMore = true
	if err := s.CommitOutboundObservation(ctx, current, caughtUp); err != nil {
		t.Fatal(err)
	}
	pending := outboundObservationRead(t, s, ctx)
	if !pending.HasMore || pending.Counts != nil || pending.ErrorCounts != nil || pending.Freshness != "stale" || pending.Coverage.Through == nil || !pending.Coverage.Through.Equal(*got.Coverage.Through) {
		t.Fatal("partial batch advanced full-coverage cutoff/counts")
	}
	c4 := outboundObservationClaim(t, s, ctx)
	newSource := outboundTestBatch(now)
	newSource.SourceID = "cccccccc-3333-4333-8333-333333333333"
	newSource.SegmentID = "dddddddd-4444-4444-8444-444444444444"
	newSource.CursorBefore = c4.Cursor
	newSource.CursorAfter = "new-source-cursor"
	newSource.Events = nil
	newSource.GapReason = "observer-source-changed"
	noGap := newSource
	noGap.Coverage = "continuous"
	noGap.GapReason = ""
	if err := s.CommitOutboundObservation(ctx, c4, noGap); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("changed source silently continuous")
	}
	if err := s.CommitOutboundObservation(ctx, c4, newSource); err != nil {
		t.Fatal(err)
	}
	switched := outboundObservationRead(t, s, ctx)
	if switched.SourceID != newSource.SourceID || switched.Counts != nil || switched.Coverage.State != "partial" || outboundObservationRowCount(t, s, ctx) != 1 {
		t.Fatal("new source recounted old source or invented green zero")
	}
	c5 := outboundObservationClaim(t, s, ctx)
	segment := newSource
	segment.CursorBefore = c5.Cursor
	segment.CursorAfter = "new-segment-cursor"
	segment.SegmentID = "eeeeeeee-5555-4555-8555-555555555555"
	segment.Coverage = "continuous"
	segment.GapReason = ""
	if err := s.CommitOutboundObservation(ctx, c5, segment); !errors.Is(err, ErrOutboundObservationChanged) {
		t.Fatal("changed segment lost required gap")
	}
	segment.Coverage = "gap"
	segment.GapReason = "native-log-truncated"
	segment.Events = []OutboundObservationEvent{outboundTestEvent(now.Add(-time.Minute), 0)}
	if err := s.CommitOutboundObservation(ctx, c5, segment); err != nil {
		t.Fatal(err)
	}
	final := outboundObservationRead(t, s, ctx)
	if final.Counts == nil || final.Counts.NativeResultRecords != 1 || final.Coverage.GapReason != "multiple-gaps" || outboundObservationRowCount(t, s, ctx) != 2 {
		t.Fatal("segment switch lost retained events or counted other source")
	}
}

func TestPostgreSQLOutboundObservationRetentionBoundAndHistoryGap(t *testing.T) {
	s, ctx := outboundObservationDatabase(t, true)
	outboundObservationCleanup(t, s)
	now := time.Now().UTC().Truncate(time.Microsecond)
	b := outboundTestBatch(now)
	b.SourceStartedAt = now.Add(-10 * 24 * time.Hour)
	b.Events = []OutboundObservationEvent{outboundTestEvent(now.Add(-8*24*time.Hour), 0), outboundTestEvent(now.Add(-time.Minute), 1)}
	if err := s.CommitOutboundObservation(ctx, outboundObservationClaim(t, s, ctx), b); err != nil {
		t.Fatal(err)
	}
	v := outboundObservationRead(t, s, ctx)
	if !v.Coverage.RetentionLimited || v.Coverage.State != "partial" || v.Coverage.GapReason != "multiple-gaps" || v.Coverage.From == nil || v.Coverage.From.Before(now.Add(-OutboundObservationRetention)) || v.Counts == nil || v.Counts.NativeResultRecords != 1 || outboundObservationRowCount(t, s, ctx) != 1 {
		t.Fatal("time retention silently removed history")
	}
	// Controlled volume fixture; these rows are diagnostic records, never SMTP.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO mail.outbound_observation(source_id,segment_id,byte_offset,native_at,kind,category,smtp_code,enhanced_status,classification_source,payload)
 SELECT $1,$2,g,clock_timestamp()-interval '2 minutes','upstream-accepted','upstream-accepted',250,'2.0.0','native-result','{}'::jsonb
 FROM generate_series(1000,101000) AS g`, b.SourceID, b.SegmentID); err != nil {
		t.Fatal(err)
	}
	c := outboundObservationClaim(t, s, ctx)
	b.CursorBefore = c.Cursor
	b.CursorAfter = "bounded-after-prune"
	b.Coverage = "continuous"
	b.GapReason = ""
	b.Events = nil
	if err := s.CommitOutboundObservation(ctx, c, b); err != nil {
		t.Fatal(err)
	}
	bounded := outboundObservationRead(t, s, ctx)
	if outboundObservationRowCount(t, s, ctx) != OutboundObservationMaximumRecords || !bounded.Coverage.RetentionLimited || bounded.Counts == nil || bounded.Counts.NativeResultRecords != OutboundObservationMaximumRecords || bounded.Coverage.State != "partial" {
		t.Fatal("diagnostic capacity bound or explicit gap missing")
	}
	if err := s.FailOutboundObservation(ctx, outboundObservationClaim(t, s, ctx), "native-read-unavailable"); err != nil {
		t.Fatal(err)
	}
	failed := outboundObservationRead(t, s, ctx)
	if failed.Freshness != "stale" || failed.Counts == nil || failed.Counts.NativeResultRecords != OutboundObservationMaximumRecords || failed.LastError != "native-read-unavailable" {
		t.Fatal("collector failure reset observed numbers to green zero")
	}
}

var outboundUpgradeTableName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func outboundUpgradeSnapshot(t *testing.T, db *sql.DB, ctx context.Context) map[string][]string {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname='mail' AND tablename NOT IN ('outbound_observer_state','outbound_observation') ORDER BY tablename`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		if !outboundUpgradeTableName.MatchString(name) {
			rows.Close()
			t.Fatal("unexpected fixture table")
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
			where = " WHERE version<=31"
		}
		values, e := db.QueryContext(ctx, `SELECT row_to_json(t)::text FROM mail.`+name+` AS t`+where+` ORDER BY row_to_json(t)::text`)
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
func TestPostgreSQLOutboundObservationUpgradeFromV31(t *testing.T) {
	if os.Getenv("MAIL_OUTBOUND_OBSERVATION_UPGRADE") != "1" {
		t.Skip("requires the explicitly isolated fresh v31 upgrade database")
	}
	s, ctx := outboundObservationDatabase(t, false)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE SCHEMA mail;CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range migrations[:31] {
		if i < 30 && migrationChecksum(migration) != legacyIngressMigrationChecksums[i] {
			t.Fatal("a legacy migration changed")
		}
		if i == 30 && migrationChecksum(migration) != "b48e9cc4d57d21c98992aade286a01f5ed10eb866e6ca08a7a9a8ace9a207c43" {
			t.Fatal("history31 migration differs")
		}
		if _, err = tx.ExecContext(ctx, migration); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, i+1, migrationChecksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start(singleton,postgres_started_at) VALUES(true,pg_postmaster_start_time())`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	lease, _ := mailboxID()
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, q := range []string{`DELETE FROM mail.ingress_observation WHERE source_id=$1`, `DELETE FROM mail.ingress_poll WHERE source_id=$1`} {
			if _, e := s.DB.ExecContext(c, q, source); e != nil {
				t.Error("old fixture cleanup", e)
			}
		}
	})
	if _, err = s.DB.ExecContext(ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_success,last_attempt,last_error,failure_count,next_poll,retry_after,last_interval_seconds)
 VALUES($1,$2,'retained-v31-cursor',7,$3,clock_timestamp()+interval '1 minute',clock_timestamp()-interval '5 minutes',clock_timestamp()-interval '1 minute','source-rate-limited',3,clock_timestamp()+interval '4 minutes',clock_timestamp()+interval '1 hour',180)`, source, generation, lease); err != nil {
		t.Fatal(err)
	}
	if err = s.RecordIngressStatus(ctx, source, generation, time.Now(), "source-authentication", IngressFailureDetails{}); err != nil {
		t.Fatal(err)
	}
	before := outboundUpgradeSnapshot(t, s.DB, ctx)
	var sequenceBefore int64
	if err = s.DB.QueryRowContext(ctx, `SELECT last_value FROM mail.ingress_observation_id_seq`).Scan(&sequenceBefore); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("v31-to-v32 migration", err)
	}
	outboundObservationCleanup(t, s)
	if !upgradeSnapshotsPreserveExistingRows(before, outboundUpgradeSnapshot(t, s.DB, ctx), migrations[31:], "outbound_observer_state", "outbound_observation") {
		t.Fatal("upgrade changed prior rows, leases, cursor, history or checksums")
	}
	var sequenceAfter int64
	if err = s.DB.QueryRowContext(ctx, `SELECT last_value FROM mail.ingress_observation_id_seq`).Scan(&sequenceAfter); err != nil || sequenceAfter != sequenceBefore {
		t.Fatal("upgrade moved history sequence", err)
	}
	var count, highest int
	if err = s.DB.QueryRowContext(ctx, `SELECT count(*),max(version) FROM mail.schema_migration`).Scan(&count, &highest); err != nil || count != len(migrations) || highest != len(migrations) {
		t.Fatal("actual schema32 missing", err)
	}
	fresh := outboundObservationRead(t, s, ctx)
	if fresh.Counts != nil || fresh.LastSuccess != nil || fresh.Coverage.State != "unknown" || outboundObservationRowCount(t, s, ctx) != 0 {
		t.Fatal("migration invented native observations")
	}
	if _, err = s.ClaimIngressPoll(ctx, source, generation); !errors.Is(err, ErrIngressIdle) {
		t.Fatal("upgrade invalidated old live source lease/deadline", err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if !upgradeSnapshotsPreserveExistingRows(before, outboundUpgradeSnapshot(t, s.DB, ctx), migrations[31:], "outbound_observer_state", "outbound_observation") {
		t.Fatal("repeat migration changed prior state")
	}
}
