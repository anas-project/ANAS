package hostaction

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

// RuntimeWriteProfile renders administrator-owned systemd policy, not request
// data. The current backend only observes user files; host-network writes do
// not require a writable userdata bind. It does not install or reload a unit.
func RuntimeWriteProfile(c consoleconfig.Config) (string, error) {
	if !c.HostActions {
		return "", ErrDenied
	}
	paths := map[string]bool{}
	reads := map[string]bool{}
	safe := regexp.MustCompile(`^/[A-Za-z0-9_./@-]+$`)
	for _, w := range c.Workspaces {
		p := w.RuntimeFileAccessRoot
		if p == "" {
			continue
		}
		if !runtimeWorkspaceID.MatchString(w.ID) || !safe.MatchString(p) || filepath.Clean(p) != p || p != filepath.Join(w.Path, "userdata") {
			return "", ErrDenied
		}
		if !filepath.IsAbs(w.Path) || !safe.MatchString(w.Path) || filepath.Clean(w.Path) != w.Path || w.Path == "/" {
			return "", ErrDenied
		}
		reads[w.Path] = true
		paths[p] = true
	}
	names := make([]string, 0, len(paths))
	for p := range paths {
		names = append(names, p)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# Generated from root-owned anasd.yml; review and install as root.\n[Service]\n")
	// ProtectHome=tmpfs keeps all other home content hidden. Explicit bind paths
	// expose only the approved userdata roots, including roots below a home dir.
	b.WriteString("ProtectHome=tmpfs\n")
	readNames := make([]string, 0, len(reads))
	for p := range reads {
		readNames = append(readNames, p)
	}
	sort.Strings(readNames)
	for _, p := range readNames {
		fmt.Fprintf(&b, "BindReadOnlyPaths=%s\n", p)
	}
	// The registered userdata root is the one writable bind: Btrfs quota
	// ioctls (turning accounting on or off, writing a Home limit) need a
	// writable mount even though no compiled action writes file content
	// there. The rest of the workspace stays read-only.
	for _, p := range names {
		fmt.Fprintf(&b, "BindPaths=%s\n", p)
	}
	return b.String(), nil
}
