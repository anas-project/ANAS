package runner

// TEST_CASES: GPD-T-026
import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

func fileVerificationFixture(t *testing.T) (*app, Module, string, fileaccess.Result) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("synthetic non-root lifecycle owner; root daemon verified in native publication test")
	}
	a, mod, instance := fileAccessDeclaredApp(t)
	fileAccessTestOwner(t, a)
	declaration, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil {
		t.Fatal(err)
	}
	mod.FileAccess = declaration
	a.reg[mod.Name] = mod
	request := fileAccessTestResource()
	a.resourceRequests = []ResourceRequest{request}
	a.env["FILEACCESS_TEST_STAGE"] = fileaccess.StagePrepared
	observed, err := a.inspectFileAccessResource(request, a.artifactRoot)
	if err != nil {
		t.Fatal("administrative preparation observation", err)
	}
	expected := fileAccessTestExpected(t, request)
	binding := fileaccess.RuntimeBinding{Request: expected, Result: observed}
	projection, err := binding.Projection(a.env[fileAccessProviderRootEnv])
	if err != nil {
		t.Fatal(err)
	}
	set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: fileAccessTestDeployment, Consumer: mod.Name, Service: instance.Service, ControllerUID: uint32(os.Geteuid()), Bindings: []fileaccess.RuntimeBinding{binding}}
	if err := set.Validate(); err != nil {
		t.Fatal(err)
	}
	compose, err := yaml.Marshal(map[string]any{"services": map[string]any{instance.Service: map[string]any{
		"user": projection.User, "group_add": projection.GroupAdd,
		"volumes": []any{map[string]any{"type": "bind", "source": projection.Source, "target": projection.Target, "read_only": projection.ReadOnly, "bind": map[string]any{"create_host_path": false}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	state := fileAccessRuntimeState{Schema: fileAccessRuntimeStateSchema, DeploymentID: fileAccessTestDeployment, Module: mod.Name, Instances: map[string]fileaccess.RuntimeSet{instance.ID: set}, Compose: string(compose)}
	directory := a.fileAccessRuntimeDirectory(mod.Name)
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(directory, "runtime.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.base, "state/resources", request.Consumer+"."+request.ID+".yml")
	return a, mod, path, observed
}

func TestFileRuntimeVerificationDoesNotRewriteLifecycleRecord(t *testing.T) {
	a, mod, path, _ := fileVerificationFixture(t)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := a.verifyFileAccessInstance(mod, "u-fixture"); err != nil {
			t.Fatal("runtime verification", err)
		}
		after, statErr := os.Stat(path)
		readback, readErr := os.ReadFile(path)
		if statErr != nil || readErr != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || !bytes.Equal(body, readback) {
			t.Fatal("read-only runtime verification replaced lifecycle-owned resource record")
		}
	}
}

func TestFileRuntimeVerificationStillRejectsChangedAuthorityWithoutWriting(t *testing.T) {
	for _, mode := range []string{"outside-root", "different-uid", "different-inode", "different-groups", "other-deployment"} {
		t.Run(mode, func(t *testing.T) {
			a, mod, path, observed := fileVerificationFixture(t)
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := os.ReadFile(path)
			switch mode {
			case "outside-root":
				observed.Binding.Source = "/outside/Home/fixture-user/Documents"
			case "different-uid":
				observed.Identity.UID++
			case "different-inode":
				observed.Binding.Inode++
			case "different-groups":
				observed.Identity.Groups = []uint32{21201}
			case "other-deployment":
				observed.Context.DeploymentID = "another-deployment"
			}
			raw, _ := json.Marshal(observed)
			a.env["FILEACCESS_TEST_MODE"], a.env["FILEACCESS_TEST_RAW"] = "raw", string(raw)
			if _, err := a.verifyFileAccessInstance(mod, "u-fixture"); err == nil {
				t.Fatal("changed file authority admitted", mode)
			}
			after, err := os.Stat(path)
			readback, e := os.ReadFile(path)
			if err != nil || e != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || !bytes.Equal(body, readback) {
				t.Fatal("rejected runtime check mutated owner record")
			}
		})
	}
}

func TestFileReadOnlyObservationDoesNotCreateStateOrAcceptOutsideRoot(t *testing.T) {
	for _, outside := range []bool{false, true} {
		a, root := fileAccessTestApp(t)
		fileAccessTestOwner(t, a)
		request := fileAccessTestResource()
		observed := fileAccessTestResult(fileAccessTestExpected(t, request), fileaccess.StagePrepared, a.env[fileAccessProviderRootEnv])
		if outside {
			observed.Binding.Source = "/outside/Home/fixture-user/Documents"
		}
		body, _ := json.Marshal(observed)
		a.env["FILEACCESS_TEST_MODE"], a.env["FILEACCESS_TEST_RAW"] = "raw", string(body)
		_, err := a.observeFileAccessResource(request, root)
		if (err != nil) != outside {
			t.Fatal("read-only source authorization changed", outside, err)
		}
		if _, err := os.Stat(filepath.Join(a.base, "state/resources", request.Consumer+"."+request.ID+".yml")); !os.IsNotExist(err) {
			t.Fatal("read-only observation created metadata", err)
		}
	}
}
