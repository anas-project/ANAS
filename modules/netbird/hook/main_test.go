package main

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestCalcNetbirdUses32ByteEncryptionKey(t *testing.T) {
	env := map[string]string{
		"NETBIRD_DATASTORE_ENC_KEY": strings.Repeat("x", 48),
	}
	secrets := &secretStore{values: map[string]string{
		"NETBIRD_DATASTORE_ENC_KEY": env["NETBIRD_DATASTORE_ENC_KEY"],
	}}

	if err := calcNetbird(env, "", secrets); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(env["NETBIRD_DATASTORE_ENC_KEY"])
	if err != nil {
		t.Fatalf("decode encryption key: %v", err)
	}
	if got := len(decoded); got != 32 {
		t.Fatalf("decoded encryption key length = %d, want 32", got)
	}
	if got := secrets.values["NETBIRD_DATASTORE_ENC_KEY"]; got != env["NETBIRD_DATASTORE_ENC_KEY"] {
		t.Fatalf("persisted encryption key = %q, want %q", got, env["NETBIRD_DATASTORE_ENC_KEY"])
	}
}

func TestCalcNetbirdPreservesValidEncryptionKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	env := map[string]string{"NETBIRD_DATASTORE_ENC_KEY": key}
	secrets := &secretStore{values: map[string]string{"NETBIRD_DATASTORE_ENC_KEY": key}}

	if err := calcNetbird(env, "", secrets); err != nil {
		t.Fatal(err)
	}
	if got := env["NETBIRD_DATASTORE_ENC_KEY"]; got != key {
		t.Fatalf("encryption key = %q, want existing key", got)
	}
}

func TestModuleNetbirdReadsItsOwnBinding(t *testing.T) {
	env := map[string]string{
		"ANAS_IAM_BINDING__NETBIRD__INTERFACE":          "oidc",
		"ANAS_IAM_BINDING__NETBIRD__OIDC_DISCOVERY_URL": "https://auth.example/.well-known/openid-configuration",
		"ANAS_IAM_BINDING__NEXTCLOUD__OIDC_ISSUER_URL":  "https://auth.example/other",
		"ANAS_IAM_CLIENT__NETBIRD__CLIENT_ID":           "netbird",
		"ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET":       "s3cret",
	}
	if err := moduleNetbird(env, ""); err != nil {
		t.Fatal(err)
	}
	want := env["ANAS_IAM_BINDING__NETBIRD__OIDC_DISCOVERY_URL"]
	if got := env["NETBIRD_AUTH_OIDC_CONFIGURATION_ENDPOINT"]; got != want {
		t.Fatalf("OIDC endpoint = %q, want %q", got, want)
	}
	if got := env["AUTH_CLIENT_SECRET"]; got != "s3cret" {
		t.Fatalf("AUTH_CLIENT_SECRET = %q, want the generic client secret", got)
	}
}

func TestModuleNetbirdRejectsNonOIDCBinding(t *testing.T) {
	env := map[string]string{
		"ANAS_IAM_BINDING__NETBIRD__INTERFACE": "saml",
	}
	if err := moduleNetbird(env, ""); err == nil {
		t.Fatal("expected netbird to reject a saml binding")
	}
}

func TestModuleNetbirdRequiresPublishedEndpoint(t *testing.T) {
	env := map[string]string{
		"ANAS_IAM_BINDING__NETBIRD__INTERFACE": "oidc",
	}
	if err := moduleNetbird(env, ""); err == nil {
		t.Fatal("expected netbird to fail when the provider published no discovery URL")
	}
}

func TestNetbirdPublishesTheCommonApplicationGroupContract(t *testing.T) {
	env := map[string]string{
		"SAMBA_DC_APP_FILTER":       "true",
		"SAMBA_DC_ADMIN_GROUP_NAME": "Directory Admins",
	}
	if err := calcNetbird(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	want := "APP_netbird,APP_all,Directory Admins"
	if got := env["ANAS_IAM_CLIENT__NETBIRD__ALLOW_GROUPS"]; got != want {
		t.Fatalf("allow groups = %q, want %q", got, want)
	}

	if env["ANAS_IAM_CLIENT__NETBIRD__POST_LOGOUT_REDIRECT_URIS"] == "" {
		t.Fatal("NetBird Dashboard must register its fixed-version RP post-logout URI")
	}
	for _, suffix := range []string{"OIDC_LOGOUT_URI", "OIDC_LOGOUT_METHODS"} {
		if got := env["ANAS_IAM_CLIENT__NETBIRD__"+suffix]; got != "" {
			t.Fatalf("NetBird must not invent an IAM-to-Module receiver: %s=%q", suffix, got)
		}
	}
}

func TestNetbirdRequestsTheDirectoryAnchorAsItsUserID(t *testing.T) {
	env := map[string]string{"NETBIRD_DOMAIN_PREFIX": "vpn", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443"}
	if err := calcNetbird(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	attrs := splitCSV(env["ANAS_IAM_CLIENT__NETBIRD__ATTRIBUTES"])
	if len(attrs) == 0 || attrs[0] != "sub:anasIdentityAnchor:1" {
		t.Fatalf("attributes = %v, want a mandatory anchor sub first", attrs)
	}
	for _, attr := range attrs[1:] {
		parts := strings.Split(attr, ":")
		if parts[0] == "sub" || parts[1] == "anasIdentityAnchor" {
			t.Fatalf("anchor must only be the sub, never a display or login claim: %q", attr)
		}
	}
	if !contains(attrs, "name:displayName:1") {
		t.Fatalf("attributes = %v, want the display name from displayName", attrs)
	}
}

func TestNetbirdRegistersTheDashboardAndCLIRedirects(t *testing.T) {
	env := map[string]string{"NETBIRD_DOMAIN_PREFIX": "vpn", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443"}
	if err := calcNetbird(env, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	got := splitCSV(env["ANAS_IAM_CLIENT__NETBIRD__REDIRECT_URIS"])
	want := []string{"https://vpn.example.test:443/auth", "https://vpn.example.test:443/silent-auth", "http://localhost:53000"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("redirect URIs = %v, want %v", got, want)
	}
}

func TestModuleNetbirdPresentsTheIDTokenToManagement(t *testing.T) {
	env := map[string]string{
		"ANAS_IAM_BINDING__NETBIRD__INTERFACE":          "oidc",
		"ANAS_IAM_BINDING__NETBIRD__OIDC_DISCOVERY_URL": "https://auth.example/.well-known/openid-configuration",
	}
	if err := moduleNetbird(env, ""); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"NETBIRD_AUTH_USER_ID_CLAIM":     "sub",
		"NETBIRD_TOKEN_SOURCE":           "idToken",
		"NETBIRD_AUTH_PKCE_USE_ID_TOKEN": "true",
		"NETBIRD_AUTH_PKCE_REDIRECT_URL": cliRedirectURL,
		"AUTH_AUDIENCE":                  "netbird",
	} {
		if got := env[key]; got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}

// The management image renders these values; a template that kept a literal
// would silently drift from the redirect registered with the IAM.
func TestManagementTemplateConsumesTheRenderedPKCEValues(t *testing.T) {
	tmpl, err := os.ReadFile("../management/root/root/management.json.envsubst")
	if err != nil {
		t.Fatal(err)
	}
	start, err := os.ReadFile("../management/root/root/start.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"NETBIRD_AUTH_PKCE_REDIRECT_URL", "NETBIRD_AUTH_PKCE_USE_ID_TOKEN"} {
		if !strings.Contains(string(tmpl), "$"+name) || !strings.Contains(string(start), "$"+name) {
			t.Fatalf("%s must be substituted by start.sh into management.json", name)
		}
	}
	if strings.Contains(string(tmpl), "localhost:53000") || strings.Contains(string(tmpl), `"UseIDToken": false`) {
		t.Fatal("management.json must not hard-code the PKCE redirect or access-token use")
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
