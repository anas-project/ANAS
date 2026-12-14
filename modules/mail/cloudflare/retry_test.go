package cloudflare

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type scriptedTransport struct {
	calls  int
	answer func(int) (*http.Response, error)
}

func (s *scriptedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	s.calls++
	return s.answer(s.calls)
}

func ok(code int) *http.Response {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader("{}"))}
}

func TestRetryGETResendsReadsUntilSuccess(t *testing.T) {
	base := &scriptedTransport{answer: func(n int) (*http.Response, error) {
		switch n {
		case 1:
			return nil, errors.New("connection reset")
		case 2:
			return ok(503), nil
		}
		return ok(200), nil
	}}
	r, _ := http.NewRequest(http.MethodGet, "https://api.cloudflare.com/x", nil)
	response, err := RetryGET(base).RoundTrip(r)
	if err != nil || response.StatusCode != 200 || base.calls != 3 {
		t.Fatalf("got %v %v after %d calls", response, err, base.calls)
	}
}

func TestRetryGETNeverResendsWritesOrClientErrors(t *testing.T) {
	base := &scriptedTransport{answer: func(int) (*http.Response, error) { return nil, errors.New("connection reset") }}
	r, _ := http.NewRequest(http.MethodPost, "https://api.cloudflare.com/x", strings.NewReader("{}"))
	if _, err := RetryGET(base).RoundTrip(r); err == nil || base.calls != 1 {
		t.Fatalf("write resent: %d calls", base.calls)
	}
	base = &scriptedTransport{answer: func(int) (*http.Response, error) { return ok(404), nil }}
	r, _ = http.NewRequest(http.MethodGet, "https://api.cloudflare.com/x", nil)
	if response, _ := RetryGET(base).RoundTrip(r); response.StatusCode != 404 || base.calls != 1 {
		t.Fatalf("404 resent: %d calls", base.calls)
	}
}

func TestRetryGETStopsAtLimitAndDeadline(t *testing.T) {
	base := &scriptedTransport{answer: func(int) (*http.Response, error) { return ok(502), nil }}
	r, _ := http.NewRequest(http.MethodGet, "https://api.cloudflare.com/x", nil)
	if response, _ := RetryGET(base).RoundTrip(r); response.StatusCode != 502 || base.calls != RetryGETAttempts {
		t.Fatalf("limit: %d calls", base.calls)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	base = &scriptedTransport{answer: func(int) (*http.Response, error) { return nil, errors.New("connection reset") }}
	r, _ = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.cloudflare.com/x", nil)
	started := time.Now()
	if _, err := RetryGET(base).RoundTrip(r); err == nil || time.Since(started) > time.Second || base.calls >= RetryGETAttempts {
		t.Fatalf("deadline ignored: %v after %d calls in %s", err, base.calls, time.Since(started))
	}
}
