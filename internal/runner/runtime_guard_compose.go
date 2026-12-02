package runner

import (
	"path/filepath"

	"github.com/anas-project/ANAS/internal/deployment"
	"gopkg.in/yaml.v3"
)

// Resource-limited engines use the current file verifier followed by the fixed
// startup fence. There is no legacy entrypoint fallback.
func validateRuntimeGuardCompose(mod Module, dir string) error {
	if mod.RuntimeLimits == nil {
		return nil
	}
	services, _, err := temporaryComposeServices(filepath.Join(dir, mod.ComposeFile))
	if err != nil {
		return err
	}
	for _, limit := range mod.RuntimeLimits.Instances {
		service := services[limit.Service]
		if service == nil {
			return deployment.ErrRuntimeLimits
		}
		entry := temporaryMappingValue(service, "entrypoint")
		validEntry := mod.FileAccess != nil && entry != nil && entry.Kind == yaml.SequenceNode && len(entry.Content) == 2 && entry.Content[0].Value == "/file-access-guard" && entry.Content[1].Value == "/engine-guard"
		if !validEntry {
			return deployment.ErrRuntimeLimits
		}
		command := temporaryMappingValue(service, "command")
		if command == nil || command.Kind != yaml.SequenceNode || len(command.Content) != 0 {
			return deployment.ErrRuntimeLimits
		}
		// The image-level user, PID and capabilities are checked again from Docker
		// by hostd. Compose validation here catches obvious unsafe renderings early.
		for _, key := range []string{"pid", "privileged", "cap_add", "userns_mode"} {
			if temporaryMappingValue(service, key) != nil {
				return deployment.ErrRuntimeLimits
			}
		}
	}
	return nil
}
