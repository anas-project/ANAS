//go:build linux

package hostaction

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

type fileRuntimeFixture struct {
	workspace, source, receipt string
	set                        fileaccess.RuntimeSet
	manifest                   deployment.Manifest
	container                  runtimeContainer
	parameters                 RuntimeLimitsParameters
}

func currentFileRuntimeFixture(t *testing.T) *fileRuntimeFixture {
	t.Helper()
	if os.Geteuid() != 0 || os.Getenv("ANAS_FILEACCESS_APP_TEST_ROOT") != "/fixture" {
		t.Skip("explicit disposable Linux VM required")
	}
	var fs unix.Statfs_t
	if unix.Statfs("/fixture", &fs) != nil || fs.Type != unix.TMPFS_MAGIC {
		t.Fatal("private RAM fixture required")
	}
	workspace, err := os.MkdirTemp("/fixture", "current-runtime-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(workspace) })
	f := &fileRuntimeFixture{workspace: workspace}
	f.source = filepath.Join(workspace, "userdata/files/Home/alice/Downloads")
	if err := os.MkdirAll(f.source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(f.source, 20001, 20000); err != nil {
		t.Fatal(err)
	}
	spec := fileaccess.Spec{Actor: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Scope: "personal", Purpose: "downloads", Access: "read_write", Service: "engine", Target: "/downloads", DeletionPolicy: "retain"}
	digest, _ := spec.Digest()
	request, err := fileaccess.NewRequest(fileaccess.Context{DeploymentID: "dep-current", Consumer: "sample_app", ResourceID: "downloads", Provider: "sample_files", BindingVersion: digest}, spec)
	if err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if unix.Stat(f.source, &st) != nil {
		t.Fatal("stat source")
	}
	permission := []byte(`{"uid":20001,"gid":20000,"mode":448,"access_acl":null,"default_acl":null}`)
	result := fileaccess.Result{APIVersion: fileaccess.APIVersion, Stage: fileaccess.StagePrepared, SpecDigest: digest, Context: request.Context, Identity: fileaccess.Identity{Anchor: spec.Actor, Authority: "domain-1", Principal: "person-1", UID: 20001, GID: 20000, Groups: []uint32{20000, 20002}}, Mapping: fileaccess.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"}, Binding: &fileaccess.Binding{Source: f.source, Device: uint64(st.Dev), Inode: st.Ino, ACLProfile: "posix_basic", ACLDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(permission))}}
	f.set = fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: request.Context.DeploymentID, Consumer: request.Context.Consumer, Service: spec.Service, ControllerUID: 1000, Bindings: []fileaccess.RuntimeBinding{{Request: request, Result: result}}}
	instance := fileaccess.InstanceRequest{ID: "u-person", Service: "engine", IPCTargets: []string{"/run/app", "/run/anas/guard"}, Resources: []fileaccess.ResourceIntent{{ID: "downloads", Spec: spec}}}
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 1, Instances: map[string]deployment.InstanceLimits{instance.ID: {Service: instance.Service, FileTarget: "/downloads", QuotaBytes: 0}}}
	mod := deployment.Module{Name: "sample_app", RuntimeType: "compose", ManagedInstances: &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "controller", Instances: map[string]string{instance.ID: instance.Service}}, FileAccess: &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{instance}}, RuntimeLimits: limits}
	f.manifest = deployment.Manifest{APIVersion: deployment.FileAccessManifestAPIVersion, ID: "dep-current", Modules: map[string]deployment.Module{"sample_app": mod, "sample_files": {Name: "sample_files", Providers: []deployment.ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface}}}}, Bindings: map[string]map[string]string{"sample_app": {fileaccess.Contract: "sample_files", fileaccess.Contract + ".interface": fileaccess.Interface}}, Resources: []deployment.Resource{{Consumer: "sample_app", ID: "downloads", Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Provider: "sample_files", Interface: fileaccess.Interface, Spec: map[string]any{"actor": spec.Actor, "scope": spec.Scope, "purpose": spec.Purpose, "access": spec.Access, "service": spec.Service, "target": spec.Target, "deletion_policy": spec.DeletionPolicy}}}}
	write := func(name string, body []byte) {
		t.Helper()
		if os.MkdirAll(filepath.Dir(name), 0700) != nil || os.WriteFile(name, body, 0600) != nil || os.Chown(name, 1000, 1000) != nil {
			t.Fatal("private fixture write")
		}
		if strings.HasPrefix(name, filepath.Join(workspace, ".anas/deployments")+string(os.PathSeparator)) {
			if err := os.Chmod(name, 0400); err != nil {
				t.Fatal("seal fixture artifact", err)
			}
		}
	}
	manifest, _ := yaml.Marshal(f.manifest)
	write(filepath.Join(workspace, ".anas/deployments/dep-current/deployment.yml"), manifest)
	active, _ := yaml.Marshal(deployment.ActiveState{APIVersion: deployment.StateAPIVersion, ActiveDeployment: "dep-current", RuntimeStatus: "running"})
	write(filepath.Join(workspace, ".anas/state/active.yml"), active)
	write(filepath.Join(workspace, ".anas/state/lock"), nil)
	working := filepath.Join(workspace, ".anas/deployments/dep-current/modules/sample_app")
	write(filepath.Join(working, ".env"), []byte("USER_DATA_PATH="+filepath.Join(workspace, "userdata")+"\nCONTAINER_PREFIX=fixture_\n"))
	if os.Chown(workspace, 1000, 1000) != nil {
		t.Fatal("workspace owner")
	}
	f.receipt = filepath.Join(workspace, "data/sample_app/configs/u-person/runtime-binding.json")
	write(f.receipt, nil)
	f.writeReceipt(t)
	c := runtimeContainer{ID: strings.Repeat("c", 64)}
	c.Config.Labels = map[string]string{"com.docker.compose.project": "fixture_sample_app", "com.docker.compose.service": "engine", "com.docker.compose.project.working_dir": working}
	c.Config.User = "20001:20000"
	c.Config.Entrypoint = []string{"/file-access-guard", "/engine-guard"}
	c.Config.Cmd = []string{}
	c.Config.Healthcheck.Test = []string{"NONE"}
	c.HostConfig.CapDrop = []string{"ALL"}
	c.HostConfig.SecurityOpt = []string{"no-new-privileges:true"}
	c.HostConfig.GroupAdd = []string{"20002"}
	c.HostConfig.ReadonlyRootfs = true
	c.HostConfig.RestartPolicy.Name = "no"
	c.HostConfig.NetworkMode = "private"
	c.State.Status = "created"
	c.State.StartedAt = "0001-01-01T00:00:00Z"
	for target, source := range map[string]string{"/downloads": f.source, "/state": filepath.Join(workspace, "data/sample_app/instances/u-person"), "/run/anas/file-access": filepath.Dir(f.receipt), "/run/app": filepath.Join(workspace, ".anas/runtime-state/shared/sample_app/communications/u-person"), "/run/anas/guard": filepath.Join(workspace, ".anas/runtime-state/shared/sample_app/communications/u-person")} {
		c.Mounts = append(c.Mounts, struct {
			Type, Source, Destination string
			RW                        bool
		}{"bind", source, target, target != "/run/anas/file-access"})
	}
	f.container = c
	limitsDigest, _ := limits.Digest()
	f.parameters = RuntimeLimitsParameters{Schema: RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-current", Module: "sample_app", Instance: "u-person", Generation: fmt.Sprintf("%x", sha256.Sum256([]byte(c.ID+"\x00"+c.State.StartedAt))), LimitsDigest: limitsDigest}
	oldConfig, oldContainer := runtimeServiceConfig, observeRuntimeContainer
	t.Cleanup(func() { runtimeServiceConfig, observeRuntimeContainer = oldConfig, oldContainer })
	runtimeServiceConfig = func() (consoleconfig.Config, error) {
		return consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "main", Path: workspace, RuntimeFileAccessRoot: filepath.Join(workspace, "userdata")}}}, nil
	}
	observeRuntimeContainer = func(_ context.Context, project, service string) (runtimeContainer, error) {
		if project != "fixture_sample_app" || service != "engine" {
			return runtimeContainer{}, ErrDenied
		}
		return f.container, nil
	}
	return f
}

func (f *fileRuntimeFixture) writeReceipt(t *testing.T) {
	t.Helper()
	body, err := json.Marshal(f.set)
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(f.receipt, body, 0600) != nil || os.Chown(f.receipt, 0, 0) != nil {
		t.Fatal("receipt fixture")
	}
	acl := make([]byte, 4)
	binary.LittleEndian.PutUint32(acl, 2)
	for _, e := range [][3]uint32{{1, 6, ^uint32(0)}, {2, 4, 1000}, {2, 4, 20001}, {4, 0, ^uint32(0)}, {16, 4, ^uint32(0)}, {32, 0, ^uint32(0)}} {
		var b [8]byte
		binary.LittleEndian.PutUint16(b[:2], uint16(e[0]))
		binary.LittleEndian.PutUint16(b[2:4], uint16(e[1]))
		binary.LittleEndian.PutUint32(b[4:], e[2])
		acl = append(acl, b[:]...)
	}
	if unix.Setxattr(f.receipt, "system.posix_acl_access", acl, 0) != nil {
		t.Fatal("receipt read-only ACL")
	}
}

// TEST_CASES: FILEACCESS-T-020
func TestHostRuntimeCurrentFilesUseDistinctIdentity(t *testing.T) {
	f := currentFileRuntimeFixture(t)
	scope, err := openRuntimeScope(t.Context(), f.parameters)
	if err != nil {
		t.Fatal("current file binding rejected", err)
	}
	defer scope.root.Close()
	if scope.uid != 1000 || scope.engineUID() != 20001 || scope.fileBinding.Result.Binding.Source != f.source {
		t.Fatal("identity replaced with controller or legacy source")
	}
	if err := scope.containers(t.Context(), f.parameters, true); err != nil {
		t.Fatal("prepared current container rejected", err)
	}
	r, err := executeLocalRuntimeLimits(t.Context(), ActionRuntimeLimitsCheck, f.parameters)
	if err != nil || !r.QuotaVerified || !r.SpaceKnown || !r.SpaceVerified || r.Ready {
		t.Fatal("explicit unlimited file proof", r, err)
	}
	before, _ := os.ReadFile(f.receipt)
	r, err = executeLocalRuntimeLimits(t.Context(), ActionRuntimeQuotaApply, f.parameters)
	if err != nil || !r.QuotaVerified {
		t.Fatal("explicit zero changed directory", r, err)
	}
	after, _ := os.ReadFile(f.receipt)
	if string(before) != string(after) {
		t.Fatal("quota inspection rewrote ownership")
	}
	if _, err := os.Stat(filepath.Join(f.workspace, "userdata/private")); !os.IsNotExist(err) {
		t.Fatal("legacy private tree created")
	}
	// Even a trusted declaration cannot invent an unsupported positive cap.
	m := f.manifest.Modules["sample_app"]
	v := m.RuntimeLimits.Instances["u-person"]
	v.QuotaBytes = 8192
	m.RuntimeLimits.Instances["u-person"] = v
	f.manifest.Modules["sample_app"] = m
	body, _ := yaml.Marshal(f.manifest)
	if os.WriteFile(filepath.Join(f.workspace, ".anas/deployments/dep-current/deployment.yml"), body, 0600) != nil {
		t.Fatal("updated fixture")
	}
	f.parameters.LimitsDigest, _ = m.RuntimeLimits.Digest()
	if _, err := executeLocalRuntimeLimits(t.Context(), ActionRuntimeQuotaApply, f.parameters); err != runtimequota.ErrUnsupported {
		t.Fatal("unsupported cap did not fail explicitly", err)
	}
}

// TEST_CASES: FILEACCESS-T-020
func TestHostRuntimeCurrentFilesRejectChangedAuthority(t *testing.T) {
	for _, mode := range []string{"old-version", "wrong-controller", "wrong-actor", "foreign-provider", "stale-deployment", "receipt-link", "directory-replaced", "widened-permissions", "registration-removed"} {
		t.Run(mode, func(t *testing.T) {
			f := currentFileRuntimeFixture(t)
			switch mode {
			case "old-version":
				f.manifest.APIVersion = "anas.deployment/v4"
				body, _ := yaml.Marshal(f.manifest)
				os.WriteFile(filepath.Join(f.workspace, ".anas/deployments/dep-current/deployment.yml"), body, 0600)
			case "wrong-controller":
				f.set.ControllerUID = 20001
				f.writeReceipt(t)
			case "wrong-actor":
				f.set.Bindings[0].Result.Identity.Anchor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
				f.writeReceipt(t)
			case "foreign-provider":
				f.set.Bindings[0].Request.Context.Provider = "foreign"
				f.set.Bindings[0].Result.Context.Provider = "foreign"
				f.writeReceipt(t)
			case "stale-deployment":
				f.set.DeploymentID = "dep-stale"
				f.writeReceipt(t)
			case "receipt-link":
				os.Rename(f.receipt, f.receipt+".real")
				os.Symlink(f.receipt+".real", f.receipt)
			case "directory-replaced":
				os.Rename(f.source, f.source+".retained")
				os.Mkdir(f.source, 0700)
				os.Chown(f.source, 20001, 20000)
			case "widened-permissions":
				os.Chmod(f.source, 0755)
			case "registration-removed":
				runtimeServiceConfig = func() (consoleconfig.Config, error) {
					return consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "main", Path: f.workspace}}}, nil
				}
			}
			if s, err := openRuntimeScope(t.Context(), f.parameters); err == nil {
				s.root.Close()
				t.Fatal("changed authority accepted")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-020
func TestHostRuntimeCurrentFilesRejectContainerEscapes(t *testing.T) {
	f := currentFileRuntimeFixture(t)
	s, err := openRuntimeScope(t.Context(), f.parameters)
	if err != nil {
		t.Fatal(err)
	}
	defer s.root.Close()
	original, _ := json.Marshal(f.container)
	changes := map[string]func(*runtimeContainer){
		"controller-uid": func(c *runtimeContainer) { c.Config.User = "1000:1000" },
		"extra-group":    func(c *runtimeContainer) { c.HostConfig.GroupAdd = append(c.HostConfig.GroupAdd, "0") },
		"missing-group":  func(c *runtimeContainer) { c.HostConfig.GroupAdd = nil },
		"wrong-entry":    func(c *runtimeContainer) { c.Config.Entrypoint = []string{"/engine-guard"} },
		"writable-config": func(c *runtimeContainer) {
			for i := range c.Mounts {
				if c.Mounts[i].Destination == "/run/anas/file-access" {
					c.Mounts[i].RW = true
				}
			}
		},
		"wrong-source": func(c *runtimeContainer) {
			for i := range c.Mounts {
				if c.Mounts[i].Destination == "/downloads" {
					c.Mounts[i].Source = "/etc"
				}
			}
		},
		"extra-mount": func(c *runtimeContainer) {
			m := c.Mounts[0]
			m.Source = "/etc"
			m.Destination = "/escape"
			c.Mounts = append(c.Mounts, m)
		},
		"missing-mount":    func(c *runtimeContainer) { c.Mounts = c.Mounts[:len(c.Mounts)-1] },
		"rootfs-writable":  func(c *runtimeContainer) { c.HostConfig.ReadonlyRootfs = false },
		"missing-nnp":      func(c *runtimeContainer) { c.HostConfig.SecurityOpt = nil },
		"healthcheck":      func(c *runtimeContainer) { c.Config.Healthcheck.Test = []string{"CMD", "/gopeed"} },
		"stale-generation": func(c *runtimeContainer) { c.State.StartedAt = "2026-11-08T00:00:00Z" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			json.Unmarshal(original, &f.container)
			change(&f.container)
			changed, _ := json.Marshal(f.container)
			if string(changed) == string(original) {
				t.Fatal("inactive counterexample")
			}
			if s.containers(t.Context(), f.parameters, true) == nil {
				t.Fatal("unsafe actual container accepted")
			}
		})
	}
}
