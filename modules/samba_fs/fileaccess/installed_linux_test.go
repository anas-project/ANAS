//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/go-ldap/ldap/v3"
)

// All test commands select the new VM's private daemon explicitly. A caller
// cannot choose a host socket, remote context, image, credentials or domain.
func sambaInstallDocker(ctx context.Context, input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/docker", append([]string{"--host", "unix:///run/docker.sock"}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	cmd.Stdin = input
	return cmd.CombinedOutput()
}

// Real LDAPS + member Winbind + SMB exercise the same CLI and Home preparation
// as Consumer requests. The image contains fixed Samba 4.23.6 binaries plus
// current FS configuration/CLI; it is not the release image or a production AD.
// TEST_CASES: FILEACCESS-T-025, FILEACCESS-T-027
func TestSambaInstalledIdentityAndSharedHomeEnsure(t *testing.T) {
	runSambaInstalledIdentity(t, "", false)
}

// TEST_CASES: FILEACCESS-T-028
// The image was built from the current Dockerfile in this VM. Its entrypoint,
// initialization, CLI and native module are not replaced by fixture binaries.
func TestSambaInstalledReleaseImages(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_SAMBA_RELEASE_TEST") != "1" {
		t.Skip("explicit offline release-image fixture required")
	}
	for _, arch := range []string{"arm64", "amd64"} {
		t.Run(arch, func(t *testing.T) { runSambaInstalledIdentity(t, arch, false) })
	}
}

// TEST_CASES: FILEACCESS-T-029
// Diagnostic target only: uses the actual runtime stage and startup scripts,
// but does not compile/load the native module or claim release acceptance.
func TestSambaInstalledDNSRegistration(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_SAMBA_DNS_PROBE") != "1" {
		t.Skip("explicit offline DNS probe required")
	}
	t.Run("amd64", func(t *testing.T) { runSambaInstalledIdentity(t, "amd64", true) })
}

func runSambaInstalledIdentity(t *testing.T, releaseArch string, dnsOnly bool) {
	if os.Getenv("ANAS_FILEACCESS_SAMBA_IDENTITY") != "1" {
		t.Skip("explicit offline identity VM required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Geteuid() != 0 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not the disposable fixture")
	}
	info, err := sambaInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(info)) != "/fixture/docker" {
		t.Fatal("not the dedicated daemon")
	}
	if _, err := os.Stat("/inputs/bin/anas_home.so"); releaseArch == "" && err != nil {
		t.Fatal("native Home adapter is required", err)
	}
	base, err := os.MkdirTemp("/fixture", "samba-identity-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	network := "file-identity-" + strconv.Itoa(os.Getpid())
	dc, member := network+"-dc", network+"-member"
	t.Cleanup(func() {
		if t.Failed() {
			for _, name := range []string{dc, member} {
				body, _ := sambaInstallDocker(context.Background(), nil, "logs", "--tail", "55", name)
				t.Logf("isolated %s diagnostics:\n%s", name, body)
			}
			// Product diagnostics are fixed stage/number records. Read only
			// those lines, not credentials or arbitrary Samba request logs.
			body, _ := sambaInstallDocker(context.Background(), nil, "exec", member, "python3", "-c", `from pathlib import Path
for f in Path('/var/log/samba').glob('*.log'):
 for line in f.read_text(errors='replace').splitlines():
  if 'ANAS Home' in line: print(line[:300])`)
			t.Logf("native admission stages:\n%s", body)
		}
		_, _ = sambaInstallDocker(context.Background(), nil, "rm", "-f", member, dc)
		_, _ = sambaInstallDocker(context.Background(), nil, "network", "rm", network)
	})
	run := func(input io.Reader, args ...string) []byte {
		t.Helper()
		body, err := sambaInstallDocker(t.Context(), input, args...)
		if err != nil {
			t.Fatalf("isolated Docker %s failed: %v\n%s", args[0], err, body)
		}
		return body
	}
	for _, name := range []string{"userdata", "trust", "auth", "transfer", "samba-var"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// SMB opens a Home through /userdata; the root-controlled ancestor must
	// allow traversal while each person's Home remains private 0700. The
	// Consumer's exact leaf bind does not exercise this ancestor boundary.
	if err := os.Chmod(filepath.Join(base, "userdata"), 0711); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(filepath.Join(base, "transfer/input.txt"), []byte("same files via SMB and local Consumer\n"), 0600) != nil {
		t.Fatal("fixture content")
	}
	for _, person := range []string{"alice", "bob", "jane doe", "o'brien", "o_brien", "sam%U"} {
		body := "username = " + person + "\npassword = Only-Disposable-Fixture-2026!\ndomain = FACCESS\n"
		if os.WriteFile(filepath.Join(base, "auth", person), []byte(body), 0600) != nil {
			t.Fatal("fixture credentials")
		}
	}
	run(nil, "network", "create", "--internal", "--subnet=172.28.201.0/24", network)
	if strings.TrimSpace(string(run(nil, "network", "inspect", "--format", "{{.Internal}}", network))) != "true" {
		t.Fatal("network is not isolated")
	}
	common := []string{"--env", "ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1", "--mount", "type=bind,src=/inputs/samba-identity,dst=/fixture-input,readonly", "--mount", "type=bind,src=/run/anas-fileaccess-install/marker,dst=/run/fixture-marker,readonly"}
	dcArgs := []string{"run", "-d", "--name", dc, "--network", network, "--ip=172.28.201.10", "--network-alias=dc.fileaccess.test", "--hostname=dc", "--cap-add=SYS_ADMIN", "--entrypoint=/bin/bash"}
	dcArgs = append(dcArgs, common...)
	dcArgs = append(dcArgs, "--mount", "type=bind,src="+filepath.Join(base, "trust")+",dst=/fixture-trust", "anas-fixture/samba:fixed", "/fixture-input/run.sh", "dc")
	run(nil, dcArgs...)
	wait := func(name string, command ...string) {
		t.Helper()
		deadline := time.Now().Add(75 * time.Second)
		for {
			if _, err := sambaInstallDocker(t.Context(), nil, append([]string{"exec", name}, command...)...); err == nil {
				return
			}
			if time.Now().After(deadline) || t.Context().Err() != nil {
				t.Fatalf("fixture %s did not become ready", name)
			}
			state, err := sambaInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Status}}", name)
			if err != nil || strings.TrimSpace(string(state)) != "running" {
				t.Fatalf("fixture %s exited", name)
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	wait(dc, "python3", "-c", "import socket; socket.create_connection(('127.0.0.1',636),1).close()")
	memberArgs := []string{"run", "-d", "--name", member, "--network", network, "--ip=172.28.201.11", "--hostname=fs", "--dns=172.28.201.10", "--dns-search=fileaccess.test", "--add-host=dc.fileaccess.test:172.28.201.10"}
	if releaseArch == "" {
		memberArgs = append(memberArgs, "--entrypoint=/bin/bash")
	} else {
		if releaseArch != "arm64" && releaseArch != "amd64" {
			t.Fatal("unregistered fixture architecture")
		}
		memberArgs = append(memberArgs, "--platform=linux/"+releaseArch, "--cap-add=NET_ADMIN")
		for _, value := range []string{
			"ANAS_TLS_INTERNAL_CA_NAME=ca.crt", "TZ=UTC",
			"SAMBA_DC_DOMAIN=fileaccess.test", "SAMBA_DC_REALM=FILEACCESS.TEST", "SAMBA_DC_DC_DOMAIN=dc.fileaccess.test",
			"SAMBA_DC_DNS_SEARCH=fileaccess.test", "SAMBA_DC_DNS_SERVER=172.28.201.10", "SAMBA_FS_DC_TRANSPORT_IP=172.28.201.10",
			"SAMBA_DC_ADMIN_NAME=Administrator", "SAMBA_DC_ADMIN_PASSWORD=Only-Disposable-Fixture-2026!",
			"SAMBA_FS_HOSTNAME=fs", "SAMBA_FS_NETBIOS_NAME=FS", "SAMBA_FS_INTERFACES=eth0", "SAMBA_FS_LOG_LEVEL=1",
			"SAMBA_FS_RECYCLE_ENABLE=No", "SAMBA_FS_ADMIN_USERS=", "SAMBA_FS_USE_DEFAULT_DOMAIN=Yes",
			"SHARE_DIR_NAME=Share", "SHARE_GUEST_READ_ONLY=No", "SAMBA_FS_SHARE_VALID_USERS=\"@FACCESS+Domain Users\"",
			"SAMBA_FS_SHARE_WRITE_LIST=", "SAMBA_FS_SHARE_DOMAIN_USERS_ACL=r-x",
			"SAMBA_DC_FS_ADMIN_GROUP_NAME=Domain Admins", "SAMBA_DC_FS_SHARE_RW_GROUP_NAME=File Writers",
		} {
			memberArgs = append(memberArgs, "--env", value)
		}
		memberArgs = append(memberArgs,
			"--mount", "type=bind,src="+filepath.Join(base, "trust")+",dst=/certs,readonly",
			"--mount", "type=bind,src="+filepath.Join(base, "samba-var")+",dst=/var/lib/samba")
	}
	memberArgs = append(memberArgs, common...)
	for _, value := range []string{
		"SAMBA_DC_LDAPS_SERVER_URL_PORT=ldaps://dc.fileaccess.test:636",
		"SAMBA_DC_LDAP_BIND_DN=CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test",
		"SAMBA_DC_LDAP_BIND_PASSWORD=Only-Disposable-Fixture-2026!",
		"SAMBA_DC_BASE_DN=DC=fileaccess,DC=test", "SAMBA_DC_BASE_USERS_DN=OU=People,DC=fileaccess,DC=test",
		"SAMBA_DC_WORKGROUP=FACCESS", "SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE=anasIdentityAnchor",
		"SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE=mS-DS-ConsistencyGuid", "SAMBA_FS_USERDATA_PATH=" + filepath.Join(base, "userdata"),
	} {
		memberArgs = append(memberArgs, "--env", value)
	}
	for _, mount := range []string{
		"type=bind,src=" + filepath.Join(base, "trust") + ",dst=/fixture-trust,readonly",
		"type=bind,src=" + filepath.Join(base, "auth") + ",dst=/fixture-auth,readonly",
		"type=bind,src=" + filepath.Join(base, "transfer") + ",dst=/fixture-transfer",
		"type=bind,src=" + filepath.Join(base, "userdata") + ",dst=/userdata",
		"type=bind,src=/inputs/bin/samba-identity.test,dst=/fixture-test,readonly",
	} {
		memberArgs = append(memberArgs, "--mount", mount)
	}
	if releaseArch == "" {
		memberArgs = append(memberArgs,
			"--mount", "type=bind,src=/inputs/bin/anas-samba-file-access,dst=/usr/local/bin/anas-samba-file-access,readonly",
			"--mount", "type=bind,src=/inputs/bin/anas_home.so,dst=/usr/lib/aarch64-linux-gnu/samba/vfs/anas_home.so,readonly",
			"anas-fixture/samba:fixed", "/fixture-input/run.sh", "member")
	} else {
		image := "anas-fixture/samba-fs-release:" + releaseArch
		if dnsOnly {
			image = "anas-fixture/samba-fs-dns:" + releaseArch
		}
		memberArgs = append(memberArgs, image)
	}
	run(nil, memberArgs...)
	if releaseArch == "" {
		wait(member, "test", "-f", "/run/identity-fixture-ready")
	} else {
		wait(member, "wbinfo", "--check-secret")
		entry := strings.TrimSpace(string(run(nil, "inspect", "--format", "{{json .Config.Entrypoint}}", member)))
		if entry != `["/usr/bin/tini","--","/usr/local/bin/anas-entrypoint.sh"]` {
			t.Fatal("fixture replaced the release entrypoint", entry)
		}
		// An independent native-Go resolver observes the actual DNS answer;
		// it cannot read the member's hosts file or use a system resolver.
		resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, "172.28.201.10:53")
		}}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		addresses, err := resolver.LookupIP(ctx, "ip4", "fs.fileaccess.test.")
		cancel()
		if err != nil || len(addresses) != 1 || addresses[0].String() != "172.28.201.11" {
			t.Fatal("independent DNS readback failed", addresses, err)
		}
		wireTests := run(nil, "exec", member, "python3", "/fixture-input/dns-readback-test.py", "-v")
		if !bytes.Contains(wireTests, []byte("Ran 3 tests")) || bytes.Contains(wireTests, []byte("skipped")) {
			t.Fatal("wire verification was skipped", string(wireTests))
		}
		t.Logf("DNS_WIRE_VALIDATION_PASSED architecture=%s: exact compressed reply, invalid replies, actual UDP source and timeout", releaseArch)
		probe := run(nil, "exec", member, "python3", "/fixture-input/native-transport-probe.py")
		t.Logf("NATIVE_TRANSPORT_DIAGNOSTIC %s", probe)
	}
	if dnsOnly {
		t.Log("DNS_PROBE_PASSED: actual runtime entrypoint, machine trust and DNS readback; no native module/file acceptance")
		return
	}
	wait(member, "smbclient", "-L", "127.0.0.1", "-A", "/fixture-auth/alice")

	request := func(anchor string) access.Request {
		t.Helper()
		spec := access.Spec{Actor: anchor, Scope: "personal", Purpose: "downloads", Access: "read_write", Service: "engine", Target: "/downloads", DeletionPolicy: "retain"}
		digest, _ := spec.Digest()
		r, err := access.NewRequest(access.Context{DeploymentID: "dep-real-identity", Consumer: "file_probe", ResourceID: "downloads", Provider: "samba_fs", BindingVersion: digest}, spec)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(operation string, r access.Request) access.Result {
		t.Helper()
		raw, _ := json.Marshal(r)
		body, err := sambaInstallDocker(t.Context(), bytes.NewReader(raw), "exec", "-i", member, "/usr/local/bin/anas-samba-file-access", operation)
		if err != nil {
			diagnostic, _ := sambaInstallDocker(t.Context(), nil, "exec", "--env", "ANAS_FILEACCESS_SAMBA_PROBE="+r.Spec.Actor, member, "/fixture-test", "-test.run=^TestSambaInstalledResolverDiagnostic$")
			t.Fatalf("real %s: %v\n%s\n%s", operation, err, body, diagnostic)
		}
		result, err := access.ParseResult(body, r)
		if err != nil {
			t.Fatalf("real Provider result: %v\n%s", err, body)
		}
		return result
	}
	aliceReq, bobReq := request("11111111-1111-4111-8111-111111111111"), request("22222222-2222-4222-8222-222222222222")
	alice := call("ensure", aliceReq) // Consumer-first, before any SMB Home login.
	if alice.Stage != access.StagePrepared || alice.Binding.Source != filepath.Join(base, "userdata/Home/alice/Downloads") {
		t.Fatal("wrong personal preparation")
	}
	uid := strings.TrimSpace(string(run(nil, "exec", member, "wbinfo", "--sid-to-uid="+alice.Identity.Principal)))
	if uid != strconv.FormatUint(uint64(alice.Identity.UID), 10) {
		t.Fatal("Consumer used another UID than actual Winbind")
	}

	// SMB-first Bob creates only Home. Consumer ensure must then reuse it.
	run(nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/bob", "-c", "put /fixture-transfer/input.txt smb-created.txt; ls")
	bobHome := filepath.Join(base, "userdata/Home/bob")
	before, err := os.Stat(bobHome)
	if err != nil {
		t.Fatal("SMB did not prepare Home", err)
	}
	if _, err := os.Stat(filepath.Join(bobHome, "Downloads")); !os.IsNotExist(err) {
		t.Fatal("SMB prepared an unused purpose")
	}
	bob := call("ensure", bobReq)
	after, err := os.Stat(bobHome)
	if err != nil || !os.SameFile(before, after) || bob.Identity.UID == alice.Identity.UID {
		t.Fatal("SMB and Consumer did not share the same ownership")
	}
	for _, pair := range []struct {
		name   string
		result access.Result
	}{{"alice", alice}, {"bob", bob}} {
		info, err := os.Stat(pair.result.Binding.Source)
		if err != nil {
			t.Fatal(err)
		}
		st := info.Sys().(*syscall.Stat_t)
		if st.Uid != pair.result.Identity.UID || st.Gid != pair.result.Identity.GID || info.Mode().Perm() != 0700 {
			t.Fatal("real Provider directory permissions")
		}
		run(nil, "exec", "--user", fmt.Sprintf("%d:%d", st.Uid, st.Gid), member, "python3", "-c", "import os; p='/userdata/Home/"+pair.name+"/Downloads/from-consumer'; f=os.open(p,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600); os.write(f,b'actual mapped file identity'); os.close(f)")
		run(nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/"+pair.name, "-c", "get Downloads/from-consumer /fixture-transfer/"+pair.name+".txt")
		body, err := os.ReadFile(filepath.Join(base, "transfer", pair.name+".txt"))
		if err != nil || string(body) != "actual mapped file identity" {
			t.Fatal("SMB could not read Consumer content", err)
		}
		call("inspect", map[string]access.Request{"alice": aliceReq, "bob": bobReq}[pair.name])
	}
	if body, err := sambaInstallDocker(t.Context(), nil, "exec", "--user", fmt.Sprintf("%d:%d", bob.Identity.UID, bob.Identity.GID), member, "cat", "/userdata/Home/alice/Downloads/from-consumer"); err == nil {
		t.Fatalf("Bob read Alice's files: %s", body)
	}
	// Auth files and the native session frame preserve literal names. Two
	// distinct users deliberately collide under the former underscore rewrite.
	for _, person := range []struct{ name, anchor string }{
		{"jane doe", "33333333-3333-4333-8333-333333333333"},
		{"o'brien", "44444444-4444-4444-8444-444444444444"},
		{"o_brien", "55555555-5555-4555-8555-555555555555"},
		{"sam%U", "66666666-6666-4666-8666-666666666666"},
	} {
		t.Logf("checking original authenticated SMB label %q", person.name)
		body, smbErr := sambaInstallDocker(t.Context(), nil, "exec", member, "python3", "/fixture-input/client.py", person.name, "list")
		if smbErr != nil {
			logs, _ := sambaInstallDocker(t.Context(), nil, "logs", "--tail", "110", member)
			t.Errorf("native SMB %q: %v %s\n%s", person.name, smbErr, body, logs)
		}
		homeName := filepath.Join(base, "userdata/Home", person.name)
		var prior os.FileInfo
		if smbErr == nil {
			var err error
			prior, err = os.Stat(homeName)
			if err != nil {
				t.Fatal("native Home absent", err)
			}
			if _, err := os.Stat(filepath.Join(homeName, "Downloads")); !os.IsNotExist(err) {
				t.Fatal("native Home precreated a purpose")
			}
		}
		observed := call("ensure", request(person.anchor))
		if observed.Binding.Source != filepath.Join(homeName, "Downloads") {
			t.Fatal("native session Home spelling changed")
		}
		if smbErr != nil {
			continue
		} // retain the failure, allow independent checks below
		after, err := os.Stat(homeName)
		if err != nil || !os.SameFile(prior, after) {
			t.Fatal("native/Consumer did not share Home", err)
		}
		run(nil, "exec", "--user", fmt.Sprintf("%d:%d", observed.Identity.UID, observed.Identity.GID), member, "python3", "-c", "import os,sys; f=os.open(sys.argv[1],os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600); os.write(f,sys.argv[2].encode()); os.close(f)", "/userdata/Home/"+person.name+"/Downloads/native-name", person.name)
		run(nil, "exec", member, "python3", "/fixture-input/client.py", person.name, "read")
		content, err := os.ReadFile(filepath.Join(base, "transfer/native-name.txt"))
		if err != nil || string(content) != person.name {
			t.Fatal("native SMB read another user's file", err)
		}
	}
	// TLS remains verified; replacing the DNS name with an unlisted IP must
	// not silently use plaintext or disable certificate validation.
	raw, _ := json.Marshal(aliceReq)
	if body, err := sambaInstallDocker(t.Context(), bytes.NewReader(raw), "exec", "-i", "--env", "SAMBA_DC_LDAPS_SERVER_URL_PORT=ldaps://172.28.201.10:636", member, "/usr/local/bin/anas-samba-file-access", "inspect-identity"); err == nil || bytes.Contains(body, []byte(`"identity"`)) {
		t.Fatal("wrong TLS authority published a file identity")
	}
	// TEST_CASES: FILEACCESS-T-026
	// Both options are explicit in the offline driver. The Provider runs its
	// actual LDAP/Winbind lookup again for the real Gopeed Consumer context;
	// a synthetic result, manual UID or chown is not substituted here.
	if _, err := os.Stat("/inputs/bin/gopeed"); err == nil {
		for _, person := range []struct{ name, anchor string }{{"alice", "11111111-1111-4111-8111-111111111111"}, {"o'brien", "44444444-4444-4444-8444-444444444444"}} {
			req := request(person.anchor)
			req.Context.Consumer = "gopeed"
			observed := call("ensure", req)
			t.Run("real-gopeed-"+person.name, func(t *testing.T) {
				set := access.RuntimeSet{Schema: access.RuntimeSchema, DeploymentID: req.Context.DeploymentID, Consumer: "gopeed", Service: req.Spec.Service, ControllerUID: 1000, Bindings: []access.RuntimeBinding{{Request: req, Result: observed}}}
				raw, err := json.Marshal(set)
				if err != nil || set.Validate() != nil {
					t.Fatal("actual Provider handoff", err)
				}
				const handoff = "/fixture/samba-gopeed-binding.json"
				file, err := os.OpenFile(handoff, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					t.Fatal(err)
				}
				_, writeErr := file.Write(raw)
				closeErr := file.Close()
				defer os.Remove(handoff)
				if writeErr != nil || closeErr != nil {
					t.Fatal("handoff write", writeErr, closeErr)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "/inputs/bin/fileaccess-docker.test", "-test.v", "-test.run=^TestDockerInstalledGopeedFromSambaBinding$", "-test.timeout=95s")
				cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "ANAS_FILEACCESS_GOPEED_ENGINE=1", "ANAS_FILEACCESS_REAL_PROVIDER_TEST=1"}
				body, err := cmd.CombinedOutput()
				if err != nil || !bytes.Contains(body, []byte("REAL_SAMBA_GOPEED_DOWNLOAD_VERIFIED")) {
					t.Fatalf("real identity Gopeed %s: %v\n%s", person.name, err, body)
				}
				t.Logf("actual Provider to Gopeed %s:\n%s", person.name, body)
				if person.name == "alice" || person.name == "o'brien" {
					body, err := sambaInstallDocker(t.Context(), nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/"+person.name, "-c", "get Downloads/fixture.bin /fixture-transfer/gopeed.bin")
					if err != nil {
						t.Fatalf("SMB actual Gopeed result: %v %s", err, body)
					}
					local, err := os.ReadFile(filepath.Join(observed.Binding.Source, "fixture.bin"))
					if err != nil {
						t.Fatal(err)
					}
					smb, err := os.ReadFile(filepath.Join(base, "transfer/gopeed.bin"))
					if err != nil || !bytes.Equal(local, smb) {
						t.Fatal("SMB did not read the actual Gopeed download", err)
					}
				}
			})
		}
	}
	run(nil, "exec", dc, "samba-tool", "user", "disable", "bob")
	raw, _ = json.Marshal(bobReq)
	if body, err := sambaInstallDocker(t.Context(), bytes.NewReader(raw), "exec", "-i", member, "/usr/local/bin/anas-samba-file-access", "ensure"); err == nil || bytes.Contains(body, []byte(`"binding"`)) {
		t.Fatal("disabled directory subject remained prepared")
	}
	if _, err := sambaInstallDocker(t.Context(), nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/bob", "-c", "ls"); err == nil {
		t.Fatal("disabled subject's new SMB connection was accepted")
	}
	if _, err := os.Stat(filepath.Join(bobHome, "Downloads/from-consumer")); err != nil {
		t.Fatal("denial removed user data")
	}
	// Authentication still succeeds for Alice, but a same-name/same-owner
	// substitute Home is not the recorded directory. Both interfaces must
	// reject it and retain the original files, proving preexec close rather
	// than merely relying on the earlier account-disable authentication test.
	aliceHome := filepath.Join(base, "userdata/Home/alice")
	if os.Rename(aliceHome, aliceHome+".retained") != nil || os.Mkdir(aliceHome, 0700) != nil || os.Chown(aliceHome, int(alice.Identity.UID), int(alice.Identity.GID)) != nil {
		t.Fatal("replacement fixture")
	}
	raw, _ = json.Marshal(aliceReq)
	if body, err := sambaInstallDocker(t.Context(), bytes.NewReader(raw), "exec", "-i", member, "/usr/local/bin/anas-samba-file-access", "ensure"); err == nil || bytes.Contains(body, []byte(`"binding"`)) {
		t.Fatal("replaced Home was adopted")
	}
	if body, err := sambaInstallDocker(t.Context(), nil, "exec", member, "smbclient", "//127.0.0.1/Home", "-A", "/fixture-auth/alice", "-c", "put /fixture-transfer/input.txt unauthorized; ls"); err == nil ||
		(!bytes.Contains(body, []byte("tree connect failed: NT_STATUS_ACCESS_DENIED")) && !bytes.Contains(body, []byte("tree connect failed: NT_STATUS_UNSUCCESSFUL"))) {
		t.Fatal("SMB did not refuse a valid user after Home check failure", err, string(body))
	}
	if _, err := os.Stat(filepath.Join(aliceHome, "unauthorized")); !os.IsNotExist(err) {
		t.Fatal("failed native connection wrote into replacement Home")
	}
	if body, err := os.ReadFile(filepath.Join(aliceHome+".retained", "Downloads/from-consumer")); err != nil || string(body) != "actual mapped file identity" {
		t.Fatal("rejection changed the original file", err)
	}
	t.Logf("REAL_IDENTITY_SMB_CORE_CHECKS_VERIFIED alice_uid=%d bob_uid=%d; TLS, AD account state, member mappings, same Home inode, replacement rejection and both file paths were observed; special-name failures remain independent", alice.Identity.UID, bob.Identity.UID)
}

func TestSambaInstalledResolverDiagnostic(t *testing.T) {
	anchor := os.Getenv("ANAS_FILEACCESS_SAMBA_PROBE")
	if anchor == "" {
		return
	}
	if os.Getenv("ANAS_SAMBA_IDENTITY_FIXTURE") != "offline-disposable-v1" {
		t.Fatal("not a diagnostic fixture")
	}
	config, err := ConfigFromEnv(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := NewResolver(config)
	if err != nil {
		t.Fatal(err)
	}
	resolver.winbind = &winbindDirectory{workgroup: config.Workgroup, run: func(ctx context.Context, args ...string) (string, error) {
		body, err := runWBInfo(ctx, args...)
		t.Logf("fixture Winbind %v => %q err=%v", args, body, err)
		return body, err
	}}
	directory, err := newLDAPDirectory(config)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := directory.connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	for _, scopeControl := range []bool{false, true} {
		var controls []ldap.Control
		if scopeControl {
			controls = []ldap.Control{ldap.NewControlString("1.2.840.113556.1.4.1339", true, "")}
		}
		result, err := connection.Search(ldap.NewSearchRequest(config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 5, false, "("+config.AnchorAttribute+"="+ldap.EscapeFilter(anchor)+")", []string{config.AnchorAttribute, "sAMAccountName"}, controls))
		if result == nil {
			t.Logf("domain-scope=%v search error=%v", scopeControl, err)
		} else {
			t.Logf("domain-scope=%v entries=%d referrals=%d error=%v", scopeControl, len(result.Entries), len(result.Referrals), err)
		}
	}
	person, err := directory.lookup(t.Context(), anchor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture AD primary=%s tokenGroups=%v ownSID=%s", person.primarySID, person.groupSIDs, person.accountSID)
	groupText, err := runWBInfo(t.Context(), "--user-groups="+config.Workgroup+"+"+person.accountName)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range strings.Fields(groupText) {
		sid, err := runWBInfo(t.Context(), "--gid-to-sid="+group)
		t.Logf("fixture group %s maps to %s err=%v", group, strings.TrimSpace(sid), err)
	}
	candidate, err := resolver.Resolve(t.Context(), anchor)
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := NewDirectoryPreparer(PreparationConfig{DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: os.Getenv("SAMBA_FS_USERDATA_PATH")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = dirs.InspectPersonal(t.Context(), candidate, "downloads")
	t.Logf("actual identity resolver succeeded; current preparation inspection: %v", err)
}
