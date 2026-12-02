package auth_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-013
func TestDelayedPolicyKeepsNewAuthorizationAndRejectsOldCookie(t *testing.T) {
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	now := time.Now().Truncate(time.Second)
	old := f.login(anchorA, now.Add(-2*time.Minute))
	other := f.login(anchorB, now.Add(-time.Minute))
	cutoff := now.Add(-30 * time.Second)
	fresh := f.login(anchorA, now.Add(-10*time.Second))
	// This is the FIRST delivery of a policy boundary later than the old
	// cookie, but earlier than an actually completed new authentication.
	// A fresh iat/jti is not a new directory event or a reason to stop it.
	for _, id := range []string{"delayed-first", "delayed-retry"} {
		if response := f.notify(f.logoutToken(anchorA, cutoff, id)); response.Code != 200 {
			t.Fatal("genuine signed delayed policy was not acknowledged", response.Code)
		}
		if len(f.server.PendingStops()) != 0 {
			t.Fatal("delayed notification queued a stop after newer authorization")
		}
		if response := f.request("GET", "/api/v1/tasks", old, "", nil); response.Code != 401 {
			t.Fatal("old cookie survived its actual directory boundary", response.Code)
		}
		for _, cookie := range []*http.Cookie{fresh, other} {
			if response := f.request("GET", "/api/v1/tasks", cookie, "", nil); response.Code != 204 {
				t.Fatal("new or unrelated authorization was revoked", response.Code)
			}
		}
		var status struct {
			Resume  bool `json:"resume_required"`
			Pending bool `json:"stop_pending"`
		}
		response := f.request("GET", "/_anas/session", fresh, "", nil)
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Resume || status.Pending {
			t.Fatal("late notice recreated a resume/stop latch")
		}
	}
	// A genuinely later directory loss still revokes that new authorization.
	// Protection against an old notice must not ignore all later notices.
	newCutoff := now.Add(-5 * time.Second)
	if response := f.notify(f.logoutToken(anchorA, newCutoff, "actual-new-loss")); response.Code != 200 {
		t.Fatal("new policy was not acknowledged")
	}
	if !f.server.PendingStops()[anchorA].Equal(newCutoff) {
		t.Fatal("new directory loss did not enqueue the exact stop boundary")
	}
	if response := f.request("GET", "/api/v1/tasks", fresh, "", nil); response.Code != 401 {
		t.Fatal("new directory loss left the previous authorization active")
	}
	if response := f.request("GET", "/api/v1/tasks", other, "", nil); response.Code != 204 {
		t.Fatal("new directory loss affected an unrelated user")
	}
}
