package runner

import (
	"encoding/json"
	"github.com/anas-project/ANAS/internal/deployment"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserInstanceFrozenConfig(t *testing.T) {
	dir := t.TempDir()
	m := Module{RuntimeType: "compose", IdentityAppGroup: true, UserInstanceFile: "template.json"}
	u := deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "engine", Image: "sample:1", StateTarget: "/state",
		Socket: "/run/app/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle",
		Policies: []string{"idle"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60,
		Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}},
		Guard: &deployment.UserInstanceGuard{PreparationService: "prepare", FileTarget: "/downloads", MinFreeBytes: 1, PidsLimit: 32, TokenField: "apiToken"},
	}
	load := func(config string) (*deployment.UserInstanceTemplate, error) {
		u.Guard.ConfigJSON = config
		raw, _ := json.Marshal(u)
		if err := os.WriteFile(filepath.Join(dir, m.UserInstanceFile), raw, 0600); err != nil {
			t.Fatal(err)
		}
		return readInstanceTemplate(m, dir)
	}
	frozen, err := load(`{"limit":9007199254740993,"targets":["/downloads"]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "null", "[]", "{}", `{"apiToken":"existing"}`, `{"APITOKEN":null}`, `{"a":1,"a":2}`, `{"a":{"x":1,"x":2}}`, `{"limit":1}{}`} {
		if _, err := load(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	for _, token := range []string{strings.Repeat("a", 64), strings.Repeat("b", 64)} {
		files, err := frozen.PrivateConfig(token)
		if err != nil || len(files) != 1 || string(files["config.json"]) != `{"apiToken":"`+token+`","limit":9007199254740993,"targets":["/downloads"]}` || strings.Contains(frozen.Guard.ConfigJSON, token) {
			t.Fatal("invalid projection")
		}
	}
	if _, err := frozen.PrivateConfig("bad"); err == nil {
		t.Fatal("invalid token")
	}
}

func TestUserInstanceStopInventory(t *testing.T) {
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "engine", Guard: &deployment.UserInstanceGuard{PreparationService: "prepare"}}
	const suffix = "1234567890abcdef1234567890abcdef"
	line := "running engine_" + suffix
	ids, err := activeGuardedIDs([]byte("running gateway\nexited prepare\ncreated engine_"+strings.Repeat("a", 32)+"\n"+line+"\n"), u)
	if err != nil || len(ids) != 1 || ids[0] != "u-"+suffix {
		t.Fatal("active inventory", err)
	}
	for _, bad := range []string{"missing", "running engine_bogus", "paused engine_" + suffix, "restarting engine_" + suffix, line + "\n" + line} {
		if _, err := activeGuardedIDs([]byte(bad), u); err == nil {
			t.Fatal("uncertain stop inventory", bad)
		}
	}
}
