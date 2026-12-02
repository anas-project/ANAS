package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TEST_CASES: MAILMOD-T-120; targeted new readback contract, no real PG claim.
func TestIngressSwitchExistingReadbackPreservesOriginalState(t *testing.T) {
	source := "00000000-0000-0000-0000-000000000001"
	gen := "00000000-0000-0000-0000-000000000002"
	op := "00000000-0000-0000-0000-000000000003"
	first := IngressRouteBinding{IngressBinding: IngressBinding{SourceID: source, Generation: gen, Address: "a@example.net", MailboxID: "00000000-0000-0000-0000-000000000004", OwnerAnchor: "00000000-0000-0000-0000-000000000005", ClaimVersion: "00000000-0000-0000-0000-000000000006", FirstSequence: 1}}
	second := first
	second.Address = "b@example.net"
	second.MailboxID = "00000000-0000-0000-0000-000000000007"
	base := IngressSwitchExternalResult{SourceID: source, Generation: gen, Action: "target-local", Address: first.Address, OperationID: op, Source: &IngressRouteResult{SourceID: source, Generation: gen, OperationID: op, Fingerprint: strings.Repeat("a", 64), Revision: 7, Sequence: 12, Bindings: []IngressRouteBinding{second, first}}}
	raw, e := ingressSwitchExistingPayload(base)
	if e != nil {
		t.Fatal(e)
	}
	clone := func() IngressSwitchExternalResult {
		v := base
		s := *base.Source
		s.Bindings = append([]IngressRouteBinding{}, base.Source.Bindings...)
		v.Source = &s
		return v
	}
	t.Run("order-and-mail-sequence", func(t *testing.T) {
		v := clone()
		v.Source.Bindings[0], v.Source.Bindings[1] = v.Source.Bindings[1], v.Source.Bindings[0]
		v.Source.Sequence++
		v.StartedAt = time.Now()
		v.CheckedAt = v.StartedAt
		if !ingressSwitchSameExistingReadback(raw, v) {
			t.Fatal("same routes and newer mail sequence refused")
		}
		if base.Source.Bindings[0].Address != "b@example.net" {
			t.Fatal("input order mutated")
		}
	})
	cases := []struct {
		name   string
		change func(*IngressSwitchExternalResult)
	}{
		{"old-sequence", func(v *IngressSwitchExternalResult) { v.Source.Sequence-- }},
		{"different-revision", func(v *IngressSwitchExternalResult) { v.Source.Revision++ }},
		{"different-operation", func(v *IngressSwitchExternalResult) { v.OperationID = gen; v.Source.OperationID = gen }},
		{"different-child", func(v *IngressSwitchExternalResult) { v.Address = second.Address }},
		{"different-generation", func(v *IngressSwitchExternalResult) { v.Generation = source; v.Source.Generation = source }},
		{"different-binding", func(v *IngressSwitchExternalResult) { v.Source.Bindings[0].ClaimVersion = source }},
		{"changed-close-boundary", func(v *IngressSwitchExternalResult) { n := int64(12); v.Source.Bindings[0].ClosedSequence = &n }},
		{"not-applicable-is-not-existing", func(v *IngressSwitchExternalResult) { v.NotApplicable = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := clone()
			tc.change(&v)
			if ingressSwitchSameExistingReadback(raw, v) {
				t.Fatal("different prior-state receipt accepted")
			}
		})
	}
}
func TestIngressSwitchExistingReadbackIsNotPublicProof(t *testing.T) {
	v := IngressSwitchExternalResult{Action: "verify-public"}
	if _, e := ingressSwitchExistingPayload(v); e == nil {
		t.Fatal("public path proof replaced with existing-state marker")
	}
	v = IngressSwitchExternalResult{Action: "target-public", OperationID: "00000000-0000-0000-0000-000000000003", Rule: &CloudflareRuleFact{ID: "rule-a", Fingerprint: strings.Repeat("b", 64)}}
	raw, e := ingressSwitchExistingPayload(v)
	if e != nil {
		t.Fatal(e)
	}
	v.Rule = &CloudflareRuleFact{ID: "rule-b", Fingerprint: strings.Repeat("b", 64)}
	if ingressSwitchSameExistingReadback(raw, v) {
		t.Fatal("another provider rule accepted")
	}
	encoded, e := json.Marshal(v)
	if e != nil || string(encoded) != "{}" {
		t.Fatal("private readback escaped into public JSON")
	}
}
