//go:build linux

package runner

// TEST_CASES: GPD-T-028
import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

const powerWorkspace = dockerFileFixture + "/workspace"
const powerTag = "ghcr.io/anas-project/anas-gopeed:0.1.0-r2"
const powerOld = "sha256:55e1670e7a545edac040bac3b9cde097c256d815777115591e59634427092a31"
const powerNew = "sha256:b0f4c4a4a17f82bffd7bb438949c94b5de20f705fdba29f07a37ee3292cb682f"

func powerFixture() bool {
	return selectiveApplyFixture() && os.Getenv("ANAS_GOPEED_POWER") == "1"
}

func powerDigest(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func stagePowerUpgrade(t *testing.T, bundle string) {
	t.Helper()
	if !powerFixture() || os.Geteuid() != 1000 || bundle != powerWorkspace+"/publication-bundle/modules" {
		t.Fatal("upgrade owner scope")
	}
	dir := filepath.Join(bundle, "gopeed")
	if powerDigest(t, filepath.Join(dir, "hook/bin/linux-amd64/anas-hook")) != "097ab4e68b91b88ba647869bc9bfa18b3bb01d4774db01b290c7caf8e0834bd8" || powerDigest(t, "/inputs/upgrade/hook") != "d08e295e5edb3312959fb3ca20954b91f7aba2c88d95aa8b64a555afe36b771f" {
		t.Fatal("unexpected upgrade package")
	}
	if err := copyDir("/inputs/upgrade/gopeed", dir); err != nil {
		t.Fatal(err)
	}
	if err := copyFileMode("/inputs/upgrade/hook", filepath.Join(dir, "hook/bin/linux-amd64/anas-hook"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := runLock([]string{"-w", powerWorkspace, "--root", bundle}, false); err != nil {
		t.Fatal("explicit upgrade lock", err)
	}
	t.Setenv("PATH", "/inputs/upgrade/bin:"+os.Getenv("PATH"))
}

type powerOwner struct {
	ID, TokenDigest, FileDigest string
	Inode                       uint64
	UID, GID, Mode              uint32
}

func powerOwners(t *testing.T) (out [2]powerOwner) {
	for i, r := range publishedOwners(t, powerWorkspace) {
		publishedEngineToken(t, powerWorkspace, r)
		path := filepath.Join(powerWorkspace, gopeedFixtureData(), "Home", []string{"alice", "bob"}[i], "Downloads", []string{"admission.bin", "bob-ui.bin"}[i])
		f, e := os.Lstat(path)
		if e != nil || !f.Mode().IsRegular() || f.Mode().Perm() != 0600 {
			t.Fatal("upgrade file", e)
		}
		st := f.Sys().(*syscall.Stat_t)
		out[i] = powerOwner{r.ID, r.TokenDigest, powerDigest(t, path), st.Ino, st.Uid, st.Gid, st.Mode}
	}
	return
}

func beforePowerCut(t *testing.T, tasks map[string]string) {
	t.Helper()
	if os.Geteuid() != 0 || !powerFixture() {
		t.Fatal("power scope")
	}
	for _, r := range publishedOwners(t, powerWorkspace) {
		raw, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Image}} {{.State.Status}}", r.Engine.Container)
		if e != nil || string(bytes.TrimSpace(raw)) != powerOld+" exited" {
			t.Fatal("old engine not stopped", string(raw), e)
		}
	}
	active, e := loadActiveState(stateDir(powerWorkspace))
	if e != nil {
		t.Fatal(e)
	}
	publicationWrite(t, "/fixture/power-owners.json", powerOwners(t))
	publicationWrite(t, "/fixture/power-tasks.json", tasks)
	publicationWrite(t, "/fixture/power-active.json", active.ActiveDeployment)
	if powerDigest(t, "/inputs/upgrade/gopeed.tar") != "771a8fdf582fa33dab967d71d6be5d91d4191e5511c1d3f6e89538e5b154ae17" {
		t.Fatal("upgrade archive")
	}
	if _, e := fileInstallDocker(t.Context(), nil, "load", "-i", "/inputs/upgrade/gopeed.tar"); e != nil {
		t.Fatal(e)
	}
	if _, e := fileInstallDocker(t.Context(), nil, "tag", powerNew, powerTag); e != nil {
		t.Fatal(e)
	}
	syscall.Sync()
	t.Log("POWER_ORIGINAL_VERIFIED", active.ActiveDeployment)
}

func TestGopeedPowerRecovery(t *testing.T) {
	if !powerFixture() || os.Getenv("ANAS_POWER_REBOOT") != "1" {
		t.Skip("power recovery guest only")
	}
	marker, _ := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, _ := os.ReadFile("/proc/cmdline")
	if string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !bytes.Contains(cmdline, []byte("anas_fileaccess_fixture=1")) {
		t.Fatal("guest identity")
	}
	w := powerWorkspace
	if os.Geteuid() == 1000 {
		bundle := w + "/publication-bundle/modules"
		svc := newCLIDeploymentPlanService(w, workspaceConfigPath(w), bundle, nil)
		result, err := svc.Apply(t.Context(), application.ApplyRequest{Confirmed: true, NoSnapshot: true})
		if err != nil || result.DeploymentID == "" {
			t.Fatal("retry interrupted upgrade", err)
		}
		t.Log("POWER_REAPPLIED", result.DeploymentID)
		return
	}
	if os.Geteuid() != 0 {
		t.Fatal("unexpected guest UID")
	}
	read := func(name string, dst any) {
		b, e := os.ReadFile("/fixture/power-" + name + ".json")
		if e != nil || json.Unmarshal(b, dst) != nil {
			t.Fatal("power witness", name, e)
		}
	}
	var before [2]powerOwner
	var prior string
	var tasks map[string]string
	read("owners", &before)
	read("active", &prior)
	read("tasks", &tasks)
	active, e := loadActiveState(stateDir(w))
	if e != nil {
		t.Fatal(e)
	}
	if os.Getenv("ANAS_POWER_EDGE") == "1" {
		if prior != active.ActiveDeployment || before != powerOwners(t) {
			t.Fatal("unexpected state before retry")
		}
		enableGopeedGuestRouting(t)
		startFormalHookTransport(t)
		t.Log("POWER_PRIOR_VERIFIED", prior)
		<-t.Context().Done()
		return
	}
	id := active.ActiveDeployment
	if id == prior || id == "" || powerDigest(t, filepath.Join(deploymentArtifactDir(stateDir(w), id), "modules/gopeed", hookBinaryName)) != powerDigest(t, "/inputs/upgrade/hook") {
		t.Fatal("upgrade not activated")
	}
	verifyFormalGopeedArtifact(t, w, id)
	raw, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Image}}", "admission_gopeed")
	if e != nil || string(bytes.TrimSpace(raw)) != powerNew {
		t.Fatal("wrong gateway image", e)
	}
	cert, e := os.ReadFile("/etc/anas/http-tls/cert.pem")
	pool := x509.NewCertPool()
	if e != nil || !pool.AppendCertsFromPEM(cert) {
		t.Fatal("TLS authority")
	}
	h := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	ids := []string{before[0].ID, before[1].ID}
	refreshPublishedOwners(t, w, h, ids)
	if before != powerOwners(t) {
		t.Fatal("owner, token or file changed")
	}
	api, e := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: id, TokenFile: "/fixture/http-credentials/downloads/token", HTTPClient: h})
	if e != nil {
		t.Fatal(e)
	}
	for i, r := range publishedOwners(t, w) {
		v, e := api.Control(t.Context(), r.ID, "inspect", "", 30)
		if e != nil || !v.Stopped() {
			t.Fatal("unexpected automatic start", e)
		}
		v, e = api.Control(t.Context(), r.ID, "start", v.Generation, 90)
		if e != nil || !v.Ready() {
			t.Fatal("post-upgrade start", e, v.State)
		}
		raw, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Image}}", r.Engine.Container)
		if e != nil || string(bytes.TrimSpace(raw)) != powerNew {
			t.Fatal("wrong engine image", e)
		}
		c := selectiveEngineClient(t, w, r.ID, publishedEngineToken(t, w, r))
		task := tasks[[]string{"alice", "bob"}[i]]
		adRecoveryWait(t, "original task not recovered", 30*time.Second, func() bool {
			var v struct{ ID, Status string }
			return task != "" && c.call(t.Context(), "GET", "tasks/"+task, nil, &v) == nil && v.ID == task && v.Status == "done"
		})
	}
	if before != powerOwners(t) {
		t.Fatal("post-start identity drift")
	}
	t.Log("POWER_UPGRADE_VERIFIED owners=2 tokens=2 files=2 tasks=2", id)
}
