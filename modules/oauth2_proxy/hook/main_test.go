// TEST_CASES: LLNG-READY-T-011
package main

import (
	"os"
	"strings"
	"testing"
)

func TestOAuth2ProxyPublishesLocalFirstLogoutContract(t *testing.T) {
	env := map[string]string{
		"OAUTH2_PROXY_REDIRECT_URL": "https://gate.example/oauth2/callback",
		"OAUTH2_PROXY_DOMAIN_FULL":  "https://gate.example",
		"OAUTH2_PROXY_DOMAIN":       "gate.example",
		"SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
	}
	if err := registerIAMClient(env, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"]; got != "https://gate.example/oauth2/logout-callback" {
		t.Fatalf("post-logout redirect = %q", got)
	}
	for suffix, want := range map[string]string{"OIDC_LOGOUT_URI": "https://gate.example/oauth2/backchannel-logout", "OIDC_LOGOUT_METHODS": "backchannel", "OIDC_LOGOUT_SESSION_REQUIRED": "true"} {
		if got := env[iamClientPrefix+suffix]; got != want {
			t.Fatalf("logout registration %s=%q, want %q", suffix, got, want)
		}
	}
	compose, err := os.ReadFile("../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(compose), "backend-logout-url") {
		t.Fatal("backend-logout-url runs before cookie clearing and must remain disabled")
	}
}

func TestOAuth2ProxyNegotiatesPolicyLogoutOnlyWithProvider(t *testing.T) {
	for _, supported := range []bool{false, true} {
		env := map[string]string{"OAUTH2_PROXY_DOMAIN_FULL": "https://gate.example", iamBindingPrefix + "OIDC_CAEP_EVENTS": "", iamClientPrefix + "OIDC_CAEP_EVENTS": "stale"}
		if supported {
			env[iamBindingPrefix+"OIDC_CAEP_EVENTS"] = "session-revoked"
		}
		if err := registerIAMClient(env, &secretStore{values: map[string]string{}}); err != nil {
			t.Fatal(err)
		}
		if supported {
			if env[iamClientPrefix+"OIDC_CAEP_EVENTS"] != "session-revoked" || env[iamClientPrefix+"OIDC_LOGOUT_SESSION_REQUIRED"] != "false" {
				t.Fatal("policy receiver not negotiated")
			}
		} else if env[iamClientPrefix+"OIDC_CAEP_EVENTS"] != "" || env[iamClientPrefix+"OIDC_LOGOUT_SESSION_REQUIRED"] != "true" {
			t.Fatal("stale policy registration retained")
		}
	}
}

// The gate's admission policy is derived, not configured. These pin the two
// halves of that: it follows the directory's real group name, and it can never
// resolve to an empty allow list, which would be an open gate rather than a
// permissive one.
func TestGateFollowsTheDirectoryAdministratorGroup(t *testing.T) {
	env := map[string]string{
		"OAUTH2_PROXY_REDIRECT_URL":          "https://gate.example/oauth2/callback",
		"OAUTH2_PROXY_DOMAIN_FULL":           "https://gate.example",
		"OAUTH2_PROXY_DOMAIN":                "gate.example",
		"SAMBA_DC_ADMIN_GROUP_NAME":          "NAS Admins",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE": "anasIdentityAnchor",
	}
	if err := registerIAMClient(env, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env[iamClientPrefix+"ALLOW_GROUPS"]; got != "NAS Admins" {
		t.Fatalf("allow groups = %q, want the directory's administrator group", got)
	}
	if got := env["ANAS_PROXY_PLATFORM_ADMIN_GROUP"]; got != "NAS Admins" {
		t.Fatalf("proxy assertion group = %q, want the resolved administrator group", got)
	}
	for _, claim := range []string{"sub:anasIdentityAnchor:1", "groups:groups:1", "email:email:1", "preferred_username:sAMAccountName:1"} {
		if !strings.Contains(","+env[iamClientPrefix+"ATTRIBUTES"]+",", ","+claim+",") {
			t.Fatalf("the gate must request the claim consumed by its upstream or identity bridge: %s", claim)
		}
	}
}

func TestGateFallsBackToTheRoleGroupNameWithoutADirectory(t *testing.T) {
	env := map[string]string{
		"OAUTH2_PROXY_REDIRECT_URL": "https://gate.example/oauth2/callback",
		"OAUTH2_PROXY_DOMAIN_FULL":  "https://gate.example",
		"OAUTH2_PROXY_DOMAIN":       "gate.example",
	}
	if err := registerIAMClient(env, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env[iamClientPrefix+"ALLOW_GROUPS"]; got != "Admins" {
		t.Fatalf("allow groups = %q, want the role's contract group name", got)
	}
}

// Whitespace must not read as "a group named nothing". An empty allow list is
// not a wide gate, it is no gate, in front of administrative interfaces.
func TestGateNeverResolvesToAnEmptyAllowList(t *testing.T) {
	for _, value := range []string{"", "   ", "\t"} {
		group, err := platformAdminGroup(map[string]string{"SAMBA_DC_ADMIN_GROUP_NAME": value})
		if err != nil {
			t.Fatalf("SAMBA_DC_ADMIN_GROUP_NAME=%q: %v", value, err)
		}
		if strings.TrimSpace(group) == "" {
			t.Fatalf("SAMBA_DC_ADMIN_GROUP_NAME=%q resolved to an empty allow list", value)
		}
	}
}

// A user-set value must have no effect: the parameter is gone, and a leftover
// environment entry from an older deployment must not resurrect it.
func TestGateIgnoresAnyLeftoverAllowGroupsValue(t *testing.T) {
	env := map[string]string{
		"OAUTH2_PROXY_REDIRECT_URL": "https://gate.example/oauth2/callback",
		"OAUTH2_PROXY_DOMAIN_FULL":  "https://gate.example",
		"OAUTH2_PROXY_DOMAIN":       "gate.example",
		"OAUTH2_PROXY_ALLOW_GROUPS": "Domain Users",
		"SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
	}
	if err := registerIAMClient(env, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got := env[iamClientPrefix+"ALLOW_GROUPS"]; got != "Admins" {
		t.Fatalf("allow groups = %q, want the derived administrator group", got)
	}
}

func TestEnabledConsoleProxyPublishesForwardAuthAndMutualTLSTraefikRoute(t *testing.T) {
	env := map[string]string{
		"OAUTH2_PROXY_CONSOLE_PROXY_ENABLED": "true", "OAUTH2_PROXY_CONSOLE_PROXY_PORT": "8443",
		"BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "9000",
		"ANAS_TLS_TRUST_BUNDLE_NAME":   "anas-trust-bundle.crt",
		"ANAS_FORWARD_AUTH_MIDDLEWARE": "anas-forward-auth@docker",
	}
	if err := publishConsoleRoute(env); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__RULE":                         "Host(`anas.example.test`)",
		"ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__URL":                          "https://host.docker.internal:8443",
		"ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__MIDDLEWARES":                  "anas-forward-auth@docker",
		"ANAS_TRAEFIK_ROUTE__ANAS_CONSOLE__SERVERS_TRANSPORT":            "ANAS_CONSOLE_MTLS",
		"ANAS_TRAEFIK_SERVERS_TRANSPORT__ANAS_CONSOLE_MTLS__SERVER_NAME": "anas.example.test",
		"ANAS_TRAEFIK_SERVERS_TRANSPORT__ANAS_CONSOLE_MTLS__ROOT_CAS":    "/certs/anas-trust-bundle.crt",
		"ANAS_CONSOLE_PROXY_PUBLIC_URL":                                  "https://anas.example.test:9000",
	}
	for name, value := range want {
		if got := env[name]; got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	compose, err := os.ReadFile("../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"--http-address=127.0.0.1:4181", "--set-authorization-header=true", ":4182/", "X-Anas-Identity-Issuer", "X-Anas-Identity-Assertion"} {
		if !strings.Contains(string(compose), value) {
			t.Errorf("oauth2_proxy compose is missing %q", value)
		}
	}
}
