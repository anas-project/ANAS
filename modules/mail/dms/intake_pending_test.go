// TEST_CASES: MAILMOD-T-117
package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativePendingRequiresExactPrivateProof(t *testing.T) {
	for _, mode := range []string{"valid", "queue-io", "wrong-queue-token", "missing-ready", "corrupt-input", "corrupt-filtered", "public-ready", "symlink-started", "unknown-attempt", "quota", "temporary", "rejected", "orphan-delivery", "corrupt-completed", "missing-intent", "foreign-intent", "native-readback-failed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			f := NewPendingChainFixture(t)
			if f.InitialError != ErrIntakePending || f.Initial.State != "queued" {
				t.Fatal("valid controlled producer did not report typed pending", f.InitialError)
			}
			dir := filepath.Join(f.proof.root, f.record.DeliveryToken)
			write := func(name string, raw []byte) {
				t.Helper()
				if e := os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
					t.Fatal(e)
				}
			}
			ctx := t.Context()
			switch mode {
			case "queue-io":
				f.queueMode = "io"
			case "wrong-queue-token":
				f.queueMode = "wrong-token"
			case "missing-ready":
				if e := os.Remove(filepath.Join(dir, "ready.json")); e != nil {
					t.Fatal(e)
				}
			case "corrupt-input":
				write("input.eml", []byte("corrupt"))
			case "corrupt-filtered":
				write("filtered.eml", []byte("corrupt"))
			case "public-ready":
				if e := os.Chmod(filepath.Join(dir, "ready.json"), 0644); e != nil {
					t.Fatal(e)
				}
			case "symlink-started":
				if e := os.Symlink(filepath.Join(dir, "ready.json"), filepath.Join(dir, "started.json")); e != nil {
					t.Fatal(e)
				}
			case "orphan-delivery":
				write("delivery.eml", []byte("orphan"))
			case "corrupt-completed":
				write("completed.json", []byte("{}"))
			case "missing-intent":
				if e := os.Remove(filepath.Join(dir, "intent.json")); e != nil {
					t.Fatal(e)
				}
			case "foreign-intent":
				in, _, e := f.proof.intent(f.record.DeliveryToken)
				if e != nil {
					t.Fatal(e)
				}
				in.Metadata.OwnerAnchor = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
				b, _ := json.Marshal(in)
				write("intent.json", b)
			case "native-readback-failed":
				f.Adapter.probe = func(context.Context, map[string]entry) error { return ErrUnavailable }
			case "cancelled":
				c, stop := context.WithCancel(ctx)
				stop()
				ctx = c
			case "unknown-attempt", "quota", "temporary", "rejected":
				result := proofNativeResult{0, "unknown", false}
				switch mode {
				case "quota":
					result = proofNativeResult{552, "quota", false}
				case "temporary":
					result = proofNativeResult{451, "temporary", true}
				case "rejected":
					result = proofNativeResult{550, "rejected", false}
				}
				incoming := append([]byte("Received: controlled local trace\r\n"), f.transport...)
				if code := f.proof.deliver(f.record.DeliveryToken, f.target, incoming, func(string, []byte) proofNativeResult { return result }); code != 451 {
					t.Fatal("controlled failure did not remain nonfinal")
				}
			}
			receipt, e := f.Client.IntakeStatus(ctx, f.Metadata.Key())
			if mode == "valid" {
				if e != ErrIntakePending || !intakePendingReceipt(receipt) {
					t.Fatal("normal pending rejected", e)
				}
			} else if e == nil || e == ErrIntakePending {
				t.Fatal("failure became normal pending", mode, e)
			}
			if f.Submissions != 1 {
				t.Fatal("status observation resubmitted")
			}
		})
	}
}

func TestNativePendingInFlightIsNotRecoveredFromDisk(t *testing.T) {
	f := NewPendingChainFixture(t)
	incoming := append([]byte("Received: controlled local trace\r\n"), f.transport...)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan int, 1)
	go func() {
		done <- f.proof.deliver(f.record.DeliveryToken, f.target, incoming, func(string, []byte) proofNativeResult {
			close(entered)
			<-release
			return proofNativeResult{250, "processed", false}
		})
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("native boundary did not start")
	}
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	if r, e := f.Client.IntakeStatus(t.Context(), f.Metadata.Key()); e != ErrIntakePending || r.State != "queued" {
		t.Fatal("live exact native call became failure", e)
	}
	original := f.proof
	restarted := &nativeProof{root: original.root, intakeRoot: original.intakeRoot, capacity: original.capacity}
	f.Adapter.nativeProof = restarted
	if _, e := f.Client.IntakeStatus(t.Context(), f.Metadata.Key()); e == nil || e == ErrIntakePending {
		t.Fatal("disk-only started attempt became live")
	}
	f.Adapter.nativeProof = original
	close(release)
	select {
	case code := <-done:
		if code != 250 {
			t.Fatal("native completion changed")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("native boundary did not finish")
	}
	original.mu.Lock()
	active := len(original.activeNative)
	original.mu.Unlock()
	if active != 0 {
		t.Fatal("completed native invocation remained active")
	}
	// The queue can still be visible in the same observation window after the
	// completion proof commits. This conservative response remains non-final.
	if r, e := f.Client.IntakeStatus(t.Context(), f.Metadata.Key()); e != ErrIntakePending || r.State != "queued" {
		t.Fatal("completion/queue race fabricated failure", e)
	}
	t.Run("panic-clears-only-ephemeral-marker", func(t *testing.T) {
		x := NewPendingChainFixture(t)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("controlled interruption missing")
				}
			}()
			x.proof.deliver(x.record.DeliveryToken, x.target, append([]byte("Received: controlled local trace\r\n"), x.transport...), func(string, []byte) proofNativeResult { panic("controlled interruption") })
		}()
		x.proof.mu.Lock()
		active := len(x.proof.activeNative)
		x.proof.mu.Unlock()
		if active != 0 {
			t.Fatal("interrupted invocation remained active")
		}
		if _, e := x.Client.IntakeStatus(t.Context(), x.Metadata.Key()); e == nil || e == ErrIntakePending {
			t.Fatal("ambiguous interrupted native call hidden")
		}
	})
}

func TestNativePendingWireRequiresExactNonfinalCategory(t *testing.T) {
	f := NewPendingChainFixture(t)
	r := f.Initial
	for _, mode := range []string{"valid", "http200", "http202", "http500", "old-error", "empty-error", "wrong-check", "wrong-code", "released", "prepared", "submitting", "unknown", "retryable", "rejected", "stored", "processed", "wrong-id", "wrong-mailbox", "wrong-digest", "unknown-field", "read-failure"} {
		t.Run(mode, func(t *testing.T) {
			out := r
			status := 503
			category := "intake-pending"
			switch mode {
			case "http200":
				status = 200
			case "http202":
				status = 202
			case "http500":
				status = 500
			case "old-error":
				category = "intake-not-confirmed"
			case "empty-error":
				category = ""
			case "wrong-check":
				out.Check = "smtp-ack"
			case "wrong-code":
				out.SMTPCode = 0
			case "released":
				out.RawReleased = true
			case "prepared", "submitting", "unknown", "retryable", "rejected", "stored", "processed":
				out.State = mode
			case "wrong-id":
				out.ID = strings.Repeat("f", 64)
			case "wrong-mailbox":
				out.MailboxID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
			case "wrong-digest":
				out.SHA256 = strings.Repeat("f", 64)
			}
			raw, _ := json.Marshal(struct {
				IntakeReceipt
				Error string `json:"error"`
			}{out, category})
			if mode == "unknown-field" {
				raw = append(raw[:len(raw)-1], []byte(",\"unexpected\":true}")...)
			}
			var body io.ReadCloser = io.NopCloser(bytes.NewReader(raw))
			if mode == "read-failure" {
				body = io.NopCloser(pendingErrorReader{})
			}
			got, e := f.Client.decodeIntake(&http.Response{StatusCode: status, Body: body}, r.ID, &f.Metadata)
			if mode == "valid" {
				if e != ErrIntakePending || got != r {
					t.Fatal("exact pending category rejected")
				}
			} else if e == nil || e == ErrIntakePending {
				t.Fatal("non-exact wire category accepted", mode)
			}
		})
	}
	if errors.Is(ErrIntakePending, ErrUnavailable) {
		t.Fatal("pending aliases unavailable")
	}
}

type pendingErrorReader struct{}

func (pendingErrorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
