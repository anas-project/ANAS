package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/securefs"
	"gopkg.in/yaml.v3"
)

type fileAccessRuntimeState struct {
	Schema       string                           `json:"schema"`
	DeploymentID string                           `json:"deployment_id"`
	Module       string                           `json:"module"`
	Instances    map[string]fileaccess.RuntimeSet `json:"instances"`
	Compose      string                           `json:"compose"`
}

const fileAccessRuntimeStateSchema = "anas.file-access-module-runtime/v1"

func (a *app) fileAccessRuntimeDirectory(module string) string {
	return filepath.Join(a.base, "runtime-state", "deployments", a.temporaryDeploymentID(), module, "file-access")
}

func (a *app) prepareFileAccessModule(mod Module, modulesRoot string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("file access activation requires a Linux Docker host")
	}
	if _, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances); err != nil {
		return err
	}
	if os.Geteuid() == 0 || os.Getegid() == 0 {
		return fmt.Errorf("file consumers require a non-root workspace controller")
	}
	env := cloneMap(a.moduleEnv(mod.SourceDir))
	dataRoot := env["DATA_PATH"]
	sharedRoot := env["ANAS_MODULE_SHARED_RUNTIME_STATE_PATH"]
	if !filepath.IsAbs(dataRoot) || dataRoot != dataDir(a.workspace) || sharedRoot == "" {
		return fileaccess.ErrInvalid
	}
	if !filepath.IsAbs(sharedRoot) {
		sharedRoot = filepath.Clean(filepath.Join(mod.SourceDir, sharedRoot))
	}
	if sharedRoot != filepath.Join(a.base, "runtime-state", "shared", mod.Name) {
		return fmt.Errorf("file application IPC root must be platform-owned")
	}
	// Invalidate a previous projection before this pass. No partial result can
	// start a payload. All registered engines must already be stopped.
	runtimeDir := a.fileAccessRuntimeDirectory(mod.Name)
	directory, created, err := securefs.OpenDirectory(runtimeDir, "file access runtime")
	if err != nil {
		return err
	}
	defer directory.Close()
	if err := securefs.SyncCreatedDirectoryEntries(created); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(runtimeDir, "runtime.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	state := fileAccessRuntimeState{Schema: fileAccessRuntimeStateSchema, DeploymentID: a.temporaryDeploymentID(), Module: mod.Name, Instances: map[string]fileaccess.RuntimeSet{}}
	overrides := map[string]any{}
	for _, instance := range mod.FileAccess.Instances {
		bindingDeployment := state.DeploymentID
		if origin, ok := mod.InstanceOrigins[instance.ID]; ok {
			bindingDeployment = origin.Deployment
		}
		project, err := composeProjectName(mod.Name, env)
		if err != nil {
			return err
		}
		if !a.preservesManagedInstance(mod.Name, instance.ID) {
			if err := a.requireFileInstanceStopped(env, project, instance.Service); err != nil {
				return err
			}
		}
		set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: bindingDeployment, Consumer: mod.Name, Service: instance.Service, ControllerUID: uint32(os.Geteuid()), Bindings: []fileaccess.RuntimeBinding{}}
		volumes := []any{}
		var projection fileaccess.RuntimeProjection
		for _, intent := range instance.Resources {
			request, err := a.frozenFileAccessRequest(mod, instance, intent)
			if err != nil {
				return err
			}
			op, record := "ensure", true
			if a.preservesManagedInstance(mod.Name, instance.ID) {
				op, record = "inspect", false
			}
			result, err := a.fileAccessResourceAtDeployment(request, modulesRoot, op, record, bindingDeployment)
			if err != nil {
				return err
			}
			expected, err := a.scopedFileAccessRequest(request, bindingDeployment)
			if err != nil {
				return err
			}
			binding := fileaccess.RuntimeBinding{Request: expected, Result: result}
			providerDir := a.reg[request.Provider].SourceDir
			if providerDir == "" {
				providerDir = filepath.Join(modulesRoot, request.Provider)
			}
			projection, err = binding.Projection(a.moduleEnv(providerDir)[fileAccessProviderRootEnv])
			if err != nil {
				return err
			}
			set.Bindings = append(set.Bindings, binding)
			volumes = append(volumes, map[string]any{"type": "bind", "source": projection.Source, "target": projection.Target, "read_only": projection.ReadOnly, "bind": map[string]any{"create_host_path": false}})
		}
		if err := set.Validate(); err != nil {
			return err
		}
		if a.preservesManagedInstance(mod.Name, instance.ID) {
			// Compare the current Provider to the already root-protected receipt.
			// Reuse it byte-for-byte: no ensure, chown, config write or grant refresh.
			prior, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(dataRoot, mod.Name, "configs", instance.ID, "runtime-binding.json"))
			if err != nil || !reflect.DeepEqual(prior, set) {
				return fmt.Errorf("retained instance file authority changed")
			}
			state.Instances[instance.ID] = prior
			overrides[instance.Service] = map[string]any{"user": projection.User, "group_add": projection.GroupAdd, "volumes": volumes}
			continue
		}
		// This backend does not yet attest a hard quota. Do not downgrade a
		// positive request to unlimited or convert an existing Samba directory.
		if mod.RuntimeLimits != nil && mod.RuntimeLimits.Instances[instance.ID].QuotaBytes > 0 {
			return fmt.Errorf("file access backend has no verified hard quota for the requested personal directory")
		}
		roots := [3]string{filepath.Join(dataRoot, mod.Name, "instances", instance.ID), filepath.Join(dataRoot, mod.Name, "configs", instance.ID), filepath.Join(sharedRoot, "communications", instance.ID)}
		if err := validateFileApplicationMounts(mod, instance, env, roots); err != nil {
			return err
		}
		objects, err := prepareFileApplicationRoots(roots)
		if err != nil {
			return err
		}
		files, err := readFileApplicationConfiguration(a.resolveModuleRuntimeStatePath(mod.Name, env), instance.ID)
		if err != nil {
			return err
		}
		plan := fileaccess.ApplicationPlan{Schema: fileaccess.ApplicationSchema, Instance: instance.ID, Runtime: set, ControllerGID: uint32(os.Getegid()), State: objects[0], Config: objects[1], IPC: objects[2], Files: files}
		if err := plan.Validate(); err != nil {
			return err
		}
		body, err := json.Marshal(plan)
		if err != nil {
			return err
		}
		callEnv := cloneMap(env)
		callEnv["ANAS_FILE_ACCESS_APPLICATION_REQUEST"] = string(body)
		args := []string{"run", "--rm", "--no-deps", "--no-TTY", "--env", "ANAS_FILE_ACCESS_APPLICATION_REQUEST"}
		for index, target := range []string{"/state", "/config", "/ipc"} {
			args = append(args, "--volume", roots[index]+":"+target+":rw")
		}
		args = append(args, mod.FileAccess.PreparationService)
		out, err := a.runFileAccessProvider(mod.SourceDir, mod.Name, mod.ComposeFile, callEnv, args)
		if err := fileApplicationPreparationResult(out, err); err != nil {
			return err
		}
		for _, binding := range set.Bindings {
			request, err := a.frozenFileAccessRequest(mod, instance, fileaccess.ResourceIntent{ID: binding.Request.Context.ResourceID, Spec: binding.Request.Spec})
			if err != nil {
				return err
			}
			actual, err := a.fileAccessResourceAtDeployment(request, modulesRoot, "inspect", true, bindingDeployment)
			if err := fileApplicationAuthorizationRecheck(binding.Result, actual, err); err != nil {
				return err
			}
		}
		state.Instances[instance.ID] = set
		overrides[instance.Service] = map[string]any{"user": projection.User, "group_add": projection.GroupAdd, "volumes": volumes}
	}
	compose, err := yaml.Marshal(map[string]any{"services": overrides})
	if err != nil {
		return err
	}
	state.Compose = string(compose)
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := securefs.ReplaceFile(runtimeDir, "compose.yml", compose); err != nil {
		return err
	}
	return securefs.ReplaceFile(runtimeDir, "runtime.json", body)
}

// Report only locally selected categories, never Provider diagnostics or the
// private identity/request values. A failed observation is different from a
// successful observation that proves an authorization change.
func fileApplicationAuthorizationRecheck(expected, actual fileaccess.Result, observationErr error) error {
	if observationErr != nil {
		return fmt.Errorf("file authorization observation failed during application preparation")
	}
	if reflect.DeepEqual(expected, actual) {
		return nil
	}
	part := "metadata"
	switch {
	case expected.Context != actual.Context || expected.SpecDigest != actual.SpecDigest:
		part = "request"
	case !reflect.DeepEqual(expected.Identity, actual.Identity):
		part = "identity"
	case !reflect.DeepEqual(expected.Mapping, actual.Mapping):
		part = "mapping"
	case !reflect.DeepEqual(expected.Binding, actual.Binding):
		part = "directory"
	}
	return fmt.Errorf("file authorization changed during application preparation: %s", part)
}

// Only fixed local classifications may reach diagnostics. An upstream cause
// or a malformed acknowledgement can contain the private preparation plan.
func fileApplicationPreparationResult(out []byte, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("file application permission preparation deadline exceeded")
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("file application permission preparation canceled")
	case err != nil:
		return fmt.Errorf("file application permission preparation execution failed")
	case strings.TrimSpace(string(out)) != `{"prepared":true}`:
		return fmt.Errorf("file application permission preparation acknowledgement invalid")
	default:
		return nil
	}
}

func (a *app) frozenFileAccessRequest(mod Module, instance fileaccess.InstanceRequest, intent fileaccess.ResourceIntent) (ResourceRequest, error) {
	for _, request := range a.resourceRequests {
		if request.Consumer != mod.Name || request.ID != intent.ID || request.Contract != fileaccess.Contract {
			continue
		}
		spec, err := validateFileAccessResourceRequest(request)
		if err != nil || spec != intent.Spec || spec.Service != instance.Service {
			return ResourceRequest{}, fileaccess.ErrUnverified
		}
		return request, nil
	}
	return ResourceRequest{}, fmt.Errorf("declared file Resource is absent from the frozen deployment")
}

func (a *app) requireFileInstanceStopped(env map[string]string, project, service string) error {
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 30*time.Second)
	defer cancel()
	if err := a.ensureComposeProjectOwnerBounded(ctx, project); err != nil {
		return err
	}
	ids, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service="+service)
	if err != nil {
		return err
	}
	values := strings.Fields(string(ids))
	if len(values) == 0 {
		return nil
	}
	if len(values) != 1 || !managedContainerID.MatchString(values[0]) {
		return fileaccess.ErrUnverified
	}
	body, err := a.managedDockerOutput(ctx, env, "inspect", "--format", `{{.State.Status}}`, values[0])
	status := strings.TrimSpace(string(body))
	if err != nil || (status != "created" && status != "exited") {
		return fmt.Errorf("file access preparation requires the registered instance to be stopped")
	}
	return nil
}

func readFileApplicationConfiguration(root, id string) (map[string][]byte, error) {
	directory := filepath.Join(root, "applications", id)
	info, err := os.Lstat(directory)
	if err != nil || securefs.ValidateDirectoryInfo(info, "application config source") != nil {
		return nil, fileaccess.ErrUnverified
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) > 16 {
		return nil, fileaccess.ErrUnverified
	}
	files := map[string][]byte{}
	for _, entry := range entries {
		body, err := readFileAccessPrivateFile(filepath.Join(directory, entry.Name()), 32<<10)
		if err != nil {
			return nil, err
		}
		files[entry.Name()] = body
	}
	return files, nil
}

func readFileAccessPrivateFile(path string, limit int64) ([]byte, error) {
	file, err := securefs.OpenExistingNamedFileReadOnly(path, "file access private state")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, fileaccess.ErrUnverified
	}
	if err := securefs.VerifyOpenNamedFile(file, path, "file access private state"); err != nil {
		return nil, err
	}
	return body, nil
}

func validateFileApplicationMounts(mod Module, instance fileaccess.InstanceRequest, env map[string]string, roots [3]string) error {
	services, _, err := temporaryComposeServices(filepath.Join(mod.SourceDir, mod.ComposeFile))
	if err != nil {
		return err
	}
	node := services[instance.Service]
	if node == nil {
		return fileaccess.ErrInvalid
	}
	want := map[string]privateMount{
		"/state":                {source: roots[0], target: "/state", noCreate: true},
		"/run/anas/file-access": {source: roots[1], target: "/run/anas/file-access", readOnly: true, noCreate: true},
	}
	for _, target := range instance.IPCTargets {
		want[target] = privateMount{source: roots[2], target: target, noCreate: true}
	}
	volumes := temporaryMappingValue(node, "volumes")
	if volumes == nil || volumes.Kind != yaml.SequenceNode || len(volumes.Content) != len(want) {
		return fileaccess.ErrInvalid
	}
	seen := map[string]bool{}
	for _, volume := range volumes.Content {
		mount, err := composeMount(volume, env)
		if err != nil || volume.Kind != yaml.MappingNode {
			return fileaccess.ErrInvalid
		}
		if !filepath.IsAbs(mount.source) {
			mount.source = filepath.Clean(filepath.Join(mod.SourceDir, mount.source))
		}
		expected, ok := want[mount.target]
		if !ok || mount != expected || seen[mount.target] {
			return fmt.Errorf("file application declares a mount outside its platform scope")
		}
		seen[mount.target] = true
	}
	return nil
}

func (a *app) loadFileAccessRuntime(mod Module) (fileAccessRuntimeState, error) {
	var state fileAccessRuntimeState
	body, err := a.readFileAccessRuntimeState(filepath.Join(a.fileAccessRuntimeDirectory(mod.Name), "runtime.json"), 1<<20)
	if err != nil || json.Unmarshal(body, &state) != nil {
		return state, fileaccess.ErrUnverified
	}
	canonical, _ := json.Marshal(state)
	if string(canonical) != string(body) || state.Schema != fileAccessRuntimeStateSchema || state.Module != mod.Name || state.DeploymentID != a.temporaryDeploymentID() || len(state.Instances) != len(mod.FileAccess.Instances) {
		return state, fileaccess.ErrUnverified
	}
	overrides := map[string]any{}
	controllerUID, err := a.fileControllerUID()
	if err != nil {
		return state, err
	}
	for _, instance := range mod.FileAccess.Instances {
		set, ok := state.Instances[instance.ID]
		if !ok || set.Validate() != nil || set.ControllerUID != controllerUID || set.Service != instance.Service {
			return state, fileaccess.ErrUnverified
		}
		if len(set.Bindings) != len(instance.Resources) {
			return state, fileaccess.ErrUnverified
		}
		volumes := []any{}
		var projection fileaccess.RuntimeProjection
		for index, intent := range instance.Resources {
			request, err := a.frozenFileAccessRequest(mod, instance, intent)
			if err != nil {
				return state, err
			}
			bindingDeployment := state.DeploymentID
			if origin, ok := mod.InstanceOrigins[instance.ID]; ok {
				bindingDeployment = origin.Deployment
			}
			if set.DeploymentID != bindingDeployment {
				return state, fileaccess.ErrUnverified
			}
			expected, err := a.scopedFileAccessRequest(request, bindingDeployment)
			if err != nil || set.Bindings[index].Request != expected {
				return state, fileaccess.ErrUnverified
			}
			provider, ok := a.reg[request.Provider]
			if !ok {
				return state, fileaccess.ErrUnverified
			}
			providerDir := provider.SourceDir
			if providerDir == "" {
				providerDir = filepath.Join(a.artifactRoot, provider.Name)
			}
			projection, err = set.Bindings[index].Projection(a.moduleEnv(providerDir)[fileAccessProviderRootEnv])
			if err != nil {
				return state, err
			}
			volumes = append(volumes, map[string]any{"type": "bind", "source": projection.Source, "target": projection.Target, "read_only": projection.ReadOnly, "bind": map[string]any{"create_host_path": false}})
		}
		overrides[instance.Service] = map[string]any{"user": projection.User, "group_add": projection.GroupAdd, "volumes": volumes}
	}
	want, err := yaml.Marshal(map[string]any{"services": overrides})
	if err != nil || string(want) != state.Compose {
		return state, fileaccess.ErrUnverified
	}
	return state, nil
}

func (a *app) fileAccessComposeArguments(module string, args []string) ([]string, error) {
	mod, ok := a.reg[module]
	if !ok || mod.FileAccess == nil {
		return args, nil
	}
	if len(args) == 0 {
		return nil, fileaccess.ErrInvalid
	}
	state, err := a.loadFileAccessRuntime(mod)
	if err != nil {
		if args[0] == "config" || args[0] == "stop" || args[0] == "down" || args[0] == "rm" {
			return args, nil
		}
		return nil, fmt.Errorf("file runtime projection is not prepared")
	}
	path := filepath.Join(a.fileAccessRuntimeDirectory(module), "compose.yml")
	body, err := a.readFileAccessRuntimeState(path, 1<<20)
	if err != nil || string(body) != state.Compose {
		return nil, fileaccess.ErrUnverified
	}
	return append([]string{"--file", path}, args...), nil
}

func (a *app) verifyFileAccessInstance(mod Module, id string) (fileaccess.RuntimeSet, error) {
	state, err := a.loadFileAccessRuntime(mod)
	if err != nil {
		return fileaccess.RuntimeSet{}, err
	}
	set, ok := state.Instances[id]
	if !ok {
		return fileaccess.RuntimeSet{}, fileaccess.ErrUnverified
	}
	var instance fileaccess.InstanceRequest
	for _, value := range mod.FileAccess.Instances {
		if value.ID == id {
			instance = value
		}
	}
	for index, intent := range instance.Resources {
		request, err := a.frozenFileAccessRequest(mod, instance, intent)
		if err != nil {
			return fileaccess.RuntimeSet{}, err
		}
		result, err := a.fileAccessResourceAtDeployment(request, a.artifactRoot, "inspect", false, set.DeploymentID)
		if err != nil || !reflect.DeepEqual(result, set.Bindings[index].Result) {
			return fileaccess.RuntimeSet{}, fmt.Errorf("file identity, groups or directory binding changed")
		}
	}
	return set, nil
}
