package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

func TestActivationFailurePersistsPrimaryBeforeRecoveryAndKeepsAllOutcomes(t *testing.T) {
	base := t.TempDir()
	err := recordActivationFailure(base, "candidate", "start_failed", errors.New("primary"), func() []map[string]any {
		state, err := loadDeploymentState(base, "candidate")
		if err != nil || state.Failure != "primary" || state.Status != "failed" || state.FailureDetail["primary"] == nil {
			t.Fatalf("primary not durable before recovery: %#v %v", state, err)
		}
		return []map[string]any{recoveryResult("candidate_stop", errors.New("stop error")), recoveryResult("previous_restore", errors.New("restore error"))}
	})
	if err.Code != "start_failed" {
		t.Fatalf("primary code changed: %v", err)
	}
	state, readErr := loadDeploymentState(base, "candidate")
	if readErr != nil || state.Failure != "primary" {
		t.Fatalf("primary overwritten: %#v %v", state, readErr)
	}
	results, ok := state.FailureDetail["recovery"].([]interface{})
	if !ok || len(results) != 2 {
		t.Fatalf("lost recovery: %#v", state.FailureDetail)
	}
}

func TestFailedCandidateCleanupCannotActivatePreviousDeployment(t *testing.T) {
	candidate, candidateRoot, _ := stopBarrierFixture(t, true)
	previous, previousRoot, _ := stopBarrierFixture(t, false)
	err := activationFailure(t.TempDir(), "candidate", "start_failed", errors.New("primary failure"),
		candidate, candidateRoot, previous, previousRoot, false)
	results, ok := err.Detail["recovery"].([]map[string]any)
	if !ok || len(results) != 2 || results[0]["phase"] != "candidate_stop" || results[0]["status"] != "failed" ||
		results[1]["phase"] != "previous_restore" || results[1]["status"] != "failed" ||
		results[1]["message"] != "not attempted: module cleanup remains unconfirmed" {
		t.Fatal("an unconfirmed candidate was replaced by an automatic recovery activation", err.Detail)
	}
}

func TestActivationFailureNamesTheFailedModule(t *testing.T) {
	cause := &moduleActivationError{module: "samba_dc", err: errors.New("exit status 1")}
	failure := recordActivationFailure(t.TempDir(), "missing", "start_failed", cause, func() []map[string]any { return nil })
	primary, _ := failure.Detail["primary"].(map[string]any)
	if primary["module"] != "samba_dc" {
		t.Fatalf("primary = %#v", primary)
	}
	if cause.Error() != cause.err.Error() || !errors.Is(cause, cause.err) {
		t.Fatal("Module wrapper changed the error text or chain")
	}
}

// CONSOLEUX-R-067: only the credential barrier publishes its reason; command
// output of other activation failures stays private.
func TestActivationFailurePublishesOnlyTheBarrierReason(t *testing.T) {
	const reason = "deployment module postgres credential barrier: postgres hook credential_probe failed for credential postgres.superuser"
	barrier := &moduleActivationError{module: "postgres", err: &publicActivationError{error: errors.New(reason), reason: reason}}
	private := &moduleActivationError{module: "postgres", err: fmt.Errorf("exit status 1: %s", "PASSWORD=secret")}
	for _, failure := range []*CLIError{
		recordActivationFailure(t.TempDir(), "missing", "start_failed", barrier, func() []map[string]any { return nil }),
		startFailure(barrier),
	} {
		if failure.Code != "start_failed" || failure.Detail[application.PublicReasonDetailKey] != reason {
			t.Fatalf("barrier failure = %#v", failure)
		}
	}
	for _, failure := range []*CLIError{
		recordActivationFailure(t.TempDir(), "missing", "start_failed", private, func() []map[string]any { return nil }),
		startFailure(private),
	} {
		if _, ok := failure.Detail[application.PublicReasonDetailKey]; ok {
			t.Fatalf("private failure was published: %#v", failure)
		}
	}
}

func TestStartDeploymentPublishesFailedCredentialBarrier(t *testing.T) {
	dir := t.TempDir()
	mod := Module{Name: "demo", SourceDir: dir, RuntimeType: "none", Hook: HookConfig{
		Command: []string{"sh", "-c", "cat >/dev/null; echo hook-output-with-desired-value >&2; exit 1"},
		Phases:  []string{"credential_probe"},
	}}
	a := hookBoundaryApp(t, mod, nil, map[string]string{"DEMO_SECRET": "desired-value"})
	a.credentials = []deploymentCredential{{ID: "demo.secret", SecretKey: "DEMO_SECRET", Owner: "demo", Authority: "anas", RotationMode: "reconcile", Generation: 1,
		Lifecycle: deploymentCredentialLifecycle{Probe: "probe", Reconcile: "reconcile", Verify: "verify"}}}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "demo"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", ".env"), []byte("DEMO_SECRET=desired-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var public *publicActivationError
	err := startDeployment(a, root, []string{"demo"}, false)
	if !errors.As(err, &public) {
		t.Fatalf("startDeployment = %v", err)
	}
	if !strings.Contains(public.reason, "hook credential_probe failed for credential demo.secret") || strings.Contains(public.reason, "desired-value") {
		t.Fatalf("reason = %q", public.reason)
	}
}
