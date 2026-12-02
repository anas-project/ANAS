package hostaction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/actionabi"
)

func runtimeParametersFixture() RuntimeLimitsParameters {
	return RuntimeLimitsParameters{Schema: RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-1", Module: "gopeed", Instance: "u-1", Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64)}
}

func TestRuntimeLimitsParametersContainSelectorsOnly(t *testing.T) {
	p := runtimeParametersFixture()
	raw, _ := json.Marshal(p)
	for _, action := range []string{ActionRuntimePrepare, ActionRuntimeQuotaApply, ActionRuntimeLimitsCheck} {
		if _, err := CanonicalWireParameters(action, raw); err != nil {
			t.Fatal(action, err)
		}
		for _, extra := range []string{`"path":"/data"`, `"quota_bytes":0`, `"interface":"eth0"`, `"command":"modprobe"`, `"uid":0`, `"module":"other"`} {
			body := string(raw[:len(raw)-1]) + "," + extra + "}"
			if _, err := CanonicalWireParameters(action, []byte(body)); err == nil {
				t.Fatal("privileged input accepted", action, extra)
			}
		}
	}
}

func TestRuntimeLimitsExecuteUsesAuditAndTypedProjection(t *testing.T) {
	previous := runRuntimeLimits
	t.Cleanup(func() { runRuntimeLimits = previous })
	p := runtimeParametersFixture()
	raw, _ := json.Marshal(p)
	for _, fail := range []bool{false, true} {
		journal := &recordingJournal{}
		calls := 0
		runRuntimeLimits = func(ctx context.Context, action string, got RuntimeLimitsParameters) (RuntimeLimitsResult, error) {
			if len(journal.events) != 1 || got != p || action != ActionRuntimeLimitsCheck {
				t.Fatal("effect before audit or wrong binding")
			}
			calls++
			if fail {
				return RuntimeLimitsResult{}, errors.New("PRIVATE-DIAGNOSTIC")
			}
			return RuntimeLimitsResult{Schema: RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, QuotaVerified: true, SpaceKnown: true, SpaceVerified: true}, nil
		}
		call, err := prepare(actionabi.Request{ABI: actionabi.Version, JobID: "runtime-job", InvocationID: "runtime-inv", Action: ActionRuntimeLimitsCheck, Parameters: raw}, testPeer())
		if err != nil {
			t.Fatal(err)
		}
		e, err := executeRuntimeLimits(context.Background(), call, journal)
		if err != nil || calls != 1 || len(journal.events) != 2 {
			t.Fatal(e, err, calls)
		}
		if _, err = ProjectActionEvent(ActionRuntimeLimitsCheck, e); err != nil {
			t.Fatal(err)
		}
		if fail && (e.Error == nil || strings.Contains(e.Error.Message, "PRIVATE")) {
			t.Fatal("failure leaked or disappeared")
		}
		if _, err = executeRuntimeLimits(context.Background(), call, journal); err == nil || calls != 1 {
			t.Fatal("replayed invocation executed")
		}
	}
}

func TestRuntimeLimitsResultCannotClaimReadyWithoutAllProofs(t *testing.T) {
	p := runtimeParametersFixture()
	r := RuntimeLimitsResult{Schema: RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, Ready: true, QuotaVerified: true, SpaceKnown: true, SpaceVerified: true}
	if r.Validate() == nil {
		t.Fatal("missing network isolation proof accepted")
	}
	r.NetworkVerified = true
	if r.Validate() == nil {
		t.Fatal("missing write fence accepted")
	}
	r.GuardVerified = true
	if r.Validate() != nil {
		t.Fatal("complete proof rejected")
	}
}
