package main

import (
	"encoding/json"
	"github.com/anas-project/ANAS/internal/appcatalog"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceAPIConfigurationIsOptionalAndScoped(t *testing.T) {
	if err := validateServiceAPI(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	valid := map[string]string{"USER_PORTAL_SERVICE_API_URL": "https://anasd.example:8443", "USER_PORTAL_SERVICE_API_WORKSPACE": "main", "USER_PORTAL_SERVICE_API_CREDENTIALS_DIR": "/run/anas/service-clients/portal"}
	if err := validateServiceAPI(valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, value string }{
		{"URL", ""}, {"URL", "http://anasd.example"}, {"URL", "https://anasd.example/api"}, {"URL", "https://user:password@anasd.example"},
		{"WORKSPACE", ""}, {"WORKSPACE", "../main"}, {"CREDENTIALS_DIR", ""}, {"CREDENTIALS_DIR", "/"}, {"CREDENTIALS_DIR", "/run"}, {"CREDENTIALS_DIR", "./tokens"}, {"CREDENTIALS_DIR", "/tokens:/other"},
	} {
		env := map[string]string{}
		for k, v := range valid {
			env[k] = v
		}
		env["USER_PORTAL_SERVICE_API_"+tc.key] = tc.value
		if validateServiceAPI(env) == nil {
			t.Fatalf("unsafe service configuration accepted: %s", tc.key)
		}
	}
}

func TestServiceAPIDeliveryDirectoryMustBeCreatedByAnasd(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{"DATA_PATH": root}
	files := map[string]string{}
	prepareDisabledServiceAPIDirectory(env, files)
	if value, ok := files["disabled-client/disabled"]; !ok || value != "" || len(files) != 1 {
		t.Fatal("expected only a disabled marker")
	}
	if _, err := os.Stat(filepath.Join(root, "user_portal")); !os.IsNotExist(err) {
		t.Fatal("render must leave portal storage to container bootstrap")
	}
	env["USER_PORTAL_SERVICE_API_URL"] = "https://anasd.example"
	env["USER_PORTAL_SERVICE_API_CREDENTIALS_DIR"] = filepath.Join(root, "client-directory")
	files = map[string]string{}
	prepareDisabledServiceAPIDirectory(env, files)
	if _, err := os.Stat(env["USER_PORTAL_SERVICE_API_CREDENTIALS_DIR"]); !os.IsNotExist(err) || len(files) != 0 {
		t.Fatal("must not preempt anasd directory ownership")
	}
}

func TestDisabledServiceMountRenderAndRestore(t *testing.T) {
	catalog := appcatalog.Catalog{Schema: appcatalog.Schema, Applications: []appcatalog.Application{}}
	data, _ := json.Marshal(catalog)
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	r := request{Phase: "render_env", Env: map[string]string{"ANAS_IAM_BINDING__USER_PORTAL__OIDC_SELF_ACCOUNT_API_SCHEMA": "llng-account/v1", "USER_PORTAL_DOMAIN_PREFIX": "portal", "BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "9000", "ANAS_IAM_BINDING__USER_PORTAL__INTERFACE": "oidc", "ANAS_IAM_BINDING__USER_PORTAL__OIDC_ISSUER_URL": "https://iam.example.test:9000", "ANAS_APP_CATALOG_FILE": path}}
	out, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out.RuntimeFiles["disabled-client/disabled"]; !ok {
		t.Fatal("render omitted disabled service mount")
	}
	r.Phase = "runtime_restore"
	restored, err := handle(r)
	if _, ok := restored.RuntimeFiles["disabled-client/disabled"]; err != nil || !ok {
		t.Fatal("restore omitted disabled service mount", err)
	}
}
