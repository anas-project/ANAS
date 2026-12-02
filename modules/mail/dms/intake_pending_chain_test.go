// TEST_CASES: MAILMOD-T-117
package dms_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type pendingChainLedger struct {
	ingress.Ledger
	task     store.IngressTask
	due      bool
	released []string
	advances []string
}

func (l *pendingChainLedger) ClaimIngress(context.Context, string) (store.IngressTask, error) {
	if !l.due {
		return store.IngressTask{}, store.ErrIngressIdle
	}
	l.due = false
	return l.task, nil
}
func (l *pendingChainLedger) AdvanceIngress(_ context.Context, t store.IngressTask, phase, digest, native string) (store.IngressTask, error) {
	if t.ID != l.task.ID || t.Lease != l.task.Lease || t.Phase != l.task.Phase || digest != l.task.SHA256 {
		return store.IngressTask{}, store.ErrIngressChanged
	}
	if phase == "ack" && native != "stored" && native != "processed" {
		return store.IngressTask{}, store.ErrIngressChanged
	}
	l.advances = append(l.advances, phase)
	l.task.Phase, l.task.NativeState = phase, native
	return l.task, nil
}
func (l *pendingChainLedger) ReleaseIngress(_ context.Context, t store.IngressTask, code string) error {
	if t.ID != l.task.ID || t.Lease != l.task.Lease {
		return store.ErrIngressChanged
	}
	l.released = append(l.released, code)
	return nil
}

type pendingChainSource struct {
	ingress.Source
	acknowledged []dms.IntakeReceipt
}

func (s *pendingChainSource) Acknowledge(_ context.Context, _ ingress.SourceMessage, r dms.IntakeReceipt) error {
	if r.State != "stored" && r.State != "processed" {
		return errors.New("nonfinal ACK")
	}
	s.acknowledged = append(s.acknowledged, r)
	return nil
}

// This same test is also compiled against the byte-identical original f6
// production files as the negative control; it has no new-symbol dependency.
func TestNativePendingProducerHTTPClientConsumer(t *testing.T) {
	f := dms.NewPendingChainFixture(t)
	m := f.Metadata
	generation := "22222222-2222-4222-8222-222222222222"
	o := store.IngressObservation{SourceID: m.SourceID, Generation: generation, MessageID: m.MessageID, MailboxID: m.MailboxID, OwnerAnchor: m.OwnerAnchor, ClaimVersion: m.ClaimVersion, AcceptedAddress: m.AcceptedAddress, EnvelopeFrom: m.EnvelopeFrom, Sequence: 1, Bytes: int64(len(f.Raw)), ExpectedSHA256: m.SHA256, ETag: "fixed-etag", ReceivedAt: time.Now().UTC()}
	l := &pendingChainLedger{task: store.IngressTask{ID: m.Key(), Lease: "44444444-4444-4444-8444-444444444444", Phase: "native", SHA256: m.SHA256, Observation: o}, due: true}
	s := &pendingChainSource{}
	c := ingress.Consumer{Ledger: l, Source: s, Native: f.Client, SourceID: m.SourceID, Generation: generation, Directory: t.TempDir()}
	if e := c.Work(t.Context()); e != nil || len(l.released) != 1 || l.released[0] != "" || l.task.Phase != "native" || l.task.NativeState != "queued" || len(s.acknowledged) != 0 || f.Submissions != 1 {
		t.Fatalf("verified native pending was recorded as failure or advanced: error=%v releases=%v phase=%s native=%s ack=%d submissions=%d", e, l.released, l.task.Phase, l.task.NativeState, len(s.acknowledged), f.Submissions)
	}
	if len(f.Exchanges) != 2 {
		t.Fatal("unexpected native requests before completion")
	}
	for _, r := range f.Exchanges {
		if r.Status != 503 || r.Category != "intake-pending" {
			t.Fatal("nonfinal wire category missing", r.Status, r.Category)
		}
	}
	f.Complete(t)
	l.due = true
	if e := c.Work(t.Context()); e != nil || l.task.Phase != "complete" || len(l.released) != 2 || l.released[1] != "" || len(s.acknowledged) != 1 || f.Submissions != 1 {
		t.Fatal("normal final receipt failed or submitted twice", e, l.task.Phase, len(s.acknowledged), f.Submissions)
	}
	acknowledged := s.acknowledged[0]
	if acknowledged.ID != m.Key() || acknowledged.MailboxID != m.MailboxID || acknowledged.SHA256 != m.SHA256 || acknowledged.State != "stored" {
		t.Fatal("ACK identity/finality changed")
	}
	if len(f.Exchanges) != 5 || f.Exchanges[2].Method != "GET" || f.Exchanges[3].Method != "GET" || f.Exchanges[4].Method != "POST" {
		t.Fatal("reconciliation/release request sequence changed")
	}
	for _, r := range f.Exchanges[2:] {
		if r.Status != 200 || r.Category != "" {
			t.Fatal("final receipt or release not successful")
		}
	}
}
