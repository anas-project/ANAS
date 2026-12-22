package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/runtimeguard"
)

type workspaceManagedInstances struct {
	workspace   string
	workspaceID string
	checkLimits func(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)
	guardLimits func(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)
}

func NewWorkspaceManagedInstanceService(workspace string) application.ManagedInstanceService {
	return &workspaceManagedInstances{workspace: filepath.Clean(workspace)}
}

// The daemon supplies its registered workspace ID and existing host-action job
// service. A Module/service request cannot install a privileged executor.
func NewWorkspaceManagedInstanceServiceWithLimits(workspace, workspaceID string, check func(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)) application.ManagedInstanceService {
	return &workspaceManagedInstances{workspace: filepath.Clean(workspace), workspaceID: workspaceID, checkLimits: check}
}

func NewWorkspaceManagedInstanceServiceWithGuard(workspace, workspaceID string, check, guard func(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)) application.ManagedInstanceService {
	return &workspaceManagedInstances{workspace: filepath.Clean(workspace), workspaceID: workspaceID, checkLimits: check, guardLimits: guard}
}

func boundLimitsProof(r hostaction.RuntimeLimitsResult, p hostaction.RuntimeLimitsParameters) bool {
	return r.Validate() == nil && r.DeploymentID == p.DeploymentID && r.Instance == p.Instance && r.Generation == p.Generation && r.LimitsDigest == p.LimitsDigest
}

var managedContainerID = regexp.MustCompile(`^[0-9a-f]{64}$`)

const managedContainerFormat = `{"image_id":{{json .Image}},"pid":{{json .State.Pid}},"id":{{json .Id}},"labels":{{json .Config.Labels}},"state":{{json .State.Status}},"started_at":{{json .State.StartedAt}},"health":{{with index .State "Health"}}{{json .Status}}{{else}}"none"{{end}}}`

func managedInstanceError(kind application.ErrorKind, code string) error {
	return maintenanceError(kind, code, "managed instance operation could not be confirmed", nil)
}

func (s *workspaceManagedInstances) ControlManagedInstance(ctx context.Context, call application.ManagedInstanceCall) (result application.ManagedInstanceResult, returnErr error) {
	empty := application.ManagedInstanceResult{}
	limitsPrepared, limitsReady := false, false
	limitsProblem := ""
	r := call.Request
	invalid := func() (application.ManagedInstanceResult, error) {
		return empty, managedInstanceError(application.ErrorKindInvalidArgument, "managed_instance_request_invalid")
	}
	if ctx == nil || !filepath.IsAbs(s.workspace) || !deployment.ValidManagedInstanceID(r.Module) || !deployment.ValidManagedInstanceID(r.Instance) || deployment.ValidateID(r.DeploymentID) != nil || r.RequestID == "" || len(r.RequestID) > 128 || strings.ContainsAny(r.RequestID, "\x00\r\n") || r.TimeoutSeconds < 1 || r.TimeoutSeconds > 300 || call.Check == nil || call.Record == nil {
		return invalid()
	}
	if r.Action != "inspect" && r.Action != "start" && r.Action != "stop" {
		return invalid()
	}
	if r.Action != "inspect" && !managedContainerID.MatchString(r.ExpectedGeneration) {
		return invalid()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(r.TimeoutSeconds+5)*time.Second)
	defer cancel()
	base := stateDir(s.workspace)
	// No automatic recovery here: a service grant must not resume other Modules.
	unlock, verifyScope, err := acquireManagedRuntimeLock(ctx, s.workspace)
	if err != nil {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_busy")
	}
	defer unlock()
	checkGrant := call.Check
	call.Check = func(ctx context.Context) error {
		if err := verifyScope(); err != nil {
			return err
		}
		return checkGrant(ctx)
	}
	if call.Check(ctx) != nil {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_grant_changed")
	}
	a, manifest, err := s.loadManagedDeployment(ctx, r.DeploymentID, r.Action == "start")
	if err != nil {
		return empty, err
	}
	mod, ok := a.reg[r.Module]
	if !ok || mod.RuntimeType != "compose" || mod.UserInstance == nil && mod.ManagedInstances.Validate() != nil {
		return empty, managedInstanceError(application.ErrorKindNotFound, "managed_instance_not_found")
	}
	artifact := manifest.Modules[r.Module].ArtifactDeployment
	if artifact == "" {
		artifact = manifest.ID
	}
	digest, err := normalizedModuleDigest(mod.SourceDir, filepath.Join(base, "deployments", artifact))
	if err != nil || digest == "" || digest != manifest.Modules[r.Module].RenderDigest || mod.UserInstance == nil && (validateManagedCompose(mod, mod.SourceDir, mod.ManagedInstances) != nil || mod.RuntimeLimits != nil && validateRuntimeGuardCompose(mod, mod.SourceDir) != nil) {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_artifact_changed")
	}

	env := a.moduleEnv(mod.SourceDir)
	project, err := composeProjectName(r.Module, env)
	if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_owner_changed")
	}
	var expectedHash string
	var registeredUID uint32
	if mod.UserInstance != nil {
		expectedHash, registeredUID, err = s.resolveGuardedControl(ctx, a, manifest, &mod, r.Instance, project, r.Action == "start")
		if err != nil {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_file_access_invalid")
		}
	}
	service, ok := mod.ManagedInstances.Instances[r.Instance]
	if !ok {
		return empty, managedInstanceError(application.ErrorKindNotFound, "managed_instance_not_found")
	}
	container, err := a.observeManagedContainerHash(ctx, mod, env, project, service, expectedHash)
	if err != nil {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_runtime_mismatch")
	}
	if r.Action != "inspect" && r.ExpectedGeneration != container.generation() {
		return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_generation_changed")
	}
	if r.Action == "start" {
		if mod.FileAccess != nil {
			if _, err := a.verifyFileAccessInstance(mod, r.Instance); err != nil {
				return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_file_access_invalid")
			}
		}
		if mod.RuntimeLimits != nil {
			digest, err := mod.RuntimeLimits.Digest()
			if err != nil || s.checkLimits == nil {
				return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_limits_unavailable")
			}
			p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: s.workspaceID, DeploymentID: r.DeploymentID, Module: r.Module, Instance: r.Instance, Generation: container.generation(), LimitsDigest: digest}
			observed, err := s.checkLimits(ctx, p)
			if err != nil || !boundLimitsProof(observed, p) || (!observed.Ready && (s.guardLimits == nil || !observed.QuotaVerified || !observed.SpaceVerified)) {
				return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_limits_unavailable")
			}
		}
		if verifyPrivateFiles(mod, mod.SourceDir, env, service) != nil {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_runtime_mismatch")
		}
		controller, err := a.observeManagedContainer(ctx, mod, env, project, mod.ManagedInstances.ControllerService)
		if err != nil || controller.State != "running" {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_module_stopped")
		}
		if u := mod.UserInstance; u != nil && u.OIDC != nil && container.State != "running" {
			b, err := dashboardBridges(r.Instance)
			if err != nil {
				return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_runtime_mismatch")
			}
			rows, err := a.inspectDashboardBridges(ctx, env, b)
			if err != nil || !b.safeToStart(rows, controller.ID) {
				return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_runtime_mismatch")
			}
		}
	}
	if call.Check(ctx) != nil || r.Action != "inspect" && call.Record(ctx, "admitted") != nil {
		return empty, managedInstanceError(application.ErrorKindInternal, "managed_instance_authorization_unavailable")
	}
	if r.Action != "inspect" {
		if r.Action == "start" {
			// A failed command or observation can still have started the process.
			// Keep the original daemon-selected ID, not a later Compose name, and
			// stop it on EVERY unsuccessful return after the start attempt. This
			// also covers revoked authorization and failed final audit after a
			// successful host release. Keep Core's lifecycle lock until readback.
			startedID := container.ID
			defer func() {
				if returnErr == nil {
					return
				}
				cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(r.TimeoutSeconds+5)*time.Second)
				defer done()
				stopErr := a.stopAttemptedManagedContainer(cleanup, env, startedID)
				_ = call.Record(cleanup, "unknown")
				result = empty
				if stopErr != nil {
					returnErr = managedInstanceError(application.ErrorKindInternal, "managed_instance_outcome_unknown")
				}
			}()
		}
		args := []string{"start", service}
		if r.Action == "stop" {
			args = []string{"stop", "--timeout", strconv.FormatInt(r.TimeoutSeconds, 10), service}
		}
		if mod.UserInstance != nil {
			// Dynamic services are absent from the static project file. Address
			// only the immutable Docker ID whose generation was just admitted.
			args[len(args)-1] = container.ID
			_, err = a.managedDockerOutput(ctx, env, args...)
		} else {
			err = a.runCompose(mod.SourceDir, mod.Name, mod.ComposeFile, env, args...)
		}
		if err != nil {
			_ = call.Record(ctx, "unknown")
			return empty, managedInstanceError(application.ErrorKindInternal, "managed_instance_outcome_unknown")
		}
		updated, err := a.observeManagedContainerHash(ctx, mod, env, project, service, expectedHash)
		if err != nil || updated.ID != container.ID {
			_ = call.Record(ctx, "unknown")
			return empty, managedInstanceError(application.ErrorKindInternal, "managed_instance_outcome_unknown")
		}
		container = updated
		if (r.Action == "start" && container.State != "running") || (r.Action == "stop" && container.State != "exited" && container.State != "created") {
			_ = call.Record(ctx, "unknown")
			return empty, managedInstanceError(application.ErrorKindInternal, "managed_instance_outcome_unknown")
		}
	}
	if r.Action == "start" && mod.RuntimeLimits != nil {
		digest, _ := mod.RuntimeLimits.Digest()
		p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: s.workspaceID, DeploymentID: r.DeploymentID, Module: r.Module, Instance: r.Instance, Generation: container.generation(), LimitsDigest: digest}
		var proof hostaction.RuntimeLimitsResult
		var guardErr error
		if s.guardLimits == nil {
			guardErr = hostaction.ErrUnavailable
		} else {
			proof, guardErr = s.guardLimits(ctx, p)
		}
		if guardErr != nil || !boundLimitsProof(proof, p) || !proof.Ready || call.Check(ctx) != nil {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_limits_unavailable")
		}
	}
	if r.Action == "start" && mod.RuntimeLimits != nil {
		limitsPrepared, limitsReady = true, true
	}
	if r.Action == "inspect" && mod.RuntimeLimits != nil {
		digest, _ := mod.RuntimeLimits.Digest()
		p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: s.workspaceID, DeploymentID: r.DeploymentID, Module: r.Module, Instance: r.Instance, Generation: container.generation(), LimitsDigest: digest}
		limitsProblem = "limits_unavailable"
		if container.State == "running" && s.guardLimits != nil {
			engineUID := uint32(os.Geteuid())
			if mod.UserInstance != nil {
				engineUID = registeredUID
			} else if mod.FileAccess != nil {
				receipt, err := a.loadFileAccessRuntime(mod)
				if err != nil {
					return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_file_access_invalid")
				}
				engineUID = receipt.Instances[r.Instance].Bindings[0].Result.Identity.UID
			}
			status, err := runtimeguard.Exchange(ctx, filepath.Join(s.workspace, ".anas/runtime-state/shared", r.Module, "communications", r.Instance, runtimeguard.SocketName), container.PID, engineUID, runtimeguard.Request{})
			instanceDigest, digestErr := mod.RuntimeLimits.InstanceDigest(r.Instance)
			if err == nil && digestErr == nil && status.Generation == p.Generation && status.LimitsDigest == instanceDigest {
				limitsPrepared = status.Released && status.SpaceKnown && status.SpaceOK
				limitsReady = limitsPrepared && status.Running
				if status.Released && status.SpaceKnown && !status.SpaceOK {
					limitsProblem = "space_low"
				} else if limitsPrepared {
					limitsProblem = ""
				}
			}
		}
		if container.State == "running" && !limitsReady {
			container.Health = "unhealthy"
		}

	}
	var endpoint string
	if u := mod.UserInstance; u != nil && u.OIDC != nil && container.State == "running" {
		gateway, e := a.observeManagedContainer(ctx, mod, env, project, u.Controller)
		if e != nil || gateway.State != "running" {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_module_stopped")
		}
		endpoint, e = a.dashboardEndpoint(ctx, env, r.Instance, container.ID, gateway.ID, u.Port, r.Action == "start")
		if e != nil {
			return empty, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_network_unverified")
		}
	}
	if call.Check(ctx) != nil || r.Action != "inspect" && call.Record(ctx, "observed") != nil {
		return empty, managedInstanceError(application.ErrorKindInternal, "managed_instance_outcome_unknown")
	}
	return application.ManagedInstanceResult{DashboardEndpoint: endpoint, DeploymentID: r.DeploymentID, Instance: r.Instance, State: container.State, Health: container.Health, Generation: container.generation(), LimitsPrepared: limitsPrepared, LimitsReady: limitsReady, LimitsProblem: limitsProblem}, nil
}

// Failure cleanup uses only the immutable container ID selected before start.
// It must remain available when the projection or Compose artifact has changed;
// it neither creates/reconfigures containers nor follows a replacement name.
// A successful stop command alone is not proof that access has been removed.
func (a *app) stopAttemptedManagedContainer(ctx context.Context, env map[string]string, id string) error {
	if !managedContainerID.MatchString(id) {
		return errors.New("invalid cleanup target")
	}
	if _, err := a.managedDockerOutput(ctx, env, "stop", "--timeout", "1", id); err != nil {
		return err
	}
	body, err := a.managedDockerOutput(ctx, env, "inspect", "--format", `{"id":{{json .Id}},"pid":{{json .State.Pid}},"state":{{json .State.Status}}}`, id)
	var observed managedContainerObservation
	if err != nil || json.Unmarshal(body, &observed) != nil || observed.ID != id || observed.PID != 0 || (observed.State != "exited" && observed.State != "created") {
		return errors.New("started container stop could not be confirmed")
	}
	return nil
}

type managedContainerObservation struct {
	ImageID   string            `json:"image_id,omitempty"`
	ID        string            `json:"id"`
	PID       int               `json:"pid,omitempty"`
	Labels    map[string]string `json:"labels"`
	State     string            `json:"state"`
	Health    string            `json:"health"`
	StartedAt string            `json:"started_at"`
}

func (o managedContainerObservation) generation() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(o.ID+"\x00"+o.StartedAt)))
}

// Observe only the selected Compose service. Config hash and daemon-observed
// project/workspace ownership must agree with the sealed rendered artifact.
func (a *app) observeManagedContainer(ctx context.Context, mod Module, env map[string]string, project, service string) (managedContainerObservation, error) {
	return a.observeManagedContainerHash(ctx, mod, env, project, service, "")
}

func (a *app) observeManagedContainerHash(ctx context.Context, mod Module, env map[string]string, project, service, expectedHash string) (managedContainerObservation, error) {
	var out managedContainerObservation
	ids, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service="+service)
	values := strings.Fields(string(ids))
	if err != nil || len(values) != 1 || !managedContainerID.MatchString(values[0]) {
		return out, errors.New("managed container is missing or ambiguous")
	}
	body, err := a.managedDockerOutput(ctx, env, "inspect", "--format", managedContainerFormat, values[0])
	if err != nil || json.Unmarshal(body, &out) != nil || out.ID != values[0] || out.Labels["com.docker.compose.project"] != project || out.Labels["com.docker.compose.service"] != service {
		return out, errors.New("managed container ownership mismatch")
	}
	if _, err := time.Parse(time.RFC3339Nano, out.StartedAt); err != nil {
		return out, errors.New("managed container generation unavailable")
	}
	owner, ok := composeWorkingDirWorkspace(out.Labels["com.docker.compose.project.working_dir"])
	if !ok || owner != filepath.Clean(a.workspace) {
		return out, errors.New("managed container workspace mismatch")
	}
	if expectedHash == "" {
		hash, err := a.outputCompose(mod.SourceDir, mod.Name, mod.ComposeFile, env, "config", "--hash", service)
		parts := strings.Fields(hash)
		if err != nil || len(parts) != 2 || parts[0] != service {
			return out, errors.New("managed container config unavailable")
		}
		expectedHash = parts[1]
	} else if mod.engineOrigin != nil {
		origin := mod.engineOrigin
		dir := filepath.Join(stateDir(a.workspace), "deployments", origin.Artifact, "modules", mod.Name)
		if out.ID != origin.Container || expectedHash != origin.Hash || out.Labels["com.docker.compose.project.working_dir"] != dir {
			return out, errors.New("registered engine origin mismatch")
		}
	} else if out.Labels["com.docker.compose.project.working_dir"] != mod.SourceDir {
		return out, errors.New("managed container deployment mismatch")
	}
	if !managedContainerID.MatchString(expectedHash) || out.Labels["com.docker.compose.config-hash"] != expectedHash {
		return out, errors.New("managed container config mismatch")
	}
	switch out.State {
	case "created", "running", "paused", "restarting", "removing", "exited", "dead":
	default:
		return out, errors.New("unknown managed container state")
	}
	switch out.Health {
	case "none", "starting", "healthy", "unhealthy":
	default:
		return out, errors.New("unknown managed container health")
	}
	return out, nil
}

type managedOutputBuffer struct{ bytes.Buffer }

func (b *managedOutputBuffer) Write(p []byte) (int, error) {
	if len(p) > 65536-b.Len() {
		return 0, errors.New("runtime output too large")
	}
	return b.Buffer.Write(p)
}

func (a *app) managedDockerOutput(ctx context.Context, env map[string]string, args ...string) ([]byte, error) {
	cmd := externalCommandContext(ctx, "docker", args...)
	cmd.Env = a.compose.Environment(a.commandEnvironment(nil), env)
	var out managedOutputBuffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return nil, errors.New("runtime observation failed")
	}
	return out.Bytes(), nil
}

// The caller holds the workspace lock. An empty expected ID selects the
// current deployment for a first visit, never a caller-supplied artifact.
func (s *workspaceManagedInstances) loadManagedDeployment(ctx context.Context, expected string, requireRunning bool) (*app, *deploymentManifest, error) {
	base := stateDir(s.workspace)
	if _, err := os.Lstat(configTransactionDirectory(s.workspace)); !os.IsNotExist(err) {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_maintenance")
	}
	if entries, err := os.ReadDir(transactionsDir(base)); (err != nil && !os.IsNotExist(err)) || len(entries) > 0 {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_maintenance")
	}
	if txn, err := unfinishedCredentialRotation(base); err != nil || txn != nil {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_maintenance")
	}
	active, err := loadActiveState(base)
	if err != nil || active.ActiveDeployment == "" || expected != "" && active.ActiveDeployment != expected {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_deployment_changed")
	}
	if requireRunning && active.RuntimeStatus != "running" {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_module_stopped")
	}
	if pending, err := postgresMaintenancePending(base, active.ActiveDeployment); err != nil || pending != "" {
		return nil, nil, managedInstanceError(application.ErrorKindFailedPrecondition, "managed_instance_maintenance")
	}
	cli, err := detectComposeForExecution(ctx, true)
	if err != nil {
		return nil, nil, managedInstanceError(application.ErrorKindInternal, "managed_instance_runtime_unavailable")
	}
	a, _, manifest, err := loadDeploymentApp(base, active.ActiveDeployment, cli)
	if err != nil || manifest == nil || manifest.ID != active.ActiveDeployment {
		return nil, nil, managedInstanceError(application.ErrorKindInternal, "managed_instance_deployment_unavailable")
	}
	a.commandContext = ctx
	a.restrictedProcessEnvironment = true
	a.suppressSensitiveOutput = true
	return a, manifest, nil
}
