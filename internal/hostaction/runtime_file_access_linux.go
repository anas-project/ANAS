//go:build linux

package hostaction

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/anas-project/ANAS/internal/fileaccess"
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
		"/state":                {filepath.Join(s.workspace, "data", p.Module, "instances", p.Instance), true},
		"/run/anas/file-access": {filepath.Join(s.workspace, "data", p.Module, "configs", p.Instance), false},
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
