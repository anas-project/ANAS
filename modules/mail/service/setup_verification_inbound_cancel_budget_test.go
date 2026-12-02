// TEST_CASES: MAILMOD-T-119
package main

import (
	"net/http"
	"testing"
	"time"
)

// Cancellation preserves the initial, immediately-before-CAS, and post-CAS
// fresh administrator checks. It needs their complete10s windows plus DB3s;
// it cannot borrow time from an old run/claim or drop an authority check.
func TestIngressActivationCancelPreservesCompleteAuthorityWindow(t *testing.T) {
	work, write, ok := inboundVerificationWindow("/api/setup/verification/inbound/cancel", http.MethodPost)
	required := 3*(10*time.Second) + 3*time.Second
	if !ok || work < required || work != 35*time.Second || write != 40*time.Second || write < work+5*time.Second {
		t.Fatal("cancel envelope cannot cover all three original authority calls plus exact DB CAS")
	}
	if _, _, allowed := inboundVerificationWindow("/api/setup/verification/inbound/cancel-all", http.MethodPost); allowed {
		t.Fatal("extended timeout admitted an unregistered mutation")
	}
}
