package deployment

import (
	"encoding/json"
	"testing"
)

func limitsFixture() *RuntimeLimits {
	return &RuntimeLimits{Schema: RuntimeLimitsSchema, MinFreeBytes: 1 << 20, Instances: map[string]InstanceLimits{"private-1": {Service: "engine", FileTarget: "/downloads", QuotaBytes: 8192}}}
}
func TestRuntimeLimitsStrictFreezeAndClone(t *testing.T) {
	d := limitsFixture()
	raw, _ := json.Marshal(d)
	parsed, err := ParseRuntimeLimits(raw)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := parsed.Digest()
	clone := parsed.Clone()
	v := d.Instances["private-1"]
	v.QuotaBytes = 16384
	d.Instances["private-1"] = v
	second, _ := clone.Digest()
	if first != second {
		t.Fatal("declaration aliases mutable input")
	}
	for _, bad := range []string{`{"schema":"anas.runtime-limits/v1","schema":"other"}`, `{"Schema":"anas.runtime-limits/v1"}`, `{"command":"tc"}`, `null`, string(raw) + ` {}`} {
		if _, err := ParseRuntimeLimits([]byte(bad)); err == nil {
			t.Fatal("ambiguous declaration accepted")
		}
	}
	for _, version := range []string{ManifestAPIVersion, ManagedInstancesManifestAPIVersion, PrivateFilesManifestAPIVersion, RuntimeLimitsManifestAPIVersion} {
		if !SupportedManifestVersion(version) {
			t.Fatal("previous version rejected")
		}
	}
	if SupportedManifestVersion("anas.deployment/v99") {
		t.Fatal("unknown execution semantics accepted")
	}
}
