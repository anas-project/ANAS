//go:build linux

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func btRecoveryFixture() bool { return os.Getenv("ANAS_GOPEED_BT_RECOVERY") == "1" }

// TEST_CASES: GPD-T-016, GPD-T-017
func TestGopeedInstalledBTRecovery(t *testing.T) {
	if !btRecoveryFixture() || !adRecoveryFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("explicit new isolated native BT recovery guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func verifyBTPersonalReadBoundary(t *testing.T, workspace, name string) {
	t.Helper()
	if os.Geteuid() != 0 || !btRecoveryFixture() || !slices.Contains(btFixtureNames, name) {
		t.Fatal("not an owned BT identity test")
	}
	alice := actualADBinding(t, workspace, httpFixtureInstance).Result.Identity
	bob := actualADBinding(t, workspace, multiHTTPInstance).Result.Identity
	parent, err := os.Open(filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads"))
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != alice.UID || alice.UID == bob.UID {
		t.Fatal("personal directory no longer isolates the native readonly file")
	}
	for _, person := range []struct {
		uid, gid uint32
		role     string
	}{{alice.UID, alice.GID, "owner"}, {bob.UID, bob.GID, "other"}} {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestBTPersonalFileCredentialProbe$")
		cmd.ExtraFiles = []*os.File{parent}
		cmd.Env = []string{"ANAS_BT_FILE_PROBE=" + person.role, "ANAS_BT_FILE_NAME=" + name}
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: person.uid, Gid: person.gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
		body, err := cmd.CombinedOutput()
		cancel()
		if err != nil || !bytes.Contains(body, []byte("BT_NATIVE_FILE_IDENTITY_CHECKED")) {
			t.Fatalf("actual completed BT file identity %s failed: %v %s", person.role, err, body)
		}
	}
}

// TEST_CASES: GPD-T-016
func TestBTPersonalFileCredentialProbe(t *testing.T) {
	role, name := os.Getenv("ANAS_BT_FILE_PROBE"), os.Getenv("ANAS_BT_FILE_NAME")
	if role == "" {
		return
	}
	if os.Geteuid() == 0 || (role != "owner" && role != "other") || !slices.Contains(btFixtureNames, name) {
		t.Fatal("invalid isolated file probe")
	}
	// An inherited directory descriptor removes the fixture workspace's
	// unrelated 0700 ancestors from the oracle. The actual Downloads search
	// permission and owner-only payload must deny the other real UID.
	parent := os.NewFile(3, "owned-download-directory")
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("unexpected personal directory")
	}
	owner := info.Sys().(*syscall.Stat_t).Uid
	if (uint32(os.Geteuid()) == owner) != (role == "owner") {
		t.Fatal("wrong test identity")
	}
	fd, err := unix.Openat(3, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if role == "other" {
		if !errors.Is(err, unix.EACCES) {
			if err == nil {
				unix.Close(fd)
			}
			t.Fatal("other UID could access personal readonly payload")
		}
	} else {
		if err != nil {
			t.Fatal("actual owner read denied", err)
		}
		file := os.NewFile(uintptr(fd), "owned-BT-payload")
		defer file.Close()
		info, err := file.Stat()
		if err != nil || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != owner {
			t.Fatal("pinned native completed-file mode or owner changed")
		}
		body, err := io.ReadAll(io.LimitReader(file, btFixtureSize+1))
		if err != nil || !bytes.Equal(body, btFixtureContent(name)) {
			t.Fatal("owner read wrong BT bytes")
		}
	}
	fmt.Println("BT_NATIVE_FILE_IDENTITY_CHECKED")
}

func startFixtureBTPeer(t *testing.T) *btFixtureSource {
	t.Helper()
	if os.Args[0] != "/fixture-test" || os.Geteuid() != 1000 || !(btRecoveryFixture() || btSeedingFixture()) {
		t.Fatal("not the exact BT source container")
	}
	if info, err := os.Stat("/bt-source"); err != nil || !info.IsDir() {
		t.Fatal("missing source observation root")
	}
	listener, err := net.Listen("tcp", "0.0.0.0:16881")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	source := &btFixtureSource{root: "/bt-source", seeding: btSeedingFixture()}
	source.inbound = source.seeding && os.Getenv("ANAS_BT_INBOUND_PROBE") == "1"
	go source.serve(ctx, listener)
	return source
}
