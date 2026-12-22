package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/privatefiles"
	"gopkg.in/yaml.v3"
)

func readPrivateFiles(mod Module, dir string, env map[string]string) (*privatefiles.Declaration, error) {
	if mod.PrivateFiles != nil {
		if mod.PrivateFiles.Validate() != nil {
			return nil, privatefiles.ErrInvalid
		}
		return mod.PrivateFiles.Clone(), nil
	}
	if mod.PrivateFilesFile == "" {
		return nil, nil
	}
	if _, err := normalizeInstancesFile(mod.RuntimeType, mod.PrivateFilesFile); err != nil {
		return nil, privatefiles.ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, privatefiles.ErrUnavailable
	}
	defer root.Close()
	info, err := root.Lstat(mod.PrivateFilesFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return nil, privatefiles.ErrInvalid
	}
	b, err := root.ReadFile(mod.PrivateFilesFile)
	if err != nil {
		return nil, privatefiles.ErrInvalid
	}
	d, err := privatefiles.Parse(b)
	if err != nil {
		return nil, err
	}
	if rendered, err := parseEnvFile(filepath.Join(dir, ".env")); err == nil {
		env = rendered
	}
	if err := validatePrivateCompose(mod, dir, env, d); err != nil {
		return nil, err
	}
	return d, nil
}

type privateMount struct {
	source, target string
	readOnly       bool
	noCreate       bool
}

func composeMount(node *yaml.Node, env map[string]string) (privateMount, error) {
	var m privateMount
	switch node.Kind {
	case yaml.ScalarNode:
		parts := strings.Split(node.Value, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return m, privatefiles.ErrInvalid
		}
		m.source, m.target = parts[0], parts[1]
		m.readOnly = len(parts) == 3 && parts[2] == "ro"
	case yaml.MappingNode:
		if n := temporaryMappingValue(node, "source"); n != nil {
			m.source = n.Value
		}
		if n := temporaryMappingValue(node, "target"); n != nil {
			m.target = n.Value
		}
		if n := temporaryMappingValue(node, "read_only"); n != nil {
			if n.Value != "true" && n.Value != "false" {
				return m, privatefiles.ErrInvalid
			}
			m.readOnly = n.Value == "true"
		}
		if bind := temporaryMappingValue(node, "bind"); bind != nil {
			if n := temporaryMappingValue(bind, "create_host_path"); n != nil {
				m.noCreate = n.Value == "false"
			}
		}
	default:
		return m, privatefiles.ErrInvalid
	}
	missing := false
	m.source = os.Expand(m.source, func(key string) string {
		value, exists := env[key]
		if !exists {
			missing = true
		}
		return value
	})
	if missing || m.source == "" || m.target == "" {
		return m, privatefiles.ErrInvalid
	}
	return m, nil
}
func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func validatePrivateCompose(mod Module, dir string, env map[string]string, d *privatefiles.Declaration) error {
	if d.Validate() != nil || !filepath.IsAbs(env["USER_DATA_PATH"]) {
		return privatefiles.ErrInvalid
	}
	services, document, err := temporaryComposeServices(filepath.Join(dir, mod.ComposeFile))
	if err != nil {
		return privatefiles.ErrInvalid
	}
	if temporaryMappingValue(document.Content[0], "include") != nil {
		return privatefiles.ErrInvalid
	}
	grants := map[string]privatefiles.Grant{}
	found := map[string]bool{}
	for _, g := range d.Grants {
		if services[g.Service] == nil {
			return privatefiles.ErrInvalid
		}
		grants[g.Service+":"+g.Target] = g
	}
	privateRoot := filepath.Join(env["USER_DATA_PATH"], "private")
	for service, node := range services {
		for _, field := range []string{"extends", "<<", "volumes_from", "devices"} {
			if temporaryMappingValue(node, field) != nil {
				return privatefiles.ErrInvalid
			}
		}
		if n := temporaryMappingValue(node, "privileged"); n != nil && n.Value != "false" {
			return privatefiles.ErrInvalid
		}
		if n := temporaryMappingValue(node, "pid"); n != nil && n.Value != "" {
			return privatefiles.ErrInvalid
		}
		volumes := temporaryMappingValue(node, "volumes")
		if volumes == nil {
			continue
		}
		if volumes.Kind != yaml.SequenceNode {
			return privatefiles.ErrInvalid
		}
		for _, entry := range volumes.Content {
			m, err := composeMount(entry, env)
			if err != nil {
				return err
			}
			if entry.Kind == yaml.MappingNode {
				if n := temporaryMappingValue(entry, "type"); n == nil || n.Value != "bind" {
					return privatefiles.ErrInvalid
				}
				if !filepath.IsAbs(m.source) {
					m.source = filepath.Clean(filepath.Join(dir, m.source))
				}
			}
			if !filepath.IsAbs(m.source) {
				return privatefiles.ErrInvalid
			}
			key := service + ":" + m.target
			g, declared := grants[key]
			if declared {
				expected := filepath.Join(privateRoot, g.StorageID, g.Directory)
				if found[key] || m.source != expected || m.readOnly != (g.Access == "read") || !m.noCreate {
					return privatefiles.ErrInvalid
				}
				found[key] = true
			} else {
				// A second mount must not replace or shadow the granted target.
				for _, g := range d.Grants {
					if g.Service == service && (pathContains(g.Target, m.target) || pathContains(m.target, g.Target)) {
						return privatefiles.ErrInvalid
					}
				}
				if filepath.IsAbs(m.source) && (pathContains(privateRoot, m.source) || pathContains(m.source, privateRoot)) {
					return privatefiles.ErrInvalid
				}
			}
		}
	}
	if len(found) != len(grants) {
		return privatefiles.ErrInvalid
	}
	return nil
}

// Regular starts and service calls may only consume prepared grants. They
// cannot rebuild lost ownership records from a frozen declaration or disk.
func verifyPrivateFiles(mod Module, dir string, env map[string]string, service string) error {
	d := mod.PrivateFiles
	if d == nil {
		return nil
	}
	if validatePrivateCompose(mod, dir, env, d) != nil {
		return privatefiles.ErrInvalid
	}
	for _, g := range d.Grants {
		if service != "" && service != g.Service {
			continue
		}
		if _, err := privatefiles.Resolve(env["USER_DATA_PATH"], mod.Name, g); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) registerPrivateFiles(current *deploymentManifest) error {
	bootstrap := true
	if current != nil {
		for _, mod := range current.Modules {
			if mod.PrivateFiles != nil {
				bootstrap = false
				break
			}
		}
	}
	for _, name := range a.order {
		mod := a.reg[name]
		if mod.PrivateFiles == nil {
			continue
		}
		env := a.moduleEnv(mod.SourceDir)
		if validatePrivateCompose(mod, mod.SourceDir, env, mod.PrivateFiles) != nil {
			return privatefiles.ErrInvalid
		}
		if err := privatefiles.Apply(a.subprocessContext(), env["USER_DATA_PATH"], name, mod.PrivateFiles, bootstrap); err != nil {
			return fmt.Errorf("private-file preparation: %w", err)
		}
	}
	return nil
}

// A retained controller is not restarted when another Module changes. Refresh
// its derived deployment projection under the workspace lock so service calls
// bind to the newly activated manifest rather than its older artifact ID.
func (a *app) refreshPrivateFileProjections(starting []string) error {
	for _, name := range a.order {
		mod := a.reg[name]
		if (mod.PrivateFiles == nil && mod.UserInstance == nil) || contains(starting, name) {
			continue
		}
		if err := a.restoreModuleRuntimeState(mod, mod.SourceDir, a.moduleEnv(mod.SourceDir)); err != nil {
			return err
		}
	}
	return nil
}
func (a *app) reconcilePrivateFiles(old *app) error {
	for _, name := range a.order {
		mod := a.reg[name]
		if mod.PrivateFiles == nil {
			continue
		}
		env := a.moduleEnv(mod.SourceDir)
		if err := privatefiles.Reconcile(a.subprocessContext(), env["USER_DATA_PATH"], name, mod.PrivateFiles); err != nil {
			return err
		}
	}
	if old != nil {
		for _, name := range old.order {
			prior := old.reg[name]
			if prior.PrivateFiles == nil {
				continue
			}
			if current, exists := a.reg[name]; exists && current.PrivateFiles != nil {
				continue
			}
			env := old.moduleEnv(prior.SourceDir)
			if err := privatefiles.Reconcile(a.subprocessContext(), env["USER_DATA_PATH"], name, &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{}}); err != nil {
				return err
			}
		}
	}
	return nil
}
