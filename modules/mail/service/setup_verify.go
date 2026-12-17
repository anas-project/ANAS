package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// Checks describe their evidence layer explicitly. A successful draft check or
// authenticated status read is never an end-to-end delivery assertion.
type setupVerificationCheck struct {
	ID         string     `json:"id"`
	Layer      string     `json:"layer"`
	State      string     `json:"state"`
	Reason     string     `json:"reason"`
	Action     string     `json:"action"`
	Required   bool       `json:"required"`
	CheckedAt  time.Time  `json:"checked_at"`
	ObservedAt *time.Time `json:"observed_at,omitempty"`
}

type setupVerification struct {
	direct           bool                     `json:"-"`
	selected         *ingressReport           `json:"-"`
	Revision         int64                    `json:"revision"`
	CheckedAt        time.Time                `json:"checked_at"`
	Enabled          bool                     `json:"enabled"`
	CanEnable        bool                     `json:"can_enable"`
	InboundEnabled   bool                     `json:"inbound_enabled"`
	OutboundVerified bool                     `json:"outbound_verified"`
	Checks           []setupVerificationCheck `json:"checks"`
	DNS              *setupDNSObservation     `json:"dns,omitempty"`
}

// setupVerify performs only bounded observations of an unchanged saved draft.
// It does not send mail, deploy, change DNS, persist test results, or enable a
// service. Its result must be discarded after an edit or a runtime restart.
func (s *loginHandler) setupVerify(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, 400, "invalid-request")
		return
	}
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String() {
		loginError(w, 403, "invalid-origin")
		return
	}
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		loginError(w, 400, "invalid-request")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
	var input struct {
		Revision *int64 `json:"revision"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if err != nil || !uniqueInstallJSON(raw, "revision") || decoder.Decode(&input) != nil || decoder.Decode(&extra) != io.EOF || input.Revision == nil || *input.Revision < 1 || *input.Revision >= 9007199254740991 {
		loginError(w, 400, "invalid-request")
		return
	}
	data, ok := s.store.(setupStore)
	if !ok {
		loginError(w, 503, "setup-unavailable")
		return
	}
	secret, _ := uniqueCookie(r, sessionCookie)
	state, err := data.SetupDraft(r.Context(), secret, person.Anchor, group)
	if err != nil {
		setupError(w, err)
		return
	}
	if state.Revision != *input.Revision {
		loginError(w, 409, "draft-changed")
		return
	}
	result := s.verifySetup(r.Context(), state)
	// Re-read both authorization and the draft after potentially slow network
	// observations. A result cannot authorize a different administrator, role,
	// session, or revision that replaced the one checked.
	current, currentGroup, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if current.Anchor != person.Anchor || currentGroup != group {
		loginError(w, 403, "administrator-required")
		return
	}
	fresh, err := data.SetupDraft(r.Context(), secret, person.Anchor, group)
	if err != nil {
		setupError(w, err)
		return
	}
	if fresh.Revision != state.Revision || fresh.Draft != state.Draft {
		loginError(w, 409, "draft-changed")
		return
	}
	// Read production proof only after the bounded live observations and the
	// unchanged-draft read. The original final authorization read also covers
	// this DB work; none of the observation handlers becomes a new producer.
	unprojected := result
	evidence := s.setupReadinessEvidence(r.Context())
	result = projectSetupReadiness(result, fresh, evidence, time.Now().UTC())
	current, currentGroup, ok = s.setupAccess(w, r)
	if !ok {
		return
	}
	if current.Anchor != person.Anchor || currentGroup != group {
		loginError(w, 403, "administrator-required")
		return
	}
	if !evidence.Current(fresh, time.Now().UTC()) {
		// Authentication and response preparation consume the original expiry.
		// Keep the new observations; never extend a prior positive proof.
		result = unprojected
	}
	reply(w, 200, result)
}

func (s *loginHandler) verifySetup(ctx context.Context, state store.SetupState) setupVerification {
	result := setupVerification{Revision: state.Revision, Checks: []setupVerificationCheck{}, direct: state.Draft.Inbound == "direct"}
	draft := state.Draft
	var sources []ingressReport
	var outbound string
	// Independent observations share the request cancellation and have their
	// own existing timeouts. No endpoint supplied by a draft is contacted.
	var work sync.WaitGroup
	work.Add(2)
	go func() {
		defer work.Done()
		if s.sources != nil {
			sources = s.sources.Inspect(ctx)
		}
	}()
	go func() { defer work.Done(); outbound = s.outboundRuntime(ctx) }()
	if draft.Domain != "" && strings.Contains(draft.Domain, ".") {
		dns := s.observeSetupDNS(ctx, draft.Domain, "")
		result.DNS = &dns
	}
	work.Wait()
	now := time.Now().UTC()
	result.CheckedAt = now
	add := func(id, layer, status, reason, action string, required bool) {
		result.Checks = append(result.Checks, setupVerificationCheck{ID: id, Layer: layer, State: status, Reason: reason, Action: action, Required: required, CheckedAt: now})
	}
	input := setupChecks(draft)
	if draft.Validate() == nil && state.Revision > 0 && input["source"] == "pending" && input["limits"] == "pending" && input["outbound"] == "pending" && (draft.NotificationURL == "") == (draft.NotificationSecretRef == "") {
		add("draft", "draft", "passed", "draft-complete", "none", true)
	} else {
		add("draft", "draft", "missing", "draft-incomplete", "complete-draft", true)
	}
	if input["limits"] == "pending" {
		add("limits", "configuration", "pending", "runtime-limits-unverified", "verify-running-limits", true)
	} else {
		add("limits", "configuration", "missing", "limits-not-confirmed", "complete-draft", true)
	}
	var selected *ingressReport
	matchedDomain, matches := false, 0
	for i := range sources {
		v := &sources[i]
		if v.Mode != "active" || v.binding == nil {
			continue
		}
		for _, domain := range v.Domains {
			if domain != draft.Domain {
				continue
			}
			matchedDomain = true
			mode := v.Provider
			if mode == "cloud-relay" && v.binding.CloudflareForward == nil {
				mode = "vps-direct"
			}
			if mode == draft.Inbound && v.binding.Origin == draft.SourceURL && v.binding.CapacityBytes > 0 && v.binding.CapacityBytes <= draft.Limits.CloudBytes && v.binding.DeliveredDays == draft.Limits.DeliveredDays && v.binding.Notifications == (draft.NotificationURL != "" && draft.NotificationSecretRef != "") {
				selected, matches = v, matches+1
			}
		}
	}
	if draft.Inbound == "direct" {
		status, reason, action := "missing", "direct-deployment-declaration-required", "apply-direct-deployment"
		if s.directRuntimePolicy() != nil {
			status, reason, action = "pending", "direct-external-receipt-required", "verify-direct-receiving"
		}
		add("inbound_configuration", "configuration", status, reason, action, true)
		add("public_smtp", "end-to-end", "unknown", "direct-external-receipt-required", "verify-direct-receiving", true)
		add("tls", "tls", "unknown", "direct-server-tls-and-nas-certificate-unverified", "verify-direct-receiving", true)
	} else if matches == 1 {
		add("inbound_configuration", "configuration", "passed", "source-binding-matched", "none", true)
	} else {
		selected = nil
		status, reason := "missing", "source-not-configured"
		if matchedDomain || matches > 1 {
			status, reason = "failed", "source-configuration-changed"
		}
		add("inbound_configuration", "configuration", status, reason, "apply-saved-configuration", true)
	}
	dependency := s.dependencyObservation(now)
	result.Checks = append(result.Checks, dependency)
	if result.DNS == nil {
		add("dns", "dns", "missing", "dns-domain-required", "complete-draft", true)
	} else {
		status, reason := "unknown", "dns-unavailable"
		switch result.DNS.Status {
		case "observed":
			status, reason = "pending", "dns-observed-not-route-verified"
			if setupRelayMXConflict(result.DNS, selected) {
				status, reason = "failed", "dns-mx-conflict"
			}
		case "not-found", "null-mx", "invalid-mx":
			status, reason = "failed", "dns-no-receiving-route"
		}
		add("dns", "dns", status, reason, "check-receiving-dns", true)
	}
	if draft.Inbound == "direct" {
		add("source_access", "authorization", "not-applicable", "direct-no-cloud-source", "none", false)
		add("cloud_storage", "end-to-end", "not-applicable", "direct-no-cloud-source", "none", false)
	} else {
		status, reason := "unknown", "source-observation-unavailable"
		if selected != nil {
			switch selected.CloudCheck {
			case "observed":
				status, reason = "passed", "source-authenticated"
				if selected.LocalCheck != "observed" {
					status, reason = "unknown", "source-observation-unavailable"
				}
			case "authentication-failed":
				status, reason = "failed", "source-authentication-failed"
			case "unreachable":
				status, reason = "failed", "source-unreachable"
			case "rate-limited":
				reason = "source-rate-limited"
			case "configuration-changed", "identity-changed":
				status, reason = "failed", "source-configuration-changed"
			}
		}
		add("source_access", "authorization", status, reason, "check-source-access", true)
		if selected != nil && selected.CloudCheck == "observed" && selected.Cloud != nil && selected.Cloud.StoragePressure() {
			add("cloud_storage", "end-to-end", "failed", "source-storage-pressure", "check-source-access", true)
		} else {
			add("cloud_storage", "end-to-end", "unknown", "storage-roundtrip-unverified", "complete-delivery-verification", true)
		}
	}
	if draft.Inbound == "worker-r2" || draft.Inbound == "cloud-relay" {
		status, reason := "unknown", "routing-access-unavailable"
		if selected != nil {
			switch selected.RuleRead {
			case "observed":
				status, reason = "pending", "routing-read-observed-write-unverified"
			case "authentication-failed":
				status, reason = "failed", "routing-authentication-failed"
			case "not-configured":
				status, reason = "missing", "routing-access-not-configured"
			}
		}
		add("routing_access", "authorization", status, reason, "check-source-access", true)
	}
	// Existing route revisions and complete counters are useful observations,
	// but neither identifies a canary bound to this saved configuration. They
	// cannot supply a positive enablement proof, even if non-zero or recent.
	if selected != nil && selected.Local != nil && selected.Local.RouteError == "cloudflare-rule-conflict" {
		add("routing", "end-to-end", "failed", "cloudflare-rule-conflict", "check-source-access", true)
	} else {
		add("routing", "end-to-end", "unknown", "recipient-routing-unverified", "complete-delivery-verification", true)
	}
	localReason := "local-delivery-unverified"
	if selected != nil && selected.Local != nil && selected.Local.Complete > 0 {
		localReason = "historical-delivery-not-verification"
	}
	add("local_delivery", "end-to-end", "unknown", localReason, "complete-delivery-verification", true)
	status, reason := "unknown", "outbound-observation-unavailable"
	if outbound == "not-configured" {
		status, reason = "missing", "outbound-not-configured"
	} else if outbound == "unverified" {
		status, reason = "pending", "outbound-configuration-unverified"
	}
	add("outbound_configuration", "configuration", status, reason, "apply-saved-configuration", true)
	add("outbound_delivery", "end-to-end", "unknown", "outbound-delivery-unverified", "complete-delivery-verification", true)
	if draft.Inbound == "direct" || draft.NotificationURL == "" && draft.NotificationSecretRef == "" {
		add("notification", "notification", "not-applicable", "notification-not-selected", "none", false)
	} else {
		add("notification", "notification", "unknown", "notification-delivery-unverified", "verify-notification-separately", true)
	}
	if draft.Inbound == "direct" && draft.Outbound.Provider == "direct" {
		add("account_quota", "account", "not-applicable", "direct-no-cloud-source", "none", false)
	} else {
		add("account_quota", "account", "unknown", "account-quota-unknown", "review-provider-quota", false)
	}
	// Preserve the selected in-process identity for the private Store proof
	// join performed after the handler's unchanged-draft read.
	result.selected = selected
	add("activation", "end-to-end", "pending", "current-activation-proof-required", "complete-delivery-verification", true)
	setupReadinessVerdict(&result)
	return result
}

func (s *loginHandler) dependencyObservation(now time.Time) setupVerificationCheck {
	out := setupVerificationCheck{ID: "dependencies", Layer: "dependencies", State: "unknown", Reason: "dependencies-not-observed", Action: "check-local-services", Required: true, CheckedAt: now}
	if s == nil || s.coordinator == nil {
		return out
	}
	s.coordinator.mu.RLock()
	last, lastError := s.coordinator.lastSuccess, s.coordinator.lastError
	s.coordinator.mu.RUnlock()
	if !last.IsZero() {
		out.ObservedAt = &last
	}
	if lastError != "" {
		out.State, out.Reason = "failed", "dependencies-unavailable"
	} else if !last.IsZero() && !last.After(now) && now.Sub(last) <= 2*time.Minute {
		out.State, out.Reason = "passed", "dependencies-recently-observed"
		out.Action = "none"
	} else if !last.IsZero() {
		out.Reason = "dependency-observation-stale"
	}
	return out
}
