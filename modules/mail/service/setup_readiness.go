package main

import (
	"context"
	"net/netip"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type setupRuntimeReadinessStore interface {
	SetupRuntimeReadiness(context.Context) (store.SetupReadinessEvidence, error)
}

func (s *loginHandler) setupReadinessEvidence(ctx context.Context) store.SetupReadinessEvidence {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	data, ok := s.store.(setupRuntimeReadinessStore)
	if !ok {
		return store.SetupReadinessEvidence{Reason: "readiness-evidence-unavailable"}
	}
	evidence, err := data.SetupRuntimeReadiness(ctx)
	if err != nil || ctx.Err() != nil {
		// Database errors and private proof material never enter the public response.
		return store.SetupReadinessEvidence{Reason: "readiness-evidence-unavailable"}
	}
	if evidence.Setup.Draft.Inbound == "direct" {
		policy := s.directRuntimePolicy()
		if policy == nil || evidence.Direct == nil || *policy != evidence.Direct.Query.Policy || evidence.Binding == nil || evidence.Binding.MailOrigin != s.origin.String() {
			evidence.Reason = "direct-deployed-runtime-unconfirmed"
		}
	}
	return evidence
}

func setupReadinessSameDomains(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]bool, len(a))
	for _, d := range a {
		if seen[d] {
			return false
		}
		seen[d] = true
	}
	for _, d := range b {
		if !seen[d] {
			return false
		}
		delete(seen, d)
	}
	return len(seen) == 0
}

func setupReadinessSourceMatches(e store.SetupReadinessEvidence, actual *ingress.SourceSpec) bool {
	if actual == nil || e.Binding == nil {
		return false
	}
	for _, expected := range e.Binding.Sources {
		if expected.ID != e.SourceID || expected.Generation != e.Generation {
			continue
		}
		return actual.ID == expected.ID && actual.Generation == expected.Generation &&
			actual.Provider == expected.Provider && actual.Mode == "active" &&
			expected.Mode == actual.Mode && actual.Origin == expected.Origin &&
			setupReadinessSameDomains(actual.Domains, expected.Domains) &&
			actual.CapacityBytes == expected.CapacityBytes &&
			actual.DeliveredDays == expected.DeliveredDays &&
			actual.Notifications == expected.Notifications &&
			(actual.CloudflareForward != nil) == (e.Setup.Draft.Inbound == "cloud-relay")
	}
	return false
}

func setupReadinessPolicy(e store.SetupReadinessEvidence) bool {
	if e.Setup.Draft.Inbound == "direct" {
		return e.Direct != nil && e.Binding != nil && e.Binding.NativeDirect != nil && len(e.Binding.Sources) == 0 && verificationInboundPolicy(store.SetupVerificationChecksClaim{Host: store.SetupVerificationClaim{Binding: e.Binding}, Input: store.SetupVerificationChecksInput{Draft: e.Setup.Draft}})
	}
	if e.Binding == nil {
		return false
	}
	var source *application.MailVerificationSource
	for i := range e.Binding.Sources {
		if e.Binding.Sources[i].ID == e.SourceID && e.Binding.Sources[i].Generation == e.Generation {
			source = &e.Binding.Sources[i]
		}
	}
	if source == nil {
		return false
	}
	claim := store.SetupVerificationChecksClaim{
		Host:  store.SetupVerificationClaim{Binding: e.Binding},
		Input: store.SetupVerificationChecksInput{Draft: e.Setup.Draft, Source: source},
	}
	return verificationInboundPolicy(claim)
}

func setupReadinessOutboundPolicy(e store.SetupReadinessEvidence) bool {
	return verificationOutboundPolicy(store.SetupVerificationChecksClaim{Host: store.SetupVerificationClaim{Binding: e.Binding}, Input: store.SetupVerificationChecksInput{Draft: e.Setup.Draft}})
}

// Direct VPS delivery requires every MX to name the configured SMTP host.
// With Cloudflare forwarding that host belongs to a separate delivery domain.
func setupRelayMXConflict(d *setupDNSObservation, selected *ingressReport) bool {
	if d == nil || d.Status != "observed" || selected == nil || selected.Provider != "cloud-relay" ||
		selected.binding == nil || selected.binding.CloudflareForward != nil {
		return false
	}
	public := selected.binding.PublicIngress
	if public == nil || public.SMTPHost == "" {
		return false
	}
	for _, mx := range d.Records {
		if mx.Host != public.SMTPHost {
			return true
		}
	}
	return false
}

// Compare the entire MX set before checking the previously verified peer.
// A resolver failure alone does not establish that the target changed.
func setupReadinessDNS(d *setupDNSObservation, e store.SetupReadinessEvidence) (state, reason string) {
	if d == nil || d.Status != "observed" || d.Domain != e.Public.DNS.Domain ||
		len(d.Records) == 0 || len(e.Public.DNS.MX) == 0 {
		return "unknown", "dns-unavailable"
	}
	expected := make(map[string]uint16, len(e.Public.DNS.MX))
	for _, mx := range e.Public.DNS.MX {
		if _, duplicate := expected[mx.Host]; duplicate {
			return "unknown", "dns-unavailable"
		}
		expected[mx.Host] = mx.Preference
	}
	var peer *setupMXRecord
	for i := range d.Records {
		actual := &d.Records[i]
		preference, ok := expected[actual.Host]
		if !ok || preference != actual.Preference {
			return "failed", "dns-mx-conflict"
		}
		delete(expected, actual.Host)
		if actual.Host == e.Public.Peer.Host {
			peer = actual
		}
	}
	if len(expected) != 0 {
		return "failed", "dns-mx-conflict"
	}
	if peer == nil {
		return "unknown", "dns-unavailable"
	}
	addresses, status := peer.A, peer.AStatus
	if e.Public.Peer.Address.Is6() {
		addresses, status = peer.AAAA, peer.AAAAStatus
	}
	if status != "observed" || len(addresses) == 0 {
		return "unknown", "dns-unavailable"
	}
	for _, raw := range addresses {
		address, err := netip.ParseAddr(raw)
		if err != nil {
			return "unknown", "dns-unavailable"
		}
		if address.Unmap() == e.Public.Peer.Address.Unmap() {
			return "passed", "current-dns-matches-original-public-proof"
		}
	}
	return "failed", "dns-target-conflict"
}

func setupReadinessReplace(checks []setupVerificationCheck, id, reason string, observed time.Time, now time.Time) {
	for i := range checks {
		// An earlier proof cannot override a failure observed by this request.
		if checks[i].ID == id && checks[i].State != "failed" {
			checks[i].State, checks[i].Reason, checks[i].Action = "passed", reason, "none"
			checks[i].CheckedAt = now
			checks[i].ObservedAt = &observed
		}
	}
}

func setupReadinessCheckPassed(checks []setupVerificationCheck, id string) bool {
	for _, c := range checks {
		if c.ID == id {
			return c.State == "passed"
		}
	}
	return false
}

func setupReadinessVerdict(result *setupVerification) {
	// Inbound activation and outbound final receipt are separate observed
	// capabilities. An unavailable receiver cannot withdraw a proven source.
	result.InboundEnabled = true
	inboundGates := []string{"activation", "source_access", "cloud_storage", "routing", "local_delivery", "dns", "limits", "dependencies"}
	if result.direct {
		inboundGates = []string{"activation", "inbound_configuration", "public_smtp", "tls", "routing", "local_delivery", "dns", "limits", "dependencies"}
		for _, id := range []string{"source_access", "cloud_storage"} {
			if !setupDirectNotApplicable(result.Checks, id) {
				result.InboundEnabled = false
			}
		}
	}
	for _, id := range inboundGates {
		if !setupReadinessCheckPassed(result.Checks, id) {
			result.InboundEnabled = false
		}
	}
	for _, check := range result.Checks {
		if (check.ID == "database" || check.ID == "authorization") && check.State != "passed" {
			result.InboundEnabled = false
		}
	}
	result.OutboundVerified = setupReadinessCheckPassed(result.Checks, "outbound_delivery")
	result.CanEnable = len(result.Checks) > 0
	for _, c := range result.Checks {
		if c.Required && c.State != "passed" && c.State != "not-applicable" {
			result.CanEnable = false
		}
	}
	// This is a projection of an existing explicit activation, never a writer.
	// Final receiver and selected notification evidence remain separate gates.
	result.Enabled = result.CanEnable && setupReadinessCheckPassed(result.Checks, "activation")
}

func projectSetupReadiness(result setupVerification, state store.SetupState, e store.SetupReadinessEvidence, now time.Time) setupVerification {
	result.Checks = append([]setupVerificationCheck(nil), result.Checks...)
	if state.Draft.Inbound == "direct" {
		return projectSetupDirectReadiness(result, state, e, now)
	}
	if !e.Current(state, now) || result.selected == nil ||
		result.selected.ID != e.SourceID || result.selected.Generation != e.Generation ||
		!setupReadinessSourceMatches(e, result.selected.binding) {
		return result
	}
	result.CheckedAt = now
	if setupReadinessPolicy(e) {
		setupReadinessReplace(result.Checks, "limits", "current-runtime-policy-bound", e.CheckedAt, now)
	}
	if setupReadinessOutboundPolicy(e) {
		// A failed or absent current native status is not replaced by configuration.
		for _, check := range result.Checks {
			if check.ID == "outbound_configuration" && check.Reason == "outbound-configuration-unverified" {
				setupReadinessReplace(result.Checks, check.ID, "current-outbound-policy-bound", e.CheckedAt, now)
			}
		}
	}
	if setupReadinessCheckPassed(result.Checks, "source_access") {
		setupReadinessReplace(result.Checks, "cloud_storage", "original-source-raw-roundtrip-proved", *e.InboundProofAt, now)
		setupReadinessReplace(result.Checks, "local_delivery", "original-native-stored-proof-current", *e.NativeProofAt, now)
		setupReadinessReplace(result.Checks, "activation", "explicit-activation-proof-current", *e.PublicProofAt, now)
		if state.Draft.Inbound == "vps-direct" || result.selected.RuleRead == "observed" {
			setupReadinessReplace(result.Checks, "routing", "current-route-original-delivery-proved", *e.PublicProofAt, now)
			setupReadinessReplace(result.Checks, "routing_access", "original-route-write-and-delivery-proved", *e.PublicProofAt, now)
		}
	}
	for i := range result.Checks {
		check := &result.Checks[i]
		if check.ID != "dns" || check.State != "pending" {
			continue
		}
		check.State, check.Reason = setupReadinessDNS(result.DNS, e)
		check.CheckedAt = now
		if check.State == "passed" {
			check.Action = "none"
			check.ObservedAt = &e.Public.DNS.Fact.CheckedAt
		}
	}
	// This timestamp is emitted only after the store revalidates the original
	// full receiver bytes against this exact current binding and native tuple.
	if e.OutboundProofAt != nil && !e.OutboundProofAt.IsZero() && !e.OutboundProofAt.After(e.CheckedAt) {
		setupReadinessReplace(result.Checks, "outbound_delivery", "independent-final-receiver-observed", *e.OutboundProofAt, now)
	}
	projectSetupNotification(result.Checks, e, now)
	setupReadinessVerdict(&result)
	return result
}

// /readyz uses the immutable source bindings already installed in this process.
// It does not add provider/DNS probes to a frequently polled health endpoint.
func (s *loginHandler) readinessSource(e store.SetupReadinessEvidence) *ingress.SourceSpec {
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok || runtime == nil {
		return nil
	}
	entry, ok := runtime.entries[e.SourceID]
	if !ok || !setupReadinessSourceMatches(e, &entry.spec) {
		return nil
	}
	spec := entry.spec
	return &spec
}

func (s *loginHandler) readinessProofChecks(e store.SetupReadinessEvidence, now time.Time) []setupVerificationCheck {
	if e.Setup.Draft.Inbound == "direct" {
		return s.readinessDirectProofChecks(e, now)
	}
	checks := []setupVerificationCheck{}
	add := func(id, layer, reason string, observed *time.Time) {
		state, action := "unknown", "complete-delivery-verification"
		if observed != nil {
			state, action = "passed", "none"
		}
		checks = append(checks, setupVerificationCheck{
			ID: id, Layer: layer, State: state, Reason: reason, Action: action,
			Required: true, CheckedAt: now, ObservedAt: observed,
		})
	}
	current := e.Current(e.Setup, now) && s.readinessSource(e) != nil
	if current {
		add("activation", "end-to-end", "explicit-activation-proof-current", e.PublicProofAt)
		add("source_access", "authorization", "current-source-binding-observed", &e.CheckedAt)
		add("cloud_storage", "end-to-end", "original-source-raw-roundtrip-proved", e.InboundProofAt)
		add("routing", "end-to-end", "current-route-original-delivery-proved", e.PublicProofAt)
		add("local_delivery", "end-to-end", "original-native-stored-proof-current", e.NativeProofAt)
		at := e.Public.DNS.Fact.CheckedAt
		add("dns", "dns", "original-public-dns-proof-current", &at)
	} else {
		for _, id := range []string{"activation", "source_access", "cloud_storage", "routing", "local_delivery", "dns"} {
			layer := "end-to-end"
			if id == "dns" {
				layer = "dns"
			}
			add(id, layer, "current-delivery-proof-unavailable", nil)
		}
	}
	if current && setupReadinessPolicy(e) {
		at := e.CheckedAt
		add("limits", "configuration", "current-runtime-policy-bound", &at)
	} else {
		add("limits", "configuration", "current-runtime-policy-unconfirmed", nil)
	}
	if current && e.OutboundProofAt != nil && !e.OutboundProofAt.IsZero() && !e.OutboundProofAt.After(e.CheckedAt) {
		add("outbound_delivery", "end-to-end", "independent-final-receiver-observed", e.OutboundProofAt)
	} else {
		add("outbound_delivery", "end-to-end", "outbound-final-receiver-proof-unconfirmed", nil)
	}
	if e.Setup.Draft.NotificationURL != "" || e.Setup.Draft.NotificationSecretRef != "" {
		add("notification", "notification", "notification-delivery-unverified", nil)
		if current {
			projectSetupNotification(checks, e, now)
		}
	}
	return checks
}
