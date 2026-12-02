package deployment

// TEST_CASES: GPD-T-028
import "testing"

func TestInstanceLimitProofScope(t *testing.T) {
	d := &RuntimeLimits{Schema: RuntimeLimitsSchema, MinFreeBytes: 4096, Instances: map[string]InstanceLimits{
		"alice": {Service: "engine_a", FileTarget: "/downloads"}, "bob": {Service: "engine_b", FileTarget: "/downloads"},
	}}
	bob, _ := d.InstanceDigest("bob")
	alice, _ := d.InstanceDigest("alice")
	whole, _ := d.Digest()
	x := d.Instances["alice"]
	x.QuotaBytes = 32768
	d.Instances["alice"] = x
	bob2, _ := d.InstanceDigest("bob")
	alice2, _ := d.InstanceDigest("alice")
	whole2, _ := d.Digest()
	if bob != bob2 || alice == alice2 || whole == whole2 {
		t.Fatal("per-instance proof lost scope")
	}
	x2 := d.Clone()
	x2.MinFreeBytes++
	if got, err := x2.InstanceDigest("bob"); err != nil || got == bob {
		t.Fatal("shared free-space change retained old proof")
	}
	// Adding another user no longer shifts anyone's network class.
	x3 := d.Clone()
	x3.Instances["a_first"] = InstanceLimits{Service: "first", FileTarget: "/downloads"}
	if got, err := x3.InstanceDigest("bob"); err != nil || got != bob {
		t.Fatal("another user's registration invalidated an unchanged proof")
	}
	if _, err := d.InstanceDigest("missing"); err == nil {
		t.Fatal("unknown instance accepted")
	}
}

func TestManagedConfigurationDigestsClosed(t *testing.T) {
	valid := `{"schema":"anas.managed-instances/v1","controller_service":"gateway","instances":{"alice":"a"},"configuration_digests":{"alice":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`
	d, err := ParseManagedInstances([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	copy := d.Clone()
	copy.ConfigurationDigests["alice"] = ""
	if d.ConfigurationDigests["alice"] == "" {
		t.Fatal("clone shares mutable digest map")
	}
	for _, values := range []map[string]string{{}, {"other": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, {"alice": "short"}, {"alice": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}} {
		x := d.Clone()
		x.ConfigurationDigests = values
		if x.Validate() == nil {
			t.Fatal("invalid policy commitment accepted")
		}
	}
}
