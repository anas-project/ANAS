//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

// TEST_CASES: FILEACCESS-T-032, GPD-T-033, GPD-T-038
func TestSambaInstalledSharedMatrix(t *testing.T) {
	runSambaInstalledSharedMatrix(t, nil)
}

// Keep the existing Provider/SMB/Consumer matrix intact. A consumer-specific
// test may additionally exercise the same fresh, currently configured share.
func runSambaInstalledSharedMatrix(t *testing.T, consumer func(*testing.T, string, string, string, string, map[string]access.RuntimeBinding)) {
	t.Helper()
	requireSharedGuest(t)
	info, err := sambaInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(info)) != "/fixture/docker" {
		t.Fatal("not the isolated Docker daemon")
	}
	run := func(args ...string) []byte {
		t.Helper()
		body, err := sambaInstallDocker(t.Context(), nil, args...)
		if err != nil {
			t.Fatalf("isolated operation %s: %v\n%s", args[0], err, body)
		}
		return body
	}
	const network = "anas-shared-matrix"
	const dc = network + "-dc"
	const member = network + "-member"
	t.Cleanup(func() {
		if t.Failed() {
			for _, name := range []string{dc, member} {
				body, _ := sambaInstallDocker(context.Background(), nil, "logs", "--tail", "40", name)
				_ = os.WriteFile("/fixture/logs/"+name+".log", body, 0600)
			}
		}
		_, _ = sambaInstallDocker(context.Background(), nil, "rm", "-f", member, dc)
		_, _ = sambaInstallDocker(context.Background(), nil, "network", "rm", network)
	})
	root := "/fixture/shared-matrix"
	if os.Mkdir(root, 0755) != nil {
		t.Fatal("new shared scope required")
	}
	for _, name := range []string{"userdata", "trust", "auth", "transfer"} {
		if os.Mkdir(filepath.Join(root, name), 0755) != nil {
			t.Fatal("fixture root")
		}
	}
	for _, person := range []string{"alice", "bob", "jane doe", "o_brien", "sam%U"} {
		if os.WriteFile(filepath.Join(root, "auth", person), []byte("username = "+person+"\npassword = Only-Disposable-Fixture-2026!\ndomain = FACCESS\n"), 0600) != nil {
			t.Fatal("fixture auth")
		}
	}
	run("network", "create", "--internal", "--subnet=172.28.201.0/24", network)
	if strings.TrimSpace(string(run("network", "inspect", "--format", "{{.Internal}}", network))) != "true" {
		t.Fatal("external network")
	}
	imageRaw, err := os.ReadFile("/inputs/samba-image-id")
	image := strings.TrimSpace(string(imageRaw))
	if err != nil || len(image) != 71 || !strings.HasPrefix(image, "sha256:") {
		t.Fatal("fixed image missing")
	}
	if strings.TrimSpace(string(run("image", "inspect", "--format", "{{.Architecture}}", image))) != "amd64" {
		t.Fatal("not native Samba")
	}
	common := []string{"--env", "ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1", "--mount", "type=bind,src=/inputs/samba-input,dst=/fixture-input,readonly", "--mount", "type=bind,src=/run/anas-fileaccess-install/marker,dst=/run/fixture-marker,readonly"}
	args := []string{"run", "-d", "--name", dc, "--network", network, "--ip=172.28.201.10", "--network-alias=dc.fileaccess.test", "--hostname=dc", "--cap-add=SYS_ADMIN", "--entrypoint=/bin/bash"}
	args = append(args, common...)
	args = append(args, "--mount", "type=bind,src="+root+"/trust,dst=/fixture-trust", image, "/fixture-input/run.sh", "dc")
	run(args...)
	wait := func(name string, cmd ...string) {
		t.Helper()
		deadline := time.Now().Add(100 * time.Second)
		if os.Getenv("ANAS_GOPEED_PUBLIC_BT_RESUME") == "1" && name == dc {
			// The new ln fixture observed a still-progressing first domain
			// provision at the former deadline. Only this cold test bootstrap
			// gets a bounded longer window; no product startup limit changes.
			deadline = time.Now().Add(240 * time.Second)
		}
		for {
			if _, err := sambaInstallDocker(t.Context(), nil, append([]string{"exec", name}, cmd...)...); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("isolated Samba startup timeout", name)
			}
			time.Sleep(time.Second)
		}
	}
	wait(dc, "python3", "-c", "import socket; socket.create_connection(('127.0.0.1',636),1).close()")
	args = []string{"run", "-d", "--name", member, "--network", network, "--ip=172.28.201.11", "--hostname=fs", "--dns=172.28.201.10", "--dns-search=fileaccess.test", "--add-host=dc.fileaccess.test:172.28.201.10", "--entrypoint=/bin/bash"}
	args = append(args, common...)
	for _, value := range []string{"ANAS_FILEACCESS_SHARED_MEMBER=1", "SAMBA_DC_LDAPS_SERVER_URL_PORT=ldaps://dc.fileaccess.test:636", "SAMBA_DC_LDAP_BIND_DN=CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test", "SAMBA_DC_LDAP_BIND_PASSWORD=Only-Disposable-Fixture-2026!", "SAMBA_DC_BASE_DN=DC=fileaccess,DC=test", "SAMBA_DC_BASE_USERS_DN=OU=People,DC=fileaccess,DC=test", "SAMBA_DC_WORKGROUP=FACCESS", "SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE=anasIdentityAnchor", "SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE=mS-DS-ConsistencyGuid", "SAMBA_FS_USERDATA_PATH=" + root + "/userdata", "SAMBA_DC_FS_SHARE_RW_GROUP_NAME=File Writers", "SAMBA_DC_FS_ADMIN_GROUP_NAME=File Admins"} {
		args = append(args, "--env", value)
	}
	for _, mount := range []string{"type=bind,src=" + root + "/trust,dst=/fixture-trust,readonly", "type=bind,src=" + root + "/auth,dst=/fixture-auth,readonly", "type=bind,src=" + root + "/transfer,dst=/fixture-transfer", "type=bind,src=" + root + "/userdata,dst=/userdata", "type=bind,src=/inputs/bin/samba-shared.test,dst=/shared-test,readonly", "type=bind,src=/inputs/bin/anas-samba-file-access,dst=/usr/local/bin/anas-samba-file-access,readonly"} {
		args = append(args, "--mount", mount)
	}
	args = append(args, image, "/fixture-input/shared-member.sh")
	run(args...)
	wait(member, "test", "-f", "/run/identity-fixture-ready")
	for _, mode := range []string{"all_rw", "all_read_group_write"} {
		for _, guest := range []string{"No", "Yes"} {
			t.Run(mode+"-"+guest, func(t *testing.T) {
				name := "Collective_" + mode + "_" + guest
				// Separate initialized roots prove all four initial combinations without
				// disguising a recursive mode migration as ordinary ensure.
				body, err := sambaInstallDocker(t.Context(), nil, "exec", "--env", "SHARE_DIR_NAME="+name, "--env", "SHARE_ACCESS_MODE="+mode, "--env", "SHARE_GUEST_READ_ONLY="+guest, member, "/shared-test", "-test.v", "-test.run=^TestSharedMatrixMember$")
				if err != nil {
					t.Fatalf("shared member matrix: %v\n%s", err, body)
				}
				if !bytes.Contains(body, []byte("SHARED_SMB_MATRIX_VERIFIED")) {
					t.Fatalf("member matrix did not execute: %s", body)
				}
				t.Log(strings.TrimSpace(string(body)))
				raw, err := os.ReadFile(filepath.Join(root, "transfer", name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				var bindings map[string]access.RuntimeBinding
				if json.Unmarshal(raw, &bindings) != nil || len(bindings) != 5 {
					t.Fatal("shared bindings unavailable")
				}
				for person, binding := range bindings {
					f, err := access.OpenPreparedSource(binding, root+"/userdata")
					if err != nil {
						t.Fatal("actual source failed", person, err)
					}
					f.Close()
					sharedConsumerProbe(t, binding, "read", true)
					if binding.Result.Binding.ReadOnly {
						sharedConsumerProbe(t, binding, "read-only", true)
					} else {
						sharedConsumerProbe(t, binding, "overwrite", true)
					}
				}
				sharedConsumerProbe(t, bindings["o_brien"], "rename", true)
				sharedConsumerProbe(t, bindings["alice"], "delete", true)
				t.Logf("SHARED_REAL_CONSUMER_VERIFIED mode=%s guest=%s people=5 actual_uid_groups=true readonly_enforced=true", mode, guest)
				if consumer != nil {
					consumer(t, root, member, mode, guest, bindings)
				}
			})
		}
	}
}

// Runs only inside the new member; all roles come from its actual LDAPS/Winbind.
func TestSharedMatrixMember(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_SHARED_MEMBER") != "1" {
		t.Skip("isolated member required")
	}
	marker, err := os.ReadFile("/run/fixture-marker")
	if err != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || os.Geteuid() != 0 {
		t.Fatal("unmarked member")
	}
	mode, guest, name := os.Getenv("SHARE_ACCESS_MODE"), os.Getenv("SHARE_GUEST_READ_ONLY"), os.Getenv("SHARE_DIR_NAME")
	if (mode != "all_rw" && mode != "all_read_group_write") || (guest != "Yes" && guest != "No") || name != "Collective_"+mode+"_"+guest {
		t.Fatal("unexpected matrix selection")
	}
	group := func(name string) string { return `@"FACCESS+` + name + `"` }
	env := append(os.Environ(), "GLOBAL_BTRFS=", "GLOBAL_RECYCLE=", "SAMBA_DC_REALM=FILEACCESS.TEST", "SAMBA_FS_ADMIN_USERS="+group("File Admins"), "SAMBA_FS_NETBIOS_NAME=FS", "SAMBA_FS_INTERFACES=eth0", "SAMBA_FS_LOG_LEVEL=1", "SAMBA_FS_USE_DEFAULT_DOMAIN=Yes",
		"SAMBA_FS_SHARE_VALID_USERS=nobody, "+group("Domain Users")+", "+group("File Writers")+", "+group("File Admins"))
	writes := group("File Writers") + ", " + group("File Admins")
	domainACL := "r-x"
	if mode == "all_rw" {
		writes += ", " + group("Domain Users")
		domainACL = "rwx"
	}
	env = append(env, "SAMBA_FS_SHARE_WRITE_LIST="+writes, "SAMBA_FS_SHARE_DOMAIN_USERS_ACL="+domainACL)
	if os.Mkdir("/userdata/"+name, 0700) != nil {
		t.Fatal("fresh configured share")
	}
	cmd := exec.Command("/bin/bash", "/fixture-input/fix_perm.sh")
	cmd.Env = env
	if body, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("actual root initialization: %v %s", err, body)
	}
	template, err := os.Open("/fixture-input/smb.conf.envsubst")
	if err != nil {
		t.Fatal(err)
	}
	defer template.Close()
	cmd = exec.Command("envsubst")
	cmd.Env = env
	cmd.Stdin = template
	conf, err := cmd.Output()
	if err != nil || os.WriteFile("/etc/samba/smb.conf", conf, 0644) != nil {
		t.Fatal("actual share template")
	}
	if body, err := exec.Command("smbcontrol", "all", "reload-config").CombinedOutput(); err != nil {
		t.Fatalf("reload isolated member: %v %s", err, body)
	}
	config, err := ConfigFromEnv(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := NewResolver(config)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := resolver.ResolveSharedPolicy(t.Context())
	if err != nil {
		t.Fatal("actual group policy", err)
	}
	dirs, err := NewDirectoryPreparer(PreparationConfig{DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: os.Getenv("SAMBA_FS_USERDATA_PATH")})
	if err != nil {
		t.Fatal(err)
	}
	provider, _ := NewPreparedProvider(resolver, dirs)
	bindings := map[string]access.RuntimeBinding{}
	people := []struct {
		name, anchor string
		writer       bool
	}{{"alice", "11111111-1111-4111-8111-111111111111", true}, {"bob", "22222222-2222-4222-8222-222222222222", false}, {"jane doe", "33333333-3333-4333-8333-333333333333", true}, {"o_brien", "55555555-5555-4555-8555-555555555555", true}, {"sam%U", "66666666-6666-4666-8666-666666666666", false}}
	for _, person := range people {
		r := preparationRequest(t)
		r.Spec.Scope = "shared"
		r.Spec.Target = "/shared"
		r.Spec.Actor = person.anchor
		r.Spec.Access = "read_only"
		if person.writer || mode == "all_rw" {
			r.Spec.Access = "read_write"
		}
		r.Context.BindingVersion, _ = r.Spec.Digest()
		result, err := provider.Ensure(t.Context(), r)
		if err != nil {
			t.Fatal("actual shared ensure", person.name, err)
		}
		bindings[person.name] = access.RuntimeBinding{Request: r, Result: result}
		if !person.writer && mode != "all_rw" {
			r.Spec.Access = "read_write"
			r.Context.BindingVersion, _ = r.Spec.Digest()
			if _, err := provider.Ensure(t.Context(), r); err == nil {
				t.Fatal("ordinary read-only person got RW grant")
			}
		}
	}
	// Exercise the installed CLI, not just calls within the test process.
	request := bindings["alice"].Request
	raw, _ := json.Marshal(request)
	cmd = exec.Command("/usr/local/bin/anas-samba-file-access", "inspect")
	cmd.Stdin = bytes.NewReader(raw)
	cli, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shared CLI: %v %s", err, cli)
	}
	got, err := access.ParseResult(cli, request)
	if err != nil || got.Binding.Source != bindings["alice"].Result.Binding.Source {
		t.Fatal("CLI shared observation")
	}
	payload := "/fixture-transfer/payload"
	if os.WriteFile(payload, []byte("shared payload"), 0600) != nil {
		t.Fatal("payload")
	}
	smb := func(person, operation string, want bool) {
		t.Helper()
		args := []string{"//127.0.0.1/" + name}
		if person == "guest" {
			args = append(args, "-U", "anonymous%", "-N")
		} else {
			args = append(args, "-A", "/fixture-auth/"+person)
		}
		args = append(args, "-c", operation)
		command := exec.Command("smbclient", args...)
		if person == "sam%U" {
			action := ""
			switch operation {
			case "get Downloads/from-consumer /fixture-transfer/readback":
				action = "read"
			case "put " + payload + " Downloads/from-consumer":
				action = "write"
			default:
				t.Fatal("unknown literal-user operation")
			}
			command = exec.Command("python3", "/fixture-input/shared-client.py", name, action)
		}
		body, err := command.CombinedOutput()
		if (err == nil) != want {
			t.Fatalf("SMB role=%s operation=%s want=%v error=%v output=%s", person, operation, want, err, body)
		}
	}
	smb("alice", "put "+payload+" Downloads/from-consumer", true)
	for _, person := range people {
		smb(person.name, "get Downloads/from-consumer /fixture-transfer/readback", true)
		smb(person.name, "put "+payload+" Downloads/from-consumer", person.writer || mode == "all_rw")
	}
	smb("guest", "get Downloads/from-consumer /fixture-transfer/guest-read", guest == "Yes")
	smb("guest", "put "+payload+" Downloads/guest-write", false)
	smb("o_brien", "rename Downloads/from-consumer Downloads/smb-renamed", true)
	smb("jane doe", "del Downloads/smb-renamed", true)
	smb("alice", "put "+payload+" Downloads/from-consumer", true)
	// Shared root and leaf must still be admissible after actual SMB IO.
	if _, err := provider.Inspect(t.Context(), request); err != nil {
		t.Fatal("SMB IO changed prepared permission profile", err)
	}
	// Environment intent alone is not an authorization. A narrower configured
	// share must block local access even while its POSIX ACL remains unchanged.
	for _, override := range []string{"write list =", "path = /userdata/Other"} {
		changed := append(append([]byte{}, conf...), []byte("\n["+name+"]\n "+override+"\n")...)
		if os.WriteFile("/etc/samba/smb.conf", changed, 0644) != nil {
			t.Fatal("test config mismatch")
		}
		_, denied := provider.Ensure(t.Context(), request)
		if os.WriteFile("/etc/samba/smb.conf", conf, 0644) != nil {
			t.Fatal("restore owned configuration")
		}
		if denied == nil {
			t.Fatal("local Consumer bypassed configured Samba ceiling")
		}
	}
	if _, err := provider.Inspect(t.Context(), request); err != nil {
		t.Fatal("restored known share not recognized", err)
	}
	if policy.Directory != name {
		t.Fatal("default Share was hardcoded")
	}
	raw, _ = json.Marshal(bindings)
	if os.WriteFile("/fixture-transfer/"+name+".json", raw, 0600) != nil {
		t.Fatal("bindings output")
	}
	t.Logf("SHARED_SMB_MATRIX_VERIFIED mode=%s guest=%s actual_directory_roles=true arbitrary_default_name=false", mode, guest)
}
