package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// AGENT-R-003/R-044: exercise the same transitions against both store backends.
func TestOutboxTransitions(t *testing.T) { checkOutboxTransitions(t, NewMemoryStore()) }

func checkOutboxTransitions(t *testing.T, store Store) {
	t.Helper()
	ctx := context.Background()
	t.Run("known failure survives a new outbox", func(t *testing.T) {
		key := "retry-known"
		calls := 0
		refused := errors.New("definitely not sent")
		_, err := (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error {
			calls++
			return WriteNotApplied(refused)
		})
		if !errors.Is(err, refused) {
			t.Fatalf("first write: %v", err)
		}
		for i := 0; i < 2; i++ {
			wrote, err := (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error { calls++; return nil })
			if err != nil || wrote != (i == 0) {
				t.Fatalf("retry %d: %v, %v", i, wrote, err)
			}
		}
		if calls != 2 {
			t.Fatalf("calls = %d, want one failed and one successful attempt", calls)
		}
	})
	t.Run("unknown outcome is not success or retry permission", func(t *testing.T) {
		calls := 0
		for i := 0; i < 2; i++ {
			_, err := (&Outbox{Store: store}).Do(ctx, "retry-unknown", "run", "comment", "issue", func(context.Context) error {
				calls++
				return context.DeadlineExceeded
			})
			if !errors.Is(err, ErrWriteUnresolved) {
				t.Fatalf("attempt %d swallowed unresolved outcome: %v", i, err)
			}
		}
		if calls != 1 {
			t.Fatalf("unresolved request repeated %d times", calls)
		}
	})
	t.Run("concurrent retry claims only one writer", func(t *testing.T) {
		key := "retry-concurrent"
		_, _ = (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error { return WriteNotApplied(errors.New("refused")) })
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error { close(started); <-release; return nil })
			done <- err
		}()
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("writer did not acquire retry: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("writer never started")
		}
		_, err := (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error { t.Error("concurrent duplicate write"); return nil })
		close(release)
		if !errors.Is(err, ErrWriteUnresolved) {
			t.Errorf("in-flight duplicate: %v", err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		_, err = (&Outbox{Store: store}).Do(ctx, key, "run", "comment", "other issue", func(context.Context) error { t.Error("key reused for another target"); return nil })
		if !errors.Is(err, ErrWriteConflict) {
			t.Fatalf("key conflict: %v", err)
		}
	})
}

type failWriteStore struct {
	Store
	failComplete bool
}

func (s failWriteStore) CompleteWrite(context.Context, string) error {
	return errors.New("database unavailable after remote success")
}
func (s failWriteStore) RetryWrite(ctx context.Context, key string) error {
	if s.failComplete {
		return s.Store.RetryWrite(ctx, key)
	}
	return errors.New("cannot record definitive failure")
}

func TestOutboxPersistenceFailureKeepsClaim(t *testing.T) {
	for _, remoteSucceeded := range []bool{false, true} {
		t.Run(strconv.FormatBool(remoteSucceeded), func(t *testing.T) {
			store := failWriteStore{Store: NewMemoryStore(), failComplete: remoteSucceeded}
			outbox := &Outbox{Store: store}
			calls := 0
			wrote, err := outbox.Do(context.Background(), "key", "run", "comment", "issue", func(context.Context) error {
				calls++
				if !remoteSucceeded {
					return WriteNotApplied(errors.New("refused"))
				}
				return nil
			})
			if err == nil || wrote != remoteSucceeded {
				t.Fatalf("first write: %v, %v", wrote, err)
			}
			_, err = outbox.Do(context.Background(), "key", "run", "comment", "issue", func(context.Context) error { calls++; return nil })
			if !errors.Is(err, ErrWriteUnresolved) || calls != 1 {
				t.Fatalf("retry: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestOutboxHTTPFailuresDistinguishRefusalFromUnknown(t *testing.T) {
	for _, status := range []int{401, 403, 429, 400, 500, 502} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			calls := 0
			admin, _, _ := newStubClient(t, func(recordedRequest) (int, string) {
				calls++
				if calls == 1 {
					return status, `{"message":"failed"}`
				}
				return http.StatusCreated, `{"id":7}`
			})
			client := issuesClient{admin.(*forgejoClient)}
			outbox := &Outbox{Store: NewMemoryStore()}
			write := func(ctx context.Context) error {
				_, err := client.CreateComment(ctx, testRepo(t), 1, "reply")
				return err
			}
			if _, err := outbox.Do(context.Background(), "key", "run", "comment", "issue", write); err == nil {
				t.Fatal("failed request succeeded")
			}
			wrote, err := outbox.Do(context.Background(), "key", "run", "comment", "issue", write)
			if status == 401 || status == 403 || status == 429 {
				if err != nil || !wrote || calls != 2 {
					t.Fatalf("refusal retry: wrote=%v calls=%d err=%v", wrote, calls, err)
				}
			} else if !errors.Is(err, ErrWriteUnresolved) || calls != 1 {
				t.Fatalf("ambiguous request repeated: calls=%d err=%v", calls, err)
			}
		})
	}
}

// AGENT-R-013/R-093: pages smaller than the requested limit still need follow-up.
func TestForgejoReadsEveryPage(t *testing.T) {
	for _, size := range []int{2, 50} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			client, stub, _ := newStubClient(t, func(req recordedRequest) (int, string) {
				query, _ := url.ParseQuery(req.Query)
				page, _ := strconv.Atoi(query.Get("page"))
				if page < 1 || query.Get("limit") != "50" {
					t.Fatalf("missing pagination: %s", req.Query)
				}
				if page > 3 {
					t.Fatal("requested pages after empty page")
				}
				if page == 3 {
					return http.StatusOK, `[]`
				}
				items := []string{}
				for i := 1; i <= size; i++ {
					items = append(items, fmt.Sprintf(`{"number":%d}`, (page-1)*size+i))
				}
				return http.StatusOK, "[" + strings.Join(items, ",") + "]"
			})
			items, err := client.IssuesUpdatedSince(context.Background(), testRepo(t), time.Time{})
			if err != nil || len(items) != 2*size || len(stub.requests) != 3 {
				t.Fatalf("count=%d requests=%d err=%v", len(items), len(stub.requests), err)
			}
		})
	}
}

// The fixed Forgejo issue-comments endpoint is unpaginated; page and limit
// are ignored by the server. Do not model it after the repository issue list.
func TestForgejoCommentsReadsCompleteResponse(t *testing.T) {
	items := make([]string, 105)
	for i := range items {
		items[i] = fmt.Sprintf(`{"id":%d,"body":"comment"}`, i+1)
	}
	client, stub, _ := newStubClient(t, func(req recordedRequest) (int, string) {
		if req.Query != "" {
			t.Errorf("unpaginated endpoint got query %q", req.Query)
		}
		return http.StatusOK, "[" + strings.Join(items, ",") + "]"
	})
	comments, err := (issuesClient{client.(*forgejoClient)}).Comments(context.Background(), testRepo(t), 1)
	if err != nil || len(comments) != len(items) || len(stub.requests) != 1 {
		t.Fatalf("count=%d requests=%d err=%v", len(comments), len(stub.requests), err)
	}
}

func TestForgejoCommentsRejectsIncompleteResponse(t *testing.T) {
	for _, body := range []string{`[{"id":1},{"id":2`, `[{"id":1},` + strings.Repeat(" ", 4<<20) + `{"id":2}]`} {
		client, _, _ := newStubClient(t, func(recordedRequest) (int, string) { return http.StatusOK, body })
		comments, err := (issuesClient{client.(*forgejoClient)}).Comments(context.Background(), testRepo(t), 1)
		if err == nil || len(comments) != 0 {
			t.Fatalf("partial response accepted: count=%d err=%v", len(comments), err)
		}
	}
}

func TestFailedOrRepeatingPageDoesNotReturnPartialContext(t *testing.T) {
	for _, repeat := range []bool{false, true} {
		t.Run(strconv.FormatBool(repeat), func(t *testing.T) {
			client, _, _ := newStubClient(t, func(req recordedRequest) (int, string) {
				query, _ := url.ParseQuery(req.Query)
				if query.Get("page") == "1" || repeat {
					return http.StatusOK, `[{"id":1,"number":1,"updated_at":"2026-10-23T01:00:00Z","user":{"login":"alice"}}]`
				}
				return http.StatusServiceUnavailable, `{"message":"try later"}`
			})
			reconciler, _, store := testReconciler(t)
			reconciler.Admin = client
			before := time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC)
			if err := store.SetCursor(context.Background(), testRepo(t), before); err != nil {
				t.Fatal(err)
			}
			if _, err := reconciler.Sweep(context.Background()); err == nil {
				t.Fatal("partial sweep accepted")
			}
			after, _ := store.Cursor(context.Background(), testRepo(t))
			pending, _ := store.PendingEvents(context.Background(), 10)
			if !after.Equal(before) || len(pending) != 0 {
				t.Fatalf("partial sweep advanced: cursor=%v events=%d", after, len(pending))
			}
		})
	}
}

func TestReconciliationReplaysTheCursorTimestamp(t *testing.T) {
	reconciler, admin, store := testReconciler(t)
	ctx := context.Background()
	stamp := time.Date(2026, 10, 23, 1, 0, 0, 0, time.UTC)
	admin.addIssue(testRepo(t), 1, "alice", stamp)
	if _, err := reconciler.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	admin.addIssue(testRepo(t), 2, "alice", stamp)
	if _, err := reconciler.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	pending, _ := store.PendingEvents(ctx, 10)
	if len(pending) != 2 {
		t.Fatalf("same-timestamp update lost or duplicated: %d events", len(pending))
	}
}
