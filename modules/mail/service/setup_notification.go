package main

import (
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// The current typed Store projection carries only a previously authenticated
// durable v2 receipt. No current config value or successful callback alone
// manufactures native delivery or outbound-final-receiver evidence.
func setupNotificationStatus(e store.SetupReadinessEvidence, now time.Time) (string, string, *time.Time) {
	unknown := "notification-delivery-unverified"
	if !e.Current(e.Setup, now) || e.Setup.Draft.Inbound == "direct" ||
		e.Setup.Draft.NotificationURL == "" || e.Setup.Draft.NotificationSecretRef == "" {
		return "unknown", unknown, nil
	}
	want, err := sourceproof.NotificationEndpoint(e.Setup.Draft.NotificationURL)
	deployed, deploymentErr := sourceproof.NotificationEndpoint(e.Binding.MailOrigin)
	if err != nil || deploymentErr != nil || want != deployed {
		return "unknown", unknown, nil
	}
	// A failed optional read has no durable endpoint observation. Report only
	// that unknown state after the trusted current configuration matches;
	// never fill an endpoint or create a positive receipt from configuration.
	if e.NotificationEndpoint == "" && e.NotificationState == "unknown" &&
		e.NotificationReason == "notification-observation-unavailable" {
		return "unknown", e.NotificationReason, nil
	}
	if e.NotificationEndpoint != want {
		return "unknown", unknown, nil
	}
	if e.NotificationState == "passed" && e.NotificationReason == "authenticated-notification-received" &&
		e.NotificationProofAt != nil && !e.NotificationProofAt.IsZero() && !e.NotificationProofAt.After(e.CheckedAt) {
		return "passed", e.NotificationReason, e.NotificationProofAt
	}
	if e.NotificationState == "failed" && e.NotificationReason == "notification-expired" {
		return "failed", e.NotificationReason, nil
	}
	if e.NotificationReason == "notification-processing-pending" || e.NotificationReason == "notification-observation-unavailable" {
		unknown = e.NotificationReason
	}
	return "unknown", unknown, nil
}

func projectSetupNotification(checks []setupVerificationCheck, e store.SetupReadinessEvidence, now time.Time) {
	state, reason, observed := setupNotificationStatus(e, now)
	for i := range checks {
		if checks[i].ID != "notification" || checks[i].State == "not-applicable" {
			continue
		}
		checks[i].State, checks[i].Reason, checks[i].ObservedAt = state, reason, observed
		checks[i].CheckedAt = now
		checks[i].Action = "verify-notification-separately"
		if state == "passed" {
			checks[i].Action = "none"
		}
	}
}
