package runner

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"gopkg.in/yaml.v3"
)

func normalizeInstancesFile(runtime, file string) (string, error) {
	if file == "" {
		return "", nil
	}
	if runtime != "compose" || path.IsAbs(file) || path.Clean(file) != file || file == "." || file == ".." || strings.HasPrefix(file, "../") || strings.ContainsAny(file, "\\\x00\r\n$") {
		return "", deployment.ErrManagedInstances
	}
	return file, nil
}

func readManagedInstances(mod Module, dir string) (*deployment.ManagedInstances, error) {
	if mod.ManagedInstances != nil {
		if mod.ManagedInstances.Validate() != nil {
			return nil, deployment.ErrManagedInstances
		}
		return mod.ManagedInstances.Clone(), nil
	}
	if mod.InstancesFile == "" {
		return nil, nil
	}
	if _, err := normalizeInstancesFile(mod.RuntimeType, mod.InstancesFile); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, deployment.ErrManagedInstances
	}
	defer root.Close()
	info, err := root.Lstat(mod.InstancesFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return nil, deployment.ErrManagedInstances
	}
	body, err := root.ReadFile(mod.InstancesFile)
	if err != nil {
		return nil, deployment.ErrManagedInstances
	}
	d, err := deployment.ParseManagedInstances(body)
	if err != nil {
		return nil, err
	}
	if err = validateManagedCompose(mod, dir, d); err != nil {
		return nil, err
	}
	return d, nil
}

func validateManagedCompose(mod Module, dir string, d *deployment.ManagedInstances) error {
	services, document, err := temporaryComposeServices(filepath.Join(dir, mod.ComposeFile))
	if err != nil {
		return deployment.ErrManagedInstances
	}
	if services[d.ControllerService] == nil {
		return deployment.ErrManagedInstances
	}
	if temporaryMappingValue(document.Content[0], "include") != nil {
		return deployment.ErrManagedInstances
	}
	for _, node := range services {
		if node.Kind != yaml.MappingNode || temporaryMappingValue(node, "extends") != nil || temporaryMappingValue(node, "<<") != nil {
			return deployment.ErrManagedInstances
		}
	}
	managed := map[string]bool{}
	for _, name := range d.Instances {
		node := services[name]
		if node == nil {
			return deployment.ErrManagedInstances
		}
		// An instance must not restart itself outside the controller's authority.
		if restart := temporaryMappingValue(node, "restart"); restart != nil && restart.Value != "no" {
			return deployment.ErrManagedInstances
		}
		if deploy := temporaryMappingValue(node, "deploy"); deploy != nil {
			return fmt.Errorf("managed instance deploy overrides are unsupported")
		}
		if scale := temporaryMappingValue(node, "scale"); scale != nil && scale.Value != "1" {
			return deployment.ErrManagedInstances
		}
		for _, provider := range mod.ContractProviders {
			if contains(provider.OperationSvcs, name) {
				return deployment.ErrManagedInstances
			}
		}
		managed[name] = true
	}
	for name, node := range services {
		if managed[name] {
			continue
		}
		for _, field := range []string{"network_mode", "pid", "ipc"} {
			if value := temporaryMappingValue(node, field); value != nil && (value.Kind != yaml.ScalarNode || managed[strings.TrimPrefix(value.Value, "service:")]) {
				return deployment.ErrManagedInstances
			}
		}
		for _, field := range []string{"links", "volumes_from"} {
			if value := temporaryMappingValue(node, field); value != nil {
				if value.Kind != yaml.SequenceNode {
					return deployment.ErrManagedInstances
				}
				for _, item := range value.Content {
					if item.Kind != yaml.ScalarNode || managed[strings.SplitN(item.Value, ":", 2)[0]] {
						return deployment.ErrManagedInstances
					}
				}
			}
		}
		deps := temporaryMappingValue(node, "depends_on")
		if deps == nil {
			continue
		}
		if deps.Kind != yaml.MappingNode && deps.Kind != yaml.SequenceNode {
			return deployment.ErrManagedInstances
		}
		for _, item := range deps.Content {
			if managed[item.Value] {
				return errors.New("ordinary services must not depend on on-demand instances")
			}
		}
	}
	return nil
}

func managedServiceSelection(all []string, d *deployment.ManagedInstances) ([]string, []string, error) {
	if d == nil {
		return append([]string{}, all...), nil, nil
	}
	if d.Validate() != nil {
		return nil, nil, deployment.ErrManagedInstances
	}
	available := map[string]bool{}
	for _, name := range all {
		available[name] = true
	}
	if !available[d.ControllerService] {
		return nil, nil, deployment.ErrManagedInstances
	}
	instances := make([]string, 0, len(d.Instances))
	for _, name := range d.Instances {
		if !available[name] {
			return nil, nil, deployment.ErrManagedInstances
		}
		instances = append(instances, name)
		delete(available, name)
	}
	ordinary := []string{}
	for _, name := range all {
		if available[name] {
			ordinary = append(ordinary, name)
		}
	}
	sort.Strings(instances)
	return ordinary, instances, nil
}

// Administrative lifecycle precreates instances but never starts all users.
// compose create retains existing objects; runtime wakeups use start only.
func (a *app) prepareManagedInstanceContainers(run moduleRun) (moduleRun, error) {
	// Limited payloads are only created stopped here. Their fixed PID 1 fence
	// and actual host limits are checked before a service can release them.
	if run.mod.RuntimeLimits != nil && validateRuntimeGuardCompose(run.mod, run.dir) != nil {
		return run, deployment.ErrRuntimeLimits
	}

	d, err := readManagedInstances(run.mod, run.dir)
	if err != nil {
		return run, err
	}
	ordinary, instances, err := managedServiceSelection(run.services, d)
	if err != nil {
		return run, err
	}
	if len(instances) > 0 && len(run.mod.InstanceOrigins) == 0 && len(a.managedPreserve[run.mod.Name]) == 0 {
		// Preserve the ordinary startup path: create all stopped instances in
		// one Compose transaction, then start only the controller. Per-service
		// creation is needed only when some objects retain an older artifact.
		if err := a.runCompose(run.dir, run.mod.Name, run.mod.ComposeFile, run.env, append([]string{"create", "--no-build"}, instances...)...); err != nil {
			return run, err
		}
	} else if len(instances) > 0 {
		// Retained live objects must not be handed to Compose create. When an
		// explicitly stopped Module is later restored, an inherited engine is
		// recreated from its exact original service artifact, not a new label.
		for _, service := range instances {
			id := ""
			for key, value := range d.Instances {
				if value == service {
					id = key
				}
			}
			if a.preservesManagedInstance(run.mod.Name, id) {
				continue
			}
			dir, env := run.dir, run.env
			if origin, ok := run.mod.InstanceOrigins[id]; ok {
				dir = filepath.Join(a.base, "deployments", origin.Artifact, "modules", run.mod.Name)
				env = a.moduleEnv(dir)
			}
			if err := a.runCompose(dir, run.mod.Name, run.mod.ComposeFile, env, "create", "--no-build", service); err != nil {
				return run, err
			}
		}
	}
	run.services = ordinary
	return run, nil
}
