package main

import (
	"math"
	"testing"
	"time"
)

func TestPolicyRetryPreservesFreshGrant(t *testing.T) {
	e := logoutEvidence{Subject: "anchor", PolicyCutoff: 100.5}
	for _, tc := range []struct {
		name    string
		session appSession
		want    bool
	}{
		{"old grant", appSession{Sub: "anchor", IssuedAt: 99}, true},
		{"cutoff second", appSession{Sub: "anchor", IssuedAt: 100}, true},
		{"new grant", appSession{Sub: "anchor", IssuedAt: 101}, false},
		{"other user", appSession{Sub: "other", IssuedAt: 99}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.revokes(&tc.session); got != tc.want {
				t.Fatalf("revokes = %v, want %v", got, tc.want)
			}
		})
	}
	if (logoutEvidence{SID: "one"}).revokes(&appSession{SID: "two"}) {
		t.Fatal("ordinary logout revoked a peer session")
	}
	if !(logoutEvidence{Subject: "anchor"}).revokes(&appSession{Sub: "anchor", IssuedAt: 101}) {
		t.Fatal("ordinary subject logout unexpectedly became cutoff-scoped")
	}
}

func TestPolicyCutoffWellFormedAfterJWTVerification(t *testing.T) {
	now := time.Now().Unix()
	for _, tc := range []struct {
		name   string
		policy interface{}
		sid    string
		valid  bool
	}{
		{"valid old cutoff", map[string]interface{}{"initiating_entity": "policy", "event_timestamp": float64(now - 600)}, "", true},
		{"not an object", "policy", "", false},
		{"wrong initiator", map[string]interface{}{"initiating_entity": "user", "event_timestamp": float64(now)}, "", false},
		{"missing cutoff", map[string]interface{}{"initiating_entity": "policy"}, "", false},
		{"text cutoff", map[string]interface{}{"initiating_entity": "policy", "event_timestamp": "100"}, "", false},
		{"future cutoff", map[string]interface{}{"initiating_entity": "policy", "event_timestamp": float64(now + 60)}, "", false},
		{"not finite", map[string]interface{}{"initiating_entity": "policy", "event_timestamp": math.Inf(1)}, "", false},
		{"mixed SID target", map[string]interface{}{"initiating_entity": "policy", "event_timestamp": float64(now)}, "one", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := map[string]interface{}{"iss": "issuer", "sub": "anchor", "aud": "client", "iat": float64(now), "exp": float64(now + 120), "jti": "unique", "sid": tc.sid,
				"events": map[string]interface{}{logoutEvent: map[string]interface{}{}, policyLogoutEvent: tc.policy}}
			e, err := validateLogoutClaims(claims, "already-verified-signature")
			if (err == nil) != tc.valid {
				t.Fatalf("accepted = %v, want %v", err == nil, tc.valid)
			}
			if tc.valid && e.PolicyCutoff != float64(now-600) {
				t.Fatal("retry replaced the original cutoff")
			}
		})
	}
}
