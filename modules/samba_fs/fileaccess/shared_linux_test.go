//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

func requireSharedGuest(t *testing.T) {
	t.Helper()
	if os.Getenv("ANAS_FILEACCESS_SHARED_TEST") != "1" {
		t.Skip("explicit new isolated shared-file fixture required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Geteuid() != 0 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not the new isolated shared-file guest")
	}
}

func sharedKernelFixture(t *testing.T, mode string, guest bool) (linuxPreparationFixture, SharedPolicy) {
	t.Helper()
	f := newLinuxPreparationFixture(t)
	f.config.HostRoot = f.config.DataRoot
	var err error
	f.preparer, err = NewDirectoryPreparer(f.config)
	if err != nil {
		t.Fatal(err)
	}
	p := sharedPolicyFixture()
	p.Mode, p.GuestReadOnly = mode, guest
	root := filepath.Join(f.config.DataRoot, p.Directory)
	if os.Mkdir(root, 0700) != nil {
		t.Fatal("root creation")
	}
	file, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if unix.Fchown(int(file.Fd()), 0, int(p.Writers)) != nil || unix.Fchmod(int(file.Fd()), 02770) != nil {
		t.Fatal("fixture root ownership")
	}
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		if err := unix.Fsetxattr(int(file.Fd()), name, p.directoryACL(), 0); err != nil {
			t.Fatal(err)
		}
	}
	f.candidate = preparationCandidate()
	return f, p
}

func sharedRuntimeBinding(t *testing.T, c Candidate, p SharedPolicy, o DirectoryObservation, mode string) access.RuntimeBinding {
	t.Helper()
	request := preparationRequest(t)
	request.Spec.Actor = c.Identity.Anchor
	request.Spec.Scope = "shared"
	request.Spec.Access = mode
	request.Spec.Target = "/shared"
	request.Context.BindingVersion, _ = request.Spec.Digest()
	digest, _ := request.Spec.Digest()
	b := access.RuntimeBinding{Request: request, Result: access.Result{APIVersion: access.APIVersion, Stage: access.StagePrepared, Context: request.Context, SpecDigest: digest,
		Identity: c.Identity, Mapping: c.Mapping, Binding: &access.Binding{Source: o.Source, ReadOnly: mode == "read_only", Device: o.Device, Inode: o.Inode, ACLProfile: "posix_basic", ACLDigest: o.ACLDigest}}}
	if b.Validate() != nil {
		t.Fatal("invalid test runtime binding")
	}
	return b
}

// TEST_CASES: FILEACCESS-T-031, FILEACCESS-T-032
// This generic Consumer has no Gopeed code or credentials. It verifies the
// actual mounted fd, kernel credentials and RO flag before ordinary file IO.
func sharedConsumerProbe(t *testing.T, b access.RuntimeBinding, operation string, want bool) {
	t.Helper()
	raw, _ := json.Marshal(b)
	sandbox := t.TempDir()
	// no_new_privs is per-thread. Establish it before exec, so every Go
	// runtime thread inherits it as in the actual no-new-privileges container.
	cmd := exec.Command("/usr/bin/setpriv", "--no-new-privs", os.Args[0], "-test.run=^TestSharedConsumerNamespaceChild$", "-test.v")
	cmd.Env = append(os.Environ(), "ANAS_SHARED_CHILD="+string(raw), "ANAS_SHARED_SANDBOX="+sandbox, "ANAS_SHARED_OPERATION="+operation)
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWNS}
	body, err := cmd.CombinedOutput()
	if !bytes.Contains(body, []byte("SHARED_CONSUMER_RUNTIME_VERIFIED")) {
		t.Fatalf("consumer did not reach authenticated file IO: %v %s", err, body)
	}
	if (err == nil) != want {
		t.Fatalf("consumer operation=%s expected=%v error=%v output=%s", operation, want, err, body)
	}
}

func TestSharedConsumerNamespaceChild(t *testing.T) {
	raw := os.Getenv("ANAS_SHARED_CHILD")
	if raw == "" {
		t.Skip("parent-only namespace probe")
	}
	requireSharedGuest(t)
	var b access.RuntimeBinding
	if json.Unmarshal([]byte(raw), &b) != nil || b.Validate() != nil {
		t.Fatal("invalid probe binding")
	}
	root := os.Getenv("ANAS_SHARED_SANDBOX")
	if !filepath.IsAbs(root) {
		t.Fatal("sandbox required")
	}
	if unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, "") != nil {
		t.Fatal("private namespace")
	}
	for _, n := range []string{"shared", "proc"} {
		if os.Mkdir(filepath.Join(root, n), 0700) != nil {
			t.Fatal("new probe target")
		}
	}
	if os.Chmod(root, 0755) != nil || unix.Mount(root, root, "", unix.MS_BIND, "") != nil {
		t.Fatal("private consumer root bind")
	}
	if unix.Mount(b.Result.Binding.Source, filepath.Join(root, "shared"), "", unix.MS_BIND, "") != nil {
		t.Fatal("source bind")
	}
	if b.Result.Binding.ReadOnly && unix.Mount("", filepath.Join(root, "shared"), "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, "") != nil {
		t.Fatal("RO bind")
	}
	if unix.Mount("/proc", filepath.Join(root, "proc"), "", unix.MS_BIND|unix.MS_REC, "") != nil {
		t.Fatal("proc observation")
	}
	// Setuid/Setgroups on one already-multithreaded Go process is not a
	// container's pre-exec credential boundary. Bind this static test binary
	// into the private root and start a fresh process with exact credentials.
	probe := filepath.Join(root, "probe")
	if os.WriteFile(probe, nil, 0700) != nil || unix.Mount(os.Args[0], probe, "", unix.MS_BIND, "") != nil || unix.Mount("", probe, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, "") != nil {
		t.Fatal("fixed private credential probe")
	}
	if unix.Mount("", root, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, "") != nil {
		t.Fatal("read-only consumer root")
	}
	if unix.Chroot(root) != nil || os.Chdir("/") != nil {
		t.Fatal("consumer root")
	}
	command := exec.Command("/probe", "-test.run=^TestSharedConsumerIdentityChild$", "-test.v")
	// This deliberately minimal chroot has no /dev/null. Supply an explicit
	// empty input pipe rather than asking os/exec to open an unrelated device.
	command.Stdin = bytes.NewReader(nil)
	command.Env = []string{"ANAS_SHARED_IDENTITY_CHILD=1", "ANAS_SHARED_CHILD=" + raw, "ANAS_SHARED_OPERATION=" + os.Getenv("ANAS_SHARED_OPERATION")}
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: b.Result.Identity.UID, Gid: b.Result.Identity.GID, Groups: b.Result.Identity.Groups}}
	body, err := command.CombinedOutput()
	t.Log(string(body))
	if err != nil {
		t.Fatal("credential child failed", err)
	}
}

func TestSharedConsumerIdentityChild(t *testing.T) {
	if os.Getenv("ANAS_SHARED_IDENTITY_CHILD") != "1" {
		t.Skip("fixed post-exec identity probe")
	}
	var b access.RuntimeBinding
	if os.Args[0] != "/probe" || os.Geteuid() == 0 || json.Unmarshal([]byte(os.Getenv("ANAS_SHARED_CHILD")), &b) != nil || b.Validate() != nil {
		t.Fatal("invalid post-exec identity probe")
	}
	unix.Umask(0077)
	if err := access.VerifySelf(context.Background(), []access.RuntimeBinding{b}); err != nil {
		t.Fatal("actual shared runtime verification", err)
	}
	t.Log("SHARED_CONSUMER_RUNTIME_VERIFIED")
	var err error
	switch os.Getenv("ANAS_SHARED_OPERATION") {
	case "create":
		err = os.WriteFile("/shared/from-consumer", []byte("shared payload"), 0666)
	case "read":
		var body []byte
		body, err = os.ReadFile("/shared/from-consumer")
		if err == nil && !bytes.Equal(body, []byte("shared payload")) {
			err = errors.New("wrong payload")
		}
	case "overwrite":
		err = os.WriteFile("/shared/from-consumer", []byte("shared payload"), 0666)
	case "rename":
		err = os.Rename("/shared/from-consumer", "/shared/renamed")
	case "delete":
		err = os.Remove("/shared/renamed")
	case "private-create":
		err = os.WriteFile("/shared/narrow", []byte("mode deliberately private"), 0600)
	case "private-read":
		_, err = os.ReadFile("/shared/narrow")
	case "read-only":
		err = os.WriteFile("/shared/must-not-exist", []byte("denied"), 0666)
		if !errors.Is(err, syscall.EROFS) {
			t.Fatal("read-only mount did not reject write", err)
		}
		return
	default:
		t.Fatal("unknown fixed probe operation")
	}
	if err != nil {
		t.Fatal("file operation", err)
	}
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedKernelFourModePreparationAndConsumer(t *testing.T) {
	requireSharedGuest(t)
	for _, mode := range []string{"all_rw", "all_read_group_write"} {
		for _, guest := range []bool{false, true} {
			t.Run(mode+map[bool]string{false: "-No", true: "-Yes"}[guest], func(t *testing.T) {
				f, p := sharedKernelFixture(t, mode, guest)
				ctx := t.Context()
				first, err := f.preparer.EnsureShared(ctx, f.candidate, p, "downloads")
				if err != nil {
					t.Fatal(err)
				}
				again, err := f.preparer.EnsureShared(ctx, f.candidate, p, "downloads")
				if err != nil || first != again {
					t.Fatal("non-idempotent shared preparation", err)
				}
				if _, err = os.Stat(f.home()); !os.IsNotExist(err) {
					t.Fatal("shared preparation created personal Home")
				}
				writer := f.candidate
				writer.Identity.Groups = append([]uint32{}, p.DomainUsers, p.Writers)
				other := writer
				other.Identity.UID++
				other.Identity.Anchor = "22222222-2222-4222-8222-222222222222"
				b := sharedRuntimeBinding(t, writer, p, first, "read_write")
				file, err := access.OpenPreparedSource(b, f.config.DataRoot)
				if err != nil {
					t.Fatal("Core shared source", err)
				}
				file.Close()
				sharedConsumerProbe(t, b, "create", true)
				second := sharedRuntimeBinding(t, other, p, first, "read_write")
				sharedConsumerProbe(t, second, "overwrite", true)
				ordinary := sharedRuntimeBinding(t, f.candidate, p, first, "read_only")
				sharedConsumerProbe(t, ordinary, "read", true)
				sharedConsumerProbe(t, ordinary, "read-only", true)
				readOnlyWriter := sharedRuntimeBinding(t, writer, p, first, "read_only")
				sharedConsumerProbe(t, readOnlyWriter, "read-only", true)
				sharedConsumerProbe(t, b, "private-create", true)
				sharedConsumerProbe(t, second, "private-read", false)
				sharedConsumerProbe(t, second, "rename", true)
				sharedConsumerProbe(t, b, "delete", true)
				if _, err = f.preparer.InspectShared(ctx, f.candidate, p, "downloads"); err != nil {
					t.Fatal("ordinary IO changed directory grant", err)
				}
			})
		}
	}
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedPreparationRejectsChangesWithoutRepair(t *testing.T) {
	requireSharedGuest(t)
	for _, kind := range []string{"mask", "default", "windows", "replacement", "root-replacement", "authority", "unclaimed", "link"} {
		t.Run(kind, func(t *testing.T) {
			f, p := sharedKernelFixture(t, "all_rw", false)
			first, err := f.preparer.EnsureShared(t.Context(), f.candidate, p, "downloads")
			if err != nil {
				t.Fatal(err)
			}
			leaf := first.Source
			originalBinding := sharedRuntimeBinding(t, f.candidate, p, first, "read_only")
			root := filepath.Dir(leaf)
			switch kind {
			case "mask":
				if os.Chmod(leaf, os.ModeSetgid|0750) != nil {
					t.Fatal("mask change")
				}
			case "default":
				if unix.Removexattr(leaf, "system.posix_acl_default") != nil {
					t.Fatal("default removal")
				}
			case "windows":
				if unix.Setxattr(leaf, "user.NTACL", []byte("unverified"), 0) != nil {
					t.Fatal("metadata")
				}
			case "replacement":
				if os.Rename(leaf, leaf+"-retained") != nil || os.Mkdir(leaf, 0700) != nil {
					t.Fatal("substitution")
				}
			case "root-replacement":
				if os.Rename(root, root+"-retained") != nil || os.Mkdir(root, 0700) != nil {
					t.Fatal("root substitution")
				}
			case "authority":
				p.Authority = "S-1-5-21-9-8-7"
				p.WritersSID = p.Authority + "-2000"
				p.AdministratorsSID = p.Authority + "-2001"
				f.candidate.Identity.Authority = p.Authority
			case "unclaimed":
				if os.Mkdir(filepath.Join(root, "Documents"), 0700) != nil {
					t.Fatal("unclaimed")
				}
			case "link":
				if os.Rename(leaf, leaf+"-retained") != nil || os.Symlink(leaf+"-retained", leaf) != nil {
					t.Fatal("link")
				}
			}
			purpose := "downloads"
			if kind == "unclaimed" {
				purpose = "documents"
			}
			if _, err := f.preparer.EnsureShared(t.Context(), f.candidate, p, purpose); err == nil {
				t.Fatal("unsafe shared object accepted", kind)
			}
			if kind != "authority" && kind != "unclaimed" {
				opened, err := access.OpenPreparedSource(originalBinding, f.config.DataRoot)
				if opened != nil {
					opened.Close()
				}
				if err == nil {
					t.Fatal("Core accepted stale shared object or permissions", kind)
				}
			}
			if kind == "mask" {
				st := linuxPreparationStat(t, leaf)
				if st.Mode&0777 != 0750 {
					t.Fatal("existing mask silently repaired")
				}
			}
		})
	}
}

func TestSharedInheritedStage(t *testing.T) {
	for _, mode := range []string{"all_rw", "all_read_group_write"} {
		for _, guest := range []bool{false, true} {
			f, policy := sharedKernelFixture(t, mode, guest)
			root, e := os.Open(filepath.Join(f.config.DataRoot, policy.Directory))
			if e != nil {
				t.Fatal(e)
			}
			defer root.Close()
			stage, e := preparationRandomName(preparationStageName)
			if e != nil {
				t.Fatal(e)
			}
			leaf, e := createInheritedStage(root, stage, policy)
			if e != nil {
				t.Fatal(mode, guest, e)
			}
			leaf.Close()
			if _, e = createInheritedStage(root, stage, policy); e == nil {
				t.Fatal("adopted existing object")
			}
			if _, e = createInheritedStage(root, "../escape", policy); e == nil {
				t.Fatal("accepted invalid stage")
			}
		}
	}
}
