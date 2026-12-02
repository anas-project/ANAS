package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleclient"
)

func TestLocalSocketDirectoryComesFromSystemd(t *testing.T) {
	if got := localSocketDirectoryFromEnv("/run/anas/confirmations:/run/anas/cli"); got != localSocketDirectory {
		t.Fatalf("with runtime directory = %q", got)
	}
	for _, env := range []string{"", "/run/anas/confirmations", "/run/anas/cli2"} {
		if got := localSocketDirectoryFromEnv(env); got != "" {
			t.Fatalf("%q = %q", env, got)
		}
	}
}

func TestLocalPeerAllowsRootAndAnasGroupMembers(t *testing.T) {
	accounts := map[uint32]*user.User{0: {Username: "root"}, 1000: {Username: "nan"}, 1001: {Username: "guest"}}
	lookup := func(uid uint32) (*user.User, error) {
		if account, ok := accounts[uid]; ok {
			return account, nil
		}
		return nil, errors.New("unknown user")
	}
	if peer := localPeer(0, -1, lookup); !peer.Allowed || peer.Name != "root" {
		t.Fatalf("root = %#v", peer)
	}
	if peer := localPeer(1000, -1, lookup); peer.Allowed {
		t.Fatalf("without an anas group only root may connect: %#v", peer)
	}
	if peer := localPeer(4242, 999, lookup); peer.Allowed || peer.Name != "4242" {
		t.Fatalf("unknown uid = %#v", peer)
	}
}

// The socket answers over HTTP and turns away a peer that is neither root nor
// in the anas group with a reason the terminal can show.
func TestLocalSocketServesAndRejectsOutsiders(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root is always allowed")
	}
	dir, err := os.MkdirTemp("", "anasd-sock") // short path: sun_path is ~100 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, localSocketName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := listenLocalSocket(dir); err == nil {
		t.Fatal("a regular file in place of the socket must not be replaced")
	}
	os.Remove(filepath.Join(dir, localSocketName))
	listener, gid, err := listenLocalSocket(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dir, localSocketName))
	if err != nil || info.Mode().Type() != fs.ModeSocket || gid < 0 && info.Mode().Perm() != 0o600 {
		t.Fatalf("socket = %v %v", info, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	go func() { done <- serveLocalSocket(ctx, listener, gid, handler, nil) }()
	_, err = consoleclient.NewLocal(filepath.Join(dir, localSocketName)).Get(context.Background(), "/api/v1/system")
	var problem *consoleclient.ProblemError
	if !errors.As(err, &problem) || problem.Code != "local_peer_forbidden" {
		t.Fatalf("outsider = %v", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRunTogetherStopsTheRestAfterTheFirst(t *testing.T) {
	boom := errors.New("boom")
	err := runTogether(context.Background(),
		func(context.Context) error { return boom },
		func(ctx context.Context) error { <-ctx.Done(); return nil })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
