package deployment

import (
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

func TestUserInstanceTemplate(t *testing.T) {
	const raw = `controller: gateway
service: backend
image: example/image:1
command: [run]
state_target: /data
socket: /run/instance/api.sock
health_path: /health
auth: token
default_policy: idle
policies: [idle, background]
memory_bytes: 268435456
cpu_millis: 500
max_users: 2
revoke_seconds: 30
`
	for _, extra := range []string{"privileged: true", "volumes: [/var/run/docker.sock:/run/docker.sock]", "volumes: [/tmp:/data]", "network_mode: host"} {
		var bad UserInstanceTemplate
		d := yaml.NewDecoder(strings.NewReader(raw + extra))
		d.KnownFields(true)
		if d.Decode(&bad) == nil {
			t.Fatal("unsafe field accepted", extra)
		}
	}
	var u UserInstanceTemplate
	if err := yaml.Unmarshal([]byte(raw), &u); err != nil || u.Validate() != nil {
		t.Fatal(err, u)
	}
	if got, err := u.ResolvePolicy(nil, ""); err != nil || got != "idle" {
		t.Fatal(got, err)
	}
	if _, err := u.ResolvePolicy([]string{"idle"}, "background"); err == nil {
		t.Fatal("user bypassed restriction")
	}
	if _, err := u.ResolvePolicy([]string{"always", "idle"}, "idle"); err == nil {
		t.Fatal("administrator widened scope")
	}
	if _, err := u.ResolvePolicy([]string{}, "idle"); err == nil {
		t.Fatal("empty allowlist ignored")
	}
	for name, change := range map[string]func(*UserInstanceTemplate){
		"negative running limit":           func(v *UserInstanceTemplate) { v.MaxRunningUsers = -1 },
		"running above registration limit": func(v *UserInstanceTemplate) { v.MaxRunningUsers = v.MaxUsers + 1 },
		"capacity":                         func(v *UserInstanceTemplate) { v.MaxUsers = 0 },
		"service":                          func(v *UserInstanceTemplate) { v.Service = v.Controller },
		"directory":                        func(v *UserInstanceTemplate) { v.StateTarget = "/a/../b" },
		"endpoint":                         func(v *UserInstanceTemplate) { v.Socket = "" },
		"ambiguous":                        func(v *UserInstanceTemplate) { v.Port = 8080 },
		"health":                           func(v *UserInstanceTemplate) { v.HealthPath = "" },
		"auth":                             func(v *UserInstanceTemplate) { v.Auth = "invalid" },
		"policy":                           func(v *UserInstanceTemplate) { v.Policies[0] = "always" },
		"cpu":                              func(v *UserInstanceTemplate) { v.CPUMillis = 0 },
		"memory":                           func(v *UserInstanceTemplate) { v.MemoryBytes = -1 },
		"command":                          func(v *UserInstanceTemplate) { v.Command[0] = "${USER}" },
	} {
		v := u.Clone()
		change(v)
		if v.Validate() == nil || u.Validate() != nil {
			t.Fatal(name)
		}
	}
	m := Manifest{APIVersion: UserInstanceManifestAPIVersion, Modules: map[string]Module{"app": {RuntimeType: "compose", UserInstance: &u}}}
	if err := ValidateFileAccessManifest(&m); err != nil {
		t.Fatal(err)
	}
	u.Files = []UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}}
	if u.Validate() != nil || ValidateFileAccessManifest(&m) == nil {
		t.Fatal("template must require a bound provider")
	}
	m.Bindings = map[string]map[string]string{"app": {fileaccess.Contract: "files", fileaccess.Contract + ".interface": fileaccess.Interface}}
	m.Modules["files"] = Module{Providers: []ContractProvider{{Name: fileaccess.Contract, Interface: fileaccess.Interface, Version: fileaccess.Version, Operations: map[string]ProviderOperation{}}}}
	if ValidateFileAccessManifest(&m) == nil {
		t.Fatal("missing identity preflight accepted")
	}
	for _, key := range []string{"inspect_identity", "ensure", "inspect"} {
		m.Modules["files"].Providers[0].Operations[key] = ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"provider", key}}
	}
	if err := ValidateFileAccessManifest(&m); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/data/user", "/run/app", "/proc", "/sys", "/dev", "/downloads/../home"} {
		v := u.Clone()
		v.Files[0].Target = target
		if v.Validate() == nil || u.Validate() != nil {
			t.Fatalf("unsafe template accepted or clone changed: %s", target)
		}
	}
	v := u.Clone()
	v.Files = append(v.Files, UserInstanceFile{Scope: "shared", Purpose: "downloads", Access: "read_only", Target: "/downloads/public"})
	if v.Validate() == nil {
		t.Fatal("overlapping file targets accepted")
	}
	m.APIVersion = SelectiveManagedManifestAPIVersion
	if ValidateFileAccessManifest(&m) == nil {
		t.Fatal("legacy manifest accepted template")
	}
}
