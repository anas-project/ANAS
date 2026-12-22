//go:build linux

package runner

// TEST_CASES: GPD-T-037

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"gopkg.in/yaml.v3"
)

func gopeedRemovalFixture() bool {
	b, e := os.ReadFile("/inputs/module-removal")
	return e == nil && string(b) == "gopeed\n" && publicReleaseFixture()
}

// File ownership survives uninstall. The old receipts must still match the
// deployment that owned those downloads and must fail against its successor.
func removedDownloadOwner(t *testing.T, workspace string) (uint32, uint32) {
	t.Helper()
	base := stateDir(workspace)
	active, err := loadActiveState(base)
	if err != nil || len(active.PreviousDeployments) == 0 {
		t.Fatal("missing removal history")
	}
	previous, err := loadDeploymentManifest(deploymentArtifactDir(base, active.PreviousDeployments[0]))
	if err != nil {
		t.Fatal(err)
	}
	current, err := loadDeploymentManifest(deploymentArtifactDir(base, active.ActiveDeployment))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := current.Modules["gopeed"]; ok {
		t.Fatal("active deployment still contains Gopeed")
	}
	var uid, gid uint32
	for i, owner := range publishedOwners(t, workspace) {
		anchor := []string{fileAccessTestAnchor, multiHTTPAnchor}[i]
		set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, "gopeed", owner.ID)[1], "runtime-binding.json"))
		if err != nil || len(set.Bindings) != 2 || set.Bindings[0].Request.Spec.Scope != "personal" || set.Bindings[0].Request.Spec.Target != "/downloads" ||
			userinstance.VerifyFileReceipt(previous, "gopeed", anchor, owner.ID, 1000, set) != nil ||
			userinstance.VerifyFileReceipt(current, "gopeed", anchor, owner.ID, 1000, set) == nil {
			t.Fatal("wrong file authority after removal", i)
		}
		if i == 0 {
			who := set.Bindings[0].Result.Identity
			uid, gid = who.UID, who.GID
		}
	}
	t.Log("REMOVED_RECEIPTS_VERIFIED previous=2 current=0")
	return uid, gid
}

// Only the workspace owner performs normal lifecycle and deployment changes.
func changeGopeedModule(t *testing.T, workspace, mode, previous string) string {
	t.Helper()
	bundle := filepath.Join(workspace, "publication-bundle/modules")
	path := workspaceConfigPath(workspace)
	svc := newCLIDeploymentPlanService(workspace, path, bundle, nil)
	if mode == "stop" {
		_, e := svc.ExecuteLifecycle(t.Context(), application.LifecycleRequest{Action: application.LifecycleStop, Modules: []string{"gopeed"}, Confirmed: true})
		if e != nil {
			t.Fatal("module stop", e)
		}
		return previous
	}
	var doc yaml.Node
	source := filepath.Join(filepath.Dir(bundle), "formal-desired.yml")
	b, e := os.ReadFile(source)
	if e != nil || yaml.Unmarshal(b, &doc) != nil || len(doc.Content) != 1 || mappingValue(mappingValue(doc.Content[0], "modules"), "gopeed") == nil {
		t.Fatal("missing installed module")
	}
	removeYAMLPath(doc.Content[0], []string{"modules", "gopeed"})
	b, e = yaml.Marshal(&doc)
	if e != nil || writeFileAtomic(source, b, 0600) != nil {
		t.Fatal("remove module from desired configuration")
	}
	registry, e := loadRegistryDir(bundle)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = importConfigIntoWorkspace(workspace, source, registry); e != nil {
		t.Fatal("module removal import", e)
	}
	if e = runLock([]string{"-w", workspace, "--root", bundle}, false); e != nil {
		t.Fatal("removal lock", e)
	}
	plan, e := svc.Plan(t.Context(), application.PlanRequest{})
	if e != nil || plan.Digest == "" {
		t.Fatal("removal plan", e)
	}
	result, e := svc.Apply(t.Context(), application.ApplyRequest{Confirmed: true, NoSnapshot: true, AllowRisky: true})
	if e != nil || result.DeploymentID == previous {
		t.Fatal("module removal apply", e)
	}
	manifest, e := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), result.DeploymentID))
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := manifest.Modules["gopeed"]; ok {
		t.Fatal("removed module present")
	}
	for _, n := range []string{"sample_files", "llng", "postgres", "traefik"} {
		if _, ok := manifest.Modules[n]; !ok {
			t.Fatal("unrelated module removed", n)
		}
	}
	return result.DeploymentID
}

func retainedGopeedObject(t *testing.T, path string) func() {
	t.Helper()
	type fingerprint struct {
		dev, ino     uint64
		uid, gid     uint32
		mode         os.FileMode
		hash         [32]byte
		acl, inherit string
	}
	observe := func() fingerprint {
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() && !info.Mode().IsRegular() {
			t.Fatal("missing retained object", e)
		}
		st := info.Sys().(*syscall.Stat_t)
		v := fingerprint{dev: uint64(st.Dev), ino: st.Ino, uid: st.Uid, gid: st.Gid, mode: info.Mode()}
		if info.Mode().IsRegular() {
			b, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			v.hash = sha256.Sum256(b)
		}
		acl := func(kind string) string {
			b := make([]byte, 65536)
			n, e := syscall.Getxattr(path, "system.posix_acl_"+kind, b)
			if errors.Is(e, syscall.ENODATA) {
				return ""
			}
			if e != nil {
				t.Fatal(e)
			}
			return string(b[:n])
		}
		v.acl = acl("access")
		if info.IsDir() {
			v.inherit = acl("default")
		}
		return v
	}
	before := observe()
	return func() {
		if observe() != before {
			t.Fatal("retained object or permissions changed", filepath.Base(path))
		}
	}
}

func verifyGopeedRemoval(t *testing.T, workspace string, client *http.Client, api *engineRuntime.Client, step func(string) string) {
	t.Helper()
	owners := publishedOwners(t, workspace)
	var checks []func()
	for _, rel := range []string{"Home/alice/Downloads/origin-alice.bin", "Home/bob/Downloads/origin-bob.bin", "CollectiveDownloads/Downloads/browser-public-alice.bin"} {
		p := filepath.Join(workspace, gopeedFixtureData(), rel)
		b, e := os.ReadFile(p)
		if e != nil || !bytes.Equal(b, admissionContent()) {
			t.Fatal("pre-stop download")
		}
		checks = append(checks, retainedGopeedObject(t, p), retainedGopeedObject(t, filepath.Dir(p)))
	}
	var generations [2]string
	for i, r := range owners {
		v, e := api.Control(t.Context(), r.ID, "inspect", "", 30)
		if e != nil || !v.Ready() {
			t.Fatal("missing live engine", i, e)
		}
		generations[i] = v.Generation
	}
	start := time.Now()
	for _, mode := range []string{"stop", "uninstall"} {
		step(mode)
		for i, r := range owners {
			if mode == "stop" {
				v, e := api.Control(t.Context(), r.ID, "inspect", "", 30)
				if e != nil || !v.Stopped() {
					t.Fatal("module stop left engine active", i, e)
				}
				generations[i] = v.Generation
			}
			if _, e := api.Control(t.Context(), r.ID, "start", generations[i], 30); e == nil {
				t.Fatal("old grant restarted engine", mode, i)
			}
			res, e := client.Do(publishedProvisionRequest(t, workspace, []string{fileAccessTestAnchor, multiHTTPAnchor}[i]))
			if e != nil {
				t.Fatal("provision probe", e)
			}
			res.Body.Close()
			switch res.StatusCode {
			case 403, 404, 409, 412, 503:
			default:
				t.Fatal("unexpected provision response", mode, res.StatusCode)
			}
			t.Logf("REMOVAL_WAKE_DENIED phase=%s owner=%d provision=%d", mode, i, res.StatusCode)
		}
		running := adDocker(t, "ps", "--filter", "label=com.docker.compose.project=admission_gopeed", "--format", "{{.ID}}")
		if strings.TrimSpace(string(running)) != "" {
			t.Fatal("Gopeed still running", mode)
		}
		if mode == "stop" {
			if time.Since(start) > 300*time.Second {
				t.Fatal("module stop deadline")
			}
			for _, r := range owners {
				root := instanceRoots(workspace, "gopeed", r.ID)[0]
				n := 0
				err := filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if d.Type().IsRegular() {
						checks = append(checks, retainedGopeedObject(t, path))
						n++
					}
					return nil
				})
				if err != nil || n == 0 {
					t.Fatal("no persistent engine state", err)
				}
			}
		}
		for _, check := range checks {
			check()
		}
		current := publishedOwners(t, workspace)
		for i, r := range owners {
			if current[i].ID != r.ID || current[i].TokenDigest != r.TokenDigest {
				t.Fatal("changed registration")
			}
		}
		t.Logf("MODULE_RETAINED phase=%s elapsed_ms=%d objects=%d", mode, time.Since(start).Milliseconds(), len(checks))
	}
	if writeFileAtomic("/fixture/removed-ready", []byte("ready"), 0600) != nil {
		t.Fatal("removal checkpoint")
	}
	adRecoveryWait(t, "removed browser proof", 70*time.Second, func() bool {
		b, e := os.ReadFile("/fixture/removed-result.json")
		if os.IsNotExist(e) {
			return false
		}
		var result struct {
			Schema string
			Passed bool
			Checks map[string]bool
		}
		if e != nil || json.Unmarshal(b, &result) != nil || result.Schema != publishedBrowserSchema || !result.Passed || !result.Checks["removed_sessions_denied"] || !result.Checks["module_stream_interrupted"] {
			t.Fatal("removal browser proof")
		}
		return true
	})
	t.Log("MODULE_REMOVAL_VERIFIED sessions=2 stream=interrupted files=3")
}
