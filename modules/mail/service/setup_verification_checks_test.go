// TEST_CASES: MAILMOD-T-113
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type checksHTTPStore struct {
	*ledgerHTTPStore
	checksClaim                                 store.SetupVerificationChecksClaim
	checksClaims, checksRecords, checksFailures int
	result                                      store.SetupVerificationChecksResult
	claimErr, recordErr                         error
	afterClaim, afterChecks                     func()
	viewAfterRecord                             func(*store.SetupVerificationView)
}

func (f *checksHTTPStore) ClaimSetupVerificationChecks(ctx context.Context, _ store.SetupVerificationAuthority, _ string, _ int64) (store.SetupVerificationChecksClaim, error) {
	f.checksClaims++
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 3*time.Second {
		panic("unbounded C claim")
	}
	if f.afterClaim != nil {
		f.afterClaim()
	}
	return f.checksClaim, f.claimErr
}
func (f *checksHTTPStore) RecordSetupVerificationChecks(_ context.Context, _ store.SetupVerificationAuthority, _ store.SetupVerificationChecksClaim, r store.SetupVerificationChecksResult) (store.SetupVerificationView, error) {
	f.checksRecords++
	f.result = r
	if f.afterChecks != nil {
		f.afterChecks()
	}
	f.view.State, f.view.PersistedState = "waiting-producers", "waiting-producers"
	f.view.Version = f.checksClaim.Host.Version + 1
	finished := time.Now().UTC()
	f.view.ObservedChecks = &store.SetupVerificationChecksView{Attempt: f.checksClaim.Attempt, Version: f.checksClaim.Host.Version, State: "recorded", Reason: "checks-recorded", Historical: true, StartedAt: f.checksClaim.StartedAt, FinishedAt: &finished, Checks: append([]store.SetupVerificationCheckObservation{}, r.Checks...)}
	if f.viewAfterRecord != nil {
		f.viewAfterRecord(&f.view)
	}
	return f.view, f.recordErr
}
func (f *checksHTTPStore) FailSetupVerificationChecks(ctx context.Context, _ store.SetupVerificationChecksClaim, reason string) error {
	f.checksFailures++
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 3*time.Second {
		panic("unbounded negative tail")
	}
	return nil
}

type checksWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
	fail     bool
}

func (w *checksWriter) SetWriteDeadline(at time.Time) error {
	w.deadline = at
	if w.fail {
		return http.ErrNotSupported
	}
	return nil
}
func checksHTTPFixture(t *testing.T) (*loginHandler, *checksHTTPStore, *setupHTTPDirectory, *ledgerHTTPHost) {
	h, base, dir, host := ledgerHTTPFixture(t)
	host.result.CheckedAt = time.Now().UTC()
	expires := host.result.CheckedAt.Add(15 * time.Minute)
	host.result.ExpiresAt = &expires
	data := &checksHTTPStore{ledgerHTTPStore: base}
	data.checksClaim = store.SetupVerificationChecksClaim{Host: store.SetupVerificationClaim{RunID: "10000000-0000-4000-8000-000000000001", OperationID: base.view.OperationID, Version: 4, Lease: "20000000-0000-4000-8000-000000000002", LeaseUntil: host.result.CheckedAt.Add(120 * time.Second), Action: "revalidate", Receipt: host.result.Receipt, BindingExpiresAt: host.result.ExpiresAt, Binding: host.result.Binding}, Attempt: 1, StartedAt: host.result.CheckedAt, Input: store.SetupVerificationChecksInput{Draft: store.SetupDraft{Inbound: "direct"}}}
	h.store = data
	h.lookupMX = nil
	return h, data, dir, host
}
func TestSetupVerificationChecksHTTPAuthorityAndActualProducerBoundary(t *testing.T) {
	for _, mode := range []string{"reads-only", "not-admin", "cross-origin", "client-proof", "client-source-url", "null-version", "duplicate-version", "unknown-writer", "claim-conflict", "authority-before-host", "host-before-fails", "host-after-fails", "authority-before-commit", "authority-after-commit", "db-commit-fails"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, host := checksHTTPFixture(t)
			body := `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`
			origin := "https://mail.example.test"
			want := 200
			writer := &checksWriter{ResponseRecorder: httptest.NewRecorder()}
			switch mode {
			case "not-admin":
				dir.admin = false
				want = 403
			case "cross-origin":
				origin = "https://foreign.test"
				want = 403
			case "client-proof":
				body = strings.TrimSuffix(body, "}") + `,"pass":true}`
				want = 400
			case "client-source-url":
				body = strings.TrimSuffix(body, "}") + `,"source_url":"https://foreign.test"}`
				want = 400
			case "null-version":
				body = strings.Replace(body, "\"version\":3", "\"version\":null", 1)
				want = 400
			case "duplicate-version":
				body = strings.TrimSuffix(body, "}") + `,"version":3}`
				want = 400
			case "unknown-writer":
				writer.fail = true
				want = 503
			case "claim-conflict":
				data.claimErr = store.ErrSetupVerificationConflict
				want = 409
			case "authority-before-host":
				data.afterClaim = func() { dir.admin = false }
				want = 403
			case "host-before-fails":
				host.err = errors.New("private remote body")
				want = 503
			case "host-after-fails":
				host.after = func() {
					if host.calls == 2 {
						host.err = errors.New("private after body")
					}
				}
				want = 503
			case "authority-before-commit":
				host.after = func() {
					if host.calls == 2 {
						dir.admin = false
					}
				}
				want = 403
			case "authority-after-commit":
				data.afterChecks = func() { dir.admin = false }
				want = 403
			case "db-commit-fails":
				data.recordErr = errors.New("private DB failure")
				want = 503
			}
			r := httptest.NewRequest("POST", "https://mail.example.test/api/setup/verification/checks", strings.NewReader(body))
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			h.ServeHTTP(writer, r)
			if writer.Code != want {
				t.Fatalf("status=%d want=%d", writer.Code, want)
			}
			if strings.Contains(writer.Body.String(), "private") || strings.Contains(writer.Body.String(), "mvr-") || strings.Contains(writer.Body.String(), "session-secret") {
				t.Fatal("private input/error escaped")
			}
			if data.claims != 0 || data.records != 0 || data.starts != 0 {
				t.Fatal("new C path called B host writer or new-run producer")
			}
			if data.checksClaims > 1 || data.checksRecords > 1 || host.calls > 2 {
				t.Fatal("unknown read was replayed")
			}
			if want == 200 {
				if host.calls != 2 || data.checksRecords != 1 || data.checksFailures != 0 || host.input.Action != "revalidate" {
					t.Fatal("missing before/after exact host contract")
				}
				for _, x := range data.result.Checks {
					if x.Name == "authorization" && (x.State != "passed" || x.StartedAt.Before(data.result.After.CheckedAt) || x.CheckedAt.Before(x.StartedAt)) {
						t.Fatal("authority timestamps did not belong to real pre-commit check")
					}
					if x.Name == "native-projection" && x.State == "passed" || x.Name == "notification" && x.State == "passed" {
						t.Fatal("missing producer manufactured pass")
					}
				}
				var public map[string]any
				if json.Unmarshal(writer.Body.Bytes(), &public) != nil || public["schema"] != "anas.mail-verification-checks/v1" {
					t.Fatal("wrong public contract")
				}
			} else if data.checksClaims == 1 && data.claimErr == nil && data.checksFailures != 1 {
				t.Fatal("lost claimed negative outcome")
			}
			if !writer.deadline.IsZero() && (time.Until(writer.deadline) > verificationChecksWriteTimeout || time.Until(writer.deadline) < verificationChecksWriteTimeout-time.Second) {
				t.Fatal("dedicated write budget changed")
			}
		})
	}
}
func TestSetupVerificationChecksNativeReadRequiresExactLiveProjection(t *testing.T) {
	_, data, _, _ := checksHTTPFixture(t)
	c := data.checksClaim
	c.Input.Target = store.SetupVerificationTarget{MailboxID: "40000000-0000-4000-8000-000000000004", ProjectionRevision: "50000000-0000-4000-8000-000000000005"}
	c.Input.ProjectionFingerprint = strings.Repeat("c", 64)
	for _, mode := range []string{"exact", "unapplied", "wrong-box", "wrong-revision", "wrong-fingerprint", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			x := readVerificationNative(context.Background(), c, func(_ context.Context, id string) (dms.Receipt, error) {
				calls++
				if id != c.Input.Target.MailboxID {
					t.Fatal("different target")
				}
				r := dms.Receipt{MailboxID: id, Revision: c.Input.Target.ProjectionRevision, Fingerprint: c.Input.ProjectionFingerprint, Applied: true}
				switch mode {
				case "unapplied":
					r.Applied = false
				case "wrong-box":
					r.MailboxID = "other"
				case "wrong-revision":
					r.Revision = "other"
				case "wrong-fingerprint":
					r.Fingerprint = "other"
				case "unavailable":
					return r, dms.ErrUnavailable
				}
				return r, nil
			})
			if calls != 1 || (x.State == "passed") != (mode == "exact") {
				t.Fatal("native proof not tied to one live exact read")
			}
		})
	}
}
func TestSetupVerificationChecksOverridesOnlyCurrentHTTPWriteDeadline(t *testing.T) {
	h, data, _, host := checksHTTPFixture(t)
	host.after = func() { time.Sleep(20 * time.Millisecond); host.result.CheckedAt = time.Now().UTC() }
	// This exercises net/http's actual ResponseController against a server with
	// a shorter global WriteTimeout. No production global timeout is increased.
	server := httptest.NewUnstartedServer(withIngressNotifications(handler(nil, h), nil))
	server.Config.WriteTimeout = 10 * time.Millisecond
	server.Start()
	defer server.Close()
	r, e := http.NewRequest("POST", server.URL+"/api/setup/verification/checks", strings.NewReader(`{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`))
	if e != nil {
		t.Fatal(e)
	}
	r.Host = "mail.example.test"
	r.Header.Set("Origin", "https://mail.example.test")
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	client := server.Client()
	client.Timeout = 2 * time.Second
	response, e := client.Do(r)
	if e != nil {
		t.Fatal("per-request write deadline was not installed", e)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != 200 || data.checksRecords != 1 || host.calls != 2 {
		t.Fatal("bounded handler could not outlive original short write deadline")
	}
	if server.Config.WriteTimeout != 10*time.Millisecond {
		t.Fatal("global deadline changed")
	}
}

// Compile-time checks keep the real A result contract in this package's closure.
var _ application.MailVerificationBindingResult

func TestSetupVerificationChecksHTTPReturnsOnlyCommittedAttempt(t *testing.T) {
	for _, mode := range []string{"committed", "projection-changed-at-record", "epoch-changed-at-record", "missing-projection", "wrong-attempt", "wrong-version", "unknown-commit", "post-commit-authority"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, host := checksHTTPFixture(t)
			want := 200
			switch mode {
			case "projection-changed-at-record", "epoch-changed-at-record":
				want = 409
				data.viewAfterRecord = func(v *store.SetupVerificationView) {
					if host.calls != 2 || !dir.admin {
						t.Fatal("drift not after A reads with same administrator")
					}
					v.State, v.PersistedState, v.Reason = "invalidated", "invalidated", "target-changed"
					v.ObservedChecks.State, v.ObservedChecks.Reason = "unknown", "target-changed"
					v.ObservedChecks.Checks = []store.SetupVerificationCheckObservation{}
				}
			case "missing-projection":
				want = 503
				data.viewAfterRecord = func(v *store.SetupVerificationView) { v.ObservedChecks = nil }
			case "wrong-attempt":
				want = 503
				data.viewAfterRecord = func(v *store.SetupVerificationView) { v.ObservedChecks.Attempt++ }
			case "wrong-version":
				want = 503
				data.viewAfterRecord = func(v *store.SetupVerificationView) { v.ObservedChecks.Version-- }
			case "unknown-commit":
				want = 503
				data.recordErr = errors.New("unknown private commit")
			case "post-commit-authority":
				want = 403
				data.afterChecks = func() { dir.admin = false }
			}
			r := httptest.NewRequest("POST", "https://mail.example.test/api/setup/verification/checks", strings.NewReader(`{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`))
			r.Header.Set("Origin", "https://mail.example.test")
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			w := &checksWriter{ResponseRecorder: httptest.NewRecorder()}
			h.ServeHTTP(w, r)
			if w.Code != want || host.calls != 2 || data.checksRecords != 1 {
				t.Fatalf("status=%d want=%d or missing real read/record sequence", w.Code, want)
			}
			var body map[string]json.RawMessage
			if json.Unmarshal(w.Body.Bytes(), &body) != nil {
				t.Fatal("invalid JSON")
			}
			if want == 200 {
				var got []store.SetupVerificationCheckObservation
				if json.Unmarshal(body["checks"], &got) != nil || len(got) != 10 || data.checksFailures != 0 {
					t.Fatal("committed observations missing")
				}
				if !reflect.DeepEqual(got, data.view.ObservedChecks.Checks) {
					t.Fatal("response not from persisted projection")
				}
			} else {
				if _, ok := body["checks"]; ok || strings.Contains(w.Body.String(), "\"passed\"") {
					t.Fatal("uncommitted positive checks escaped")
				}
				expectedFailures := 1
				if want == 409 {
					expectedFailures = 0
				}
				if data.checksFailures != expectedFailures {
					t.Fatal("unknown or terminal outcome handled incorrectly")
				}
			}
		})
	}
}
