package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func TestRateChangesPreserveStableBindingAndFileIntent(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("Hook uses the actual non-root workspace identity")
	}
	r := fixture(t)
	r.Phase = "calculate"
	calculated, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Secrets, r.Phase = calculated.Secrets, "render_env"
	before, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	oldLimits, err := deployment.ParseRuntimeLimits([]byte(before.Files["runtime-limits.json"]))
	if err != nil {
		t.Fatal(err)
	}
	oldDigest, _ := oldLimits.Digest()
	var users map[string]config.User
	if json.Unmarshal([]byte(r.Env["GOPEED_USERS"]), &users) != nil {
		t.Fatal("test user policy")
	}
	zero := int64(0)
	for key, user := range users {
		user.Overrides.FileServeBPS = &zero
		users[key] = user
	}
	raw, _ := json.Marshal(users)
	r.Env["GOPEED_USERS"], r.Env["GOPEED_GLOBAL_FILE_SERVE_BPS"] = string(raw), "196608"
	after, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"file-access.json", "docker-compose.yml"} {
		if before.Files[file] != after.Files[file] {
			t.Fatal("rate-only change altered identity, file permission or container definition", file)
		}
	}
	oldRegistry, e1 := deployment.ParseManagedInstances([]byte(before.Files["managed-instances.json"]))
	newRegistry, e2 := deployment.ParseManagedInstances([]byte(after.Files["managed-instances.json"]))
	if e1 != nil || e2 != nil || oldRegistry.ControllerService != newRegistry.ControllerService || !reflect.DeepEqual(oldRegistry.Instances, newRegistry.Instances) {
		t.Fatal("rate update changed stable registration")
	}
	for id := range oldRegistry.Instances {
		if oldRegistry.ConfigurationDigests[id] == newRegistry.ConfigurationDigests[id] {
			t.Fatal("shared rate update omitted effective policy change")
		}
	}
	// File-serve rates live in the gateway, not in host runtime limits.
	limits, err := deployment.ParseRuntimeLimits([]byte(after.Files["runtime-limits.json"]))
	if err != nil {
		t.Fatal(err)
	}
	if digest, _ := limits.Digest(); digest != oldDigest {
		t.Fatal("gateway-only rate change altered host runtime limits")
	}
	r.Phase = "calculate"
	calculatedAgain, err := handle(r)
	if err != nil || calculatedAgain.Secrets[bindingKey] != calculated.Secrets[bindingKey] {
		t.Fatal("rate update regenerated stable binding", err)
	}
}
