package deployment

import "github.com/anas-project/ANAS/internal/fileaccess"

// ValidateRuntimeFileSet correlates a root-protected preparation receipt with
// the current deployment. Neither an old receipt nor a Module-written result
// can select another actor, source authority, service or resource.
func ValidateRuntimeFileSet(manifest *Manifest, module, instance string, set fileaccess.RuntimeSet, controllerUID uint32) error {
	if ValidateFileAccessManifest(manifest) != nil || set.Validate() != nil ||
		set.Consumer != module || set.ControllerUID != controllerUID {
		return fileaccess.ErrUnverified
	}
	mod, ok := manifest.Modules[module]
	if !ok || mod.FileAccess == nil || mod.ManagedInstances == nil || mod.ManagedInstances.Instances[instance] != set.Service {
		return fileaccess.ErrUnverified
	}
	origin := mod.InstanceOrigin(manifest.ID, instance)
	if set.DeploymentID != origin.Deployment {
		return fileaccess.ErrUnverified
	}
	var declaration *fileaccess.InstanceRequest
	for i := range mod.FileAccess.Instances {
		if mod.FileAccess.Instances[i].ID == instance {
			declaration = &mod.FileAccess.Instances[i]
		}
	}
	if declaration == nil || declaration.Service != set.Service || len(declaration.Resources) != len(set.Bindings) {
		return fileaccess.ErrUnverified
	}
	provider := manifest.Bindings[module][fileaccess.Contract]
	for i, intent := range declaration.Resources {
		digest, err := intent.Spec.Digest()
		if err != nil {
			return err
		}
		request, err := fileaccess.NewRequest(fileaccess.Context{
			DeploymentID: origin.Deployment, Consumer: module, ResourceID: intent.ID,
			Provider: provider, BindingVersion: digest,
		}, intent.Spec)
		if err != nil || set.Bindings[i].Request != request {
			return fileaccess.ErrUnverified
		}
	}
	return nil
}
