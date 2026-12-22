//go:build linux

package runner

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-032, GPD-T-037
const bootWitnessPath = "/fixture/logs/boot-before.json"

type bootWitness struct {
	Dashboards, DashboardIDs, DashboardStarted [2]string
	Boot, Task                                 string
	IDs, Digests, Containers, Started          [2]string
}

func readBootWitness(t *testing.T, workspace string) bootWitness {
	t.Helper()
	var v bootWitness
	raw, e := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if e != nil || len(raw) != 37 {
		t.Fatal("boot id")
	}
	v.Boot = strings.TrimSpace(string(raw))
	for i, r := range publishedOwners(t, workspace) {
		if r.Engine == nil || r.Policy != "always" || r.ManualStop != (i == 1) {
			t.Fatal("unexpected instance policy", i)
		}
		v.IDs[i], v.Digests[i], v.Containers[i] = r.ID, r.TokenDigest, r.Engine.Container
		state, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.StartedAt}} {{.State.Running}}", r.Engine.Container)
		parts := strings.Fields(string(state))
		if e != nil || len(parts) != 2 || parts[1] != []string{"true", "false"}[i] {
			t.Fatal("instance running state", i)
		}
		v.Started[i] = parts[0]
		name := []string{"alice", "bob"}[i]
		b, e := os.ReadFile(filepath.Join(workspace, "userdata/sample_files/Home", name, "Downloads/origin-"+name+".bin"))
		if e != nil || !bytes.Equal(b, admissionContent()) {
			t.Fatal("lost download", i)
		}
	}
	if hermesFixture() {
		// A missing personal override inherits the active template.
		active, err := loadActiveState(stateDir(workspace))
		if err != nil {
			t.Fatal(err)
		}
		m, err := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), active.ActiveDeployment))
		if err != nil || m.Modules["hermes"].UserInstance == nil {
			t.Fatal("missing dashboard template", err)
		}
		u := m.Modules["hermes"].UserInstance
		for i, r := range hermesOwners(t, workspace) {
			policy, err := u.ResolvePolicy(u.Policies, r.Policy)
			if err != nil || policy != "always" || r.ManualStop {
				t.Fatal("unexpected dashboard policy", i)
			}
			v.Dashboards[i], v.DashboardIDs[i] = r.Engine.Container, r.ID
			raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.StartedAt}} {{.State.Running}} {{.HostConfig.RestartPolicy.Name}}", r.Engine.Container)
			fields := strings.Fields(string(raw))
			if err != nil || len(fields) != 3 || fields[1] != "true" || fields[2] != "no" {
				t.Fatal("unexpected dashboard state or Docker restart policy", i)
			}
			v.DashboardStarted[i] = fields[0]
		}
	}
	return v
}

func recordReleaseBoot(t *testing.T, workspace string, proof map[string]any) {
	t.Helper()
	if proof["console_and_policy_restore"] != true || proof["passed"] != true || t.Failed() {
		t.Fatal("preboot checks")
	}
	b, _ := json.Marshal(proof)
	if writeFileAtomic("/fixture/logs/apply-publication.json", b, 0600) != nil {
		t.Fatal("publish preboot checks")
	}
	var browser struct{ Tasks []struct{ Person, ID string } }
	body, err := os.ReadFile("/fixture/origin-ui-browser-result.json")
	if err != nil || json.Unmarshal(body, &browser) != nil || len(browser.Tasks) != 2 || browser.Tasks[0].Person != "alice" || browser.Tasks[0].ID == "" {
		t.Fatal("preboot origin task missing")
	}
	witness := readBootWitness(t, workspace)
	witness.Task = browser.Tasks[0].ID
	raw, _ := json.Marshal(witness)
	if writeFileAtomic(bootWitnessPath, raw, 0600) != nil {
		t.Fatal("boot witness")
	}
	// Only the VM owner controls power. Keep the test-owned services alive
	// until the owner has checked the witness and requested a guest reboot.
	select {
	case <-time.After(150 * time.Second):
		t.Fatal("guest reboot did not occur")
	case <-t.Context().Done():
		t.Fatal("cancelled")
	}
}

func TestGopeedAfterGuestBoot(t *testing.T) {
	if os.Getenv("ANAS_RELEASE_AFTER_BOOT") != "1" {
		t.Skip("marked VM only")
	}
	marker, e := os.ReadFile("/run/anas-fileaccess-install/marker")
	if e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !releaseStackFixture() || !formalHookFixture() || os.Geteuid() != 0 {
		t.Fatal("guest scope")
	}
	var before bootWitness
	b, e := os.ReadFile(bootWitnessPath)
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if e != nil || err != nil || json.Unmarshal(b, &before) != nil || before.Boot == "" || before.Boot == strings.TrimSpace(string(id)) {
		t.Fatal("no new boot")
	}
	cert, err := tls.LoadX509KeyPair(releaseTrustRoot+"/cert.pem", releaseTrustRoot+"/key.pem")
	if err != nil {
		t.Fatal(err)
	}
	startReleaseRelay(t, cert)
	workspace := dockerFileFixture + "/workspace"
	adRecoveryWait(t, "automatic start after guest reboot", 115*time.Second, func() bool {
		status, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Running}}", before.Containers[0])
		return e == nil && strings.TrimSpace(string(status)) == "true"
	})
	owners := publishedOwners(t, workspace)
	api := selectiveEngineClient(t, workspace, owners[0].ID, publishedEngineToken(t, workspace, owners[0]))
	adRecoveryWait(t, "restored original tasks", 35*time.Second, func() bool {
		var task bandwidthTask
		return before.Task != "" && api.call(t.Context(), "GET", "tasks/"+before.Task, nil, &task) == nil && task.ID == before.Task && task.Status == "done" && task.Progress.Downloaded == int64(len(admissionContent()))
	})
	if hermesFixture() != (before.Dashboards[0] != "") {
		t.Fatal("dashboard boot scope changed")
	}
	if hermesFixture() {
		for _, id := range before.Dashboards {
			adRecoveryWait(t, "unattended Hermes boot", 90*time.Second, func() bool {
				raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Running}}", id)
				return err == nil && strings.TrimSpace(string(raw)) == "true"
			})
		}
	}
	time.Sleep(10 * time.Second)
	after := readBootWitness(t, workspace)
	if before.Boot == after.Boot || before.IDs != after.IDs || before.Digests != after.Digests || before.Containers != after.Containers || before.Started[0] == after.Started[0] || before.Started[1] != after.Started[1] {
		t.Fatal("incorrect boot recovery")
	}
	if hermesFixture() {
		if before.Dashboards != after.Dashboards || before.DashboardIDs != after.DashboardIDs || before.DashboardStarted[0] == after.DashboardStarted[0] || before.DashboardStarted[1] == after.DashboardStarted[1] {
			t.Fatal("dashboard boot recovery")
		}
		t.Log("HERMES_BOOT_VERIFIED owners=2 unattended=true")
	}
	t.Logf("RELEASE_BOOT_VERIFIED previous=%s current=%s always=true manual_stop=true original_tasks=true", before.Boot, after.Boot)
}
