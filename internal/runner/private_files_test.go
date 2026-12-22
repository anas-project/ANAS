package runner

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/privatefiles"
)

const privateOwner = "00000000-0000-4000-8000-000000000001"
const privateStorage = "0123456789abcdef0123456789abcdef"
const privateCompose = "services:\n  gateway:\n    image: fixture/gateway:1\n  engine:\n    image: fixture/engine:1\n    restart: 'no'\n    volumes:\n      - type: bind\n        source: ${USER_DATA_PATH}/private/" + privateStorage + "/downloads\n        target: /downloads\n        read_only: false\n        bind: {create_host_path: false}\n"

func privateFixture(t *testing.T) (Module, string, map[string]string, *privatefiles.Declaration) {
	t.Helper()
	dir := t.TempDir()
	env := map[string]string{"USER_DATA_PATH": filepath.Join(t.TempDir(), "userdata")}
	d := &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{{OwnerAnchor: privateOwner, StorageID: privateStorage, Directory: "downloads", Access: "write", Service: "engine", Target: "/downloads"}}}
	raw, _ := json.Marshal(d)
	for name, body := range map[string]string{"private-files.json": string(raw), "docker-compose.yml": privateCompose, ".env": "USER_DATA_PATH=" + env["USER_DATA_PATH"] + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return Module{Name: "demo", RuntimeType: "compose", ComposeFile: "docker-compose.yml", PrivateFilesFile: "private-files.json"}, dir, env, d
}

func TestPrivateFilesFreezeUsesV3AndDoesNotAllocateDuringRender(t *testing.T) {
	mod, source, env, d := privateFixture(t)
	workspace := t.TempDir()
	base := stateDir(workspace)
	id := "dep-private"
	staging := filepath.Join(base, "staging", id, "modules", "demo")
	if err := copyDir(source, staging); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(workspace, "anas.yml")
	os.WriteFile(cfgPath, []byte("api_version: anas.config/v1\nglobal: {}\nmodules: {}\n"), 0600)
	a := &app{workspace: workspace, base: base, cfg: &config.File{}, reg: map[string]Module{"demo": mod}, order: []string{"demo"}, env: env}
	manifest, err := buildDeploymentManifest(a, id, cfgPath, false)
	if err != nil || manifest.APIVersion != deployment.PrivateFilesManifestAPIVersion || manifest.Modules["demo"].PrivateFiles.Grants[0] != d.Grants[0] {
		t.Fatal("private bindings not frozen behind version gate", err)
	}
	d.Grants[0].StorageID = strings.Repeat("f", 32)
	if manifest.Modules["demo"].PrivateFiles.Grants[0].StorageID != privateStorage {
		t.Fatal("mutable declaration aliases frozen bindings")
	}
	if _, err := os.Stat(filepath.Join(env["USER_DATA_PATH"], "private")); !os.IsNotExist(err) {
		t.Fatal("render created private ownership")
	}
	for _, version := range []string{deployment.ManifestAPIVersion, deployment.ManagedInstancesManifestAPIVersion, deployment.PrivateFilesManifestAPIVersion} {
		if !supportedDeploymentVersion(version) {
			t.Fatal("reader rejected supported deployment", version)
		}
	}
}

func TestPrivateFilesRejectComposeMountSubstitution(t *testing.T) {
	for name, change := range map[string]func(string) string{
		"other owner": func(s string) string { return strings.Replace(s, privateStorage, strings.Repeat("f", 32), 1) },
		"private root": func(s string) string {
			return strings.Replace(s, "/private/"+privateStorage+"/downloads", "/private", 1)
		},
		"autocreate": func(s string) string {
			return strings.Replace(s, "create_host_path: false", "create_host_path: true", 1)
		},
		"access": func(s string) string { return strings.Replace(s, "read_only: false", "read_only: true", 1) },
		"target": func(s string) string { return strings.Replace(s, "target: /downloads", "target: /downloads/other", 1) },
		"shadow mount": func(s string) string {
			return s + "      - type: bind\n        source: /host\n        target: /downloads/hidden\n"
		},
		"whole host": func(s string) string { return s + "      - type: bind\n        source: /\n        target: /host\n" },
	} {
		t.Run(name, func(t *testing.T) {
			mod, dir, env, _ := privateFixture(t)
			os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(change(privateCompose)), 0600)
			if _, err := readPrivateFiles(mod, dir, env); err == nil {
				t.Fatal("unsafe frozen bind accepted")
			}
		})
	}
}

func TestPrivateFilesActivationPreparesAndRegularStartCannotRecreateOwnership(t *testing.T) {
	mod, dir, env, d := privateFixture(t)
	mod.PrivateFiles = d
	mod.SourceDir = dir
	a := &app{reg: map[string]Module{"demo": mod}, order: []string{"demo"}, commandContext: t.Context()}
	if err := a.registerPrivateFiles(nil); err != nil {
		t.Fatal(err)
	}
	if err := verifyPrivateFiles(mod, dir, env, "engine"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(env["USER_DATA_PATH"], "private", ".anas", "registry.json")); err != nil {
		t.Fatal(err)
	}
	if err := a.startModuleContainers(moduleRun{mod: mod, dir: dir, env: env}); !errors.Is(err, privatefiles.ErrUnavailable) {
		t.Fatal("regular start did not reject missing grant before Docker", err)
	}
	current := &deploymentManifest{Modules: map[string]deploymentModule{"demo": {PrivateFiles: d}}}
	if err := a.registerPrivateFiles(current); err == nil {
		t.Fatal("restore guessed missing ownership")
	}
}

func TestRuntimeRestoreUsesCurrentDeploymentForRetainedArtifact(t *testing.T) {
	dir := t.TempDir()
	workspace := t.TempDir()
	runtimeDir := filepath.Join(workspace, "runtime")
	mod := Module{Name: "demo", SourceDir: dir, Hook: HookConfig{Phases: []string{"runtime_restore"}, Command: []string{"sh", "-c", `input=$(cat); case "$input" in *'"ANAS_DEPLOYMENT_ID":"dep-target"'*) printf '%s' '{"runtime_files":{"projected.txt":"dep-target"}}';; *) exit 1;; esac`}}}
	a := &app{base: stateDir(workspace), artifactRoot: filepath.Join(stateDir(workspace), "deployments", "dep-target", "modules"), useFrozenHooks: true, reg: map[string]Module{"demo": mod}, secrets: &secretStore{values: map[string]string{}}}
	env := map[string]string{"ANAS_DEPLOYMENT_ID": "dep-origin", "ANAS_MODULE_RUNTIME_STATE_PATH": runtimeDir}
	mod.PrivateFiles = &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{}}
	a.reg["demo"] = mod
	a.order = []string{"demo"}
	a.env = env
	if err := a.refreshPrivateFileProjections(nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(runtimeDir, "projected.txt")); err != nil || string(b) != "dep-target" {
		t.Fatal("runtime restore retained stale deployment ID")
	}
	if env["ANAS_DEPLOYMENT_ID"] != "dep-origin" {
		t.Fatal("frozen artifact environment was mutated")
	}
	os.Remove(filepath.Join(runtimeDir, "projected.txt"))
	if err := a.refreshPrivateFileProjections([]string{"demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(runtimeDir, "projected.txt")); !os.IsNotExist(err) {
		t.Fatal("starting service was redundantly restored")
	}
	mod.PrivateFiles = nil
	mod.UserInstance = dashboardTestTemplate()
	a.reg["demo"] = mod
	if err := a.refreshPrivateFileProjections(nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(runtimeDir, "projected.txt")); err != nil || string(b) != "dep-target" {
		t.Fatal("retained dashboard needs current deployment ID")
	}
}
