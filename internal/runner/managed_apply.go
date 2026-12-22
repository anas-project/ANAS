package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

// Planning remains read-only: these are the current registered identities, not
// a claim that their processes are stopped. The rendered candidate determines
// which Modules actually change; apply checks those Modules against Docker.
// Keeping this metadata in the existing module_plans projection exposes the
// same condition in CLI and HTTP without introducing a second policy API.
func addManagedApplyPlans(base string, result *application.PlanResult) error {
	active, err := loadActiveState(base)
	if err != nil || active.ActiveDeployment == "" {
		return err
	}
	current, err := loadDeploymentManifest(deploymentArtifactDir(base, active.ActiveDeployment))
	if err != nil {
		return preconditionErrorf("managed_apply_plan_unavailable", "the current deployment could not be verified for a managed update")
	}
	for name, module := range current.Modules {
		if module.ManagedInstances == nil {
			continue
		}
		if module.ManagedInstances.Validate() != nil {
			return preconditionErrorf("managed_apply_plan_unavailable", "module %s has an invalid managed instance registration", name)
		}
		ids := make([]string, 0, len(module.ManagedInstances.Instances))
		for id := range module.ManagedInstances.Instances {
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			continue
		}
		sort.Strings(ids)
		// Bind the confirmation to the actual immutable predecessor, including
		// its limit and file authority. Never project its private environment.
		raw, err := json.Marshal(struct {
			Deployment string           `json:"deployment"`
			Runtime    string           `json:"runtime"`
			Module     deploymentModule `json:"module"`
		}{active.ActiveDeployment, active.RuntimeStatus, module})
		if err != nil {
			return preconditionErrorf("managed_apply_plan_unavailable", "module %s update scope could not be verified", name)
		}
		if result.ModulePlans == nil {
			result.ModulePlans = map[string]map[string]string{}
		}
		if result.ModulePlans[name] == nil {
			result.ModulePlans[name] = map[string]string{}
		}
		plan := result.ModulePlans[name]
		plan["managed_update_mode"] = "explicit_stop_before_changed_module"
		if selectiveManagedModule(module) {
			plan["managed_update_mode"] = "explicit_stop_for_changed_instances"
			plan["managed_affected_scope"] = "sealed_candidate_compares_policy_service_files_and_shared_limits"
		}
		plan["managed_active_deployment"] = active.ActiveDeployment
		plan["managed_active_digest"] = fmt.Sprintf("%x", sha256.Sum256(raw))
		plan["managed_instance_count"] = strconv.Itoa(len(ids))
		plan["managed_instances"] = strings.Join(ids, ",")
		plan["managed_process_observation"] = "apply_checks_actual_state_and_pid"
		plan["managed_restart_mode"] = "on_demand_not_automatic"
	}
	return nil
}

// A whole-Module down/up cannot be used as a selective user-policy update.
// Until the registered writer is explicitly stopped, refuse before snapshots,
// before_stop hooks, or Compose teardown. The lifecycle lock remains held by
// the caller, so an ordinary managed start cannot race this check.
func (a *app) requireManagedApplyStopped(current, target *deploymentManifest, all bool) error {
	if current == nil {
		return nil
	}
	names := changedOrRemovedModules(current, target)
	for _, name := range current.ModuleOrder {
		if len(a.managedPreserve[name]) > 0 && !contains(names, name) {
			names = append(names, name)
		}
	}
	if all {
		names = append([]string(nil), current.ModuleOrder...)
	}
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 30*time.Second)
	defer cancel()
	for _, name := range names {
		frozen, ok := current.Modules[name]
		if ok && frozen.UserInstance != nil && (frozen.UserInstance.Guard != nil || frozen.UserInstance.OIDC != nil) {
			if err := a.checkGuardedApply(ctx, current, name, target.Modules[name].UserInstance); err != nil {
				return err
			}
			continue
		}
		if !ok || frozen.ManagedInstances == nil {
			continue
		}
		mod, ok := a.reg[name]
		if !ok || frozen.ManagedInstances.Validate() != nil || mod.ManagedInstances.Validate() != nil ||
			validateManagedCompose(mod, mod.SourceDir, mod.ManagedInstances) != nil {
			return managedApplyUnconfirmed(name)
		}
		artifact := frozen.ArtifactDeployment
		if artifact == "" {
			artifact = current.ID
		}
		digest, err := normalizedModuleDigest(mod.SourceDir, deploymentArtifactDir(a.base, artifact))
		if err != nil || digest == "" || digest != frozen.RenderDigest {
			return managedApplyUnconfirmed(name)
		}
		env := a.moduleEnv(mod.SourceDir)
		project, err := composeProjectName(name, env)
		if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
			return managedApplyUnconfirmed(name)
		}
		ids := make([]string, 0, len(mod.ManagedInstances.Instances))
		for id := range mod.ManagedInstances.Instances {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			service := mod.ManagedInstances.Instances[id]
			body, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service="+service)
			objects := strings.Fields(string(body))
			if err != nil {
				return managedApplyUnconfirmed(name)
			}
			// An explicit Module stop removes its containers. Confirmed absence
			// is safe; a failed query, ambiguity or missing PID evidence is not.
			if len(objects) == 0 {
				if !all && a.preservesManagedInstance(name, id) {
					return managedApplyUnconfirmed(name)
				}
				continue
			}
			if len(objects) != 1 || !managedContainerID.MatchString(objects[0]) {
				return managedApplyUnconfirmed(name)
			}
			observed, err := a.observeManagedContainer(ctx, mod, env, project, service)
			if err != nil || observed.ID != objects[0] || observed.PID < 0 {
				return managedApplyUnconfirmed(name)
			}
			if !all && a.preservesManagedInstance(name, id) {
				if observed.State != "running" && observed.State != "created" && observed.State != "exited" {
					return managedApplyUnconfirmed(name)
				}
				if _, err := a.verifyFileAccessInstance(mod, id); err != nil {
					return managedApplyUnconfirmed(name)
				}
				continue
			}
			if observed.PID != 0 || observed.State != "created" && observed.State != "exited" {
				return preconditionErrorf("managed_instances_running", "module %s instance %s must be explicitly stopped before this deployment change; apply will not stop user work automatically", name, id)
			}
			// A zero-valued Go field is not proof that Docker returned PID 0.
			// Require an explicit final observation of the same exact object.
			body, err = a.managedDockerOutput(ctx, env, "inspect", "--format", `{"id":{{json .Id}},"pid":{{json .State.Pid}},"state":{{json .State.Status}}}`, observed.ID)
			var stopped struct {
				ID    string `json:"id"`
				PID   *int   `json:"pid"`
				State string `json:"state"`
			}
			if err != nil || json.Unmarshal(body, &stopped) != nil || stopped.ID != observed.ID ||
				stopped.PID == nil || *stopped.PID != 0 || stopped.State != observed.State {
				return managedApplyUnconfirmed(name)
			}
		}
	}
	return nil
}

func managedApplyUnconfirmed(module string) error {
	// Do not return Docker output, paths, labels, or raw backend diagnostics.
	return preconditionErrorf("managed_instances_unconfirmed", "module %s managed instance state could not be confirmed; no deployment change was started", module)
}
