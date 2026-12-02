package hostsetup

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"gopkg.in/yaml.v3"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

// The packaged anasd unit runs under ProtectSystem=strict, so systemd makes
// the whole filesystem read-only for it except the paths listed in the unit.
// The installer can only list paths known before any workspace exists. A
// workspace or backup target registered anywhere else is therefore unwritable
// for console jobs until the unit learns about it. This drop-in is regenerated
// from anasd.yml on every registration, so anasd.yml stays the only list an
// operator maintains.
const (
	AnasdUnit                 = "/etc/systemd/system/anasd.service"
	ConsoleConfigPath         = "/etc/anas/anasd.yml"
	WorkspaceWritePathsDropIn = "50-anas-workspaces.conf"
)

// PackagedWritablePaths are already writable through the packaged unit. A
// variable so tests can stand in temporary directories.
var PackagedWritablePaths = []string{"/var/lib/anas", "/srv/anas", "/srv/anas-backups"}

// Error is a registration failure with a stable code. Precondition marks a
// problem the operator fixes (a taken ID, an unsupported path); otherwise the
// host failed (a write, systemd).
type Error struct {
	Code         string
	Message      string
	Precondition bool
}

func (e *Error) Error() string { return e.Message }

func precondition(code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Precondition: true}
}

func failure(code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Registration is what registering a workspace changed.
type Registration struct {
	Changed    bool     `json:"changed"`
	DropIn     string   `json:"write_paths_drop_in"`
	ExtraPaths []string `json:"extra_write_paths"`
	// Active reports whether anasd is running and must restart to see the
	// workspace; restarting is left to the caller.
	Active bool `json:"-"`
}

// UnsupportedUnitPath reports a path the anasd unit cannot list in
// ReadWritePaths.
func UnsupportedUnitPath(path string) bool { return strings.ContainsAny(path, " \t\r\n\"'\\") }

// RegisterWorkspace adds workspace to the anasd configuration at configPath
// (already loaded as current by the caller, with its own file policy),
// regenerates the write-paths drop-in for unit and reloads systemd when the
// drop-in changed. Registering the same ID and path again changes nothing.
func RegisterWorkspace(configPath, unit, id, workspace string, current consoleconfig.Config) (Registration, error) {
	var result Registration
	if UnsupportedUnitPath(workspace) {
		return result, precondition("workspace_path_unsupported", "workspace path %q contains whitespace, quotes or backslashes, which the anasd service unit cannot list", workspace)
	}
	updated := current
	registered := false
	for _, existing := range current.Workspaces {
		switch {
		case existing.ID == id && existing.Path == workspace:
			registered = true
		case existing.ID == id:
			return result, precondition("workspace_id_taken", "workspace ID %q already points at %s; choose another with --id", id, existing.Path)
		case existing.Path == workspace:
			return result, precondition("workspace_already_registered", "%s is already registered as %q", workspace, existing.ID)
		}
	}
	if !registered {
		source, err := os.ReadFile(configPath)
		if err != nil {
			return result, failure("read_failed", "read %s: %v", configPath, err)
		}
		next, err := AppendWorkspaceYAML(source, id, workspace)
		if err != nil {
			return result, failure("console_config_invalid", "%v", err)
		}
		if updated, err = consoleconfig.Parse(next); err != nil {
			return result, precondition("console_config_invalid", "the registered configuration would be invalid: %v", err)
		}
		if err := ReplaceFilePreservingOwner(configPath, next); err != nil {
			return result, failure("write_failed", "write %s: %v", configPath, err)
		}
		result.Changed = true
	}
	result.ExtraPaths = ExtraWritePaths(updated)
	result.DropIn = filepath.Join(unit+".d", WorkspaceWritePathsDropIn)
	dropInChanged, err := WriteWritePathsDropIn(result.DropIn, configPath, result.ExtraPaths)
	if err != nil {
		return result, failure("write_failed", "workspace was registered, but writing %s failed: %v", result.DropIn, err)
	}
	if dropInChanged {
		if err := Systemctl("daemon-reload"); err != nil {
			return result, failure("systemd_reload_failed", "workspace was registered, but systemctl daemon-reload failed: %v", err)
		}
	}
	result.Active = Systemctl("is-active", "--quiet", "anasd.service") == nil
	return result, nil
}

// DefaultWorkspaceID turns a directory name into a valid console ID:
// "/srv/anas" -> "anas", "/data/My NAS" -> "my-nas".
func DefaultWorkspaceID(workspace string) string {
	var b strings.Builder
	for _, char := range strings.ToLower(filepath.Base(workspace)) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			b.WriteRune(char)
		case b.Len() > 0 && (char == '-' || char == '_' || char == '.'):
			b.WriteRune(char)
		case b.Len() > 0:
			b.WriteRune('-')
		}
	}
	id := strings.Trim(b.String(), "-_.")
	if len(id) > 64 {
		id = strings.Trim(id[:64], "-_.")
	}
	if id == "" {
		return "workspace"
	}
	return id
}

// AppendWorkspaceYAML adds one workspace entry while keeping the rest of the
// document, including comments, as the operator wrote it.
func AppendWorkspaceYAML(source []byte, id, path string) ([]byte, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(source, &document); err != nil {
		return nil, fmt.Errorf("parse anasd configuration: %w", err)
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("anasd configuration is not a YAML mapping")
	}
	root := document.Content[0]
	var list *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "workspaces" {
			list = root.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "workspaces"}, list)
	}
	if list.Kind != yaml.SequenceNode {
		return nil, errors.New("workspaces in anasd configuration is not a list")
	}
	list.Style = 0 // `workspaces: []` becomes a block list once it has an entry
	list.Content = append(list.Content, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "id"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: id},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "path"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: path},
	}})
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(&document); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ExtraWritePaths lists the registered workspace and backup target paths the
// packaged unit does not already make writable.
func ExtraWritePaths(config consoleconfig.Config) []string {
	seen := map[string]struct{}{}
	var paths []string
	add := func(path string) {
		for _, packaged := range PackagedWritablePaths {
			if pathWithinOrEqual(path, packaged) {
				return
			}
		}
		if _, ok := seen[path]; !ok {
			seen[path] = struct{}{}
			paths = append(paths, path)
		}
	}
	for _, workspace := range config.Workspaces {
		add(workspace.Path)
	}
	for _, target := range config.BackupTargets {
		add(target.Path)
	}
	sort.Strings(paths)
	return paths
}

// WriteWritePathsDropIn writes (or, with no extra paths, removes) the
// generated drop-in and reports whether anything changed. The "-" prefix
// keeps anasd starting if a registered path is later removed.
func WriteWritePathsDropIn(path, configPath string, extra []string) (bool, error) {
	existing, readErr := os.ReadFile(path)
	if len(extra) == 0 {
		if errors.Is(readErr, os.ErrNotExist) {
			return false, nil
		}
		return true, os.Remove(path)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by `anas console register` from %s. Do not edit:\n", configPath)
	b.WriteString("# it is rewritten from the registered workspaces and backup targets.\n[Service]\nReadWritePaths=")
	for i, p := range extra {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("-" + p)
	}
	b.WriteString("\n")
	content := []byte(b.String())
	if readErr == nil && bytes.Equal(existing, content) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return false, err
	}
	if err := os.Chmod(filepath.Dir(path), 0755); err != nil {
		return false, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0644); err != nil {
		return false, err
	}
	// Explicit, so a caller with a strict umask (anas-hostd) writes the same
	// world-readable unit drop-in as the terminal.
	if err := os.Chmod(tmp, 0644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

// ReplaceFilePreservingOwner atomically replaces path, keeping its mode and
// owner: anasd may run as a dedicated account that reads a 0640 file.
func ReplaceFilePreservingOwner(path string, content []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		tmp.Close()
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if err := tmp.Chown(int(stat.Uid), int(stat.Gid)); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Systemctl runs systemctl, or $ANAS_SYSTEMCTL in tests.
func Systemctl(args ...string) error {
	command := os.Getenv("ANAS_SYSTEMCTL")
	if command == "" {
		command = "systemctl"
	}
	cmd := exec.Command(command, args...)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
