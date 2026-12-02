// TEST_CASES: MAILMOD-T-119
package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/identity"
)

// The actual eventLoop reads a real local journal. Only its store, directory
// and source dependencies are controlled; no network, PG or alternate loop is
// used to stand in for the production DirectoryEvents=true path.
type eventPublicationFixture struct {
	projectionStore
	configurationDirectory
	mode                                                      string
	path                                                      string
	cancel                                                    context.CancelFunc
	trace                                                     []string
	cursor                                                    int64
	reads, publications, reconciliations, synchronizes, saves int
	cursorDeadline, publicationDeadline, reconcileDeadline    time.Time
	commitDeadline                                            time.Time
	fixtureError                                              error
}

func (f *eventPublicationFixture) DirectoryCursor(ctx context.Context) (int64, error) {
	f.reads++
	f.trace = append(f.trace, "cursor-read")
	f.cursorDeadline, _ = ctx.Deadline()
	if f.mode == "cursor-fallback" {
		return 0, errors.New("controlled cursor read unavailable")
	}
	return f.cursor, ctx.Err()
}

func (f *eventPublicationFixture) SaveDirectoryCursor(ctx context.Context, before, after int64) error {
	f.saves++
	f.trace = append(f.trace, "cursor-save")
	f.commitDeadline, _ = ctx.Deadline()
	if before != f.cursor || ctx.Err() != nil {
		f.cancel()
		return errors.New("controlled cursor CAS or context changed")
	}
	if f.mode == "cursor-save-failed" {
		f.cancel()
		return errors.New("controlled cursor acknowledgement unavailable")
	}
	f.cursor = after
	if f.mode == "irrelevant-next-event" && f.saves == 1 {
		raw, e := json.Marshal(directoryEvent{Sequence: after + 1, Operation: "Modify", DN: "CN=fixture,DC=example,DC=test", Attributes: []string{"unrelatedAttribute"}})
		if e == nil {
			var file *os.File
			file, e = os.OpenFile(f.path, os.O_APPEND|os.O_WRONLY, 0)
			if e == nil {
				_, e = file.Write(append(raw, '\n'))
				e = errors.Join(e, file.Close())
			}
		}
		if e == nil {
			return nil
		}
		f.fixtureError = e
	}
	f.cancel()
	return f.fixtureError
}

func (f *eventPublicationFixture) ObservePublicationBindings(ctx context.Context) error {
	f.publications++
	f.trace = append(f.trace, "publication")
	f.publicationDeadline, _ = ctx.Deadline()
	if f.mode == "parent-cancelled" {
		f.cancel()
		return ctx.Err()
	}
	if f.mode == "publication-failed" {
		return errors.New("controlled publication observation unavailable")
	}
	return ctx.Err()
}

func (f *eventPublicationFixture) KnownPersons(ctx context.Context) ([]string, error) {
	f.reconciliations++
	f.trace = append(f.trace, "reconcile")
	f.reconcileDeadline, _ = ctx.Deadline()
	if f.mode == "reconcile-failed" {
		f.cancel()
		return nil, errors.New("controlled directory reconciliation unavailable")
	}
	return nil, ctx.Err()
}

func (f *eventPublicationFixture) MailboxReferences(ctx context.Context) ([]identity.MailboxReference, error) {
	return nil, ctx.Err()
}

func (f *eventPublicationFixture) Synchronize(ctx context.Context, _ map[string]string) error {
	f.synchronizes++
	f.trace = append(f.trace, "synchronize")
	if f.mode == "publication-failed" || f.mode == "journal-fallback" || f.mode == "cursor-fallback" {
		// The production fallback has no successful cursor write to stop on.
		// Cancel after the actual reconciliation dependency has been reached.
		f.cancel()
		return nil
	}
	return ctx.Err()
}

func TestIngressActivationDirectoryEventPublicationCycle(t *testing.T) {
	for _, mode := range []string{"event-burst", "irrelevant-next-event", "publication-failed", "reconcile-failed", "cursor-save-failed", "journal-fallback", "cursor-fallback", "parent-cancelled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			path := filepath.Join(t.TempDir(), "events.jsonl")
			var raw []byte
			last := int64(1)
			if mode == "event-burst" {
				last = 3
			}
			for n := int64(1); n <= last; n++ {
				line, e := json.Marshal(directoryEvent{Sequence: n, Operation: "Add", DN: "CN=fixture,DC=example,DC=test", Attributes: []string{"mail"}})
				if e != nil {
					t.Fatal(e)
				}
				raw = append(raw, append(line, '\n')...)
			}
			if mode == "journal-fallback" {
				raw = []byte("{invalid-journal}\n")
			}
			if e := os.WriteFile(path, raw, 0600); e != nil {
				t.Fatal(e)
			}
			f := &eventPublicationFixture{mode: mode, path: path, cancel: cancel}
			c := mailCoordinator{store: f, directory: f, sources: f}
			done := make(chan struct{})
			go func() { defer close(done); c.eventLoop(ctx, f, path) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				cancel()
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("controlled event loop did not stop after parent cancellation")
				}
				t.Fatal("controlled event path did not complete its expected original step")
			}
			if f.fixtureError != nil {
				t.Fatal(f.fixtureError)
			}
			if f.publications != 1 {
				t.Fatalf("actual directory event path must observe publication exactly once; got %d", f.publications)
			}
			if f.reconciliations != 1 || slices.Index(f.trace, "publication") >= slices.Index(f.trace, "reconcile") {
				t.Fatalf("publication must precede one original reconciliation: %v", f.trace)
			}
			if mode == "parent-cancelled" {
				if f.synchronizes != 0 || f.saves != 0 || f.cursor != 0 || c.lastError == "" {
					t.Fatal("cancelled publication created fresh work or acknowledged an event")
				}
				return
			}
			if f.publicationDeadline.IsZero() || f.reconcileDeadline.IsZero() {
				t.Fatal("publication or reconciliation was unbounded")
			}
			if mode == "event-burst" {
				// The original event45 starts before publication. A fresh complete
				// reconcile45 must end later, not inherit its already spent deadline.
				if !f.reconcileDeadline.After(f.cursorDeadline) || f.publicationDeadline.Sub(f.cursorDeadline) > -13*time.Second || f.reconcileDeadline.Sub(f.publicationDeadline) < 13*time.Second || !f.commitDeadline.Equal(f.reconcileDeadline) {
					t.Fatal("event read, publication31, original reconcile45 and cursor context were conflated")
				}
			}
			switch mode {
			case "event-burst", "irrelevant-next-event":
				wantSaves := 1
				if mode == "irrelevant-next-event" {
					last++
					wantSaves = 2
					if f.reads != 2 {
						t.Fatal("irrelevant event did not use the real next event iteration")
					}
				}
				if f.synchronizes != 1 || f.saves != wantSaves || f.cursor != last || c.lastSuccess.IsZero() || c.lastError != "" || slices.Index(f.trace, "synchronize") >= slices.Index(f.trace, "cursor-save") {
					t.Fatalf("full success or irrelevant cursor progress changed: %v", f.trace)
				}
			case "cursor-save-failed":
				if f.synchronizes != 1 || f.saves != 1 || f.cursor != 0 || c.lastError == "" {
					t.Fatal("failed cursor acknowledgement claimed progress")
				}
			case "reconcile-failed":
				if f.synchronizes != 0 || f.saves != 0 || f.cursor != 0 || c.lastError == "" {
					t.Fatal("failed reconciliation acknowledged the journal")
				}
			default:
				if f.synchronizes != 1 || f.saves != 0 || f.cursor != 0 || c.lastError == "" {
					t.Fatal("failed publication or actual event fallback lost failure/cursor semantics")
				}
			}
		})
	}
}
