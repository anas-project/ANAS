package hostaction

// TEST_CASES: GPD-T-026
import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRuntimeLimitsAcceptsGeneratedDeploymentIdentity(t *testing.T) {
	// Match newDeploymentID's timestamp spelling, not the lowercase names
	// historically used by the hand-built installation fixtures.
	p := runtimeParametersFixture()
	p.DeploymentID = time.Date(2026, 11, 12, 6, 5, 4, 0, time.UTC).Format("20060102T150405Z") + "-0a1b2c3d"
	body, _ := json.Marshal(p)
	got, err := DecodeRuntimeLimitsParameters(body)
	if err != nil || got != p {
		t.Fatal("Core-generated deployment rejected", err)
	}
	for _, action := range []string{ActionRuntimePrepare, ActionRuntimeLimitsCheck, ActionRuntimeGuard, ActionRuntimeQuotaApply} {
		if _, err := CanonicalWireParameters(action, body); err != nil {
			t.Fatal("generated deployment failed wire selector", action, err)
		}
	}
	r := RuntimeLimitsResult{Schema: p.Schema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest}
	if err := r.Validate(); err != nil {
		t.Fatal("generated deployment failed result validation", err)
	}
}

func TestRuntimeDeploymentIdentityRejectsPathsAndMalformedValues(t *testing.T) {
	for _, id := range []string{"", ".", "..", "../outside", "/tmp/escape", "a/b", `a\b`, "bad\x00id", "bad\nid", "bad\rid", "two words", ".hidden", strings.Repeat("a", 129), "部署"} {
		p := runtimeParametersFixture()
		p.DeploymentID = id
		body, _ := json.Marshal(p)
		if _, err := DecodeRuntimeLimitsParameters(body); err == nil {
			t.Fatal("invalid deployment selector accepted", id)
		}
		r := RuntimeLimitsResult{Schema: p.Schema, DeploymentID: id, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest}
		if err := r.Validate(); err == nil {
			t.Fatal("invalid deployment result accepted", id)
		}
	}
	for _, field := range []string{"module", "instance"} {
		p := runtimeParametersFixture()
		if field == "module" {
			p.Module = "UPPERCASE"
		} else {
			p.Instance = "UPPERCASE"
		}
		body, _ := json.Marshal(p)
		if _, err := DecodeRuntimeLimitsParameters(body); err == nil {
			t.Fatal("deployment spelling leaked into managed identity", field)
		}
	}
}
