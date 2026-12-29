package runner

import (
	"fmt"
	"slices"
	"strings"

	"github.com/anas-project/ANAS/internal/application"
)

// Modules an operator stopped by name are recorded as stopped_modules in
// active.yml. startDeployment skips them, so an apply, a rollback or a recovery
// leaves them down. Explicitly starting or restarting a Module clears its
// record first. Stopping the whole deployment records nothing: the next apply
// restores it (see activationStartModules).

// splitStoppedModules separates the recorded Modules from a start selection.
func splitStoppedModules(selection, stopped []string) (start, skipped []string) {
	start = []string{}
	for _, name := range selection {
		if contains(stopped, name) {
			skipped = append(skipped, name)
		} else {
			start = append(start, name)
		}
	}
	return start, skipped
}

func recordStoppedModules(active *activeDeploymentState, names []string) {
	active.StoppedModules = uniqueStrings(append(slices.Clone(active.StoppedModules), names...))
}

func clearStoppedModules(base string, active *activeDeploymentState, names []string) error {
	kept, cleared := splitStoppedModules(active.StoppedModules, names)
	if len(cleared) == 0 {
		return nil
	}
	active.StoppedModules = kept
	return saveActiveState(base, active)
}

// activatedRuntimeStatus is the whole-deployment status after an activation
// that left the recorded Modules down.
func activatedRuntimeStatus(order, stopped []string) string {
	if start, _ := splitStoppedModules(order, stopped); len(order) > 0 && len(start) == 0 {
		return "stopped"
	}
	return "running"
}

func (a *app) announceSkippedModules(skipped []string, jsonMode bool) {
	if len(skipped) == 0 {
		return
	}
	deploymentWarning(a.events, jsonMode, "stopped_modules_skipped",
		"not started because they were stopped manually: %s. Start them explicitly when they are needed.", strings.Join(skipped, ", "))
}

// requireStoppedDependenciesUnused refuses an activation that would run a
// Module without a dependency the operator stopped, for example a newly added
// application of a stopped database. Nothing has been changed at this point.
func (a *app) requireStoppedDependenciesUnused(stopped []string) error {
	for _, name := range a.order {
		if contains(stopped, name) {
			continue
		}
		for _, dependency := range a.deps[name] {
			if contains(stopped, dependency) {
				return stoppedModuleRequired(fmt.Sprintf("Module %s needs %s, which was stopped manually; start %s and try again", name, dependency, dependency))
			}
		}
	}
	return nil
}

func stoppedModuleRequired(reason string) error {
	err := preconditionErrorf("module_dependency_stopped", "%s", reason)
	err.Detail = map[string]any{application.PublicReasonDetailKey: reason}
	return err
}
