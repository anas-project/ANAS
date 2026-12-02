// TEST_CASES: MAILMOD-T-102
package store_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type retryProcessInput struct {
	Source, Generation, Origin string
	CA                         []byte
}

func retryEvidenceJSON(t *testing.T, path string, value any) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal("cannot create private retry evidence")
	}
	if err = json.NewEncoder(f).Encode(value); err != nil {
		f.Close()
		t.Fatal("cannot write retry evidence")
	}
	if err = f.Close(); err != nil {
		t.Fatal("cannot finish retry evidence")
	}
}

// The parent owns only a real TLS peer. Each Consumer is a separate execution
// of the frozen test ELF and exits before the next phase. No deadline, database
// clock or production timeout is shortened in this test.
func TestPostgreSQLSourceRetryAcrossProcesses(t *testing.T) {
	db, ctx := consumerDatabase(t)
	data := store.Store{DB: db}
	if err := data.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	source, generation := fixtureUUID(t), fixtureUUID(t)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), `DELETE FROM mail.ingress_poll WHERE source_id=$1`, source); err != nil {
			t.Error("retry fixture cleanup failed")
		}
	})
	directory := t.TempDir()
	if base := os.Getenv("MAIL_RETRY_EVIDENCE_DIR"); base != "" {
		info, err := os.Lstat(base)
		if err != nil || !filepath.IsAbs(base) || filepath.Clean(base) != base || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
			t.Fatal("private retry evidence directory required")
		}
		directory, err = os.MkdirTemp(base, "source-retry-")
		if err != nil {
			t.Fatal("cannot create retry evidence directory")
		}
	}
	var healthy atomic.Bool
	var calls atomic.Int32
	var mu sync.Mutex
	var requestTimes []time.Time
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mu.Lock()
		requestTimes = append(requestTimes, time.Now().UTC())
		mu.Unlock()
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Error("unexpected source request")
			w.WriteHeader(400)
			return
		}
		if !healthy.Load() {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(ingress.SourcePage{Schema: "anas.mail-source/v1", SourceID: source, Generation: generation, Messages: []ingress.SourceMessage{}})
	}))
	defer server.Close()
	inputPath := filepath.Join(directory, "input.json")
	retryEvidenceJSON(t, inputPath, retryProcessInput{Source: source, Generation: generation, Origin: server.URL, CA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal("cannot identify test executable")
	}
	run := func(phase string) {
		t.Helper()
		command := exec.CommandContext(ctx, executable, "-test.run=^TestSourceRetryProcessPhase$", "-test.v", "-test.count=1", "-test.timeout=100s")
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "MAIL_RETRY_PHASE=") && !strings.HasPrefix(entry, "MAIL_RETRY_INPUT=") {
				command.Env = append(command.Env, entry)
			}
		}
		command.Env = append(command.Env, "MAIL_RETRY_PHASE="+phase, "MAIL_RETRY_INPUT="+inputPath)
		output, runErr := command.CombinedOutput()
		logPath := filepath.Join(directory, phase+".log")
		if err := os.WriteFile(logPath, output, 0600); err != nil {
			t.Fatal("cannot retain phase log")
		}
		if runErr != nil {
			t.Fatalf("retry subprocess %s failed; private diagnostic: %s", phase, logPath)
		}
	}
	run("limited")
	if calls.Load() != 1 {
		t.Fatal("first consumer did not observe one actual 429", calls.Load())
	}
	first, err := data.IngressSummary(ctx, source, generation)
	if err != nil || first.FailureCount != 1 || first.RetryAfter == nil || first.NextPoll == nil || first.LastAttempt == nil || time.Until(*first.NextPoll) < 50*time.Second {
		t.Fatal("actual 429 was not persisted", err)
	}
	run("blocked")
	if calls.Load() != 1 {
		t.Fatal("new process or notification bypassed 429", calls.Load())
	}
	healthy.Store(true)
	run("recover")
	final, err := data.IngressSummary(ctx, source, generation)
	if err != nil || final.FailureCount != 0 || final.LastPoll == nil || final.NextPoll != nil || final.LastIntervalSeconds == nil || *final.LastIntervalSeconds < 59 {
		t.Fatal("source did not recover after real backoff", err)
	}
	mu.Lock()
	times := append([]time.Time(nil), requestTimes...)
	mu.Unlock()
	if len(times) != 2 || times[1].Sub(times[0]) < 59*time.Second {
		t.Fatal("request timing violated unchanged one-minute failure delay")
	}
	retryEvidenceJSON(t, filepath.Join(directory, "summary.json"), map[string]any{"schema": "anas.mail-source-retry-process/v1", "passed": true, "processes": 3, "actual_https_requests": len(times), "first_response": 429, "recovery_response": 200, "request_interval_seconds": times[1].Sub(times[0]).Seconds(), "first": first, "recovered": final, "scope": "production Consumer and SourceClient, real PostgreSQL and controlled TLS peer; no external cloud delivery asserted"})
	t.Logf("source retry evidence: %s; actual request interval %.3fs", directory, times[1].Sub(times[0]).Seconds())
}

// This exact child entry point is invoked only by the preceding test. The
// fixture credentials remain in the parent's private PostgreSQL config file.
func TestSourceRetryProcessPhase(t *testing.T) {
	phase := os.Getenv("MAIL_RETRY_PHASE")
	if phase == "" {
		t.Skip("subprocess-only source retry phase")
	}
	path := os.Getenv("MAIL_RETRY_INPUT")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private source retry input required")
	}
	raw, err := os.ReadFile(path)
	var input retryProcessInput
	if err != nil || json.Unmarshal(raw, &input) != nil {
		t.Fatal("source retry input unavailable")
	}
	db, ctx := consumerDatabase(t)
	data := store.Store{DB: db}
	if err = data.Migrate(ctx); err != nil {
		t.Fatal("source retry migration failed")
	}
	client, err := ingress.NewSourceClient(ingress.SourceConfig{ID: input.Source, Generation: input.Generation, Origin: input.Origin, Token: strings.Repeat("a", 64), Domains: []string{"example.test"}, AdditionalCA: input.CA, RetryStore: data})
	if err != nil {
		t.Fatal("source retry client rejected")
	}
	defer client.Close()
	consumer := &ingress.Consumer{Ledger: data, Source: client, Native: &nativeConsumerFixture{}, Directory: t.TempDir(), SourceID: input.Source, Generation: input.Generation}
	switch phase {
	case "limited":
		if err = consumer.Poll(ctx); !errors.Is(err, ingress.ErrRateLimited) {
			t.Fatal("real first poll did not report rate limiting")
		}
	case "blocked":
		if err = consumer.Poll(ctx); !errors.Is(err, store.ErrIngressIdle) {
			t.Fatal("new process bypassed durable poll deadline")
		}
		if _, err = client.Status(ctx); !errors.Is(err, ingress.ErrRateLimited) {
			t.Fatal("new process bypassed durable request deadline")
		}
		if err = runRetryConsumer(ctx, consumer, 300*time.Millisecond, nil); err != nil {
			t.Fatal(err)
		}
	case "recover":
		if err = runRetryConsumer(ctx, consumer, 90*time.Second, func() bool {
			v, e := data.IngressSummary(ctx, input.Source, input.Generation)
			return e == nil && v.LastPoll != nil && v.FailureCount == 0
		}); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("unknown source retry phase")
	}
	status, err := data.IngressSummary(ctx, input.Source, input.Generation)
	if err != nil {
		t.Fatal("source retry final observation failed")
	}
	retryEvidenceJSON(t, filepath.Join(filepath.Dir(path), phase+".json"), status)
}

func runRetryConsumer(parent context.Context, consumer *ingress.Consumer, limit time.Duration, complete func() bool) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	wake := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx, wake) }()
	started := time.Now()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	finish := func() error {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				return err
			}
			return nil
		case <-time.After(5 * time.Second):
			return errors.New("source retry consumer did not stop normally")
		}
	}
	for {
		select {
		case <-parent.Done():
			_ = finish()
			return parent.Err()
		case err := <-done:
			cancel()
			return errors.Join(errors.New("source retry consumer stopped early"), err)
		case <-timer.C:
			if err := finish(); err != nil {
				return err
			}
			if complete != nil {
				return errors.New("source retry recovery deadline exceeded")
			}
			return nil
		case <-ticker.C:
			if time.Since(started) < time.Second {
				select {
				case wake <- struct{}{}:
				default:
				}
			}
			if complete != nil && complete() {
				return finish()
			}
		}
	}
}
