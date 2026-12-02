// TEST_CASES: MAILMOD-T-005
package store

import (
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func readinessGateFixture() (SetupState, setupReadinessGate, verificationRun, *application.MailVerificationPublicBinding) {
	now := time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC)
	pg, checked, expires := now.Add(-time.Hour), now.Add(-time.Second), now.Add(59*time.Second)
	state := SetupState{Revision: 3, Draft: SetupDraft{
		Inbound: "worker-r2", Domain: "example.net", SourceURL: "https://source.example.net",
		IngressSecretRef: "secrets.MAIL_SOURCE", Outbound: SetupOutbound{Provider: "direct"},
		LimitsConfirmed: true, Limits: SetupLimits{MailboxBytes: 1024, MessagesPerMinute: 10, CloudBytes: 4096, DeliveredDays: 7},
	}}
	binding := &application.MailVerificationPublicBinding{
		DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deployment-fixture",
		MailArtifactID: "mail-fixture", MailVersion: "0.1.0", MailRevision: 1,
		MailOrigin: "https://mail.example.net", WebmailOrigin: "https://webmail.example.net",
		Limits:               application.MailVerificationLimits{Domains: []string{"example.net"}, CapacityBytes: 1024, SendPerMinute: 10},
		IngressCapacityBytes: 4096,
		Sources: []application.MailVerificationSource{{
			ID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002",
			Provider: "worker-r2", Mode: "active", Origin: state.Draft.SourceURL, Domains: []string{"example.net"},
			CapacityBytes: 4096, DeliveredDays: 7,
		}},
		Outbound: application.MailVerificationOutbound{Default: "direct", Domains: map[string]string{}, Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}},
	}
	v := verificationRun{
		id: "30000000-0000-4000-8000-000000000003", operation: "verify-" + strings.Repeat("a", 32),
		revision: state.Revision, version: 9, draft: state.Draft, state: "waiting-producers",
		binding: binding, postgresStarted: pg, livePostgres: pg, now: now,
	}
	g := setupReadinessGate{
		source: binding.Sources[0].ID, generation: binding.Sources[0].Generation, run: v.id, operation: v.operation,
		handle: "mpb-" + strings.Repeat("a", 64), policy: "activated", publicationState: "observed",
		gateVersion: 4, probeVersion: 2, activatedPG: &pg, publicationChecked: &checked, publicationExpires: &expires,
	}
	return state, g, v, binding
}

func TestSetupReadinessPublicationGateRejectsStaleConfigurationAndEpoch(t *testing.T) {
	for _, mode := range []string{"current", "revision", "draft", "generation", "run", "operation", "handle", "legacy", "terminal", "probe-version", "postgres", "run-postgres", "run-terminal", "expired", "renewed-expiry", "future-observation", "changed-binding"} {
		t.Run(mode, func(t *testing.T) {
			state, gate, run, binding := readinessGateFixture()
			switch mode {
			case "revision":
				state.Revision++
			case "draft":
				state.Draft.Limits.MailboxBytes++
			case "generation":
				gate.generation = "40000000-0000-4000-8000-000000000004"
			case "run":
				gate.run = "40000000-0000-4000-8000-000000000004"
			case "operation":
				gate.operation = "verify-" + strings.Repeat("b", 32)
			case "handle":
				gate.handle = "not-a-publication-handle"
			case "legacy":
				gate.policy = "legacy-unverified"
			case "terminal":
				gate.publicationState = "terminal"
			case "probe-version":
				gate.probeVersion = 0
			case "postgres":
				other := run.livePostgres.Add(time.Second)
				gate.activatedPG = &other
			case "run-postgres":
				run.postgresStarted = run.livePostgres.Add(-time.Second)
			case "run-terminal":
				run.state = "unknown"
			case "expired":
				run.now = *gate.publicationExpires
			case "renewed-expiry":
				later := gate.publicationExpires.Add(time.Second)
				gate.publicationExpires = &later
			case "future-observation":
				run.now = gate.publicationChecked.Add(-time.Second)
			case "changed-binding":
				changed := *binding
				changed.DesiredConfigVersion = "cfgv-" + strings.Repeat("b", 64)
				run.binding = &changed
			}
			if got := setupReadinessGateCurrent(gate, run, state, binding); got != (mode == "current") {
				t.Fatal("current readiness gate accepted the wrong original tuple", mode, got)
			}
		})
	}
}

func TestSetupReadinessSourceSelectionRejectsASecondMatchingActiveSource(t *testing.T) {
	state, gate, _, binding := readinessGateFixture()
	if !setupReadinessSource(state.Draft, binding, gate.source, gate.generation) {
		t.Fatal("valid selected source rejected")
	}
	other := binding.Sources[0]
	other.ID = "40000000-0000-4000-8000-000000000004"
	other.Generation = "50000000-0000-4000-8000-000000000005"
	binding.Sources = append(binding.Sources, other)
	if setupReadinessSource(state.Draft, binding, gate.source, gate.generation) {
		t.Fatal("two active matching sources became one verified route")
	}
}

func TestSetupReadinessKeepsRelayAndForwardPublicPathsDistinct(t *testing.T) {
	for _, tc := range []struct {
		inbound, path string
		want          bool
	}{
		{"worker-r2", "worker", true},
		{"cloud-relay", "cloudflare-forward", true},
		{"vps-direct", "self-managed-relay", true},
		{"cloud-relay", "self-managed-relay", false},
		{"vps-direct", "cloudflare-forward", false},
		{"direct", "worker", false},
	} {
		if setupReadinessPublicPath(tc.inbound, tc.path) != tc.want {
			t.Fatal("different receiving path reused an original public proof", tc.inbound, tc.path)
		}
	}
}
