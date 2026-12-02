//go:build linux

package runner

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
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/buildinfo"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/jobexecutor"
)

const (
	quotaChainNetwork = "home-quota-chain"
	quotaChainDC      = "home-quota-chain-dc"
	quotaChainMember  = "home-quota-chain-fs"
	quotaChainPlain   = "home-quota-chain-fs-plain"
	quotaChainAlice   = "11111111-1111-4111-8111-111111111111"
	quotaChainPass    = "Only-Disposable-Fixture-2026!"
)

func quotaChainDocker(t *testing.T, args ...string) []byte {
	t.Helper()
	body, err := fileInstallDocker(t.Context(), nil, args...)
	if err != nil {
		t.Fatalf("isolated Docker %s: %v\n%s", args[0], err, body)
	}
	return body
}

func quotaChainCommand(t *testing.T, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, body)
	}
	return body
}

func quotaChainSMB(t *testing.T, command string) ([]byte, error) {
	t.Helper()
	return quotaChainSMBOn(t, quotaChainMember, command)
}

func quotaChainSMBOn(t *testing.T, member, command string) ([]byte, error) {
	t.Helper()
	return fileInstallDocker(t.Context(), nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/alice", "-c", command)
}

// quotaChainExclusive reports the bytes of path that no other file shares,
// from `btrfs filesystem du --raw` (columns: total, exclusive, set shared).
func quotaChainExclusive(t *testing.T, path string) (total, exclusive uint64) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(string(quotaChainCommand(t, "btrfs", "filesystem", "du", "--raw", path))), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 4 {
		t.Fatal("btrfs filesystem du output", lines)
	}
	total, err1 := strconv.ParseUint(fields[0], 10, 64)
	exclusive, err2 := strconv.ParseUint(fields[1], 10, 64)
	if err1 != nil || err2 != nil {
		t.Fatal("btrfs filesystem du output", lines)
	}
	return total, exclusive
}

// quotaChainInit runs the workspace creation `anas init` performs and returns
// the warning codes it printed.
func quotaChainInit(t *testing.T, workspace string) (workspaceCreation, string) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = write
	created, err := createWorkspace(workspace, true, true, false)
	os.Stderr = saved
	write.Close()
	warnings, _ := io.ReadAll(read)
	read.Close()
	if err != nil {
		t.Fatal("anas init", workspace, err, string(warnings))
	}
	return created, string(warnings)
}

func quotaChainWait(t *testing.T, reason string, seconds int, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for !ready() {
		if time.Now().After(deadline) || t.Context().Err() != nil {
			t.Fatal("timed out:", reason)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func quotaChainInode(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Ino
}

// TEST_CASES: FILEACCESS-T-035
// One disposable VM: a real AD DC, the samba_fs image built from the current
// Dockerfile with its own entrypoint, a Btrfs workspace, the installed systemd
// hostd, and Core's limit service through the real host-action queue.
func TestHomeQuotaInstalledFullChain(t *testing.T) {
	if os.Getenv("ANAS_HOME_QUOTA_FULL_CHAIN") != "1" {
		t.Skip("disposable full-chain VM required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	if os.Geteuid() != 0 || err != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" {
		t.Fatal("not the disposable full-chain VM")
	}
	if info, err := fileInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}"); err != nil || strings.TrimSpace(string(info)) != "/fixture/docker" {
		t.Fatal("not the private Docker daemon")
	}
	ctx := t.Context()
	ws := "/fixture/ws"
	user := userDataDir(ws)
	sambaData := filepath.Join(user, "samba_fs")
	sambaVar := filepath.Join(dataDir(ws), "samba_fs", "var")
	if quotaChainInode(t, user) != btrfsSubvolumeRootInode || quotaChainInode(t, dataDir(ws)) != btrfsSubvolumeRootInode {
		t.Fatal("workspace data/userdata must be Btrfs subvolumes")
	}
	for _, dir := range []string{"/fixture/chain/trust", "/fixture/chain/auth", sambaData, sambaVar} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("/fixture/chain/auth/alice", []byte("username = alice\npassword = "+quotaChainPass+"\ndomain = FACCESS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			if body, err := exec.Command("journalctl", "--no-pager", "-n", "60", "-u", "anas-hostd@*").CombinedOutput(); err == nil {
				t.Logf("hostd journal:\n%s", body)
			}
			for _, name := range []string{quotaChainDC, quotaChainMember, quotaChainPlain} {
				body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "80", name)
				_ = os.WriteFile("/fixture/logs/"+name+".log", body, 0600)
			}
		}
		for _, mount := range []string{"/fixture/cifs/Home", "/fixture/cifs/Share"} {
			_ = exec.Command("umount", mount).Run()
		}
		_, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", quotaChainMember, quotaChainPlain, quotaChainDC)
		_, _ = fileInstallDocker(context.Background(), nil, "network", "rm", quotaChainNetwork)
	})

	// Real AD and the real samba_fs member, as in FILEACCESS-T-028.
	quotaChainDocker(t, "network", "create", "--internal", "--subnet=172.28.201.0/24", quotaChainNetwork)
	common := []string{"--env", "ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1", "--mount", "type=bind,src=/inputs/samba-identity,dst=/fixture-input,readonly", "--mount", "type=bind,src=/run/anas-fileaccess-install/marker,dst=/run/fixture-marker,readonly"}
	dc := append([]string{"run", "-d", "--name", quotaChainDC, "--network", quotaChainNetwork, "--ip=172.28.201.10", "--network-alias=dc.fileaccess.test", "--hostname=dc", "--cap-add=SYS_ADMIN", "--entrypoint=/bin/bash"}, common...)
	quotaChainDocker(t, append(dc, "--mount", "type=bind,src=/fixture/chain/trust,dst=/fixture-trust", "anas-fixture/samba:fixed", "/fixture-input/run.sh", "dc")...)
	quotaChainWait(t, "AD LDAPS", 240, func() bool {
		_, err := fileInstallDocker(ctx, nil, "exec", quotaChainDC, "python3", "-c", "import socket; socket.create_connection(('127.0.0.1',636),1).close()")
		return err == nil
	})
	memberArgs := func(name, ip, host, netbios, data, state string) []string {
		member := []string{"run", "-d", "--name", name, "--network", quotaChainNetwork, "--ip=" + ip, "--hostname=" + host, "--dns=172.28.201.10", "--dns-search=fileaccess.test", "--add-host=dc.fileaccess.test:172.28.201.10", "--cap-add=NET_ADMIN"}
		for _, value := range []string{
			"ANAS_TLS_INTERNAL_CA_NAME=ca.crt", "TZ=UTC",
			"SAMBA_DC_DOMAIN=fileaccess.test", "SAMBA_DC_REALM=FILEACCESS.TEST", "SAMBA_DC_DC_DOMAIN=dc.fileaccess.test",
			"SAMBA_DC_DNS_SEARCH=fileaccess.test", "SAMBA_DC_DNS_SERVER=172.28.201.10", "SAMBA_FS_DC_TRANSPORT_IP=172.28.201.10",
			"SAMBA_DC_ADMIN_NAME=Administrator", "SAMBA_DC_ADMIN_PASSWORD=" + quotaChainPass,
			"SAMBA_FS_HOSTNAME=" + host, "SAMBA_FS_NETBIOS_NAME=" + netbios, "SAMBA_FS_INTERFACES=eth0", "SAMBA_FS_LOG_LEVEL=1",
			"SAMBA_FS_RECYCLE_ENABLE=No", "SAMBA_FS_ADMIN_USERS=", "SAMBA_FS_USE_DEFAULT_DOMAIN=Yes",
			"SHARE_DIR_NAME=Share", "SHARE_GUEST_READ_ONLY=No", "SAMBA_FS_SHARE_VALID_USERS=\"@FACCESS+Domain Users\"",
			"SAMBA_FS_SHARE_WRITE_LIST=\"@FACCESS+File Writers\"", "SAMBA_FS_SHARE_DOMAIN_USERS_ACL=r-x",
			"SAMBA_DC_FS_ADMIN_GROUP_NAME=Domain Admins", "SAMBA_DC_FS_SHARE_RW_GROUP_NAME=File Writers",
			"SAMBA_DC_LDAPS_SERVER_URL_PORT=ldaps://dc.fileaccess.test:636",
			"SAMBA_DC_LDAP_BIND_DN=CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test", "SAMBA_DC_LDAP_BIND_PASSWORD=" + quotaChainPass,
			"SAMBA_DC_BASE_DN=DC=fileaccess,DC=test", "SAMBA_DC_BASE_USERS_DN=OU=People,DC=fileaccess,DC=test",
			"SAMBA_DC_WORKGROUP=FACCESS", "SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE=anasIdentityAnchor",
			"SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE=mS-DS-ConsistencyGuid", "SAMBA_FS_USERDATA_PATH=" + data,
		} {
			member = append(member, "--env", value)
		}
		member = append(member, common...)
		member = append(member,
			"--mount", "type=bind,src=/fixture/chain/trust,dst=/certs,readonly",
			"--mount", "type=bind,src=/fixture/chain/trust,dst=/fixture-trust,readonly",
			"--mount", "type=bind,src=/fixture/chain/auth,dst=/fixture-auth,readonly",
			"--mount", "type=bind,src="+state+",dst=/var/lib/samba",
			"--mount", "type=bind,src="+data+",dst=/userdata",
			"anas-fixture/samba-fs-release:amd64")
		return member
	}
	startMemberAs := func(name string, args []string) {
		quotaChainDocker(t, args...)
		quotaChainWait(t, "member trust", 180, func() bool {
			_, err := fileInstallDocker(ctx, nil, "exec", name, "wbinfo", "--check-secret")
			return err == nil
		})
		quotaChainWait(t, "member SMB", 90, func() bool {
			_, err := fileInstallDocker(ctx, nil, "exec", name, "smbclient", "-L", "127.0.0.1", "-A", "/fixture-auth/alice")
			return err == nil
		})
	}
	member := memberArgs(quotaChainMember, "172.28.201.11", "fs", "FS", sambaData, sambaVar)
	startMember := func() { startMemberAs(quotaChainMember, member) }
	startMember()
	if entry := strings.TrimSpace(string(quotaChainDocker(t, "inspect", "--format", "{{json .Config.Entrypoint}}", quotaChainMember))); entry != `["/usr/bin/tini","--","/usr/local/bin/anas-entrypoint.sh"]` {
		t.Fatal("fixture replaced the release entrypoint", entry)
	}
	share := filepath.Join(sambaData, "Share")
	if quotaChainInode(t, share) != btrfsSubvolumeRootInode {
		t.Fatal("real initialization did not create the shared directory as a subvolume")
	}
	for _, section := range []string{"Home", "Share"} {
		vfs := string(quotaChainDocker(t, "exec", quotaChainMember, "testparm", "-s", "--section-name="+section, "--parameter-name=vfs objects"))
		if !strings.Contains(vfs, "btrfs") {
			t.Fatal("vfs_btrfs not loaded on Btrfs userdata", section, vfs)
		}
	}
	t.Log("REAL_SAMBA_FS_SHARE_SUBVOLUME_AND_VFS_BTRFS")

	// SMB login creates alice's Home through the native Provider path.
	if err := os.WriteFile("/fixture/chain/auth/small.txt", []byte("before restore\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := quotaChainSMB(t, "put /fixture-auth/small.txt note.txt"); err != nil {
		t.Fatal("SMB write to a new Home", err, string(out))
	}
	alice := filepath.Join(sambaData, "Home", "alice")
	if quotaChainInode(t, alice) != btrfsSubvolumeRootInode {
		t.Fatal("SMB-created Home is not a subvolume")
	}
	t.Log("REAL_SMB_HOME_SUBVOLUME")

	// What `anas init` tells the administrator on each filesystem
	// (FILEACCESS-R-035), and a second workspace on ext4 for the non-Btrfs
	// checks at the end.
	if created, warnings := quotaChainInit(t, "/fixture/ws/init-probe"); !created.Btrfs || !strings.Contains(warnings, `"code":"home_limits_need_quota"`) {
		t.Fatal("Btrfs init warning", created, warnings)
	}
	plainWs := "/fixture/plain/ws"
	plainCreated, warnings := quotaChainInit(t, plainWs)
	if plainCreated.Btrfs || plainCreated.UserDataIsSubvolume || !strings.Contains(warnings, `"code":"workspace_not_btrfs"`) || !strings.Contains(warnings, "Home disk usage limits will not be available") {
		t.Fatal("non-Btrfs init warning", plainCreated, warnings)
	}
	plainUser := userDataDir(plainWs)
	plainData := filepath.Join(plainUser, "samba_fs")
	plainVar := filepath.Join(dataDir(plainWs), "samba_fs", "var")
	for _, dir := range []string{plainData, plainVar} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("REAL_INIT_WARNINGS")

	// Register the workspaces for the installed root hostd.
	if os.Mkdir("/etc/anas", 0755) != nil || os.Mkdir("/var/lib/anas-hostd", 0700) != nil {
		t.Fatal("unexpected existing host installation")
	}
	release := hostaction.ReleaseIdentity{Version: buildinfo.Version, Commit: buildinfo.Commit}
	policy, _ := json.Marshal(struct {
		Schema  string                     `json:"schema"`
		Release hostaction.ReleaseIdentity `json:"release"`
	}{"anas.host-action-installation/v3", release})
	config := "api_version: anas.console-config/v1\nmode: loopback\nconsole_store: /fixture/chain-console\nhost_actions: true\nworkspaces:\n  - id: main\n    path: " + ws + "\n    runtime_file_access_root: " + user + "\n  - id: plain\n    path: " + plainWs + "\n    runtime_file_access_root: " + plainUser + "\n"
	if os.WriteFile("/etc/anas/hostd.json", policy, 0600) != nil || os.WriteFile("/etc/anas/anasd.yml", []byte(config), 0600) != nil {
		t.Fatal("host registration")
	}
	if os.MkdirAll("/usr/local/lib/anas", 0755) != nil {
		t.Fatal("hostd directory")
	}
	quotaChainCommand(t, "install", "-m", "0755", "/inputs/bin/anas-hostd", "/usr/local/lib/anas/anas-hostd")
	for _, name := range []string{"anas-hostd.socket", "anas-hostd@.service"} {
		quotaChainCommand(t, "install", "-m", "0644", filepath.Join("/inputs/systemd", name), filepath.Join("/etc/systemd/system", name))
	}
	service, err := consoleconfig.LoadService("/etc/anas/anasd.yml")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := hostaction.RuntimeWriteProfile(service)
	if err != nil || os.Mkdir("/etc/systemd/system/anas-hostd@.service.d", 0755) != nil || os.WriteFile("/etc/systemd/system/anas-hostd@.service.d/10-file-access.conf", []byte(profile), 0644) != nil {
		t.Fatal("generated hostd write profile", err)
	}
	quotaChainCommand(t, "systemctl", "daemon-reload")
	quotaChainCommand(t, "systemctl", "start", "anas-hostd.socket")
	t.Cleanup(func() { _ = exec.Command("systemctl", "stop", "anas-hostd.socket").Run() })
	if err := hostaction.CheckHostActionClient(); err != nil {
		t.Fatal("installed hostd", err)
	}
	// Core reads the shared directory name from the active samba_fs deployment.
	for _, workspace := range []string{ws, plainWs} {
		base := stateDir(workspace)
		if err := ensureRuntimeLayout(base); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(deploymentArtifactDir(base, "dep-home-quota"), "modules", "samba_fs"), 0700); err != nil {
			t.Fatal(err)
		}
		if os.WriteFile(filepath.Join(deploymentArtifactDir(base, "dep-home-quota"), "modules", "samba_fs", ".env"), []byte("SHARE_DIR_NAME=Share\n"), 0600) != nil ||
			saveActiveState(base, &activeDeploymentState{ActiveDeployment: "dep-home-quota", RuntimeStatus: "running"}) != nil {
			t.Fatal("active samba_fs deployment record")
		}
	}
	jobs := "/fixture/chain-jobs"
	store, err := consolejobs.Open(jobs, consolejobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	lease, err := consolejobs.AcquireExecutionLease(ctx, jobs)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	journal, err := audit.Open("/fixture/chain-audit")
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	queue, err := jobexecutor.NewHostActionService(jobexecutor.HostActionServiceOptions{Store: store, Lease: lease, Release: release, Journal: journal, Workspaces: []string{"main", "plain"},
		Authorize: func(context.Context, string, string) error { return hostaction.ErrDenied }})
	if err != nil {
		t.Fatal(err)
	}
	owner, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- queue.Run(owner) }()
	defer func() { cancel(); <-done }()
	select {
	case <-queue.Ready():
	case <-ctx.Done():
		t.Fatal("host action queue not ready")
	}
	limits := NewUserdataLimits(ws, "main", queue)
	waitUsage := func(kind, anchor string) UserdataUsage {
		var usage UserdataUsage
		quotaChainWait(t, "quota accounting", 120, func() bool {
			var err error
			usage, err = limits.Usage(ctx, kind, anchor)
			return err == nil && usage.QuotaEnabled && !usage.Rescanning && usage.UsageKnown
		})
		return usage
	}
	waitQuota := func() UserdataUsage { return waitUsage(hostaction.UserdataLimitHome, quotaChainAlice) }

	// The administrator switch: start from off, turn on.
	if state, err := limits.SetQuota(ctx, false); err != nil || state.QuotaEnabled || !state.Btrfs {
		t.Fatal("quota off", state, err)
	}
	if state, err := limits.SetQuota(ctx, true); err != nil || !state.QuotaEnabled {
		t.Fatal("quota on", state, err)
	}
	waitQuota()
	t.Log("REAL_HOSTD_QUOTA_SWITCH")

	// A Home limit through Core and hostd, enforced on SMB writes.
	const limit = 16 << 20
	if usage, err := limits.SetLimit(ctx, hostaction.UserdataLimitHome, quotaChainAlice, limit); err != nil || usage.EnforcedBytes != limit {
		t.Fatal("Home limit", usage, err)
	}
	big := "/fixture/chain/auth/big.bin"
	if err := os.WriteFile(big, bytes.Repeat([]byte("anas-quota-block"), (32<<20)/16), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := quotaChainSMB(t, "put /fixture-auth/big.bin big.bin")
	if err == nil && !bytes.Contains(out, []byte("DISK_FULL")) && !bytes.Contains(out, []byte("QUOTA")) {
		t.Fatal("SMB write beyond the Home limit was accepted", string(out))
	}
	used := waitQuota()
	if !used.HasLimit || used.EnforcedBytes != limit || used.UsedBytes > limit+(1<<20) {
		t.Fatal("usage after the limit", used)
	}
	if _, err := limits.SetLimit(ctx, hostaction.UserdataLimitHome, quotaChainAlice, 1<<20); !errors.Is(err, ErrUserdataLimitBelowUsage) {
		t.Fatal("limit below usage accepted", err)
	}
	_, _ = quotaChainSMB(t, "del big.bin")
	t.Logf("REAL_SMB_DISK_FULL used=%d limit=%d", used.UsedBytes, used.EnforcedBytes)

	// Shared directory limit and a copy from a Home into it.
	if usage, err := limits.SetLimit(ctx, hostaction.UserdataLimitShare, "", 64<<20); err != nil || usage.EnforcedBytes != 64<<20 {
		t.Fatal("shared directory limit", usage, err)
	}
	if out, err := fileInstallDocker(ctx, nil, "exec", quotaChainMember, "smbclient", "//127.0.0.1/Share", "-A", "/fixture-auth/alice", "-c", "put /fixture-auth/small.txt from-alice.txt"); err != nil {
		t.Fatal("shared directory write", err, string(out))
	}
	if body, err := os.ReadFile(filepath.Join(share, "from-alice.txt")); err != nil || string(body) != "before restore\n" {
		t.Fatal("shared directory content", string(body), err)
	}
	t.Log("REAL_SHARE_LIMIT_AND_WRITE")

	// A Module container writing into the Home as its owner hits the same
	// limit, and alice's existing file is untouched (FILEACCESS-R-033).
	aliceInfo, err := os.Stat(alice)
	if err != nil {
		t.Fatal(err)
	}
	aliceOwner := aliceInfo.Sys().(*syscall.Stat_t)
	out, err = fileInstallDocker(ctx, nil, "run", "--rm", "--network=none", "--user", fmt.Sprintf("%d:%d", aliceOwner.Uid, aliceOwner.Gid),
		"--mount", "type=bind,src="+alice+",dst=/home-dir", "--entrypoint=/bin/sh", "anas-fixture/samba-fs-release:amd64",
		"-c", "dd if=/dev/zero of=/home-dir/module.bin bs=1M count=32 conv=fsync")
	if err == nil || !bytes.Contains(out, []byte("Disk quota exceeded")) {
		t.Fatal("Module write beyond the Home limit", err, string(out))
	}
	if body, err := os.ReadFile(filepath.Join(alice, "note.txt")); err != nil || string(body) != "before restore\n" {
		t.Fatal("existing Home file after the Module hit the limit", string(body), err)
	}
	if err := os.Remove(filepath.Join(alice, "module.bin")); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	t.Logf("REAL_MODULE_WRITE_DISK_FULL uid=%d", aliceOwner.Uid)

	// Server-side copy from a Home into the shared directory through the
	// Linux SMB client: vfs_btrfs clones the extents, and the copy counts
	// against the shared directory (FILEACCESS-R-036).
	if err := os.WriteFile("/fixture/chain/auth/copy.bin", bytes.Repeat([]byte("anas-reflink-blk"), (4<<20)/16), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := quotaChainSMB(t, "put /fixture-auth/copy.bin copy-source.bin"); err != nil {
		t.Fatal("SMB write of the copy source", err, string(out))
	}
	if err := os.WriteFile("/fixture/chain/cifs-alice", []byte("username=alice\npassword="+quotaChainPass+"\ndomain=FACCESS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Home", "Share"} {
		mount := filepath.Join("/fixture/cifs", name)
		if err := os.MkdirAll(mount, 0700); err != nil {
			t.Fatal(err)
		}
		quotaChainCommand(t, "mount", "-t", "cifs", "//172.28.201.11/"+name, mount, "-o", "credentials=/fixture/chain/cifs-alice,vers=3.1.1,cache=none")
	}
	quotaChainCommand(t, "btrfs", "filesystem", "sync", user)
	shareBefore := waitUsage(hostaction.UserdataLimitShare, "")
	quotaChainCommand(t, "cp", "/fixture/cifs/Home/copy-source.bin", "/fixture/cifs/Home/copy-same.bin")
	quotaChainCommand(t, "cp", "/fixture/cifs/Home/copy-source.bin", "/fixture/cifs/Share/copy-target.bin")
	for _, mount := range []string{"/fixture/cifs/Home", "/fixture/cifs/Share"} {
		quotaChainCommand(t, "umount", mount)
	}
	quotaChainCommand(t, "btrfs", "filesystem", "sync", user)
	quotaChainCommand(t, "cmp", "/fixture/chain/auth/copy.bin", filepath.Join(share, "copy-target.bin"))
	sameTotal, sameExclusive := quotaChainExclusive(t, filepath.Join(alice, "copy-same.bin"))
	crossTotal, crossExclusive := quotaChainExclusive(t, filepath.Join(share, "copy-target.bin"))
	t.Logf("SERVER_SIDE_COPY same-share total=%d exclusive=%d cross-share total=%d exclusive=%d", sameTotal, sameExclusive, crossTotal, crossExclusive)
	if crossTotal != 4<<20 || crossExclusive != 0 {
		t.Fatal("Home to shared directory copy did not share extents")
	}
	if shareAfter := waitUsage(hostaction.UserdataLimitShare, ""); shareAfter.UsedBytes < shareBefore.UsedBytes+4<<20 {
		t.Fatal("copy not counted against the shared directory", shareBefore.UsedBytes, shareAfter.UsedBytes)
	}
	if err := os.Remove(filepath.Join(alice, "copy-same.bin")); err != nil {
		t.Fatal(err)
	}
	t.Log("REAL_SERVER_SIDE_COPY_SHARED_EXTENTS")

	// Off is quota disable: writes are no longer limited; on again, Core
	// writes the recorded limit back when it next reads usage.
	if state, err := limits.SetQuota(ctx, false); err != nil || state.QuotaEnabled {
		t.Fatal("quota off with limits recorded", state, err)
	}
	if out, err := quotaChainSMB(t, "put /fixture-auth/big.bin free.bin"); err != nil {
		t.Fatal("write blocked while limits are off", err, string(out))
	}
	_, _ = quotaChainSMB(t, "del free.bin")
	if _, err := limits.SetQuota(ctx, true); err != nil {
		t.Fatal(err)
	}
	if healed := waitQuota(); !healed.HasLimit || healed.EnforcedBytes != limit {
		t.Fatal("recorded limit not written back after quotas came on", healed)
	}
	t.Log("REAL_QUOTA_OFF_ON_LIMIT_RESTORED")

	// Backup and restore: every nested subvolume is captured and restored,
	// the Provider re-verifies ownership, and SMB still opens alice's Home.
	quotaChainDocker(t, "stop", quotaChainMember)
	quotaChainDocker(t, "rm", quotaChainMember)
	volumes, err := snapshotVolumes(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	source := "/fixture/ws/.chain-backup"
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	quotaChainCommand(t, "btrfs", "subvolume", "snapshot", "-r", user, snapshotUserDataPath(source))
	captured, err := captureUserVolumes(snapshotOptions{ctx: ctx}, source, user, volumes)
	if err != nil {
		t.Fatal("capture", err)
	}
	if err := os.WriteFile(filepath.Join(alice, "note.txt"), []byte("after backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := restoreUserVolumes(source, ws, user, captured); err != nil {
		t.Fatal("restore", err)
	}
	if err := rebindRestoredFileOwnership(ctx, ws); err != nil {
		t.Fatal("ownership rebind", err)
	}
	startMember()
	if out, err := quotaChainSMB(t, "get note.txt /tmp/note.txt"); err != nil {
		t.Fatal("restored Home refused over SMB", err, string(out))
	}
	restored := quotaChainDocker(t, "exec", quotaChainMember, "cat", "/tmp/note.txt")
	if string(restored) != "before restore\n" {
		t.Fatal("restored Home content", string(restored))
	}
	if healed := waitQuota(); !healed.HasLimit || healed.EnforcedBytes != limit {
		t.Fatal("limit not in effect after restore", healed)
	}
	shareRestored := waitUsage(hostaction.UserdataLimitShare, "")
	if !shareRestored.HasLimit || shareRestored.EnforcedBytes != 64<<20 {
		t.Fatal("shared directory limit not in effect after restore", shareRestored)
	}
	if body, err := os.ReadFile(filepath.Join(share, "from-alice.txt")); err != nil || string(body) != "before restore\n" {
		t.Fatal("restored shared directory content", string(body), err)
	}
	t.Log("REAL_RESTORE_REBIND_SMB_AND_LIMIT")

	// Non-Btrfs workspace: a second real member on ext4 creates plain
	// directories, does not load vfs_btrfs, and Core refuses limits and the
	// switch instead of reporting them as working (R-031, R-034, R-038).
	startMemberAs(quotaChainPlain, memberArgs(quotaChainPlain, "172.28.201.12", "fsplain", "FSPLAIN", plainData, plainVar))
	for _, section := range []string{"Home", "Share"} {
		vfs := string(quotaChainDocker(t, "exec", quotaChainPlain, "testparm", "-s", "--section-name="+section, "--parameter-name=vfs objects"))
		if strings.Contains(vfs, "btrfs") {
			t.Fatal("vfs_btrfs loaded on non-Btrfs userdata", section, vfs)
		}
	}
	if out, err := quotaChainSMBOn(t, quotaChainPlain, "put /fixture-auth/small.txt note.txt"); err != nil {
		t.Fatal("SMB write to a Home on ext4", err, string(out))
	}
	plainAlice := filepath.Join(plainData, "Home", "alice")
	for _, dir := range []string{filepath.Join(plainData, "Share"), plainAlice} {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			t.Fatal("non-Btrfs directory", dir, err)
		}
		if btrfs, err := filesystemIsBtrfs(dir); err != nil || btrfs {
			t.Fatal("non-Btrfs directory is on Btrfs", dir, err)
		}
	}
	if body, err := os.ReadFile(filepath.Join(plainAlice, "note.txt")); err != nil || string(body) != "before restore\n" {
		t.Fatal("ext4 Home content", string(body), err)
	}
	plainLimits := NewUserdataLimits(plainWs, "plain", queue)
	if usage, err := plainLimits.Usage(ctx, hostaction.UserdataLimitHome, quotaChainAlice); err != nil || usage.Supported || usage.Btrfs || usage.HasLimit || usage.UsageKnown {
		t.Fatal("non-Btrfs Home usage", usage, err)
	}
	if _, err := plainLimits.SetLimit(ctx, hostaction.UserdataLimitHome, quotaChainAlice, limit); !errors.Is(err, ErrUserdataLimitUnsupported) {
		t.Fatal("limit accepted on non-Btrfs", err)
	}
	if state, err := plainLimits.SetQuota(ctx, true); !errors.Is(err, ErrUserdataLimitUnsupported) || state.Btrfs || state.QuotaEnabled {
		t.Fatal("switch accepted on non-Btrfs", state, err)
	}
	t.Log("REAL_NON_BTRFS_PLAIN_HOME_AND_NO_LIMITS")
	t.Log("HOME_QUOTA_FULL_CHAIN_PASSED")
}
