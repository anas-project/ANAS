// TEST_CASES: MAILMOD-T-005
package main

import (
	"testing"
	"time"
)

func TestNotificationV2ReadinessKeepsInboundAndOutboundIndependent(t *testing.T) {
	for _, mode := range []string{"received", "without-outbound", "legacy", "wrong-endpoint", "future", "pending", "expired"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, source := readinessProofFixture(t)
			data.state.Draft.NotificationURL = data.evidence.Binding.MailOrigin
			data.state.Draft.NotificationSecretRef = "secrets.MAIL_NOTIFY"
			data.evidence.Setup = data.state
			data.evidence.Binding.Sources[0].Notifications = true
			source.reports[0].binding.Notifications = true
			at := data.evidence.CheckedAt.Add(-time.Second)
			data.evidence.NotificationEndpoint = data.evidence.Binding.MailOrigin + "/api/ingress/notify"
			data.evidence.NotificationProofAt = &at
			data.evidence.NotificationState, data.evidence.NotificationReason = "passed", "authenticated-notification-received"
			if mode != "without-outbound" {
				data.evidence.OutboundProofAt = &at
			}
			switch mode {
			case "legacy":
				data.evidence.NotificationProofAt = nil
				data.evidence.NotificationEndpoint = ""
			case "wrong-endpoint":
				data.evidence.NotificationEndpoint = "https://other.example.net/api/ingress/notify"
			case "future":
				v := time.Now().Add(time.Hour)
				data.evidence.NotificationProofAt = &v
			case "pending":
				data.evidence.NotificationProofAt = nil
				data.evidence.NotificationState = "unknown"
				data.evidence.NotificationReason = "notification-processing-pending"
			case "expired":
				data.evidence.NotificationProofAt = nil
				data.evidence.NotificationState = "failed"
				data.evidence.NotificationReason = "notification-expired"
			}
			// Existing component fixtures supply only local typed dependencies.
			// No listener, network, database, or actual delivery runs here.
			base := h.verifySetup(t.Context(), data.state)
			for i := range base.Checks {
				if base.Checks[i].ID == "outbound_configuration" {
					base.Checks[i].State = "passed"
					base.Checks[i].Reason = "fixture-current-outbound"
				}
			}
			result := projectSetupReadiness(base, data.state, data.evidence, time.Now().UTC())
			check := verificationCheck(t, result, "notification")
			want := "unknown"
			if mode == "received" || mode == "without-outbound" {
				want = "passed"
			}
			if mode == "expired" {
				want = "failed"
			}
			if check.State != want || !result.InboundEnabled || result.OutboundVerified != (mode != "without-outbound") ||
				result.Enabled != (mode == "received") {
				t.Fatal("notification changed independent capability", mode, check, result)
			}
			h.sources = &ingressRuntime{entries: map[string]ingressEntry{data.evidence.SourceID: {spec: *source.reports[0].binding}}}
			ready := setupVerification{Checks: h.readinessProofChecks(data.evidence, time.Now().UTC())}
			if verificationCheck(t, ready, "notification").State != want {
				t.Fatal("readyz disagreed with configuration projection")
			}
		})
	}
}
