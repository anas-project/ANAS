package runner

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstancePolicyBoundToOwner(t *testing.T) {
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "engine", Image: "sample:1", StateTarget: "/state", Socket: "/run/editor/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "background", Policies: []string{"background", "always"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60}
	const owner = fileAccessTestAnchor
	r := userinstance.Record{ID: "u-" + strings.Repeat("b", 32), TokenDigest: strings.Repeat("e", 64), Stage: "ready"}
	reg := userinstance.Registry{Module: "app", People: map[string]userinstance.Record{owner: r}}
	request := func(action string) (userinstance.Preferences, error) {
		return updateInstancePreferences(reg, u, owner, action)
	}
	for _, act := range []string{"idle", "enable", "delete", "invalid"} {
		if _, err := request(act); err == nil || reg.People[owner] != r {
			t.Fatal(act)
		}
	}
	if p, err := request("always"); err != nil || p.Policy != "always" {
		t.Fatal(err)
	}
	if p, err := request("stop"); err != nil || !p.ManualStop {
		t.Fatal(err)
	}
	if _, err := request("activity"); err == nil || !reg.People[owner].ManualStop {
		t.Fatal("late activity cleared manual stop")
	}
	raw, _ := json.Marshal(reg)
	reg, _ = userinstance.DecodeRegistry(raw, "app")
	if p, err := request("read"); err != nil || !p.ManualStop || p.Policy != "always" {
		t.Fatal(err)
	}
	if p, err := request("visit"); err != nil || p.ManualStop {
		t.Fatal(err)
	}
	r.DefaultOnly = true
	reg.People[owner] = r
	if _, err := request("always"); err == nil || reg.People[owner] != r {
		t.Fatal("administrative policy bypassed")
	}
	if p, err := request("background"); err != nil || len(p.Allowed) != 1 || p.Policy != "background" || reg.People[owner] != r {
		t.Fatal("default policy rejected", err)
	}
	r.Disabled = true
	reg.People[owner] = r
	if _, err := request("visit"); err == nil || reg.People[owner] != r {
		t.Fatal("administrative ban bypassed")
	}
}
