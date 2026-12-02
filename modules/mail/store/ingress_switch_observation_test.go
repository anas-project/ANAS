package store

import (
	"encoding/json"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"strings"
	"testing"
	"time"
)

// TEST_CASES: MAILMOD-T-120; isolated implementation, no catalog/PG assertion.
func TestIngressSwitchReadbackBindsOriginalStepAndAllApplicableLayers(t *testing.T) {
	now := time.Date(2026, 11, 15, 14, 0, 0, 0, time.UTC)
	c := IngressSwitchClaim{SourceID: "00000000-0000-0000-0000-000000000001", Generation: "00000000-0000-0000-0000-000000000002", Action: "target-local", Target: IngressRoute{Address: "alice@example.net"}, StartedAt: now.Add(-time.Second)}
	op := "00000000-0000-0000-0000-000000000003"
	base := IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, OperationID: op, StartedAt: c.StartedAt, CheckedAt: now, Source: &IngressRouteResult{SourceID: c.SourceID, Generation: c.Generation, OperationID: op, Revision: 1, Fingerprint: strings.Repeat("a", 64)}}
	if !ingressSwitchResultValid(c, base, now) {
		t.Fatal("original source readback rejected")
	}
	bad := []struct {
		name   string
		change func(*IngressSwitchExternalResult)
	}{
		{"source", func(r *IngressSwitchExternalResult) { r.SourceID = "00000000-0000-0000-0000-000000000004" }},
		{"generation", func(r *IngressSwitchExternalResult) { r.Generation = c.SourceID }},
		{"address", func(r *IngressSwitchExternalResult) { r.Address = "bob@example.net" }},
		{"operation", func(r *IngressSwitchExternalResult) { r.OperationID = c.SourceID }},
		{"pre-step", func(r *IngressSwitchExternalResult) { r.StartedAt = c.StartedAt.Add(-time.Nanosecond) }},
		{"future", func(r *IngressSwitchExternalResult) { r.CheckedAt = now.Add(time.Nanosecond) }},
		{"stale", func(r *IngressSwitchExternalResult) {
			r.StartedAt = now.Add(-91 * time.Second)
			r.CheckedAt = r.StartedAt
		}},
		{"not-applicable-source", func(r *IngressSwitchExternalResult) { r.NotApplicable = true }},
		{"incorrect-close", func(r *IngressSwitchExternalResult) { r.Removed = true }},
		{"mixed-proof", func(r *IngressSwitchExternalResult) { r.DestinationVerified = true }},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			r := base
			tc.change(&r)
			if ingressSwitchResultValid(c, r, now) {
				t.Fatal("different or incomplete original readback accepted")
			}
		})
	}
	t.Run("no-provider-destination", func(t *testing.T) {
		x := c
		x.Action = "destination"
		r := base
		r.Action = x.Action
		r.Source = nil
		r.NotApplicable = true
		if !ingressSwitchResultValid(x, r, now) {
			t.Fatal("explicit not-applicable shape rejected")
		}
		r.DestinationVerified = true
		if ingressSwitchResultValid(x, r, now) {
			t.Fatal("contradictory destination admitted")
		}
	})
	t.Run("public-direct-needs-real-layers", func(t *testing.T) {
		scope, pub := activationPublicFixture(sourceproof.PathSelfManagedRelay, now)
		x := c
		x.Action = "verify-public"
		x.TargetSource = scope.SourceID
		x.TargetGeneration = scope.Generation
		x.SourceID = scope.SourceID
		x.Generation = scope.Generation
		x.Target = IngressRoute{Address: scope.Address, MailboxID: scope.MailboxID, OwnerAnchor: scope.OwnerAnchor, ClaimVersion: scope.ClaimVersion}
		x.StartedAt = pub.StartedAt
		r := IngressSwitchExternalResult{SourceID: x.SourceID, Generation: x.Generation, Action: x.Action, Address: x.Target.Address, OperationID: op, StartedAt: x.StartedAt, CheckedAt: pub.CheckedAt, Public: &pub}
		if !ingressSwitchResultValid(x, r, now) {
			t.Fatal("complete original public observation rejected")
		}
		empty := sourceproof.PublicObservation{Scope: scope, StartedAt: pub.StartedAt, CheckedAt: pub.CheckedAt, ExpiresAt: pub.ExpiresAt}
		r.Public = &empty
		if ingressSwitchResultValid(x, r, now) {
			t.Fatal("unobserved direct MX path admitted")
		}
		copy := pub
		copy.Scope.Address = "other@example.net"
		r.Public = &copy
		if ingressSwitchResultValid(x, r, now) {
			t.Fatal("another mailbox public observation admitted")
		}
		copy = pub
		copy.DNS.Fact.ExpiresAt = now
		r.Public = &copy
		if ingressSwitchResultValid(x, r, now) {
			t.Fatal("expired DNS fact admitted")
		}
	})
}

// TEST_CASES: MAILMOD-T-120.
func TestIngressSwitchReadbackInternalValuesDoNotSerialize(t *testing.T) {
	r := IngressSwitchExternalResult{SourceID: "private-source", OperationID: "private-operation", DestinationID: "private-provider-id", Rule: &CloudflareRuleFact{ID: "private-rule"}, Public: &sourceproof.PublicObservation{}}
	raw, e := json.Marshal(r)
	if e != nil || string(raw) != "{}" {
		t.Fatalf("private observation serialized: bytes=%d err=%v", len(raw), e)
	}
}
