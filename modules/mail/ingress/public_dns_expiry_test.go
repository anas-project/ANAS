// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"context"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type publicTTLObservedBody struct {
	io.ReadCloser
	closed *atomic.Value
	once   sync.Once
}

func (b *publicTTLObservedBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { b.closed.Store(time.Now().UTC()) })
	return err
}

// This uses real elapsed time and the actual query/parallel-family/observe
// pipeline. The transport is controlled; no DNS or provider request leaves
// this process. Earlier answers cannot receive a new lease after later reads.
func TestPublicDNSExpiryDoesNotRestartAfterLaterReads(t *testing.T) {
	cases := []struct {
		name    string
		earlier dnsmessage.Type
		ttl     uint32
		delay   time.Duration
		expired bool
	}{
		{"mx-expires-during-address-read", dnsmessage.TypeMX, 1, 1150 * time.Millisecond, true},
		{"first-family-expires-while-second-pending", dnsmessage.TypeA, 1, 1150 * time.Millisecond, true},
		{"fresh-mx-keeps-original-expiry", dnsmessage.TypeMX, 4, 200 * time.Millisecond, false},
		{"fresh-family-keeps-original-expiry", dnsmessage.TypeA, 4, 200 * time.Millisecond, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var earlierClosed atomic.Value
			dns := &publicDNS{http: &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.String() != publicDoHOrigin {
					t.Error("unexpected DNS transport")
					return nil, ErrPublicObservation
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				var q dnsmessage.Message
				if q.Unpack(raw) != nil || len(q.Questions) != 1 {
					return nil, ErrPublicObservation
				}
				host := q.Questions[0].Name.String()
				host = host[:len(host)-1]
				kind := q.Questions[0].Type
				if tc.earlier == dnsmessage.TypeMX && kind != dnsmessage.TypeMX || tc.earlier == dnsmessage.TypeA && kind == dnsmessage.TypeAAAA {
					timer := time.NewTimer(tc.delay)
					defer timer.Stop()
					select {
					case <-timer.C:
					case <-r.Context().Done():
						return nil, r.Context().Err()
					}
				}
				answer := dnsWireFixture(t, q.ID, host, kind)
				if kind == tc.earlier {
					answer.Answers[0].Header.TTL = tc.ttl
				}
				wire, err := answer.Pack()
				if err != nil {
					return nil, err
				}
				result := publicTestResponse(http.StatusOK, "application/dns-message", wire)
				if kind == tc.earlier {
					result.Body = &publicTTLObservedBody{ReadCloser: result.Body, closed: &earlierClosed}
				}
				return result, nil
			})}}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			observation, _, err := dns.observe(ctx, "example.net", "", nil)
			stamped := earlierClosed.Load()
			if stamped == nil {
				t.Fatal("earlier DNS response never completed")
			}
			latestPermitted := stamped.(time.Time).Add(time.Duration(tc.ttl) * time.Second)
			if tc.expired {
				if err == nil || !observation.Fact.ExpiresAt.IsZero() || observation.Fact.State == "observed" {
					t.Fatal("expired earlier DNS evidence was renewed by later query completion")
				}
				return
			}
			if err != nil || !observation.Fact.FreshAt(time.Now().UTC()) {
				t.Fatal("still-fresh exact public DNS evidence rejected")
			}
			if observation.Fact.ExpiresAt.After(latestPermitted) {
				t.Fatal("later query moved the first response expiry forward")
			}
		})
	}
}
