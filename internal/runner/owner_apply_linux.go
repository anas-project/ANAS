package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/modulestore"
	"golang.org/x/sys/unix"
)

const OwnerApplyFlag = "--workspace-owner-apply"

type ownerApplySink struct{ *json.Encoder }

func (s ownerApplySink) Progress(v application.ProgressEvent) {
	s.Encode(ownerApplyEvent{Progress: &v})
}
func (s ownerApplySink) Warning(v application.WarningEvent) { s.Encode(ownerApplyEvent{Warning: &v}) }
func (s ownerApplySink) Log(v application.LogEvent)         { s.Encode(ownerApplyEvent{Log: &v}) }

// ownerApplyProcess runs the worker as the workspace owner but keeps the file
// capabilities an apply needs: Modules declare temporary directories and
// request mounts owned by other UIDs, and an earlier deployment without Gopeed
// left root-owned state and Module data that this one must read and replace.
// They are ambient so that Hooks, which otherwise run as root, inherit them.
// This grants nothing new: the account must already be in the Docker group.
func ownerApplyProcess(cred *syscall.Credential) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Credential: cred, Pdeathsig: syscall.SIGKILL,
		AmbientCaps: []uintptr{unix.CAP_CHOWN, unix.CAP_DAC_OVERRIDE, unix.CAP_FOWNER},
	}
}

// The parent, anasd or a terminal command running as root, holds the exclusive
// lock and any confirmation was consumed there. This subprocess inherits no
// parent environment, session, or open store.
func RunOwnerApply() error {
	var in ownerApplyInput
	input := json.NewDecoder(os.Stdin)
	if os.Geteuid() == 0 || os.Getuid() != os.Geteuid() || input.Decode(&in) != nil {
		return os.ErrPermission
	}
	var st unix.Stat_t
	if unix.Lstat(in.Workspace, &st) != nil || int(st.Uid) != os.Geteuid() || int(st.Gid) != os.Getegid() || st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return os.ErrPermission
	}
	// Root commands read the temporary registry after this process exits.
	hostStateUID = func() int { return 0 }
	sink := ownerApplySink{json.NewEncoder(os.Stdout)}
	svc := NewWorkspaceDeploymentServiceWithEvents(in.Workspace, sink).(*workspaceDeploymentPlanApplication)
	svc.moduleRoot = func() (string, error) { return in.Modules, nil }
	// A terminal command has no console plan to compare against. It keeps the
	// caller's own answer: this process has no terminal to ask on.
	svc.terminal = in.Terminal
	relay := ownerBridgeCall(func(args []string) error {
		if err := sink.Encode(ownerApplyEvent{Bridge: args}); err != nil {
			return err
		}
		var ok bool
		if input.Decode(&ok) != nil || !ok {
			return os.ErrPermission
		}
		return nil
	})
	ctx := context.WithValue(context.Background(), ownerBridgeKey{}, relay)
	var event ownerApplyEvent
	var err error
	switch {
	case in.Apply != nil:
		in.Apply.Confirmed = in.Confirmed
		var result application.ApplyResult
		result, err = svc.applyLocked(ctx, *in.Apply, false)
		event.Apply = &result
	case in.Lifecycle != nil:
		in.Lifecycle.Confirmed = in.Confirmed
		var result application.LifecycleResult
		result, err = svc.executeLifecycleLocked(ctx, *in.Lifecycle)
		event.Lifecycle = &result
	case in.Rollback != nil:
		in.Rollback.Confirmed = in.Confirmed
		var result application.RollbackResult
		result, err = svc.rollbackLocked(ctx, *in.Rollback)
		event.Rollback = &result
	default:
		return os.ErrInvalid
	}
	if err != nil {
		failure, ok := application.ErrorOf(err)
		if !ok {
			failure = &application.Error{Code: "apply_failed"}
		}
		clean := *failure
		clean.Cause = nil
		return sink.Encode(ownerApplyEvent{Failure: &clean})
	}
	return sink.Encode(event)
}

// Transfer only known private workspace entries created by earlier root
// operations. Never recurse through application data or follow links.
func prepareOwnerFiles(workspace string, uid, gid int) error {
	fd, err := unix.Open(workspace, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var root unix.Stat_t
	if unix.Fstat(fd, &root) != nil || int(root.Uid) != uid || int(root.Gid) != gid || uid <= 0 || gid <= 0 {
		return os.ErrPermission
	}
	names := []string{"config.yml", ".anas/config-managed.yml", ".anas/secrets.yml", ".anas/local-admins.yml", ".anas/runtime-state/", ".anas/runtime-state/deployments/", ".anas/runtime-state/shared/", ".anas/runtime-secrets/", ".anas/runtime-secrets/local-admins/", ".anas/state/runtime-issues.json", ".anas/state/runtime-issues.json.lock"}
	// Existing bootstrap password projections are atomically replaced by
	// materializeLocalAccounts. Only the parent directory must be writable.
	admins, err := loadLocalAdminState(stateDir(workspace))
	if err != nil {
		return err
	}
	for _, account := range admins.Accounts {
		if !localAdminUsernamePattern.MatchString(account.Module) {
			return os.ErrPermission
		}
		names = append(names, ".anas/runtime-secrets/local-admins/"+account.Module+"/")
	}
	for _, name := range names {
		f, err := unix.Openat2(fd, name, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
		if errors.Is(err, unix.ENOENT) {
			continue
		}
		if err != nil {
			return err
		}
		var st unix.Stat_t
		err = unix.Fstat(f, &st)
		dir := strings.HasSuffix(name, "/")
		if err == nil && ((dir && st.Mode != unix.S_IFDIR|0700) || (!dir && (st.Mode != unix.S_IFREG|0600 || st.Nlink != 1)) || (st.Uid != 0 && int(st.Uid) != uid)) {
			err = os.ErrPermission
		}
		if err == nil && st.Uid == 0 {
			err = unix.Fchown(f, uid, gid)
		}
		unix.Close(f)
		if err != nil {
			return fmt.Errorf("workspace metadata %s: %w", name, err)
		}
	}
	return nil
}

// Only dereference the immutable store's direct links. The worker has no
// access to other cache files. The original module view remains unchanged.
func copyOwnerView(src, dst string, gid int) error {
	cache, err := modulestore.DefaultCacheRoot()
	if err != nil {
		return err
	}
	view := filepath.Dir(src)
	if filepath.Dir(view) != filepath.Join(cache, "views", "sha256") || filepath.Base(src) != "modules" || len(filepath.Base(view)) != 64 {
		return ownerUnavailable(fmt.Sprintf("Module packages %s are outside the Module cache %s; Gopeed can only be deployed from installed packages, so omit development roots, and when anasd is not running set ANAS_MODULE_CACHE to its cache directory", src, cache))
	}
	for _, kind := range []string{"modules", "contracts"} {
		dir := filepath.Join(view, kind)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			link := filepath.Join(dir, entry.Name())
			target, err := filepath.EvalSymlinks(link)
			if err != nil || !strings.HasPrefix(target, filepath.Join(cache, "unpacked", "sha256")+"/") {
				return os.ErrPermission
			}
			if err = os.CopyFS(filepath.Join(dst, kind, entry.Name()), os.DirFS(target)); err != nil {
				return err
			}
		}
	}
	// Keep the outer directory closed until every copy is complete.
	// Root owns these templates. Preserve owner write bits so copies in the
	// deployment staging directory can be rendered by their new owner.
	if err := filepath.WalkDir(dst, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dst {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() && !info.Mode().IsRegular() {
			return os.ErrPermission
		}
		if d.IsDir() || info.Mode()&0111 != 0 {
			return os.Chmod(path, 0755)
		}
		return os.Chmod(path, 0644)
	}); err != nil {
		return err
	}
	if err := os.Chown(dst, 0, gid); err != nil {
		return err
	}
	return os.Chmod(dst, 0710)
}

// runAsOwner runs one operation in a process of the workspace owner. The
// caller holds the exclusive lock.
func (s *workspaceDeploymentPlanApplication) runAsOwner(ctx context.Context, uid, gid int, payload ownerApplyInput) (ownerApplyEvent, error) {
	var zero ownerApplyEvent
	account, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return zero, err
	}
	groups, err := account.GroupIds()
	if err != nil {
		return zero, err
	}
	cred := &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}
	// Docker access must already belong to the workspace owner.
	var sock unix.Stat_t
	if unix.Lstat("/var/run/docker.sock", &sock) != nil || sock.Mode&unix.S_IFMT != unix.S_IFSOCK || sock.Gid == 0 {
		return zero, ownerUnavailable("Gopeed is deployed as the workspace owner, but /var/run/docker.sock is missing or not assigned to the docker group")
	}
	for _, g := range groups {
		if g == strconv.Itoa(int(sock.Gid)) {
			cred.Groups = []uint32{sock.Gid}
		}
	}
	if len(cred.Groups) == 0 {
		return zero, ownerUnavailable(fmt.Sprintf("Gopeed is deployed as the workspace owner, but %s cannot use Docker; run `sudo usermod -aG docker %s` and try again", account.Username, account.Username))
	}
	// Start, restart and rollback use the deployment's own frozen Modules.
	if payload.Apply != nil {
		root, err := s.moduleRoot()
		if err != nil {
			return zero, err
		}
		tmp, err := os.MkdirTemp("", "anas-owner-view-")
		if err != nil {
			return zero, err
		}
		defer os.RemoveAll(tmp)
		if err = copyOwnerView(root, tmp, gid); err != nil {
			return zero, err
		}
		payload.Modules = filepath.Join(tmp, "modules")
	}
	if err = prepareOwnerFiles(s.workspace, uid, gid); err != nil {
		return zero, deploymentApplicationError("owner_files_failed", err)
	}
	payload.Workspace, payload.Terminal = s.workspace, !s.daemon
	exe, err := os.Executable()
	if err != nil {
		return zero, err
	}
	cmd := exec.CommandContext(ctx, exe, OwnerApplyFlag)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	cmd.SysProcAttr = ownerApplyProcess(cred)
	in, err := cmd.StdinPipe()
	if err != nil {
		return zero, err
	}
	defer in.Close()
	input := json.NewEncoder(in)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return zero, err
	}
	if err = cmd.Start(); err != nil {
		return zero, deploymentApplicationError("owner_start_failed", err)
	}
	if err = input.Encode(payload); err != nil {
		in.Close()
		cmd.Wait()
		return zero, err
	}
	decoder := json.NewDecoder(out)
	var last ownerApplyEvent
	for {
		var e ownerApplyEvent
		if err = decoder.Decode(&e); err != nil {
			break
		}
		switch {
		case e.Bridge != nil:
			// NoNewPrivileges prevents a non-root child from acquiring CAP_NET_ADMIN.
			// Only the fixed bridge helper runs on the parent side.
			ok := validOwnerBridge(e.Bridge) && runHostNetHelperContext(ctx, restrictedBaseProcessEnvironment(), nil, e.Bridge...) == nil
			if err = input.Encode(ok); err != nil {
				in.Close()
			}
		case e.Progress != nil:
			s.events.Progress(*e.Progress)
		case e.Warning != nil:
			s.events.Warning(*e.Warning)
		case e.Log != nil:
			s.events.Log(*e.Log)
		default:
			last = e
		}
	}
	out.Close()
	in.Close()
	if waitErr := cmd.Wait(); waitErr != nil {
		return zero, deploymentApplicationError("owner_worker_failed", waitErr)
	}
	if err != io.EOF {
		return zero, deploymentApplicationError("owner_protocol_failed", err)
	}
	if last.Failure != nil {
		// The daemon log keeps only these phrases; a terminal shows the message.
		for _, reason := range []string{"permission denied", "no such file or directory", "operation not permitted", "read-only file system", "invalid Gopeed Hook configuration or binding"} {
			if s.daemon && strings.Contains(last.Failure.Message, reason) {
				fmt.Fprintln(os.Stderr, "owner apply:", last.Failure.Code, reason)
				break
			}
		}
		return zero, last.Failure
	}
	return last, nil
}

// The helper independently validates the interface, addresses and routes.
// Never accept executable paths, namespaces, or additional operations.
func validOwnerBridge(args []string) bool {
	if slices.Equal(args, []string{"bridge", "down", "--name", macvlanBridgeName}) {
		return true
	}
	return (len(args) == 8 || len(args) == 10 && args[8] == "--route") &&
		slices.Equal(args[:5], []string{"bridge", "up", "--name", macvlanBridgeName, "--parent"}) && args[6] == "--address"
}
