package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
)

func TestHermesHookPhases(t *testing.T) {
	env := map[string]string{
		"ANAS_USER_INSTANCE_TEMPLATE": "1", "HERMES_DOMAIN_PREFIX": "agent", "BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
		"ANAS_IAM_BINDING__HERMES__INTERFACE": "oidc", "ANAS_IAM_BINDING__HERMES__OIDC_CAEP_EVENTS": "session-revoked", "ANAS_IAM_BINDING__HERMES__OIDC_ISSUER_URL": "https://auth.fixture.test/",
		"ANAS_TLS_CERTS_DIR": "/etc/anas/ca", "ANAS_TLS_TRUST_BUNDLE_NAME": "ca.pem", "HERMES_SERVICE_API_CREDENTIALS_DIR": "/etc/anas/service", "DATA_PATH": t.TempDir(),
		"HERMES_MAX_USERS": "3", "HERMES_MAX_RUNNING": "2", "HERMES_CONTROLLER_MIB": "128", "HERMES_BUDGET_MIB": "2180", "HERMES_MEMORY_MIB": "1024", "HERMES_CPU_MILLIS": "500", "HERMES_IDLE_SECONDS": "600", "HERMES_REVOKE_SECONDS": "30",
		"HERMES_SERVICE_API_WORKSPACE": "main", "HERMES_SERVICE_API_URL": "https://nas.fixture.test", "ANAS_DEPLOYMENT_ID": "dep-test",
	}
	r := request{ABI: "anas.module-hook/v1", Module: "hermes", Phase: "calculate", Env: env}
	validation := request{ABI: r.ABI, Module: r.Module, Phase: "validate", Env: map[string]string{}}
	for k, v := range env {
		if strings.HasPrefix(k, "HERMES_") {
			validation.Env[k] = v
		}
	}
	if _, err := handle(validation); err != nil {
		t.Fatal("configured inputs alone must validate", err)
	}
	validation.Phase = "calculate"
	if _, err := handle(validation); err == nil {
		t.Fatal("calculation without Core bindings accepted")
	}
	validation.Phase = "validate"
	validation.Env["HERMES_SERVICE_API_CREDENTIALS_DIR"] = "../service"
	if _, err := handle(validation); err == nil {
		t.Fatal("relative credential directory accepted")
	}
	out, err := handle(r)
	if err != nil || out.Env["HERMES_URL"] != "https://agent.fixture.test" {
		t.Fatal("registration", err)
	}
	env["HERMES_BUDGET_MIB"] = "1024"
	if _, err = handle(r); err == nil {
		t.Fatal("underprovisioned budget")
	}
	env["HERMES_BUDGET_MIB"] = "2180"
	r.Phase = "render_env"
	out, err = handle(r)
	if os.Geteuid() == 0 || os.Getegid() == 0 {
		if err == nil {
			t.Fatal("root workspace accepted")
		}
		return
	}
	var u deployment.UserInstanceTemplate
	if err != nil || json.Unmarshal([]byte(out.Files["user-instance.json"]), &u) != nil || u.Validate() != nil || u.MemoryBytes != 1<<30 || u.OIDC == nil || len(u.Files) != 0 {
		t.Fatal("render", err)
	}
	r.Phase = "runtime_restore"
	if _, err = handle(r); err != nil {
		t.Fatal(err)
	}
	if info, e := os.Stat(filepath.Join(env["DATA_PATH"], "hermes/controller")); e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("missing private state", e)
	}
}
