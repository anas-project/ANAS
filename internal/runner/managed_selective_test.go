package runner

// TEST_CASES: GPD-T-028
import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
)

func selectiveComparisonFixture(t *testing.T) (*deploymentManifest, *deploymentManifest, string, string) {
	t.Helper()
	root := t.TempDir()
	dirs := []string{filepath.Join(root, "old/demo"), filepath.Join(root, "new/demo")}
	manifest := `api_version: anas.module/v1
kind: Module
name: demo
version: 1.0.0
revision: 1
status: developing
abi: {supports: [anas.module-hook/v1]}
runtime: {type: compose, compose_file: compose.yml}
config: {consumes: [ANAS_MANAGED_INSTANCE_ORIGINS]}
`
	for _, dir := range dirs {
		if os.MkdirAll(dir, 0700) != nil {
			t.Fatal("directory")
		}
		for name, body := range map[string]string{"module.yml": manifest, ".env": "IMAGE=fixture:1\nDATA_PATH=/trusted/data\n", "compose.yml": "services:\n  gateway: {image: fixture}\n  a: {image: '${IMAGE}', mem_limit: 268435456}\n  b: {image: '${IMAGE}', mem_limit: 268435456}\nnetworks: {private: {driver: bridge}}\n", ".hook.bin": "exact trusted hook"} {
			if os.WriteFile(filepath.Join(dir, name), []byte(body), 0600) != nil {
				t.Fatal("fixture file")
			}
		}
	}
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 4096, Instances: map[string]deployment.InstanceLimits{"alice": {Service: "a", FileTarget: "/downloads"}, "bob": {Service: "b", FileTarget: "/downloads"}}}
	declaration := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{}}
	for _, v := range []struct{ id, service, anchor string }{{"alice", "a", fileAccessTestAnchor}, {"bob", "b", fileAccessTestOtherActor}} {
		declaration.Instances = append(declaration.Instances, fileaccess.InstanceRequest{ID: v.id, Service: v.service, IPCTargets: []string{"/run/guard"}, Resources: []fileaccess.ResourceIntent{{ID: "downloads_" + v.id, Spec: fileaccess.Spec{Actor: v.anchor, Scope: "personal", Purpose: "downloads", Access: "read_write", Service: v.service, Target: "/downloads", DeletionPolicy: "retain"}}}})
	}
	m := deploymentModule{Name: "demo", Version: "1.0.0", Revision: 1, RuntimeType: "compose", ComposeFile: "compose.yml", Consumes: []string{managedOriginsEnv}, Dependencies: []string{"files"}, FileAccess: declaration, RuntimeLimits: limits, ManagedInstances: &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "gateway", Instances: map[string]string{"alice": "a", "bob": "b"}, ConfigurationDigests: map[string]string{"alice": strings.Repeat("a", 64), "bob": strings.Repeat("b", 64)}}}
	next := m
	next.RuntimeLimits = limits.Clone()
	next.ManagedInstances = m.ManagedInstances.Clone()
	next.ManagedInstances.ConfigurationDigests["alice"] = strings.Repeat("c", 64)
	makeManifest := func(id string, m deploymentModule) *deploymentManifest {
		return &deploymentManifest{ID: id, Modules: map[string]deploymentModule{"demo": m, "files": {Name: "files", RenderDigest: "sha256:provider"}}, Bindings: map[string]map[string]string{"demo": {fileaccess.Contract: "files"}}}
	}
	return makeManifest("old", m), makeManifest("new", next), dirs[0], dirs[1]
}

func TestSelectiveComparisonRequiresIndependentUnchangedEvidence(t *testing.T) {
	for _, mode := range []string{"personal", "global", "provider", "binding", "registry", "file-intent", "asset", "network", "environment", "external-config"} {
		t.Run(mode, func(t *testing.T) {
			old, next, a, b := selectiveComparisonFixture(t)
			m := next.Modules["demo"]
			switch mode {
			case "global":
				m.RuntimeLimits.MinFreeBytes++
			case "provider":
				p := next.Modules["files"]
				p.RenderDigest = "changed"
				next.Modules["files"] = p
			case "binding":
				next.Bindings["demo"][fileaccess.Contract] = "another"
			case "registry":
				delete(m.ManagedInstances.Instances, "alice")
			case "file-intent":
				m.FileAccess = m.FileAccess.Clone()
				m.FileAccess.Instances[1].Resources[0].Spec.Access = "read_only"
			case "asset":
				os.WriteFile(filepath.Join(b, ".hook.bin"), []byte("changed code"), 0600)
			case "network":
				raw, _ := os.ReadFile(filepath.Join(b, "compose.yml"))
				os.WriteFile(filepath.Join(b, "compose.yml"), []byte(strings.ReplaceAll(string(raw), "driver: bridge", "driver: overlay")), 0600)
			case "environment":
				os.WriteFile(filepath.Join(b, ".env"), []byte("IMAGE=another:1\nDATA_PATH=/trusted/data\n"), 0600)
			case "external-config":
				for _, dir := range []string{a, b} {
					raw, _ := os.ReadFile(filepath.Join(dir, "compose.yml"))
					os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(strings.Replace(string(raw), "b: {image:", "b: {env_file: outside.env, image:", 1)), 0600)
				}
			}
			next.Modules["demo"] = m
			ids, err := managedRetainCandidates(old, next, "demo", a, b)
			if err != nil {
				t.Fatal(err)
			}
			want := []string(nil)
			if mode == "personal" {
				want = []string{"bob"}
			}
			if len(ids) != len(want) || (len(want) > 0 && !reflect.DeepEqual(ids, want)) {
				t.Fatalf("mode %s retained %v, want %v", mode, ids, want)
			}
		})
	}
}

func TestSelectiveRenderComparisonRejectsRuntimePaths(t *testing.T) {
	for _, value := range []string{"${ANAS_DEPLOYMENT_ID}", "${ANAS_MODULE_RUNTIME_STATE_PATH}/x", "${UNSUPPORTED:=x}", "${MISSING}"} {
		a := map[string]any{"source": value}
		old := map[string]string{"MISSING": "first"}
		next := map[string]string{"MISSING": "second"}
		if managedRenderedEqual(a, a, old, next) {
			t.Fatalf("ambiguous or changed source accepted: %s", value)
		}
	}
}

func TestSelectiveStartupDoesNotCreateOrRemoveRetainedServices(t *testing.T) {
	for _, all := range []bool{false, true} {
		t.Run(map[bool]string{false: "one-retained", true: "both-retained"}[all], func(t *testing.T) {
			mod, dir := managedDirectory(t)
			var err error
			mod.ManagedInstances, err = readManagedInstances(mod, dir)
			if err != nil {
				t.Fatal(err)
			}
			workspace := t.TempDir()
			log := filepath.Join(workspace, "calls")
			bin := filepath.Join(t.TempDir(), "compose")
			script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\n"
			if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			old := inspectComposeProjectOwners
			inspectComposeProjectOwners = func(string) ([]string, error) { return nil, nil }
			t.Cleanup(func() { inspectComposeProjectOwners = old })
			keep := map[string]bool{"opaque_b": true}
			if all {
				keep["opaque_a"] = true
			}
			a := &app{workspace: workspace, compose: compose.CLI{Bin: []string{bin}}, managedPreserve: map[string]map[string]bool{mod.Name: keep}}
			if err := a.startModuleContainers(moduleRun{mod: mod, dir: dir, env: map[string]string{}, services: []string{"gateway", "engine_a", "engine_b"}}); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			if strings.Contains(text, "engine_b") || strings.Contains(text, "--remove-orphans") || strings.Contains(text, " down") || !strings.Contains(text, "up -d --no-deps gateway") {
				t.Fatal("retained engine included in a destructive or implicit operation", text)
			}
			if strings.Contains(text, "create --no-build engine_a") == all {
				t.Fatal("changed engine creation scope", text)
			}
		})
	}
}
