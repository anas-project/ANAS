package terminalrelay

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Forwarded lists the commands anasd runs for the terminal (TERMINAL-R-006).
// Everything else — init, console, host, doctor, version, help — stays local.
var Forwarded = []string{
	"plan", "lock", "render", "build", "apply", "start", "restart", "stop", "rollback",
	"status", "temp", "deployments", "issues", "snapshot", "backup", "config", "admin",
	"credential", "module",
}

// readOnly commands run at once and leave no job or audit event
// (TERMINAL-R-013); the rest queue behind the workspace's other changes
// (TERMINAL-R-014). A command belongs here only if none of its subcommands and
// options changes anything.
var readOnly = []string{"status", "deployments", "issues", "plan"}

// IsForwarded reports whether a command goes to anasd.
func IsForwarded(command string) bool { return slices.Contains(Forwarded, command) }

// AllowedEnv reports whether a caller environment variable may reach the
// command (TERMINAL-R-015). ANAS_WORKSPACE only selects the workspace; anasd
// sets it to the checked path itself.
func AllowedEnv(name string) bool {
	return name == "LANG" || name == "TERM" || name == "NO_COLOR" || name == "ANAS_WORKSPACE" || strings.HasPrefix(name, "LC_")
}

// Workspace is a registered workspace.
type Workspace struct{ ID, Path string }

// Decision is what anasd runs.
type Decision struct {
	Workspace Workspace
	Mutating  bool
	// Dir is the working directory for the command: the caller's when it is
	// inside the workspace, otherwise the workspace itself.
	Dir string
}

// ErrRefused marks an argument the terminal may not pass through anasd.
var ErrRefused = errors.New("refused")

// ErrNotRegistered means the workspace is not anasd's. anasd never writes to
// it, so the terminal runs the command itself, as the caller.
var ErrNotRegistered = errors.New("workspace is not registered with anasd")

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

// refusedFlags are developer options that point anas at code or caches
// outside the workspace; run them with `sudo anas` instead.
var refusedFlags = []string{"root", "module-root", "cache-dir"}

// Check decides whether anasd may run argv for a caller in cwd
// (TERMINAL-R-011, R-012). Paths are compared after resolving symlinks with
// resolve, which tests replace.
func Check(request Request, workspaces []Workspace, backupTargets []string, resolve func(string) string) (Decision, error) {
	argv := request.Argv
	if len(argv) == 0 || !IsForwarded(argv[0]) {
		return Decision{}, refused("command is not run through anasd")
	}
	if !filepath.IsAbs(request.Cwd) {
		return Decision{}, refused("working directory must be absolute")
	}
	abs := func(value string) string {
		if strings.HasPrefix(value, "~") {
			return ""
		}
		if !filepath.IsAbs(value) {
			value = filepath.Join(request.Cwd, value)
		}
		return resolve(filepath.Clean(value))
	}
	cwd := resolve(filepath.Clean(request.Cwd))

	var explicit string
	type pathValue struct{ flag, value string }
	var configs, backupPaths, positional []pathValue
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if looksLikePath(arg) {
				positional = append(positional, pathValue{"", arg})
			}
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		takesPath := slices.Contains([]string{"w", "workspace", "c", "config", "to", "from"}, name)
		if slices.Contains(refusedFlags, name) {
			return Decision{}, refused("--%s is not accepted through anasd; run the command with sudo", name)
		}
		if !takesPath {
			continue
		}
		if !hasValue {
			if i+1 >= len(argv) {
				continue // the command itself reports the missing value
			}
			i++
			value = argv[i]
		}
		switch name {
		case "w", "workspace":
			explicit = value
		case "c", "config":
			configs = append(configs, pathValue{"--config", value})
		default:
			backupPaths = append(backupPaths, pathValue{"--" + name, value})
		}
	}

	var target string
	switch {
	case explicit != "":
		target = abs(explicit)
	case strings.TrimSpace(request.Env["ANAS_WORKSPACE"]) != "":
		target = abs(strings.TrimSpace(request.Env["ANAS_WORKSPACE"]))
	default:
		target = cwd
	}
	var chosen *Workspace
	for i := range workspaces {
		if target != "" && resolve(filepath.Clean(workspaces[i].Path)) == target {
			chosen = &Workspace{ID: workspaces[i].ID, Path: target}
			break
		}
	}
	if chosen == nil {
		return Decision{}, fmt.Errorf("%w: %s", ErrNotRegistered, displayPath(target, request.Cwd))
	}
	targets := make([]string, 0, len(backupTargets))
	for _, t := range backupTargets {
		targets = append(targets, resolve(filepath.Clean(t)))
	}
	for _, c := range configs {
		if p := abs(c.value); p == "" || !within(p, chosen.Path) {
			return Decision{}, refused("%s %s is outside the workspace", c.flag, c.value)
		}
	}
	for _, b := range backupPaths {
		p := abs(b.value)
		if p == "" || !slices.ContainsFunc(targets, func(t string) bool { return within(p, t) }) {
			return Decision{}, refused("%s %s is not inside a backup target registered with anasd", b.flag, b.value)
		}
	}
	for _, v := range positional {
		p := abs(v.value)
		if p == "" || !within(p, chosen.Path) && !slices.ContainsFunc(targets, func(t string) bool { return within(p, t) }) {
			return Decision{}, refused("path %s is outside the workspace", v.value)
		}
	}
	dir := chosen.Path
	if within(cwd, chosen.Path) {
		dir = cwd
	}
	return Decision{Workspace: *chosen, Mutating: !slices.Contains(readOnly, argv[0]), Dir: dir}, nil
}

func looksLikePath(arg string) bool {
	return arg == "." || arg == ".." || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "./") ||
		strings.HasPrefix(arg, "../") || strings.HasPrefix(arg, "~")
}

func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel)
}

func displayPath(path, cwd string) string {
	if path == "" {
		return cwd
	}
	return path
}

// ResolveExisting resolves symlinks in the longest existing prefix of path,
// so a path that does not exist yet is still compared by where it would be.
func ResolveExisting(evalSymlinks func(string) (string, error)) func(string) string {
	return func(path string) string {
		suffix := ""
		for current := path; ; current = filepath.Dir(current) {
			if resolved, err := evalSymlinks(current); err == nil {
				return filepath.Join(resolved, suffix)
			}
			if current == filepath.Dir(current) {
				return path
			}
			suffix = filepath.Join(filepath.Base(current), suffix)
		}
	}
}
