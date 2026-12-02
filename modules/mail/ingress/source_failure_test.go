// TEST_CASES: MAILMOD-T-106, MAILMOD-T-117
package ingress

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestSourceCopyFailureRequiresExactAuthenticatedItemShape(t *testing.T) {
	c := &SourceClient{cfg: SourceConfig{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222"}}
	target := "33333333-3333-4333-8333-333333333333"
	path := "/v1/messages/one/raw?target=" + target
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	for _, mode := range []string{"retention", "pressure", "unknown", "wrong-source", "wrong-generation", "wrong-message", "wrong-target", "future", "missing-time", "unknown-reason", "unknown-with-time", "extra-field", "duplicate-field", "plain", "too-large", "wrong-media", "metadata", "ack", "list", "404", "401"} {
		t.Run(mode, func(t *testing.T) {
			v := map[string]any{"schema": sourceFailureSchema, "source_id": c.cfg.ID, "generation": c.cfg.Generation, "message_id": "one", "mailbox_id": target, "error": "copy-expired", "reason": "retention-window-elapsed", "occurred_at": at}
			p, status, media := path, http.StatusGone, "application/json"
			known := mode == "retention" || mode == "pressure" || mode == "metadata"
			switch mode {
			case "pressure":
				v["reason"] = "capacity-pressure"
			case "unknown":
				v["reason"], v["occurred_at"] = "unknown", nil
			case "wrong-source":
				v["source_id"] = target
			case "wrong-generation":
				v["generation"] = target
			case "wrong-message":
				v["message_id"] = "other"
			case "wrong-target":
				v["mailbox_id"] = c.cfg.ID
			case "future":
				v["occurred_at"] = at.Add(time.Hour)
			case "missing-time":
				delete(v, "occurred_at")
			case "unknown-reason":
				v["reason"] = "private-untrusted-reason"
			case "unknown-with-time":
				v["reason"] = "unknown"
			case "extra-field":
				v["detail"] = "private-untrusted-detail"
			case "wrong-media":
				media = "text/plain"
			case "metadata":
				p = "/v1/messages/one?target=" + target
			case "ack":
				p = "/v1/messages/one/ack?target=" + target
			case "list":
				p = "/v1/messages?limit=100"
			case "404":
				status = 404
			case "401":
				status = 401
			}
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal("fixture encoding")
			}
			if mode == "duplicate-field" {
				raw = []byte(strings.TrimSuffix(string(raw), "}") + `,"reason":"retention-window-elapsed"}`)
			}
			if mode == "plain" {
				raw = []byte("private-untrusted-detail")
			}
			if mode == "too-large" {
				raw = append(raw, []byte(strings.Repeat(" ", 2049))...)
			}
			response := &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{media}}, Body: io.NopCloser(strings.NewReader(string(raw)))}
			got := c.sourceResponseError(response, p)
			var failure *SourceCopyFailure
			if known {
				if !errors.Is(got, ErrGone) || !errors.As(got, &failure) || failure.Reason != v["reason"] || failure.OccurredAt == nil || !failure.OccurredAt.Equal(at) {
					t.Fatal("bound cause not retained")
				}
			} else if mode == "unknown" {
				if !errors.As(got, &failure) || failure.Reason != "unknown" || failure.OccurredAt != nil {
					t.Fatal("unknown cause invented")
				}
			} else if errors.As(got, &failure) || !errors.Is(got, sourceStatus(status)) {
				t.Fatal("unbound cause or legacy classification changed")
			}
			if strings.Contains(got.Error(), "private") {
				t.Fatal("untrusted error text escaped")
			}
		})
	}
}

type historyTaskLedger struct {
	Ledger
	task        store.IngressTask
	failCleanup bool
}

func (l *historyTaskLedger) AdvanceIngress(_ context.Context, t store.IngressTask, phase, digest, native string) (store.IngressTask, error) {
	if t.ID != l.task.ID || t.Lease != l.task.Lease || t.Phase != l.task.Phase {
		return store.IngressTask{}, store.ErrIngressChanged
	}
	if phase == "cleanup" && l.failCleanup {
		l.failCleanup = false
		return store.IngressTask{}, errors.New("controlled history transaction failure")
	}
	l.task.Phase, l.task.SHA256, l.task.NativeState = phase, digest, native
	return l.task, nil
}

type historyTaskNative struct {
	Native
	receipt dms.IntakeReceipt
	imports int
}

func (n *historyTaskNative) IntakeStatus(context.Context, string) (dms.IntakeReceipt, error) {
	return n.receipt, nil
}
func (n *historyTaskNative) Intake(context.Context, dms.IntakeMetadata, io.Reader) (dms.IntakeReceipt, error) {
	n.imports++
	return n.receipt, nil
}
func (n *historyTaskNative) ReleaseIntake(context.Context, dms.IntakeReceipt) (dms.IntakeReceipt, error) {
	out := n.receipt
	out.RawReleased = true
	return out, nil
}

type historyTaskSource struct {
	Source
	acknowledgements []dms.IntakeReceipt
	unknown          bool
}

func (s *historyTaskSource) Acknowledge(_ context.Context, _ SourceMessage, r dms.IntakeReceipt) error {
	s.acknowledgements = append(s.acknowledgements, r)
	if s.unknown {
		s.unknown = false
		return ErrUnavailable
	}
	return nil
}

func TestSourceUnknownACKAndHistoryFailureReconcileWithoutNativeResubmit(t *testing.T) {
	o := store.IngressObservation{SourceID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222", MessageID: "stable-one", MailboxID: "33333333-3333-4333-8333-333333333333"}
	task := store.IngressTask{ID: o.Key(), Lease: "44444444-4444-4444-8444-444444444444", SHA256: strings.Repeat("a", 64), Phase: "ack", NativeState: "stored", Observation: o}
	ledger := &historyTaskLedger{task: task, failCleanup: true}
	native := &historyTaskNative{receipt: dms.IntakeReceipt{ID: task.ID, MailboxID: o.MailboxID, SHA256: task.SHA256, State: "stored"}}
	source := &historyTaskSource{unknown: true}
	c := Consumer{Ledger: ledger, Native: native, Source: source, Directory: t.TempDir()}
	if _, code, err := c.runTask(t.Context(), ledger.task); err == nil || code != "source-unavailable" || ledger.task.Phase != "ack" {
		t.Fatal("unknown ACK was advanced")
	}
	if _, code, err := c.runTask(t.Context(), ledger.task); err == nil || code != "ledger-unavailable" || ledger.task.Phase != "ack" {
		t.Fatal("history failure falsely committed ACK phase")
	}
	got, code, err := c.runTask(t.Context(), ledger.task)
	if err != nil || code != "" || got.Phase != "complete" || native.imports != 0 || len(source.acknowledgements) != 3 {
		t.Fatal("history retry altered native reconciliation")
	}
	for _, receipt := range source.acknowledgements {
		if receipt.ID != task.ID || receipt.MailboxID != o.MailboxID || receipt.SHA256 != task.SHA256 {
			t.Fatal("retry changed acknowledged immutable message")
		}
	}
}

func TestSourceObservationSeparatesRemote429FromLocalRetryWait(t *testing.T) {
	started := time.Now().UTC()
	until := started.Add(24 * time.Hour)
	for _, remote := range []bool{true, false} {
		detail := FailureDetails(errors.Join(&SourceRateLimit{Until: until, RemoteObserved: remote}, ErrUnavailable), started)
		if detail.LocalRetryWait == remote || detail.StartedAt == nil || !detail.StartedAt.Equal(started) {
			t.Fatal("observation origin lost")
		}
		if remote && (detail.RetryUntil == nil || !detail.RetryUntil.Equal(until)) || !remote && detail.RetryUntil != nil {
			t.Fatal("local wait counted as remote deadline")
		}
	}
	unknown := FailureDetails(ErrGone, started)
	if unknown.Reason != "" || unknown.OccurredAt != nil {
		t.Fatal("plain410 acquired a cleanup reason")
	}
	known := FailureDetails(&SourceCopyFailure{Reason: "capacity-pressure", OccurredAt: &started}, started)
	if known.Reason != "capacity-pressure" || known.OccurredAt == nil || !known.OccurredAt.Equal(started) {
		t.Fatal("authenticated source decision lost")
	}
}
