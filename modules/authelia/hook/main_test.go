package main

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func renderRequest() request {
	env := map[string]string{
		"AUTHELIA_DOMAIN":                "auth.example.test",
		"AUTHELIA_DOMAIN_FULL":           "https://auth.example.test",
		"SAMBA_DC_LDAPS_SERVER_URL_PORT": "ldaps://dc.example.test:636",
		"SAMBA_DC_BASE_DN":               "DC=example,DC=test",
		"SAMBA_DC_LDAP_BIND_DN":          "CN=reader,DC=example,DC=test",
		"SAMBA_DC_LDAP_BIND_PASSWORD":    "synthetic-ldap",
		"SAMBA_DC_USER_CLASS_FILTER":     "(objectClass=user)",
		"SAMBA_DC_USER_ENABLED_FILTER":   "(!(disabled=TRUE))",
	}
	return request{ABI: "anas.module-hook/v1", Module: "authelia", Phase: "render_env", Env: env,
		Secrets: map[string]string{"AUTHELIA_SESSION_KEY": "test-session", "AUTHELIA_OIDC_HMAC": "test-hmac",
			"AUTHELIA_STORAGE_KEY": "test-storage", "AUTHELIA_SIGNING_KEY": "test-signing"}}
}

func publicClient(r *request) {
	r.Env["ANAS_IDENTITY_OIDC_CLIENTS"] = "sample"
	const prefix = "ANAS_IAM_CLIENT__SAMPLE__"
	for key, value := range map[string]string{
		"CLIENT_ID": "sample", "PUBLIC_CLIENT": "true", "INTERFACE": "oidc",
		"REDIRECT_URIS": "https://app.example.test/callback", "SCOPES": "openid,profile,groups",
		"ATTRIBUTES":   "sub:anasIdentityAnchor:1,preferred_username:sAMAccountName:1,groups:groups:0",
		"ALLOW_GROUPS": "APP_sample,APP_all,Site Admins", "CLAIM_GROUPS": `["Site Admins"]`,
	} {
		r.Env[prefix+key] = value
	}
}

func TestRestoreAndAdmission(t *testing.T) {
	r := renderRequest()
	config, err := configuration(r)
	if err != nil || config["identity_providers"] != nil {
		t.Fatal("standalone IAM should produce a configuration without client registrations", err)
	}
	publicClient(&r)
	oidc, definitions, err := registrations(r)
	if err != nil {
		t.Fatal(err)
	}
	client := oidc["clients"].([]object)[0]
	if client["require_pkce"] != true || client["pkce_challenge_method"] != "S256" || client["client_secret"] != nil {
		t.Fatal("public client must require S256 PKCE")
	}
	admission := oidc["authorization_policies"].(object)["sample"].(object)
	subjects := admission["rules"].([]object)[0]["subject"]
	want := [][]string{{"group:APP_sample"}, {"group:APP_all"}, {"group:Site Admins"}}
	if !reflect.DeepEqual(subjects, want) || admission["default_policy"] != "deny" {
		t.Fatal("allow groups must retain any-of semantics")
	}
	claims := oidc["claims_policies"].(object)["sample"].(object)["custom_claims"].(object)
	if claims["sub"] != nil || claims["groups"].(object)["attribute"] != "sample_groups" ||
		definitions["sample_groups"].(object)["expression"] != `groups.filter(g, g in ["Site Admins"])` {
		t.Fatal("subject and per-client group projections are incorrect")
	}
	rendered, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Phase = "runtime_restore"
	restored, err := handle(r)
	if err != nil || !reflect.DeepEqual(rendered, restored) {
		t.Fatal("runtime restore must use the same identities and configuration", err)
	}
	if len(rendered.Env) != 1 || len(rendered.Env["AUTHELIA_CONFIG_DIGEST"]) != 64 || len(rendered.Secrets) != 0 {
		t.Fatal("public hook output must contain only the configuration digest")
	}
	var privateConfig map[string]any
	if err = yaml.Unmarshal([]byte(rendered.RuntimeFiles["config/configuration.yml"]), &privateConfig); err != nil {
		t.Fatal(err)
	}
}

func TestUnsupportedClientCapabilities(t *testing.T) {
	r := renderRequest()
	publicClient(&r)
	for key, value := range map[string]string{"PUBLIC_CLIENT": "maybe", "CLIENT_SECRET": "unexpected", "OIDC_CAEP_EVENTS": "session-revoked",
		"REAUTHENTICATION_CLIENT_ID": "reauth", "ATTRIBUTES": "sub:mail:1"} {
		t.Run(key, func(t *testing.T) {
			input := r
			input.Env = maps.Clone(r.Env)
			input.Env["ANAS_IAM_CLIENT__SAMPLE__"+key] = value
			if _, err := handle(input); err == nil || !strings.Contains(err.Error(), "sample") {
				t.Fatal("expected an actionable client error", err)
			}
		})
	}
}

func TestLogoutAdvertisementKeepsOIDCSignIn(t *testing.T) {
	r := renderRequest()
	publicClient(&r)
	const prefix = "ANAS_IAM_CLIENT__SAMPLE__"
	r.Env[prefix+"ATTRIBUTES"] = "sub:anasIdentityAnchor:1"
	r.Env[prefix+"SCOPES"] = "openid"
	r.Env[prefix+"OIDC_LOGOUT_URI"] = "https://app.example.test/backchannel"
	r.Env[prefix+"OIDC_LOGOUT_METHODS"] = "backchannel"
	out, err := handle(r)
	if err != nil || len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "sample") {
		t.Fatal("OIDC clients advertising logout must receive an explicit capability warning", err)
	}
	data := out.RuntimeFiles["config/configuration.yml"]
	if !strings.Contains(data, "client_id: sample") || strings.Contains(data, "https://app.example.test/backchannel") {
		t.Fatal("expected the OIDC client without an unsupported logout registration")
	}
}
