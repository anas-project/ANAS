//go:build linux

package hostaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/dotenv"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
	"github.com/anas-project/ANAS/internal/runtimelimits"
	"github.com/anas-project/ANAS/internal/runtimequota"
	"github.com/anas-project/ANAS/internal/userinstance"
	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

var runtimeServiceConfig = func() (consoleconfig.Config, error) { return consoleconfig.LoadService("/etc/anas/anasd.yml") }

type runtimeScope struct {
	engineOrigin        *userinstance.EngineOrigin
	registration        []byte
	anchor              string
	root                *os.Root
	workspace           string
	uid                 uint32
	active              []byte
	manifest            []byte
	module              deployment.Module
	limit               deployment.InstanceLimits
	fileSet             fileaccess.RuntimeSet
	fileInstance        fileaccess.InstanceRequest
	fileBinding         fileaccess.RuntimeBinding
	fileRoot            string
	artifact            string
	receiptPath         string
	project, workingDir string
	envPath             string
	envBody             []byte
	lock                *os.File
	peer                *Peer
	guard               func() error
}

// read pins both the opened file and its current directory entry; OpenRoot
// additionally prevents an artifact symlink from escaping the registered tree.
func (s *runtimeScope) read(path string, max int64, mode os.FileMode) ([]byte, error) {
	// Mutable state and sealed artifacts have distinct authority. Do not
	// chmod a deployment back to writable just to satisfy this reader.
	if mode != 0400 && mode != 0600 {
		return nil, ErrUnavailable
	}
	f, err := s.root.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer f.Close()
	st, err := f.Stat()
	named, namedErr := s.root.Lstat(path)
	if err != nil || namedErr != nil || !st.Mode().IsRegular() || st.Mode().Perm() != mode || !os.SameFile(st, named) {
		return nil, ErrUnavailable
	}
	var kernel unix.Stat_t
	if unix.Fstat(int(f.Fd()), &kernel) != nil || kernel.Uid != s.uid || kernel.Mode&07777 != uint32(mode) || kernel.Nlink != 1 || kernel.Size < 0 || kernel.Size > max {
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(raw)) > max {
		return nil, ErrUnavailable
	}
	return raw, nil
}

func openRuntimeScope(ctx context.Context, p RuntimeLimitsParameters) (*runtimeScope, error) {
	if ctx == nil || ctx.Err() != nil || os.Geteuid() != 0 {
		return nil, ErrUnavailable
	}
	config, err := runtimeServiceConfig()
	if err != nil || !config.HostActions {
		return nil, ErrDenied
	}
	workspace := ""
	for _, w := range config.Workspaces {
		if w.ID == p.WorkspaceID {
			if workspace != "" {
				return nil, ErrDenied
			}
			workspace = w.Path
		}
	}
	if workspace == "" || !filepath.IsAbs(workspace) || filepath.Clean(workspace) != workspace {
		return nil, ErrDenied
	}
	canonical, err := filepath.EvalSymlinks(workspace)
	if err != nil || canonical != workspace {
		return nil, ErrDenied
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, ErrUnavailable
	}
	s := &runtimeScope{root: root, workspace: workspace}
	keep := false
	defer func() {
		if !keep {
			root.Close()
		}
	}()
	workspaceFD, err := root.Open(".")
	if err != nil {
		return nil, ErrDenied
	}
	defer workspaceFD.Close()
	var st unix.Stat_t
	if unix.Fstat(int(workspaceFD.Fd()), &st) != nil || st.Mode&0022 != 0 {
		return nil, ErrDenied
	}
	s.uid = st.Uid
	if peer, ok := ctx.Value(runtimePeerContextKey{}).(Peer); ok {
		if s.uid != peer.uid {
			return nil, ErrDenied
		}
		s.peer = &peer
	}
	if check, ok := ctx.Value(runtimeGuardContextKey{}).(func() error); ok {
		s.guard = check
		if check() != nil {
			return nil, ErrDenied
		}
	}
	s.active, err = s.read(".anas/state/active.yml", 64<<10, 0600)
	var active deployment.ActiveState
	if err != nil || yaml.Unmarshal(s.active, &active) != nil || active.APIVersion != deployment.StateAPIVersion || active.ActiveDeployment != p.DeploymentID || active.Transaction != "" {
		return nil, ErrDenied
	}
	s.manifest, err = s.read(filepath.Join(".anas/deployments", p.DeploymentID, "deployment.yml"), 4<<20, 0400)
	var manifest deployment.Manifest
	if err != nil || yaml.Unmarshal(s.manifest, &manifest) != nil || (manifest.APIVersion != deployment.FileAccessManifestAPIVersion && manifest.APIVersion != deployment.SelectiveManagedManifestAPIVersion && manifest.APIVersion != deployment.UserInstanceManifestAPIVersion) || deployment.ValidateFileAccessManifest(&manifest) != nil || manifest.ID != p.DeploymentID {
		return nil, ErrDenied
	}
	m, exists := manifest.Modules[p.Module]
	if !exists || m.Name != p.Module || m.RuntimeType != "compose" {
		return nil, ErrDenied
	}
	if m.UserInstance != nil {
		if active.RuntimeStatus != "running" || s.bindRegisteredEngine(&m, p) != nil {
			return nil, ErrDenied
		}
	} else {
		if m.ManagedInstances.Validate() != nil || m.FileAccess.Validate() != nil || m.RuntimeLimits.Validate() != nil {
			return nil, ErrDenied
		}
		for _, instance := range m.FileAccess.Instances {
			if instance.ID == p.Instance {
				s.fileInstance = instance
			}
		}
	}
	digest, err := m.RuntimeLimits.Digest()
	limit, exists := m.RuntimeLimits.Instances[p.Instance]
	if err != nil || digest != p.LimitsDigest || !exists || m.ManagedInstances.Instances[p.Instance] != limit.Service || len(m.RuntimeLimits.Instances) != len(m.ManagedInstances.Instances) {
		return nil, ErrDenied
	}
	s.module, s.limit = m, limit
	if s.fileInstance.Service != limit.Service {
		return nil, ErrDenied
	}
	artifact := m.ArtifactDeployment
	if artifact == "" {
		artifact = manifest.ID
	}
	if !runtimeDeploymentID.MatchString(artifact) {
		return nil, ErrDenied
	}
	s.artifact = artifact
	origin := m.InstanceOrigin(manifest.ID, p.Instance)
	if !runtimeDeploymentID.MatchString(origin.Artifact) || !runtimeDeploymentID.MatchString(origin.Deployment) {
		return nil, ErrDenied
	}
	s.workingDir = filepath.Join(workspace, ".anas/deployments", origin.Artifact, "modules", p.Module)
	envRaw, err := s.read(filepath.Join(".anas/deployments", artifact, "modules", p.Module, ".env"), 2<<20, 0400)
	if err != nil {
		return nil, err
	}
	s.envPath = filepath.Join(".anas/deployments", artifact, "modules", p.Module, ".env")
	s.envBody = bytes.Clone(envRaw)
	env := map[string]string{}
	for _, line := range strings.Split(string(envRaw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, raw, ok := strings.Cut(line, "=")
		if !ok {
			return nil, ErrDenied
		}
		value, err := dotenv.Unquote(raw)
		if err != nil {
			return nil, ErrDenied
		}
		if _, exists := env[key]; exists {
			return nil, ErrDenied
		}
		env[key] = value
	}
	s.fileRoot = env["USER_DATA_PATH"]
	if s.fileRoot != filepath.Join(workspace, "userdata") || s.uid == 0 {
		return nil, ErrDenied
	}
	s.receiptPath = filepath.Join(s.instanceRoot(p), "configs", p.Instance, "runtime-binding.json")
	s.fileSet, err = fileaccess.ReadRuntimeConfiguration(s.receiptPath)
	if err != nil {
		return nil, ErrDenied
	}
	if m.UserInstance != nil {
		if userinstance.VerifyFileReceipt(&manifest, p.Module, s.anchor, p.Instance, s.uid, s.fileSet) != nil || s.engineUID() == s.uid {
			return nil, ErrDenied
		}
	} else if deployment.ValidateRuntimeFileSet(&manifest, p.Module, p.Instance, s.fileSet, s.uid) != nil {
		return nil, ErrDenied
	}
	for _, binding := range s.fileSet.Bindings {
		if fileaccess.ValidateSourcePath(binding.Result.Binding.Source, s.fileRoot) != nil {
			return nil, ErrDenied
		}
		if binding.Request.Spec.Target == limit.FileTarget && binding.Request.Spec.Scope == "personal" && binding.Request.Spec.Access == "read_write" {
			s.fileBinding = binding
		}
	}
	if s.fileBinding.Validate() != nil {
		return nil, ErrDenied
	}
	s.project = env["CONTAINER_PREFIX"] + p.Module
	if !runtimeWorkspaceID.MatchString(s.project) {
		return nil, ErrDenied
	}
	if err := s.writable(p); err != nil {
		return nil, err
	}
	keep = true
	return s, nil
}

func (s *runtimeScope) registered(p RuntimeLimitsParameters) error {
	path, err := runtimeWorkspacePath(p.WorkspaceID)
	if err != nil || path != s.workspace {
		return ErrDenied
	}
	current, err := os.Stat(path)
	pinned, e := s.root.Stat(".")
	if err != nil || e != nil || !os.SameFile(current, pinned) {
		return ErrDenied
	}
	if s.peer != nil {
		return authorizeRuntimeWorkspace(p.WorkspaceID, s.peer.uid)
	}
	return nil
}

func runtimeWorkspacePath(id string) (string, error) {
	config, err := runtimeServiceConfig()
	if err != nil || !config.HostActions {
		return "", ErrDenied
	}
	path := ""
	for _, w := range config.Workspaces {
		if w.ID == id {
			if path != "" {
				return "", ErrDenied
			}
			path = w.Path
		}
	}
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", ErrDenied
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil || canonical != path {
		return "", ErrDenied
	}
	return path, nil
}

func authorizeRuntimeWorkspace(id string, uid uint32) error {
	path, err := runtimeWorkspacePath(id)
	if err != nil {
		return err
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrDenied
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&0022 != 0 {
		return ErrDenied
	}
	return nil
}

func (s *runtimeScope) writable(p RuntimeLimitsParameters) error {
	config, err := runtimeServiceConfig()
	if err != nil || !config.HostActions {
		return ErrDenied
	}
	matches := 0
	for _, w := range config.Workspaces {
		if w.ID == p.WorkspaceID && w.Path == s.workspace && w.RuntimeFileAccessRoot == s.fileRoot {
			matches++
		}
	}
	if matches != 1 {
		return ErrDenied
	}
	return s.unchanged(p)
}

func (s *runtimeScope) unchanged(p RuntimeLimitsParameters) error {
	if s.guard != nil && s.guard() != nil {
		return ErrDenied
	}
	if s.registered(p) != nil {
		return ErrDenied
	}
	if s.lock != nil {
		opened, err := s.lock.Stat()
		named, e := s.root.Lstat(".anas/state/lock")
		if err != nil || e != nil || !os.SameFile(opened, named) {
			return ErrDenied
		}
	}
	e, err := s.read(s.envPath, 2<<20, 0400)
	if err != nil || !bytes.Equal(e, s.envBody) {
		return ErrDenied
	}
	a, err := s.read(".anas/state/active.yml", 64<<10, 0600)
	if err != nil || !bytes.Equal(a, s.active) {
		return ErrDenied
	}
	m, err := s.read(filepath.Join(".anas/deployments", p.DeploymentID, "deployment.yml"), 4<<20, 0400)
	if err != nil || !bytes.Equal(m, s.manifest) {
		return ErrDenied
	}
	if s.module.UserInstance != nil {
		current, err := s.readRegistration(p)
		if err != nil || !bytes.Equal(current, s.registration) {
			return ErrDenied
		}
	}
	return s.verifyFileReceipt()
}

type runtimeContainer struct {
	ID     string `json:"Id"`
	Config struct {
		Image       string            `json:"Image"`
		Labels      map[string]string `json:"Labels"`
		User        string            `json:"User"`
		Entrypoint  []string          `json:"Entrypoint"`
		Cmd         []string          `json:"Cmd"`
		Healthcheck struct {
			Test []string `json:"Test"`
		} `json:"Healthcheck"`
	} `json:"Config"`
	HostConfig struct {
		Memory         int64    `json:"Memory"`
		NanoCPUs       int64    `json:"NanoCpus"`
		PidsLimit      int64    `json:"PidsLimit"`
		NetworkMode    string   `json:"NetworkMode"`
		Privileged     bool     `json:"Privileged"`
		PidMode        string   `json:"PidMode"`
		UsernsMode     string   `json:"UsernsMode"`
		CapDrop        []string `json:"CapDrop"`
		CapAdd         []string `json:"CapAdd"`
		GroupAdd       []string `json:"GroupAdd"`
		SecurityOpt    []string `json:"SecurityOpt"`
		ReadonlyRootfs bool     `json:"ReadonlyRootfs"`
		RestartPolicy  struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
	} `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]json.RawMessage `json:"Networks"`
	} `json:"NetworkSettings"`
	State struct {
		Pid       int    `json:"Pid"`
		Status    string `json:"Status"`
		StartedAt string `json:"StartedAt"`
	} `json:"State"`
	Mounts []struct {
		Type, Source, Destination string
		RW                        bool
	} `json:"Mounts"`
}

func runtimeDocker(ctx context.Context, path string, out any) error {
	// The request cannot select a Docker endpoint, environment, or credentials.
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/docker.sock")
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://docker.invalid/v1.41"+path, nil)
	if err != nil {
		return ErrUnavailable
	}
	r, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || r.StatusCode != 200 || json.Unmarshal(raw, out) != nil {
		return ErrUnavailable
	}
	return nil
}

var observeRuntimeContainer = func(ctx context.Context, project, service string) (runtimeContainer, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {"com.docker.compose.project=" + project, "com.docker.compose.service=" + service}})
	var list []struct {
		ID string `json:"Id"`
	}
	var c runtimeContainer
	if runtimeDocker(ctx, "/containers/json?all=1&filters="+url.QueryEscape(string(filters)), &list) != nil || len(list) != 1 || !confirmationDigestPattern.MatchString(list[0].ID) {
		return c, ErrUnavailable
	}
	if runtimeDocker(ctx, "/containers/"+list[0].ID+"/json", &c) != nil || c.ID != list[0].ID {
		return c, ErrUnavailable
	}
	return c, nil
}

func (s *runtimeScope) containers(ctx context.Context, p RuntimeLimitsParameters, stopped bool) error {
	for id, service := range s.module.ManagedInstances.Instances {
		if !stopped && id != p.Instance {
			continue
		}
		c, err := observeRuntimeContainer(ctx, s.project, service)
		origin := s.module.InstanceOrigin(p.DeploymentID, id)
		expectedDir := filepath.Join(s.workspace, ".anas/deployments", origin.Artifact, "modules", p.Module)
		if err != nil || c.Config.Labels["com.docker.compose.project"] != s.project || c.Config.Labels["com.docker.compose.service"] != service || c.Config.Labels["com.docker.compose.project.working_dir"] != expectedDir || c.HostConfig.RestartPolicy.Name != "no" {
			return ErrDenied
		}
		if e := s.engineOrigin; e != nil && (c.ID != e.Container || c.Config.Labels["com.docker.compose.config-hash"] != e.Hash) {
			return ErrDenied
		}
		if stopped && c.State.Status != "exited" && c.State.Status != "created" {
			return ErrDenied
		}
		if id == p.Instance {
			if _, err := time.Parse(time.RFC3339Nano, c.State.StartedAt); err != nil {
				return ErrDenied
			}
			generation := fmt.Sprintf("%x", sha256.Sum256([]byte(c.ID+"\x00"+c.State.StartedAt)))
			if generation != p.Generation {
				return ErrDenied
			}
			if err := s.verifyContainerFiles(p, c); err != nil {
				return err
			}
		}
	}
	return s.unchanged(p)
}

func (s *runtimeScope) network(p RuntimeLimitsParameters) runtimelimits.Network {
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(s.workspace+"\x00"+p.Module)))[:32]
	n := runtimelimits.Network{Scope: scope, Links: []runtimelimits.Link{}}
	ids := make([]string, 0, len(s.module.RuntimeLimits.Instances))
	for id := range s.module.RuntimeLimits.Instances {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n.Links = append(n.Links, runtimelimits.Link{Instance: id})
	}
	return n
}

func executeLocalRuntimeLimits(ctx context.Context, action string, p RuntimeLimitsParameters) (result RuntimeLimitsResult, retErr error) {
	stage := "scope"
	defer func() {
		if retErr != nil {
			// Fixed stage only. Do not print requests, paths, directory IDs,
			// credentials, or untrusted command diagnostics.
			fmt.Fprintf(os.Stderr, "Runtime admission failed: stage=%s\n", stage)
		}
	}()
	s, err := openRuntimeScope(ctx, p)
	if err != nil {
		return RuntimeLimitsResult{}, err
	}
	defer s.root.Close()
	if action == ActionRuntimeGuard {
		defer func() {
			if retErr != nil {
				s.revokeGuard(ctx, p)
			}
		}()
	}

	mutating := action == ActionRuntimePrepare || action == ActionRuntimeQuotaApply
	if action == ActionRuntimeGuard && s.writable(p) != nil {
		return RuntimeLimitsResult{}, ErrDenied
	}
	// Mutations take Core's existing lifecycle lock. They are administrator
	// preparation jobs, not nested calls from a caller already holding it.
	if mutating {
		stage = "lifecycle-lock"
		if s.writable(p) != nil {
			return RuntimeLimitsResult{}, ErrDenied
		}
		lock, err := s.root.OpenFile(".anas/state/lock", os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			return RuntimeLimitsResult{}, ErrUnavailable
		}
		defer lock.Close()
		var st unix.Stat_t
		if unix.Fstat(int(lock.Fd()), &st) != nil || st.Uid != s.uid || st.Mode&07777 != 0600 || st.Nlink != 1 || st.Mode&unix.S_IFMT != unix.S_IFREG || unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
			return RuntimeLimitsResult{}, ErrUnavailable
		}
		defer unix.Flock(int(lock.Fd()), unix.LOCK_UN)
		s.lock = lock
	}
	stage = "containers"
	if s.containers(ctx, p, mutating && action != ActionRuntimePrepare) != nil {
		return RuntimeLimitsResult{}, ErrDenied
	}
	// The current personal-directory Provider does not issue a hard-quota
	// capability. Never convert an ordinary Home directory, edit a containing
	// filesystem's limit, or import the removed private-volume registry.
	stage = "quota-capability"
	if s.limit.QuotaBytes > 0 {
		return RuntimeLimitsResult{}, runtimequota.ErrUnsupported
	}
	stage = "file-object"
	directory, err := fileaccess.OpenPreparedSource(s.fileBinding, s.fileRoot)
	if err != nil {
		return RuntimeLimitsResult{}, err
	}
	defer directory.Close()
	if action == ActionRuntimePrepare {
		// Isolation filters are attached per engine at wakeup; preparation
		// only proves the fixed, root-owned tools exist.
		stage = "network-prerequisites"
		if runtimelimits.CheckNetworkTools(ctx) != nil {
			return RuntimeLimitsResult{}, ErrUnavailable
		}
	}
	stage = "quota-readback"
	usage, err := runtimequota.VerifyLimit(directory, s.limit.QuotaBytes)
	if err != nil {
		return RuntimeLimitsResult{}, err
	}
	r := RuntimeLimitsResult{Schema: RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, Quota: usage, QuotaVerified: true}
	var fs unix.Statfs_t
	if unix.Fstatfs(int(directory.Fd()), &fs) == nil && fs.Bsize > 0 && fs.Bavail <= ^uint64(0)/uint64(fs.Bsize) {
		r.SpaceKnown = true
		r.SpaceVerified = fs.Bavail*uint64(fs.Bsize) >= uint64(s.module.RuntimeLimits.MinFreeBytes)
	}
	// Quota remains attached only to the selected personal directory. Free
	// space, in contrast, must be adequate on every approved writable mount.
	for _, binding := range s.fileSet.Bindings {
		if binding.Request.Spec.Target == s.limit.FileTarget || binding.Request.Spec.Access != "read_write" {
			continue
		}
		shared, e := fileaccess.OpenPreparedSource(binding, s.fileRoot)
		if e != nil {
			return RuntimeLimitsResult{}, e
		}
		var other unix.Statfs_t
		e = unix.Fstatfs(int(shared.Fd()), &other)
		shared.Close()
		known := e == nil && other.Bsize > 0 && other.Bavail <= ^uint64(0)/uint64(other.Bsize)
		r.SpaceKnown = r.SpaceKnown && known
		r.SpaceVerified = r.SpaceVerified && known && other.Bavail*uint64(other.Bsize) >= uint64(s.module.RuntimeLimits.MinFreeBytes)
	}
	// A running engine must prove the exact wrapper, namespace, limits and
	// released write fence. Stopped checks deliberately do not grant a lease.
	stage = "engine-observation"
	c, observeErr := observeRuntimeContainer(ctx, s.project, s.limit.Service)
	if observeErr == nil && c.State.Status == "running" {
		if action == ActionRuntimeGuard {
			stage = "engine-release"
			return s.guardEngine(ctx, p, c, r)
		}
		n, socket, e := s.runningNetwork(ctx, p, c)
		if e == nil && runtimelimits.VerifyNetwork(ctx, n) == nil {
			status, e := runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{})
			r.NetworkVerified = true
			r.GuardVerified = e == nil && runtimeFenceMatches(s.module.RuntimeLimits, p.Instance, p.Generation, status)
		}
	}
	r.Ready = r.SpaceKnown && r.QuotaVerified && r.SpaceVerified && r.NetworkVerified && r.GuardVerified

	stage = "final-containers"
	if s.containers(ctx, p, action == ActionRuntimeQuotaApply) != nil {
		return RuntimeLimitsResult{}, ErrDenied
	}
	return r, nil
}
