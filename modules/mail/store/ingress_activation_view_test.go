package store

// TEST_CASES: MAILMOD-T-119
// Only the new DB-derived action projection; real query/claim races require PG.
import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestIngressActivationHistoryActionsOnlyCurrentDurableSnapshot(t *testing.T) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	snapshot := func() inboundActionSnapshot {
		expires := now.Add(15 * time.Minute)
		c := &inboundCanary{id: "child", source: "source", generation: "generation", mode: InboundAutomaticPublic, created: now, expires: expires, postgres: now.Add(-time.Hour), state: "prepared"}
		return inboundActionSnapshot{run: verificationRun{now: now, expires: expires, bindingExpires: &expires, livePostgres: c.postgres}, child: c, gate: ingressGate{canary: c.id}, current: true, gateCurrent: true, steps: []SetupVerificationInboundStep{{Name: "prepare", State: "observed"}}}
	}
	has := func(v []string, s string) bool {
		for _, x := range v {
			if x == s {
				return true
			}
		}
		return false
	}
	assertOnly := func(t *testing.T, x inboundActionSnapshot, want, reconcile []string) {
		t.Helper()
		a, r := inboundPermittedActions(x)
		if !reflect.DeepEqual(a, want) || !reflect.DeepEqual(r, reconcile) {
			t.Fatalf("actions=%v reconcile=%v want %v/%v", a, r, want, reconcile)
		}
	}
	t.Run("before-child-real-prepare", func(t *testing.T) {
		x := snapshot()
		x.child = nil
		x.steps = nil
		assertOnly(t, x, []string{"prepare"}, []string{})
	})
	t.Run("before-child-other-live-arm", func(t *testing.T) {
		x := snapshot()
		x.child = nil
		x.sourceBusy = true
		assertOnly(t, x, []string{}, []string{})
	})
	t.Run("prepare-needs-full-original-window", func(t *testing.T) {
		x := snapshot()
		x.child = nil
		short := now.Add(118 * time.Second)
		x.run.bindingExpires = &short
		assertOnly(t, x, []string{}, []string{})
	})
	t.Run("source-step-cannot-infer-public-pass", func(t *testing.T) {
		x := snapshot()
		assertOnly(t, x, []string{"cancel", "close-source-route", "source-route"}, []string{})
	})
	t.Run("manual-raw-only-current-unconsumed", func(t *testing.T) {
		x := snapshot()
		x.child.mode = InboundExternalEML
		a, _ := inboundPermittedActions(x)
		if !has(a, "download-message") || has(a, "public-send") || has(a, "activate") {
			t.Fatal(a)
		}
		x.child.chosen = "original-task"
		a, _ = inboundPermittedActions(x)
		if has(a, "download-message") {
			t.Fatal("already selected copy exposed another download")
		}
	})
	for _, reason := range []string{"session", "draft", "target", "administrator", "postgres", "receipt-expired"} {
		t.Run("current-"+reason+"-changed-shrink-only", func(t *testing.T) {
			x := snapshot()
			x.current = false
			x.child.mode = InboundExternalEML
			assertOnly(t, x, []string{"cancel", "close-source-route"}, []string{})
		})
	}
	t.Run("generation-changed-no-action", func(t *testing.T) { x := snapshot(); x.gateCurrent = false; assertOnly(t, x, []string{}, []string{}) })
	t.Run("gate-points-to-other-canary", func(t *testing.T) { x := snapshot(); x.gate.canary = "other"; assertOnly(t, x, []string{}, []string{}) })
	t.Run("lease-busy-no-second-effect", func(t *testing.T) {
		x := snapshot()
		x.run.lease = "owned-lease"
		assertOnly(t, x, []string{"cancel", "close-source-route"}, []string{})
	})
	t.Run("unknown-create-readback-only", func(t *testing.T) {
		x := snapshot()
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "source-route", State: "unknown"})
		assertOnly(t, x, []string{"cancel"}, []string{"source-route"})
	})
	t.Run("unknown-smtp-never-reconciled-or-resent", func(t *testing.T) {
		x := snapshot()
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "public-send", State: "unknown"})
		a, r := inboundPermittedActions(x)
		if has(a, "public-send") || has(a, "activate") || len(r) != 0 {
			t.Fatalf("%v %v", a, r)
		}
	})
	t.Run("actual-forward-destination-first", func(t *testing.T) {
		x := snapshot()
		x.sourceOpen = true
		x.forward = true
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "source-route", State: "observed"})
		a, _ := inboundPermittedActions(x)
		if !has(a, "destination") || has(a, "public-rule") {
			t.Fatal(a)
		}
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "destination", State: "observed"})
		a, _ = inboundPermittedActions(x)
		if has(a, "destination") || !has(a, "public-rule") {
			t.Fatal(a)
		}
	})
	t.Run("public-scope-and-exact-step-before-once-send", func(t *testing.T) {
		x := snapshot()
		x.sourceOpen = true
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "source-route", State: "observed"}, SetupVerificationInboundStep{Name: "public-rule", State: "observed"})
		a, _ := inboundPermittedActions(x)
		if has(a, "public-send") {
			t.Fatal("scope absent")
		}
		x.publicScope = true
		a, _ = inboundPermittedActions(x)
		if !has(a, "public-send") || has(a, "activate") {
			t.Fatal(a)
		}
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "public-send", State: "failed"})
		a, _ = inboundPermittedActions(x)
		if has(a, "public-send") {
			t.Fatal("failed original step replay")
		}
	})
	t.Run("data250-and-source-flags-not-whole-chain", func(t *testing.T) {
		x := snapshot()
		x.sourceOpen = true
		x.publicScope = true
		x.child.sourceProof = &now
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "source-route", State: "observed"}, SetupVerificationInboundStep{Name: "public-rule", State: "observed"}, SetupVerificationInboundStep{Name: "public-send", State: "observed"})
		a, _ := inboundPermittedActions(x)
		if has(a, "activate") {
			t.Fatal("only accepted/source flags inferred public proof")
		}
		x.publicChain = true
		a, _ = inboundPermittedActions(x)
		if !has(a, "activate") {
			t.Fatal(a)
		}
	})
	t.Run("receipt-not-enough-for-final-action", func(t *testing.T) {
		x := snapshot()
		x.sourceOpen = true
		x.publicChain = true
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "source-route", State: "observed"}, SetupVerificationInboundStep{Name: "public-send", State: "observed"})
		expires := now.Add(178 * time.Second)
		x.run.bindingExpires = &expires
		a, _ := inboundPermittedActions(x)
		if has(a, "activate") {
			t.Fatal(a)
		}
	})
	t.Run("expiry-keeps-owned-shrink-no-old-consent", func(t *testing.T) {
		x := snapshot()
		x.current = false
		x.child.revoked = &now
		x.child.expires = now.Add(-time.Second)
		x.child.publicIntroduced = true
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "public-rule", State: "observed"})
		assertOnly(t, x, []string{"close-public-rule"}, []string{})
		x.steps = append(x.steps, SetupVerificationInboundStep{Name: "close-public-rule", State: "observed"})
		assertOnly(t, x, []string{"close-source-route"}, []string{})
	})
	for _, state := range []string{"activated", "closed"} {
		t.Run("closed-history-"+state+"-no-revocation", func(t *testing.T) {
			x := snapshot()
			x.child.state = state
			x.child.closed = &now
			assertOnly(t, x, []string{}, []string{})
		})
	}
	t.Run("duplicate-step-fails-closed", func(t *testing.T) {
		x := snapshot()
		x.steps = append(x.steps, x.steps[0])
		assertOnly(t, x, []string{}, []string{})
	})
	t.Run("empty-arrays-and-no-private-authority-in-json", func(t *testing.T) {
		v := SetupVerificationInboundView{Steps: []SetupVerificationInboundStep{}, PermittedActions: []string{}, ReconcilableActions: []string{}}
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		s := string(raw)
		for _, field := range []string{`"permitted_actions":[]`, `"reconcilable_actions":[]`, `"steps":[]`, `"enabled":false`} {
			if !strings.Contains(s, field) {
				t.Fatal(s)
			}
		}
		for _, field := range []string{"receipt", "raw_sha256", "nonce", "lease_token", "session_id", "mpb-", "sourceproof"} {
			if strings.Contains(s, field) {
				t.Fatal("private field exposed", field)
			}
		}
	})
}
