// TEST_CASES: FILEACCESS-T-005, FILEACCESS-T-006
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

const (
	fileAccessTestDeployment = "20261107T000000Z-fileaccess"
	fileAccessTestAnchor     = "11111111-1111-4111-8111-111111111111"
	fileAccessTestOtherActor = "22222222-2222-4222-8222-222222222222"
	fileAccessTestSecret     = "file-access-fixture-secret-must-not-be-relayed"
)

func fileAccessTestResource() ResourceRequest {
	return ResourceRequest{
		Consumer: "sample_editor", ID: "documents", Provider: "sample_files",
		Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Interface: fileaccess.Interface,
		Spec: map[string]any{
			"actor": fileAccessTestAnchor, "scope": "personal", "purpose": "documents",
			"access": "read_write", "service": "editor", "target": "/documents", "deletion_policy": "retain",
		},
	}
}

func fileAccessTestApp(t *testing.T) (*app, string) {
	t.Helper()
	workspace := t.TempDir()
	base := filepath.Join(workspace, ".anas")
	modulesRoot := filepath.Join(base, "deployments", fileAccessTestDeployment, "modules")
	if err := os.MkdirAll(filepath.Join(modulesRoot, "sample_files"), 0700); err != nil {
		t.Fatal(err)
	}
	request := fileAccessTestResource()
	a := &app{
		workspace: workspace, base: base, artifactRoot: modulesRoot,
		order: []string{request.Consumer},
		reg: map[string]Module{
			request.Consumer: {
				Name: request.Consumer, RuntimeType: "compose",
				Resources: []ResourceRequirement{{ID: request.ID, Contract: request.Contract, Spec: cloneAnyMap(request.Spec)}},
			},
			request.Provider: {
				Name: request.Provider, RuntimeType: "compose", ComposeFile: "compose.yml",
				ContractProviders: []ContractProvider{{
					Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface,
					Operations: map[string]ProviderOperation{
						"inspect": {Runtime: "compose_exec", Service: "files_main", Command: []string{"/usr/local/bin/fixture-file-provider", "inspect"}},
					},
				}},
			},
		},
		contracts: map[string]Contract{
			fileaccess.Contract: {Name: fileaccess.Contract, Version: fileaccess.Version, Interfaces: []string{fileaccess.Interface}},
		},
		resolvedBindings: map[string]map[string]string{
			request.Consumer: {fileaccess.Contract: request.Provider, fileaccess.Contract + ".interface": fileaccess.Interface},
		},
		env: map[string]string{
			"CONTAINER_PREFIX":        "fileaccess_fixture_",
			fileAccessProviderRootEnv: filepath.Join(workspace, "userdata", "sample_files"),
			"FILEACCESS_TEST_HELPER":  "1",
			"FILEACCESS_TEST_MODE":    "observe",
			"FILEACCESS_TEST_STAGE":   fileaccess.StageIdentityResolved,
			"FILEACCESS_TEST_CAPTURE": filepath.Join(workspace, "compose-capture.json"),
		},
		envOwner: map[string]string{},
		secrets:  &secretStore{values: map[string]string{"UNRELATED": "preserve-me"}, metadata: map[string]secretMetadata{}},
		compose:  compose.CLI{Bin: []string{os.Args[0], "-test.run=^TestFileAccessProviderProcess$", "--"}},
	}
	return a, modulesRoot
}

func fileAccessTestOwner(t *testing.T, a *app) {
	t.Helper()
	previous := inspectComposeProjectOwnersBounded
	t.Cleanup(func() { inspectComposeProjectOwnersBounded = previous })
	inspectComposeProjectOwnersBounded = func(ctx context.Context, environment []string, project string) ([]string, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 30*time.Second {
			t.Fatal("Provider ownership check has no bounded observation deadline")
		}
		if project != "fileaccess_fixture_sample_files" {
			t.Fatalf("ownership check selected unexpected project %q", project)
		}
		return []string{filepath.Join(a.artifactRoot, "sample_files")}, nil
	}
}

func fileAccessTestExpected(t *testing.T, request ResourceRequest) fileaccess.Request {
	t.Helper()
	expected, err := fileAccessRequest(request, fileAccessTestDeployment)
	if err != nil {
		t.Fatal(err)
	}
	return expected
}

func fileAccessTestResult(expected fileaccess.Request, stage, root string) fileaccess.Result {
	digest, _ := expected.Spec.Digest()
	result := fileaccess.Result{
		APIVersion: fileaccess.APIVersion, Stage: stage, SpecDigest: digest, Context: expected.Context,
		Identity: fileaccess.Identity{
			Anchor: expected.Spec.Actor, Authority: "S-1-5-21-101-202-303",
			Principal: "S-1-5-21-101-202-303-1101", UID: 21101, GID: 20513, Groups: []uint32{21200},
		},
		Mapping: fileaccess.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"},
	}
	if stage == fileaccess.StagePrepared {
		result.Binding = &fileaccess.Binding{
			Source:   filepath.Join(root, "Home", "fixture-user", "Documents"),
			ReadOnly: expected.Spec.Access == "read_only",
			Device:   1, Inode: 42, ACLProfile: "posix_basic", ACLDigest: digest,
		}
	}
	return result
}

func fileAccessTestState(t *testing.T, a *app, request ResourceRequest) (resourceState, []byte) {
	t.Helper()
	path := filepath.Join(a.base, "state", "resources", request.Consumer+"."+request.ID+".yml")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state resourceState
	if err := yaml.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("observation state must be private: info=%v err=%v", info, err)
	}
	return state, body
}

func TestFileAccessSyntheticConsumerMaterializesWithoutSecrets(t *testing.T) {
	a, _ := fileAccessTestApp(t)
	beforeEnv := cloneMap(a.env)
	beforeSecrets := cloneMap(a.secrets.values)
	for attempt := 0; attempt < 2; attempt++ {
		if err := a.materializeResourceSecrets(); err != nil {
			t.Fatal(err)
		}
		if len(a.resourceRequests) != 1 {
			t.Fatalf("resource count = %d", len(a.resourceRequests))
		}
		request := a.resourceRequests[0]
		if !reflect.DeepEqual(request, fileAccessTestResource()) {
			t.Fatalf("generic Consumer request changed: %#v", request)
		}
		if !reflect.DeepEqual(a.secrets.values, beforeSecrets) || len(a.secrets.metadata) != 0 {
			t.Fatal("file identity materialization minted or changed a secret")
		}
	}
	if err := a.publishModuleResources("sample_editor"); err == nil || !strings.Contains(err.Error(), "does not authorize Consumer access") {
		t.Fatalf("unimplemented runtime projection was published: %v", err)
	}
	if !reflect.DeepEqual(a.env, beforeEnv) {
		t.Fatal("blocked runtime publication modified environment")
	}
}

func TestFileAccessResourceRejectsUntrustedSpecAndCredentials(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ResourceRequest)
	}{
		{"numeric UID", func(r *ResourceRequest) { r.Spec["uid"] = 21101 }},
		{"host source", func(r *ResourceRequest) { r.Spec["source"] = "/etc" }},
		{"command", func(r *ResourceRequest) { r.Spec["command"] = []string{"sh", "-c", "exit 0"} }},
		{"state purpose", func(r *ResourceRequest) { r.Spec["purpose"] = "state" }},
		{"configuration purpose", func(r *ResourceRequest) { r.Spec["purpose"] = "config" }},
		{"IPC purpose", func(r *ResourceRequest) { r.Spec["purpose"] = "ipc" }},
		{"missing actor", func(r *ResourceRequest) { delete(r.Spec, "actor") }},
		{"null actor", func(r *ResourceRequest) { r.Spec["actor"] = nil }},
		{"wrong field case", func(r *ResourceRequest) { r.Spec["Actor"] = r.Spec["actor"]; delete(r.Spec, "actor") }},
		{"nil anchor", func(r *ResourceRequest) { r.Spec["actor"] = "00000000-0000-0000-0000-000000000000" }},
		{"root target", func(r *ResourceRequest) { r.Spec["target"] = "/" }},
		{"destructive retention", func(r *ResourceRequest) { r.Spec["deletion_policy"] = "delete" }},
		{"unknown interface", func(r *ResourceRequest) { r.Interface = "smb" }},
		{"unknown version", func(r *ResourceRequest) { r.ContractVersion = "99.0.0" }},
		{"unsafe Consumer", func(r *ResourceRequest) { r.Consumer = "../other" }},
		{"secret key", func(r *ResourceRequest) { r.SecretKey = "UNRELATED" }},
		{"password", func(r *ResourceRequest) { r.Credential = fileAccessTestSecret }},
		{"lease key", func(r *ResourceRequest) { r.LeaseSecretKey = "UNRELATED" }},
		{"lease secret", func(r *ResourceRequest) { r.LeaseSecret = fileAccessTestSecret }},
		{"request owner", func(r *ResourceRequest) { r.HTTPRequestOwner = "0:0" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := fileAccessTestResource()
			tc.mutate(&request)
			if _, err := validateFileAccessResourceRequest(request); err == nil {
				t.Fatal("untrusted file resource was accepted")
			}
		})
	}
	for _, deploymentID := range []string{"", "../other", "/absolute", "bad\x00id"} {
		if _, err := fileAccessRequest(fileAccessTestResource(), deploymentID); err == nil {
			t.Fatalf("invalid deployment ID %q was accepted", deploymentID)
		}
	}
}

func TestFileAccessExecArgumentsAndProviderStartupSelection(t *testing.T) {
	op := ProviderOperation{Runtime: "compose_exec", Service: "files_main", Command: []string{"/usr/local/bin/fixture-file-provider", "inspect"}}
	args, err := fileAccessOperationComposeArgs(op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "--no-TTY", "--interactive=false", "--env", "ANAS_FILE_ACCESS_REQUEST", "files_main", "/usr/local/bin/fixture-file-provider", "inspect"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("exec boundary = %q, want %q", args, want)
	}
	for _, bad := range []ProviderOperation{
		{Runtime: "shell", Service: "files_main", Command: []string{"fixed"}},
		{Runtime: "compose_exec", Service: "--privileged", Command: []string{"fixed"}},
		{Runtime: "compose_exec", Service: "files_main"},
		{Runtime: "compose_exec", Service: "files_main", Command: []string{"-c", "anything"}},
		{Runtime: "compose_exec", Service: "files_main", Command: []string{"fixed", "bad\nargument"}},
		{Runtime: "compose_exec", Service: "files_main", Command: []string{"fixed\x00"}},
	} {
		if _, err := fileAccessOperationComposeArgs(bad); err == nil {
			t.Fatalf("unsafe Provider operation accepted: %#v", bad)
		}
	}

	a, modulesRoot := fileAccessTestApp(t)
	providerDir := filepath.Join(modulesRoot, "sample_files")
	body := "api_version: anas.provider/v1\nkind: ContractProvider\ncontract: file_access\ncontract_version: 1.0.0\ninterface: local_posix\noperations:\n" +
		"  inspect:\n    runtime: compose_exec\n    service: files_main\n    command: [/usr/local/bin/fixture-file-provider, inspect]\n" +
		"  ensure:\n    runtime: compose_run\n    service: files_prepare\n    command: [/usr/local/bin/fixture-file-provider, ensure]\n"
	path := filepath.Join(providerDir, "provider.yml")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	declared := []manifestContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface, Implementation: "provider.yml"}}
	providers, err := loadContractProviders(providerDir, "sample_files", declared)
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || !reflect.DeepEqual(providers[0].OperationSvcs, []string{"files_prepare"}) {
		t.Fatalf("main exec service was excluded from startup: %#v", providers)
	}
	mod := a.reg["sample_files"]
	mod.ContractProviders = providers
	a.env["FILEACCESS_TEST_MODE"] = "services"
	services, err := a.services(mod, providerDir, a.env)
	if err != nil || !reflect.DeepEqual(services, []string{"files_main"}) {
		t.Fatalf("normal startup selection = %v, err=%v", services, err)
	}

	body = strings.Replace(body, "contract: file_access", "contract: object_storage", 1)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	declared[0].Name = "object_storage"
	if _, err := loadContractProviders(providerDir, "sample_files", declared); err == nil {
		t.Fatal("compose_exec became available to an unrelated contract")
	}
}

func TestFileAccessObservationNeverPublishesRuntimeReady(t *testing.T) {
	for _, stage := range []string{fileaccess.StageIdentityResolved, fileaccess.StagePrepared} {
		t.Run(stage, func(t *testing.T) {
			a, modulesRoot := fileAccessTestApp(t)
			fileAccessTestOwner(t, a)
			a.env["FILEACCESS_TEST_STAGE"] = stage
			request := fileAccessTestResource()
			observed, err := a.inspectFileAccessResource(request, modulesRoot)
			if err != nil || observed.Stage != stage {
				t.Fatalf("Provider observation = %#v, err=%v", observed, err)
			}
			state, _ := fileAccessTestState(t, a, request)
			if state.Status != stage || state.Status == "ready" || state.DeletionPolicy != "retain" ||
				state.Actual.FileAccess == nil || state.Actual.FileAccess.Context.DeploymentID != fileAccessTestDeployment {
				t.Fatalf("observation became runtime authority: %#v", state)
			}

			a.resourceRequests = []ResourceRequest{request}
			if err := a.publishModuleResources(request.Consumer); err == nil {
				t.Fatal("identity/prepared observation was published as a runtime binding")
			}
			if err := a.ensureResourcesFor(request.Consumer, modulesRoot); err == nil || !strings.Contains(err.Error(), "does not authorize Consumer access") {
				t.Fatalf("activation did not remain closed: %v", err)
			}
			state, _ = fileAccessTestState(t, a, request)
			if state.Status != stage {
				t.Fatalf("activation promoted observation to %q", state.Status)
			}

			var capture fileAccessTestCapture
			captured, err := os.ReadFile(a.env["FILEACCESS_TEST_CAPTURE"])
			if err != nil || json.Unmarshal(captured, &capture) != nil {
				t.Fatalf("read fake Compose invocation: %v", err)
			}
			expected := fileAccessTestExpected(t, request)
			gotRequest, err := fileaccess.ParseRequest([]byte(capture.Request))
			if err != nil || gotRequest != expected {
				t.Fatalf("environment request lost frozen binding: %#v, %v", gotRequest, err)
			}
			for _, arg := range capture.Args {
				if strings.Contains(arg, fileAccessTestAnchor) || strings.Contains(arg, "\"spec\"") || strings.Contains(arg, fileAccessRequestEnv+"=") {
					t.Fatalf("request value escaped into argv: %q", arg)
				}
			}
		})
	}
}

func TestFileAccessObservationPreservesGlobalEnvironment(t *testing.T) {
	a, modulesRoot := fileAccessTestApp(t)
	fileAccessTestOwner(t, a)
	before := cloneMap(a.env)
	if _, err := a.inspectFileAccessResource(fileAccessTestResource(), modulesRoot); err != nil {
		t.Fatal(err)
	}
	// No rendered .env exists: moduleEnv uses its global fallback. A request is
	// private to this invocation and must not leak into later Module rendering.
	if !reflect.DeepEqual(a.env, before) {
		t.Fatal("Provider observation mutated global environment with its request")
	}
}

func TestFileAccessRejectsMismatchedProviderObservations(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*fileaccess.Result)
	}{
		{"deployment", func(r *fileaccess.Result) { r.Context.DeploymentID = "other-deployment" }},
		{"Consumer", func(r *fileaccess.Result) { r.Context.Consumer = "other_editor" }},
		{"resource", func(r *fileaccess.Result) { r.Context.ResourceID = "other_documents" }},
		{"Provider", func(r *fileaccess.Result) { r.Context.Provider = "other_files" }},
		{"binding version", func(r *fileaccess.Result) { r.Context.BindingVersion = "sha256:" + strings.Repeat("a", 64) }},
		{"spec digest", func(r *fileaccess.Result) { r.SpecDigest = "sha256:" + strings.Repeat("b", 64) }},
		{"actor", func(r *fileaccess.Result) { r.Identity.Anchor = fileAccessTestOtherActor }},
		{"ready assertion", func(r *fileaccess.Result) { r.Stage = "ready" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, modulesRoot := fileAccessTestApp(t)
			fileAccessTestOwner(t, a)
			request := fileAccessTestResource()
			result := fileAccessTestResult(fileAccessTestExpected(t, request), fileaccess.StageIdentityResolved, a.env[fileAccessProviderRootEnv])
			tc.mutate(&result)
			body, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			a.env["FILEACCESS_TEST_MODE"] = "raw"
			a.env["FILEACCESS_TEST_RAW"] = string(body)
			if _, err := a.inspectFileAccessResource(request, modulesRoot); err == nil {
				t.Fatal("mismatched Provider result was accepted")
			}
			path := filepath.Join(a.base, "state", "resources", request.Consumer+"."+request.ID+".yml")
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("rejected observation persisted state: %v", err)
			}
		})
	}
}

func TestFileAccessSaveObservationRefusesDifferentResource(t *testing.T) {
	a, _ := fileAccessTestApp(t)
	request := fileAccessTestResource()
	expected := fileAccessTestExpected(t, request)
	result := fileAccessTestResult(expected, fileaccess.StageIdentityResolved, a.env[fileAccessProviderRootEnv])
	if err := a.saveFileAccessObservation(request, expected, result, a.env[fileAccessProviderRootEnv]); err != nil {
		t.Fatal(err)
	}
	_, before := fileAccessTestState(t, a, request)
	for _, mutate := range []func(*ResourceRequest){
		func(r *ResourceRequest) { r.Consumer = "other_editor" },
		func(r *ResourceRequest) { r.ID = "other_documents" },
		func(r *ResourceRequest) { r.Provider = "other_files" },
		func(r *ResourceRequest) { r.Spec["actor"] = fileAccessTestOtherActor },
	} {
		other := fileAccessTestResource()
		mutate(&other)
		if err := a.saveFileAccessObservation(other, expected, result, a.env[fileAccessProviderRootEnv]); err == nil {
			t.Fatal("resource/context mismatch was persisted")
		}
	}
	_, after := fileAccessTestState(t, a, request)
	if !bytes.Equal(before, after) {
		t.Fatal("rejected binding changed the previously observed resource")
	}
}

func TestFileAccessPreparedSourceMustStayWithinApprovedRoot(t *testing.T) {
	for _, outside := range []string{"root", "sibling", "absolute"} {
		t.Run(outside, func(t *testing.T) {
			a, modulesRoot := fileAccessTestApp(t)
			fileAccessTestOwner(t, a)
			request := fileAccessTestResource()
			root := a.env[fileAccessProviderRootEnv]
			result := fileAccessTestResult(fileAccessTestExpected(t, request), fileaccess.StagePrepared, root)
			switch outside {
			case "root":
				result.Binding.Source = root
			case "sibling":
				result.Binding.Source = root + "_other/Documents"
			case "absolute":
				result.Binding.Source = "/outside-provider/Documents"
			}
			body, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			a.env["FILEACCESS_TEST_MODE"] = "raw"
			a.env["FILEACCESS_TEST_RAW"] = string(body)
			if _, err := a.inspectFileAccessResource(request, modulesRoot); err == nil {
				t.Fatal("prepared source outside the exact approved root was accepted")
			}
			path := filepath.Join(a.base, "state", "resources", request.Consumer+"."+request.ID+".yml")
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("outside source persisted state: %v", err)
			}
		})
	}
}

func TestFileAccessRejectsForeignWorkspaceBeforeExec(t *testing.T) {
	a, modulesRoot := fileAccessTestApp(t)
	previous := inspectComposeProjectOwnersBounded
	t.Cleanup(func() { inspectComposeProjectOwnersBounded = previous })
	inspectComposeProjectOwnersBounded = func(context.Context, []string, string) ([]string, error) {
		return []string{filepath.Join(t.TempDir(), ".anas", "deployments", "foreign", "modules", "sample_files")}, nil
	}
	if _, err := a.inspectFileAccessResource(fileAccessTestResource(), modulesRoot); err == nil || !strings.Contains(err.Error(), "owned by workspace") {
		t.Fatalf("foreign workspace ownership was accepted: %v", err)
	}
	if _, err := os.Stat(a.env["FILEACCESS_TEST_CAPTURE"]); !os.IsNotExist(err) {
		t.Fatalf("Provider executed before workspace ownership was established: %v", err)
	}
}

func TestFileAccessProviderOutputBoundAndFailureRedaction(t *testing.T) {
	for _, mode := range []string{"exact_limit", "overflow", "failure"} {
		t.Run(mode, func(t *testing.T) {
			a, modulesRoot := fileAccessTestApp(t)
			fileAccessTestOwner(t, a)
			a.env["FILEACCESS_TEST_MODE"] = mode
			capture, err := os.CreateTemp(t.TempDir(), "stderr")
			if err != nil {
				t.Fatal(err)
			}
			defer capture.Close()
			previousStderr := os.Stderr
			os.Stderr = capture
			defer func() { os.Stderr = previousStderr }()
			out, err := a.runFileAccessProvider(filepath.Join(modulesRoot, "sample_files"), "sample_files", "compose.yml", a.env,
				[]string{"exec", "--no-TTY", "--interactive=false", "--env", fileAccessRequestEnv, "files_main", "/usr/local/bin/fixture-file-provider", "inspect"})
			if mode == "exact_limit" {
				if err != nil || len(out) != fileAccessOutputLimit {
					t.Fatalf("exact output limit was rejected: len=%d err=%v", len(out), err)
				}
			} else {
				if err == nil || len(out) != 0 {
					t.Fatalf("invalid Provider output was returned: len=%d err=%v", len(out), err)
				}
				if strings.Contains(err.Error(), fileAccessTestSecret) {
					t.Fatal("Provider failure leaked a credential through the returned error")
				}
				if mode == "overflow" && !strings.Contains(err.Error(), "exceeds") {
					t.Fatalf("oversized output was not reported: %v", err)
				}
			}
			logged, readErr := os.ReadFile(capture.Name())
			if readErr != nil || len(logged) != 0 {
				t.Fatalf("Provider stderr was forwarded: bytes=%d err=%v", len(logged), readErr)
			}
		})
	}
}

type fileAccessTestCapture struct {
	Args    []string
	Request string
}

// This fake CLI is the current test binary, never Docker or Compose. Its only
// writes are a test-owned capture and controlled stdout/stderr fixtures.
func TestFileAccessProviderProcess(t *testing.T) {
	if os.Getenv("FILEACCESS_TEST_HELPER") != "1" {
		return
	}
	capture := fileAccessTestCapture{Args: os.Args[1:], Request: os.Getenv(fileAccessRequestEnv)}
	if path := os.Getenv("FILEACCESS_TEST_CAPTURE"); path != "" {
		body, err := json.Marshal(capture)
		if err != nil || os.WriteFile(path, body, 0600) != nil {
			os.Exit(91)
		}
	}
	switch os.Getenv("FILEACCESS_TEST_MODE") {
	case "services":
		fmt.Fprint(os.Stdout, "files_main\nfiles_prepare\n")
	case "failure":
		fmt.Fprint(os.Stdout, fileAccessTestSecret)
		fmt.Fprint(os.Stderr, "LDAP diagnostic: "+fileAccessTestSecret)
		os.Exit(17)
	case "overflow":
		os.Stdout.Write(bytes.Repeat([]byte("x"), fileAccessOutputLimit+1))
		fmt.Fprint(os.Stderr, fileAccessTestSecret)
	case "exact_limit":
		os.Stdout.Write(bytes.Repeat([]byte("x"), fileAccessOutputLimit))
	case "raw":
		fmt.Fprint(os.Stdout, os.Getenv("FILEACCESS_TEST_RAW"))
	case "observe":
		expected, err := fileaccess.ParseRequest([]byte(capture.Request))
		if err != nil {
			os.Exit(92)
		}
		result := fileAccessTestResult(expected, os.Getenv("FILEACCESS_TEST_STAGE"), os.Getenv(fileAccessProviderRootEnv))
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			os.Exit(93)
		}
	default:
		os.Exit(94)
	}
	// Returning normally would append the testing package's PASS banner to the
	// machine-readable Provider output.
	os.Exit(0)
}
