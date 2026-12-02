package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// readiness exposes only coarse, non-secret service gates. Administrator-only
// source identities, DNS records and saved drafts stay behind /api/setup/verify.
// Container liveness uses /healthz independently so an incomplete tutorial can
// be opened and repaired without pretending that public mail is operational.
func readiness(w http.ResponseWriter, r *http.Request, db *sql.DB, login http.Handler) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		loginError(w, http.StatusMethodNotAllowed, "method-not-allowed")
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, http.StatusBadRequest, "invalid-request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	now := time.Now().UTC()
	checks := []setupVerificationCheck{}
	var evidence store.SetupReadinessEvidence
	add := func(id, layer, state, reason, action string) {
		checks = append(checks, setupVerificationCheck{ID: id, Layer: layer, State: state, Reason: reason, Action: action, Required: true, CheckedAt: now})
	}
	if db != nil && db.PingContext(ctx) == nil {
		add("database", "dependencies", "passed", "database-available", "none")
	} else {
		add("database", "dependencies", "failed", "database-unavailable", "check-local-services")
	}
	h, initialized := login.(*loginHandler)
	if initialized && h != nil {
		add("authorization", "dependencies", "passed", "authorization-initialized", "none")
		checks = append(checks, h.dependencyObservation(time.Now().UTC()))
		state, reason := "unknown", "outbound-observation-unavailable"
		switch h.outboundRuntime(ctx) {
		case "not-configured":
			state, reason = "missing", "outbound-not-configured"
		case "unverified":
			state, reason = "pending", "outbound-configuration-unverified"
		}
		add("outbound_configuration", "configuration", state, reason, "apply-saved-configuration")
		evidence = h.setupReadinessEvidence(ctx)
		now = time.Now().UTC()
		if evidence.Current(evidence.Setup, now) && (h.readinessSource(evidence) != nil || h.readinessDirectCurrent(evidence, now)) &&
			setupReadinessOutboundPolicy(evidence) && reason == "outbound-configuration-unverified" {
			setupReadinessReplace(checks, "outbound_configuration", "current-outbound-policy-bound", evidence.CheckedAt, now)
		}
		checks = append(checks, h.readinessProofChecks(evidence, now)...)
	} else {
		add("authorization", "dependencies", "missing", "authorization-not-initialized", "check-local-services")
		add("activation", "end-to-end", "pending", "current-activation-proof-required", "complete-delivery-verification")
	}
	if initialized && h != nil && !evidence.Current(evidence.Setup, time.Now().UTC()) {
		// A positive tuple cannot outlive its original publication/public proof.
		for i := range checks {
			if checks[i].ObservedAt != nil && checks[i].ID != "dependencies" {
				checks[i].State, checks[i].Reason, checks[i].Action = "unknown", "current-delivery-proof-unavailable", "complete-delivery-verification"
				checks[i].ObservedAt = nil
			}
		}
	}
	result := setupVerification{Checks: checks, direct: evidence.Setup.Draft.Inbound == "direct"}
	setupReadinessVerdict(&result)
	status, code := "setup-verification-required", http.StatusServiceUnavailable
	if result.Enabled {
		status, code = "ready", http.StatusOK
	}
	reply(w, code, map[string]any{
		"status": status, "enabled": result.Enabled, "can_enable": result.CanEnable,
		"inbound_enabled": result.InboundEnabled, "outbound_verified": result.OutboundVerified,
		"checked_at": time.Now().UTC(), "checks": checks, "setup_path": "/setup",
	})
}
