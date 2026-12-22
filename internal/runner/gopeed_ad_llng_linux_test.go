//go:build linux

package runner

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func adUIFixture() bool { return os.Getenv("ANAS_GOPEED_AD") == "1" }

const adFixtureRoot = "/fixture/gopeed-ad"
const adFixtureDC = "anas-gopeed-ad-dc"
const adFixtureNetwork = "anas-gopeed-ad-private"

// TEST_CASES: GPD-T-011, GPD-T-012
// Real directory/Winbind/IAM/UI; every identity is from the new fixture AD.
// No test HTTP management route or application logout-token generator exists.
func TestGopeedInstalledADLLNGUI(t *testing.T) {
	if !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new isolated native AD/IAM/UI guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func adDocker(t *testing.T, args ...string) []byte {
	t.Helper()
	body, err := fileInstallDocker(t.Context(), nil, args...)
	if err != nil {
		_ = os.WriteFile("/fixture/logs/ad-operation-private.log", body, 0600)
		if len(args) >= 4 && args[0] == "exec" && args[1] == adFixtureDC && args[2] == "python3" && args[3] == "/fixture-input/change.py" {
			private, _ := fileInstallDocker(context.Background(), nil, "exec", adFixtureDC, "cat", "/run/anas-directory-operation-error")
			if len(private) > 0 {
				_ = os.WriteFile("/fixture/logs/ad-operation-private.log", private, 0600)
			}
		}
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "DIRECTORY_OPERATION_FAILED stage=") && len(line) < 200 {
				t.Log(line)
			}
		}
		t.Fatalf("isolated AD operation %s failed: %v", args[0], err)
	}
	return body
}

func adImage(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("/inputs/samba-image-id")
	id := strings.TrimSpace(string(raw))
	if err != nil || len(id) != 71 || !strings.HasPrefix(id, "sha256:") {
		t.Fatal("fixed image identity missing")
	}
	if _, err := hex.DecodeString(id[7:]); err != nil {
		t.Fatal("invalid fixed image")
	}
	return id
}

func setupGopeedAD(t *testing.T) {
	t.Helper()
	if !adUIFixture() || os.Geteuid() != 0 {
		t.Fatal("not AD fixture")
	}
	if os.Mkdir(adFixtureRoot, 0755) != nil {
		t.Fatal("AD fixture must be new")
	}
	for _, dir := range []string{"trust", "events"} {
		if os.Mkdir(filepath.Join(adFixtureRoot, dir), 0755) != nil {
			t.Fatal("AD roots")
		}
	}
	archive, err := os.Open("/inputs/samba-amd64.tgz")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	load := exec.CommandContext(ctx, "/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "load")
	load.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	load.Stdin = archive
	if _, err := load.CombinedOutput(); err != nil {
		t.Fatal("pinned Samba image load", err)
	}
	image := adImage(t)
	if strings.TrimSpace(string(adDocker(t, "image", "inspect", "--format", "{{.Architecture}}", image))) != "amd64" {
		t.Fatal("wrong Samba architecture")
	}
	networkArgs := []string{"network", "create", "--subnet=172.28.201.0/24"}
	if !releaseStackFixture() {
		networkArgs = append(networkArgs, "--internal")
	}
	adDocker(t, append(networkArgs, adFixtureNetwork)...)
	t.Cleanup(func() {
		if t.Failed() {
			body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "80", adFixtureDC)
			_ = os.WriteFile("/fixture/logs/ad-dc-private.log", body, 0600)
			t.Logf("private AD diagnostic retained: %d bytes", len(body))
		}
		_, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", adFixtureDC)
		_, _ = fileInstallDocker(context.Background(), nil, "network", "rm", adFixtureNetwork)
	})
	args := []string{"run", "-d", "--name", adFixtureDC, "--hostname=dc", "--network", adFixtureNetwork, "--ip=172.28.201.10", "--network-alias=dc.fileaccess.test", "--add-host=dc.fileaccess.test:127.0.0.1", "--cap-add=SYS_ADMIN", "--entrypoint=/bin/bash",
		"--env", "ANAS_GOPEED_AD_FIXTURE=offline-ad-v1", "--mount", "type=bind,src=/run/anas-fileaccess-install/marker,dst=/run/fixture-marker,readonly",
		"--mount", "type=bind,src=/inputs/ad,dst=/fixture-input,readonly", "--mount", "type=bind,src=/inputs/anchor-worker,dst=/fixture-anchor,readonly",
		"--mount", "type=bind,src=" + adFixtureRoot + "/trust,dst=/fixture-trust", "--mount", "type=bind,src=" + adFixtureRoot + "/events,dst=/fixture-events"}
	if releaseStackFixture() {
		// Only the fresh guest's Docker bridge. The physical lab host never
		// receives a DNS listener or resolver change.
		args = append(args, "--publish", "172.17.0.1:53:53/udp", "--publish", "172.17.0.1:53:53/tcp")
	}
	adDocker(t, append(args, image, "/fixture-input/directory.sh", "dc")...)
	// This creates a complete new AD (including schema/database upgrades),
	// not a runtime wake operation. Keep it finite without borrowing the
	// application's short startup limit for this one-time fixture setup.
	deadline := time.Now().Add(240 * time.Second)
	for {
		if _, err := fileInstallDocker(t.Context(), nil, "exec", adFixtureDC, "python3", "-c", "import socket; socket.create_connection(('127.0.0.1',636),1).close()"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fresh AD LDAPS did not start")
		}
		time.Sleep(400 * time.Millisecond)
	}
	t.Log("REAL_AD_LDAPS_STARTED")
	if formalHookFixture() {
		for _, ou := range []string{"OU=Groups", "OU=Apps,OU=Groups"} {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "ou", "create", ou+",DC=fileaccess,DC=test")
		}
		if releaseStackFixture() {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "ou", "create", "OU=Role,OU=Groups,DC=fileaccess,DC=test")
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "add", "Admins", "--groupou=OU=Role,OU=Groups")
		}
		if hermesFixture() {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "add", "APP_hermes", "--groupou=OU=Apps,OU=Groups")
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "APP_hermes", "alice,bob")
		}
		for _, group := range []string{"APP_gopeed", "APP_all"} {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "add", group, "--groupou=OU=Apps,OU=Groups")
		}
		if releaseStackFixture() && os.Getenv("ANAS_RELEASE_JOIN") == "1" {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "Admins", "bob")
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "APP_gopeed", "APP_all,alice")
		} else {
			adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "APP_gopeed", "APP_all,alice,bob")
		}
	}
	// Prove the exact directory mutation client can bind and resolve the two
	// newly created people before spending a full browser run on the fixture.
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "verify")
	if publicTargetsFixture() {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "add", "File Admins")
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "File Admins", "jane doe")
	}
}

func configureGopeedADProvider(t *testing.T, workspace string, compose map[string]any, operations map[string]ProviderOperation) {
	t.Helper()
	compose["networks"] = map[string]any{"identity": map[string]any{"external": true, "name": adFixtureNetwork}}
	compose["services"].(map[string]any)["files"] = map[string]any{
		"image": adImage(t), "hostname": "fs", "entrypoint": []string{"/bin/bash", "/fixture-input/directory.sh", "member"},
		"networks": []string{"identity"}, "dns": []string{"172.28.201.10"}, "extra_hosts": []string{"dc.fileaccess.test:172.28.201.10"},
		"environment": map[string]string{
			"ANAS_GOPEED_AD_FIXTURE": "offline-ad-v1", "SAMBA_DC_LDAPS_SERVER_URL_PORT": "ldaps://dc.fileaccess.test:636",
			"SAMBA_DC_LDAP_BIND_DN": "CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test", "SAMBA_DC_LDAP_BIND_PASSWORD": "Only-Disposable-Fixture-2026!",
			"SAMBA_DC_BASE_DN": "DC=fileaccess,DC=test", "SAMBA_DC_BASE_USERS_DN": "OU=People,DC=fileaccess,DC=test", "SAMBA_DC_WORKGROUP": "FACCESS",
			"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor", "SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE": "mS-DS-ConsistencyGuid",
			"SAMBA_FS_USERDATA_PATH": filepath.Join(workspace, gopeedFixtureData()),
		},
		"volumes": []any{
			fileInstallBind("/inputs/ad", "/fixture-input", true), fileInstallBind("/inputs/bin/anas-samba-file-access", "/usr/local/bin/anas-samba-file-access", true),
			fileInstallBind("/run/anas-fileaccess-install/marker", "/run/fixture-marker", true), fileInstallBind(adFixtureRoot+"/trust", "/fixture-trust", true),
			fileInstallBind(filepath.Join(workspace, gopeedFixtureData()), "/userdata", false),
		},
	}
	if releaseStackFixture() {
		// The real samba_fs imports the platform role from samba_dc.
		// The independent file Provider needs the same role as LLNG.
		files := compose["services"].(map[string]any)["files"].(map[string]any)
		files["environment"].(map[string]string)["SAMBA_DC_ADMIN_GROUP_NAME"] = "Admins"
	}
	if applyPublishFixture() {
		// Ordinary IAM scenarios never recreate this member. Publication does;
		// preserve its existing Home ownership catalog from the first ensure,
		// as the real Samba FS Module's persistent /var/lib/samba does.
		service := compose["services"].(map[string]any)["files"].(map[string]any)
		service["volumes"] = append(service["volumes"].([]any), fileInstallBind(filepath.Join(workspace, gopeedFixtureClaims()), "/var/lib/samba/anas-file-access", false))
	}
	if publicTargetsFixture() {
		service := compose["services"].(map[string]any)["files"].(map[string]any)
		env := service["environment"].(map[string]string)
		for key, value := range map[string]string{"ANAS_GOPEED_PUBLIC_TARGETS": "1", "SHARE_DIR_NAME": "CollectiveDownloads", "SHARE_ACCESS_MODE": "all_read_group_write", "SHARE_GUEST_READ_ONLY": "No", "SAMBA_DC_FS_SHARE_RW_GROUP_NAME": "File Writers", "SAMBA_DC_FS_ADMIN_GROUP_NAME": "File Admins"} {
			env[key] = value
		}
	}
	if formalHookFixture() {
		operations["inspect_identity"] = ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"/usr/local/bin/anas-samba-file-access", "inspect-identity"}}
	}
	for _, action := range []string{"ensure", "inspect"} {
		operations[action] = ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"/usr/local/bin/anas-samba-file-access", action}}
	}
}

func waitGopeedADMember(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(65 * time.Second)
	for {
		if _, err := fileInstallDocker(t.Context(), nil, "exec", "admission_sample_files-files-1", "wbinfo", "--check-secret"); err == nil {
			if !publicTargetsFixture() {
				return
			}
			// The public fixture starts smbd after initializing the real share.
			// Winbind trust alone is ready earlier; freezing identity then misses
			// smbd's BUILTIN Users membership and correctly fails a later check.
			// Observe the complete existing startup boundary instead of dropping
			// the new group or weakening runtime identity comparison.
			if _, err := fileInstallDocker(t.Context(), nil, "exec", "admission_sample_files-files-1", "/bin/sh", "-ec",
				`test -f /run/identity-fixture-ready; smbcontrol smbd ping >/dev/null; g=$(wbinfo --sid-to-gid=S-1-5-32-545); test "$(wbinfo --gid-to-sid="$g")" = S-1-5-32-545; wbinfo --user-groups=alice | grep -Fqx "$g"; wbinfo --user-groups=bob | grep -Fqx "$g"`); err == nil {
				t.Log("PUBLIC_MEMBER_SMB_AND_IDENTITY_READY")
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("actual member trust unavailable")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func actualADBinding(t *testing.T, workspace, id string) fileaccess.RuntimeBinding {
	t.Helper()
	set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(workspace, "data/gopeed/configs", id, "runtime-binding.json"))
	if err != nil || len(set.Bindings) != 1 && !(publicTargetsFixture() && len(set.Bindings) == 2) {
		t.Fatal("actual protected file binding unavailable", err)
	}
	if set.Bindings[0].Request.Spec.Scope != "personal" || set.Bindings[0].Request.Spec.Target != "/downloads" {
		t.Fatal("personal binding order or purpose changed")
	}
	return set.Bindings[0]
}

func configureLLNGDirectory(t *testing.T, c map[string]any, root string) {
	t.Helper()
	// The ANAS Module declares separate sessions and oidcsessions tables.
	// Match that separation with two native File stores in this fresh fixture,
	// before either issuer creates a grant. Do not repoint a live token store
	// or share SSO records with the watcher's OIDC grant enumeration.
	storage, ok := c["globalStorage"].(string)
	options, optionsOK := c["globalStorageOptions"].(map[string]any)
	if !ok || storage == "" || !optionsOK || len(options) == 0 || c["oidcStorage"] != nil {
		t.Fatal("unexpected fixed native session storage")
	}
	c["oidcStorage"] = storage
	copyOptions := make(map[string]any, len(options))
	for key, value := range options {
		copyOptions[key] = value
	}
	copyOptions["Directory"] = "/var/lib/lemonldap-ng/oidcsessions"
	copyOptions["LockDirectory"] = "/var/lib/lemonldap-ng/oidcsessions/lock"
	c["oidcStorageOptions"] = copyOptions
	delete(c["macros"].(map[string]any), "anasIdentityAnchor")
	for key, value := range map[string]any{
		"authentication": "AD", "userDB": "AD", "passwordDB": "AD",
		"ldapServer": "ldaps://dc.fileaccess.test", "ldapPort": 636, "ldapVerify": "require", "ldapCAFile": "/fixture-directory-ca.pem", "ldapVersion": 3,
		"managerDn": "CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test", "managerPassword": "Only-Disposable-Fixture-2026!",
		"ldapBase": "OU=People,DC=fileaccess,DC=test", "ldapGroupBase": "CN=Users,DC=fileaccess,DC=test",
		"AuthLDAPFilter": "(&(objectClass=user)(sAMAccountName=$user))", "whatToTrace": "anasIdentityAnchor",
		"ldapGroupObjectClass": "group", "ldapGroupAttributeName": "member", "ldapGroupAttributeNameGroup": "dn", "ldapGroupAttributeNameSearch": "cn", "ldapGroupAttributeNameUser": "dn", "ldapGroupRecursive": 1,
		"ldapExportedVars":     map[string]string{"uid": "sAMAccountName", "cn": "displayName", "mail": "mail", "anasIdentityAnchor": "anasIdentityAnchor", "anasAccountControl": "userAccountControl", "anasAccountState": "msDS-User-Account-Control-Computed", "anasAccountExpires": "accountExpires"},
		"handlerInternalCache": 0, "localSessionStorage": "", "tokenUseGlobalStorage": 1,
		"customPlugins":       "Lemonldap::NG::Portal::Plugins::AnasOIDC",
		"customPluginsParams": map[string]string{"anasPolicyClients": "anas-gopeed", "anasAdminGroup": "Domain Admins"},
	} {
		c[key] = value
	}
	c["oidcRPMetaDataOptions"].(map[string]any)["gopeed"].(map[string]any)["oidcRPMetaDataOptionsRule"] = "defined($anasIdentityAnchor) and $anasIdentityAnchor ne '' and inGroup('Gopeed Users')"
	if adRecoveryFixture() {
		// Ordinary logout/retried session notices carry their native SID;
		// subject-wide policy notifications retain the captured CAEP cutoff.
		c["oidcRPMetaDataOptions"].(map[string]any)["gopeed"].(map[string]any)["oidcRPMetaDataOptionsLogoutSessionRequired"] = 1
	}
	if os.Mkdir(filepath.Join(root, "dirwatch"), 0700) != nil || os.Chown(filepath.Join(root, "dirwatch"), 33, 33) != nil {
		t.Fatal("private native watcher state")
	}
}

func waitNativeDirectoryWatcher(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for {
		body, err := os.ReadFile("/fixture/llng-native/dirwatch/health.json")
		var health struct {
			Checked int64  `json:"checked"`
			Pending uint64 `json:"pending"`
		}
		decodeErr := err
		if err == nil {
			decodeErr = json.Unmarshal(body, &health)
		}
		if decodeErr == nil && health.Pending == 0 && health.Checked > time.Now().Add(-10*time.Second).Unix() {
			return
		}
		if time.Now().After(deadline) {
			// A log line saying reconciliation committed cannot establish a
			// fresh, pending-free health record. Retain the actual readiness
			// predicates, never token-bearing durable notification state.
			observed := map[string]any{"health_read": err == nil, "health_decoded": decodeErr == nil,
				"checked": health.Checked, "pending": health.Pending, "observed_at": time.Now().Unix()}
			raw, _ := json.MarshalIndent(observed, "", "  ")
			_ = os.WriteFile("/fixture/logs/ad-watcher-readiness.json", raw, 0600)
			t.Logf("DIRECTORY_READINESS_UNCONFIRMED health_read=%t health_decoded=%t checked=%d pending=%d", err == nil, decodeErr == nil, health.Checked, health.Pending)
			body, _ := fileInstallDocker(t.Context(), nil, "exec", "anas-llng-official-ui-fixture", "cat", "/tmp/anas-directory-watch.log")
			_ = os.WriteFile("/fixture/logs/ad-watcher-private.log", body, 0600)
			t.Fatal("native directory watcher readiness was not confirmed")
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func adLLNGArguments(args []string) []string {
	end := append([]string(nil), args[len(args)-3:]...)
	args = args[:len(args)-3]
	args = append(args, "--add-host", "dc.fileaccess.test:172.28.201.10", "--env", "SAMBA_DC_ADMIN_GROUP_NAME=Domain Admins")
	for _, mount := range []string{
		"type=bind,src=" + adFixtureRoot + "/trust/ca.crt,dst=/fixture-directory-ca.pem,readonly",
		"type=bind,src=" + adFixtureRoot + "/events,dst=/var/lib/anas-directory-events,readonly",
		"type=bind,src=/fixture/llng-native/dirwatch,dst=/var/lib/anas-dirwatch",
		"type=bind,src=/inputs/llng,dst=/opt/anas,readonly",
		"type=bind,src=/inputs/llng/Lemonldap/NG/Portal/Issuer/OpenIDConnect.pm,dst=/usr/share/perl5/Lemonldap/NG/Portal/Issuer/OpenIDConnect.pm,readonly",
		"type=bind,src=/inputs/llng/Lemonldap/NG/Portal/Auth/AD.pm,dst=/usr/share/perl5/Lemonldap/NG/Portal/Auth/AD.pm,readonly",
		"type=bind,src=/inputs/llng/AnasOIDC.pm,dst=/usr/share/perl5/Lemonldap/NG/Portal/Plugins/AnasOIDC.pm,readonly",
		"type=bind,src=/inputs/llng/AnasDirectory.pm,dst=/usr/share/perl5/Lemonldap/NG/Portal/Plugins/AnasDirectory.pm,readonly",
		"type=bind,src=/inputs/llng/PolicyRecipients.pm,dst=/usr/share/perl5/Anas/LLNG/PolicyRecipients.pm,readonly",
	} {
		args = append(args, "--mount", mount)
	}
	end[2] = "install -d -o www-data -g www-data -m 0700 /var/lib/lemonldap-ng/oidcsessions /var/lib/lemonldap-ng/oidcsessions/lock; touch /var/lib/lemonldap-ng/conf/.anas-ready; " + end[2]
	return append(args, end...)
}

func verifyADIdentity(t *testing.T, binding fileaccess.RuntimeBinding) {
	t.Helper()
	id := binding.Result.Identity
	uid := strings.TrimSpace(string(adDocker(t, "exec", "admission_sample_files-files-1", "wbinfo", "--sid-to-uid="+id.Principal)))
	if uid != strconv.FormatUint(uint64(id.UID), 10) {
		t.Fatal("file identity is not the real Winbind mapping")
	}
	for _, group := range id.Groups {
		sid := strings.TrimSpace(string(adDocker(t, "exec", "admission_sample_files-files-1", "wbinfo", "--gid-to-sid="+strconv.FormatUint(uint64(group), 10))))
		back := strings.TrimSpace(string(adDocker(t, "exec", "admission_sample_files-files-1", "wbinfo", "--sid-to-gid="+sid)))
		if back != strconv.FormatUint(uint64(group), 10) {
			t.Fatal("actual file group no longer resolves")
		}
	}
	t.Logf("REAL_AD_FILE_BINDING uid=%d gid=%d groups=%d", id.UID, id.GID, len(id.Groups))
}

func verifyADRevocation(t *testing.T, workspace string, api *engineRuntime.Client) {
	t.Helper()
	// Alice has already logged out normally. The existing native recipient
	// ledger must still revoke her running background instance when her actual
	// directory group is removed. Bob remains an unaffected observer.
	bob, err := api.Control(t.Context(), multiHTTPInstance, "inspect", "", 30)
	if err != nil || !bob.Ready() {
		t.Fatal("second user's runtime unavailable")
	}
	for _, entry := range []struct{ operation, id, attribute, dn string }{
		{"remove-alice", httpFixtureInstance, "member", "CN=Gopeed Users,CN=Users,DC=fileaccess,DC=test"},
		{"disable-bob", multiHTTPInstance, "userAccountControl", "CN=bob,OU=People,DC=fileaccess,DC=test"},
	} {
		prior, _ := os.ReadFile(adFixtureRoot + "/events/events.jsonl")
		started := time.Now()
		adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", entry.operation)
		deadline := time.Now().Add(65 * time.Second)
		var eventSeq uint64
		var committedCursor uint64
		var committed struct {
			Cursor     json.Number `json:"cursor"`
			Reconciled int64       `json:"reconciled"`
		}
		for {
			current, journalErr := os.ReadFile(adFixtureRoot + "/events/events.jsonl")
			if journalErr != nil || !bytes.HasPrefix(current, prior) {
				t.Fatal("actual directory journal unavailable")
			}
			for _, line := range bytes.Split(current[len(prior):], []byte{'\n'}) {
				var record struct {
					Seq        uint64   `json:"seq"`
					Attributes []string `json:"attributes"`
					Operation  string   `json:"op"`
					DN         string   `json:"dn"`
				}
				if json.Unmarshal(line, &record) != nil || record.Seq == 0 || record.Operation != "Modify" || !strings.EqualFold(record.DN, entry.dn) {
					continue
				}
				for _, attribute := range record.Attributes {
					if strings.EqualFold(attribute, entry.attribute) && record.Seq > eventSeq {
						eventSeq = record.Seq
					}
				}
			}
			// A directory record and stopped process alone do not prove that
			// the subscriber committed this event and acknowledged callbacks.
			// Read its real durable state without triggering a reconcile here.
			var health struct {
				Checked int64       `json:"checked"`
				Pending uint64      `json:"pending"`
				Cursor  json.Number `json:"cursor"`
			}
			cursorBody, cursorErr := os.ReadFile("/fixture/llng-native/dirwatch/cursor.json")
			healthBody, healthErr := os.ReadFile("/fixture/llng-native/dirwatch/health.json")
			acknowledged := false
			if cursorErr == nil && healthErr == nil && json.Unmarshal(cursorBody, &committed) == nil && json.Unmarshal(healthBody, &health) == nil {
				// Perl's native JSON encoder may preserve the validated journal
				// sequence as a decimal string. Parse both encodings exactly;
				// negatives, fractions, exponents and missing values still fail.
				var parseErr error
				committedCursor, parseErr = strconv.ParseUint(committed.Cursor.String(), 10, 64)
				healthCursor, healthParseErr := strconv.ParseUint(health.Cursor.String(), 10, 64)
				acknowledged = eventSeq > 0 && parseErr == nil && healthParseErr == nil &&
					committedCursor >= eventSeq && healthCursor >= eventSeq && health.Pending == 0 &&
					committed.Reconciled >= started.Unix() && health.Checked >= started.Unix()
			}
			state, e := api.Control(t.Context(), entry.id, "inspect", "", 15)
			if e == nil && state.Stopped() && acknowledged {
				break
			}
			if time.Now().After(deadline) {
				body, _ := fileInstallDocker(t.Context(), nil, "exec", "anas-llng-official-ui-fixture", "cat", "/tmp/anas-directory-watch.log")
				_ = os.WriteFile("/fixture/logs/ad-watcher-private.log", body, 0600)
				t.Fatalf("directory stop/acknowledgement incomplete: operation=%s event_seq=%d cursor=%d pending=%d stopped=%t observed=%t", entry.operation, eventSeq, committedCursor, health.Pending, e == nil && state.Stopped(), e == nil)
			}
			time.Sleep(400 * time.Millisecond)
		}
		if entry.operation == "remove-alice" {
			observed, e := api.Control(t.Context(), multiHTTPInstance, "inspect", "", 30)
			if e != nil || !observed.Ready() || observed.Generation != bob.Generation {
				t.Fatal("Alice group removal affected Bob")
			}
		}
		t.Logf("REAL_AD_POLICY_STOP operation=%s elapsed_ms=%d event_seq=%d committed_cursor=%d pending=0", entry.operation, time.Since(started).Milliseconds(), eventSeq, committedCursor)
	}
	for _, entry := range []struct{ home, name string }{{"alice", "admission.bin"}, {"bob", "bob-ui.bin"}} {
		body, e := os.ReadFile(filepath.Join(workspace, gopeedFixtureData()+"/Home", entry.home, "Downloads", entry.name))
		if e != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("directory revocation changed original user files")
		}
	}
	t.Log("REAL_AD_IAM_UI_AND_DIRECTORY_REVOKE_VERIFIED")
}

// TEST_CASES: GPD-T-011
func TestGopeedDirectoryCursorEncoding(t *testing.T) {
	for _, test := range []struct {
		input string
		valid bool
	}{
		{`{"cursor":2}`, true}, {`{"cursor":"2"}`, true},
		{`{"cursor":-2}`, false}, {`{"cursor":"-2"}`, false},
		{`{"cursor":2.5}`, false}, {`{"cursor":"2e0"}`, false},
		{`{"cursor":null}`, false}, {`{}`, false}, {`{"cursor":true}`, false},
	} {
		var value struct {
			Cursor json.Number `json:"cursor"`
		}
		err := json.Unmarshal([]byte(test.input), &value)
		cursor, parseErr := strconv.ParseUint(value.Cursor.String(), 10, 64)
		if got := err == nil && parseErr == nil && cursor == 2; got != test.valid {
			t.Errorf("cursor encoding accepted=%t expected=%t: %s", got, test.valid, test.input)
		}
	}
}

func initialDownloadBinding(t *testing.T, workspace string, index int, id string) fileaccess.RuntimeBinding {
	t.Helper()
	if formalHookFixture() {
		return publishedBinding(t, workspace, index)
	}
	return actualADBinding(t, workspace, id)
}
