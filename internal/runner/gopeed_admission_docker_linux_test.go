//go:build linux

// TEST_CASES: GPD-T-019, GPD-T-028, GPD-T-037, GPD-T-040
package runner

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/buildinfo"
	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/jobexecutor"
	"github.com/anas-project/ANAS/internal/runtimequota"
)

const admissionToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// Test-only synthetic personnel use the production DirectoryPreparer. All
// activation, job journal, Unix credentials, hostd, Docker and kernel checks
// are real; this is not UI/OIDC, systemd sandbox or an AD acceptance claim.
// TEST_CASES: GPD-T-003, GPD-T-004, GPD-T-007, GPD-T-008, GPD-T-010, GPD-T-011, GPD-T-012, GPD-T-015, GPD-T-016, GPD-T-017
func TestGopeedInstalledCoreHostdAdmission(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_HOSTD_ADMISSION") != "1" {
		t.Skip("explicit isolated admission VM required")
	}
	runGopeedInstalledCoreHostdAdmission(t, false)
}

func runGopeedInstalledCoreHostdAdmission(t *testing.T, installedSystemd bool) {
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Geteuid() != 0 || os.Getppid() != 1 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not the disposable PID1 activation fixture")
	}
	raw, err := fileInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(raw)) != "/fixture/docker" {
		t.Fatal("not the private Docker daemon")
	}
	if os.Mkdir(dockerFileFixture, 0755) != nil {
		t.Fatal("new fixture required")
	}
	t.Cleanup(func() { _ = os.RemoveAll(dockerFileFixture) })
	workspace := filepath.Join(dockerFileFixture, "workspace")
	if bandwidthFixture() {
		if os.Mkdir(bandwidthRoot, 0755) != nil || os.Chown(bandwidthRoot, 1000, 1000) != nil {
			t.Fatal("new bandwidth source boundary")
		}
		t.Cleanup(func() { _ = os.RemoveAll(bandwidthRoot) })
	}
	if adRecoveryFixture() {
		if os.Mkdir(partialSourceRoot, 0755) != nil || os.Chown(partialSourceRoot, 1000, 1000) != nil {
			t.Fatal("new partial source boundary")
		}
		t.Cleanup(func() { _ = os.RemoveAll(partialSourceRoot) })
	}
	if btRecoveryFixture() || btSeedingFixture() {
		if os.Mkdir(btFixtureSourceRoot, 0755) != nil || os.Chown(btFixtureSourceRoot, 1000, 1000) != nil {
			t.Fatal("new BT source boundary")
		}
		if btSeedingFixture() {
			if os.WriteFile(filepath.Join(btFixtureSourceRoot, "release"), nil, 0600) != nil {
				t.Fatal("fixed full BT seed")
			}
		}
		t.Cleanup(func() {
			if body, err := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl")); err == nil {
				_ = os.WriteFile("/fixture/logs/bt-source-requests.jsonl", body, 0600)
			}
			_ = os.RemoveAll(btFixtureSourceRoot)
		})
	}
	if os.Mkdir(workspace, 0700) != nil || os.Chown(workspace, 1000, 1000) != nil {
		t.Fatal("workspace")
	}
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		if os.Mkdir(filepath.Join(workspace, "data"), 0700) != nil || os.Chown(filepath.Join(workspace, "data"), 1000, 1000) != nil || os.MkdirAll(filepath.Join(workspace, "data/samba_fs/var"), 0755) != nil {
			t.Fatal("prepare Samba state parents")
		}
	}
	for _, name := range []string{"userdata", gopeedFixtureData(), gopeedFixtureClaims()} {
		if os.Mkdir(filepath.Join(workspace, name), 0755) != nil {
			t.Fatal("file roots")
		}
		if name == "userdata" && gopeedHomeFixture() {
			mountGopeedVolume(t, filepath.Join(workspace, name))
		}
		if name == gopeedFixtureData() && gopeedHomeFixture() {
			parent, e := os.Open(filepath.Join(workspace, name))
			if e != nil {
				t.Fatal(e)
			}
			e = runtimequota.CreatePlainSubvolume(parent, "CollectiveDownloads")
			parent.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if applyPublishFixture() {
		if err := os.Chmod(filepath.Join(workspace, gopeedFixtureClaims()), 0700); err != nil {
			t.Fatal("private persistent publication Provider state", err)
		}
	}
	if os.Mkdir("/etc/anas", 0755) != nil || os.Mkdir("/var/lib/anas-hostd", 0700) != nil {
		t.Fatal("unexpected installed hostd scope")
	}
	release := hostaction.ReleaseIdentity{Version: buildinfo.Version, Commit: buildinfo.Commit}
	if release.Validate() != nil {
		t.Fatal("fixture release was not built consistently")
	}
	policy, _ := json.Marshal(struct {
		Schema  string                     `json:"schema"`
		Release hostaction.ReleaseIdentity `json:"release"`
		Peer    struct {
			UID uint32 `json:"uid"`
			GID uint32 `json:"gid"`
		} `json:"runtime_peer"`
	}{"anas.host-action-installation/v4", release, struct {
		UID uint32 `json:"uid"`
		GID uint32 `json:"gid"`
	}{1000, 1000}})
	if os.WriteFile("/etc/anas/hostd.json", policy, 0640) != nil || os.Chown("/etc/anas/hostd.json", 0, 1000) != nil {
		t.Fatal("root peer enrollment")
	}
	config := "api_version: anas.console-config/v1\nmode: loopback\nconsole_store: /fixture/admission-console\nhost_actions: true\nworkspaces:\n  - id: main\n    path: " + workspace + "\n    runtime_file_access_root: " + workspace + "/userdata\n"
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		for _, p := range []string{dockerFileFixture + "/empty-restore", dockerFileFixture + "/copy-destination"} {
			if os.Mkdir(p, 0700) != nil || os.Chown(p, 1000, 1000) != nil {
				t.Fatal("prepare registered backup roots")
			}
			if gopeedHomeFixture() && p == dockerFileFixture+"/empty-restore" {
				mountGopeedVolume(t, p)
				if os.Chown(p, 1000, 1000) != nil || os.Chmod(p, 0700) != nil {
					t.Fatal("new Btrfs target owner")
				}
			}
		}
		config += "  - id: restored\n    path: " + dockerFileFixture + "/empty-restore\n    runtime_file_access_root: " + dockerFileFixture + "/empty-restore/userdata\nbackup_targets:\n  - id: fixture\n    path: " + dockerFileFixture + "/copy-destination\n"
	}
	if os.WriteFile("/etc/anas/anasd.yml", []byte(config), 0600) != nil {
		t.Fatal("root workspace registration")
	}
	if installedSystemd {
		installGopeedSystemdAdmission(t)
	}
	archiveFile, err := os.CreateTemp(dockerFileFixture, "admission-image-*.tar")
	if err != nil {
		t.Fatal(err)
	}
	defer archiveFile.Close()
	archive := tar.NewWriter(archiveFile)
	imageFiles := map[string]string{"fixture-test": os.Args[0], "file-access-prepare": "/inputs/bin/file-access-prepare", "file-access-guard": "/inputs/bin/file-access-guard", "engine-guard": "/inputs/bin/engine-guard", "gopeed": "/inputs/bin/gopeed"}
	if os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") == "1" {
		imageFiles["anas-gopeed"] = "/inputs/bin/anas-gopeed"
	}
	for name, path := range imageFiles {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		st, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: st.Size()}) != nil {
			t.Fatal("image header")
		}
		_, err = io.Copy(archive, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if archive.Close() != nil {
		t.Fatal("image close")
	}
	archiveFile.Seek(0, 0)
	image := "anas-gopeed-admission:fixture"
	imageArgs := []string{"import"}
	if formalHookFixture() {
		// Match the scratch release image's execution metadata, but keep this
		// explicitly an offline assembly rather than claiming Dockerfile build.
		imageArgs = append(imageArgs, "--change", `ENTRYPOINT ["/anas-gopeed"]`, "--change", `CMD ["/run/anas/gopeed/controller/config.json"]`, "--change", "USER 65532:65532", "--change", "ENV HOME=/state TMPDIR=/tmp")
	}
	imageArgs = append(imageArgs, "-", image)
	if body, err := fileInstallDocker(t.Context(), archiveFile, imageArgs...); err != nil {
		t.Fatal(err, string(body))
	}
	if formalHookFixture() && !releaseStackFixture() {
		const tag = "ghcr.io/anas-project/anas-gopeed:0.1.0-r2"
		tagImage := image
		if powerFixture() {
			tagImage = powerOld
		}
		if _, err := fileInstallDocker(t.Context(), nil, "tag", tagImage, tag); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = fileInstallDocker(context.Background(), nil, "image", "rm", tag) })
	}
	defer func() { _, _ = fileInstallDocker(context.Background(), nil, "image", "rm", image) }()
	if formalHookFixture() {
		// Both the initial and published engines use dedicated bridges.
		enableGopeedGuestRouting(t)
	}
	setupBudget := 580 * time.Second
	if adUIFixture() {
		setupBudget = 1100 * time.Second
		if os.Getenv("ANAS_RELEASE_RENAME") == "1" {
			setupBudget = 2100 * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), setupBudget)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.v", "-test.run=^TestGopeedAdmissionController$", "-test.timeout="+(setupBudget-10*time.Second).String())
	child.Env = []string{"PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin", "DOCKER_HOST=unix:///run/docker.sock", "HOME=" + workspace, "TMPDIR=/tmp", "ANAS_GOPEED_ADMISSION_WORKSPACE=" + workspace, "ANAS_GOPEED_ADMISSION_IMAGE=" + image}
	child.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{1000}}, Pdeathsig: syscall.SIGKILL}
	var output []byte
	if os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") == "1" {
		child.Env = append(child.Env, "ANAS_GOPEED_HTTP_GATEWAY=1")
		if multiHTTPFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_MULTI=1")
		}
		if llngUIFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_LLNG_UI=1")
		}
		if adUIFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_AD=1")
		}
		if adRecoveryFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_AD_RECOVERY=1")
		}
		if btRecoveryFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_BT_RECOVERY=1")
		}
		if btSeedingFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_BT_SEEDING=1")
		}
		if bandwidthFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_BANDWIDTH=1")
		}
		if limitsRecoveryFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_LIMITS_RECOVERY=1")
		}
		if limitsPolicyFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_LIMITS_POLICY=1")
		}
		if applyPreflightFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_APPLY_PREFLIGHT=1")
		}
		if applyPublishFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_APPLY_PUBLISH=1")
		}
		if formalHookFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_FORMAL_HOOK=1")
		}
		if formalOriginFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_FORMAL_ORIGIN=1")
		}
		if releaseStackFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_RELEASE_STACK=1")
			if hermesFixture() {
				child.Env = append(child.Env, "ANAS_RELEASE_HERMES=1")
			}
			if os.Getenv("ANAS_RELEASE_COPY") == "1" {
				child.Env = append(child.Env, "ANAS_RELEASE_COPY=1")
				if os.Getenv("ANAS_RELEASE_RENAME") == "1" {
					child.Env = append(child.Env, "ANAS_RELEASE_RENAME=1")
				}
			}
			if os.Getenv("ANAS_RELEASE_DUAL_UPLOAD") == "1" {
				child.Env = append(child.Env, "ANAS_RELEASE_DUAL_UPLOAD=1")
			}
		}
		if publicTargetsFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_PUBLIC_TARGETS=1")
		}
		if publicReleaseFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1")
		}
		if selectiveApplyFixture() {
			child.Env = append(child.Env, "ANAS_GOPEED_SELECTIVE=1")
			if powerFixture() {
				child.Env = append(child.Env, "ANAS_GOPEED_POWER=1")
			}
		}
		output, err = exerciseGopeedHTTPProcesses(t, workspace, child)
	} else {
		output, err = child.CombinedOutput()
	}
	t.Logf("non-root Core/job admission output:\n%s", output)
	if err != nil || !bytes.Contains(output, []byte("REAL_CORE_JOB_HOSTD_GOPEED_ADMISSION_VERIFIED")) {
		// Independent read-only kernel evidence for this fixture's exact pool;
		// no command repairs or creates a rule after the real action failed.
		scope := fmt.Sprintf("%x", sha256.Sum256([]byte(workspace+"\x00gopeed")))[:32]
		deviceDigest := sha256.Sum256([]byte(scope))
		for _, suffix := range []string{"u", "d"} {
			device := fmt.Sprintf("arl%x%s", deviceDigest[:5], suffix)
			for _, command := range [][]string{{"/usr/sbin/ip", "-d", "-j", "link", "show", "dev", device}, {"/usr/sbin/tc", "-d", "-j", "qdisc", "show", "dev", device}, {"/usr/sbin/tc", "-d", "-j", "class", "show", "dev", device}} {
				body, err := exec.CommandContext(t.Context(), command[0], command[1:]...).CombinedOutput()
				t.Logf("pool observation %v exit=%v %s", command, err, body)
			}

		}
		listing, _ := fileInstallDocker(t.Context(), nil, "ps", "-a", "--format", "{{.ID}} {{.Names}} {{.Status}}")
		t.Fatalf("actual startup admission: %v\n%s", err, listing)
	}
	downloaded := filepath.Join(workspace, gopeedFixtureData()+"/Home/alice/Downloads/admission.bin")
	body, err := os.ReadFile(downloaded)
	if err != nil || !bytes.Equal(body, admissionContent()) {
		t.Fatal("real download content", err)
	}
	st, err := os.Stat(downloaded)
	if err != nil {
		t.Fatal(err)
	}
	uid := st.Sys().(*syscall.Stat_t)
	expectedUID, expectedGID := uint32(20001), uint32(20000)
	if gopeedRemovalFixture() {
		expectedUID, expectedGID = removedDownloadOwner(t, workspace)
	} else if adUIFixture() {
		binding := initialDownloadBinding(t, workspace, 0, httpFixtureInstance)
		expectedUID, expectedGID = binding.Result.Identity.UID, binding.Result.Identity.GID
	}
	if uid.Uid != expectedUID || uid.Gid != expectedGID || st.Mode().Perm() != 0600 {
		t.Fatal("download identity changed")
	}
	t.Logf("ACTUAL_HOSTD_DOWNLOAD bytes=%d sha256=%x uid=%d gid=%d", len(body), sha256.Sum256(body), uid.Uid, uid.Gid)
	if installedSystemd {
		proof, err := os.ReadFile("/run/anas/systemd-sandbox-verified")
		if err != nil || string(proof) != "readonly-workspace protected-home no-new-privileges\n" {
			t.Fatal("actual activation sandbox was not verified", err)
		}
		t.Log("REAL_SYSTEMD_HOSTD_ADMISSION_VERIFIED")
	}
}

func TestGopeedAdmissionController(t *testing.T) {
	workspace := os.Getenv("ANAS_GOPEED_ADMISSION_WORKSPACE")
	if workspace == "" {
		return
	}
	if workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 1000 {
		t.Fatal("non-root fixture scope")
	}
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		if err := ensureRuntimeLayout(stateDir(dockerFileFixture + "/empty-restore")); err != nil {
			t.Fatal("initialize empty restore workspace", err)
		}
	}
	instanceID, engineService := "person", "engine"
	httpMode := os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") == "1"
	if httpMode {
		instanceID = httpFixtureInstance
		engineService = httpFixtureEngine
	}
	image := os.Getenv("ANAS_GOPEED_ADMISSION_IMAGE")
	if image != "anas-gopeed-admission:fixture" {
		t.Fatal("fixed image")
	}
	base := stateDir(workspace)
	dep := "dep-admission"
	root := filepath.Join(base, "deployments", dep)
	modules := filepath.Join(root, "modules")
	providerDir, consumerDir := filepath.Join(modules, "sample_files"), filepath.Join(modules, "gopeed")
	for _, path := range []string{providerDir, consumerDir} {
		if os.MkdirAll(path, 0700) != nil {
			t.Fatal("module directories")
		}
	}
	env := map[string]string{"DATA_PATH": filepath.Join(workspace, "data"), "USER_DATA_PATH": filepath.Join(workspace, "userdata"), "CONTAINER_PREFIX": "admission_", fileAccessProviderRootEnv: filepath.Join(workspace, gopeedFixtureData()), "ANAS_DEPLOYMENT_ID": dep, "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(base, "runtime-state/shared/gopeed"), "ANAS_MODULE_RUNTIME_STATE_PATH": filepath.Join(base, "runtime-state/deployments", dep, "gopeed")}
	writeJSON := func(path string, v any) {
		t.Helper()
		body, err := json.Marshal(v)
		if err != nil || os.WriteFile(path, body, 0600) != nil {
			t.Fatal("write fixture", err)
		}
	}
	for _, dir := range []string{providerDir, consumerDir} {
		if err := writeEnv(filepath.Join(dir, ".env"), env); err != nil {
			t.Fatal(err)
		}
	}
	providerCompose := map[string]any{"services": map[string]any{"files": map[string]any{"image": image, "network_mode": "none", "entrypoint": []string{"/fixture-test", "-test.run=^TestFileAccessDockerIdle$"}, "volumes": []string{env[fileAccessProviderRootEnv] + ":/userdata", filepath.Join(workspace, gopeedFixtureClaims()) + ":/provider-state"}}}}
	if multiHTTPFixture() {
		providerCompose["services"].(map[string]any)["files"].(map[string]any)["environment"] = map[string]string{"ANAS_GOPEED_MULTI": "1"}
	}
	writeJSON(filepath.Join(providerDir, "compose.json"), providerCompose)
	ipc := filepath.Join(base, "runtime-state/shared/gopeed/communications/"+instanceID)
	consumerCompose := map[string]any{"networks": map[string]any{"downloads": map[string]any{"internal": true, "ipam": map[string]any{"config": []any{map[string]string{"subnet": "11.254.91.0/24"}}}}}, "services": map[string]any{
		"gateway": map[string]any{"image": image, "user": "1000:1000", "network_mode": "none", "entrypoint": []string{"/fixture-test", "-test.run=^TestFileAccessDockerIdle$"}},
		"source":  map[string]any{"image": image, "user": "1000:1000", "read_only": true, "cap_drop": []string{"ALL"}, "entrypoint": []string{"/fixture-test", "-test.run=^TestGopeedAdmissionHTTPSource$"}, "networks": map[string]any{"downloads": map[string]string{"ipv4_address": "11.254.91.2"}}},
		engineService: map[string]any{"image": image, "user": "65534:65534", "entrypoint": []string{"/file-access-guard", "/engine-guard"}, "command": []string{}, "healthcheck": map[string]bool{"disable": true}, "read_only": true, "restart": "no", "cap_drop": []string{"ALL"}, "security_opt": []string{"no-new-privileges:true"}, "environment": map[string]string{"HOME": "/state", "TMPDIR": "/tmp"}, "mem_limit": 268435456, "pids_limit": 128, "cpus": 0.5, "tmpfs": []string{"/tmp:rw,noexec,nosuid,nodev,mode=1777,size=67108864"}, "networks": []string{"downloads"}, "volumes": []any{
			fileInstallBind(filepath.Join(workspace, "data/gopeed/instances/"+instanceID), "/state", false), fileInstallBind(filepath.Join(workspace, "data/gopeed/configs/"+instanceID), "/run/anas/file-access", true), fileInstallBind(ipc, "/run/gopeed", false), fileInstallBind(ipc, "/run/anas/guard", false)}},
		"prepare": map[string]any{"image": image, "user": "0:0", "entrypoint": []string{"/file-access-prepare"}, "command": []string{}, "network_mode": "none", "read_only": true, "restart": "no", "cap_drop": []string{"ALL"}, "cap_add": []string{"CHOWN", "DAC_OVERRIDE", "FOWNER"}, "security_opt": []string{"no-new-privileges:true"}},
	}}
	var template *deployment.UserInstanceTemplate
	if httpMode {
		template = configureHTTPGatewayCompose(t, workspace, consumerCompose, ipc)
		if template != nil {
			delete(consumerCompose["services"].(map[string]any), engineService)
			// The guarded engine joins its own bridge. Match the guest-only
			// routed peer used by the subsequent publication checks.
			consumerCompose["networks"].(map[string]any)["downloads"].(map[string]any)["internal"] = false
		}
	}
	if adRecoveryFixture() {
		consumerCompose["services"].(map[string]any)["source"].(map[string]any)["volumes"] = []any{fileInstallBind(partialSourceRoot, "/partial-source", false)}
	}
	if btRecoveryFixture() || btSeedingFixture() {
		source := consumerCompose["services"].(map[string]any)["source"].(map[string]any)
		source["environment"] = map[string]string{"ANAS_GOPEED_BT_RECOVERY": "1"}
		if btSeedingFixture() {
			source["environment"] = map[string]string{"ANAS_GOPEED_BT_SEEDING": "1", "ANAS_BT_INBOUND_PROBE": "1"}
		}
		existing, _ := source["volumes"].([]any)
		source["volumes"] = append(existing, fileInstallBind(btFixtureSourceRoot, "/bt-source", false))
	}
	if bandwidthFixture() {
		source := consumerCompose["services"].(map[string]any)["source"].(map[string]any)
		source["environment"] = map[string]string{"ANAS_GOPEED_BANDWIDTH": "1"}
		source["volumes"] = []any{fileInstallBind(bandwidthRoot, "/bandwidth-source", false)}
	}
	writeJSON(filepath.Join(consumerDir, "compose.json"), consumerCompose)
	spec := fileaccess.Spec{Actor: fileAccessTestAnchor, Scope: "personal", Purpose: "downloads", Access: "read_write", Service: engineService, Target: "/downloads", DeletionPolicy: "retain"}
	declaration := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{{ID: instanceID, Service: engineService, IPCTargets: []string{"/run/gopeed", "/run/anas/guard"}, Resources: []fileaccess.ResourceIntent{{ID: "downloads", Spec: spec}}}}}
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 1 << 20, Instances: map[string]deployment.InstanceLimits{instanceID: {Service: engineService, FileTarget: "/downloads", QuotaBytes: 0}}}
	mod := Module{Name: "gopeed", SourceDir: consumerDir, RuntimeType: "compose", ComposeFile: "compose.json", FileAccess: declaration, RuntimeLimits: limits, ManagedInstances: &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "gateway", Instances: map[string]string{instanceID: engineService}}}
	operations := map[string]ProviderOperation{}
	for _, operation := range []string{"ensure", "inspect"} {
		operations[operation] = ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"/fixture-test", "-test.run=^TestFileAccessDockerProvider$", "--", operation}}
	}
	if adUIFixture() {
		configureGopeedADProvider(t, workspace, providerCompose, operations)
		writeJSON(filepath.Join(providerDir, "compose.json"), providerCompose)
	}
	provider := Module{Name: "sample_files", SourceDir: providerDir, RuntimeType: "compose", ComposeFile: "compose.json", ContractProviders: []ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface, Operations: operations}}}
	raw, _ := json.Marshal(spec)
	var intent map[string]any
	json.Unmarshal(raw, &intent)
	resource := ResourceRequest{Consumer: "gopeed", ID: "downloads", Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Provider: "sample_files", Interface: fileaccess.Interface, Spec: intent}
	resources := []ResourceRequest{resource}
	if template != nil {
		mod.ManagedInstances = nil
		mod.RuntimeLimits = nil
		mod.FileAccess = nil
		mod.UserInstance = template
		mod.IdentityAppGroup = true
		resources = nil
	} else if multiHTTPFixture() {
		resources = append(resources, addGopeedMultiInstance(t, workspace, consumerCompose, &mod, resource))
		writeJSON(filepath.Join(consumerDir, "compose.json"), consumerCompose)
	}
	if bandwidthFixture() {
		configureBandwidthLimits(limits)
	}
	a := &app{workspace: workspace, base: base, artifactRoot: modules, env: env, envOwner: map[string]string{}, reg: map[string]Module{mod.Name: mod, provider.Name: provider}, resourceRequests: resources, resolvedBindings: map[string]map[string]string{"gopeed": {fileaccess.Contract: "sample_files", fileaccess.Contract + ".interface": fileaccess.Interface}}, compose: compose.CLI{Bin: []string{"/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "compose"}}, commandContext: t.Context()}
	defer func() {
		// Only this frozen project is cleaned, even after a failed assertion.
		_ = a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "down", "--timeout", "1")
		_ = a.runCompose(providerDir, provider.Name, provider.ComposeFile, env, "down", "--timeout", "1")
	}()
	if err := a.runCompose(providerDir, provider.Name, provider.ComposeFile, env, "up", "-d", "files"); err != nil {
		t.Fatal(err)
	}
	if adUIFixture() {
		waitGopeedADMember(t)
	}
	if template != nil {
		if err := validateInstanceController(mod, consumerDir); err != nil {
			t.Fatal("first controller", err)
		}
		if err := a.prepareInstanceController(mod); err != nil {
			t.Fatal("first registry", err)
		}
	} else {
		downloadConfig := map[string]any{"maxRunning": 2, "downloadDir": "/downloads"}
		if btSeedingFixture() || bandwidthFixture() {
			// The pinned native Merge replaces a non-nil protocolConfig map as a
			// whole. Retain its exact HTTP defaults when selecting fixture seed
			// behavior, or the real Flutter resolve request loses its HTTP config.
			// These are pinned test inputs, not administrator capacity defaults.
			downloadConfig["protocolConfig"] = map[string]any{
				"http": map[string]any{
					"userAgent":   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Safari/537.36",
					"connections": 16, "useServerCtime": false,
				},
				// The real user now chooses continuous seeding in the ANAS page.
				// Do not pre-enable it and mistake fixture configuration for consent.
				"bt": map[string]any{"seedKeep": bandwidthFixture(), "seedRatio": 1, "seedTime": 30,
					// Pin the v2 tracker catalog. Background subscriptions can otherwise
					// change the native protocol state during the whole-config comparison.
					"trackerSubscribeUrls": []string{}, "autoUpdateTrackers": false, "customTrackers": []string{}},
			}
			if btSeedingFixture() {
				downloadConfig["protocolConfig"].(map[string]any)["bt"].(map[string]any)["listenPort"] = btReceiverPort
			}
			// Eliminate unrelated optional automation from this focused idle test.
			downloadConfig["autoTorrent"] = map[string]any{"enable": false}
			downloadConfig["archive"] = map[string]any{"autoExtract": false}
		}
		config, _ := json.Marshal(map[string]any{"storageDir": "/state", "whiteDownloadDirs": []string{"/downloads"}, "apiToken": admissionToken, "downloadConfig": downloadConfig})
		applicationFiles := map[string]string{"applications/" + instanceID + "/config.json": string(config)}
		if multiHTTPFixture() {
			applicationFiles["applications/"+multiHTTPInstance+"/config.json"] = strings.Replace(string(config), admissionToken, multiHTTPToken, 1)
		}
		if applyHookRuntimeFiles(env["ANAS_MODULE_RUNTIME_STATE_PATH"], applicationFiles) != nil {
			t.Fatal("application configuration")
		}
		if err := a.prepareFileAccessModule(mod, modules); err != nil {
			t.Fatal("actual preparation", err)
		}
		if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "create", "--no-build", engineService); err != nil {
			t.Fatal(err)
		}
		if multiHTTPFixture() {
			if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "create", "--no-build", multiHTTPEngine); err != nil {
				t.Fatal(err)
			}
		}
	}
	startServices := []string{"up", "-d", "gateway", "source"}
	if httpMode {
		startServices = []string{"up", "-d", "source"}
	}
	if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, startServices...); err != nil {
		t.Fatal(err)
	}
	digest, err := normalizedModuleDigest(consumerDir, root)
	if err != nil {
		t.Fatal(err)
	}
	manifest := &deploymentManifest{APIVersion: deployment.FileAccessManifestAPIVersion, ID: dep, ModuleOrder: []string{"sample_files", "gopeed"}, Bindings: a.resolvedBindings, Resources: []deployment.Resource{{Consumer: resource.Consumer, ID: resource.ID, Contract: resource.Contract, ContractVersion: resource.ContractVersion, Provider: resource.Provider, Interface: resource.Interface, Spec: resource.Spec}}, Modules: map[string]deploymentModule{
		"gopeed":       {Name: "gopeed", RuntimeType: "compose", ComposeFile: "compose.json", ManagedInstances: mod.ManagedInstances, FileAccess: declaration, RuntimeLimits: limits, ArtifactDeployment: dep, RenderDigest: digest},
		"sample_files": {Name: "sample_files", RuntimeType: "compose", ComposeFile: "compose.json", Providers: provider.ContractProviders},
	}}
	if template != nil {
		manifest.APIVersion = deployment.UserInstanceManifestAPIVersion
		manifest.Resources = nil
		manifest.Modules["gopeed"] = deploymentModule{Name: "gopeed", RuntimeType: "compose", ComposeFile: "compose.json", UserInstance: template, ArtifactDeployment: dep, RenderDigest: digest}
		pm := manifest.Modules["sample_files"]
		pm.ArtifactDeployment = dep
		pm.RenderDigest, err = normalizedModuleDigest(providerDir, root)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Modules["sample_files"] = pm
		if err := deployment.ValidateFileAccessManifest(manifest); err != nil {
			t.Fatal(err)
		}
	} else {
		for _, r := range resources[1:] {
			manifest.Resources = append(manifest.Resources, deployment.Resource{Consumer: r.Consumer, ID: r.ID, Contract: r.Contract, ContractVersion: r.ContractVersion, Provider: r.Provider, Interface: r.Interface, Spec: r.Spec})
		}
	}
	if writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600) != nil || saveActiveState(base, &activeDeploymentState{ActiveDeployment: dep, RuntimeStatus: "running"}) != nil {
		t.Fatal("frozen deployment")
	}
	if err := sealDeployment(root); err != nil {
		t.Fatal("seal actual deployment inputs", err)
	}
	if template != nil {
		// This synthetic first deployment skips apply. Initialize the same
		// private lock as the workspace owner before root anasd opens it.
		unlock, err := acquireRuntimeLockModeContext(t.Context(), base, syscall.LOCK_EX)
		if err != nil {
			t.Fatal("initialize deployment lock", err)
		}
		unlock()
	}
	if err := hostaction.CheckHostActionClient(); err != nil {
		t.Fatal("installed root activation boundary", err)
	}
	jobsPath := filepath.Join(workspace, "jobs")
	store, err := consolejobs.Open(jobsPath, consolejobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	lease, err := consolejobs.AcquireExecutionLease(t.Context(), jobsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	journal, err := audit.Open(filepath.Join(workspace, "audit"))
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	workspaces := []string{"main"}
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		workspaces = append(workspaces, "restored")
	}
	queue, err := jobexecutor.NewHostActionService(jobexecutor.HostActionServiceOptions{RuntimeOnly: true, Store: store, Lease: lease, Release: hostaction.ReleaseIdentity{Version: buildinfo.Version, Commit: buildinfo.Commit}, Journal: journal, Workspaces: workspaces, Authorize: func(_ context.Context, actor, workspace string) error {
		if actor != "fixture-owner" || workspace != "main" {
			return hostaction.ErrDenied
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	owner, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- queue.Run(owner) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error("queue shutdown", err)
		}
	}()
	select {
	case <-queue.Ready():
	case <-t.Context().Done():
		t.Fatal("queue not ready")
	}
	currentMode := "normal"
	authorized := true
	released := 0
	guard := func(ctx context.Context, p hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error) {
		proof, err := queue.GuardRuntimeLimits(ctx, p)
		if err == nil && proof.Ready {
			released++
		}
		if err == nil && proof.Ready && currentMode == "grant-after-release" {
			authorized = false
		}
		return proof, err
	}
	service := NewWorkspaceManagedInstanceServiceWithGuard(workspace, "main", queue.CheckRuntimeLimits, guard)
	sequence := 0
	control := func(action, generation string) (application.ManagedInstanceResult, error) {
		sequence++
		result, err := service.ControlManagedInstance(t.Context(), application.ManagedInstanceCall{Request: application.ManagedInstanceRequest{Module: "gopeed", Instance: instanceID, DeploymentID: dep, Action: action, ExpectedGeneration: generation, RequestID: fmt.Sprintf("fixture-%d", sequence), TimeoutSeconds: 35}, Check: func(context.Context) error {
			if !authorized {
				return errors.New("fixture grant revoked")
			}
			return nil
		}, Record: func(_ context.Context, outcome string) error {
			if currentMode == "audit-after-release" && outcome == "observed" {
				return errors.New("private-audit-sentinel")
			}
			return nil
		}})
		if err != nil {
			var problem *application.Error
			if errors.As(err, &problem) {
				t.Logf("Core %s rejected code=%s", action, problem.Code)
			}
		}
		return result, err
	}
	var observed application.ManagedInstanceResult
	var parameters hostaction.RuntimeLimitsParameters
	if template == nil {
		observed, err = control("inspect", "")
		if err != nil || observed.State != "created" {
			loaded, _, _, loadErr := loadDeploymentApp(base, dep, a.compose)
			if loadErr == nil {
				loaded.commandContext = t.Context()
				lmod := loaded.reg["gopeed"]
				lenv := loaded.moduleEnv(lmod.SourceDir)
				project, _ := composeProjectName("gopeed", lenv)
				observation, observationErr := loaded.observeManagedContainer(t.Context(), lmod, lenv, project, engineService)
				t.Logf("loaded Core observation: %v; managed=%v guard=%v", observationErr, validateManagedCompose(lmod, lmod.SourceDir, lmod.ManagedInstances), validateRuntimeGuardCompose(lmod, lmod.SourceDir))
				hash, hashErr := loaded.outputCompose(lmod.SourceDir, lmod.Name, lmod.ComposeFile, lenv, "config", "--hash", engineService)
				t.Logf("fixture-only configuration hash readback: label=%q output=%q error=%v", observation.Labels["com.docker.compose.config-hash"], hash, hashErr)
			} else {
				t.Log("load diagnostic", loadErr)
			}
			t.Fatal("initial stopped instance", observed, err)
		}
		still := observed
		if !httpMode {
			// hostd requires the frozen deployment to be read-only, even before the first start.
			manifestPath := filepath.Join(root, "deployment.yml")
			if err := os.Chmod(manifestPath, 0600); err != nil {
				t.Fatal(err)
			}
			_, err = control("start", observed.Generation)
			if restoreErr := os.Chmod(manifestPath, 0400); restoreErr != nil {
				t.Fatal(restoreErr)
			}
			var problem *application.Error
			if !errors.As(err, &problem) || problem.Code != "managed_instance_limits_unavailable" {
				t.Fatal("writable deployment was not rejected by hostd", err)
			}
			still, err = control("inspect", "")
			if err != nil || still.State != "created" || still.Generation != observed.Generation {
				t.Fatal("failed preflight changed engine", still, err)
			}
		}
		limitDigest, _ := limits.Digest()
		parameters = hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: dep, Module: "gopeed", Instance: instanceID, Generation: still.Generation, LimitsDigest: limitDigest}
		if !applyPublishFixture() {
			queued, err := queue.InvokeRuntimeLimits(t.Context(), "fixture-owner", "main", hostaction.ActionRuntimePrepare, parameters, "fixture-prepare")
			if err != nil {
				t.Fatal("enqueue preparation", err)
			}
			waitAdmissionJob(t, store, queued.Job.ID, true)
			t.Log("REAL_ADMIN_PREREQUISITES_VERIFIED")
		}
	}
	if httpMode {
		if os.WriteFile(filepath.Join(workspace, "http-prepared"), []byte("controller-prepared\n"), 0600) != nil {
			t.Fatal("ready marker")
		}
		deadline := time.Now().Add(450 * time.Second)
		if adUIFixture() {
			deadline = time.Now().Add(700 * time.Second)
			if os.Getenv("ANAS_RELEASE_RENAME") == "1" {
				deadline = time.Now().Add(2000 * time.Second)
			}
			if hermesFixture() {
				deadline = time.Now().Add(1450 * time.Second)
			}
		}
		for {
			if _, err := os.Stat(filepath.Join(workspace, "http-service-ready")); err == nil {
				break
			}
			if time.Now().After(deadline) || t.Context().Err() != nil {
				t.Fatal("service owner deadline")
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "up", "-d", "gateway"); err != nil {
			t.Fatal(err)
		}
		prepareSequence := 0
		policyState := limitsPolicyCheckpointState{}
		applySequence := 0
		publication := gopeedPublishCheckpoint{}
		for {
			if _, err := os.Stat(filepath.Join(workspace, "http-finished")); err == nil {
				break
			}
			if applyPublishFixture() {
				serviceGopeedPublication(t, workspace, &publication, queue)
			} else if applyPreflightFixture() {
				serviceGopeedApplyPreflight(t, workspace, &applySequence)
			} else if limitsPolicyFixture() {
				serviceLimitsPolicyStep(t, workspace, a, &policyState, queue, store, parameters, limits.Clone())
			} else if limitsRecoveryFixture() {
				serviceLimitsRecoveryPrepare(t, workspace, &prepareSequence, queue, store, parameters, func() (string, error) {
					current, err := control("inspect", "")
					return current.Generation, err
				})
			}
			if time.Now().After(deadline) || t.Context().Err() != nil {
				t.Fatal("HTTP owner deadline")
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Println("REAL_CORE_JOB_HOSTD_GOPEED_ADMISSION_VERIFIED")
		return
	}

	bystanders := map[string]string{}
	for _, entry := range []struct{ module, service string }{{"sample_files", "files"}, {"gopeed", "gateway"}, {"gopeed", "source"}} {
		module := a.reg[entry.module]
		project, _ := composeProjectName(entry.module, env)
		container, err := a.observeManagedContainer(t.Context(), module, env, project, entry.service)
		if err != nil || container.State != "running" {
			t.Fatal("bystander baseline", entry, err)
		}
		bystanders[entry.module+"/"+entry.service] = container.generation()
	}
	var taskID string
	for attempt := 0; attempt < 2; attempt++ {
		observed, err = control("inspect", "")
		if err != nil {
			t.Fatal(err)
		}
		started, err := control("start", observed.Generation)
		if err != nil || !started.LimitsReady || started.State != "running" {
			t.Fatal("real hostd startup", started, err)
		}
		if attempt == 0 {
			live := parameters
			live.Generation = started.Generation
			// An earlier generation cannot prepare the newly started engine.
			job, err := queue.InvokeRuntimeLimits(t.Context(), "fixture-owner", "main", hostaction.ActionRuntimePrepare, parameters, "stale-generation")
			if err != nil {
				t.Fatal(err)
			}
			waitAdmissionJob(t, store, job.Job.ID, false)
			job, err = queue.InvokeRuntimeLimits(t.Context(), "fixture-owner", "main", hostaction.ActionRuntimePrepare, live, "live-generation")
			if err != nil {
				t.Fatal(err)
			}
			waitAdmissionJob(t, store, job.Job.ID, true)
			proof, err := queue.CheckRuntimeLimits(t.Context(), live)
			if err != nil || !proof.Ready {
				t.Fatal("live preparation changed working limits", proof, err)
			}
			t.Log("REAL_STALE_PREPARE_REFUSED_LIVE_READY")
		}
		taskID = admissionAPI(t, filepath.Join(ipc, "api.sock"), taskID)
		stopped, err := control("stop", started.Generation)
		if err != nil || stopped.State != "exited" {
			t.Fatal("explicit stop", stopped, err)
		}
		t.Logf("REAL_CORE_HOSTD_GENERATION %d task=%s", attempt, taskID)
	}
	for _, mode := range []string{"low-space", "unsupported-quota"} {
		before, err := control("inspect", "")
		if err != nil {
			t.Fatal(err)
		}
		previousWatermark := limits.MinFreeBytes
		previousLimit := limits.Instances[instanceID]
		if mode == "low-space" {
			limits.MinFreeBytes = 1 << 62
		} else {
			v := previousLimit
			v.QuotaBytes = 1 << 20
			limits.Instances[instanceID] = v
		}
		if writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0400) != nil {
			t.Fatal("test policy")
		}
		_, rejected := control("start", before.Generation)
		limits.MinFreeBytes = previousWatermark
		limits.Instances[instanceID] = previousLimit
		if writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0400) != nil {
			t.Fatal("restore test policy")
		}
		var problem *application.Error
		if !errors.As(rejected, &problem) || problem.Code != "managed_instance_limits_unavailable" {
			t.Fatal("unsafe policy admitted", mode, rejected)
		}
		after, err := control("inspect", "")
		if err != nil || after.State != "exited" || after.Generation != before.Generation {
			t.Fatal("rejected preflight started engine", mode, after, err)
		}
		t.Log("REAL_POLICY_REFUSED_WITHOUT_START", mode)
	}
	for _, mode := range []string{"audit-after-release", "grant-after-release"} {
		currentMode = "normal"
		authorized = true
		before, err := control("inspect", "")
		if err != nil {
			t.Fatal(err)
		}
		currentMode = mode
		previousReleases := released
		_, err = control("start", before.Generation)
		if err == nil || strings.Contains(err.Error(), "private-audit-sentinel") || released != previousReleases+1 {
			t.Fatal("failed admission published a route", mode, err)
		}
		currentMode = "normal"
		authorized = true
		stopped, err := control("inspect", "")
		if err != nil || stopped.State != "exited" || stopped.LimitsReady {
			t.Fatal("failed startup left engine active", mode, stopped, err)
		}
		t.Log("REAL_FAILED_RELEASE_STOP_CONFIRMED", mode)
	}
	// Stop cleanup never targets the provider, source, or controller service.
	for _, entry := range []struct{ module, service string }{{"sample_files", "files"}, {"gopeed", "gateway"}, {"gopeed", "source"}} {
		module := a.reg[entry.module]
		project, _ := composeProjectName(entry.module, env)
		container, err := a.observeManagedContainer(t.Context(), module, env, project, entry.service)
		if err != nil || container.State != "running" || container.generation() != bystanders[entry.module+"/"+entry.service] {
			t.Fatal("cleanup affected another service", entry.service, err)
		}
	}
	fmt.Println("REAL_CORE_JOB_HOSTD_GOPEED_ADMISSION_VERIFIED")
}

func waitAdmissionJob(t *testing.T, store *consolejobs.Store, id string, success bool) {
	t.Helper()
	deadline := time.Now().Add(65 * time.Second)
	for {
		job, err := store.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == consolejobs.StatusSucceeded {
			if !success {
				t.Fatal("unsafe preparation unexpectedly succeeded")
			}
			return
		}
		if job.Status != consolejobs.StatusQueued && job.Status != consolejobs.StatusRunning {
			if !success && job.Status == consolejobs.StatusFailed && job.Error != nil && job.Error.Code == "runtime_limits_failed" {
				return
			}
			t.Fatalf("real host action failed: status=%s error=%+v", job.Status, job.Error)
		}
		if time.Now().After(deadline) {
			t.Fatal("host action did not terminate")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func admissionContent() []byte {
	return bytes.Repeat([]byte("Gopeed real Core job hostd admission\n"), 4096)
}

func TestGopeedAdmissionHTTPSource(t *testing.T) {
	if os.Args[0] == "/fixture-test" && os.Getenv("ANAS_GOPEED_TLS_SOURCE") == "1" {
		fixedTLSRelay(t, "11.254.92.2:19443", "11.254.92.1:19443")
	}
	if os.Args[0] != "/fixture-test" {
		return
	}
	if bandwidthFixture() {
		serveBandwidthFixture(t)
		return
	}
	listener, err := net.Listen("tcp", "0.0.0.0:18080")
	if err != nil {
		t.Fatal(err)
	}
	partialHandler := partialSourceHandler("/partial-source")
	var btSource *btFixtureSource
	if btRecoveryFixture() || btSeedingFixture() {
		btSource = startFixtureBTPeer(t)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mixed-http.bin" {
			http.ServeContent(w, r, "mixed-http.bin", time.Unix(1, 0), bytes.NewReader(bytes.Repeat([]byte("HTTP"), btFixtureSize/4)))
			return
		}
		if r.URL.Path == "/logout.zip" {
			http.ServeContent(w, r, "logout.zip", time.Unix(1, 0), archiveSource{bytes.NewReader(logoutArchive(t))})
			return
		}
		if r.URL.Path == "/queue.bin" {
			switch r.URL.Query().Get("item") {
			case "restore-limit-0.bin":
				fmt.Println("LIMIT_REQUEST_0")
			case "restore-limit-1.bin":
				fmt.Println("LIMIT_REQUEST_1")
			}
			http.ServeContent(w, r, "queue.bin", time.Unix(1, 0), &selectiveContent{size: queueContentSize, observer: true})
			return
		}
		if r.URL.Path == "/selective-live.bin" {
			http.ServeContent(w, r, "selective-live.bin", time.Unix(1, 0), &selectiveContent{size: selectiveContentSize, observer: r.URL.Query().Get("observer") == "1"})
			return
		}
		if btSource != nil && r.URL.Path == "/bt/announce" {
			btSource.tracker(w, r)
			return
		}
		if r.URL.Path == "/partial-active.bin" || r.URL.Path == "/partial-paused.bin" {
			partialHandler.ServeHTTP(w, r)
			return
		}
		http.ServeContent(w, r, "admission.bin", time.Unix(1, 0), bytes.NewReader(admissionContent()))
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}
	if err := server.Serve(listener); err != nil {
		t.Fatal(err)
	}
}

func admissionAPI(t *testing.T, socket, task string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	call := func(method, path string, body []byte) (json.RawMessage, error) {
		req, _ := http.NewRequestWithContext(ctx, method, "http://fixture/api/v1/"+path, bytes.NewReader(body))
		req.Header.Set("X-Api-Token", admissionToken)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
		if err != nil || res.StatusCode != 200 || len(raw) > 65536 {
			return nil, errors.New("API response unavailable")
		}
		var value struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &value) != nil || value.Code != 0 {
			return nil, errors.New("API rejected request")
		}
		return value.Data, nil
	}
	for {
		if _, err := call("GET", "info", nil); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("API not ready")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if task == "" {
		raw, err := call("POST", "tasks", []byte(`{"req":{"url":"http://11.254.91.2:18080/admission.bin"},"opts":{"name":"admission.bin","path":"/downloads"}}`))
		if err != nil || json.Unmarshal(raw, &task) != nil || task == "" {
			t.Fatal("create real download", err)
		}
	}
	for {
		raw, err := call("GET", "tasks/"+task, nil)
		if err != nil {
			t.Fatal(err)
		}
		var state struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if json.Unmarshal(raw, &state) != nil {
			t.Fatal("task state")
		}
		if state.Status == "done" {
			return task
		}
		if state.Status == "error" || ctx.Err() != nil {
			t.Fatal("download failed", state.Status, state.Error)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func gopeedFixtureData() string {
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		return "userdata/samba_fs"
	}
	return "userdata/sample_files"
}
func gopeedFixtureClaims() string {
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		return "data/samba_fs/var/anas-file-access"
	}
	return "provider-state"
}
