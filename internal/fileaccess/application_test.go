package fileaccess

import "testing"

func applicationFixture(t *testing.T) ApplicationPlan {
	t.Helper()
	set, _, _ := runtimeFixture(t)
	return ApplicationPlan{Schema: ApplicationSchema, Instance: "u-fixture", Runtime: set, ControllerGID: 1000,
		State: ObjectReference{Device: 10, Inode: 11}, Config: ObjectReference{Device: 10, Inode: 12}, IPC: ObjectReference{Device: 10, Inode: 13}, Files: map[string][]byte{"config.json": []byte(`{"token":"fixture-secret"}`)}}
}

// TEST_CASES: FILEACCESS-T-017
func TestApplicationPreparationPlanRejectsPathsAndIdentityAmbiguity(t *testing.T) {
	plan := applicationFixture(t)
	if _, err := ParseApplicationPlan(encode(t, plan)); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*ApplicationPlan){
		"relative instance":      func(p *ApplicationPlan) { p.Instance = "../other" },
		"root control":           func(p *ApplicationPlan) { p.Runtime.ControllerUID = 0 },
		"same engine control":    func(p *ApplicationPlan) { p.Runtime.ControllerUID = p.Runtime.Bindings[0].Result.Identity.UID },
		"root group":             func(p *ApplicationPlan) { p.ControllerGID = 0 },
		"unknown state object":   func(p *ApplicationPlan) { p.State.Inode = 0 },
		"overlapping objects":    func(p *ApplicationPlan) { p.IPC = p.State },
		"configuration path":     func(p *ApplicationPlan) { p.Files = map[string][]byte{"../other": []byte("unsafe")} },
		"override runtime proof": func(p *ApplicationPlan) { p.Files = map[string][]byte{"runtime-binding.json": []byte(`{}`)} },
		"missing file map":       func(p *ApplicationPlan) { p.Files = nil },
	} {
		t.Run(name, func(t *testing.T) {
			copy := plan
			change(&copy)
			if _, err := ParseApplicationPlan(encode(t, copy)); err == nil {
				t.Fatal("unbounded application preparation accepted")
			}
		})
	}
}
