package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestCredentialReadyBarrierUnavailableDeadlineAndCancellation(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(strconv.FormatBool(cancelled), func(t *testing.T) {
			dir := t.TempDir()
			mod := Module{Name: "demo", SourceDir: dir, Hook: HookConfig{
				Command: []string{"sh", "-c", `cat >/dev/null; printf '%s' '{"credential":{"credential_id":"demo.secret","status":"unavailable"}}'`},
				Phases:  []string{"credential_probe"},
			}}
			a := hookBoundaryApp(t, mod, nil, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a.commandContext = ctx
			now := time.Unix(1_700_000_000, 0)
			start := now
			originalNow, originalPause := credentialBarrierNow, credentialBarrierRetryPause
			credentialBarrierNow = func() time.Time { return now }
			credentialBarrierRetryPause = func() {
				now = now.Add(time.Minute)
				if cancelled {
					cancel()
				}
			}
			t.Cleanup(func() { credentialBarrierNow, credentialBarrierRetryPause = originalNow, originalPause })
			credential := deploymentCredential{ID: "demo.secret", SecretKey: "DEMO_SECRET", Owner: "demo", Authority: "anas", Lifecycle: deploymentCredentialLifecycle{Probe: "probe"}}
			result, err := a.runCredentialHookEventually(mod, "credential_probe", dir, map[string]string{"DEMO_SECRET": "desired"}, credential)
			if cancelled {
				if !errors.Is(err, context.Canceled) || now.Sub(start) != time.Minute {
					t.Fatal("cancelled activation kept waiting")
				}
			} else if err != nil || result.Status != "unavailable" || now.Sub(start) != credentialBarrierStartupTimeout {
				t.Fatal("unavailable authority escaped its bounded startup window")
			}
		})
	}
}

func TestCredentialReadyBarrierAllowsSlowAuthorityAfterManyFastUnavailableProbes(t *testing.T) {
	dir := t.TempDir()
	ready, counter := filepath.Join(dir, "ready"), filepath.Join(dir, "probe-count")
	script := `payload=$(cat)
case "$payload" in
 *credential_probe*)
  count=0; test ! -f ` + counter + ` || count=$(cat ` + counter + `)
  printf '%s' "$((count + 1))" > ` + counter + `
  if test -f ` + ready + `; then status=match; else status=unavailable; fi
  printf '{"credential":{"credential_id":"demo.secret","status":"%s"}}' "$status" ;;
 *credential_verify*) printf '%s' '{"credential":{"credential_id":"demo.secret","status":"match"}}' ;;
 *) exit 23 ;;
esac`
	mod := Module{Name: "demo", SourceDir: dir, Hook: HookConfig{Command: []string{"sh", "-c", script}, Phases: []string{"credential_probe", "credential_reconcile", "credential_verify"}}}
	a := hookBoundaryApp(t, mod, nil, nil)
	a.credentials = []deploymentCredential{{ID: "demo.secret", SecretKey: "DEMO_SECRET", Owner: "demo", Authority: "anas", RotationMode: "reconcile", Generation: 1,
		Lifecycle: deploymentCredentialLifecycle{Probe: "probe", Reconcile: "reconcile", Verify: "verify"}}}
	start := time.Unix(1_700_000_000, 0)
	now := start
	originalNow, originalPause := credentialBarrierNow, credentialBarrierRetryPause
	credentialBarrierNow = func() time.Time { return now }
	credentialBarrierRetryPause = func() {
		now = now.Add(time.Second)
		if now.Sub(start) >= 80*time.Second {
			if err := os.WriteFile(ready, []byte("ready"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() { credentialBarrierNow, credentialBarrierRetryPause = originalNow, originalPause })
	if err := a.coordinateModuleCredentials(mod, dir, map[string]string{"DEMO_SECRET": "desired"}); err != nil {
		t.Fatalf("the authority became ready after 80 seconds, but activation failed early: %v", err)
	}
	body, err := os.ReadFile(counter)
	if err != nil {
		t.Fatal(err)
	}
	count, err := strconv.Atoi(string(body))
	if err != nil || count <= 20 {
		t.Fatal("the startup test did not exercise more than twenty unavailable probes")
	}
}
