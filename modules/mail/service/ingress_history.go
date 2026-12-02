package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type ingressHistoryReader interface {
	IngressHistory(context.Context, store.IngressHistoryFilter) (store.IngressHistoryPage, error)
}

// The history endpoint is a bounded local read. It does not inspect a remote
// source, poll, claim, acknowledge, restore a grant or mutate configuration.
func (s *loginHandler) ingressHistory(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.URL.ForceQuery && r.URL.RawQuery == "" {
		loginError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	for key, values := range query {
		if len(values) != 1 || values[0] == "" ||
			key != "source_id" && key != "generation" && key != "before" && key != "limit" {
			loginError(w, http.StatusBadRequest, "invalid-request")
			return
		}
	}
	filter := store.IngressHistoryFilter{SourceID: query.Get("source_id"), Generation: query.Get("generation"), Before: query.Get("before"), Limit: 25}
	if value := query.Get("limit"); value != "" {
		filter.Limit, err = strconv.Atoi(value)
		if err != nil || strconv.Itoa(filter.Limit) != value || filter.Limit < 1 || filter.Limit > 100 {
			loginError(w, http.StatusBadRequest, "invalid-request")
			return
		}
	}
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	reader, ok := s.store.(ingressHistoryReader)
	if !ok {
		loginError(w, http.StatusServiceUnavailable, "history-unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	page, err := reader.IngressHistory(ctx, filter)
	cancel()
	if err != nil {
		if errors.Is(err, store.ErrIngressChanged) {
			loginError(w, http.StatusBadRequest, "invalid-request")
		} else {
			loginError(w, http.StatusServiceUnavailable, "history-unavailable")
		}
		return
	}
	fresh, freshGroup, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if fresh.Anchor != person.Anchor || freshGroup != group {
		loginError(w, http.StatusForbidden, "administrator-required")
		return
	}
	reply(w, http.StatusOK, page)
}

func ingressObservationCode(err error, cloudCheck string) string {
	if err == nil {
		if cloudCheck == "observed" {
			return ""
		}
		// Capacity/retention drift is shown by cloud_check separately. It is
		// not a route failure or proof that the source identity changed.
		return "unknown-error"
	}
	switch {
	case errors.Is(err, ingress.ErrAuthentication):
		return "source-authentication"
	case errors.Is(err, ingress.ErrRateLimited):
		return "source-rate-limited"
	case errors.Is(err, ingress.ErrMissing):
		return "source-missing"
	case errors.Is(err, ingress.ErrGone):
		return "source-copy-expired"
	case errors.Is(err, ingress.ErrIdentity):
		return "source-identity-changed"
	default:
		return "source-unavailable"
	}
}

// Persist the already completed check with a separate bounded cleanup context.
// A timeout/disconnected browser must not invent success or erase local/cloud
// observations. History storage failure is reported independently.
func (r *ingressRuntime) recordStatusObservation(ctx context.Context, v *ingressReport, generation string, started time.Time, observedErr error) {
	detail := ingress.FailureDetails(observedErr, started)
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if detail.LocalRetryWait {
		v.HistoryRecording = "local-retry-wait"
	} else if r.store.RecordIngressStatus(persist, v.ID, generation, started, ingressObservationCode(observedErr, v.CloudCheck), detail) != nil {
		v.HistoryRecording = "unavailable"
	} else {
		v.HistoryRecording = "recorded"
	}
	history, err := r.store.IngressHistorySummary(persist, v.ID, generation)
	if err == nil {
		v.History, v.HistoryCheck = &history, "observed"
	} else {
		v.HistoryCheck = "unavailable"
	}
}
