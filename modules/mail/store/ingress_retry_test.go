// TEST_CASES: MAILMOD-T-102
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPostgreSQLIngressPollBackoffIsDurable(t *testing.T) {
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM mail.ingress_poll WHERE source_id=$1`, source)
	})
	p, err := s.ClaimIngressPoll(ctx, source, generation)
	if err != nil {
		t.Fatal(err)
	}
	p, err = s.AdvanceIngressPoll(ctx, p, "durable-cursor", 9)
	if err != nil {
		t.Fatal(err)
	}
	old := p
	if err = s.ReleaseIngressPoll(ctx, p, "source-unavailable"); err != nil {
		t.Fatal(err)
	}
	otherDB, _ := testDatabase(t)
	restarted := Store{DB: otherDB}
	if err = restarted.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := restarted.IngressSummary(ctx, source, generation)
	if err != nil || before.FailureCount != 1 || before.LastAttempt == nil || before.LastPoll != nil || before.NextPoll == nil || time.Until(*before.NextPoll) < 55*time.Second {
		t.Fatal("persisted first failure missing", err)
	}
	for range 10 {
		p, err = restarted.ClaimIngressPoll(ctx, source, generation)
		if !errors.Is(err, ErrIngressIdle) || p.Lease != "" || p.Cursor != "durable-cursor" || p.RouteRevision != 9 || p.NextAttempt == nil {
			t.Fatal("restart/wake bypassed deadline or lost cursor", err)
		}
	}
	after, err := s.IngressSummary(ctx, source, generation)
	if err != nil || !after.LastAttempt.Equal(*before.LastAttempt) || after.FailureCount != 1 {
		t.Fatal("blocked wake rewrote an actual attempt", err)
	}
	if err = s.ReleaseIngressPoll(ctx, old, ""); !errors.Is(err, ErrIngressChanged) {
		t.Fatal("expired poll lease reset retry state", err)
	}
	for failures := 2; failures <= 6; failures++ {
		// Controlled database-time advancement belongs only to this policy/CAS
		// test; TestPostgreSQLSourceRetryAcrossProcesses waits the real minute.
		if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_poll SET next_poll=clock_timestamp()-interval '1 second',last_attempt=clock_timestamp()-interval '120 seconds' WHERE source_id=$1`, source); err != nil {
			t.Fatal(err)
		}
		p, err = restarted.ClaimIngressPoll(ctx, source, generation)
		if err != nil || p.Failures != failures-1 {
			t.Fatal("due retry did not retain failure count", err)
		}
		if err = restarted.ReleaseIngressPoll(ctx, p, "source-authentication"); err != nil {
			t.Fatal(err)
		}
		status, err := s.IngressSummary(ctx, source, generation)
		want := IngressPollBackoff(failures)
		if err != nil || status.FailureCount != failures || status.NextPoll == nil || time.Until(*status.NextPoll) < want-5*time.Second || time.Until(*status.NextPoll) > want+5*time.Second || status.LastIntervalSeconds == nil || *status.LastIntervalSeconds < 119 {
			t.Fatal("backoff or measured interval incorrect", failures, err)
		}
	}
	if _, err = db.ExecContext(ctx, `UPDATE mail.ingress_poll SET next_poll=clock_timestamp()-interval '1 second' WHERE source_id=$1`, source); err != nil {
		t.Fatal(err)
	}
	p, err = s.ClaimIngressPoll(ctx, source, generation)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseIngressPoll(ctx, p, ""); err != nil {
		t.Fatal(err)
	}
	status, err := s.IngressSummary(ctx, source, generation)
	if err != nil || status.FailureCount != 0 || status.NextPoll != nil || status.LastPoll == nil || status.PollError != "" {
		t.Fatal("successful poll did not clear failure backoff", err)
	}
}

func TestPostgreSQLIngress429DeadlineIsMonotonicAndGenerationBound(t *testing.T) {
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	foreign, _ := mailboxID()
	other, _ := mailboxID()
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM mail.ingress_poll WHERE source_id=$1`, source)
	})
	until := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Microsecond)
	if err := s.DeferIngressSource(ctx, source, generation, until); err != nil {
		t.Fatal(err)
	}
	if err := s.DeferIngressSource(ctx, source, generation, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	otherDB, _ := testDatabase(t)
	restarted := Store{DB: otherDB}
	got, err := restarted.IngressSourceRetry(ctx, source, generation)
	if err != nil || !got.Equal(until) {
		t.Fatal("restart shortened server deadline", err)
	}
	if p, e := restarted.ClaimIngressPoll(ctx, source, generation); !errors.Is(e, ErrIngressIdle) || p.NextAttempt == nil || !p.NextAttempt.Equal(until) {
		t.Fatal("poll bypassed server deadline", e)
	}
	if _, err = s.IngressSourceRetry(ctx, source, foreign); !errors.Is(err, ErrIngressChanged) {
		t.Fatal("deadline crossed generation", err)
	}
	if err = s.DeferIngressSource(ctx, source, foreign, until.Add(time.Hour)); !errors.Is(err, ErrIngressChanged) {
		t.Fatal("foreign generation changed deadline", err)
	}
	if got, err = s.IngressSourceRetry(ctx, other, generation); err != nil || !got.IsZero() {
		t.Fatal("unrelated source inherited limit", err)
	}
}

func TestPostgreSQLIngressStatusExposesOnlySafeErrorCounts(t *testing.T) {
	s, ctx, r := projectionStore(t)
	p, err := s.StageMailbox(ctx, r, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, r.ID, p.Revision, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	seedUpgradedIngressSource(t, s, ctx, source, generation)
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM mail.ingress_message WHERE source_id=$1`, `DELETE FROM mail.ingress_binding WHERE source_id=$1`, `DELETE FROM mail.ingress_poll WHERE source_id=$1`} {
			if _, e := s.DB.ExecContext(context.Background(), q, source); e != nil {
				t.Error(e)
			}
		}
	})
	b := IngressBinding{SourceID: source, Generation: generation, Address: r.DefaultAddress, ClaimVersion: r.Addresses[0].Version, MailboxID: r.ID, OwnerAnchor: r.OwnerAnchor, FirstSequence: 1}
	if err = s.ConfirmIngressBinding(ctx, b); err != nil {
		t.Fatal(err)
	}
	codes := []string{"source-authentication", "source-rate-limited", "source-copy-expired", "source-missing", "remote-private-detail"}
	for index, code := range codes {
		o := IngressObservation{SourceID: source, Generation: generation, MessageID: fmt.Sprintf("status-%d", index), MailboxID: r.ID, OwnerAnchor: r.OwnerAnchor, AcceptedAddress: r.DefaultAddress, ClaimVersion: b.ClaimVersion, EnvelopeFrom: "sender@example.test", Sequence: int64(index + 1), Bytes: 10, ETag: "fixture", ReceivedAt: time.Now().UTC()}
		task, err := s.StageIngress(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.DB.ExecContext(ctx, `UPDATE mail.ingress_message SET last_error=$2 WHERE id=$1`, task.ID, code); err != nil {
			t.Fatal(err)
		}
	}
	status, err := s.IngressSummary(ctx, source, generation)
	if err != nil || status.Backlog != 5 || status.TaskErrors != 5 || status.NextAttempt == nil {
		t.Fatal("status omitted actual pending tasks", err)
	}
	for _, code := range []string{"source-authentication", "source-rate-limited", "source-copy-expired", "source-missing", "unknown-error"} {
		if status.ErrorCounts[code] != 1 {
			t.Fatal("missing safe error class", code)
		}
	}
	raw, err := json.Marshal(status)
	if err != nil || strings.Contains(string(raw), "remote-private-detail") || strings.Contains(string(raw), r.DefaultAddress) || strings.Contains(string(raw), r.ID) {
		t.Fatal("private message details escaped summary")
	}
}
