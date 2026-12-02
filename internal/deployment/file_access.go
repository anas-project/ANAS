package deployment

import (
	"fmt"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

// ValidateFileAccessManifest prevents old readers/versions, ambiguous private
// grants and unrelated frozen resources from weakening a declared file intent.
// It does not validate live directories or authorize a runtime mount.
func ValidateFileAccessManifest(manifest *Manifest) error {
	if manifest == nil || ValidateInstanceOrigins(manifest) != nil {
		return fileaccess.ErrInvalid
	}
	for name, module := range manifest.Modules {
		if module.FileAccess == nil {
			continue
		}
		if (manifest.APIVersion != FileAccessManifestAPIVersion && manifest.APIVersion != SelectiveManagedManifestAPIVersion) || module.FileAccess.Validate() != nil || module.PrivateFiles != nil || module.ManagedInstances == nil || module.ManagedInstances.Validate() != nil || len(module.ManagedInstances.Instances) != len(module.FileAccess.Instances) {
			return fmt.Errorf("%w: file intent requires an unambiguous v5 managed deployment", fileaccess.ErrInvalid)
		}
		binding := manifest.Bindings[name]
		providerName := binding[fileaccess.Contract]
		provider, exists := manifest.Modules[providerName]
		if !exists || providerName == name || binding[fileaccess.Contract+".interface"] != fileaccess.Interface {
			return fileaccess.ErrUnverified
		}
		provided := false
		for _, contract := range provider.Providers {
			if contract.Name == fileaccess.Contract && contract.Interface == fileaccess.Interface && contract.Version == fileaccess.Version {
				provided = true
			}
		}
		if !provided {
			return fileaccess.ErrUnverified
		}
		declared := map[string]bool{}
		for _, instance := range module.FileAccess.Instances {
			if module.ManagedInstances.Instances[instance.ID] != instance.Service || instance.Service == module.ManagedInstances.ControllerService || module.FileAccess.PreparationService == module.ManagedInstances.ControllerService {
				return fileaccess.ErrUnverified
			}
			for _, intent := range instance.Resources {
				declared[intent.ID] = true
				count := 0
				for _, resource := range manifest.Resources {
					if resource.Consumer != name || resource.ID != intent.ID {
						continue
					}
					count++
					spec, err := fileaccess.ParseSpec(resource.Spec)
					if err != nil || spec != intent.Spec || resource.Contract != fileaccess.Contract || resource.ContractVersion != fileaccess.Version || resource.Interface != fileaccess.Interface || resource.Provider != providerName || resource.SecretKey != "" || resource.CredentialSecretKey != "" || resource.LeaseSecretKey != "" || resource.HTTPRequestOwner != "" || resource.ComputeImages != nil || resource.ComputeIngress != nil || resource.ComputeNetwork != nil {
						return fileaccess.ErrUnverified
					}
				}
				if count != 1 {
					return fileaccess.ErrUnverified
				}
			}
		}
		for _, resource := range manifest.Resources {
			if resource.Consumer == name && resource.Contract == fileaccess.Contract && !declared[resource.ID] {
				return fileaccess.ErrUnverified
			}
		}
	}
	return nil
}
