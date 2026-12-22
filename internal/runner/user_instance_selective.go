package runner

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Compare the effective profile, excluding other people's overrides. Provider
// or shared policy changes invalidate all retained file authorizations.
func unchangedUserProfile(current, target *deploymentManifest, name, anchor string) bool {
	old, next := current.Modules[name], target.Modules[name]
	x, y := old.UserInstance, next.UserInstance
	if x == nil || y == nil || x.Guard == nil || y.Guard == nil || !x.AllowsAnchor(anchor) || !y.AllowsAnchor(anchor) {
		return false
	}
	// The running limit governs admission, not an individual engine. Compare
	// copies because ForAnchor can return the shared frozen template.
	before, after := *x.ForAnchor(anchor), *y.ForAnchor(anchor)
	before.MaxRunningUsers, after.MaxRunningUsers = 0, 0
	if !reflect.DeepEqual(before, after) {
		return false
	}
	if old.Version != next.Version || old.Revision != next.Revision || old.AppVersion != next.AppVersion || !reflect.DeepEqual(old.Dependencies, next.Dependencies) || !reflect.DeepEqual(current.Bindings[name], target.Bindings[name]) {
		return false
	}
	for _, dep := range append([]string{current.Bindings[name][fileaccess.Contract]}, old.Dependencies...) {
		if current.Modules[dep].RenderDigest == "" || current.Modules[dep].RenderDigest != target.Modules[dep].RenderDigest {
			return false
		}
	}
	return true
}

// Called while materializing and again under the activation lock. Only Core
// can pin a prior receipt, and only back to the same owner's exact engine.
func (a *app) guardedOrigins(current, target *deploymentManifest, name, dir string) (map[string]deployment.InstanceOrigin, error) {
	old, next := current.Modules[name], target.Modules[name]
	if old.UserInstance == nil || next.UserInstance == nil || old.UserInstance.Guard == nil || next.UserInstance.Guard == nil || !contains(old.Consumes, managedOriginsEnv) || !contains(next.Consumes, managedOriginsEnv) || hookSupportsPhase(old.Hook, "before_stop") || hookSupportsPhase(next.Hook, "before_stop") {
		return nil, nil
	}
	prev := a.reg[name].SourceDir
	before, err := managedStaticAssets(prev, name)
	if err != nil {
		return nil, err
	}
	after, err := managedStaticAssets(dir, name)
	if err != nil || before != after {
		return nil, err
	}
	env, err := parseEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return nil, err
	}
	oldEnv, err := parseEnvFile(filepath.Join(prev, ".env"))
	if err != nil || oldEnv["CONTAINER_PREFIX"] != env["CONTAINER_PREFIX"] {
		return nil, err
	}
	raw, err := registryAccess(a.subprocessContext(), a.workspace, name, registryChange{ExistingOnly: true})
	if err != nil {
		return nil, err
	}
	reg, err := userinstance.DecodeRegistry(raw, name)
	if err != nil || len(reg.People) > next.UserInstance.MaxUsers {
		return nil, errInstanceRegistry
	}
	uid, err := a.fileControllerUID()
	if err != nil {
		return nil, err
	}
	var retained map[string]deployment.InstanceOrigin
	var image string
	for owner, r := range reg.People {
		if r.Stage != "ready" || r.Disabled || r.Engine == nil || !unchangedUserProfile(current, target, name, owner) {
			continue
		}
		set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(a.workspace, name, r.ID)[1], "runtime-binding.json"))
		if err != nil {
			return nil, err
		}
		if userinstance.VerifyFileReceipt(current, name, owner, r.ID, uid, set) != nil {
			continue
		}
		if image == "" {
			image, err = a.localEngineImage(a.subprocessContext(), oldEnv, next.UserInstance.Image)
			if err != nil {
				return nil, err
			}
		}
		imageRaw, err := a.managedDockerOutput(a.subprocessContext(), oldEnv, "container", "inspect", "--format", "{{.Image}}", r.Engine.Container)
		if err != nil || strings.TrimSpace(string(imageRaw)) != image {
			continue
		}
		if retained == nil {
			retained = map[string]deployment.InstanceOrigin{}
		}
		retained[r.ID] = deployment.InstanceOrigin{Deployment: set.DeploymentID, Artifact: r.Engine.Artifact}
	}
	return retained, nil
}

func (a *app) checkGuardedApply(ctx context.Context, current *deploymentManifest, name string, next *deployment.UserInstanceTemplate) error {
	mod := a.reg[name]
	env := a.moduleEnv(mod.SourceDir)
	project, err := composeProjectName(name, env)
	if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return managedApplyUnconfirmed(name)
	}
	body, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--filter", "label=com.docker.compose.project="+project, "--format", `{{.State}} {{.Label "com.docker.compose.service"}}`)
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	active, err := activeGuardedIDs(body, mod.UserInstance)
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	if next != nil && next.MaxRunningUsers > 0 && len(active) > next.MaxRunningUsers {
		return preconditionErrorf("managed_running_limit", "module %s has %d running instances, exceeding the proposed limit of %d", name, len(active), next.MaxRunningUsers)
	}
	for _, id := range active {
		if !a.preservesManagedInstance(name, id) {
			return preconditionErrorf("managed_instances_running", "module %s instance %s must be stopped before its configuration changes", name, id)
		}
	}
	if len(a.managedPreserve[name]) == 0 {
		return nil
	}
	uid, err := a.fileControllerUID()
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	raw, err := registryAccess(ctx, a.workspace, name, registryChange{ExistingOnly: true})
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	reg, err := userinstance.DecodeRegistry(raw, name)
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	image, err := a.localEngineImage(ctx, env, mod.UserInstance.Image)
	if err != nil {
		return managedApplyUnconfirmed(name)
	}
	svc := workspaceManagedInstances{workspace: a.workspace}
	for id := range a.managedPreserve[name] {
		owner, err := reg.ReadyOwner(id, mod.UserInstance.MaxUsers)
		if err != nil || reg.People[owner].Disabled {
			return managedApplyUnconfirmed(name)
		}
		set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(a.workspace, name, id)[1], "runtime-binding.json"))
		if err != nil || userinstance.VerifyFileReceipt(current, name, owner, id, uid, set) != nil || a.verifyInstanceFiles(name, set.DeploymentID, owner, id, uid, set) != nil {
			return managedApplyUnconfirmed(name)
		}
		engine := mod
		hash, _, err := svc.resolveGuardedControl(ctx, a, current, &engine, id, project, false)
		if err != nil {
			return managedApplyUnconfirmed(name)
		}
		c, err := a.observeManagedContainerHash(ctx, engine, env, project, engine.ManagedInstances.Instances[id], hash)
		if err != nil || c.ImageID != image || c.State != "running" && c.State != "created" && c.State != "exited" {
			return managedApplyUnconfirmed(name)
		}
	}
	return nil
}
