// TEST_CASES: LLNG-READY-T-011
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testRevocations(t *testing.T) *revocationStore {
	t.Helper()
	s, err := newRevocationStore(filepath.Join(t.TempDir(), "revocations.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func allowed(t *testing.T, s *revocationStore, cookie, sid, subject string, issued float64, want bool) {
	t.Helper()
	ok, err := s.observe(cookie, sid, subject, issued)
	if err != nil || ok != want {
		t.Fatalf("allowed=%v error=%v, want %v", ok, err, want)
	}
}
func TestGatewayRevocationSurvivesRestartAndKeepsIndependentSessions(t *testing.T) {
	s := testRevocations(t)
	issued := float64(time.Now().Unix() - 10)
	a, b, peer := reference("cookie", "a"), reference("cookie", "b"), reference("cookie", "peer")
	allowed(t, s, a, "sid-a", "synthetic-person", issued, true)
	allowed(t, s, b, "sid-b", "synthetic-person", issued, true)
	allowed(t, s, peer, "sid-peer", "other", issued, true)
	if err := s.revoke("logout-1", "sid-a", "synthetic-person", 0); err != nil {
		t.Fatal(err)
	}
	var err error
	s, err = newRevocationStore(s.path)
	if err != nil {
		t.Fatal(err)
	}
	allowed(t, s, a, "sid-a", "synthetic-person", issued, false)
	allowed(t, s, b, "sid-b", "synthetic-person", issued, true)
	allowed(t, s, peer, "sid-peer", "other", issued, true)
	// A refreshed cookie cannot bypass the same revoked native session.
	allowed(t, s, reference("cookie", "refreshed-a"), "sid-a", "synthetic-person", issued+5, false)
	if err := s.localLogout(b); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, b, "sid-b", "synthetic-person", issued, false)
	allowed(t, s, peer, "sid-peer", "other", issued, true)
	contents, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"synthetic-person", "sid-a", "sid-b", "logout-1", "refreshed-a"} {
		if strings.Contains(string(contents), secret) {
			t.Fatal("state contains an unhashed reference")
		}
	}
}
func TestGatewayPolicyRetryPreservesOriginalCutoffAndNewGrant(t *testing.T) {
	s := testRevocations(t)
	cutoff := float64(time.Now().Unix()-10) + 0.5
	if err := s.revoke("policy-1", "", "person", cutoff); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "old"), "old-sid", "person", cutoff-1, false)
	allowed(t, s, reference("cookie", "new"), "new-sid", "person", cutoff+1, true)
	// Delivery after a new grant carries a fresh JWT, but keeps its event time.
	if err := s.revoke("policy-retry", "", "person", cutoff); err != nil {
		t.Fatal(err)
	}
	if err := s.revoke("policy-older", "", "person", cutoff-5); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "new"), "new-sid", "person", cutoff+1, true)
	allowed(t, s, reference("cookie", "peer"), "peer-sid", "peer", cutoff-5, true)
	if err := s.revoke("policy-1", "", "person", cutoff+99); err != nil {
		t.Fatal(err)
	}
	if got := s.doc.Subjects[reference("sub", "person")]; got != cutoff {
		t.Fatalf("replay advanced cutoff: %v", got)
	}
}

func TestGatewayLogoutWithSubjectDoesNotRevokeAnotherSubject(t *testing.T) {
	s := testRevocations(t)
	issued := float64(time.Now().Unix() - 10)
	allowed(t, s, reference("cookie", "person"), "same-sid", "person", issued, true)
	if err := s.revoke("wrong-pair", "same-sid", "another-person", 0); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "person"), "same-sid", "person", issued, true)
	if err := s.revoke("right-pair", "same-sid", "person", 0); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "person"), "same-sid", "person", issued, false)
}

func TestGatewayUnobservedCookieCannotReturnWithARefreshedRepresentation(t *testing.T) {
	s := testRevocations(t)
	issued := float64(time.Now().Unix() - 10)
	if err := s.localLogout(reference("cookie", "unobserved")); err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "unobserved"), "same-sid", "person", issued, false)
	var err error
	s, err = newRevocationStore(s.path)
	if err != nil {
		t.Fatal(err)
	}
	allowed(t, s, reference("cookie", "refreshed"), "same-sid", "person", issued+5, false)
	allowed(t, s, reference("cookie", "peer"), "independent-sid", "person", issued, true)
}
func TestGatewayRevocationWriteFailureCannotAcknowledgeOrPublish(t *testing.T) {
	s := testRevocations(t)
	if err := os.Mkdir(s.path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.revoke("event", "sid", "person", 0); err == nil {
		t.Fatal("failed persistence acknowledged")
	}
	if len(s.doc.SIDs) != 0 || len(s.doc.Seen) != 0 {
		t.Fatal("failed persistence published memory")
	}
}
func TestGatewayCorruptRevocationStateFailsClosed(t *testing.T) {
	s := testRevocations(t)
	for _, doc := range []string{`{invalid`, `{"version":1}`, `{"version":99,"sids":{},"subjects":{},"cookies":{},"seen":{},"sessions":{},"flows":{}}`} {
		if err := os.WriteFile(s.path, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := newRevocationStore(s.path); err == nil {
			t.Fatal("corrupt state accepted")
		}
	}
}
func TestGatewayBrowserLogoutStateIsOneTimeAcrossRestart(t *testing.T) {
	s := testRevocations(t)
	if err := s.flow(reference("cookie", "browser-cookie"), "browser-state", false); err != nil {
		t.Fatal(err)
	}
	loaded, err := newRevocationStore(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := loaded.flow("", "foreign-state", true); err == nil {
		t.Fatal("foreign browser state accepted")
	}
	if err := loaded.flow("", "browser-state", true); err != nil {
		t.Fatal(err)
	}
	if err := loaded.flow("", "browser-state", true); err == nil {
		t.Fatal("browser state replay accepted")
	}
}

func TestGatewayRepeatedLogoutUsesOneFlowSlotPerCookie(t *testing.T) {
	s := testRevocations(t)
	cookie := reference("cookie", "same-cookie")
	for _, state := range []string{"first", "second", "last"} {
		if err := s.flow(cookie, state, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.doc.Flows) != 1 {
		t.Fatal("repeated logout grew pending flows")
	}
	if err := s.flow("", "first", true); err == nil {
		t.Fatal("superseded flow accepted")
	}
	if err := s.flow("", "last", true); err != nil {
		t.Fatal(err)
	}
}
