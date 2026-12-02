package gateway

import (
	"strings"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

// VerifyFileBindings requires the complete, exact declared purpose set. A valid
// second receipt is not sufficient if its actor, scope, mode or target differs.
func (c Config) VerifyFileBindings(instance Instance, set fileaccess.RuntimeSet, controllerUID uint32) error {
	deployment := instance.BindingDeployment
	if deployment == "" {
		deployment = c.DeploymentID
	}
	var targets = c.Policy.DownloadTargets(instance.Anchor)
	// Disabled instances keep their frozen identity/state for explicit recovery.
	if targets == nil {
		for _, user := range c.Policy.Users {
			if user.Anchor == instance.Anchor {
				targets = user.DownloadTargets()
			}
		}
	}
	if set.Validate() != nil || set.DeploymentID != deployment || set.Consumer != "gopeed" || set.Service != "engine_"+strings.TrimPrefix(instance.ID, "u-") || set.ControllerUID != controllerUID || len(set.Bindings) != len(targets) || len(targets) == 0 {
		return ErrConfig
	}
	for i, target := range targets {
		binding := set.Bindings[i]
		spec := binding.Request.Spec
		if spec.Actor != instance.Anchor || spec.Purpose != "downloads" || spec.Scope != target.Scope || spec.Target != target.Path || spec.Access != target.Access || spec.DeletionPolicy != "retain" || binding.Result.Binding.ReadOnly != (target.Access == "read_only") {
			return ErrConfig
		}
	}
	return nil
}
