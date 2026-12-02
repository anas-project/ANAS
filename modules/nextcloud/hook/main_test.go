package main

// TEST_CASES: NCT-T-001

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalcNextcloudUsesServiceContainerNames(t *testing.T) {
	env := map[string]string{
		"CONTAINER_PREFIX":  "anas_test_",
		"NEXTCLOUD_DB_TYPE": "postgres",
	}
	secrets := &secretStore{values: map[string]string{}}

	if _, err := calcNextcloud(env, "", secrets); err != nil {
		t.Fatal(err)
	}
	if got := env["NEXTCLOUD_IMAGINARY_HOSTNAME"]; got != "anas_test_nextcloud_imaginary" {
		t.Fatalf("imaginary hostname = %q", got)
	}
	if got := env["NEXTCLOUD_PUSH_HOSTNAME"]; got != "anas_test_nextcloud_push" {
		t.Fatalf("push hostname = %q", got)
	}
}

func TestTrashbinPolicyDefaultsAndRejectsUnsupportedValues(t *testing.T) {
	env := map[string]string{"NEXTCLOUD_DB_TYPE": "postgres"}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if env["NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION"] != "60,365" {
		t.Fatalf("trashbin retention default = %q", env["NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION"])
	}
	if env["NEXTCLOUD_FILES_TRASH_DELETE"] != "false" {
		t.Fatalf("manual trash deletion default = %q", env["NEXTCLOUD_FILES_TRASH_DELETE"])
	}
	for _, value := range []string{"auto", "0,0", "60,366", "60,365\""} {
		_, err := calcNextcloud(map[string]string{"NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION": value}, "", &secretStore{values: map[string]string{}})
		if err == nil {
			t.Fatalf("retention %q accepted", value)
		}
	}
}

func TestTrashbinPolicyAcceptsOverridesAndRejectsInvalidBoolean(t *testing.T) {
	env := map[string]string{
		"NEXTCLOUD_DB_TYPE":                       "postgres",
		"NEXTCLOUD_FILES_TRASH_DELETE":            "true",
		"NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION": "disabled",
	}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if env["NEXTCLOUD_FILES_TRASH_DELETE"] != "true" || env["NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION"] != "disabled" {
		t.Fatal("explicit trash-bin settings were overwritten")
	}
	env["NEXTCLOUD_FILES_TRASH_DELETE"] = "no"
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err == nil {
		t.Fatal("invalid manual deletion boolean accepted")
	}
}

func TestOIDCLogoutAppInstallStopsStartupOnFailure(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, oidc, ok := strings.Cut(string(task), "    install_and_enable_app user_oidc\n")
	step, _, end := strings.Cut(oidc, "    if ! occ integrity:check-app user_oidc")
	if !ok || !end {
		t.Fatal("OIDC logout app installation step missing")
	}
	for _, failure := range []string{"none", "copy", "enable"} {
		t.Run(failure, func(t *testing.T) {
			command := `failure=$1
su() { [ "$failure" != copy ]; }
occ() { [ "$*" = "app:enable anas_oidc_logout" ] && [ "$failure" != enable ]; }
` + step + "\nprintf 'ready\\n'\n"
			output, err := exec.Command("bash", "-c", command, "logout-install", failure).CombinedOutput()
			wantReady := failure == "none"
			if (err == nil) != wantReady || strings.Contains(string(output), "ready\n") != wantReady {
				t.Fatalf("failure=%s exit=%v output=%s", failure, err, output)
			}
		})
	}
}

func TestPinnedAppCannotFallBackToLatest(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	var functions []string
	for _, name := range []string{"pinned_app_release", "valid_app_archive", "retry_install_app"} {
		start := name + "() {"
		_, body, ok := strings.Cut(string(task), start)
		body, _, end := strings.Cut(body, "\n}")
		if !ok || !end {
			t.Fatalf("missing %s", name)
		}
		functions = append(functions, start+body+"\n}")
	}
	command := strings.Join(functions, "\n") + `
set -eu
install_app_from_store_mirror() { return 1; }
install_app_once() { echo "fallback $1"; }
sleep() { :; }
if retry_install_app user_oidc; then exit 1; fi
retry_install_app unpinned
printf partial > "$1"
read -r version checksum <<< "$(pinned_app_release user_oidc)"
test "$version" = 8.11.0
if valid_app_archive "$1" "$checksum"; then exit 1; fi
`
	output, err := exec.Command("bash", "-c", command, "app-pins", filepath.Join(t.TempDir(), "archive")).CombinedOutput()
	if err != nil || strings.Contains(string(output), "fallback user_oidc") || !strings.Contains(string(output), "fallback unpinned") {
		t.Fatalf("unexpected pinned-app fallback: %v\n%s", err, output)
	}
}

func TestTrashbinStartupWritesTypedOCCSettingsAndStopsOnFailure(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(task), "# Apply the official trash-bin settings")
	if start < 0 {
		t.Fatal("trash-bin configuration block missing")
	}
	block := string(task)[start:]
	end := strings.Index(block, "\n# cron")
	if end < 0 {
		t.Fatal("trash-bin configuration block has no end")
	}
	block = block[:end]
	for _, tc := range []struct {
		deletion, retention, failKey string
	}{
		{"false", "60,365", ""},
		{"true", "disabled", ""},
		{"false", "60,365", "files.trash.delete"},
		{"false", "60,365", "trashbin_retention_obligation"},
	} {
		t.Run(tc.deletion+"/"+tc.retention+"/"+tc.failKey, func(t *testing.T) {
			command := `NEXTCLOUD_FILES_TRASH_DELETE="$1"
NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION="$2"
fail_key="$3"
occ() {
  printf '%s\n' "$*"
  [ "$2" != "$fail_key" ]
}
` + block + "\nprintf 'ready\\n'\n"
			output, err := exec.Command("bash", "-c", command, "trashbin-test", tc.deletion, tc.retention, tc.failKey).CombinedOutput()
			if tc.failKey != "" {
				if err == nil || strings.Contains(string(output), "ready") {
					t.Fatalf("failed occ write did not stop startup: %v\n%s", err, output)
				}
				return
			}
			want := "config:system:set files.trash.delete --type=boolean --value=" + tc.deletion + "\n" +
				"config:system:set trashbin_retention_obligation --type=string --value=" + tc.retention + "\nready\n"
			if err != nil || string(output) != want {
				t.Fatalf("typed occ writes: %v\n got: %s\nwant: %s", err, output, want)
			}
		})
	}
}

func TestNextcloudLocalizationUsesUpstreamCodes(t *testing.T) {
	env := map[string]string{
		"CONTAINER_PREFIX": "anas_", "NEXTCLOUD_DB_TYPE": "postgres",
		"DEFAULT_LANGUAGE": "zh-Hant-HK", "DEFAULT_LOCALE": "en-SG",
	}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env["NEXTCLOUD_LANGUAGE"]; got != "zh_HK" && got != "zh_TW" {
		t.Fatalf("language = %q, want a traditional-Chinese upstream code", got)
	}
	if got := env["NEXTCLOUD_LOCALE"]; got != "en_SG" {
		t.Fatalf("locale = %q, want en_SG", got)
	}
	if got := env["NEXTCLOUD_PHONE_REGION"]; got != "SG" {
		t.Fatalf("phone region = %q, want SG from the regional format", got)
	}
	explicit := map[string]string{"CONTAINER_PREFIX": "anas_", "NEXTCLOUD_DB_TYPE": "postgres", "DEFAULT_LOCALE": "zh-CN", "NEXTCLOUD_PHONE_REGION": "HK"}
	if _, err := calcNextcloud(explicit, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := explicit["NEXTCLOUD_PHONE_REGION"]; got != "HK" {
		t.Fatalf("explicit phone region = %q, want HK", got)
	}
}

func TestNextcloudWarnsAndFallsBackForExplicitUnsupportedLanguage(t *testing.T) {
	env := map[string]string{
		"NEXTCLOUD_DB_TYPE": "postgres", "NEXTCLOUD_LANGUAGE": "cy-GB", "DEFAULT_LOCALE": "en-US",
	}
	warnings, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}})
	if err != nil {
		t.Fatalf("explicit unsupported language blocked processing: %v", err)
	}
	if len(warnings) != 1 || env["NEXTCLOUD_LANGUAGE"] == "cy-GB" {
		t.Fatalf("warnings = %v, fallback = %q", warnings, env["NEXTCLOUD_LANGUAGE"])
	}
}

func TestExplicitManagedAdminPasswordIsRejected(t *testing.T) {
	env := map[string]string{"NEXTCLOUD_DB_TYPE": "postgres", "NEXTCLOUD_ADMIN_PASSWORD": "legacy-cleartext"}
	_, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}})
	if err == nil || !strings.Contains(err.Error(), "not accepted as configuration") {
		t.Fatalf("error = %v", err)
	}
}

func TestManagedBreakGlassPlaintextIsNotPublishedToDeploymentEnv(t *testing.T) {
	req := hookRequest{Module: "nextcloud", Phase: "calculate", Env: map[string]string{
		"NEXTCLOUD_DB_TYPE": "postgres", "NEXTCLOUD_LOCAL_ADMIN__BREAK_GLASS_USERNAME": "admin_nc",
		"NEXTCLOUD_LOCAL_ADMIN__BREAK_GLASS_PASSWORD": "must-stay-in-hook-input",
	}, Secrets: map[string]string{}}
	resp, err := handle(req)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range resp.Env {
		if strings.Contains(key, "LOCAL_ADMIN") && strings.Contains(key, "PASSWORD") || value == "must-stay-in-hook-input" {
			t.Fatalf("plaintext published as %s", key)
		}
	}
	if _, ok := resp.Env["NEXTCLOUD_ADMIN_PASSWORD"]; ok {
		t.Fatal("legacy admin password was published")
	}
}

func TestNextcloudPublishesDirectBreakGlassEntry(t *testing.T) {
	env := map[string]string{"NEXTCLOUD_DB_TYPE": "postgres", "NEXTCLOUD_DOMAIN_PREFIX": "nc", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443"}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env["NEXTCLOUD_BREAK_GLASS_URL"]; got != "https://nc.example.test:443/login?direct=1" {
		t.Fatalf("URL = %q", got)
	}
}

func TestServiceKeysAreStableGeneratedSecrets(t *testing.T) {
	secrets := &secretStore{values: map[string]string{}}
	base := map[string]string{
		"DATA_PATH": "./data", "CONTAINER_PREFIX": "anas_", "NETWORK_PREFIX": "anas_",
		"NEXTCLOUD_DOMAIN_PREFIX": "nc", "BASE_DOMAIN": "nas.test", "TRAEFIK_BASE_PORT": "9000",
		"NEXTCLOUD_DB_TYPE": "postgres", "POSTGRES_NETWORK_NAME": "anas_postgres",
	}
	first := cloneMap(base)
	if _, err := calcNextcloud(first, "", secrets); err != nil {
		t.Fatal(err)
	}
	second := cloneMap(base)
	if _, err := calcNextcloud(second, "", secrets); err != nil {
		t.Fatal(err)
	}
	keys := []string{"NEXTCLOUD_TALK_INTERNAL_SECRET", "TALK_SIGNALING_SECRET", "NEXTCLOUD_IMAGINARY_SECRET"}
	for _, key := range keys {
		if first[key] == "" || first[key] != second[key] {
			t.Fatalf("%s is not stable", key)
		}
		if secrets.values[key] != first[key] {
			t.Fatalf("%s was not persisted", key)
		}
	}
	if first[keys[0]] == first[keys[1]] || first[keys[1]] == first[keys[2]] || first[keys[0]] == first[keys[2]] {
		t.Fatal("service secrets must be distinct")
	}
}

func TestLDAPIdentityUsesPrintableAnchorFromFirstInstall(t *testing.T) {
	env := map[string]string{
		"DATA_PATH": "./data", "CONTAINER_PREFIX": "anas_", "NETWORK_PREFIX": "anas_",
		"NEXTCLOUD_DOMAIN_PREFIX": "nc", "BASE_DOMAIN": "nas.test", "TRAEFIK_BASE_PORT": "9000",
		"NEXTCLOUD_DB_TYPE": "postgres", "POSTGRES_NETWORK_NAME": "anas_postgres",
		"SAMBA_DC_USER_CLASS_FILTER":         "(objectClass=user)",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
		"SAMBA_DC_USER_LOGIN_ATTRS":          "sAMAccountName,userPrincipalName,mail",
		"SAMBA_DC_USER_ENABLED_FILTER":       "(!(userAccountControl:1.2.840.113556.1.4.803:=2))",
	}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got, want := env["NEXTCLOUD_USER_FILTER"], "(&(objectClass=user)(anasIdentityAnchor=*))"; got != want {
		t.Fatalf("user filter = %q, want %q", got, want)
	}
	if got := env["NEXTCLOUD_USER_LOGIN_FILTER"]; strings.Contains(got, "objectGUID") {
		t.Fatalf("login filter must not accept the old identity attribute: %s", got)
	}
	if got := env["NEXTCLOUD_USER_LOGIN_FILTER"]; !strings.Contains(got, "(anasIdentityAnchor=%uid)") {
		t.Fatalf("OIDC subject must resolve through the LDAP login filter: %s", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__ATTRIBUTES"]; !strings.Contains(got, "anasIdentityAnchor:anasIdentityAnchor:1") {
		t.Fatalf("IAM registration does not publish the printable identity anchor: %s", got)
	}
}

func TestNextcloudApplicationGroupsUseRecursiveMembership(t *testing.T) {
	env := map[string]string{
		"NEXTCLOUD_DB_TYPE":                  "postgres",
		"SAMBA_DC_APP_FILTER":                "true",
		"SAMBA_DC_USER_CLASS_FILTER":         "(objectClass=user)",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
		"SAMBA_DC_BASE_APP_DN":               "OU=Apps,OU=Groups,DC=nas,DC=test",
		"SAMBA_DC_APP_ALL_DN":                "CN=APP_all,OU=Apps,OU=Groups,DC=nas,DC=test",
		"SAMBA_DC_ADMIN_GROUP_DN":            "CN=Admins,OU=Role,OU=Groups,DC=nas,DC=test",
	}
	if _, err := calcNextcloud(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env["NEXTCLOUD_USER_FILTER"]; strings.Count(got, "memberOf:1.2.840.113556.1.4.1941:=") != 3 {
		t.Fatalf("application group filter is not recursive for all alternatives: %s", got)
	}
}

func TestNextcloudOIDCIsDefaultAndPreservesLDAPProvisioning(t *testing.T) {
	secrets := &secretStore{values: map[string]string{}}
	env := map[string]string{
		"NEXTCLOUD_DB_TYPE":                  "postgres",
		"NEXTCLOUD_DOMAIN_PREFIX":            "nc",
		"BASE_DOMAIN":                        "example.test",
		"TRAEFIK_BASE_PORT":                  "9000",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
		"SAMBA_DC_APP_FILTER":                "true",
		"SAMBA_DC_ADMIN_GROUP_NAME":          "Admins",
	}
	if _, err := calcNextcloud(env, "", secrets); err != nil {
		t.Fatal(err)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__INTERFACE"]; got != "oidc" {
		t.Fatalf("interface = %q, want oidc", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__REDIRECT_URIS"]; got != "https://nc.example.test:9000/apps/user_oidc/code" {
		t.Fatalf("redirect URI = %q", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_URI"]; got != "https://nc.example.test:9000/index.php/apps/user_oidc/backchannel-logout/anas" {
		t.Fatalf("OIDC back-channel logout URI = %q", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_METHODS"]; got != "backchannel" {
		t.Fatalf("OIDC logout methods = %q", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_SESSION_REQUIRED"]; got != "true" {
		t.Fatalf("OIDC session-required flag = %q", got)
	}
	if got := env["ANAS_IAM_CLIENT__NEXTCLOUD__ALLOW_GROUPS"]; got != "APP_nextcloud,APP_all,Admins" {
		t.Fatalf("allow groups = %q, want direct, all-app, or administrator access", got)
	}

	if env["NEXTCLOUD_OIDC_CLIENT_SECRET"] == "" || secrets.values["NEXTCLOUD_OIDC_CLIENT_SECRET"] != env["NEXTCLOUD_OIDC_CLIENT_SECRET"] {
		t.Fatal("OIDC client secret was not generated and persisted")
	}
	if env["NEXTCLOUD_SAML_SP_PRIVATE_KEY"] != "" {
		t.Fatal("OIDC mode generated unused SAML private material")
	}
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(task), "--mapping-uid=sub") {
		t.Fatal("OIDC user ID must use the immutable subject matching the LDAP anchor UID")
	}
	if !strings.Contains(string(task), "--send-id-token-hint=1") {
		t.Fatal("OIDC logout must identify the session to the provider")
	}
	if !strings.Contains(string(task), `--postlogouturi="${NEXTCLOUD_OIDC_POST_LOGOUT_URI:-$NEXTCLOUD_DOMAIN_FULL}"`) {
		t.Fatal("OIDC logout must return only to the registered Nextcloud URI")
	}
}

func TestNextcloudTaskDisablesSAML(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	got := string(task)
	if strings.Contains(got, "install_and_enable_app user_saml") || strings.Contains(got, "saml:config:set") {
		t.Fatal("Nextcloud task still installs or configures SAML")
	}
	if !strings.Contains(got, "occ app:disable user_saml") {
		t.Fatal("Nextcloud task must disable user_saml left by a former SAML deployment")
	}
}

func TestCollaboraWOPIAllowlistCoversTraefikNetwork(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	got := string(task)
	for _, want := range []string{
		`getent ahostsv4 "$TRAEFIK_HOSTNAME"`,
		`net_get_interfaces()`,
		`--arg allowlist "$collabora_wopi_allowlist"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("Nextcloud WOPI allowlist reconciliation is missing %q", want)
		}
	}
	if strings.Contains(got, `--arg allowlist "$collabora_ipv4"`) {
		t.Fatal("WOPI allowlist must not use only the Collabora container IP")
	}
}

func TestSambaAdminsArePromotedAsTheDynamicNextcloudAdminGroup(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	got := string(task)
	if !strings.Contains(got, `occ ldap:promote-group --yes "$SAMBA_DC_ADMIN_GROUP_NAME"`) {
		t.Fatal("Samba Admins is not configured as Nextcloud's LDAP administrative group")
	}
	if strings.Contains(got, "occ group:adduser admin") || strings.Contains(got, "waiting_admin") {
		t.Fatal("bootstrap-only local admin membership must not replace the directory role mapping")
	}
}

func TestNextcloudAccountPasswordPolicyDefersToSamba(t *testing.T) {
	task, err := os.ReadFile("../nextcloud/root/usr/local/bin/task.sh")
	if err != nil {
		t.Fatal(err)
	}
	got := string(task)
	for _, want := range []string{
		`--no-interaction --type=integer --value="$SAMBA_DC_USER_MIN_PASS_LENGTH"`,
		`enforceNonCommonPassword`,
		`enforceHaveIBeenPwned`,
		`occ config:app:set password_policy historySize --no-interaction --type=integer --value=0`,
		`occ config:app:set password_policy expiration --no-interaction --type=integer --value=0`,
		`occ config:app:set password_policy maximumLoginAttempts --no-interaction --type=integer --value=0`,
		`--no-interaction --type=array --value='["account","sharing"]'`,
		`*sharing*) ;;`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("Nextcloud password-policy reconciliation is missing %q", want)
		}
	}
	if !strings.Contains(got, `--no-interaction --type=boolean --value=false`) {
		t.Fatal("Nextcloud-only account password validators are not disabled")
	}
	if !strings.Contains(got, `minLength_sharing`) || !strings.Contains(got, `enforceNonCommonPassword_sharing`) {
		t.Fatal("share-password policy is not preserved before reconciling the account policy")
	}
}
