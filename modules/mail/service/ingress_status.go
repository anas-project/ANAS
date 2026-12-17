package main

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type ingressReport struct {
	// Immutable, non-secret runtime identity used only by saved-draft checks.
	// It is not another API configuration or a place to persist credentials.
	binding          *ingress.SourceSpec
	ID               string                       `json:"id"`
	Generation       string                       `json:"generation"`
	Provider         string                       `json:"provider"`
	Mode             string                       `json:"mode"`
	Origin           string                       `json:"origin"`
	Domains          []string                     `json:"domains"`
	Local            *store.IngressStatus         `json:"local"`
	LocalCheck       string                       `json:"local_check"`
	Cloud            *ingress.SourceStatus        `json:"cloud"`
	CloudCheck       string                       `json:"cloud_check"`
	RuleRead         string                       `json:"rule_read"`
	CheckedAt        time.Time                    `json:"checked_at"`
	History          *store.IngressHistorySummary `json:"history"`
	HistoryCheck     string                       `json:"history_check"`
	HistoryRecording string                       `json:"history_recording_check"`
}

type publicRuleReader interface {
	List(context.Context) ([]ingress.CloudflareRule, error)
}

// This observes read access only. It neither checks write authorization nor
// proves that any particular recipient is routed to the intended mailbox.
func observePublicRuleRead(ctx context.Context, reader publicRuleReader) string {
	if reader == nil {
		return "not-configured"
	}
	_, err := reader.List(ctx)
	if err == nil {
		return "observed"
	}
	if errors.Is(err, ingress.ErrAuthentication) {
		return "authentication-failed"
	}
	return "unavailable"
}

func observeForwardRuleRead(ctx context.Context, reader *ingress.CloudflareForwardRules) string {
	if reader == nil {
		return "not-configured"
	}
	_, err := reader.Inspect(ctx, nil)
	if err == nil {
		return "observed"
	}
	if errors.Is(err, ingress.ErrAuthentication) {
		return "authentication-failed"
	}
	return "unavailable"
}

type ingressInspector interface {
	Inspect(context.Context) []ingressReport
}

// A failed refresh cannot erase an observation already made during this same
// request. Its timestamp and unknown fields remain exactly as observed.
func setIngressLocalObservation(report *ingressReport, local store.IngressStatus, err error) {
	if err == nil {
		report.Local, report.LocalCheck = &local, "observed"
	} else if report.Local == nil {
		report.LocalCheck = "unavailable"
	}
}

func (r *ingressRuntime) Inspect(ctx context.Context) []ingressReport {
	if r == nil {
		return []ingressReport{}
	}
	reports := make([]ingressReport, len(r.entries))
	var wg sync.WaitGroup
	index := 0
	for _, entry := range r.entries {
		i, entry := index, entry
		index++
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Local summary, cloud status and the routing-rule read share this
			// window. Over a slow (proxied) path a single Cloudflare call can take
			// several seconds, so 4s left routing_access unknown; 12s still fits the
			// 25s response deadline alongside the parallel DNS check.
			work, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			v := ingressReport{ID: entry.spec.ID, Generation: entry.spec.Generation, Provider: entry.spec.Provider, Origin: entry.spec.Origin, Mode: entry.spec.Mode, Domains: entry.spec.Domains, LocalCheck: "unavailable", CloudCheck: "unavailable", RuleRead: "not-configured", CheckedAt: time.Now().UTC(), HistoryCheck: "unavailable", HistoryRecording: "unavailable"}
			spec := entry.spec
			v.binding = &spec
			local, e := r.store.IngressSummary(work, entry.spec.ID, entry.spec.Generation)
			setIngressLocalObservation(&v, local, e)
			started := time.Now().UTC()
			cloud, e := entry.client.Status(work)
			if e == nil {
				v.Cloud = &cloud
				v.CloudCheck = "observed"
				expectedNotification := "unconfigured"
				if entry.spec.Notifications {
					expectedNotification = "configured"
				}
				if cloud.CapacityBytes != entry.spec.CapacityBytes || cloud.DeliveredDays != entry.spec.DeliveredDays || cloud.Notifications != expectedNotification {
					v.CloudCheck = "configuration-changed"
				}
				if entry.spec.Provider == "cloud-relay" {
					expectedDomain := ""
					if entry.spec.CloudflareForward != nil {
						expectedDomain = entry.spec.CloudflareForward.Domain
					}
					if cloud.ForwardDomain != expectedDomain {
						v.CloudCheck = "configuration-changed"
					}
				}
			} else if errors.Is(e, ingress.ErrUnreachable) {
				v.CloudCheck = "unreachable"
			} else if errors.Is(e, ingress.ErrAuthentication) {
				v.CloudCheck = "authentication-failed"
			} else if errors.Is(e, ingress.ErrIdentity) {
				v.CloudCheck = "identity-changed"
			} else if errors.Is(e, ingress.ErrRateLimited) {
				v.CloudCheck = "rate-limited"
				// The status request itself may have observed and persisted the
				// first 429. Read that committed deadline, never synthesize one
				// from the earlier local snapshot or the UI's clock.
				fresh, readErr := r.store.IngressSummary(work, entry.spec.ID, entry.spec.Generation)
				setIngressLocalObservation(&v, fresh, readErr)
			} else if errors.Is(e, ingress.ErrMissing) {
				v.CloudCheck = "source-missing"
			} else if errors.Is(e, ingress.ErrGone) {
				v.CloudCheck = "source-expired"
			}
			if entry.public != nil && entry.public.Client != nil {
				v.RuleRead = observePublicRuleRead(work, entry.public.Client)
			}
			if entry.forwardReader != nil {
				v.RuleRead = observeForwardRuleRead(work, entry.forwardReader)
			}
			r.recordStatusObservation(work, &v, entry.spec.Generation, started, e)
			reports[i] = v
		}()
	}
	wg.Wait()
	sort.Slice(reports, func(i, j int) bool { return reports[i].ID < reports[j].ID })
	return reports
}
func (s *loginHandler) ingressStatus(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, 400, "invalid-request")
		return
	}
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	result := []ingressReport{}
	if s.sources != nil {
		result = s.sources.Inspect(r.Context())
	}
	fresh, freshGroup, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if fresh.Anchor != person.Anchor || freshGroup != group {
		loginError(w, 403, "administrator-required")
		return
	}
	reply(w, 200, map[string]any{"sources": result, "public_ready": false})
}
