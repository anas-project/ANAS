//go:build linux

package runner

// TEST_CASES: GPD-T-036, GPD-T-037
import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
	gopeedconfig "github.com/anas-project/ANAS/modules/gopeed/config"
)

func publicTargetsFixture() bool { return os.Getenv("ANAS_GOPEED_PUBLIC_TARGETS") == "1" }

func publicReleaseFixture() bool { return os.Getenv("ANAS_GOPEED_PUBLIC_RELEASE_IMAGE") == "1" }

func TestGopeedInstalledPublicRelease(t *testing.T) {
	if !publicReleaseFixture() || !publicTargetsFixture() || !releaseStackFixture() || !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("explicit rebuilt-release public-target guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func TestGopeedInstalledPublicTargets(t *testing.T) {
	if !publicTargetsFixture() || !releaseStackFixture() || !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("explicit new public-target Core/browser guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func publicTargetUsers(t *testing.T, cfg map[string]any) {
	t.Helper()
	text, ok := cfg["users"].(string)
	var users map[string]gopeedconfig.User
	if !ok || json.Unmarshal([]byte(text), &users) != nil || len(users) != 2 {
		t.Fatal("exact initial registered users required")
	}
	for name, mode := range map[string]string{"alice": "read_write", "bob": "read_only"} {
		u, ok := users[name]
		if !ok || !u.Enabled || u.SharedDownloads != "" {
			t.Fatal("unexpected initial public authorization")
		}
		u.SharedDownloads = mode
		users[name] = u
	}
	raw, _ := json.Marshal(users)
	cfg["users"] = string(raw)
}

func publicRuntimeImageID(t *testing.T) string {
	t.Helper()
	var proof struct {
		Passed          bool   `json:"passed"`
		ImageID         string `json:"image_id"`
		BaseImageID     string `json:"base_image_id"`
		OriginalRelease bool   `json:"original_release_image"`
	}
	body, err := os.ReadFile("/fixture/public-runtime-image.json")
	if err != nil || json.Unmarshal(body, &proof) != nil || !proof.Passed || len(proof.ImageID) != 71 {
		t.Fatal("public runtime image provenance missing")
	}
	if publicReleaseFixture() {
		if !proof.OriginalRelease || proof.ImageID != proof.BaseImageID {
			t.Fatal("original release test received a derivative image")
		}
	} else if proof.OriginalRelease || proof.ImageID == proof.BaseImageID {
		t.Fatal("current runtime derivative provenance missing")
	}
	return proof.ImageID
}

// Diagnostics for the new public-target combination preserve the actual Core
// reply. Only bounded enum-like response fields are recorded; credentials,
// requests and raw errors are never stored or printed by this observer.
func publicInitialCoreProxy(t *testing.T, transport http.RoundTripper) http.Handler {
	t.Helper()
	if !publicTargetsFixture() || os.Geteuid() != 0 {
		t.Fatal("public diagnostic transport scope")
	}
	target, _ := url.Parse(httpFixtureAPI)
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport
	forward := proxy.Director
	proxy.Director = func(r *http.Request) { forward(r); r.Host = target.Host }
	var mu sync.Mutex
	records := []map[string]any{}
	proxy.ModifyResponse = func(r *http.Response) error {
		body, err := io.ReadAll(io.LimitReader(r.Body, 8193))
		if err != nil || len(body) > 8192 {
			return io.ErrUnexpectedEOF
		}
		r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
		var value struct {
			Code    string `json:"code"`
			State   string `json:"state"`
			Problem string `json:"limits_problem"`
		}
		_ = json.Unmarshal(body, &value)
		bounded := func(s string) string {
			if len(s) > 80 || strings.IndexFunc(s, func(c rune) bool { return c != '_' && (c < 'a' || c > 'z') }) >= 0 {
				return "unclassified"
			}
			return s
		}
		mu.Lock()
		defer mu.Unlock()
		if len(records) < 50 {
			records = append(records, map[string]any{"action": bounded(filepath.Base(r.Request.URL.Path)), "status": r.StatusCode, "code": bounded(value.Code), "state": bounded(value.State), "problem": bounded(value.Problem)})
			data, _ := json.MarshalIndent(records, "", "  ")
			if err := os.WriteFile("/fixture/logs/public-initial-core-responses.json", data, 0600); err != nil {
				return err
			}
		}
		return nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:18448" || !strings.HasPrefix(r.URL.Path, "/api/v1/service/workspaces/main/applications/gopeed/instances/") {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func diagnosePublicInitialFiles(t *testing.T, workspace string) (ids []string) {
	t.Helper()
	report := map[string]any{}
	defer func() {
		body, _ := json.MarshalIndent(report, "", "  ")
		_ = os.WriteFile("/fixture/logs/public-initial-files-private.json", body, 0600)
	}()
	cli, err := detectComposeForExecution(t.Context(), true)
	if err != nil {
		report["stage"] = "compose"
		return
	}
	a, _, manifest, err := loadDeploymentApp(stateDir(workspace), "dep-admission", cli)
	if err != nil || manifest == nil {
		report["stage"] = "deployment"
		return
	}
	mod := a.reg["gopeed"]
	if mod.UserInstance != nil {
		// Reobserve only the current registrations. A static runtime.json
		// and the old preallocated IDs do not describe first visits.
		reg, err := fixtureRegistry(workspace, mod.Name)
		if err != nil {
			report["stage"] = "registry"
			return
		}
		report["services_verified"] = a.verifyGuardedServices(t.Context(), manifest, mod.Name) == nil
		var rows []map[string]any
		for anchor, r := range reg.People {
			ids = append(ids, r.ID)
			row := map[string]any{"stage": r.Stage, "id": r.ID, "manual_stop": r.ManualStop, "disabled": r.Disabled}
			rows = append(rows, row)
			set, e := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, mod.Name, r.ID)[1], "runtime-binding.json"))
			row["binding_read"] = e == nil
			if e != nil {
				continue
			}
			req, e := a.instanceFileRequests(mod.Name, set.DeploymentID, anchor, r.ID)
			row["requests_match_count"] = e == nil && len(req) == len(set.Bindings)
			if e != nil || len(req) != len(set.Bindings) {
				continue
			}
			for i, q := range req {
				want := set.Bindings[i]
				scoped, err := a.scopedFileAccessRequest(q, set.DeploymentID)
				got, e := a.fileAccessResourceAtDeployment(q, a.artifactRoot, "inspect", false, set.DeploymentID)
				row[q.ID] = map[string]bool{"request": err == nil && scoped == want.Request, "observed": e == nil, "same_groups": reflect.DeepEqual(got.Identity.Groups, want.Result.Identity.Groups), "same_result": reflect.DeepEqual(got, want.Result)}
			}
		}
		report["stage"], report["instances"] = "registered", rows
		return
	}
	ids = []string{httpFixtureInstance, multiHTTPInstance}

	state, err := a.loadFileAccessRuntime(mod)
	if err != nil {
		report["stage"], report["private_error"], report["parsed_state"] = "runtime-projection", err.Error(), state
		return
	}
	rows := []map[string]any{}
	for _, instance := range mod.FileAccess.Instances {
		set := state.Instances[instance.ID]
		for index, intent := range instance.Resources {
			row := map[string]any{"instance": instance.ID, "resource": intent.ID}
			request, e := a.frozenFileAccessRequest(mod, instance, intent)
			if e != nil {
				row["stage"], row["private_error"] = "request", e.Error()
				rows = append(rows, row)
				continue
			}
			actual, e := a.fileAccessResourceAtDeployment(request, a.artifactRoot, "inspect", false, set.DeploymentID)
			row["stage"], row["expected"], row["actual"] = "provider", set.Bindings[index].Result, actual
			if e != nil {
				row["private_error"] = e.Error()
			}
			row["observation_succeeded"], row["exact_match"] = e == nil, e == nil && reflect.DeepEqual(actual, set.Bindings[index].Result)
			rows = append(rows, row)
		}
	}
	report["stage"], report["resources"] = "observations", rows
	return
}

// The VM observer runs as root, not as the registry owner. Like
// publishedOwners it only decodes a fixed fixture file for diagnostics.
func fixtureRegistry(workspace, module string) (userinstance.Registry, error) {
	if (workspace != dockerFileFixture+"/workspace" && workspace != dockerFileFixture+"/empty-restore") || (module != "gopeed" && module != "hermes") {
		return userinstance.Registry{}, errInstanceRegistry
	}
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", module, "registry.json"))
	if err != nil {
		return userinstance.Registry{}, err
	}
	return userinstance.DecodeRegistry(raw, module)
}
