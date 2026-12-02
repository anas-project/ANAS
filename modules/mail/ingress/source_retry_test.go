// TEST_CASES: MAILMOD-T-102
package ingress

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSourceRetryAfterDeadlineValidation(t *testing.T) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name   string
		header []string
		want   time.Time
	}{
		{"seconds", []string{"120"}, now.Add(120 * time.Second)},
		{"beyond-local-cap", []string{"86400"}, now.Add(24 * time.Hour)},
		{"http-date", []string{now.Add(2 * time.Hour).Format(http.TimeFormat)}, now.Add(2 * time.Hour)},
		{"missing", nil, now.Add(time.Minute)},
		{"duplicate", []string{"120", "1"}, now.Add(time.Minute)},
		{"negative", []string{"-1"}, now.Add(time.Minute)},
		{"zero", []string{"0"}, now.Add(time.Minute)},
		{"overflow", []string{strings.Repeat("9", 80)}, now.Add(time.Minute)},
		{"outside-timestamp", []string{"253402300799"}, now.Add(time.Minute)},
		{"invalid", []string{"not a date"}, now.Add(time.Minute)},
		{"past", []string{now.Add(-time.Hour).Format(http.TimeFormat)}, now.Add(time.Minute)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := sourceRetryAfter(test.header, now); !got.Equal(test.want) {
				t.Fatalf("deadline %s, want %s", got, test.want)
			}
		})
	}
}

type retryLedgerFixture struct {
	mu                    sync.Mutex
	deadlines             map[string]time.Time
	readError, writeError error
}

func (s *retryLedgerFixture) IngressSourceRetry(_ context.Context, source, generation string) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deadlines[source+"/"+generation], s.readError
}
func (s *retryLedgerFixture) DeferIngressSource(_ context.Context, source, generation string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeError != nil {
		return s.writeError
	}
	key := source + "/" + generation
	if until.After(s.deadlines[key]) {
		s.deadlines[key] = until
	}
	return nil
}

func TestSourceHTTP429BlocksAllRequestsAndRecreatedClient(t *testing.T) {
	for _, format := range []string{"seconds", "http-date"} {
		t.Run(format, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
					t.Error("authentication missing")
				}
				value := "120"
				if format == "http-date" {
					value = time.Now().Add(2 * time.Minute).UTC().Format(http.TimeFormat)
				}
				w.Header().Set("Retry-After", value)
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer server.Close()
			ledger := &retryLedgerFixture{deadlines: map[string]time.Time{}}
			cfg := SourceConfig{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222", Origin: server.URL, Token: strings.Repeat("a", 64), Domains: []string{"example.test"}, AdditionalCA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), RetryStore: ledger}
			client, err := NewSourceClient(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_, err = client.List(t.Context(), "")
			var limited *SourceRateLimit
			if !errors.Is(err, ErrRateLimited) || !errors.As(err, &limited) || time.Until(limited.Until) < 110*time.Second {
				t.Fatal("429 deadline missing")
			}
			var work sync.WaitGroup
			for _, path := range []string{"/v1/status", "/v1/messages", "/v1/messages/one", "/v1/messages/one/raw", "/v1/messages/one/ack", "/v1/routes"} {
				work.Add(1)
				go func(path string) {
					defer work.Done()
					if _, e := client.request(t.Context(), "GET", path, nil); !errors.Is(e, ErrRateLimited) {
						t.Error("request bypassed deadline")
					}
				}(path)
			}
			work.Wait()
			client.Close()
			restarted, err := NewSourceClient(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer restarted.Close()
			if _, err = restarted.Status(t.Context()); !errors.Is(err, ErrRateLimited) {
				t.Fatal("recreated client lost persisted deadline")
			}
			if calls.Load() != 1 {
				t.Fatal("network requests continued during 429", calls.Load())
			}
			cfg.ID = "33333333-3333-4333-8333-333333333333"
			other, err := NewSourceClient(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			_, _ = other.List(t.Context(), "")
			if calls.Load() != 2 {
				t.Fatal("one source blocked an unrelated source")
			}
		})
	}
}

func TestSourceRetryReadFailureDoesNotContactRemote(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(200) }))
	defer server.Close()
	ledger := &retryLedgerFixture{deadlines: map[string]time.Time{}, readError: errors.New("private database detail")}
	client, err := NewSourceClient(SourceConfig{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222", Origin: server.URL, Token: strings.Repeat("a", 64), Domains: []string{"example.test"}, AdditionalCA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), RetryStore: ledger})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err = client.List(t.Context(), ""); !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "private") {
		t.Fatal("failed retry read was exposed or accepted")
	}
	if calls.Load() != 0 {
		t.Fatal("request bypassed unavailable retry ledger")
	}
}

func TestSourceFailureClassesRemainDistinct(t *testing.T) {
	for _, test := range []struct {
		status int
		code   string
	}{{401, "source-authentication"}, {403, "source-authentication"}, {404, "source-missing"}, {410, "source-copy-expired"}, {429, "source-rate-limited"}, {503, "source-unavailable"}} {
		if got := sourceErrorCode(sourceStatus(test.status)); got != test.code {
			t.Fatalf("status %d: %s", test.status, got)
		}
	}
}

func TestSourcePollWakeCannotShortenBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	kick := make(chan struct{}, 32)
	for range 32 {
		kick <- struct{}{}
	}
	until := time.Now().Add(250 * time.Millisecond)
	done := make(chan bool, 1)
	go func() { done <- waitForSourcePoll(ctx, kick, &pollRetry{Until: until, Cause: ErrUnavailable}) }()
	select {
	case <-done:
		t.Fatal("notification shortened backoff")
	case <-time.After(75 * time.Millisecond):
	}
	if !<-done || time.Now().Before(until) {
		t.Fatal("backoff deadline was not respected")
	}
	kick <- struct{}{}
	start := time.Now()
	if !waitForSourcePoll(ctx, kick, nil) || time.Since(start) > time.Second {
		t.Fatal("healthy notification did not wake poll")
	}
	cancel()
	if waitForSourcePoll(ctx, kick, &pollRetry{Until: time.Now().Add(time.Hour), Cause: ErrUnavailable}) {
		t.Fatal("cancellation did not stop poll wait")
	}
}
