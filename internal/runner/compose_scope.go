package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var composeProjectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// inspectComposeProjectOwners is replaceable in tests. Docker Compose writes
// the working directory into every managed container, which gives the runner a
// daemon-observed ownership boundary instead of trusting a project name alone.
var inspectComposeProjectOwners = dockerComposeProjectOwners
var inspectComposeProjectOwnersBounded = dockerComposeProjectOwnersContext

func composeProjectName(module string, env map[string]string) (string, error) {
	prefix := strings.TrimSpace(env["CONTAINER_PREFIX"])
	if prefix == "" {
		prefix = "anas_"
	}
	project := prefix + module
	if !composeProjectPattern.MatchString(project) {
		return "", fmt.Errorf("invalid Compose project name %q derived from CONTAINER_PREFIX=%q and module %q", project, prefix, module)
	}
	return project, nil
}

func composeCommandMutates(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "up", "down", "start", "stop", "restart", "rm", "run", "create", "exec":
		return true
	default:
		return false
	}
}

func (a *app) runCompose(dir, module, composeFile string, env map[string]string, args ...string) error {
	env, err := a.composeTemporaryEnvironment(module, env, len(args) == 0 || (args[0] != "up" && args[0] != "start" && args[0] != "restart" && args[0] != "run"))
	if err != nil {
		return err
	}
	project, err := composeProjectName(module, env)
	if err != nil {
		return err
	}
	if composeCommandMutates(args) {
		if err := a.ensureComposeProjectOwner(project); err != nil {
			return err
		}
	}
	args, err = a.fileAccessComposeArguments(module, args)
	if err != nil {
		return err
	}
	if a.suppressSensitiveOutput {
		if a.restrictedProcessEnvironment {
			return a.compose.RunFileContext(a.subprocessContext(), dir, project, composeFile, a.commandEnvironment(env), io.Discard, io.Discard, args...)
		}
		return a.compose.RunFileQuiet(dir, project, composeFile, env, args...)
	}
	if a.restrictedProcessEnvironment {
		// Compose output is not a typed event and may contain rendered values.
		// Daemon jobs publish explicit progress/warnings instead of forwarding it.
		return a.compose.RunFileContext(a.subprocessContext(), dir, project, composeFile, a.commandEnvironment(env), io.Discard, io.Discard, args...)
	}
	return a.compose.RunFile(dir, project, composeFile, env, args...)
}

// runComposeOutput is runCompose for a mutating one-shot whose stdout is a
// result, such as a resource Provider operation: the same ownership check,
// with stdout captured instead of forwarded.
func (a *app) runComposeOutput(dir, module, composeFile string, env map[string]string, args ...string) (string, error) {
	env, err := a.composeTemporaryEnvironment(module, env, false)
	if err != nil {
		return "", err
	}
	project, err := composeProjectName(module, env)
	if err != nil {
		return "", err
	}
	if composeCommandMutates(args) {
		if err := a.ensureComposeProjectOwner(project); err != nil {
			return "", err
		}
	}
	args, err = a.fileAccessComposeArguments(module, args)
	if err != nil {
		return "", err
	}
	quiet := a.suppressSensitiveOutput || a.restrictedProcessEnvironment
	if a.restrictedProcessEnvironment {
		return a.compose.OutputFileContext(a.subprocessContext(), dir, project, composeFile, a.commandEnvironment(env), quiet, args...)
	}
	if quiet {
		return a.compose.OutputFileQuiet(dir, project, composeFile, env, args...)
	}
	return a.compose.OutputFile(dir, project, composeFile, env, args...)
}

func (a *app) outputCompose(dir, module, composeFile string, env map[string]string, args ...string) (string, error) {
	env, err := a.composeTemporaryEnvironment(module, env, true)
	if err != nil {
		return "", err
	}
	project, err := composeProjectName(module, env)
	if err != nil {
		return "", err
	}
	args, err = a.fileAccessComposeArguments(module, args)
	if err != nil {
		return "", err
	}
	if a.suppressSensitiveOutput {
		if a.restrictedProcessEnvironment {
			return a.compose.OutputFileContext(a.subprocessContext(), dir, project, composeFile, a.commandEnvironment(env), true, args...)
		}
		return a.compose.OutputFileQuiet(dir, project, composeFile, env, args...)
	}
	if a.restrictedProcessEnvironment {
		return a.compose.OutputFileContext(a.subprocessContext(), dir, project, composeFile, a.commandEnvironment(env), false, args...)
	}
	return a.compose.OutputFile(dir, project, composeFile, env, args...)
}

func (a *app) ensureComposeProjectOwner(project string) error {
	var owners []string
	var err error
	if a.restrictedProcessEnvironment || a.compose.HasEndpoint() {
		owners, err = dockerComposeProjectOwnersContext(a.subprocessContext(), a.compose.Environment(a.commandEnvironment(nil), nil), project)
	} else {
		owners, err = inspectComposeProjectOwners(project)
	}
	return a.validateComposeProjectOwners(project, owners, err)
}

func (a *app) ensureComposeProjectOwnerBounded(ctx context.Context, project string) error {
	if ctx == nil || ctx.Err() != nil {
		return fmt.Errorf("Compose ownership observation canceled")
	}
	owners, err := inspectComposeProjectOwnersBounded(ctx, a.compose.Environment(a.commandEnvironment(nil), nil), project)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return a.validateComposeProjectOwners(project, owners, err)
}

func (a *app) validateComposeProjectOwners(project string, owners []string, err error) error {
	if err != nil {
		return fmt.Errorf("inspect Compose project %q ownership: %w", project, err)
	}
	if len(owners) == 0 {
		return nil
	}
	want, err := filepath.Abs(a.workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace ownership for Compose project %q: %w", project, err)
	}
	want = filepath.Clean(want)
	for _, owner := range owners {
		workspace, ok := composeWorkingDirWorkspace(owner)
		if !ok {
			return fmt.Errorf("refusing to operate Compose project %q: existing containers do not expose an ANAS workspace owner (working_dir=%q)", project, owner)
		}
		if workspace != want {
			return fmt.Errorf("refusing to operate Compose project %q owned by workspace %q from workspace %q; choose a unique container_prefix", project, workspace, want)
		}
	}
	return nil
}

func dockerComposeProjectOwnersContext(ctx context.Context, environment []string, project string) ([]string, error) {
	cmd := externalCommandContext(ctx, "docker", "ps", "--all",
		"--filter", "label=com.docker.compose.project="+project,
		"--format", `{{.Label "com.docker.compose.project.working_dir"}}`)
	cmd.Env = append([]string(nil), environment...)
	out, err := cmd.Output()
	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return nil, contextErr
		}
		return nil, err
	}
	return parseComposeProjectOwners(out), nil
}

func dockerComposeProjectOwners(project string) ([]string, error) {
	cmd := exec.Command("docker", "ps", "--all",
		"--filter", "label=com.docker.compose.project="+project,
		"--format", `{{.Label "com.docker.compose.project.working_dir"}}`)
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseComposeProjectOwners(out), nil
}

func parseComposeProjectOwners(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	seen := map[string]bool{}
	// Docker emits one line per container. An empty *row* is a present
	// container with no ownership label, not an empty project. Remove only
	// the final record delimiter, never the evidence of an unlabelled owner.
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		line = strings.TrimSpace(line)
		if !seen[line] {
			seen[line] = true
		}
	}
	owners := make([]string, 0, len(seen))
	for owner := range seen {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	return owners
}

func composeWorkingDirWorkspace(dir string) (string, bool) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "." || !filepath.IsAbs(dir) {
		return "", false
	}
	marker := string(filepath.Separator) + ".anas" + string(filepath.Separator) + "deployments" + string(filepath.Separator)
	if i := strings.Index(dir, marker); i > 0 {
		return filepath.Clean(dir[:i]), true
	}
	// Pre-deployment-layout releases lived directly below .anas/releases. Keep
	// their ownership readable so an upgrade can safely replace its own stack.
	marker = string(filepath.Separator) + ".anas" + string(filepath.Separator) + "releases" + string(filepath.Separator)
	if i := strings.Index(dir, marker); i > 0 {
		return filepath.Clean(dir[:i]), true
	}
	return "", false
}
