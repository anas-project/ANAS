//go:build linux

package runtimeguard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

// An fd-anchored pathname avoids sockaddr_un's short name limit without
// truncating or hashing the administrator-selected workspace path.
func socketAddress(path string) (string, func(), error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != SocketName {
		return "", nil, ErrGuard
	}
	fd, err := unix.Open(filepath.Dir(path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, ErrGuard
	}
	return "/proc/self/fd/" + strconv.Itoa(fd) + "/" + SocketName, func() { unix.Close(fd) }, nil
}

func credentials(c *net.UnixConn) (*unix.Ucred, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return nil, ErrGuard
	}
	var p *unix.Ucred
	var inner error
	err = raw.Control(func(fd uintptr) { p, inner = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
	if err != nil || inner != nil || p == nil {
		return nil, ErrGuard
	}
	return p, nil
}
func verifyServer(c *net.UnixConn, pid int, uid uint32) error {
	p, err := credentials(c)
	if err != nil || pid <= 1 || p.Pid != int32(pid) || p.Uid != uid {
		return ErrGuard
	}
	return nil
}

func verifyStatusServer(c *net.UnixConn, uid uint32) error {
	p, e := credentials(c)
	if e != nil || uid == 0 || p.Uid != uid {
		return ErrGuard
	}
	return nil
}

type fence struct {
	mu                         sync.Mutex
	nonce, generation, policy  string
	released                   bool
	minFree                    uint64
	spaceKnown, space, running bool
}

func (f *fence) apply(q Request) error {
	if q == (Request{}) {
		return nil
	}
	if q.Nonce != f.nonce {
		return ErrGuard
	}
	if q.Revoke {
		f.released = false
		return nil
	}
	if !digest.MatchString(q.Generation) || !digest.MatchString(q.LimitsDigest) || q.MinFreeBytes == 0 || !q.Release {
		return ErrGuard
	}
	// A running payload cannot be retargeted to another generation/policy.
	if f.generation != "" && (f.generation != q.Generation || f.policy != q.LimitsDigest || f.minFree != q.MinFreeBytes) {
		return ErrGuard
	}
	f.generation, f.policy, f.minFree = q.Generation, q.LimitsDigest, q.MinFreeBytes
	f.released = true
	return nil
}
func (f *fence) status() Status {
	return Status{Nonce: f.nonce, Generation: f.generation, LimitsDigest: f.policy, Released: f.released, SpaceKnown: f.spaceKnown, SpaceOK: f.space, Running: f.running}
}

func available(file *os.File) (uint64, error) {
	var s unix.Statfs_t
	if unix.Fstatfs(int(file.Fd()), &s) != nil || s.Bsize <= 0 || s.Bavail > ^uint64(0)/uint64(s.Bsize) {
		return 0, ErrGuard
	}
	return s.Bavail * uint64(s.Bsize), nil
}

func availableAll(files []*os.File) (uint64, error) {
	if len(files) == 0 {
		return 0, ErrGuard
	}
	minimum := ^uint64(0)
	for _, file := range files {
		free, err := available(file)
		if err != nil {
			return 0, err
		}
		if free < minimum {
			minimum = free
		}
	}
	return minimum, nil
}

// Reap orphaned helper processes without racing exec.Cmd.Wait for the main
// engine. Only children adopted by this PID 1 can be waited for here.
func reapAdopted(mainPID int) {
	tasks, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return
	}
	for _, task := range tasks {
		raw, err := os.ReadFile("/proc/self/task/" + task.Name() + "/children")
		if err != nil {
			continue
		}
		for _, name := range strings.Fields(string(raw)) {
			pid, err := strconv.Atoi(name)
			if err != nil || pid <= 1 || pid == mainPID {
				continue
			}
			var status unix.WaitStatus
			_, _ = unix.Wait4(pid, &status, unix.WNOHANG, nil)
		}
	}
}

// Run must be container PID 1. kill(-1) below is then confined to this PID
// namespace and covers descendants that changed their own process group.
func Run(ctx context.Context, socket, downloads, binary string, args []string) error {
	return run(ctx, socket, downloads, binary, args, uint32(os.Geteuid()))
}

// RunWithObserver grants a distinct controller status reads, never release or
// revoke authority. Its UID is supplied by a protected runtime receipt.
func RunWithObserver(ctx context.Context, socket, downloads, binary string, args []string, observer uint32, additionalDownloads ...string) error {
	if observer == 0 || observer == ^uint32(0) {
		return ErrGuard
	}
	return run(ctx, socket, downloads, binary, args, observer, additionalDownloads...)
}

func run(ctx context.Context, socket, downloads, binary string, args []string, observer uint32, additionalDownloads ...string) error {
	if ctx == nil || os.Getpid() != 1 || os.Geteuid() == 0 || !filepath.IsAbs(socket) || !filepath.IsAbs(downloads) || !filepath.IsAbs(binary) {
		return ErrGuard
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Pin every approved writable purpose, not only the personal quota target.
	// A shared mount can live on another filesystem; neither a full shared
	// device nor an observation failure may be hidden by personal free space.
	paths := append([]string{downloads}, additionalDownloads...)
	if len(paths) > 16 {
		return ErrGuard
	}
	directories := []*os.File{}
	defer func() {
		for _, directory := range directories {
			directory.Close()
		}
	}()
	seen := map[string]bool{}
	for _, name := range paths {
		if !filepath.IsAbs(name) || filepath.Clean(name) != name || seen[name] {
			return ErrGuard
		}
		seen[name] = true
		directory, err := os.Open(name)
		if err != nil {
			return ErrGuard
		}
		directories = append(directories, directory)
		info, err := directory.Stat()
		if err != nil || !info.IsDir() {
			return ErrGuard
		}
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	state := &fence{nonce: hex.EncodeToString(random[:])}
	// Only a stale socket from this same uid may be removed on restart.
	if info, e := os.Lstat(socket); e == nil {
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || info.Mode()&os.ModeSocket == 0 || st.Uid != uint32(os.Geteuid()) || os.Remove(socket) != nil {
			return ErrGuard
		}
	} else if !os.IsNotExist(e) {
		return ErrGuard
	}
	address, closeAddress, err := socketAddress(socket)
	if err != nil {
		return err
	}
	defer closeAddress()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		return ErrGuard
	}
	defer listener.Close()
	// The service identity may read status; only root can release the fence.
	if os.Chmod(socket, 0600) != nil {
		return ErrGuard
	}
	if observer != uint32(os.Geteuid()) && fileaccess.AllowSocketController(socket, observer) != nil {
		return ErrGuard
	}
	closeOnCancel := context.AfterFunc(ctx, func() { listener.Close() })
	defer closeOnCancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := listener.AcceptUnix()
			if err != nil {
				cancel()
				return
			}
			c.SetDeadline(time.Now().Add(time.Second))
			p, e := credentials(c)
			if e != nil || !((p.Uid == 0 && p.Gid == 0) || p.Uid == observer || (p.Uid == uint32(os.Geteuid()) && p.Gid == uint32(os.Getegid()))) {
				c.Close()
				continue
			}
			q, e := DecodeRequest(c)
			// The service account may inspect the bound proof. Only root can
			// release or revoke it; reading a nonce grants no write authority.
			if q != (Request{}) && (p.Uid != 0 || p.Gid != 0) {
				e = ErrGuard
			}
			if e == nil {
				state.mu.Lock()
				e = state.apply(q)
				free, err := availableAll(directories)
				state.spaceKnown = err == nil
				state.space = err == nil && state.minFree > 0 && free >= state.minFree
				if e == nil {
					json.NewEncoder(c).Encode(state.status())
				}
				state.mu.Unlock()
			}
			c.Close()
		}
	}()
	defer func() { cancel(); listener.Close(); <-done }()
	var child *exec.Cmd
	exited := make(chan error, 1)
	paused := false
	childSignals := make(chan os.Signal, 1)
	signal.Notify(childSignals, syscall.SIGCHLD)
	defer signal.Stop(childSignals)
	// On any exit PID 1 kills the remaining namespace; stop first to prevent
	// untrusted signal handlers from extending writes during shutdown.
	defer func() { unix.Kill(-1, unix.SIGSTOP); unix.Kill(-1, unix.SIGKILL) }()
	ticker := time.NewTicker(PollInterval)
	defer ticker.Stop()
	for {
		state.mu.Lock()
		free, e := availableAll(directories)
		state.spaceKnown = e == nil
		state.space = e == nil && state.minFree > 0 && free >= state.minFree
		allowed := state.space && state.released
		if !allowed && child != nil && !paused {
			if unix.Kill(-1, unix.SIGSTOP) != nil {
				state.mu.Unlock()
				return ErrGuard
			}
			paused = true
			state.running = false
		}
		if allowed && child == nil {
			child = exec.CommandContext(context.WithoutCancel(ctx), binary, args...)
			child.Env = []string{"PATH=/usr/bin:/bin", "HOME=/state", "TMPDIR=/tmp"}
			child.Stdout = os.Stdout
			child.Stderr = os.Stderr
			if child.Start() != nil {
				state.mu.Unlock()
				return ErrGuard
			}
			state.running = true
			go func() { exited <- child.Wait() }()
		} else if allowed && child != nil && paused {
			if unix.Kill(-1, unix.SIGCONT) != nil {
				state.mu.Unlock()
				return ErrGuard
			}
			paused = false
			state.running = true
		}
		state.mu.Unlock()
		select {
		case <-ctx.Done():
			if child != nil && !paused {
				return finishCanceledPayload(ctx, func() error { return child.Process.Signal(syscall.SIGTERM) }, exited, 5*time.Second)
			}
			if child == nil && context.Cause(ctx) == ErrShutdownRequested {
				return nil
			}
			return ctx.Err()
		case err := <-exited:
			return payloadExitResult(ctx, err)
		case <-childSignals:
			if child != nil {
				reapAdopted(child.Process.Pid)
			}
		case <-ticker.C:
		}
	}
}
