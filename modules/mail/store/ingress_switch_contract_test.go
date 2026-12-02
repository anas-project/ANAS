// TEST_CASES: MAILMOD-T-120
package store

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func switchContractRequest() IngressSwitchRequest {
	return IngressSwitchRequest{OperationID: "verify-11111111111111111111111111111111", FromSource: "11111111-1111-4111-8111-111111111111", FromGeneration: "22222222-2222-4222-8222-222222222222", TargetSource: "33333333-3333-4333-8333-333333333333", TargetGeneration: "44444444-4444-4444-8444-444444444444", Addresses: []string{"bravo@example.test", "alpha@example.test"}}
}

func TestIngressSwitchFixedSelectionContract(t *testing.T) {
	original := switchContractRequest()
	before := append([]string(nil), original.Addresses...)
	a, digest, e := canonicalIngressSwitchRequest(original)
	if e != nil || !reflect.DeepEqual(a.Addresses, []string{"alpha@example.test", "bravo@example.test"}) || !reflect.DeepEqual(original.Addresses, before) {
		t.Fatalf("fixed selection must canonicalize an independent copy: %v", e)
	}
	reversed := switchContractRequest()
	reversed.Addresses = []string{"alpha@example.test", "bravo@example.test"}
	_, same, e := canonicalIngressSwitchRequest(reversed)
	if e != nil || same != digest {
		t.Fatal("input order changed exact immutable selected-set identity", e)
	}
	a.Addresses[0] = "mutated@example.test"
	if !reflect.DeepEqual(original.Addresses, before) {
		t.Fatal("canonical result aliases caller-owned selection")
	}
	for name, mutate := range map[string]func(*IngressSwitchRequest){
		"duplicate-selected-address": func(v *IngressSwitchRequest) { v.Addresses = []string{"alpha@example.test", "alpha@example.test"} },
		"empty-selection":            func(v *IngressSwitchRequest) { v.Addresses = nil },
		"noncanonical-case":          func(v *IngressSwitchRequest) { v.Addresses = []string{"Alpha@example.test"} },
		"surrounding-whitespace":     func(v *IngressSwitchRequest) { v.Addresses = []string{" alpha@example.test"} },
		"foreign-zero-generation":    func(v *IngressSwitchRequest) { v.TargetGeneration = "00000000-0000-0000-0000-000000000000" },
		"same-source":                func(v *IngressSwitchRequest) { v.TargetSource = v.FromSource },
		"client-operation-malformed": func(v *IngressSwitchRequest) { v.OperationID = "approve-all" },
		"selection-over-bound":       func(v *IngressSwitchRequest) { v.Addresses = make([]string, IngressSwitchMaximumAddresses+1) },
	} {
		t.Run(name, func(t *testing.T) {
			v := switchContractRequest()
			mutate(&v)
			if _, _, e := canonicalIngressSwitchRequest(v); e == nil {
				t.Fatal("invalid fixed selection was accepted")
			}
		})
	}
	for name, mutate := range map[string]func(*IngressSwitchRequest){
		"new-selected-address":  func(v *IngressSwitchRequest) { v.Addresses = append(v.Addresses, "charlie@example.test") },
		"new-source-generation": func(v *IngressSwitchRequest) { v.TargetGeneration = "55555555-5555-4555-8555-555555555555" },
		"new-client-operation":  func(v *IngressSwitchRequest) { v.OperationID = "verify-66666666666666666666666666666666" },
	} {
		t.Run(name, func(t *testing.T) {
			v := switchContractRequest()
			mutate(&v)
			_, changed, e := canonicalIngressSwitchRequest(v)
			if e != nil || changed == digest {
				t.Fatal("changed immutable request retained the original identity", e)
			}
		})
	}
}

func TestIngressSwitchPrivateCapabilityEncoding(t *testing.T) {
	const private = "must-never-be-exposed-by-the-public-DTO"
	values := []any{
		IngressSwitchClaim{LeaseToken: private, sessionID: private, authority: SetupVerificationAuthority{Session: private, Owner: private, Group: private}},
		IngressSwitchDeployment{From: IngressSwitchSource{Structure: private}},
		IngressSwitchExternalResult{DestinationID: private},
	}
	for _, v := range values {
		raw, e := json.Marshal(v)
		if e != nil || string(raw) != "{}" || strings.Contains(string(raw), private) {
			t.Fatalf("private authority/readback unexpectedly serialized: %T %v", v, e)
		}
	}
	public := IngressSwitchView{OperationID: "verify-11111111111111111111111111111111", Children: []IngressSwitchChildView{{Address: "alpha@example.test", State: "pending", AllowedActions: []string{"target-local"}, Steps: []IngressSwitchStepView{}}}}
	raw, e := json.Marshal(public)
	if e != nil {
		t.Fatal(e)
	}
	for _, unsafe := range []string{"lease_token", "authorization_epoch", "owner_anchor", "private_publication", "publication_handle", "service_token", "password"} {
		if strings.Contains(string(raw), unsafe) {
			t.Fatalf("private field %q escaped in switch status", unsafe)
		}
	}
}
