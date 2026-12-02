package runner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/internal/hostsetup"
)

const defaultGuidedWorkspace = "/srv/anas"

// guidedInit is the interactive form of `anas init`. It only asks questions
// and prepares the directory; the workspace itself is created by the same code
// as the scriptable form, so both produce the same result.
type guidedInit struct {
	workspace string
	config    string
	shellInit bool
	// dockerAccess is set when the current user cannot use Docker yet, so the
	// closing summary can repeat the one step left.
	dockerAccess *hostsetup.Check
}

func (g *guidedInit) say(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}

func (g *guidedInit) yesNo(prompt string, fallback bool) (bool, error) {
	hint := "y/N"
	if fallback {
		hint = "Y/n"
	}
	for {
		answer, err := readAnswer(os.Stderr, emphasize(os.Stderr, prompt)+" ["+hint+"]", "")
		if err != nil {
			return false, guidedInputError(err)
		}
		switch strings.ToLower(answer) {
		case "":
			return fallback, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		g.say("Please answer y or n.")
	}
}

func guidedInputError(err error) error {
	return failuref("stdin_unavailable", "setup stopped: %v", err)
}

func (g *guidedInit) ask() error {
	g.say("%s", emphasize(os.Stderr, "ANAS workspace setup"))
	g.say("A workspace is the directory that holds one deployment: its configuration, application data, user files and snapshots.\n")
	if err := g.checkEnvironment(); err != nil {
		return err
	}
	if err := g.askWorkspace(); err != nil {
		return err
	}
	answer, err := readAnswer(os.Stderr, emphasize(os.Stderr, "Existing ANAS config file to import (leave empty to start from a template)"), "")
	if err != nil {
		return guidedInputError(err)
	}
	if answer != "" {
		if g.config, err = filepath.Abs(answer); err != nil {
			return usageErrorf("resolve %s: %v", answer, err)
		}
	}
	if g.shellInit, err = g.yesNo("Add ANAS_WORKSPACE to your shell profile so anas commands find this workspace from any directory", false); err != nil {
		return err
	}
	return nil
}

// checkEnvironment runs the doctor checks and offers to install what is
// missing before any directory is created.
func (g *guidedInit) checkEnvironment() error {
	env := hostsetup.HostEnv()
	checks := hostsetup.Collect(env)
	printDoctorChecks(os.Stderr, checks)
	g.say("")
	if groups := hostsetup.Missing(checks); len(groups) > 0 {
		install, err := g.yesNo("Fix the items above now (install missing software, join the docker group)", true)
		if err != nil {
			return err
		}
		if install {
			source := hostsetup.DockerSourceDistro
			for _, group := range groups {
				if group == hostsetup.NeedDocker {
					g.say("Where should Docker come from?\n  1) %s packages (default; updated with the system)\n  2) Docker's docker-ce repository (newer releases)", env.OS.Pretty)
					choice, err := readAnswer(os.Stderr, emphasize(os.Stderr, "Choose"), "1")
					if err != nil {
						return guidedInputError(err)
					}
					if choice == "2" {
						source = hostsetup.DockerSourceCE
					}
				}
			}
			speedup, err := g.yesNo("Download packages from the TUNA mirror in mainland China ("+hostsetup.TUNAMirror+")", false)
			if err != nil {
				return err
			}
			plan, err := hostsetup.BuildInstallPlan(env, groups, source, speedup)
			if err != nil {
				return preconditionErrorf("install_unsupported", "%v", err)
			}
			hostsetup.PrintInstallPlan(os.Stderr, plan, env.EUID != 0)
			if ok, err := g.yesNo("Run this installation", true); err != nil {
				return err
			} else if ok {
				if err := hostsetup.RunInstallPlan(plan, env.EUID, os.Stderr); err != nil {
					return failuref("install_failed", "%v", err)
				}
				checks = hostsetup.Collect(env)
				g.say("")
				printDoctorChecks(os.Stderr, checks)
				g.say("")
			}
		}
	}
	for i := range checks {
		if checks[i].ID == "docker_access" {
			g.dockerAccess = &checks[i]
		}
	}
	if hostsetup.HasErrors(checks) {
		ok, err := g.yesNo("Some required software is still missing. `anas apply` will not work until it is installed. Create the workspace anyway", false)
		if err != nil {
			return err
		}
		if !ok {
			return preconditionErrorf("environment_incomplete", "setup stopped; fix the problems above, or run `anas doctor --install`")
		}
	}
	return nil
}

// askWorkspace asks until it has a directory that is usable, created and
// owned by the current user.
func (g *guidedInit) askWorkspace() error {
	for {
		answer, err := readAnswer(os.Stderr, emphasize(os.Stderr, "Workspace directory"), defaultGuidedWorkspace)
		if err != nil {
			return guidedInputError(err)
		}
		if !filepath.IsAbs(answer) {
			g.say("Use an absolute path, such as %s.", defaultGuidedWorkspace)
			continue
		}
		path := filepath.Clean(answer)
		ok, err := g.prepareDirectory(path)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		accepted, err := g.acceptFilesystem(path)
		if err != nil {
			return err
		}
		if accepted {
			g.workspace = path
			return nil
		}
	}
}

// prepareDirectory reports false when the operator should choose another path.
func (g *guidedInit) prepareDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		create, err := g.yesNo(fmt.Sprintf("%s does not exist. Create it, owned by you (%s)", path, currentUserLabel()), true)
		if err != nil || !create {
			return false, err
		}
		if err := createOwnedDirectory(path); err != nil {
			printLevel(os.Stderr, levelError, err.Error())
			return false, nil
		}
		return true, nil
	}
	if err != nil {
		printLevel(os.Stderr, levelError, fmt.Sprintf("cannot inspect %s: %v", path, err))
		return false, nil
	}
	if !info.IsDir() {
		printLevel(os.Stderr, levelError, path+" is a file, not a directory")
		return false, nil
	}
	if exists(filepath.Join(path, workspaceStateDir)) {
		printLevel(os.Stderr, levelError, path+" is already a workspace; choose another directory, or use it with: anas status -w "+path)
		return false, nil
	}
	if exists(workspaceConfigPath(path)) {
		printLevel(os.Stderr, levelError, path+" already contains config.yml; choose an empty directory and import that file instead")
		return false, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		printLevel(os.Stderr, levelError, fmt.Sprintf("cannot read %s: %v", path, err))
		return false, nil
	}
	if len(entries) > 0 {
		names := make([]string, 0, 5)
		for i, entry := range entries {
			if i == 5 {
				names = append(names, fmt.Sprintf("… %d more", len(entries)-5))
				break
			}
			names = append(names, entry.Name())
		}
		printLevel(os.Stderr, levelWarning, fmt.Sprintf("%s is not empty (%s). ANAS will add data/, userdata/, snapshots/ and .anas/ next to these files; an empty or new directory is the safer choice.", path, strings.Join(names, ", ")))
		use, err := g.yesNo("Use this directory anyway", false)
		if err != nil || !use {
			return false, err
		}
	}
	if !writableByCurrentUser(path) {
		if len(entries) > 0 {
			printLevel(os.Stderr, levelError, fmt.Sprintf("you cannot write to %s; choose a directory you own, or have its owner change the permissions", path))
			return false, nil
		}
		take, err := g.yesNo(fmt.Sprintf("You cannot write to the empty directory %s. Make it yours (%s) with sudo", path, currentUserLabel()), true)
		if err != nil || !take {
			return false, err
		}
		if err := chownWithSudo(path); err != nil {
			printLevel(os.Stderr, levelError, err.Error())
			return false, nil
		}
	}
	return true, nil
}

func (g *guidedInit) acceptFilesystem(path string) (bool, error) {
	btrfs, err := filesystemIsBtrfs(path)
	if err != nil {
		printLevel(os.Stderr, levelError, fmt.Sprintf("cannot tell the filesystem of %s: %v", path, err))
		return false, nil
	}
	if btrfs {
		printLevel(os.Stderr, levelOK, path+" is on Btrfs: snapshots, data restore, automatic pre-upgrade snapshots and per-user Home usage limits are available.")
		printLevel(os.Stderr, levelNote, "Home usage limits start switched off; an administrator can turn them on later in the user portal (the first count can take a while on existing data).")
		return true, nil
	}
	printLevel(os.Stderr, levelWarning, path+" is not on Btrfs. These features will not be available for this workspace:")
	for _, feature := range hostsetup.NonBtrfsLosses {
		g.say("    - %s", feature)
	}
	return g.yesNo("Create the workspace here anyway (answer n to choose a directory on a Btrfs disk)", false)
}

// finish runs after the workspace exists: register it with anasd and say
// what is left to do.
func (g *guidedInit) finish(workspace string) error {
	g.say("")
	printLevel(os.Stderr, levelOK, "workspace created at "+workspace)
	registered, err := g.offerRegistration(workspace)
	if err != nil {
		return err
	}
	g.say("\n%s", emphasize(os.Stderr, "Next steps"))
	if g.dockerAccess != nil {
		g.say("  - Give your account Docker access: %s", g.dockerAccess.Fix)
	}
	if registered {
		g.say("  - Open the console and finish setup there: sudo anas console token   (prints a one-time sign-in token and the address)")
	} else {
		g.say("  - Edit %s, then deploy with: anas apply -w %s", workspaceConfigPath(workspace), workspace)
		if !exists(hostsetup.AnasdUnit) {
			g.say("  - For the web console, install anasd with install.sh, then run: sudo anas console register %s", workspace)
		}
	}
	if !g.shellInit {
		g.say("  - Use -w %s with each command, or run anas from inside that directory", workspace)
	}
	return nil
}

// offerRegistration asks whether to register the workspace with an installed
// anasd, which also grants anasd write access to it, and does so through sudo.
// It reports whether the workspace ended up registered.
func (g *guidedInit) offerRegistration(workspace string) (bool, error) {
	if !exists(defaultConsoleConfigPath) && !exists(hostsetup.AnasdUnit) {
		return false, nil
	}
	id := hostsetup.DefaultWorkspaceID(workspace)
	g.say("\nThe web console (anasd) only shows registered workspaces. Registering updates %s, lets anasd write to %s and restarts anasd. It needs root, so sudo may ask for your password.", defaultConsoleConfigPath, workspace)
	register, err := g.yesNo("Register this workspace with the web console now", true)
	if err != nil || !register {
		return false, err
	}
	answer, err := readAnswer(os.Stderr, emphasize(os.Stderr, "Workspace ID shown in the console"), id)
	if err != nil {
		return false, guidedInputError(err)
	}
	if err := registerWithSudo(workspace, answer); err != nil {
		printLevel(os.Stderr, levelError, "registration failed: "+err.Error())
		g.say("Retry later with: sudo anas console register %s --id %s", workspace, answer)
		return false, nil
	}
	return true, nil
}

func currentUserLabel() string {
	if name := os.Getenv("USER"); name != "" {
		return name
	}
	return "uid " + strconv.Itoa(os.Getuid())
}

func writableByCurrentUser(path string) bool {
	probe, err := os.CreateTemp(path, ".anas-write-test-*")
	if err != nil {
		return false
	}
	probe.Close()
	os.Remove(probe.Name())
	return true
}

// createOwnedDirectory creates path as the current user when its parent is
// writable, and otherwise with sudo, handing only the new directory to the
// current user. Everything inside the workspace is then created by the user,
// never by root.
func createOwnedDirectory(path string) error {
	parent := filepath.Dir(path)
	for !exists(parent) && parent != filepath.Dir(parent) {
		parent = filepath.Dir(parent)
	}
	if writableByCurrentUser(parent) {
		return os.MkdirAll(path, 0755)
	}
	if os.Geteuid() == 0 {
		return os.MkdirAll(path, 0755)
	}
	printLevel(os.Stderr, levelNote, fmt.Sprintf("%s belongs to root; creating %s with sudo (it may ask for your password)", parent, path))
	if err := sudoRun("mkdir", "-p", "-m", "0755", path); err != nil {
		return fmt.Errorf("create %s with sudo: %w", path, err)
	}
	return chownWithSudo(path)
}

func chownWithSudo(path string) error {
	owner := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	if err := sudoRun("chown", owner, path); err != nil {
		return fmt.Errorf("change the owner of %s with sudo: %w", path, err)
	}
	return nil
}

func sudoRun(args ...string) error {
	if os.Geteuid() != 0 {
		args = append([]string{"sudo"}, args...)
	}
	cmd := exec.Command(args[0], args[1:]...)
	// No stdin: sudo reads a password from the terminal itself, and handing
	// it stdin would let it (use_pty) swallow answers already typed for the
	// next questions.
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func registerWithSudo(workspace, id string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return sudoRun(self, "console", "register", workspace, "--id", id, "-y")
}
