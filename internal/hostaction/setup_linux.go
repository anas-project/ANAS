//go:build linux

package hostaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/hostsetup"
)

// hostd runs under ProtectSystem=strict and may not write a workspace path
// such as /srv/anas or /data. Directory creation and `anas init` therefore run
// in transient systemd units, outside hostd's sandbox; the init unit runs as
// the chosen owner, so the workspace content belongs to that account exactly
// as it does after a terminal `anas init`.
var systemdRun = "/usr/bin/systemd-run"

type localSetupBackend struct{}

// setupAvailable is the first-time check every setup action repeats: the
// policy allows it, anasd has host actions on and no workspace is registered.
func setupAvailable(policy SetupPolicy) (consoleconfig.Config, string) {
	if !policy.Enabled {
		return consoleconfig.Config{}, "setup_disabled"
	}
	config, err := runtimeServiceConfig()
	if err != nil {
		return consoleconfig.Config{}, "console_config_unavailable"
	}
	if !config.HostActions {
		return config, "host_actions_off"
	}
	if len(config.Workspaces) > 0 {
		return config, "workspace_registered"
	}
	return config, ""
}

// setupEnv is the host as the chosen owner will use it: Docker access is
// checked, and fixed, for that account rather than for root.
func setupEnv(policy SetupPolicy, ownerUID int) hostsetup.Env {
	env := hostsetup.HostEnv()
	env.DockerUser = ""
	if ownerUID == 0 {
		ownerUID = policy.OwnerUID
	}
	if ownerUID != 0 {
		if account, err := hostsetup.LookupAccount(ownerUID); err == nil {
			env.DockerUser = account.Name
		}
	}
	return env
}

func (localSetupBackend) Check(_ context.Context, policy SetupPolicy, p SetupCheckParameters) (SetupCheckResult, error) {
	_, reason := setupAvailable(policy)
	env := setupEnv(policy, p.OwnerUID)
	checks := hostsetup.Collect(env)
	result := SetupCheckResult{
		Schema: SetupActionSchema, Available: reason == "", Reason: reason, OS: env.OS.Pretty, APTSupported: env.OS.APTSupported(),
		Checks: checks, Missing: hostsetup.Missing(checks), NonBtrfsLosses: hostsetup.NonBtrfsLosses,
		Accounts: []hostsetup.Account{}, Mounts: []hostsetup.Filesystem{},
	}
	if result.Missing == nil {
		result.Missing = []string{}
	}
	if accounts, err := hostsetup.Accounts(); err == nil && accounts != nil {
		result.Accounts = accounts
	}
	for _, a := range result.Accounts {
		if a.UID == policy.OwnerUID {
			result.DefaultOwnerUID = a.UID
		}
	}
	if mounts, err := hostsetup.Mounts(); err == nil && mounts != nil {
		result.Mounts = mounts
	}
	if p.Path != "" {
		report := hostsetup.InspectPath(p.Path)
		result.Path = &report
	}
	return result, nil
}

func packagesState(env hostsetup.Env) (hostsetup.InstallPlan, []string, error) {
	groups := hostsetup.Missing(hostsetup.Collect(env))
	if groups == nil {
		groups = []string{}
	}
	return hostsetup.InstallPlan{}, groups, nil
}

func (localSetupBackend) PlanPackages(_ context.Context, policy SetupPolicy, r SetupPackagesRequest) (SetupPackagesPlan, error) {
	if _, reason := setupAvailable(policy); reason != "" {
		return SetupPackagesPlan{}, failSetup(SetupUnavailable, errors.New(reason))
	}
	plan, _, err := buildPackagesPlan(setupEnv(policy, r.OwnerUID), r)
	return plan, err
}

func buildPackagesPlan(env hostsetup.Env, r SetupPackagesRequest) (SetupPackagesPlan, hostsetup.InstallPlan, error) {
	_, groups, _ := packagesState(env)
	install, err := hostsetup.BuildInstallPlan(env, groups, r.DockerSource, r.Speedup)
	if err != nil {
		return SetupPackagesPlan{}, install, failSetup(SetupUnavailable, err)
	}
	plan := SetupPackagesPlan{Packages: install.Packages, Files: []string{}, Commands: install.Commands, DockerSource: r.DockerSource, Speedup: r.Speedup}
	if plan.Packages == nil {
		plan.Packages = []string{}
	}
	if plan.Commands == nil {
		plan.Commands = [][]string{}
	}
	contents := map[string]string{}
	for _, f := range install.Files {
		plan.Files = append(plan.Files, f.Path)
		contents[f.Path] = consolejobsDigest(f.Content)
	}
	plan.Digest = SetupDigest(map[string]any{"plan": plan, "contents": contents})
	plan.StateDigest = SetupDigest(map[string]any{"os": env.OS, "arch": env.GOARCH, "missing": groups, "docker_user": env.DockerUser})
	return plan, install, nil
}

func (localSetupBackend) InstallPackages(ctx context.Context, policy SetupPolicy, r SetupPackagesRequest, b SetupBinding, log setupLog) (SetupPackagesResult, error) {
	if _, reason := setupAvailable(policy); reason != "" {
		return SetupPackagesResult{}, failSetup(SetupUnavailable, errors.New(reason))
	}
	env := setupEnv(policy, r.OwnerUID)
	plan, install, err := buildPackagesPlan(env, r)
	if err != nil {
		return SetupPackagesResult{}, err
	}
	if plan.Digest != b.PlanDigest || plan.StateDigest != b.StateDigest {
		return SetupPackagesResult{}, failSetup(SetupHostChanged, errors.New("the install plan no longer matches the host"))
	}
	// hostd runs with UMask=0077. apt drops to its _apt sandbox user to
	// download, which must be able to enter the private list directory, and
	// installed packages must not inherit the restrictive mask. hostd serves
	// one request per process, so the mask is set for this action only.
	syscall.Umask(0022)
	if len(install.Files) > 0 {
		if err := log.Phase("write-files"); err != nil {
			return SetupPackagesResult{}, err
		}
	}
	for _, f := range install.Files {
		fmt.Fprintf(log, "+ write %s\n", f.Path)
		if err := writeRootFile(f.Path, f.Content); err != nil {
			return SetupPackagesResult{}, failSetup(SetupInstallFailed, err)
		}
	}
	for _, command := range install.Commands {
		phase := ""
		switch {
		case slicesContain(command, "update"):
			phase = "apt-update"
		case slicesContain(command, "install"):
			phase = "apt-install"
		case command[0] == "systemctl":
			phase = "enable-docker"
		case command[0] == "usermod" && slicesContain(command, hostsetup.AnasGroup):
			phase = "anas-group"
		case command[0] == "usermod":
			phase = "docker-group"
		}
		if phase != "" {
			if err := log.Phase(phase); err != nil {
				return SetupPackagesResult{}, err
			}
		}
		fmt.Fprintf(log, "+ %s\n", strings.Join(command, " "))
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Run(); err != nil {
			return SetupPackagesResult{}, failSetup(SetupInstallFailed, fmt.Errorf("%s: %w", strings.Join(command, " "), err))
		}
	}
	if err := log.Phase("verify"); err != nil {
		return SetupPackagesResult{}, err
	}
	checks := hostsetup.Collect(env)
	fmt.Fprintln(log, "+ check the host again")
	return SetupPackagesResult{Schema: SetupActionSchema, Installed: plan.Packages, Checks: checks}, nil
}

func slicesContain(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// writeRootFile writes a root-owned file readable by everyone, as apt and
// the terminal installer expect, whatever hostd's own umask is.
func writeRootFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0755); err != nil {
			return err
		}
	}
	tmp := path + ".anas-setup"
	if err := os.WriteFile(tmp, content, 0644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chown(tmp, 0, 0); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func (localSetupBackend) PlanWorkspace(_ context.Context, policy SetupPolicy, r SetupWorkspaceRequest) (SetupWorkspacePlan, error) {
	return planWorkspace(policy, r)
}

func planWorkspace(policy SetupPolicy, r SetupWorkspaceRequest) (SetupWorkspacePlan, error) {
	config, reason := setupAvailable(policy)
	if reason != "" {
		return SetupWorkspacePlan{}, failSetup(SetupUnavailable, errors.New(reason))
	}
	if err := checkSetupCLI(policy.CLI); err != nil {
		return SetupWorkspacePlan{}, failSetup(SetupUnavailable, err)
	}
	owner, err := hostsetup.LookupAccount(r.OwnerUID)
	if err != nil {
		return SetupWorkspacePlan{}, failSetup(SetupDirectoryFailed, err)
	}
	report := hostsetup.InspectPath(r.Path)
	resume := report.Workspace && report.OwnerUID == owner.UID
	switch {
	case resume:
	case report.Problem != "":
		return SetupWorkspacePlan{}, failSetup(SetupDirectoryFailed, errors.New(report.Message))
	case report.Exists && !report.Empty && !r.UseNonEmpty:
		return SetupWorkspacePlan{}, failSetup(SetupDirectoryFailed, errors.New("the directory is not empty and using it was not confirmed"))
	case report.Exists && !report.Empty && report.OwnerUID != owner.UID:
		return SetupWorkspacePlan{}, failSetup(SetupDirectoryFailed, fmt.Errorf("%s is not empty and does not belong to %s", r.Path, owner.Name))
	case !report.Btrfs && !r.AcceptNonBtrfs:
		return SetupWorkspacePlan{}, failSetup(SetupDirectoryFailed, errors.New("the directory is not on Btrfs and that was not confirmed"))
	}
	next := config
	next.Workspaces = append(append([]consoleconfig.Workspace{}, config.Workspaces...), consoleconfig.Workspace{ID: r.WorkspaceID, Path: r.Path})
	plan := SetupWorkspacePlan{
		Path: r.Path, WorkspaceID: r.WorkspaceID, Owner: owner, Inspection: report,
		CreateDir: !report.Exists, ChangeOwner: report.Exists && report.Empty && report.OwnerUID != owner.UID, Resume: resume,
		WritePaths: hostsetup.ExtraWritePaths(next), ConsoleConfig: hostsetup.ConsoleConfigPath,
		DropIn: filepath.Join(hostsetup.AnasdUnit+".d", hostsetup.WorkspaceWritePathsDropIn), NonBtrfsLosses: []string{},
	}
	if plan.WritePaths == nil {
		plan.WritePaths = []string{}
	}
	if !report.Btrfs {
		plan.NonBtrfsLosses = hostsetup.NonBtrfsLosses
	}
	plan.Digest = SetupDigest(map[string]any{"request": r, "create": plan.CreateDir, "chown": plan.ChangeOwner, "resume": resume, "paths": plan.WritePaths, "owner": owner})
	plan.StateDigest = workspaceStateDigest(report, owner, config.Workspaces)
	return plan, nil
}

// checkSetupCLI refuses an anas binary that someone other than root could
// have replaced, since it runs with the owner's identity in the workspace.
func checkSetupCLI(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || st.Uid != 0 || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("%s is not a root-owned executable that only root can change", path)
	}
	return nil
}

func (localSetupBackend) CreateWorkspace(ctx context.Context, policy SetupPolicy, r SetupWorkspaceRequest, b SetupBinding, log setupLog) (SetupWorkspaceResult, error) {
	plan, err := planWorkspace(policy, r)
	if err != nil {
		return SetupWorkspaceResult{}, err
	}
	if plan.Digest != b.PlanDigest || plan.StateDigest != b.StateDigest {
		return SetupWorkspaceResult{}, failSetup(SetupHostChanged, errors.New("the directory or the account changed after the plan"))
	}
	owner := plan.Owner
	initialized, err := initializeWorkspace(ctx, policy, r, plan, log)
	if err != nil {
		return SetupWorkspaceResult{}, err
	}
	if err := log.Phase("register"); err != nil {
		return SetupWorkspaceResult{}, err
	}
	config, reason := setupAvailable(policy)
	if reason != "" {
		return SetupWorkspaceResult{}, failSetup(SetupRegisterFailed, errors.New(reason))
	}
	fmt.Fprintf(log, "+ register %q at %s in %s\n", r.WorkspaceID, r.Path, hostsetup.ConsoleConfigPath)
	registration, err := hostsetup.RegisterWorkspace(hostsetup.ConsoleConfigPath, hostsetup.AnasdUnit, r.WorkspaceID, r.Path, config)
	if err != nil {
		return SetupWorkspaceResult{}, failSetup(SetupRegisterFailed, err)
	}
	if registration.ExtraPaths == nil {
		registration.ExtraPaths = []string{}
	}
	return SetupWorkspaceResult{
		Schema: SetupActionSchema, WorkspaceID: r.WorkspaceID, Path: r.Path, OwnerUID: owner.UID,
		Btrfs: initialized.Btrfs, DataIsSubvolume: initialized.DataIsSubvolume, Registered: true,
		WritePaths: registration.ExtraPaths, RestartRequired: registration.Active,
	}, nil
}

// runTransient runs one fixed command in a transient systemd service, as root
// or, with owner set, as that account. Output goes to the setup log; stdout
// can be captured instead.
func runTransient(ctx context.Context, log io.Writer, owner *hostsetup.Account, stdout io.Writer, command ...string) error {
	args := []string{"--quiet", "--wait", "--pipe", "--collect", "--service-type=exec", "--description=ANAS first-time setup"}
	if owner != nil {
		args = append(args, "--uid="+strconv.Itoa(owner.UID), "--gid="+strconv.Itoa(owner.GID),
			"--setenv=HOME="+owner.Home, "--setenv=USER="+owner.Name, "--setenv=LOGNAME="+owner.Name,
			"--setenv=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	}
	args = append(append(args, "--"), command...)
	fmt.Fprintf(log, "+ %s\n", strings.Join(command, " "))
	cmd := exec.CommandContext(ctx, systemdRun, args...)
	cmd.Stdout, cmd.Stderr = log, log
	if stdout != nil {
		cmd.Stdout = io.MultiWriter(stdout, log)
	}
	return cmd.Run()
}

type initializedWorkspace struct {
	OK              bool `json:"ok"`
	Btrfs           bool `json:"btrfs"`
	DataIsSubvolume bool `json:"data_is_subvolume"`
}

// initializeWorkspace creates the directory for the owner and runs
// `anas init` as the owner. A resumed plan has nothing left to do here, and
// reports the existing workspace instead.
func initializeWorkspace(ctx context.Context, policy SetupPolicy, r SetupWorkspaceRequest, plan SetupWorkspacePlan, log setupLog) (initializedWorkspace, error) {
	if plan.Resume {
		fmt.Fprintf(log, "+ %s is already a workspace of %s; registering it\n", r.Path, plan.Owner.Name)
		var st syscall.Stat_t
		subvolume := syscall.Stat(filepath.Join(r.Path, "data"), &st) == nil && st.Ino == 256 && plan.Inspection.Btrfs
		return initializedWorkspace{OK: true, Btrfs: plan.Inspection.Btrfs, DataIsSubvolume: subvolume}, nil
	}
	owner := plan.Owner
	if err := log.Phase("create-directory"); err != nil {
		return initializedWorkspace{}, err
	}
	ownerSpec := strconv.Itoa(owner.UID) + ":" + strconv.Itoa(owner.GID)
	if plan.CreateDir {
		if err := runTransient(ctx, log, nil, nil, "/bin/mkdir", "-p", "-m", "0755", "--", r.Path); err != nil {
			return initializedWorkspace{}, failSetup(SetupDirectoryFailed, err)
		}
	}
	if plan.CreateDir || plan.ChangeOwner {
		if err := runTransient(ctx, log, nil, nil, "/bin/chown", ownerSpec, "--", r.Path); err != nil {
			return initializedWorkspace{}, failSetup(SetupDirectoryFailed, err)
		}
	}
	if err := log.Phase("initialize"); err != nil {
		return initializedWorkspace{}, err
	}
	var stdout bytes.Buffer
	if err := runTransient(ctx, log, &owner, &stdout, policy.CLI, "init", r.Path, "-y", "--json"); err != nil {
		return initializedWorkspace{}, failSetup(SetupInitFailed, err)
	}
	initialized, err := lastJSONDocument[initializedWorkspace](stdout.Bytes())
	if err != nil || !initialized.OK {
		return initializedWorkspace{}, failSetup(SetupInitFailed, errors.New("anas init did not report success"))
	}
	if info, err := os.Stat(filepath.Join(r.Path, ".anas")); err != nil || !info.IsDir() {
		return initializedWorkspace{}, failSetup(SetupInitFailed, errors.New("the workspace state directory is missing after anas init"))
	}
	return initialized, nil
}

// lastJSONDocument decodes the last JSON value on stdout; the CLI prints its
// result document indented.
func lastJSONDocument[T any](out []byte) (T, error) {
	var last T
	found := false
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var value T
		if err := decoder.Decode(&value); err == io.EOF {
			break
		} else if err != nil {
			return last, err
		}
		last, found = value, true
	}
	if !found {
		return last, errors.New("no JSON document")
	}
	return last, nil
}

type fileSetupLog struct {
	file  *os.File
	phase func(string) error
}

func (l *fileSetupLog) Write(p []byte) (int, error) {
	if l.file != nil {
		_, _ = l.file.Write(p)
	}
	return len(p), nil
}

func (l *fileSetupLog) Phase(name string) error {
	fmt.Fprintf(l, "\n== %s\n", name)
	return l.phase(name)
}

func (l *fileSetupLog) Close() error {
	if l.file == nil {
		return nil
	}
	return l.file.Close()
}

// openSetupLog opens the job's log file. Without a usable file the action
// still runs; only the console's detailed output is missing.
func openSetupLog(jobID string, phase func(string) error) *fileSetupLog {
	log := &fileSetupLog{phase: phase}
	if !setupJobID.MatchString(jobID) || os.MkdirAll(SetupLogDir, 0700) != nil {
		return log
	}
	file, err := os.OpenFile(filepath.Join(SetupLogDir, jobID+".log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0600)
	if err == nil {
		log.file = file
	}
	return log
}

// workspaceStateDigest binds the confirmation to what the plan decided from:
// the directory, the owner and the registered workspaces. Free space is only
// shown to the operator; it changes whenever anything on the same filesystem
// writes, which would make every confirmation on a busy host fail.
func workspaceStateDigest(report hostsetup.PathReport, owner hostsetup.Account, workspaces []consoleconfig.Workspace) string {
	report.FreeBytes = 0
	return SetupDigest(map[string]any{"inspection": report, "owner": owner, "workspaces": workspaces})
}
