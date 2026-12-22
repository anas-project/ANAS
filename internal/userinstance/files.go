package userinstance

import (
	"path"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
)

// FileIntent derives the service and resource names from the registered
// instance. Callers must obtain anchor and id independently of the receipt.
func FileIntent(u *deployment.UserInstanceTemplate, anchor, id string) (fileaccess.InstanceRequest, error) {
	if u.Validate() != nil || !ValidID(id) || !ValidAnchor(anchor) || len(u.Files) == 0 {
		return fileaccess.InstanceRequest{}, fileaccess.ErrInvalid
	}
	u = u.ForAnchor(anchor)
	suffix := id[2:]
	service := u.Service + "_" + suffix
	if service == u.Controller {
		return fileaccess.InstanceRequest{}, fileaccess.ErrInvalid
	}
	intent := fileaccess.InstanceRequest{ID: id, Service: service}
	if u.Guard != nil {
		intent.IPCTargets = []string{path.Dir(u.Socket), "/run/anas/guard"}
	}
	for _, f := range u.Files {
		intent.Resources = append(intent.Resources, fileaccess.ResourceIntent{ID: f.Scope + "_" + f.Purpose + "_" + suffix, Spec: f.Spec(anchor, service)})
	}
	return intent, nil
}

// VerifyFileReceipt checks the protected receipt against the active manifest
// and registry. Live directory checks are still required before startup.
func VerifyFileReceipt(m *deployment.Manifest, module, anchor, id string, uid uint32, set fileaccess.RuntimeSet) error {
	if deployment.ValidateFileAccessManifest(m) != nil || set.Validate() != nil || set.ControllerUID != uid || set.Consumer != module || set.DeploymentID != m.ID && set.DeploymentID != m.Modules[module].InstanceOrigin(m.ID, id).Deployment {
		return fileaccess.ErrUnverified
	}
	intent, err := FileIntent(m.Modules[module].UserInstance, anchor, id)
	if err != nil || set.Service != intent.Service || len(intent.Resources) != len(set.Bindings) {
		return fileaccess.ErrUnverified
	}
	provider := m.Bindings[module][fileaccess.Contract]
	for i, r := range intent.Resources {
		digest, err := r.Spec.Digest()
		if err != nil {
			return fileaccess.ErrUnverified
		}
		expected, err := fileaccess.NewRequest(fileaccess.Context{DeploymentID: set.DeploymentID, Consumer: module, ResourceID: r.ID, Provider: provider, BindingVersion: digest, RequireApplicationGroup: true}, r.Spec)
		if err != nil || set.Bindings[i].Request != expected {
			return fileaccess.ErrUnverified
		}
	}
	return nil
}

// GuardedInstance derives a single engine's limits from the frozen template.
// A newly enrolled peer must not invalidate a running engine's admission.
func GuardedInstance(u *deployment.UserInstanceTemplate, anchor, id string) (fileaccess.InstanceRequest, *deployment.RuntimeLimits, error) {
	intent, err := FileIntent(u, anchor, id)
	if err != nil || u.Guard == nil || u.Guard.PreparationService == intent.Service {
		return fileaccess.InstanceRequest{}, nil, fileaccess.ErrUnverified
	}
	u = u.ForAnchor(anchor)
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: u.Guard.MinFreeBytes, Instances: map[string]deployment.InstanceLimits{id: {Service: intent.Service, FileTarget: u.Guard.FileTarget, QuotaBytes: u.Guard.QuotaBytes}}}
	return intent, limits, limits.Validate()
}
