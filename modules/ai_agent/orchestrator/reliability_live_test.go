package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Each invocation owns a separate schema; never clear an existing database's
// tables. The caller must provide a dedicated test database, not production.
func isolatedPostgres(t *testing.T) func() *PostgresStore {
	t.Helper()
	dsn := os.Getenv("AI_AGENT_TEST_DSN")
	if dsn == "" {
		t.Skip("set AI_AGENT_TEST_DSN to a dedicated test database")
	}
	ctx := context.Background()
	redactor := NewRedactor(dsn)
	admin, err := OpenPostgres(ctx, dsn, redactor)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := fmt.Sprintf("agent_test_%d", time.Now().UnixNano())
	if _, err := admin.pool.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		admin.Close()
		t.Fatal(redactor.Error(err))
	}
	t.Cleanup(func() {
		defer admin.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.pool.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE"); err != nil {
			t.Errorf("clean up owned test schema: %s", redactor.Error(err))
		}
	})
	return func() *PostgresStore {
		t.Helper()
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal(redactor.Error(err))
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schemaName
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(redactor.Error(err))
		}
		store := &PostgresStore{pool: pool, redactor: redactor}
		t.Cleanup(store.Close)
		return store
	}
}

// AGENT-R-003/R-044: migrate the pre-retryable table, reconnect, and exercise
// real SQL claims. A new process must not turn unresolved work into success.
func TestPostgresOutboxMigrationAndRecovery(t *testing.T) {
	open := isolatedPostgres(t)
	store := open()
	ctx := context.Background()
	_, err := store.pool.Exec(ctx, `CREATE TABLE outbox_write (
		key TEXT PRIMARY KEY, run_id TEXT NOT NULL, kind TEXT NOT NULL,
		target TEXT NOT NULL, completed BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMPTZ NOT NULL);
		INSERT INTO outbox_write VALUES
		('legacy-pending', 'run', 'comment', 'issue', FALSE, now()),
		('legacy-done', 'run', 'comment', 'issue', TRUE, now())`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"legacy-pending", "legacy-done"} {
		fresh, err := store.ReserveWrite(ctx, OutboxWrite{Key: key, RunID: "run", Kind: "comment", Target: "issue"})
		if fresh || key == "legacy-pending" && !errors.Is(err, ErrWriteUnresolved) || key == "legacy-done" && err != nil {
			t.Fatalf("legacy %s: fresh=%v err=%v", key, fresh, err)
		}
	}
	checkOutboxTransitions(t, store)
	check := func(ctx context.Context) error { return WriteNotApplied(errors.New("not sent")) }
	if _, err := (&Outbox{Store: store}).Do(ctx, "reconnect-retry", "run", "comment", "issue", check); err == nil {
		t.Fatal("expected definitive failure")
	}
	store.Close()
	reopened := open()
	if err := reopened.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	wrote, err := (&Outbox{Store: reopened}).Do(ctx, "reconnect-retry", "run", "comment", "issue", func(context.Context) error { return nil })
	if !wrote || err != nil {
		t.Fatalf("retry after reconnect: wrote=%v err=%v", wrote, err)
	}
	for _, key := range []string{"legacy-pending", "retry-unknown"} {
		_, err := (&Outbox{Store: reopened}).Do(ctx, key, "run", "comment", "issue", func(context.Context) error {
			t.Error("reconnect repeated an unresolved write")
			return nil
		})
		if !errors.Is(err, ErrWriteUnresolved) {
			t.Fatalf("%s after reconnect: %v", key, err)
		}
	}
}

// Drop one successful response after Forgejo has performed the write. This
// simulates a lost acknowledgement, not an HTTP server stub.
type loseWriteResponse struct{ base http.RoundTripper }

func (r loseWriteResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := r.base.RoundTrip(req)
	if err == nil && req.Method == http.MethodPost && response.StatusCode == http.StatusCreated {
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return nil, errors.New("injected loss of successful response")
	}
	return response, err
}

// AGENT-R-013/R-044/R-093. Creates and deletes one uniquely named repository
// owned by the fixture user. Requires the isolated PostgreSQL and Forgejo
// fixture; credentials must not be printed or embedded in command arguments.
func TestForgejoReliabilityAgainstLiveDependencies(t *testing.T) {
	baseURL, token := os.Getenv("AI_AGENT_TEST_FORGEJO_URL"), os.Getenv("AI_AGENT_TEST_FORGEJO_TOKEN")
	if baseURL == "" || token == "" {
		t.Skip("set AI_AGENT_TEST_FORGEJO_URL/TOKEN for an isolated Forgejo fixture")
	}
	open := isolatedPostgres(t)
	store := open()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	client := NewForgejoIssues(baseURL, token, NewRedactor(token)).(issuesClient)
	var version struct{ Version string }
	if err := client.do(ctx, http.MethodGet, "/api/v1/version", nil, &version, nil, http.StatusOK); err != nil {
		t.Fatal(err)
	}
	if strings.SplitN(version.Version, "+", 2)[0] != "17.0.1" {
		t.Fatalf("need fixed Forgejo 17.0.1, got %s", version.Version)
	}
	var created Repository
	name := fmt.Sprintf("agent-reliability-%d", time.Now().UnixNano())
	if err := client.do(ctx, http.MethodPost, "/api/v1/user/repos", map[string]any{"name": name, "private": true}, &created, nil, http.StatusCreated); err != nil {
		t.Fatal(err)
	}
	repo, err := ParseRepo(created.FullName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := client.do(ctx, http.MethodDelete, client.repoPath(repo, ""), nil, nil, nil, http.StatusNoContent); err != nil {
			t.Errorf("delete owned test repository: %v", err)
		}
	})
	const count = 105 // Beyond two 50-item pages; the fixture may cap pages lower.
	wantIssues := make(map[int]bool)
	var first int
	for i := 0; i < count; i++ {
		issue, err := client.CreateIssue(ctx, repo, fmt.Sprintf("page item %d", i), "pagination fixture", nil)
		if err != nil {
			t.Fatal(err)
		}
		wantIssues[issue.Number] = true
		if i == 0 {
			first = issue.Number
		}
	}
	wantComments := make(map[int64]string)
	for i := 0; i < count; i++ {
		comment, err := client.CreateComment(ctx, repo, first, fmt.Sprintf("page comment %d", i))
		if err != nil {
			t.Fatal(err)
		}
		wantComments[comment.ID] = comment.Body
	}
	issues, err := client.IssuesUpdatedSince(ctx, repo, time.Time{})
	if err != nil || len(issues) != count {
		t.Fatalf("issue pagination: got=%d err=%v", len(issues), err)
	}
	for _, issue := range issues {
		if !wantIssues[issue.Number] {
			t.Fatalf("unexpected or duplicate issue %d", issue.Number)
		}
		delete(wantIssues, issue.Number)
	}
	comments, err := client.Comments(ctx, repo, first)
	if err != nil || len(comments) != count {
		t.Fatalf("comment pagination: got=%d err=%v", len(comments), err)
	}
	for _, comment := range comments {
		if body, ok := wantComments[comment.ID]; !ok || body != comment.Body {
			t.Fatalf("unexpected, duplicate or changed comment %d", comment.ID)
		}
		delete(wantComments, comment.ID)
	}
	config := testConfig(t)
	config.RepositoryAllow = []Repo{repo}
	ingress := &Ingress{Config: config, Store: store, Redactor: NewRedactor(token)}
	reconciler := &Reconciler{Config: config, Admin: client.forgejoClient, Store: store, Ingress: ingress}
	for attempt, want := range []int{count, 0} {
		if got, err := reconciler.Sweep(ctx); err != nil || got != want {
			t.Fatalf("sweep %d: got=%d want=%d err=%v", attempt, got, want, err)
		}
	}
	// Persist an ambiguous outcome, then reconnect before the duplicate call.
	lost := NewForgejoIssues(baseURL, token, NewRedactor(token)).(issuesClient)
	lost.http.Transport = loseWriteResponse{base: http.DefaultTransport}
	write := func(ctx context.Context) error {
		_, err := lost.CreateComment(ctx, repo, first, "lost-response-write")
		return err
	}
	key := WriteKey(repo, first, "comment", "lost-response")
	if _, err := (&Outbox{Store: store}).Do(ctx, key, "run", "comment", repo.String(), write); !errors.Is(err, ErrWriteUnresolved) {
		t.Fatalf("lost response: %v", err)
	}
	store.Close()
	reopened := open()
	if _, err := (&Outbox{Store: reopened}).Do(ctx, key, "run", "comment", repo.String(), write); !errors.Is(err, ErrWriteUnresolved) {
		t.Fatalf("duplicate after reconnect: %v", err)
	}
	comments, err = client.Comments(ctx, repo, first)
	if err != nil || len(comments) != count+1 {
		t.Fatalf("lost response duplicated/lost write: got=%d err=%v", len(comments), err)
	}
	occurrences := 0
	for _, comment := range comments {
		if strings.EqualFold(comment.Body, "lost-response-write") {
			occurrences++
		}
	}
	if occurrences != 1 {
		t.Fatalf("lost response wrote %d comments", occurrences)
	}
	t.Logf("Forgejo %s: %d issues, %d comments, repeated sweep deduplicated, lost response wrote once", version.Version, count, count)
}
