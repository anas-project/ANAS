package main

import (
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"net/netip"
	"time"
)

func (s *loginHandler) directRuntimePolicy() *sourceproof.DirectPolicy {
	if s == nil {
		return nil
	}
	policy, e := nativeDirectPolicy(s.nativeInbound)
	if e != nil {
		return nil
	}
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok || runtime == nil || len(runtime.entries) != 0 || runtime.directPolicy == nil || *runtime.directPolicy != policy {
		return nil
	}
	return &policy
}
func (s *loginHandler) readinessDirectCurrent(e store.SetupReadinessEvidence, now time.Time) bool {
	p := s.directRuntimePolicy()
	return p != nil && e.Direct != nil && *p == e.Direct.Query.Policy && e.Setup.Draft.Inbound == "direct" && e.Current(e.Setup, now)
}
func setupDirectNotApplicable(checks []setupVerificationCheck, id string) bool {
	for _, c := range checks {
		if c.ID == id {
			return c.State == "not-applicable" && !c.Required && c.Reason == "direct-no-cloud-source"
		}
	}
	return false
}

// A failed new DNS read cannot be hidden by the saved original public proof.
func setupDirectDNSMatches(d *setupDNSObservation, p sourceproof.DirectPublic) bool {
	if d == nil || d.Status != "observed" || d.Domain != p.Domain || len(d.Records) != len(p.MX) || len(p.MX) == 0 {
		return false
	}
	expectedMX := map[string]uint16{}
	expectedIP := map[string]bool{}
	for _, m := range p.MX {
		if _, ok := expectedMX[m.Host]; ok {
			return false
		}
		expectedMX[m.Host] = m.Preference
	}
	for _, a := range p.Addresses {
		expectedIP[a.Address] = true
	}
	found := map[string]bool{}
	for _, m := range d.Records {
		pref, ok := expectedMX[m.Host]
		if !ok || pref != m.Preference || m.Host != p.Host {
			return false
		}
		delete(expectedMX, m.Host)
		for _, rr := range []struct {
			values []string
			status string
		}{{m.A, m.AStatus}, {m.AAAA, m.AAAAStatus}} {
			if rr.status != "observed" && rr.status != "not-found" || rr.status == "not-found" && len(rr.values) != 0 {
				return false
			}
			for _, raw := range rr.values {
				ip, e := netip.ParseAddr(raw)
				if e != nil || !sourceproof.GloballyRoutable(ip) || !expectedIP[ip.String()] || found[ip.String()] {
					return false
				}
				found[ip.String()] = true
			}
		}
	}
	return len(expectedMX) == 0 && len(found) == len(expectedIP)
}
func projectSetupDirectReadiness(result setupVerification, state store.SetupState, e store.SetupReadinessEvidence, now time.Time) setupVerification {
	result.direct = true
	if !e.Current(state, now) || e.Direct == nil || result.selected != nil || !setupDirectNotApplicable(result.Checks, "source_access") || !setupDirectNotApplicable(result.Checks, "cloud_storage") {
		return result
	}
	result.CheckedAt = now
	if setupReadinessPolicy(e) {
		setupReadinessReplace(result.Checks, "limits", "current-runtime-policy-bound", e.CheckedAt, now)
	}
	setupReadinessReplace(result.Checks, "inbound_configuration", "current-direct-deployment-bound", e.CheckedAt, now)
	setupReadinessReplace(result.Checks, "public_smtp", "manual-external-public-peer-received", *e.InboundProofAt, now)
	setupReadinessReplace(result.Checks, "routing", "direct-exact-recipient-projection-proved", *e.NativeProofAt, now)
	setupReadinessReplace(result.Checks, "local_delivery", "direct-unique-guid-full-mime-proved", *e.NativeProofAt, now)
	setupReadinessReplace(result.Checks, "activation", "explicit-manual-direct-proof-current", *e.PublicProofAt, now)
	if setupDirectDNSMatches(result.DNS, e.Direct.CurrentPublic) {
		setupReadinessReplace(result.Checks, "dns", "current-direct-mx-addresses-proved", e.Direct.CurrentPublic.CheckedAt, now)
		setupReadinessReplace(result.Checks, "tls", "server-tls-and-nas-ca-hostname-verified", e.Direct.CurrentPublic.CheckedAt, now)
	}
	if setupReadinessOutboundPolicy(e) {
		for _, check := range result.Checks {
			if check.ID == "outbound_configuration" && check.Reason == "outbound-configuration-unverified" {
				setupReadinessReplace(result.Checks, check.ID, "current-outbound-policy-bound", e.CheckedAt, now)
			}
		}
	}
	if e.OutboundProofAt != nil && !e.OutboundProofAt.IsZero() && !e.OutboundProofAt.After(e.CheckedAt) {
		setupReadinessReplace(result.Checks, "outbound_delivery", "independent-final-receiver-observed", *e.OutboundProofAt, now)
	}
	setupReadinessVerdict(&result)
	return result
}
func (s *loginHandler) readinessDirectProofChecks(e store.SetupReadinessEvidence, now time.Time) []setupVerificationCheck {
	current := s.readinessDirectCurrent(e, now)
	checks := []setupVerificationCheck{}
	add := func(id, layer, reason string, at *time.Time) {
		state, action := "unknown", "verify-direct-receiving"
		if at != nil {
			state, action = "passed", "none"
		}
		checks = append(checks, setupVerificationCheck{ID: id, Layer: layer, State: state, Reason: reason, Action: action, Required: true, CheckedAt: now, ObservedAt: at})
	}
	for _, id := range []string{"source_access", "cloud_storage"} {
		checks = append(checks, setupVerificationCheck{ID: id, Layer: "end-to-end", State: "not-applicable", Reason: "direct-no-cloud-source", Action: "none", Required: false, CheckedAt: now})
	}
	for _, item := range []struct {
		id, layer, reason string
		at                *time.Time
	}{{"activation", "end-to-end", "explicit-manual-direct-proof-current", e.PublicProofAt}, {"inbound_configuration", "configuration", "current-direct-deployment-bound", &e.CheckedAt}, {"public_smtp", "end-to-end", "manual-external-public-peer-received", e.InboundProofAt}, {"tls", "tls", "server-tls-and-nas-ca-hostname-verified", e.PublicProofAt}, {"routing", "end-to-end", "direct-exact-recipient-projection-proved", e.NativeProofAt}, {"local_delivery", "end-to-end", "direct-unique-guid-full-mime-proved", e.NativeProofAt}, {"dns", "dns", "current-direct-mx-addresses-proved", e.PublicProofAt}} {
		at, reason := item.at, item.reason
		if !current {
			at, reason = nil, "current-direct-proof-unavailable"
		}
		add(item.id, item.layer, reason, at)
	}
	if current && setupReadinessPolicy(e) {
		add("limits", "configuration", "current-runtime-policy-bound", &e.CheckedAt)
	} else {
		add("limits", "configuration", "current-runtime-policy-unconfirmed", nil)
	}
	if current && e.OutboundProofAt != nil && !e.OutboundProofAt.IsZero() && !e.OutboundProofAt.After(e.CheckedAt) {
		add("outbound_delivery", "end-to-end", "independent-final-receiver-observed", e.OutboundProofAt)
	} else {
		add("outbound_delivery", "end-to-end", "outbound-final-receiver-proof-unconfirmed", nil)
	}
	return checks
}
