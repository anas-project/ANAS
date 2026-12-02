// TEST_CASES: MAILMOD-T-106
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

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type historyHTTPStore struct {
	*setupHTTPStore
	reads     int
	filter    store.IngressHistoryFilter
	page      store.IngressHistoryPage
	afterRead func()
	err       error
}

func (s *historyHTTPStore) IngressHistory(_ context.Context, f store.IngressHistoryFilter) (store.IngressHistoryPage, error) {
	s.reads++
	s.filter = f
	if s.afterRead != nil {
		s.afterRead()
	}
	return s.page, s.err
}

func TestIngressHistoryRequiresFreshAdministratorAndReadOnlyBoundedPage(t *testing.T) {
	for _, mode := range []string{"normal", "not-admin", "revoked-after-read", "role-removed-after-read", "unknown-query", "duplicate-query", "oversized-page", "noncanonical-page", "reader-unavailable", "POST"} {
		t.Run(mode, func(t *testing.T) {
			h, login, _, directory := loginFixture(t)
			data := &historyHTTPStore{setupHTTPStore: &setupHTTPStore{httpStore: login}, page: store.IngressHistoryPage{Entries: []store.IngressHistoryEntry{}, PreMigrationHistoryUnknown: true}}
			admin := &setupHTTPDirectory{httpDirectory: directory, admin: true}
			h.store = data
			h.directory = admin
			method, path, want := "GET", "/api/ingress/history?limit=25", 200
			switch mode {
			case "not-admin":
				admin.admin = false
				want = 403
			case "revoked-after-read":
				data.afterRead = func() { login.sessionErr = store.ErrSessionDenied }
				want = 401
			case "role-removed-after-read":
				data.afterRead = func() { admin.admin = false }
				want = 403
			case "unknown-query":
				path += "&password=private-history-input"
				want = 400
			case "duplicate-query":
				path += "&limit=1"
				want = 400
			case "oversized-page":
				path = "/api/ingress/history?limit=101"
				want = 400
			case "noncanonical-page":
				path = "/api/ingress/history?limit=01"
				want = 400
			case "reader-unavailable":
				data.err = errors.New("private-history-store-detail")
				want = 503
			case "POST":
				method = "POST"
				want = 404
			}
			r := httptest.NewRequest(method, "https://mail.example.test"+path, nil)
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want || strings.Contains(w.Body.String(), "private-history") {
				t.Fatal("history authorization or safe error boundary", w.Code)
			}
			if data.saves != 0 {
				t.Fatal("history changed a draft")
			}
			if mode == "normal" {
				var page store.IngressHistoryPage
				if data.reads != 1 || data.filter.Limit != 25 || json.Unmarshal(w.Body.Bytes(), &page) != nil || !page.PreMigrationHistoryUnknown || len(page.Entries) != 0 {
					t.Fatal("history page contract")
				}
			}
			if (want == 400 || mode == "not-admin" || mode == "POST") && data.reads != 0 {
				t.Fatal("rejected request reached history reader")
			}
		})
	}
}

func TestIngressHistoryKeepsFailureClassAndCurrentEvidenceSeparate(t *testing.T) {
	for _, row := range []struct {
		err         error
		state, code string
	}{
		{nil, "observed", ""}, {nil, "configuration-changed", "unknown-error"},
		{ingress.ErrAuthentication, "authentication-failed", "source-authentication"},
		{ingress.ErrMissing, "source-missing", "source-missing"}, {ingress.ErrGone, "source-expired", "source-copy-expired"},
		{&ingress.SourceRateLimit{Until: time.Now().Add(time.Hour), RemoteObserved: true}, "rate-limited", "source-rate-limited"},
		{errors.New("private-remote-detail"), "unavailable", "source-unavailable"},
	} {
		if ingressObservationCode(row.err, row.state) != row.code {
			t.Fatal("safe history category differs")
		}
	}
	local := store.IngressStatus{Backlog: 3, NoticeErrorCounts: map[string]int64{"source-missing": 1}}
	v := ingressReport{Local: &local, LocalCheck: "observed", CloudCheck: "authentication-failed", HistoryRecording: "unavailable"}
	setIngressLocalObservation(&v, store.IngressStatus{}, errors.New("private-store-detail"))
	if v.Local != &local || v.Local.Backlog != 3 || v.Local.NoticeErrorCounts["source-missing"] != 1 || v.HistoryRecording != "unavailable" {
		t.Fatal("history failure hid known local evidence")
	}
}
