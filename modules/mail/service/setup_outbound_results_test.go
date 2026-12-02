// TEST_CASES: MAILMOD-T-107
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type outboundResultsHTTPStore struct {
	*setupHTTPStore
	reads       int
	snapshot    store.OutboundObservationSummary
	afterRead   func()
	readErr     error
	budgetValid bool
}

func (s *outboundResultsHTTPStore) OutboundObservationSummary(ctx context.Context) (store.OutboundObservationSummary, error) {
	s.reads++
	s.budgetValid = boundedOutboundContext(ctx, 3*time.Second)
	if s.afterRead != nil {
		s.afterRead()
	}
	return s.snapshot, s.readErr
}

func TestOutboundResultsRequiresFreshAdministratorAndOnlyReadsLocalSummary(t *testing.T) {
	modes := []string{"normal", "unknown", "not-admin", "directory-unavailable", "revoked-after-read", "role-removed-after-read", "wrong-origin", "duplicate-origin", "missing-origin", "query", "empty-query", "body", "GET", "bearer-without-session", "duplicate-session", "store-unavailable", "reader-not-implemented"}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			h, login, _, directory := loginFixture(t)
			now := time.Now().UTC()
			from := now.Add(-time.Hour)
			data := &outboundResultsHTTPStore{setupHTTPStore: &setupHTTPStore{httpStore: login}, snapshot: store.OutboundObservationSummary{
				CheckedAt: now, LastAttempt: &now, LastSuccess: &now, SourceID: "private-source", SegmentID: "private-segment", SourceStartedAt: &from,
				Freshness: "fresh", Coverage: store.OutboundObservationCoverage{State: "partial", From: &from, Through: &now, GapReason: "observer-started"},
				Counts: &store.OutboundObservationCounts{NativeResultRecords: 2, UpstreamAccepted: 1, TemporaryFailure: 1}, ErrorCounts: map[string]int64{"rate-limit-reported": 1},
				Scope: "native-smtp-egress-attempt-events", RetryOwner: "postfix", RecipientInboxArrival: "unverified"}}
			admin := &setupHTTPDirectory{httpDirectory: directory, admin: true}
			h.store = data
			h.directory = admin
			nativeQueueCalls := 0
			h.queueProbe = func(context.Context) (string, error) { nativeQueueCalls++; return "unknown", nil }
			method, path, body, origin, want := "POST", "/api/setup/outbound-results", "", "https://mail.example.test", http.StatusOK
			switch mode {
			case "unknown":
				data.snapshot.Freshness = "unknown"
				data.snapshot.Coverage = store.OutboundObservationCoverage{State: "unknown"}
				data.snapshot.Counts = nil
				data.snapshot.ErrorCounts = nil
			case "not-admin":
				admin.admin = false
				want = 403
			case "directory-unavailable":
				directory.err = identity.ErrDirectoryUnavailable
				want = 503
			case "revoked-after-read":
				data.afterRead = func() { login.sessionErr = store.ErrSessionDenied }
				want = 401
			case "role-removed-after-read":
				data.afterRead = func() { admin.admin = false }
				want = 403
			case "wrong-origin":
				origin = "https://other.example.test"
				want = 403
			case "duplicate-origin":
				want = 403
			case "missing-origin":
				origin = ""
				want = 403
			case "query":
				path += "?cursor=private-query"
				want = 403
			case "empty-query":
				path += "?"
				want = 403
			case "body":
				body = `{"cursor":"private-body"}`
				want = 400
			case "GET":
				method = "GET"
				want = 404
			case "bearer-without-session":
				want = 401
			case "duplicate-session":
				want = 401
			case "store-unavailable":
				data.readErr = errors.New("private-database-detail")
				want = 503
			case "reader-not-implemented":
				h.store = data.setupHTTPStore
				want = 503
			}
			r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
			if mode != "bearer-without-session" {
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			} else {
				r.Header.Set("Authorization", "Bearer private-token")
			}
			if mode == "duplicate-session" {
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "other-session"})
			}
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			if mode == "duplicate-origin" {
				r.Header.Add("Origin", origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want || strings.Contains(w.Body.String(), "private-") || strings.Contains(w.Body.String(), "session-secret") {
				t.Fatal("admin read/safe projection boundary", w.Code)
			}
			if nativeQueueCalls != 0 || data.saves != 0 || login.admitted != 0 || login.consumed != 0 {
				t.Fatal("summary read invoked a native operation/config/login write")
			}
			if want == 200 {
				var result outboundResultsReport
				if data.reads != 1 || !data.budgetValid || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Schema != "anas.mail-outbound-results/v1" || result.AccountQuota.State != "unknown" || result.AccountQuota.Remaining != nil || result.AccountQuota.ResetAt != nil {
					t.Fatal("summary/quota contract")
				}
				if result.Observation.RetryOwner != "postfix" || result.Observation.RecipientInboxArrival != "unverified" || result.Observation.Scope != "native-smtp-egress-attempt-events" {
					t.Fatal("result falsely claimed retry authority or inbox delivery")
				}
				if mode == "unknown" {
					if result.Observation.Counts != nil || result.Observation.ErrorCounts != nil {
						t.Fatal("unknown became zero")
					}
				} else if result.Observation.Counts == nil || result.Observation.Counts.NativeResultRecords != 2 || result.Observation.Counts.UpstreamAccepted != 1 || result.Observation.ErrorCounts["rate-limit-reported"] != 1 {
					t.Fatal("observed native records reinterpreted")
				}
			} else if mode != "revoked-after-read" && mode != "role-removed-after-read" && mode != "store-unavailable" && data.reads != 0 {
				t.Fatal("rejected request read diagnostic history")
			}
		})
	}
}
