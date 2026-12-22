//go:build linux

package hostaction

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func (s *runtimeScope) engineUID() uint32 {
	return s.fileSet.Bindings[0].Result.Identity.UID
}

func (s *runtimeScope) verifyFileReceipt() error {
	current, err := fileaccess.ReadRuntimeConfiguration(s.receiptPath)
	if err != nil || !reflect.DeepEqual(current, s.fileSet) {
		return ErrDenied
	}
	for _, binding := range current.Bindings {
		file, err := fileaccess.OpenPreparedSource(binding, s.fileRoot)
		if err != nil {
			return ErrDenied
		}
		file.Close()
	}
	return nil
}

// The runtime's observed mounts and credentials must agree with the prepared
// receipt, not with a workspace UID or the spelling of an old private path.
func (s *runtimeScope) verifyContainerFiles(p RuntimeLimitsParameters, c runtimeContainer) error {
	if s.fileSet.Validate() != nil || s.fileInstance.Service != s.limit.Service {
		return ErrDenied
	}
	if u := s.module.UserInstance; u != nil {
		if u.Guard == nil || c.Config.Image != u.Image || c.HostConfig.Memory != u.MemoryBytes || c.HostConfig.NanoCPUs != u.CPUMillis*1000000 || c.HostConfig.PidsLimit != u.Guard.PidsLimit || c.HostConfig.NetworkMode != s.project+"_network_"+strings.TrimPrefix(p.Instance, "u-") {
			return ErrDenied
		}
	}
	projection, err := s.fileSet.Bindings[0].Projection(s.fileRoot)
	if err != nil || c.Config.User != projection.User ||
		!slices.Equal(c.Config.Entrypoint, []string{"/file-access-guard", "/engine-guard"}) || len(c.Config.Cmd) != 0 ||
		!slices.Equal(c.Config.Healthcheck.Test, []string{"NONE"}) ||
		c.HostConfig.Privileged || !c.HostConfig.ReadonlyRootfs || c.HostConfig.PidMode != "" ||
		(c.HostConfig.UsernsMode != "" && c.HostConfig.UsernsMode != "host") ||
		len(c.HostConfig.CapAdd) != 0 || !slices.Equal(c.HostConfig.CapDrop, []string{"ALL"}) ||
		c.HostConfig.NetworkMode == "host" || strings.HasPrefix(c.HostConfig.NetworkMode, "container:") {
		return ErrDenied
	}
	if c.State.Status == "running" && len(c.NetworkSettings.Networks) != 1 {
		return ErrDenied
	}
	groups := slices.Clone(c.HostConfig.GroupAdd)
	slices.Sort(groups)
	wantGroups := slices.Clone(projection.GroupAdd)
	slices.Sort(wantGroups)
	if !slices.Equal(groups, wantGroups) {
		return ErrDenied
	}
	if len(c.HostConfig.SecurityOpt) != 1 || (c.HostConfig.SecurityOpt[0] != "no-new-privileges:true" && c.HostConfig.SecurityOpt[0] != "no-new-privileges") {
		return ErrDenied
	}
	type mount struct {
		source string
		rw     bool
	}
	want := map[string]mount{
		"/state":                {filepath.Join(s.instanceRoot(p), "instances", p.Instance), true},
		"/run/anas/file-access": {filepath.Join(s.instanceRoot(p), "configs", p.Instance), false},
	}
	for _, target := range s.fileInstance.IPCTargets {
		want[target] = mount{filepath.Join(s.workspace, ".anas/runtime-state/shared", p.Module, "communications", p.Instance), true}
	}
	for _, binding := range s.fileSet.Bindings {
		target := binding.Request.Spec.Target
		if _, exists := want[target]; exists {
			return ErrDenied
		}
		want[target] = mount{binding.Result.Binding.Source, !binding.Result.Binding.ReadOnly}
	}
	seen := map[string]bool{}
	for _, actual := range c.Mounts {
		// Docker may list the explicitly declared disposable /tmp separately.
		if actual.Type == "tmpfs" && actual.Destination == "/tmp" && actual.RW {
			continue
		}
		expected, ok := want[actual.Destination]
		if !ok || seen[actual.Destination] || actual.Type != "bind" || actual.Source != expected.source || actual.RW != expected.rw {
			return ErrDenied
		}
		seen[actual.Destination] = true
	}
	if len(seen) != len(want) {
		return ErrDenied
	}
	return nil
}

func (s *runtimeScope) instanceRoot(p RuntimeLimitsParameters) string {
	if s.module.UserInstance != nil {
		return filepath.Join(s.workspace, "data", ".user-instances", p.Module)
	}
	return filepath.Join(s.workspace, "data", p.Module)
}

func (s *runtimeScope) readRegistration(p RuntimeLimitsParameters) ([]byte, error) {
	return s.read(filepath.Join("data", ".user-instances", p.Module, "registry.json"), userinstance.RegistryLimit, 0600)
}

// Resolve only the requested, fully registered engine. The workspace registry
// cannot supply service names, resource ceilings, or mount destinations.
func (s *runtimeScope) bindRegisteredEngine(m *deployment.Module, p RuntimeLimitsParameters) error {
	raw, err := s.readRegistration(p)
	if err != nil {
		return ErrDenied
	}
	reg, err := userinstance.DecodeRegistry(raw, p.Module)
	if err != nil {
		return ErrDenied
	}
	anchor, err := reg.ReadyOwner(p.Instance, m.UserInstance.MaxUsers)
	if err != nil || !m.UserInstance.AllowsAnchor(anchor) || reg.People[anchor].Disabled || reg.People[anchor].ManualStop {
		return ErrDenied
	}
	s.engineOrigin = reg.People[anchor].Engine
	if s.engineOrigin == nil {
		return ErrDenied
	}
	m.InstanceOrigins = map[string]deployment.InstanceOrigin{p.Instance: {Artifact: s.engineOrigin.Artifact, Deployment: p.DeploymentID}}
	m.UserInstance = m.UserInstance.ForAnchor(anchor)
	intent, limits, err := userinstance.GuardedInstance(m.UserInstance, anchor, p.Instance)
	if err != nil {
		return ErrDenied
	}
	s.anchor, s.registration, s.fileInstance = anchor, raw, intent
	m.RuntimeLimits = limits
	m.ManagedInstances = &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: m.UserInstance.Controller, Instances: map[string]string{p.Instance: intent.Service}}
	return m.ManagedInstances.Validate()
}
