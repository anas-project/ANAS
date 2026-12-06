// TEST_CASES: LLNG-READY-T-015
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraefikAddressLookupWaitsForPingOutput(t *testing.T) {
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	var lookup string
	for _, line := range strings.Split(string(script), "\n") {
		if strings.HasPrefix(line, "traefik_ip=$(") {
			lookup = line
		}
	}
	if lookup == "" {
		t.Fatal("missing Traefik address lookup")
	}
	// A reply can arrive after the header has already reached sed. The old
	// early quit closed the pipe and intermittently killed the producer.
	setup := `set -eo pipefail
TRAEFIK_HOSTNAME=proxy.test
ping() {
  printf 'PING proxy.test (192.0.2.17): 56 data bytes\n'
  sleep 0.1
  printf '64 bytes from 192.0.2.17: icmp_seq=0\n'
}
`
	cmd := exec.Command("bash", "-c", setup+lookup+"\nprintf '%s' \"$traefik_ip\"")
	output, err := cmd.CombinedOutput()
	if err != nil || string(output) != "192.0.2.17" {
		t.Fatalf("delayed ping aborted lookup: %v, output=%q", err, output)
	}
	cmd = exec.Command("bash", "-c", "set -eo pipefail\nTRAEFIK_HOSTNAME=proxy.test\nping() { return 2; }\n"+lookup)
	if err := cmd.Run(); err == nil {
		t.Fatal("failed address lookup must still stop configuration")
	}
}

func TestTrustedOIDCRoleUsesPerRPGroupMacro(t *testing.T) {
	body, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	source := string(body)
	// The OIDC role must be a per-RP macro: LLNG evaluates global macros
	// before groups, so a global inGroup() macro always yields 'user'.
	for _, want := range []string{`.ldapExportedVars.anasRole`, `.oidcRPMetaDataMacros`, `.macros.anasRole`, `if [ "$attr" = "anasRole" ]`, `lemonldap_ng_cli_addkey oidcRPMetaDataMacros/$app anasRole`, `? 'admin' : 'user'`, `elif [ "$attr" != "groups" ]`} {
		if !strings.Contains(source, want) {
			t.Fatalf("trusted role setup missing %q", want)
		}
	}
	if strings.Contains(source, `lemonldap_ng_cli_addkey macros anasRole`) {
		t.Fatal("global anasRole macro is evaluated before groups")
	}
}

func TestTrustedOIDCRoleAttributeLoop(t *testing.T) {
	body, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	source := string(body)
	attributeLoop := func(protocol string) string {
		t.Helper()
		start := strings.Index(source, "for app in $"+protocol+"_APPS; do")
		if start < 0 {
			t.Fatalf("missing %s configuration loop", protocol)
		}
		section := source[start:]
		start = strings.Index(section, "    index=1\n")
		if start < 0 {
			t.Fatalf("missing %s attribute loop", protocol)
		}
		section = section[start:]
		end := strings.Index(section, "    done\n")
		if end < 0 {
			t.Fatalf("unterminated %s attribute loop", protocol)
		}
		return section[:end+len("    done\n")]
	}
	samlLoop, oidcLoop := attributeLoop("SAML_SP"), attributeLoop("OIDC_RP")
	for _, withSAML := range []bool{false, true} {
		t.Run(fmt.Sprintf("with_SAML_%t", withSAML), func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "role-configuration.log")
			setup := `set -eo pipefail
if (( BASH_VERSINFO[0] < 4 )); then exit 77; fi
record_cli() { printf '%s\n' "$*" >> "$ROLE_CALLS"; }
lemonldap_ng_cli_addkey=record_cli
SAMBA_DC_ADMIN_GROUP_NAME=Admins
app=immich
OIDC_RP__IMMICH__ATTR01=anas_role,anasRole,1
OIDC_RP__IMMICH__ATTR02=email,mail,1
`
			if withSAML {
				setup += "SAML_SP__IMMICH__ATTR01=anas_role,anasRole,1\nSAML_SP__IMMICH__ATTR02=saml_mail,mail,1\nSAML_SP__IMMICH__ATTR03=application_groups,groups,0\n" + samlLoop
			}
			cmd := exec.Command("bash", "-c", setup+oidcLoop)
			cmd.Env = append(os.Environ(), "ROLE_CALLS="+logPath)
			output, err := cmd.CombinedOutput()
			if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
				t.Skip("LLNG configuration requires Bash 4 or later; validate on Linux")
			}
			if err != nil {
				t.Fatalf("attribute loop failed: %v\n%s", err, output)
			}
			calls, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			actual := string(calls)
			if strings.Contains(actual, "ldapExportedVars anasRole") {
				t.Fatalf("reserved role was exported from LDAP:\n%s", actual)
			}
			if got := strings.Count(actual, `oidcRPMetaDataMacros/immich anasRole inGroup("Admins") ? 'admin' : 'user'`); got != 1 {
				t.Fatalf("per-RP trusted macro count = %d, want 1:\n%s", got, actual)
			}
			for _, line := range strings.Split(actual, "\n") {
				if strings.HasPrefix(line, "macros anasRole") {
					t.Fatalf("global anasRole macro is evaluated before groups:\n%s", actual)
				}
			}
			for _, want := range []string{"oidcRPMetaDataExportedVars/immich anas_role anasRole", "ldapExportedVars mail mail"} {
				if !strings.Contains(actual, want) {
					t.Fatalf("OIDC configuration missing %q:\n%s", want, actual)
				}
			}
			if withSAML {
				for _, want := range []string{
					`samlSPMetaDataMacros/immich anasRole inGroup("Admins") ? 'admin' : 'user'`,
					"samlSPMetaDataExportedAttributes/immich anasRole 1;anas_role;;",
					"samlSPMetaDataExportedAttributes/immich mail 1;saml_mail;;",
					"samlSPMetaDataExportedAttributes/immich groups 0;application_groups;;",
				} {
					if !strings.Contains(actual, want) {
						t.Fatalf("SAML source-to-attribute mapping missing %q:\n%s", want, actual)
					}
				}
			}
		})
	}
}

// The calculate environment is shared with every module that has this one in its
// dependency closure, which since the IAM binding includes all SSO consumers.
// The signing key must therefore never be published there.
func TestCalculateDoesNotPublishThePrivateKey(t *testing.T) {
	e := map[string]string{
		"LLNG_DOMAIN_PREFIX":    "auth",
		"BASE_DOMAIN":           "nas.test",
		"TRAEFIK_BASE_PORT":     "9000",
		"LLNG_DB_TYPE":          "postgres",
		"POSTGRES_NETWORK_NAME": "net",
	}
	secrets := &secretStore{values: map[string]string{}}
	if err := identityCalc("LLNG")(e, secrets); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"LLNG_SAML_SERVICE_PRIVATE_KEY", "LLNG_OIDC_SERVICE_PRIVATE_KEY"} {
		if e[key] != "" {
			t.Fatalf("%s was published to the shared calculate environment", key)
		}
	}
	if !strings.Contains(e["LLNG_SAML_SERVICE_PUBLIC_KEY"], "CERTIFICATE") {
		t.Fatal("the public certificate must still be published; consumers validate assertions with it")
	}
	if secrets.values["LLNG_SERVICE_PRIVATE_KEY"] == "" {
		t.Fatal("the private key must still be generated and stored")
	}
}

// render_env is module-local, so the container config script gets its key there.
func TestRenderEnvRestoresThePrivateKey(t *testing.T) {
	secrets := &secretStore{values: map[string]string{
		"LLNG_SERVICE_PRIVATE_KEY": "-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----\n",
	}}
	e := map[string]string{}
	applyServicePrivateKeys("LLNG", e, secrets)
	for _, key := range []string{"LLNG_SAML_SERVICE_PRIVATE_KEY", "LLNG_OIDC_SERVICE_PRIVATE_KEY"} {
		v := e[key]
		if !strings.HasPrefix(v, `"`) || !strings.Contains(v, "BEGIN RSA PRIVATE KEY") {
			t.Fatalf("%s = %q, want the quoted PEM the config script expects", key, v)
		}
	}
}

func TestDatabaseBindingSupportsPostgresAndMariaDB(t *testing.T) {
	for _, dbType := range []string{"postgres", "mariadb"} {
		t.Run(dbType, func(t *testing.T) {
			e := map[string]string{
				"LLNG_DB_TYPE":     dbType,
				"LLNG_DB_HOST":     "anas_" + dbType,
				"LLNG_DB_PORT":     map[string]string{"postgres": "5432", "mariadb": "3306"}[dbType],
				"LLNG_DB_USERNAME": "lemonldap_ng",
				"LLNG_DB_PASSWORD": "dedicated-secret",
				"LLNG_NETWORK_DB":  "anas_" + dbType,
			}
			if err := moduleIdentity("LLNG", e, ""); err != nil {
				t.Fatal(err)
			}
			checks := map[string]string{
				"DB_HOST":     "anas_" + dbType,
				"DB_POST":     map[string]string{"postgres": "5432", "mariadb": "3306"}[dbType],
				"DB_USER":     "lemonldap_ng",
				"DB_PASSWORD": "dedicated-secret",
			}
			for key, want := range checks {
				if got := e[key]; got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestManifestClaimsCrossModuleVariablesUsedAtRuntime(t *testing.T) {
	manifest, err := os.ReadFile("../module.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"ANAS_TLS_CERTS_DIR", "ANAS_TLS_INTERNAL_CA_NAME", "ANAS_TLS_TRUST_BUNDLE_NAME",
		"SAMBA_DC_ADMIN_GROUP_NAME", "SAMBA_DC_BASE_GROUPS_DN", "SAMBA_DC_BASE_GROUPS_ROLE_DN",
		"SAMBA_DC_BASE_USERS_DN", "SAMBA_DC_LDAPS_PORT", "SAMBA_DC_LDAPS_SERVER_URL",
		"SAMBA_DC_PASSWORD_BIND_DN", "SAMBA_DC_PASSWORD_BIND_PASSWORD", "SAMBA_DC_USER_CLASS_FILTER",
		"SAMBA_DC_USER_COMPLEX_PASS", "SAMBA_DC_USER_EMAIL", "SAMBA_DC_USER_ENABLED_FILTER",
		"SAMBA_DC_USER_MIN_PASS_LENGTH", "SAMBA_DC_USER_NAME", "SAMBA_DC_USER_PASSWORD_HISTORY",
		"TRAEFIK_DOMAIN_FULL", "TRAEFIK_HOSTNAME",
	} {
		if !strings.Contains(string(manifest), "- "+key) {
			t.Errorf("module manifest does not consume %s", key)
		}
	}
}

func TestPasswordGuidanceFollowsSambaDomainPolicy(t *testing.T) {
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`passwordPolicyActivation 1`,
		`portalDisplayPasswordPolicy 1`,
		`passwordPolicyMinSize "$SAMBA_DC_USER_MIN_PASS_LENGTH"`,
	} {
		if !strings.Contains(string(script), want) {
			t.Fatalf("LLNG password policy setup missing %q", want)
		}
	}

	guidance, err := os.ReadFile("../llng/configure-password-guidance.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"SAMBA_DC_USER_COMPLEX_PASS", "SAMBA_DC_USER_MIN_PASS_LENGTH",
		"SAMBA_DC_USER_PASSWORD_HISTORY", ".PE25", ".PE28", ".PE29", ".PE31",
		".passwordPolicy", ".passwordPolicySamePwd",
	} {
		if !strings.Contains(string(guidance), want) {
			t.Fatalf("localized password guidance missing %q", want)
		}
	}
}

func TestDisabledTestSiteDoesNotDeleteNestedLocationRulesThroughCLI(t *testing.T) {
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), "'locationRules' $LLNG_TEST_DOMAIN") {
		t.Fatal("delKey rejects locationRules because it contains nested hashes; the rebuilt config already omits the disabled test domain")
	}
}

func TestDocumentationMenuIsRestrictedToSambaAdministrators(t *testing.T) {
	template, err := os.ReadFile("../llng/root/root/lmConf.json")
	if err != nil {
		t.Fatal(err)
	}
	adminRule := `"display": "inGroup(\"{{SAMBA_DC_ADMIN_GROUP_NAME}}\")"`
	if got := strings.Count(string(template), adminRule); got != 2 {
		t.Fatalf("initial LLNG documentation entries using the administrator display rule = %d, want 2", got)
	}

	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`applicationList/99doc/localdoc/options display "$documentation_rule"`,
		`applicationList/99doc/officialwebsite/options display "$documentation_rule"`,
	} {
		if !strings.Contains(string(script), want) {
			t.Fatalf("persisted LLNG configuration does not enforce %q", want)
		}
	}
}

func TestOIDCClientsBypassConsent(t *testing.T) {
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "oidcRPMetaDataOptions/$app oidcRPMetaDataOptionsBypassConsent 1") {
		t.Fatal("generated OIDC relying parties must bypass the scope-sharing consent screen")
	}
	if !strings.Contains(string(script), "oidcRPMetaDataOptions/$app oidcRPMetaDataOptionsIDTokenSignAlg RS256") {
		t.Fatal("generated OIDC relying parties must declare an ID token signing algorithm")
	}
	if !strings.Contains(string(script), "oidcRPMetaDataOptions/$app oidcRPMetaDataOptionsIDTokenForceClaims 1") {
		t.Fatal("generated OIDC relying parties must include declared claims in the ID token")
	}
	if !strings.Contains(string(script), "oidcRPMetaDataOptions/$app oidcRPMetaDataOptionsLogoutBypassConfirm 1") {
		t.Fatal("generated OIDC relying parties must complete RP-initiated logout without leaving the SSO session active")
	}
}

func TestImageEnablesSimplifiedChineseWithTraditionalFallback(t *testing.T) {
	script, err := os.ReadFile("../llng/enable-chinese-language.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"zh_TW.json", "zh.json", "languages"} {
		if !strings.Contains(string(script), want) {
			t.Fatalf("Chinese language setup missing %q", want)
		}
	}
	dockerfile, err := os.ReadFile("../llng/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfile), "anas-llng-enable-chinese-language") {
		t.Fatal("LLNG image does not run the Chinese language setup")
	}
	if strings.Index(string(dockerfile), "RUN /usr/local/bin/anas-llng-enable-chinese-language") > strings.Index(string(dockerfile), "cp -a /etc/lemonldap-ng/.") {
		t.Fatal("Chinese language setup must run before the runtime seed is captured")
	}
}

func TestClientClaimsAreLoadedFromLDAPBeforeTheyAreExported(t *testing.T) {
	template, err := os.ReadFile("../llng/root/root/lmConf.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(template), `"anasIdentityAnchor": "anasIdentityAnchor"`) {
		t.Fatal("the printable identity anchor must be loaded into the LLNG session")
	}

	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), `addkey ldapExportedVars "$attr" "$attr"`) {
		t.Fatal("application claim sources must be added to ldapExportedVars")
	}
	if !strings.Contains(string(script), `if [ "$attr" != "groups" ]`) {
		t.Fatal("the synthetic groups session variable must not be requested as an LDAP attribute")
	}
	if !strings.Contains(string(script), `oidc_attr="$attr;string;always"`) {
		t.Fatal("OIDC groups claims must always be emitted as JSON arrays")
	}
}

func TestIssuerActivationHappensAfterSigningKeysAreInstalled(t *testing.T) {
	template, err := os.ReadFile("../llng/root/root/lmConf.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(template), `"issuerDBSAMLActivation": 0`) {
		t.Fatal("initial config must not activate SAML before its signing keys exist")
	}
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "issuerDBSAMLActivation 1") ||
		!strings.Contains(string(script), "issuerDBOpenIDConnectActivation 1") {
		t.Fatal("client configuration must activate both issuers after installing signing keys")
	}
}

func TestPublishIAMEndpointsRepeatsTheSingletonForEveryConsumer(t *testing.T) {
	e := map[string]string{
		"LLNG_DOMAIN_FULL":                         "https://auth.nas.test:9000",
		"LLNG_SAML_SERVICE_PUBLIC_KEY":             `"cert"`,
		"ANAS_IDENTITY_OIDC_CLIENTS":               "meshcentral",
		"ANAS_IDENTITY_SAML_CLIENTS":               "nextcloud",
		"ANAS_IAM_BINDING__MESHCENTRAL__INTERFACE": "oidc",
		"ANAS_IAM_BINDING__NEXTCLOUD__INTERFACE":   "saml",
	}
	if err := publishIAMEndpoints(e); err != nil {
		t.Fatal(err)
	}
	if got := e["ANAS_IAM_BINDING__MESHCENTRAL__OIDC_DISCOVERY_URL"]; got != "https://auth.nas.test:9000/.well-known/openid-configuration" {
		t.Fatalf("meshcentral discovery = %q", got)
	}
	if got := e["ANAS_IAM_BINDING__MESHCENTRAL__OIDC_END_SESSION_URL"]; got != "https://auth.nas.test:9000/oauth2/logout" {
		t.Fatalf("meshcentral end session = %q", got)
	}
	if got := e["ANAS_IAM_BINDING__MESHCENTRAL__OIDC_ISSUER_URL"]; got != "https://auth.nas.test:9000/" {
		t.Fatalf("meshcentral issuer = %q", got)
	}
	if got := e["ANAS_IAM_BINDING__NEXTCLOUD__SAML_SSO_URL"]; got != "https://auth.nas.test:9000/saml/singleSignOn" {
		t.Fatalf("nextcloud sso = %q", got)
	}
	// Only the certificate crosses to consumers, never the key.
	if e["ANAS_IAM_BINDING__NEXTCLOUD__SAML_SIGNING_CERT"] == "" {
		t.Fatal("SAML consumers need the IdP certificate")
	}
}

func TestApplyClientRegistrationsTranslatesToPrivateNames(t *testing.T) {
	e := map[string]string{
		"ANAS_IDENTITY_OIDC_CLIENTS":                                 "meshcentral",
		"ANAS_IDENTITY_SAML_CLIENTS":                                 "nextcloud",
		"ANAS_IAM_CLIENT__MESHCENTRAL__CLIENT_ID":                    "meshcentral",
		"ANAS_IAM_CLIENT__MESHCENTRAL__CLIENT_SECRET":                "s3cret",
		"ANAS_IAM_CLIENT__MESHCENTRAL__REDIRECT_URIS":                "https://n.example/auth",
		"ANAS_IAM_CLIENT__MESHCENTRAL__OIDC_LOGOUT_URI":              "https://n.example/backchannel-logout",
		"ANAS_IAM_CLIENT__MESHCENTRAL__OIDC_LOGOUT_METHODS":          "backchannel",
		"ANAS_IAM_CLIENT__MESHCENTRAL__OIDC_LOGOUT_SESSION_REQUIRED": "true",
		"ANAS_IAM_CLIENT__MESHCENTRAL__ATTRIBUTES":                   "cn:cn:1,email:email:1",
		"ANAS_IAM_CLIENT__NEXTCLOUD__SP_METADATA_URL":                "https://nc.example/metadata",
		"ANAS_IAM_CLIENT__NEXTCLOUD__NAME_ID_FORMAT":                 "windows",
		"ANAS_IAM_CLIENT__NEXTCLOUD__ATTRIBUTES":                     "cn:cn:1",
	}
	if err := applyClientRegistrations(e); err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		"OIDC_RP_APPS":                                  "meshcentral",
		"OIDC_RP__MESHCENTRAL__CLIENT_ID":               "meshcentral",
		"OIDC_RP__MESHCENTRAL__CLIENT_SECRET":           "s3cret",
		"OIDC_RP__MESHCENTRAL__LOGOUT_URI":              "https://n.example/backchannel-logout",
		"OIDC_RP__MESHCENTRAL__LOGOUT_TYPE":             "back",
		"OIDC_RP__MESHCENTRAL__LOGOUT_SESSION_REQUIRED": "1",
		"OIDC_RP__MESHCENTRAL__ATTR01":                  "cn,cn,1",
		"OIDC_RP__MESHCENTRAL__ATTR02":                  "email,mail,1",
		"SAML_SP_APPS":                                  "nextcloud",
		"SAML_SP__NEXTCLOUD__METADATA_URL":              "https://nc.example/metadata",
		"SAML_SP__NEXTCLOUD__NAMEID_FORMAT":             "windows",
	}
	for key, want := range checks {
		if e[key] != want {
			t.Errorf("%s = %q, want %q", key, e[key], want)
		}
	}
}

func TestClientEmailUsesADMailWithoutChangingOtherSources(t *testing.T) {
	e := map[string]string{"client_ATTRIBUTES": "email:email:1,alternate:mail:0,groups:groups:1,uid:sAMAccountName:1"}
	applyClientAttributes(e, "client_", "rp_")
	for i, want := range []string{"email,mail,1", "alternate,mail,0", "groups,groups,1", "uid,sAMAccountName,1"} {
		key := fmt.Sprintf("rp_ATTR%02d", i+1)
		if e[key] != want {
			t.Errorf("%s = %q, want %q", key, e[key], want)
		}
	}
	if e["client_ATTRIBUTES"] != "email:email:1,alternate:mail:0,groups:groups:1,uid:sAMAccountName:1" {
		t.Fatal("provider translation changed the consumer's generic request")
	}
}

func TestOIDCBackChannelLogoutIsRendered(t *testing.T) {
	script, err := os.ReadFile("../llng/root/root/llng-config.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"oidcRPMetaDataOptionsLogoutUrl",
		"oidcRPMetaDataOptionsLogoutType",
		"oidcRPMetaDataOptionsLogoutSessionRequired",
	} {
		if !strings.Contains(string(script), want) {
			t.Fatalf("LLNG config script does not set %s", want)
		}
	}
	for _, want := range []string{".oidcRPMetaDataOptions", ".oidcRPMetaDataExportedVars", ".samlSPMetaDataOptions"} {
		if !strings.Contains(string(script), "del(.locationRules, "+want) && !strings.Contains(string(script), ", "+want) {
			t.Fatalf("LLNG config script does not clear stale registry %s before rebuilding", want)
		}
	}
}

func TestPolicyLogoutRegistration(t *testing.T) {
	const p = "ANAS_IAM_CLIENT__IMMICH__"
	base := map[string]string{
		"ANAS_IDENTITY_OIDC_CLIENTS": "immich", "LLNG_DOMAIN_FULL": "https://auth.test",
		"ANAS_IAM_BINDING__IMMICH__INTERFACE": "oidc",
		p + "CLIENT_ID":                       "immich", p + "CLIENT_SECRET": "synthetic-secret",
		p + "OIDC_LOGOUT_URI":     "https://photos.test/api/oauth/backchannel-logout",
		p + "OIDC_LOGOUT_METHODS": "backchannel", p + "OIDC_CAEP_EVENTS": "session-revoked",
		p + "OIDC_LOGOUT_SESSION_REQUIRED": "false", p + "ATTRIBUTES": "sub:anasIdentityAnchor:1,email:mail:1",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
	}
	if err := publishIAMEndpoints(base); err != nil || base["ANAS_IAM_BINDING__IMMICH__OIDC_CAEP_EVENTS"] != "session-revoked" {
		t.Fatalf("policy capability not published: %v", err)
	}
	for _, change := range []map[string]string{nil, {p + "OIDC_CAEP_EVENTS": "unknown"}, {p + "OIDC_LOGOUT_METHODS": "frontchannel"}, {p + "OIDC_LOGOUT_URI": ""}, {p + "OIDC_LOGOUT_SESSION_REQUIRED": "true"},
		{p + "OIDC_LOGOUT_SESSION_REQUIRED": ""}, {p + "ATTRIBUTES": "email:mail:1"}, {p + "ATTRIBUTES": "sub:anasIdentityAnchor:0"},
		{p + "ATTRIBUTES": "sub:anasIdentityAnchor:1,sub:mail:1"}, {p + "ATTRIBUTES": "sub:mail:1"},
		{"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "objectGUID", p + "ATTRIBUTES": "sub:objectGUID:1"}} {
		e := cloneMap(base)
		for k, v := range change {
			e[k] = v
		}
		err := applyClientRegistrations(e)
		if change == nil {
			if err != nil || e["LLNG_POLICY_CLIENT_IDS"] != "immich" || e["OIDC_RP__IMMICH__LOGOUT_SESSION_REQUIRED"] != "1" {
				t.Fatalf("valid policy registration rejected: %v", err)
			}
			e["ANAS_IDENTITY_OIDC_CLIENTS"] = ""
			if err := applyClientRegistrations(e); err != nil || e["LLNG_POLICY_CLIENT_IDS"] != "" {
				t.Fatalf("removed policy client did not converge: %v", err)
			}
		} else if err == nil {
			t.Fatalf("invalid policy registration accepted: %v", change)
		}
	}
}

func TestApplyClientRegistrationsRequiresMandatoryFields(t *testing.T) {
	if err := applyClientRegistrations(map[string]string{"ANAS_IDENTITY_OIDC_CLIENTS": "meshcentral"}); err == nil {
		t.Fatal("expected a missing CLIENT_ID to be rejected")
	}
	if err := applyClientRegistrations(map[string]string{"ANAS_IDENTITY_SAML_CLIENTS": "nextcloud"}); err == nil {
		t.Fatal("expected a missing SP_METADATA_URL to be rejected")
	}
}

func TestNetbirdRejectedBeforePublishingOrRegisteringUntilRevocationExists(t *testing.T) {
	for _, operation := range []func(map[string]string) error{publishIAMEndpoints, applyClientRegistrations} {
		e := map[string]string{"ANAS_IDENTITY_OIDC_CLIENTS": "NeTbIrD"}
		err := operation(e)
		if err == nil || !strings.Contains(err.Error(), "LLNG-READY-R-003") {
			t.Fatalf("netbird without a revocation boundary was not rejected: %v", err)
		}
		if e["OIDC_RP_APPS"] != "" || e["ANAS_IAM_PORTAL_URL"] != "" {
			t.Fatal("unsafe registration must fail before publishing endpoints or clients")
		}
	}
}

func TestMailSessionBoundLogoutRegistration(t *testing.T) {
	const p = "ANAS_IAM_CLIENT__MAIL__"
	e := map[string]string{
		"ANAS_IDENTITY_OIDC_CLIENTS": "mail",
		p + "CLIENT_ID":              "anas-mail", p + "PUBLIC_CLIENT": "true",
		p + "REDIRECT_URIS":       "https://mail.example.test/oidc/callback",
		p + "OIDC_LOGOUT_URI":     "https://mail.example.test/oidc/backchannel-logout",
		p + "OIDC_LOGOUT_METHODS": "backchannel", p + "OIDC_LOGOUT_SESSION_REQUIRED": "true",
	}
	if err := applyClientRegistrations(e); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"OIDC_RP__MAIL__PUBLIC_CLIENT": "1", "OIDC_RP__MAIL__LOGOUT_TYPE": "back",
		"OIDC_RP__MAIL__LOGOUT_SESSION_REQUIRED": "1",
		"OIDC_RP__MAIL__LOGOUT_URI":              "https://mail.example.test/oidc/backchannel-logout",
	} {
		if e[key] != want {
			t.Fatalf("%s = %q, want %q", key, e[key], want)
		}
	}
	if e["LLNG_POLICY_CLIENT_IDS"] != "" || e[p+"OIDC_CAEP_EVENTS"] != "" {
		t.Fatal("ordinary session logout became a subject-wide policy subscription")
	}
}

// Ordinary logout carries sid for every back-channel receiver, including one
// that accepts subject-only notifications without negotiating CAEP.
func TestOrdinaryLogoutAlwaysCarriesSID(t *testing.T) {
	const p = "ANAS_IAM_CLIENT__BOOKKEEPING__"
	e := map[string]string{
		"ANAS_IDENTITY_OIDC_CLIENTS": "bookkeeping",
		p + "CLIENT_ID":              "anas-bookkeeping", p + "PUBLIC_CLIENT": "true",
		p + "ATTRIBUTES":          "sub:anasIdentityAnchor:1",
		p + "OIDC_LOGOUT_URI":     "https://books.example.test/oidc/backchannel-logout",
		p + "OIDC_LOGOUT_METHODS": "backchannel", p + "OIDC_LOGOUT_SESSION_REQUIRED": "false",
	}
	if err := applyClientRegistrations(e); err != nil {
		t.Fatal(err)
	}
	if e["OIDC_RP__BOOKKEEPING__LOGOUT_SESSION_REQUIRED"] != "1" || e["LLNG_POLICY_CLIENT_IDS"] != "" {
		t.Fatalf("ordinary logout lost sid or became a policy subscription: %q %q",
			e["OIDC_RP__BOOKKEEPING__LOGOUT_SESSION_REQUIRED"], e["LLNG_POLICY_CLIENT_IDS"])
	}
	e[p+"ATTRIBUTES"] = "sub:sAMAccountName:1"
	if err := applyClientRegistrations(e); err == nil {
		t.Fatal("sub mapped to a non-anchor attribute was accepted")
	}
}

// AUTHUX-R-002: the bare LLNG entry ends on the portal home taken from the portal's registered callback.
func TestPortalHomeFromUserPortalRegistration(t *testing.T) {
	p := "ANAS_IAM_CLIENT__USER_PORTAL__"
	e := map[string]string{
		"ANAS_IDENTITY_OIDC_CLIENTS": "user_portal", p + "CLIENT_ID": "user-portal", p + "PUBLIC_CLIENT": "true",
		p + "REDIRECT_URIS": "https://portal.example.test:18443/oidc/callback", p + "DOMAIN": "portal.example.test",
	}
	if err := applyClientRegistrations(e); err != nil || e["LLNG_PORTAL_HOME_URL"] != "https://portal.example.test:18443/" {
		t.Fatalf("portal home = %q, %v", e["LLNG_PORTAL_HOME_URL"], err)
	}
	e["ANAS_IDENTITY_OIDC_CLIENTS"] = ""
	if err := applyClientRegistrations(e); err != nil || e["LLNG_PORTAL_HOME_URL"] != "" {
		t.Fatalf("removed portal kept its home: %q, %v", e["LLNG_PORTAL_HOME_URL"], err)
	}
}
