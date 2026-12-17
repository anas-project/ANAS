// TEST_CASES: MAILMOD-T-009
package ingress

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestUnsafeLocalStagingIsRejectedBeforeDownloadAndReportedAsLocal(t *testing.T) {
	path := t.TempDir()
	if e := os.Chmod(path, 0755); e != nil {
		t.Fatal(e)
	}
	// A nil source makes any attempted download fail the test. This reproduces
	// the real fixture failure without a network or native delivery dependency.
	c := Consumer{Directory: path}
	if _, e := c.stageRaw(t.Context(), store.IngressTask{}); !errors.Is(e, ErrStaging) || sourceErrorCode(e) != "local-staging-unavailable" {
		t.Fatal("unsafe staging was accepted or blamed on the source", e)
	}
}

// Poll has no native or raw operations. Embedded nil interfaces make any
// attempted download, acknowledgement or unintended ledger write fail here.
type pollLedger struct {
	Ledger
	poll     store.IngressPoll
	reject   error
	staged   []string
	code     string
	advances int
}

func (l *pollLedger) ClaimIngressPoll(context.Context, string, string) (store.IngressPoll, error) {
	return l.poll, nil
}
func (l *pollLedger) StageIngress(_ context.Context, o store.IngressObservation) (store.IngressTask, error) {
	if o.MessageID == "blocked" && l.reject != nil {
		return store.IngressTask{}, l.reject
	}
	l.staged = append(l.staged, o.MessageID)
	return store.IngressTask{}, nil
}
func (l *pollLedger) AdvanceIngressPoll(_ context.Context, p store.IngressPoll, cursor string, revision int64) (store.IngressPoll, error) {
	l.advances++
	p.Cursor, p.RouteRevision = cursor, revision
	l.poll = p
	return p, nil
}
func (l *pollLedger) ReleaseIngressPoll(_ context.Context, _ store.IngressPoll, code string) error {
	l.code = code
	return nil
}

func TestConsumerPollIsolatesMissingTargetOnVerifiedPageOnly(t *testing.T) {
	for _, mode := range []string{"missing-target", "malformed-peer", "duplicate-target", "ambiguous-target"} {
		t.Run(mode, func(t *testing.T) {
			src, _, _, requests := sourceFixture(t, mode)
			l := &pollLedger{}
			c := Consumer{Ledger: l, Source: src, Native: struct{ Native }{}, Directory: t.TempDir(), SourceID: src.cfg.ID, Generation: src.cfg.Generation}
			err := c.Poll(t.Context())
			if !errors.Is(err, ErrIdentity) || l.advances != 0 || requests.Load() != 1 {
				t.Fatal("unexpected fetch, cursor change or error", requests.Load(), l.advances, err)
			}
			if mode == "missing-target" {
				if !slices.Equal(l.staged, []string{"message-2"}) || l.code != "source-binding-unconfirmed" {
					t.Fatal("verified peer lost or unproven target staged", l.staged, l.code)
				}
			} else if len(l.staged) != 0 || l.code != "source-identity-changed" {
				t.Fatal("malformed page partially staged", l.staged, l.code)
			}
		})
	}
}

type pollSource struct {
	Source
	pages map[string]SourcePage
	calls []string
}

func (s *pollSource) List(_ context.Context, cursor string) (SourcePage, error) {
	s.calls = append(s.calls, cursor)
	return s.pages[cursor], nil
}

func pollFixture(t *testing.T, count int) (*Consumer, *pollSource, *pollLedger) {
	t.Helper()
	src, m := originMessageFixture(t)
	m.Origin = nil
	s := &pollSource{pages: map[string]SourcePage{}}
	for i := 0; i < count; i++ {
		key, next := strconv.Itoa(i), strconv.Itoa(i+1)
		m.Metadata.MessageID = "peer-" + key
		m.Sequence = int64(i + 1)
		p := SourcePage{SourceID: src.cfg.ID, Generation: src.cfg.Generation, RouteRevision: 1, Messages: []SourceMessage{m}}
		if i == 1 {
			bad := m
			bad.Metadata.MessageID = "blocked"
			p.Messages = []SourceMessage{bad, m}
		}
		if i+1 < count {
			p.Cursor = &next
		}
		s.pages[key] = p
	}
	l := &pollLedger{poll: store.IngressPoll{Cursor: "0"}, reject: store.ErrIngressTarget}
	c := &Consumer{Ledger: l, Source: s, Native: struct{ Native }{}, Directory: t.TempDir(), SourceID: src.cfg.ID, Generation: src.cfg.Generation}
	return c, s, l
}

func TestConsumerPollKeepsCheckpointAndScansPastTenPagesUntilRecovery(t *testing.T) {
	c, s, l := pollFixture(t, 20)
	for _, expected := range [][]string{
		{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"},
		{"1", "10", "11", "12", "13", "14", "15", "16", "17", "18"},
		{"1", "19"},
		{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
	} {
		s.calls, l.staged = nil, nil
		if err := c.Poll(t.Context()); !errors.Is(err, store.ErrIngressTarget) || l.code != "source-binding-unconfirmed" || l.poll.Cursor != "1" || l.advances != 1 {
			t.Fatal("unconfirmed record lost", err, l.code, l.poll.Cursor, l.advances)
		}
		if !slices.Equal(s.calls, expected) || len(l.staged) != len(expected) {
			t.Fatal("unexpected scan", s.calls, l.staged)
		}
		for i, cursor := range expected {
			if l.staged[i] != "peer-"+cursor {
				t.Fatal("peer skipped or unconfirmed record staged", l.staged)
			}
		}
	}
	l.reject, s.calls, l.staged = nil, nil, nil
	if err := c.Poll(t.Context()); err != nil || l.code != "" || l.poll.Cursor != "11" || len(s.calls) != 10 || s.calls[0] != "1" || s.calls[1] != "2" || l.staged[0] != "blocked" {
		t.Fatal("recovery skipped replay from the durable cursor", err, l.code, s.calls, l.staged)
	}
	if err := c.Poll(t.Context()); err != nil || l.poll.Cursor != "19" || l.advances != 20 {
		t.Fatal("did not resume normal checkpoints through tail", err, l.poll.Cursor, l.advances)
	}
}

func TestConsumerPollRestartAndNonTargetFailures(t *testing.T) {
	c, s, l := pollFixture(t, 12)
	if err := c.Poll(t.Context()); !errors.Is(err, store.ErrIngressTarget) {
		t.Fatal(err)
	}
	restarted := &Consumer{Ledger: l, Source: s, Native: c.Native, Directory: c.Directory, SourceID: c.SourceID, Generation: c.Generation}
	s.calls = nil
	if err := restarted.Poll(t.Context()); !errors.Is(err, store.ErrIngressTarget) || len(s.calls) != 10 || s.calls[0] != "1" || s.calls[1] != "2" {
		t.Fatal("restart skipped the durable cursor", err, s.calls)
	}
	for _, failure := range []error{store.ErrIngressChanged, context.DeadlineExceeded} {
		s.calls, l.staged, l.reject = nil, nil, failure
		if err := restarted.Poll(t.Context()); !errors.Is(err, failure) || !slices.Equal(s.calls, []string{"1"}) || len(l.staged) != 0 || l.advances != 1 {
			t.Fatal("source-wide or storage failure treated as a bad target", err, s.calls, l.staged)
		}
	}
}
