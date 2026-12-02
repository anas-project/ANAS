// TEST_CASES: MAILMOD-T-117
package ingress

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type pendingNative struct {
	Native
	r       dms.IntakeReceipt
	e       error
	imports int
}

func (n *pendingNative) IntakeStatus(context.Context, string) (dms.IntakeReceipt, error) {
	return n.r, n.e
}
func (n *pendingNative) Intake(context.Context, dms.IntakeMetadata, io.Reader) (dms.IntakeReceipt, error) {
	n.imports++
	return n.r, n.e
}

func TestNativePendingConsumerKeepsFailureAndACKBoundaries(t *testing.T) {
	for _, mode := range []string{"prepared", "submitting", "queued", "typed", "unavailable", "io", "joined-pending", "wrapped-pending", "unknown", "retryable", "rejected", "wrong-id", "wrong-box", "wrong-digest", "released", "typed-wrong-check", "typed-wrong-code", "ack-pending", "ledger-failed"} {
		t.Run(mode, func(t *testing.T) {
			raw := []byte("From: sender@example.test\r\n\r\ncontrolled original\r\n")
			sum := sha256.Sum256(raw)
			digest := hex.EncodeToString(sum[:])
			o := store.IngressObservation{SourceID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222", MessageID: "stable-one", MailboxID: "33333333-3333-4333-8333-333333333333", Bytes: int64(len(raw))}
			task := store.IngressTask{ID: o.Key(), Lease: "44444444-4444-4444-8444-444444444444", SHA256: digest, Phase: "native", Observation: o}
			l := &historyTaskLedger{task: task}
			source := &historyTaskSource{}
			n := &pendingNative{r: dms.IntakeReceipt{ID: task.ID, MailboxID: o.MailboxID, SHA256: digest, State: "queued", Check: "native-delivery", SMTPCode: 250}}
			wantPending := mode == "prepared" || mode == "submitting" || mode == "queued" || mode == "typed"
			switch mode {
			case "prepared", "submitting":
				n.r.State = mode
			case "typed":
				n.e = dms.ErrIntakePending
			case "unavailable":
				n.e = dms.ErrUnavailable
			case "io":
				n.e = io.ErrUnexpectedEOF
			case "joined-pending":
				n.e = errors.Join(dms.ErrIntakePending, io.ErrUnexpectedEOF)
			case "wrapped-pending":
				n.e = errors.Join(dms.ErrIntakePending)
			case "unknown", "retryable", "rejected":
				n.r.State = mode
			case "wrong-id":
				n.r.ID = strings.Repeat("f", 64)
			case "wrong-box":
				n.r.MailboxID = "55555555-5555-4555-8555-555555555555"
			case "wrong-digest":
				n.r.SHA256 = strings.Repeat("f", 64)
			case "released":
				n.r.RawReleased = true
			case "typed-wrong-check":
				n.e = dms.ErrIntakePending
				n.r.Check = "smtp-ack"
			case "typed-wrong-code":
				n.e = dms.ErrIntakePending
				n.r.SMTPCode = 0
			case "ack-pending":
				n.e = dms.ErrIntakePending
				task.Phase = "ack"
				task.NativeState = "stored"
				l.task = task
			case "ledger-failed":
				n.e = dms.ErrIntakePending
				l.task.Lease = "55555555-5555-4555-8555-555555555555"
			}
			directory := t.TempDir()
			if e := os.Chmod(directory, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(directory, task.ID+".eml"), raw, 0600); e != nil {
				t.Fatal(e)
			}
			if e := privateDirectory(directory); e != nil {
				t.Fatal("staging directory fixture", e)
			}
			staged, verifyErr := verifyFile(filepath.Join(directory, task.ID+".eml"), o.Bytes, digest)
			if verifyErr != nil {
				t.Fatal("staging bytes fixture", verifyErr)
			}
			staged.Close()
			c := Consumer{Ledger: l, Native: n, Source: source, Directory: directory}
			got, code, e := c.runTask(t.Context(), task)
			if wantPending {
				if e != nil || code != "" || got.Phase != "native" || got.Lease != task.Lease || l.task.NativeState != n.r.State {
					t.Fatal("normal waiting changed task/lease or failure", mode, code, e)
				}
			} else if e == nil || code == "" {
				t.Fatal("actual failure was suppressed", mode)
			}
			if len(source.acknowledgements) != 0 {
				t.Fatal("non-final receipt acknowledged")
			}
			expectedImports := 0
			if n.r.State == "prepared" || n.r.State == "retryable" {
				expectedImports = 1
			}
			if n.imports != expectedImports {
				t.Fatal("original reconciliation/resubmission policy changed", mode, n.imports)
			}
		})
	}
}
