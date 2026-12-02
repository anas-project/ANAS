package fileaccess

import (
	"reflect"
	"testing"
)

func runtimeFixture(t *testing.T) (RuntimeSet, ProcessObservation, MountObservation) {
	t.Helper()
	request, result := exampleRequest(t), exampleResult(t)
	result.Stage, result.Binding = StagePrepared, exampleBinding()
	set := RuntimeSet{Schema: RuntimeSchema, DeploymentID: request.Context.DeploymentID, Consumer: request.Context.Consumer,
		Service: request.Spec.Service, ControllerUID: 1000, Bindings: []RuntimeBinding{{Request: request, Result: result}}}
	return set, ProcessObservation{UIDs: [4]uint32{20001, 20001, 20001, 20001}, GIDs: [4]uint32{20000, 20000, 20000, 20000},
			Groups: []uint32{20002}, Mapping: result.Mapping, NoNewPrivileges: true},
		MountObservation{Target: "/downloads", Device: 37, Inode: 55}
}

// TEST_CASES: FILEACCESS-T-016
func TestRuntimeProjectionAndActualObservationAreDifferentBarriers(t *testing.T) {
	set, process, mount := runtimeFixture(t)
	binding := set.Bindings[0]
	projection, err := binding.Projection("/srv/anas/userdata/example")
	if err != nil || projection.User != "20001:20000" || !reflect.DeepEqual(projection.GroupAdd, []string{"20002"}) || projection.Source != exampleBinding().Source || projection.Target != "/downloads" || projection.ReadOnly {
		t.Fatalf("wrong identity/mount projection: %+v %v", projection, err)
	}
	if err := binding.VerifyObserved(process, mount); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*ProcessObservation, *MountObservation){
		"wrong effective uid":  func(p *ProcessObservation, _ *MountObservation) { p.UIDs[1]++ },
		"wrong filesystem uid": func(p *ProcessObservation, _ *MountObservation) { p.UIDs[3]++ },
		"wrong saved gid":      func(p *ProcessObservation, _ *MountObservation) { p.GIDs[2]++ },
		"extra group":          func(p *ProcessObservation, _ *MountObservation) { p.Groups = []uint32{20002, 999} },
		"missing group":        func(p *ProcessObservation, _ *MountObservation) { p.Groups = nil },
		"remap":                func(p *ProcessObservation, _ *MountObservation) { p.Mapping.UIDMap = "0 100000 65536" },
		"caps":                 func(p *ProcessObservation, _ *MountObservation) { p.Capabilities[2] = 1 },
		"privilege escalation": func(p *ProcessObservation, _ *MountObservation) { p.NoNewPrivileges = false },
		"replacement inode":    func(_ *ProcessObservation, m *MountObservation) { m.Inode++ },
		"replacement device":   func(_ *ProcessObservation, m *MountObservation) { m.Device++ },
		"unexpected read-only": func(_ *ProcessObservation, m *MountObservation) { m.ReadOnly = true },
		"wrong target":         func(_ *ProcessObservation, m *MountObservation) { m.Target = "/state" },
	} {
		t.Run(name, func(t *testing.T) {
			p, m := process, mount
			change(&p, &m)
			if binding.VerifyObserved(p, m) == nil {
				t.Fatal("rendered values substituted for actual runtime proof")
			}
		})
	}
	if _, err := binding.Projection("/other"); err == nil {
		t.Fatal("source outside approved Provider root accepted")
	}
}

// TEST_CASES: FILEACCESS-T-016
func TestRuntimeSetRejectsCrossServiceAndOverlappingBindings(t *testing.T) {
	set, _, _ := runtimeFixture(t)
	if _, err := ParseRuntimeSet(encode(t, set)); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*RuntimeSet){
		func(s *RuntimeSet) { s.Service = "other" }, func(s *RuntimeSet) { s.DeploymentID = "other" },
		func(s *RuntimeSet) { s.ControllerUID = 0 }, func(s *RuntimeSet) { s.Bindings = nil },
		func(s *RuntimeSet) { s.Bindings = append(s.Bindings, s.Bindings[0]) },
	} {
		copy := set
		copy.Bindings = append([]RuntimeBinding(nil), set.Bindings...)
		change(&copy)
		if _, err := ParseRuntimeSet(encode(t, copy)); err == nil {
			t.Fatal("ambiguous runtime receipt accepted")
		}
	}
}
