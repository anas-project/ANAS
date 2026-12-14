package store

import "testing"

// New switches create the target public rule before closing the old one;
// children advanced by an older version keep the old order until they finish.
func TestIngressSwitchPublicOrder(t *testing.T) {
	walk := func(state, reason string) []string {
		out := []string{}
		for i := 0; i < 10; i++ {
			action := nextIngressSwitchAction(state, reason)
			if action == "" {
				return out
			}
			out = append(out, action)
			state, reason = ingressSwitchAdvance(action, state)
		}
		t.Fatal("switch order does not terminate")
		return nil
	}
	same := func(name string, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatal(name, got)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatal(name, got)
			}
		}
	}
	same("new", walk("pending", "target-local-pending"), []string{"target-local", "destination", "target-public", "close-old-public", "verify-public", "close-old-local"})
	same("legacy-before-close", walk("destination-confirmed", "old-public-close-pending"), []string{"close-old-public", "target-public", "verify-public", "close-old-local"})
	same("legacy-closed", walk("old-public-closed", "target-public-pending"), []string{"target-public", "verify-public", "close-old-local"})
	same("legacy-created", walk("target-public-confirmed", "public-path-pending"), []string{"verify-public", "close-old-local"})
	same("new-created", walk("target-public-confirmed", "old-public-close-pending"), []string{"close-old-public", "verify-public", "close-old-local"})
	if s, r := ingressSwitchAdvance("destination", "target-local-confirmed"); s != "destination-confirmed" || r != "target-public-pending" {
		t.Fatal("destination does not lead to target-public", s, r)
	}
}
