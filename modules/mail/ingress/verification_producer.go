package ingress

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// This production adapter uses only normal Source.Download and DMS results.
// No HTTP handler can inject a match, raw digest or native delivery receipt.
// Production prepareIngress passes the concrete Store implementing all methods.
type canaryAdmissionLedger interface {
	IngressTaskAdmission(context.Context, store.IngressTask) (store.IngressAdmission, error)
	ChooseIngressCanary(context.Context, store.IngressTask, io.Reader) (store.IngressAdmission, error)
	BeginIngressCanaryNative(context.Context, store.IngressTask) (time.Time, error)
	RecordIngressCanaryDelivery(context.Context, store.IngressTask, store.IngressCanaryNativeObservation) error
	ReleaseIngressHeldRaw(context.Context, store.IngressTask) error
}

func (c *Consumer) taskAdmission(ctx context.Context, t store.IngressTask) (store.IngressAdmission, error) {
	if ledger, ok := c.Ledger.(canaryAdmissionLedger); ok {
		return ledger.IngressTaskAdmission(ctx, t)
	}
	// Non-Store ledgers remain useful protocol adapters. They cannot create or
	// persist a production staged source; the concrete Store guards every phase.
	return store.IngressAdmission{State: "ordinary", Download: true, Native: true}, nil
}
func (c *Consumer) discardHeldRaw(ctx context.Context, t store.IngressTask, a store.IngressAdmission) error {
	ledger, ok := c.Ledger.(canaryAdmissionLedger)
	if !ok || !a.DiscardRaw {
		return store.ErrIngressHeld
	}
	path := filepath.Join(c.Directory, t.ID+".eml")
	info, e := os.Lstat(path)
	if e == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return ErrIntegrity
		}
		// If a prior download returned before its classification commit, the full
		// independently verified byte count/hash still prevents deleting a changed
		// file. No path supplied by a browser is ever used here.
		expected := a.RawSHA256
		if expected == "" && t.Phase == "download" {
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			classified, e := ledger.ChooseIngressCanary(ctx, t, f)
			f.Close()
			if e != nil {
				return e
			}
			if classified.Native || !classified.DiscardRaw {
				return ErrIdentity
			}
			expected = classified.RawSHA256
		}
		if expected == "" {
			expected = t.SHA256
		}
		if expected == "" {
			expected = t.Observation.ExpectedSHA256
		}
		f, e := verifyFile(path, t.Observation.Bytes, expected)
		if e != nil {
			return e
		}
		f.Close()
		if e = os.Remove(path); e != nil {
			return e
		}
		if e = syncDir(c.Directory); e != nil {
			return e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return ledger.ReleaseIngressHeldRaw(ctx, t)
}
func (c *Consumer) chooseCanary(ctx context.Context, t store.IngressTask, digest string) (store.IngressAdmission, error) {
	ledger, ok := c.Ledger.(canaryAdmissionLedger)
	if !ok {
		return store.IngressAdmission{State: "ordinary", Download: true, Native: true}, nil
	}
	f, e := verifyFile(filepath.Join(c.Directory, t.ID+".eml"), t.Observation.Bytes, digest)
	if e != nil {
		return store.IngressAdmission{}, e
	}
	defer f.Close()
	return ledger.ChooseIngressCanary(ctx, t, f)
}
func (c *Consumer) recordCanaryNative(ctx context.Context, t store.IngressTask, r dms.IntakeReceipt, started time.Time) error {
	if ledger, ok := c.Ledger.(canaryAdmissionLedger); ok {
		if !receiptMatches(t, r) {
			return ErrIdentity
		}
		return ledger.RecordIngressCanaryDelivery(ctx, t, store.IngressCanaryNativeObservation{ID: r.ID, MailboxID: r.MailboxID, SHA256: r.SHA256, State: r.State, Check: r.Check, SMTPCode: r.SMTPCode, RawReleased: r.RawReleased, StartedAt: started, ObservedAt: time.Now().UTC()})
	}
	return nil
}
