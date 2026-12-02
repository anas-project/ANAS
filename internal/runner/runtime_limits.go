package runner

import (
	"os"

	"github.com/anas-project/ANAS/internal/deployment"
)

func readRuntimeLimits(mod Module, dir string, instances *deployment.ManagedInstances) (*deployment.RuntimeLimits, error) {
	var limits *deployment.RuntimeLimits
	if mod.RuntimeLimits != nil {
		if mod.RuntimeLimits.Validate() != nil {
			return nil, deployment.ErrRuntimeLimits
		}
		limits = mod.RuntimeLimits.Clone()
	} else if mod.RuntimeLimitsFile != "" {
		if _, err := normalizeInstancesFile(mod.RuntimeType, mod.RuntimeLimitsFile); err != nil {
			return nil, deployment.ErrRuntimeLimits
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, deployment.ErrRuntimeLimits
		}
		defer root.Close()
		info, err := root.Lstat(mod.RuntimeLimitsFile)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			return nil, deployment.ErrRuntimeLimits
		}
		raw, err := root.ReadFile(mod.RuntimeLimitsFile)
		if err != nil {
			return nil, deployment.ErrRuntimeLimits
		}
		limits, err = deployment.ParseRuntimeLimits(raw)
		if err != nil {
			return nil, err
		}
	} else {
		return nil, nil
	}
	if limits.Validate() != nil || instances == nil || instances.Validate() != nil ||
		mod.FileAccess.Validate() != nil || mod.PrivateFiles != nil || mod.PrivateFilesFile != "" ||
		len(limits.Instances) != len(instances.Instances) {
		return nil, deployment.ErrRuntimeLimits
	}
	for id, v := range limits.Instances {
		if instances.Instances[id] != v.Service {
			return nil, deployment.ErrRuntimeLimits
		}
		found := false
		for _, instance := range mod.FileAccess.Instances {
			if instance.ID != id || instance.Service != v.Service {
				continue
			}
			for _, resource := range instance.Resources {
				if resource.Spec.Scope == "personal" && resource.Spec.Access == "read_write" && resource.Spec.Target == v.FileTarget {
					found = true
				}
			}
		}
		if !found {
			return nil, deployment.ErrRuntimeLimits
		}
	}
	return limits, nil
}
