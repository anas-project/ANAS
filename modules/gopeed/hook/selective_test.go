package main

// TEST_CASES: GPD-T-028
import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func TestHookSelectivePolicyDigests(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("actual non-root Module executor")
	}
	r := fixture(t)
	r.Phase = "calculate"
	calculated, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Secrets = calculated.Secrets
	r.Phase = "render_env"
	render := func() *deployment.ManagedInstances {
		out, err := handle(r)
		if err != nil {
			t.Fatal(err)
		}
		d, err := deployment.ParseManagedInstances([]byte(out.Files["managed-instances.json"]))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	before := render()
	var bindings map[string]binding
	json.Unmarshal([]byte(r.Secrets[bindingKey]), &bindings)
	var users map[string]config.User
	json.Unmarshal([]byte(r.Env["GOPEED_USERS"]), &users)
	var original map[string]config.User
	json.Unmarshal([]byte(r.Env["GOPEED_USERS"]), &original)
	keys := []string{}
	for k := range users {
		keys = append(keys, k)
	}
	person, other := users[keys[0]], users[keys[1]]
	memory := int64(384 << 20)
	person.Overrides.MemoryLimitBytes = &memory
	users[keys[0]] = person
	raw, _ := json.Marshal(users)
	r.Env["GOPEED_USERS"] = string(raw)
	after := render()
	if !reflect.DeepEqual(before.Instances, after.Instances) || before.ConfigurationDigests[bindings[person.Anchor].ID] == after.ConfigurationDigests[bindings[person.Anchor].ID] || before.ConfigurationDigests[bindings[other.Anchor].ID] != after.ConfigurationDigests[bindings[other.Anchor].ID] {
		t.Fatal("one person's override affected another or was ignored")
	}
	delete(users, keys[0])
	users["renamed_record"] = person
	raw, _ = json.Marshal(users)
	r.Env["GOPEED_USERS"] = string(raw)
	renamed := render()
	if !reflect.DeepEqual(after.ConfigurationDigests, renamed.ConfigurationDigests) {
		t.Fatal("record label became runtime identity")
	}
	r.Env["GOPEED_MIN_FREE_BYTES"] = "2147483649"
	shared := render()
	for id := range after.Instances {
		if shared.ConfigurationDigests[id] == after.ConfigurationDigests[id] {
			t.Fatal("shared resource change failed to affect all instances")
		}
	}
}
