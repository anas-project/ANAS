// TEST_CASES: MAILACCESS-T-009
package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func fixture() request {
	return request{ABI: "anas.module-hook/v1", Module: "bookkeeping", Phase: "calculate", Env: map[string]string{
		"BOOKKEEPING_DB_TYPE": "postgres", "BOOKKEEPING_IAM_PROTOCOL": "oidc", "BOOKKEEPING_MAIL_INTERFACE": "webhook",
		"BOOKKEEPING_DOMAIN_PREFIX": "bookkeeping", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443", "DEFAULT_LANGUAGE": "ja-JP",
		"BOOKKEEPING_MAX_ORIGINAL_BYTES": "20971520", "SAMBA_DC_APP_FILTER": "true", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
		"ANAS_IAM_BINDING__BOOKKEEPING__INTERFACE": "oidc", "ANAS_IAM_BINDING__BOOKKEEPING__OIDC_ISSUER_URL": "https://iam.example.test",
		"BOOKKEEPING_DB_HOST": "postgres", "BOOKKEEPING_DB_PORT": "5432", "BOOKKEEPING_DB_NAME": "bookkeeping",
		"BOOKKEEPING_DB_USERNAME": "bookkeeping", "BOOKKEEPING_DB_PASSWORD": "synthetic:@/?#%&secret",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__INTERFACE": "webhook", "ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__BASE_URL": "https://mail.example.test/api/mail/v1",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__IDENTITY_DOMAIN":    "ldap-dn:dc=example,dc=test",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__APPLICATION_ID":     "11111111-1111-4111-8111-111111111111",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__APPLICATION_SECRET": "mwa_" + strings.Repeat("a", 64),
		"ANAS_TLS_CERTS_DIR": "/srv/anas/certs", "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.crt",
	}}
}

func TestRuntimeConfigurationPrivateStableAndEscaped(t *testing.T) {
	r := fixture()
	r.Env["BOOKKEEPING_RUNTIME_UID"] = strconv.Itoa(os.Geteuid() + 1)
	r.Env["BOOKKEEPING_RUNTIME_GID"] = strconv.Itoa(os.Getegid() + 1)
	calculated, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(calculated.RuntimeFiles) != 0 {
		t.Fatal("calculate wrote private runtime files")
	}
	if calculated.Env["BOOKKEEPING_RUNTIME_UID"] != strconv.Itoa(os.Geteuid()) || calculated.Env["BOOKKEEPING_RUNTIME_GID"] != strconv.Itoa(os.Getegid()) {
		t.Fatal("container identity must match the runtime file owner")
	}
	r.Phase = "render_env"
	out, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		URL         string `json:"url"`
		DatabaseURL string `json:"database_url"`
		ANAS        bool   `json:"anas"`
		Auth        string `json:"token_auth_method"`
		Language    string `json:"default_language"`
		Mail        struct {
			Secret string `json:"application_secret"`
		} `json:"mail_access"`
	}
	if json.Unmarshal([]byte(out.RuntimeFiles["config/config.json"]), &config) != nil {
		t.Fatal("invalid runtime JSON")
	}
	u, err := url.Parse(config.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	if password != r.Env["BOOKKEEPING_DB_PASSWORD"] || u.Path != "/bookkeeping" || u.Host != "postgres:5432" || u.Query().Get("sslmode") != "disable" || len(u.Query()) != 1 {
		t.Fatal("database credential changed DSN structure")
	}
	if !config.ANAS || config.Auth != "none" || config.Language != "ja-JP" || config.URL != "https://bookkeeping.example.test" || config.Mail.Secret != r.Env["ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__APPLICATION_SECRET"] {
		t.Fatal("private runtime binding lost")
	}
	for _, value := range out.Env {
		if strings.Contains(value, password) || strings.Contains(value, config.Mail.Secret) {
			t.Fatal("private credential leaked to exported environment")
		}
	}
	const p = "ANAS_IAM_CLIENT__BOOKKEEPING__"
	if out.Env[p+"ATTRIBUTES"] != "sub:anasIdentityAnchor:1" || out.Env[p+"PUBLIC_CLIENT"] != "true" || out.Env[p+"REDIRECT_URIS"] != config.URL+"/oidc/callback" || out.Env[p+"OIDC_LOGOUT_URI"] != config.URL+"/oidc/backchannel-logout" {
		t.Fatal("OIDC identity or callback changed")
	}
	r.Phase = "runtime_restore"
	restored, err := handle(r)
	if err != nil || !reflect.DeepEqual(out, restored) {
		t.Fatal("restore changed application identity", err)
	}
	r.Env["TRAEFIK_BASE_PORT"] = "10443"
	out, err = handle(r)
	if err != nil || out.Env["BOOKKEEPING_URL"] != "https://bookkeeping.example.test:10443" {
		t.Fatal("custom HTTPS port", err)
	}
}

func TestRuntimeRejectsMissingOrUnsafeBindings(t *testing.T) {
	for key, value := range map[string]string{
		"BOOKKEEPING_DB_PASSWORD": "", "BOOKKEEPING_DB_PORT": "5432?sslmode=disable", "BOOKKEEPING_DB_HOST": "db/other",
		"ANAS_IAM_BINDING__BOOKKEEPING__INTERFACE": "saml", "ANAS_IAM_BINDING__BOOKKEEPING__OIDC_ISSUER_URL": "http://iam.example.test",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__APPLICATION_ID": "someone-else", "ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__APPLICATION_SECRET": "",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__IDENTITY_DOMAIN": "email:someone@example.test",
		"ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__BASE_URL":        "https://mail.example.test/api/mail/v1?token=secret",
		"ANAS_TLS_TRUST_BUNDLE_NAME":                                    "../private.key", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins,Everyone", "BOOKKEEPING_MAX_ORIGINAL_BYTES": "0",
		"BOOKKEEPING_DOMAIN_PREFIX": "other/path", "BASE_DOMAIN": "bad/path", "TRAEFIK_BASE_PORT": "0",
	} {
		t.Run(key, func(t *testing.T) {
			r := fixture()
			r.Phase = "render_env"
			r.Env[key] = value
			out, err := handle(r)
			if err == nil || len(out.RuntimeFiles) != 0 || len(out.Env) != 0 {
				t.Fatal("unsafe binding accepted")
			}
			if password := r.Env["BOOKKEEPING_DB_PASSWORD"]; password != "" && strings.Contains(err.Error(), password) {
				t.Fatal("credential leaked in failure")
			}
		})
	}
	r := fixture()
	r.Phase = "validate"
	delete(r.Env, "SAMBA_DC_ADMIN_GROUP_NAME") // Upstream calculate has not run.
	for key := range r.Env {
		if strings.HasPrefix(key, "ANAS_MAIL_ACCESS_RESOURCE__") || strings.HasPrefix(key, "BOOKKEEPING_DB_") && key != "BOOKKEEPING_DB_TYPE" {
			delete(r.Env, key)
		}
	}
	if out, err := handle(r); err != nil || out.Env != nil || out.RuntimeFiles != nil {
		t.Fatal("validate must be side effect free before resources exist", err)
	}
	r.Phase = "calculate"
	if _, err := handle(r); err == nil {
		t.Fatal("calculate must still require the actual directory role binding")
	}
}

func TestHookRejectsWrongInstanceAndTrailingInput(t *testing.T) {
	r := fixture()
	r.Module = "mail"
	if _, err := handle(r); err == nil {
		t.Fatal("wrong module accepted")
	}
	r = fixture()
	raw, _ := json.Marshal(r)
	var out bytes.Buffer
	if err := run(strings.NewReader(string(raw)+"{}"), &out); err == nil || out.Len() != 0 {
		t.Fatal("trailing request accepted")
	}
}
