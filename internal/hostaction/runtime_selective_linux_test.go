//go:build linux

package hostaction

// TEST_CASES: GPD-T-028
import (
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/runtimeguard"
)

func TestRuntimeFenceMatchesInstancePolicy(t *testing.T) {
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 4096,
		Instances: map[string]deployment.InstanceLimits{"alice": {Service: "a", FileTarget: "/downloads", QuotaBytes: 65536}, "bob": {Service: "b", FileTarget: "/downloads", QuotaBytes: 131072}}}
	digest, err := limits.InstanceDigest("bob")
	if err != nil {
		t.Fatal(err)
	}
	generation := strings.Repeat("a", 64)
	status := runtimeguard.Status{Generation: generation, LimitsDigest: digest, Running: true, Released: true, SpaceOK: true}
	if !runtimeFenceMatches(limits, "bob", generation, status) {
		t.Fatal("current instance fence was not accepted")
	}
	oldWhole, _ := limits.Digest()
	changed := limits.Instances["alice"]
	changed.QuotaBytes /= 2
	limits.Instances["alice"] = changed
	newWhole, _ := limits.Digest()
	if oldWhole == newWhole || !runtimeFenceMatches(limits, "bob", generation, status) {
		t.Fatal("another person's policy invalidated an unchanged live fence")
	}
	for _, name := range []string{"whole-policy", "other-instance", "generation", "not-running", "not-released", "space-unknown", "own-policy", "shared-policy", "unknown-instance"} {
		t.Run(name, func(t *testing.T) {
			x, s, id := limits.Clone(), status, "bob"
			switch name {
			case "whole-policy":
				s.LimitsDigest = newWhole
			case "other-instance":
				s.LimitsDigest, _ = x.InstanceDigest("alice")
			case "generation":
				s.Generation = strings.Repeat("b", 64)
			case "not-running":
				s.Running = false
			case "not-released":
				s.Released = false
			case "space-unknown":
				s.SpaceOK = false
			case "own-policy":
				v := x.Instances[id]
				v.QuotaBytes++
				x.Instances[id] = v
			case "shared-policy":
				x.MinFreeBytes++
			case "unknown-instance":
				id = "missing"
			}
			if runtimeFenceMatches(x, id, generation, s) {
				t.Fatal("incorrect or unverified fence accepted")
			}
		})
	}
}
