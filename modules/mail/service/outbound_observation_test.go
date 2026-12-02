// TEST_CASES: MAILMOD-T-107
package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type outboundCollectorStore struct {
	claim                        store.OutboundObservationClaim
	claimErr, commitErr, failErr error
	claims, commits, failures    int
	commit                       store.OutboundObservationBatch
	failureCode                  string
	budgetsValid                 bool
	committed                    chan int
}

func boundedOutboundContext(ctx context.Context, limit time.Duration) bool {
	until, ok := ctx.Deadline()
	return ok && time.Until(until) <= limit && time.Until(until) > 0
}
func (s *outboundCollectorStore) ClaimOutboundObservation(ctx context.Context) (store.OutboundObservationClaim, error) {
	s.claims++
	s.budgetsValid = s.budgetsValid && boundedOutboundContext(ctx, 2*time.Second)
	return s.claim, s.claimErr
}
func (s *outboundCollectorStore) CommitOutboundObservation(ctx context.Context, c store.OutboundObservationClaim, b store.OutboundObservationBatch) error {
	s.commits++
	s.budgetsValid = s.budgetsValid && boundedOutboundContext(ctx, 3*time.Second) && c.Token == s.claim.Token && c.Version == s.claim.Version && c.Cursor == s.claim.Cursor
	s.commit = b
	if s.committed != nil {
		s.committed <- s.commits
	}
	return s.commitErr
}
func (s *outboundCollectorStore) FailOutboundObservation(ctx context.Context, c store.OutboundObservationClaim, code string) error {
	s.failures++
	s.budgetsValid = s.budgetsValid && boundedOutboundContext(ctx, 3*time.Second) && c.Token == s.claim.Token
	s.failureCode = code
	return s.failErr
}

type outboundCollectorNative struct {
	batch       dms.OutboundObservationBatch
	err         error
	reads       int
	cursor      string
	budgetValid bool
}

func (n *outboundCollectorNative) ReadOutboundObservations(ctx context.Context, cursor string) (dms.OutboundObservationBatch, error) {
	n.reads++
	n.cursor = cursor
	n.budgetValid = n.budgetValid && boundedOutboundContext(ctx, 20*time.Second)
	return n.batch, n.err
}
func outboundCollectorFixture() (*outboundCollectorStore, *outboundCollectorNative) {
	now := time.Now().UTC()
	at := now.Add(-time.Second)
	code, dsn := 451, "4.7.0"
	data := &outboundCollectorStore{claim: store.OutboundObservationClaim{Token: "aaaaaaaa-1111-4111-8111-111111111111", Version: 4, Cursor: "actual-committed-cursor"}, budgetsValid: true}
	native := &outboundCollectorNative{budgetValid: true, batch: dms.OutboundObservationBatch{Schema: store.OutboundObservationSchema,
		SourceID: "bbbbbbbb-2222-4222-8222-222222222222", SegmentID: "cccccccc-3333-4333-8333-333333333333", SourceStartedAt: now.Add(-time.Hour),
		CursorBefore: data.claim.Cursor, CursorAfter: "observed-next-cursor", ReadStartedAt: now, CheckedAt: now, Coverage: "continuous", HasMore: true,
		Events: []dms.OutboundObservationEvent{{Offset: 123, NativeAt: &at, Kind: "temporary-failure", Category: "rate-limit-reported", SMTPCode: &code, EnhancedStatus: &dsn, ClassificationSource: "upstream-reported"}}}}
	return data, native
}

func TestOutboundObservationCollectorSingleClaimReadAndAtomicCommit(t *testing.T) {
	for _, mode := range []string{"success", "busy", "claim-failed", "read-failed", "wrong-cursor", "nil-events", "oversized-events", "commit-conflict", "commit-invalid", "lease-changed", "commit-unknown", "failure-persistence-unavailable", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			data, native := outboundCollectorFixture()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "busy":
				data.claimErr = store.ErrOutboundObservationBusy
			case "claim-failed":
				data.claimErr = errors.New("private-database-detail")
			case "read-failed":
				native.err = errors.New("private-native-detail")
			case "wrong-cursor":
				native.batch.CursorBefore = "unclaimed-cursor"
			case "nil-events":
				native.batch.Events = nil
			case "oversized-events":
				native.batch.Events = make([]dms.OutboundObservationEvent, 201)
			case "commit-conflict":
				data.commitErr = store.ErrOutboundObservationConflict
			case "commit-invalid":
				data.commitErr = store.ErrOutboundObservationInvalid
			case "lease-changed":
				data.commitErr = store.ErrOutboundObservationChanged
			case "commit-unknown":
				data.commitErr = errors.New("private-commit-reply-lost")
			case "failure-persistence-unavailable":
				native.err = errors.New("private-read-failed")
				data.failErr = errors.New("private-write-failed")
			case "cancelled":
				cancel()
			}
			err := collectOutboundObservationOnce(ctx, data, native)
			if err != nil && strings.Contains(err.Error(), "private-") {
				t.Fatal("collector returned raw detail")
			}
			if native.reads > 1 || data.commits > 1 || data.failures > 1 {
				t.Fatal("collector retried within an attempt")
			}
			if !data.budgetsValid || !native.budgetValid {
				t.Fatal("bounded claim/read/persist contract")
			}
			if mode == "cancelled" {
				if data.claims != 0 || native.reads != 0 {
					t.Fatal("cancelled collector did work")
				}
				return
			}
			if data.claims != 1 {
				t.Fatal("claim count")
			}
			if mode == "busy" || mode == "claim-failed" {
				if native.reads != 0 || data.commits != 0 || data.failures != 0 {
					t.Fatal("unclaimed read/mutation")
				}
				return
			}
			if native.reads != 1 || native.cursor != data.claim.Cursor {
				t.Fatal("reader did not use exact committed cursor")
			}
			wants := map[string]string{"read-failed": "native-read-unavailable", "wrong-cursor": "native-response-invalid", "nil-events": "native-response-invalid", "oversized-events": "native-response-invalid", "commit-conflict": "observation-conflict", "commit-invalid": "native-response-invalid", "commit-unknown": "observation-store-unavailable", "failure-persistence-unavailable": "native-read-unavailable"}
			if want, ok := wants[mode]; ok {
				if data.failures != 1 || data.failureCode != want || err == nil {
					t.Fatal("failure code/persistence boundary")
				}
				return
			}
			if data.failures != 0 || data.commits != 1 {
				t.Fatal("success/fenced commit changed failure state")
			}
			if mode == "lease-changed" {
				if !errors.Is(err, store.ErrOutboundObservationChanged) {
					t.Fatal("fence lost")
				}
				return
			}
			if err != nil || !data.commit.HasMore || len(data.commit.Events) != 1 || data.commit.Events[0].Category != "rate-limit-reported" || data.commit.Events[0].ClassificationSource != "upstream-reported" || data.commit.CursorAfter != native.batch.CursorAfter {
				t.Fatal("safe private batch fields lost")
			}
			// The stored DTO owns its nullable semantic fields; it does not alias a
			// later-mutated private response object.
			*native.batch.Events[0].SMTPCode = 550
			*native.batch.Events[0].EnhancedStatus = "5.0.0"
			if *data.commit.Events[0].SMTPCode != 451 || *data.commit.Events[0].EnhancedStatus != "4.7.0" {
				t.Fatal("response mutation rewrote captured event")
			}
		})
	}
}

func TestOutboundObservationCollectorDoesNotDrainHasMoreOrWakeFromUI(t *testing.T) {
	if outboundObservationInterval != time.Minute || outboundObservationAttemptBudget != 25*time.Second || store.OutboundObservationLeaseDuration != 2*time.Minute {
		t.Fatal("review bounded collector/lease contract")
	}
	data, native := outboundCollectorFixture()
	data.committed = make(chan int, 4)
	ticks := make(chan time.Time, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { outboundObservationLoop(ctx, data, native, ticks); close(done) }()
	select {
	case n := <-data.committed:
		if n != 1 {
			t.Fatal("initial attempt count")
		}
	case <-time.After(time.Second):
		t.Fatal("initial collection missing")
	}
	select {
	case <-data.committed:
		t.Fatal("HasMore caused eager extra fetch")
	case <-time.After(30 * time.Millisecond):
	}
	ticks <- time.Now()
	select {
	case n := <-data.committed:
		if n != 2 {
			t.Fatal("tick attempt count")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduled collection missing")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("collector did not stop")
	}
	if native.reads != 2 || data.claims != 2 || data.commits != 2 || data.failures != 0 {
		t.Fatal("extra read or mutation outside two scheduled attempts")
	}
}
