package cloudflare

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

// RetryGETAttempts is how many times RetryGET sends one GET in total.
const RetryGETAttempts = 6

// RetryGET wraps a transport so that a GET (a read that changes nothing at the
// provider) is resent when the connection fails or times out, or when the
// provider answers 502/503/504. Writes are never resent: a lost write reply
// stays "outcome unknown" for the caller's own recovery rules. Retries stop
// when the request context ends, so the client and caller deadlines still
// bound the whole exchange. Waits double from 250ms up to 2s.
func RetryGET(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return retryGET{base: base}
}

type retryGET struct{ base http.RoundTripper }

func (t retryGET) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.Body != nil && r.Body != http.NoBody {
		return t.base.RoundTrip(r)
	}
	wait := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		response, err := t.base.RoundTrip(r)
		class := retryClass(response, err)
		if class == "" || attempt == RetryGETAttempts || r.Context().Err() != nil {
			return response, err
		}
		if response != nil {
			response.Body.Close()
		}
		if err != nil {
			class = FailureCause(err)
		}
		log.Printf("mail cloudflare GET %s: %s, retry %d of %d", r.URL.Host, class, attempt, RetryGETAttempts-1)
		timer := time.NewTimer(wait)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return nil, r.Context().Err()
		case <-timer.C:
		}
		if wait < 2*time.Second {
			wait *= 2
		}
	}
}

// retryClass names a failure worth resending, or returns "".
func retryClass(response *http.Response, err error) string {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return ""
		}
		var netErr net.Error
		if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
			return "timeout"
		}
		return "network"
	}
	switch response.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return response.Status
	}
	return ""
}
