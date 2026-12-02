package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
)

func fileAccessDeclaredApp(t *testing.T) (*app, Module, fileaccess.InstanceRequest) {
	t.Helper()
	a, _ := fileAccessTestApp(t)
	mod := a.reg["sample_editor"]
	mod.SourceDir = filepath.Join(a.artifactRoot, mod.Name)
	mod.ComposeFile = "compose.yml"
	if err := os.MkdirAll(mod.SourceDir, 0700); err != nil {
		t.Fatal(err)
	}
	mod.FileAccessFile = "file-access.json"
	mod.ManagedInstances = &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "controller", Instances: map[string]string{"u-fixture": "editor"}}
	spec, err := validateFileAccessResourceRequest(fileAccessTestResource())
	if err != nil {
		t.Fatal(err)
	}
	instance := fileaccess.InstanceRequest{ID: "u-fixture", Service: "editor", IPCTargets: []string{"/run/editor"}, Resources: []fileaccess.ResourceIntent{{ID: "documents", Spec: spec}}}
	declaration := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{instance}}
	body, err := declaration.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(filepath.Join(mod.SourceDir, mod.FileAccessFile), body, 0600) != nil {
		t.Fatal("write declaration fixture")
	}
	compose := `services:
  controller:
    image: fixture
  editor:
    image: fixture
    entrypoint: [/file-access-guard, /fixture]
    command: []
    user: '65534:65534'
    healthcheck: {disable: true}
    read_only: true
    restart: 'no'
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    volumes:
      - type: bind
        source: ${DATA_PATH}/sample_editor/instances/u-fixture
        target: /state
        read_only: false
        bind: {create_host_path: false}
      - type: bind
        source: ${DATA_PATH}/sample_editor/configs/u-fixture
        target: /run/anas/file-access
        read_only: true
        bind: {create_host_path: false}
      - type: bind
        source: ${ANAS_MODULE_SHARED_RUNTIME_STATE_PATH}/communications/u-fixture
        target: /run/editor
        read_only: false
        bind: {create_host_path: false}
  prepare:
    image: fixture
    entrypoint: [/file-access-prepare]
    command: []
    user: '0:0'
    read_only: true
    restart: 'no'
    network_mode: none
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER]
    security_opt: ['no-new-privileges:true']
`
	if os.WriteFile(filepath.Join(mod.SourceDir, mod.ComposeFile), []byte(compose), 0600) != nil {
		t.Fatal("write compose fixture")
	}
	a.reg[mod.Name] = mod
	return a, mod, instance
}

// TEST_CASES: FILEACCESS-T-018
func TestFileAccessDeclarationFreezesOnlyIntentAndValidatesConsumerGuard(t *testing.T) {
	a, mod, instance := fileAccessDeclaredApp(t)
	d, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil || len(d.Instances) != 1 {
		t.Fatalf("declaration: %+v %v", d, err)
	}
	mod.FileAccess = d
	requests, err := a.fileAccessDeclaredRequests(mod, fileAccessTestDeployment)
	if err != nil || len(requests) != 1 || requests[0].SecretKey != "" {
		t.Fatal("declaration invented credentials or lost intent", err)
	}
	if requests[0].Spec["actor"] != instance.Resources[0].Spec.Actor || requests[0].Spec["source"] != nil || requests[0].Spec["uid"] != nil {
		t.Fatal("consumer acquired Provider authority")
	}
	path := filepath.Join(mod.SourceDir, mod.ComposeFile)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{"entrypoint: [/file-access-guard, /fixture]", "entrypoint: [/fixture]"}, {"cap_drop: [ALL]", "cap_drop: []"}, {"network_mode: none", "network_mode: host"}, {"user: '0:0'", "user: '1:1'"}, {"restart: 'no'", "restart: always"}} {
		modified := strings.Replace(string(original), change[0], change[1], 1)
		if modified == string(original) {
			t.Fatal("inactive counterexample")
		}
		if os.WriteFile(path, []byte(modified), 0600) != nil {
			t.Fatal("fixture")
		}
		if _, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances); err == nil {
			t.Fatalf("unsafe rendering accepted: %s", change[0])
		}
	}
}

// TEST_CASES: FILEACCESS-T-018
func TestFileAccessApplicationMountsArePlatformDerivedAndNarrow(t *testing.T) {
	a, mod, instance := fileAccessDeclaredApp(t)
	env := map[string]string{"DATA_PATH": filepath.Join(a.workspace, "data"), "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(a.base, "runtime-state", "shared", mod.Name)}
	roots := [3]string{filepath.Join(env["DATA_PATH"], mod.Name, "instances", instance.ID), filepath.Join(env["DATA_PATH"], mod.Name, "configs", instance.ID), filepath.Join(env["ANAS_MODULE_SHARED_RUNTIME_STATE_PATH"], "communications", instance.ID)}
	if err := validateFileApplicationMounts(mod, instance, env, roots); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(mod.SourceDir, mod.ComposeFile)
	original, _ := os.ReadFile(path)
	for _, change := range [][2]string{{"source: ${DATA_PATH}/sample_editor/instances/u-fixture", "source: /etc"}, {"read_only: true\n        bind:", "read_only: false\n        bind:"}, {"create_host_path: false", "create_host_path: true"}} {
		modified := strings.Replace(string(original), change[0], change[1], 1)
		if modified == string(original) {
			t.Fatal("inactive mount counterexample")
		}
		if os.WriteFile(path, []byte(modified), 0600) != nil {
			t.Fatal("fixture")
		}
		if validateFileApplicationMounts(mod, instance, env, roots) == nil {
			t.Fatal("broad/incorrect application mount accepted")
		}
	}
}

// TEST_CASES: FILEACCESS-T-018
func TestFileAccessMissingRuntimeReceiptCannotStartAnInstance(t *testing.T) {
	a, mod, _ := fileAccessDeclaredApp(t)
	d, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil {
		t.Fatal(err)
	}
	mod.FileAccess = d
	a.reg[mod.Name] = mod
	for _, action := range []string{"create", "start", "up", "restart"} {
		if _, err := a.fileAccessComposeArguments(mod.Name, []string{action, "editor"}); err == nil {
			t.Fatal("unprepared file consumer admitted")
		}
	}
	for _, action := range []string{"config", "stop", "down", "rm"} {
		if _, err := a.fileAccessComposeArguments(mod.Name, []string{action}); err != nil {
			t.Fatal("revocation or static inspection blocked", err)
		}
	}
	request := fileAccessTestResource()
	expected := fileAccessTestExpected(t, request)
	observed := fileAccessTestResult(expected, fileaccess.StagePrepared, a.env[fileAccessProviderRootEnv])
	if err := a.saveFileAccessObservation(request, expected, observed, a.env[fileAccessProviderRootEnv]); err != nil {
		t.Fatal(err)
	}
	if _, err := a.fileAccessComposeArguments(mod.Name, []string{"start", "editor"}); err == nil {
		t.Fatal("Provider observation bypassed runtime preparation")
	}
	if _, err := json.Marshal(mod.FileAccess); err != nil {
		t.Fatal(err)
	}
}

// TEST_CASES: FILEACCESS-T-018
func TestFileAccessFrozenManifestRejectsOldVersionAndMismatchedResources(t *testing.T) {
	a, mod, _ := fileAccessDeclaredApp(t)
	decl, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil {
		t.Fatal(err)
	}
	mod.FileAccess = decl
	requests, err := a.fileAccessDeclaredRequests(mod, fileAccessTestDeployment)
	if err != nil {
		t.Fatal(err)
	}
	r := requests[0]
	manifest := deployment.Manifest{APIVersion: deployment.FileAccessManifestAPIVersion, ID: fileAccessTestDeployment,
		Modules: map[string]deployment.Module{
			mod.Name:   {Name: mod.Name, FileAccess: decl, ManagedInstances: mod.ManagedInstances},
			r.Provider: {Name: r.Provider, Providers: []deployment.ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface}}},
		}, Bindings: map[string]map[string]string{mod.Name: {fileaccess.Contract: r.Provider, fileaccess.Contract + ".interface": fileaccess.Interface}},
		Resources: []deployment.Resource{{Consumer: r.Consumer, ID: r.ID, Contract: r.Contract, ContractVersion: r.ContractVersion, Provider: r.Provider, Interface: r.Interface, Spec: r.Spec}},
	}
	if err := deployment.ValidateFileAccessManifest(&manifest); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*deployment.Manifest){
		func(m *deployment.Manifest) { m.APIVersion = deployment.RuntimeLimitsManifestAPIVersion },
		func(m *deployment.Manifest) { m.Resources = nil },
		func(m *deployment.Manifest) { m.Resources[0].Spec["source"] = "/etc" },
		func(m *deployment.Manifest) { m.Resources[0].SecretKey = "unrelated" },
		func(m *deployment.Manifest) { m.Resources[0].Provider = "other" },
		func(m *deployment.Manifest) { m.Resources = append(m.Resources, m.Resources[0]) },
		func(m *deployment.Manifest) { m.Bindings[mod.Name][fileaccess.Contract] = "missing" },
	} {
		body, _ := json.Marshal(manifest)
		var copy deployment.Manifest
		if json.Unmarshal(body, &copy) != nil {
			t.Fatal("fixture")
		}
		change(&copy)
		if deployment.ValidateFileAccessManifest(&copy) == nil {
			t.Fatal("frozen file authority changed without rejection")
		}
	}
}
