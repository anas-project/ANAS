package main

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

type outboundResultsReader interface {
	OutboundObservationSummary(context.Context) (store.OutboundObservationSummary, error)
}
type outboundAccountQuota struct {
	State     string     `json:"state"`
	Remaining *int64     `json:"remaining"`
	ResetAt   *time.Time `json:"reset_at"`
}
type outboundResultsReport struct {
	Schema       string                           `json:"schema"`
	Observation  store.OutboundObservationSummary `json:"observation"`
	AccountQuota outboundAccountQuota             `json:"account_quota"`
}

// This administrative endpoint reads only the committed local diagnostic
// ledger. A page refresh never polls DMS, submits a message, advances a source,
// modifies a routing draft or retries a native queue entry.
func (s *loginHandler) setupOutboundResults(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String() {
		loginError(w, http.StatusForbidden, "invalid-origin")
		return
	}
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1)); err != nil || len(raw) != 0 {
		loginError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	data, ok := s.store.(outboundResultsReader)
	if !ok {
		loginError(w, http.StatusServiceUnavailable, "outbound-results-unavailable")
		return
	}
	read, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	result, err := data.OutboundObservationSummary(read)
	cancel()
	if err != nil {
		loginError(w, http.StatusServiceUnavailable, "outbound-results-unavailable")
		return
	}
	current, currentGroup, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if current.Anchor != person.Anchor || currentGroup != group {
		loginError(w, http.StatusForbidden, "administrator-required")
		return
	}
	// Native rejection text may report rate/quota exhaustion; it cannot establish
	// an account balance, shared remaining allowance or a quota reset time.
	reply(w, http.StatusOK, outboundResultsReport{Schema: "anas.mail-outbound-results/v1", Observation: result,
		AccountQuota: outboundAccountQuota{State: "unknown"}})
}
