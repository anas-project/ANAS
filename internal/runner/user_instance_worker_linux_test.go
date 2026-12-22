package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == RegistryWorkerFlag {
		// Exercise the shipped daemon dispatch, including its unprivileged
		// process environment, instead of emulating the worker in this test.
		daemon := "/anasd"
		uid := 12345
		if exe, err := os.Executable(); err == nil && exe == "/inputs/bin/runner-docker.test" {
			marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
			if err != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" {
				os.Exit(5)
			}
			uid, daemon = 1000, "/inputs/bin/anasd"
		}
		if os.Geteuid() != uid || os.Getegid() != uid || len(os.Environ()) != 0 {
			os.Exit(2)
		}
		if groups, err := os.Getgroups(); err != nil || len(groups) != 0 {
			os.Exit(3)
		}
		_ = syscall.Exec(daemon, os.Args, []string{})
		os.Exit(4)
	}
	os.Exit(m.Run())
}

func TestUserInstanceOwnerWorker(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("ANAS_TEST_INSTANCE_OWNER") != "isolated" {
		t.Skip("requires isolated Linux root fixture")
	}
	const owner = 12345
	const anchor = "11111111-1111-1111-1111-111111111111"
	workspace, err := os.MkdirTemp("/tmp", "uinst-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(workspace)
	for _, dir := range []string{workspace, stateDir(workspace), filepath.Join(stateDir(workspace), "state"), dataDir(workspace)} {
		if os.MkdirAll(dir, 0700) != nil || os.Chown(dir, owner, owner) != nil {
			t.Fatal("workspace fixture")
		}
	}
	dir := stateDir(workspace)
	for _, name := range []string{"runtime-state", "shared", "app", "communications"} {
		dir = filepath.Join(dir, name)
		if os.Mkdir(dir, 0700) != nil || os.Chown(dir, owner, owner) != nil {
			t.Fatal("ipc fixture")
		}
	}
	lock := filepath.Join(stateDir(workspace), "state/lock")
	if os.WriteFile(lock, nil, 0600) != nil || os.Chown(lock, owner, owner) != nil {
		t.Fatal("lock fixture")
	}
	s := workspaceManagedInstances{workspace: workspace}
	fail := errors.New("simulated container failure")
	attempts := 0
	var initial instanceObjects
	var first string
	ops := instanceProvisioning{
		authorize: func(context.Context, string) error { return nil },
		directory: func(_ context.Context, person, id string) error {
			if first == "" {
				first = id
			}
			if id != first || person != anchor || os.Geteuid() != 0 {
				t.Fatal("identity changed")
			}
			return nil
		},
		tokenAuth: true,
		container: func(context.Context, string, string, string) error {
			raw, err := registryAccess(t.Context(), workspace, "app", registryChange{PrepareAnchor: anchor, PrepareID: first})
			var objects instanceObjects
			if err != nil || json.Unmarshal(raw, &objects) != nil || objects.GID != owner || objects.Directories[0].Inode == 0 {
				t.Fatal("prepare", err)
			}
			if attempts == 0 {
				initial = objects
			} else if initial != objects {
				t.Fatal("new objects on retry")
			}
			attempts++
			if attempts == 1 {
				return fail
			}
			return nil
		},
	}
	run := func() (string, error) { return s.provision(t.Context(), "app", anchor, 2, ops) }
	if id, err := run(); id != "" || !errors.Is(err, fail) {
		t.Fatal("failed step", id, err)
	}
	path := filepath.Join(dataDir(workspace), ".user-instances", "app", "registry.json")
	for _, p := range []string{lock, path, filepath.Join(filepath.Dir(path), "tokens", first+".json")} {
		info, err := os.Lstat(p)
		if err != nil || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != owner || info.Sys().(*syscall.Stat_t).Gid != owner {
			t.Fatal("wrong owner or mode", p, err)
		}
	}
	failed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := userinstance.DecodeRegistry(failed, "app")
	if err != nil || reg.People[anchor].Failure != "container_failed" {
		t.Fatal(reg, err)
	}
	for range 2 {
		if id, err := run(); err != nil || id != first {
			t.Fatal(id, err)
		}
	}
	if attempts != 2 {
		t.Fatal(attempts)
	}
	if _, e := registryAccess(t.Context(), workspace, "app", registryChange{PrepareAnchor: anchor, PrepareID: first}); e == nil {
		t.Fatal("reprepared ready instance")
	}
	ready, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registryAccess(t.Context(), workspace, "app", registryChange{Previous: failed, Update: failed}); err == nil {
		t.Fatal("stale write accepted")
	}
	if current, err := os.ReadFile(path); err != nil || string(current) != string(ready) {
		t.Fatal("unexpected overwrite")
	}
	// Read and unpack the data as the workspace owner, with no DAC override.
	runOwner := func(args ...string) {
		cmd := exec.CommandContext(t.Context(), "/bin/tar", args...)
		cmd.Dir = workspace
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: owner, Gid: owner, Groups: []uint32{}}}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	runOwner("-cf", "backup.tar", "data")
	if err := os.Rename(dataDir(workspace), filepath.Join(workspace, "before")); err != nil {
		t.Fatal(err)
	}
	runOwner("-xf", "backup.tar")
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, ready) {
		t.Fatal("archive changed registry", err)
	}
	if id, err := run(); err != nil || id != first || attempts != 2 {
		t.Fatal("restored registration", id, err)
	}
	if err := os.Link(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if id, err := run(); id != "" || err == nil {
		t.Fatal("hardlink accepted")
	}
	if err := os.Remove(path + ".link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(lock, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := run(); err == nil {
		t.Fatal("mismatched lock owner accepted")
	}
}
