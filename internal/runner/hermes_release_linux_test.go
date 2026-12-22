//go:build linux

package runner

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/serviceauth"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

// TEST_CASES: GPD-T-037
// UINST-R-007,032,043. Prove both sides of each browser checkpoint against
// the actual registry and running images, without exporting credentials.
func hermesOwners(t *testing.T, workspace string) [2]userinstance.Record {
	t.Helper()
	if !hermesFixture() || !publicReleaseFixture() || (workspace != dockerFileFixture+"/workspace" && workspace != dockerFileFixture+"/empty-restore") {
		t.Fatal("Hermes guest scope")
	}
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances/hermes/registry.json"))
	reg, e := userinstance.DecodeRegistry(raw, "hermes")
	if err != nil || e != nil || len(reg.People) != 2 {
		t.Fatal("Hermes registration count")
	}
	var out [2]userinstance.Record
	for i, anchor := range []string{fileAccessTestAnchor, multiHTTPAnchor} {
		r := reg.People[anchor]
		if !userinstance.ValidID(r.ID) || r.Stage != "ready" || r.Disabled || r.Engine == nil {
			t.Fatal("Hermes registration incomplete", i, r.Stage)
		}
		out[i] = r
	}
	if out[0].ID == out[1].ID || out[0].TokenDigest == out[1].TokenDigest || out[0].Engine.Container == out[1].Engine.Container {
		t.Fatal("shared dashboard identity")
	}
	return out
}

func hermesControl(t *testing.T, workspace string, c *http.Client) *instanceclient.Client {
	t.Helper()
	state, err := loadActiveState(stateDir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	id, client := "main", "dashboards"
	if workspace == dockerFileFixture+"/empty-restore" {
		id, client = "restored", "restored-dashboards"
	}
	api, err := instanceclient.NewClient(instanceclient.Options{Dashboard: true, Module: "hermes", Origin: httpFixtureAPI, Workspace: id, DeploymentID: state.ActiveDeployment, TokenFile: "/fixture/http-credentials/" + client + "/token", HTTPClient: c})
	if err != nil {
		t.Fatal(err)
	}
	return api
}

func verifyHermesLive(t *testing.T, workspace string, c *http.Client, stop bool) [2]userinstance.Record {
	t.Helper()
	rows := hermesOwners(t, workspace)
	api := hermesControl(t, workspace, c)
	want, err := os.ReadFile("/inputs/release/dash.id")
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		image, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Image}}", r.Engine.Container)
		v, err := api.Control(t.Context(), r.ID, "inspect", "", 30)
		if e != nil || strings.TrimSpace(string(image)) != strings.TrimSpace(string(want)) || err != nil || !v.Ready() {
			t.Fatal("dashboard not healthy", i, err)
		}
		if stop {
			v, err = api.Control(t.Context(), r.ID, "stop", v.Generation, 30)
			if err != nil || !v.Stopped() {
				t.Fatal("dashboard not stopped", i, err)
			}
		}
	}
	return rows
}

func retireHermesSource(t *testing.T, source *app, workspace string, verify func() error, copier *registeredBackupCopy) {
	t.Helper()
	mod := source.reg["hermes"]
	env := source.moduleEnv(mod.SourceDir)
	project, err := composeProjectName(mod.Name, env)
	if err != nil || source.ensureComposeProjectOwnerBounded(t.Context(), project) != nil {
		t.Fatal("Hermes source project")
	}
	for _, r := range hermesOwners(t, workspace) {
		c, e := source.stoppedEngine(t.Context(), mod, env, dashboardService(mod.UserInstance, r.ID), r.Engine)
		if e != nil || c.ID != r.Engine.Container || verify() != nil {
			t.Fatal("Hermes source still active or replaced", e)
		}
		if _, e = source.managedDockerOutput(t.Context(), env, "rm", c.ID); e != nil {
			t.Fatal(e)
		}
		if e = source.removeDashboardBridges(t.Context(), mod, env, project, r.ID); e != nil {
			t.Fatal(e)
		}
	}
	cfg := copier.authority.ServiceAPI
	cfg.Clients = append(cfg.Clients, serviceauth.Client{ID: "restored-dashboards", Enabled: true, Grants: []serviceauth.Grant{{Permission: "runtime.instances.control", Workspace: "restored", Resources: []string{"hermes"}}}})
}

func hermesBrowser(t *testing.T, phase string) {
	t.Helper()
	if !hermesFixture() || os.Geteuid() != 0 {
		t.Fatal("not an isolated Hermes observer")
	}
	path := "/fixture/hermes-" + phase
	if err := writeFileAtomic(path+".ready", []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	adRecoveryWait(t, "Hermes browser "+phase, 230*time.Second, func() bool {
		b, e := os.ReadFile(path + ".json")
		if os.IsNotExist(e) {
			return false
		}
		var result struct {
			Phase  string
			Passed bool
			Checks map[string]bool
		}
		if e != nil || len(b) > 16384 || json.Unmarshal(b, &result) != nil || !result.Passed || result.Phase != phase || !result.Checks["alice_double_login"] || !result.Checks["bob_double_login"] || !result.Checks["settings_isolated"] {
			logHermesState(t, phase)
			t.Fatal("Hermes browser assertions failed", phase)
		}
		if phase == "source" && (!result.Checks["application_logout"] || !result.Checks["wrong_owner_denied"]) {
			t.Fatal("missing owner and logout assertions")
		}
		if phase == "reenrolled" && !result.Checks["explicit_resume"] {
			t.Fatal("missing owner confirmation after account was re-enabled")
		}
		if phase == "restarted" && !result.Checks["iam_logout"] {
			t.Fatal("missing IAM logout assertions")
		}
		if (phase == "restored" || phase == "disabled") && !result.Checks["revoked_session_denied"] {
			t.Fatal("missing revoked session checks")
		}
		t.Log("HERMES_DOUBLE_LOGIN_AND_ISOLATION", phase)
		return true
	})
}

// Stop through Core without changing the owner's policy. The restarted
// gateway must reload the registry and wake both owners before any login.
func restartHermes(t *testing.T, workspace string, c *http.Client) {
	t.Helper()
	rows := verifyHermesLive(t, workspace, c, false)
	api := hermesControl(t, workspace, c)
	for i, r := range rows {
		v, err := api.Control(t.Context(), r.ID, "inspect", "", 15)
		if err != nil || !v.Ready() {
			t.Fatal("dashboard not ready before network test", err)
		}
		checkDashboardNetwork(t, v.DashboardEndpoint, rows[1-i].Engine.Container)
	}
	verifyHermesLive(t, workspace, c, true)
	if _, err := fileInstallDocker(t.Context(), nil, "restart", "admission_hermes-gateway-1"); err != nil {
		t.Fatal("restart dashboard gateway", err)
	}
	for _, r := range rows {
		adRecoveryWait(t, "automatic dashboard startup", 135*time.Second, func() bool {
			v, e := api.Control(t.Context(), r.ID, "inspect", "", 15)
			return e == nil && v.Ready()
		})
	}
	hermesBrowser(t, "restarted")
	for i, r := range hermesOwners(t, workspace) {
		if rows[i].ID != r.ID || rows[i].TokenDigest != r.TokenDigest {
			t.Fatal("dashboard restart changed owner", i)
		}
	}
	t.Log("HERMES_GATEWAY_RESTART owners=2 unattended=true")
}

func revokeRestoredHermes(t *testing.T, workspace string, c *http.Client, rows [2]userinstance.Record) {
	t.Helper()
	if workspace != dockerFileFixture+"/empty-restore" || !hermesFixture() {
		t.Fatal("unexpected revocation scope")
	}
	api := hermesControl(t, workspace, c)
	owner := 0
	operations := []string{"remove-hermes-alice"}
	if os.Getenv("ANAS_HERMES_ACCOUNTS") == "1" {
		owner = 1
		operations = []string{"disable-bob", "delete-bob"}
	}
	peer := 1 - owner
	state := filepath.Join(dataDir(workspace), ".user-instances", "hermes", "instances", rows[owner].ID, "config.yaml")
	settings, err := os.ReadFile(state)
	if err != nil || len(settings) == 0 {
		t.Fatal("missing persisted dashboard preferences", err)
	}
	for _, op := range operations {
		if op == "delete-bob" {
			adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "enable-bob")
			hermesBrowser(t, "reenrolled")
			current := verifyHermesLive(t, workspace, c, false)
			if current[owner].ID != rows[owner].ID || current[owner].TokenDigest != rows[owner].TokenDigest {
				t.Fatal("changed owner after account recovery")
			}
		}
		start := time.Now()
		adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", op)
		adRecoveryWait(t, "revoked dashboard stop", 300*time.Second, func() bool {
			v, e := api.Control(t.Context(), rows[owner].ID, "inspect", "", 15)
			return e == nil && v.Stopped()
		})
		elapsed := time.Since(start)
		v, err := api.Control(t.Context(), rows[peer].ID, "inspect", "", 15)
		if elapsed > 300*time.Second || err != nil || !v.Ready() {
			t.Fatal("revocation exceeded deadline or affected peer", err)
		}
		if op == "disable-bob" {
			hermesBrowser(t, "disabled")
		} else {
			hermesBrowser(t, "restored")
		}
		saved, e := os.ReadFile(state)
		if e != nil || !bytes.Equal(saved, settings) {
			t.Fatal("dashboard settings lost on revocation", op)
		}
		t.Logf("HERMES_REVOKED elapsed=%s peer_ready=true operation=%s settings_retained=true", elapsed, op)
		if op != "disable-bob" {
			v, err = api.Control(t.Context(), rows[peer].ID, "stop", v.Generation, 30)
			if err != nil || !v.Stopped() {
				t.Fatal("peer shutdown", err)
			}
		}
	}

}

// Print fixed registry stages and container state only. Requests, login
// redirects and dashboard logs can contain private session material.
func logHermesState(t *testing.T, phase string) {
	workspace := dockerFileFixture + "/workspace"
	if phase == "restored" || phase == "enrolled" {
		workspace = dockerFileFixture + "/empty-restore"
	}
	reg, err := fixtureRegistry(workspace, "hermes")
	t.Logf("HERMES_REGISTRY readable=%t count=%d", err == nil, len(reg.People))
	for _, r := range reg.People {
		t.Logf("HERMES_RECORD stage=%s failure=%s engine=%t", r.Stage, r.Failure, r.Engine != nil)
		if r.Engine == nil {
			continue
		}
		state, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Status}} exit={{.State.ExitCode}} oom={{.State.OOMKilled}} health={{if .State.Health}}{{.State.Health.Status}}{{end}}", r.Engine.Container)
		if e == nil {
			t.Logf("HERMES_CONTAINER %s", strings.TrimSpace(string(state)))
			if !strings.HasPrefix(string(state), "running ") {
				continue
			}
			out, err := fileInstallDocker(t.Context(), nil, "exec", r.Engine.Container, "/opt/hermes/.venv/bin/python", "-c", `import httpx, os, socket
from urllib.parse import urlparse
try:
    issuer=os.environ["ANAS_INSTANCE_OIDC_ISSUER"].rstrip("/")
    socket.getaddrinfo(urlparse(issuer).hostname,443)
    print("DNS_OK")
    res=httpx.get(issuer+"/.well-known/openid-configuration", timeout=6)
    print("DISCOVERY",res.status_code)
except Exception as e:
    print(type(e).__name__)`)
			if err == nil {
				t.Logf("HERMES_CONNECTIVITY %q", strings.TrimSpace(string(out)))
			}
			body, _ := fileInstallDocker(t.Context(), nil, "logs", "--tail", "60", r.Engine.Container)
			for _, key := range []string{"Application startup complete", "/auth/login", "CERTIFICATE_VERIFY_FAILED", "Provider unreachable", "Traceback", "/api/health", "Address already in use", "Invalid host"} {
				if strings.Contains(string(body), key) {
					t.Log("HERMES_LOG_MATCH", key)
				}
			}
		}
	}
}

// UINST-R-016. Probe only the live endpoint returned by Core in this VM.
// Use the same client in all three network namespaces, with a positive
// control before testing the other instance and an unrelated module.
func checkDashboardNetwork(t *testing.T, endpoint, other string) {
	t.Helper()
	addr, err := netip.ParseAddrPort(endpoint)
	if !hermesFixture() || !publicReleaseFixture() || err != nil || !userinstance.ValidDashboardEndpoint(endpoint) || addr.Port() != 9119 || !managedContainerID.MatchString(other) {
		t.Fatal("unexpected dashboard probe scope")
	}
	for i, name := range []string{"admission_hermes-gateway-1", other, "admission_postgres"} {
		raw, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}}", name)
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if e != nil || err != nil || pid <= 1 {
			t.Fatal("missing network namespace", i)
		}
		cmd := exec.CommandContext(t.Context(), "/usr/bin/nsenter", "-t", strconv.Itoa(pid), "-n", "/usr/bin/python3", "-I", "-c", `import errno,socket,sys
with socket.socket() as s:
    s.settimeout(2)
    code=s.connect_ex((sys.argv[1],9119))
    if code==0:
        print("connected")
    elif code in (errno.EAGAIN,errno.EINPROGRESS,errno.ETIMEDOUT,errno.ENETUNREACH,errno.EHOSTUNREACH,errno.ECONNREFUSED):
        print("blocked")`, addr.Addr().String())
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != []string{"connected", "blocked", "blocked"}[i] {
			t.Fatal("dashboard isolation unconfirmed", i, err)
		}
	}
	t.Log("HERMES_NETWORK gateway=connected peer=blocked postgres=blocked")
}
