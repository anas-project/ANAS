package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/hostsetup"
)

// The terminal anas command reaches anasd through this socket
// (docs/architecture/cli-via-anasd.md). systemd creates the directory as a
// RuntimeDirectory of anasd.service; a non-root install has none and keeps
// running the CLI directly.
const (
	localSocketDirectory = "/run/anas/cli"
	localSocketName      = "anasd.sock"
	localSocketGroup     = "anas"
)

// localSocketDirectoryFromEnv returns the socket directory when systemd
// provided it for this service, or "" when the socket is not configured.
func localSocketDirectoryFromEnv(runtimeDirectories string) string {
	if slices.Contains(strings.Split(runtimeDirectories, ":"), localSocketDirectory) {
		return localSocketDirectory
	}
	return ""
}

// listenLocalSocket opens dir/anasd.sock for root and the anas group. Without
// the group only root may connect. dir must be a root-owned directory created
// for this service, so an old socket file left in it is ours to replace.
func listenLocalSocket(dir string) (net.Listener, int, error) {
	gid, dirMode, socketMode := -1, fs.FileMode(0o700), fs.FileMode(0o600)
	if group, err := user.LookupGroup(localSocketGroup); err == nil {
		if parsed, parseErr := strconv.Atoi(group.Gid); parseErr == nil {
			gid, dirMode, socketMode = parsed, 0o750, 0o660
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, -1, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(stat.Uid) != os.Geteuid() {
		return nil, -1, fmt.Errorf("%s is not a directory owned by anasd", dir)
	}
	owner := gid // -1 leaves the group unchanged: root only
	if err := os.Chown(dir, os.Geteuid(), owner); err != nil {
		return nil, -1, err
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return nil, -1, err
	}
	path := filepath.Join(dir, localSocketName)
	if old, err := os.Lstat(path); err == nil {
		if old.Mode().Type() != fs.ModeSocket {
			return nil, -1, fmt.Errorf("%s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, -1, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, -1, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, -1, err
	}
	if err := errors.Join(os.Chown(path, os.Geteuid(), owner), os.Chmod(path, socketMode)); err != nil {
		listener.Close()
		return nil, -1, err
	}
	return listener, gid, nil
}

// localPeer identifies the connecting process. Root and anas group members
// are allowed; anyone else who reaches the socket gets a 403 explaining why.
func localPeer(uid uint32, anasGID int, lookup func(uid uint32) (*user.User, error)) httpapi.LocalPeer {
	peer := httpapi.LocalPeer{UID: uid, Name: strconv.FormatUint(uint64(uid), 10)}
	account, err := lookup(uid)
	if err == nil {
		peer.Name = account.Username
	}
	if uid == 0 {
		peer.Allowed = true
		return peer
	}
	if err != nil || anasGID < 0 {
		return peer
	}
	groups, err := account.GroupIds()
	peer.Allowed = err == nil && slices.Contains(groups, strconv.Itoa(anasGID))
	return peer
}

// workspaceTerminalOwner reports the workspace directory's owner and whether
// it may use the terminal socket, so the console can ask the owner to join
// the anas group (TERMINAL-R-022). Root-owned workspaces and hosts without
// the group report nothing.
func workspaceTerminalOwner(path string) *httpapi.TerminalOwner {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid == 0 {
		return nil
	}
	if _, err := user.LookupGroup(localSocketGroup); err != nil {
		return nil
	}
	account, err := lookupUID(stat.Uid)
	if err != nil {
		return nil
	}
	return &httpapi.TerminalOwner{Account: account.Username, InAnasGroup: hostsetup.GroupMember(localSocketGroup, account.Username)}
}

func lookupUID(uid uint32) (*user.User, error) {
	return user.LookupId(strconv.FormatUint(uint64(uid), 10))
}

func serveLocalSocket(ctx context.Context, listener net.Listener, anasGID int, handler http.Handler, logger *log.Logger) error {
	server := newHTTPServer("", httpapi.LocalPeerOnly(handler))
	server.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		uid, err := socketPeerUID(conn)
		if err != nil {
			return httpapi.WithLocalPeer(ctx, httpapi.LocalPeer{})
		}
		return httpapi.WithLocalPeer(ctx, localPeer(uid, anasGID, lookupUID))
	}
	if logger != nil {
		logger.Printf("terminal listener %s", listener.Addr())
	}
	return serveUntilDone(ctx, server, listener, "terminal socket")
}

// serveUntilDone serves until ctx ends, then shuts the server down.
func serveUntilDone(ctx context.Context, server *http.Server, listener net.Listener, name string) error {
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	select {
	case err := <-result:
		if ctx.Err() == nil {
			return fmt.Errorf("%s stopped: %w", name, err)
		}
		return nil
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return err
	}
	if err := <-result; err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}

// runTogether runs every service until the first one returns, then stops the
// rest and reports the first error.
func runTogether(ctx context.Context, services ...func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(services))
	for _, service := range services {
		go func() { results <- service(ctx) }()
	}
	var first error
	for range services {
		err := <-results
		cancel()
		if first == nil {
			first = err
		}
	}
	return first
}
