// TEST_CASES: MAILMOD-T-120
package store

import "testing"

func TestIngressSwitchSourceLockOrderIsCanonical(t *testing.T) {
	a := ingressGateKey{"11111111-1111-4111-8111-111111111111", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}
	b := ingressGateKey{"22222222-2222-4222-8222-222222222222", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}
	got, e := orderedIngressGateKeys([]ingressGateKey{b, a, b})
	if e != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("noncanonical lock set: %v", e)
	}
	changed := a
	changed.generation = b.generation
	if _, e = orderedIngressGateKeys([]ingressGateKey{a, changed}); e == nil {
		t.Fatal("same source with two generations was accepted")
	}
	if _, e = orderedIngressGateKeys(nil); e == nil {
		t.Fatal("empty lock set was accepted")
	}
	bad := a
	bad.source = " " + bad.source
	if _, e = orderedIngressGateKeys([]ingressGateKey{bad}); e == nil {
		t.Fatal("noncanonical identity was accepted")
	}
}
