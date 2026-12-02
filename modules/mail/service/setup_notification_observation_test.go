// TEST_CASES: MAILMOD-T-005
package main

import (
	"testing"
	"time"
)

func TestNotificationV2ObservationFailurePreservesUnknownWithoutReceipt(t *testing.T) {
	for _, mode := range []string{"unavailable", "wrong-draft-endpoint", "wrong-deployment-origin", "invalid-endpoint", "stale-current", "wrong-persisted-endpoint", "missing-passed-receipt", "missing-failed-receipt", "missing-pending-receipt", "wrong-state-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			_, data, _, _ := readinessProofFixture(t)
			data.state.Draft.NotificationURL = data.evidence.Binding.MailOrigin
			data.state.Draft.NotificationSecretRef = "secrets.MAIL_NOTIFY"
			data.evidence.Setup = data.state
			data.evidence.Binding.Sources[0].Notifications = true
			e := data.evidence
			e.NotificationState, e.NotificationReason = "unknown", "notification-observation-unavailable"
			now := time.Now().UTC()
			switch mode {
			case "wrong-draft-endpoint":
				e.Setup.Draft.NotificationURL = "https://other.example.net"
			case "wrong-deployment-origin":
				e.Binding.MailOrigin = "https://other.example.net"
			case "invalid-endpoint":
				e.Setup.Draft.NotificationURL = "http://mail.example.net"
			case "stale-current":
				e.ExpiresAt = now.Add(-time.Second)
			case "wrong-persisted-endpoint":
				e.NotificationEndpoint = "https://other.example.net/api/ingress/notify"
			case "missing-passed-receipt":
				e.NotificationState, e.NotificationReason = "passed", "authenticated-notification-received"
			case "missing-failed-receipt":
				e.NotificationState, e.NotificationReason = "failed", "notification-expired"
			case "missing-pending-receipt":
				e.NotificationReason = "notification-processing-pending"
			case "wrong-state-unavailable":
				e.NotificationState = "passed"
			}
			endpoint, inbound := e.NotificationEndpoint, e.InboundProofAt
			state, reason, at := setupNotificationStatus(e, now)
			want := "notification-delivery-unverified"
			if mode == "unavailable" {
				want = "notification-observation-unavailable"
			}
			if state != "unknown" || reason != want || at != nil {
				t.Fatalf("%s: got %s/%s/%v, want unknown/%s/nil", mode, state, reason, at, want)
			}
			if e.NotificationEndpoint != endpoint || e.NotificationProofAt != nil || e.InboundProofAt != inbound || e.OutboundProofAt != nil {
				t.Fatal("unknown notification observation changed independent proof or invented an endpoint")
			}
		})
	}
}
