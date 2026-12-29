// TEST_CASES: GPD-T-019
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
	"gopkg.in/yaml.v3"
)

func fixture(t *testing.T) request {
	t.Helper()
	b, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]json.RawMessage
	json.Unmarshal(b, &policy)
	workspace := t.TempDir()
	e := map[string]string{"BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_APP_FILTER": "true", "SAMBA_DC_ADMIN_GROUP_NAME": "Administrators", "DATA_PATH": filepath.Join(workspace, "data"), "USER_DATA_PATH": filepath.Join(workspace, "userdata"), "GOPEED_SERVICE_API_URL": "https://anas.example.test", "GOPEED_SERVICE_API_WORKSPACE": "main", "GOPEED_SERVICE_API_CREDENTIALS_DIR": filepath.Join(t.TempDir(), "credentials"), "ANAS_DEPLOYMENT_ID": "dep-current", "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(workspace, "runtime", "gopeed"), "ANAS_TLS_CERTS_DIR": filepath.Join(t.TempDir(), "certs"), "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.pem", "ANAS_IAM_BINDING__GOPEED__INTERFACE": "oidc", "ANAS_IAM_BINDING__GOPEED__CLIENT_ID": "anas-gopeed", "ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL": "https://iam.example.test", "ANAS_IAM_BINDING__GOPEED__OIDC_CAEP_EVENTS": "session-revoked", "ANAS_IAM_BINDING__GOPEED__OIDC_LOGOUT_METHODS": "backchannel"}
	for key, raw := range policy {
		value := string(raw)
		if len(raw) > 0 && raw[0] == '"' {
			json.Unmarshal(raw, &value)
		}
		e["GOPEED_"+strings.ToUpper(key)] = value
	}
	return request{ABI: "anas.module-hook/v1", Module: "gopeed", Phase: "validate", Env: e, Secrets: map[string]string{}}
}

func TestHookValidationAndCalculationArePureAndReusePolicy(t *testing.T) {
	r := fixture(t)
	if out, err := handle(r); err != nil || out.Env != nil || out.Files != nil || out.Secrets != nil {
		t.Fatal("validate mutated outputs", err)
	}
	r.Phase = "calculate"
	out, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "ANAS_IAM_CLIENT__GOPEED__"
	if out.Env[prefix+"ATTRIBUTES"] != "sub:anasIdentityAnchor:1" || out.Env[prefix+"OIDC_CAEP_EVENTS"] != "session-revoked" || out.Env[prefix+"OIDC_LOGOUT_SESSION_REQUIRED"] != "false" || out.Env[prefix+"PUBLIC_CLIENT"] != "true" {
		t.Fatal("identity/policy registration missing")
	}
	if out.Env[prefix+"ALLOW_GROUPS"] != "APP_gopeed,APP_all,Administrators" || out.Env["GOPEED_URL"] != "https://downloads.example.test" || out.Env["GOPEED_SEEDING_URL"] != "https://downloads.example.test/_anas/seeding" {
		t.Fatal("invalid scope or domain")
	}
	var bindings map[string]binding
	if json.Unmarshal([]byte(out.Secrets[bindingKey]), &bindings) != nil || len(bindings) != 2 {
		t.Fatal("instance credentials not generated")
	}
	for _, b := range bindings {
		if strings.Contains(out.Env["GOPEED_URL"], b.ID) || strings.Contains(out.Env["GOPEED_URL"], b.Token) {
			t.Fatal("credential projected into URL")
		}
	}
	r.Secrets = out.Secrets
	again, err := handle(r)
	if err != nil || again.Secrets[bindingKey] != out.Secrets[bindingKey] {
		t.Fatal("repeat calculate changed binding")
	}
	for _, key := range []string{"DATA_PATH", "USER_DATA_PATH"} {
		if _, err := os.Stat(r.Env[key]); !os.IsNotExist(err) {
			t.Fatal("pure phase wrote host state")
		}
	}
	r.Env["GOPEED_DEFAULT_USER_POLICY"] = `{"memory_limit_bytes":1,"memory_limit_bytes":2}`
	if _, err := handle(r); err == nil {
		t.Fatal("Hook bypassed shared strict policy decoder")
	}
}

// TEST_CASES: FILEACCESS-T-019
func TestHookRenderAndRestoreDeclareFileAccessWithoutAdoptingUserdata(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("Hook uses non-root workspace identity")
	}
	r := fixture(t)
	r.Phase = "calculate"
	calculated, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Secrets = calculated.Secrets
	r.Phase = "render_env"
	out, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out.Files["private-files.json"]; ok || strings.Contains(out.Files["docker-compose.yml"], "/private/") || strings.Contains(out.Files["docker-compose.yml"], "docker.sock") {
		t.Fatal("legacy authority or Docker socket remains")
	}
	declaration, err := fileaccess.ParseDeclaration([]byte(out.Files["file-access.json"]))
	if err != nil || len(declaration.Instances) != 2 {
		t.Fatal("file purpose declaration absent", err)
	}
	var compose struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if yaml.Unmarshal([]byte(out.Files["docker-compose.yml"]), &compose) != nil || len(compose.Services) != 4 {
		t.Fatal("controller, two engines and one-shot helper not rendered")
	}
	for _, instance := range declaration.Instances {
		service := compose.Services[instance.Service]
		if service["user"] != "65534:65534" || service["restart"] != "no" || service["read_only"] != true {
			t.Fatal("engine bypasses platform projection")
		}
		entry, ok := service["entrypoint"].([]any)
		if !ok || len(entry) != 2 || entry[0] != "/file-access-guard" || entry[1] != "/engine-guard" {
			t.Fatal("mounted-object guard missing")
		}
		if len(instance.Resources) != 1 || instance.Resources[0].Spec.Target != "/downloads" || instance.Resources[0].Spec.Scope != "personal" || instance.Resources[0].Spec.Access != "read_write" {
			t.Fatal("wrong per-user intent")
		}
		if strings.Contains(out.Files["docker-compose.yml"], instance.Resources[0].Spec.Actor) {
			t.Fatal("anchor leaked into paths or container names")
		}
	}
	if _, err := os.Stat(r.Env["USER_DATA_PATH"]); !os.IsNotExist(err) {
		t.Fatal("pure rendering allocated user files")
	}
	work := t.TempDir()
	for name, content := range out.Files {
		if err := os.WriteFile(filepath.Join(work, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r.Workdir = work
	r.Phase = "runtime_restore"
	restored, err := handle(r)
	if err != nil || len(restored.RuntimeFiles) != 2 {
		t.Fatal("runtime configuration handoff missing", err)
	}
	controllerPath := filepath.Join(r.Env["DATA_PATH"], "gopeed", "configs", "controller", "config.json")
	body, err := os.ReadFile(controllerPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gateway.Decode(body)
	if err != nil || len(cfg.Instances) != 2 {
		t.Fatal("controller config", err)
	}
	dir := filepath.Join(filepath.Dir(controllerPath), "tokens")
	if cfg.LoadTokens(dir) != nil {
		t.Fatal("missing gateway credentials")
	}
	for _, instance := range cfg.Instances {
		if instance.Token == "" || strings.Contains(string(body), instance.Token) {
			t.Fatal("gateway secret exposure")
		}
		var config struct {
			Token          string `json:"apiToken"`
			DownloadConfig struct {
				MaxRunning  int64  `json:"maxRunning"`
				DownloadDir string `json:"downloadDir"`
			} `json:"downloadConfig"`
		}
		body := restored.RuntimeFiles["applications/"+instance.ID+"/config.json"]
		policy, _, _ := cfg.Policy.EffectivePolicy(instance.Anchor)
		if json.Unmarshal([]byte(body), &config) != nil || config.Token != instance.Token || config.DownloadConfig.MaxRunning != policy.MaxRunningTasks || config.DownloadConfig.DownloadDir != "/downloads" {
			t.Fatal("engine config does not preserve application policy")
		}
		for _, name := range []string{filepath.Join(r.Env["DATA_PATH"], "gopeed", "instances", instance.ID), filepath.Join(r.Env["DATA_PATH"], "gopeed", "configs", instance.ID)} {
			if _, err := os.Stat(name); !os.IsNotExist(err) {
				t.Fatal("Hook prepared privileged instance objects itself")
			}
		}
	}
	if os.Remove(filepath.Join(dir, cfg.Instances[0].ID+".json")) != nil || cfg.LoadTokens(dir) == nil {
		t.Fatal("accepted incomplete projection")
	}
	// Frozen intent mismatch cannot be repaired from mutable configuration.
	declaration.Instances[0].Resources[0].Spec.Actor = "33333333-3333-4333-8333-333333333333"
	modified, _ := declaration.Marshal()
	if os.WriteFile(filepath.Join(work, "file-access.json"), modified, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := handle(r); err == nil {
		t.Fatal("restore accepted another person's intent")
	}
	// Existing controller state still prevents lost Secret Store from assigning
	// new instance identities; old private registry is not a fallback source.
	r.Phase = "calculate"
	r.Secrets = map[string]string{}
	if _, err := handle(r); err == nil {
		t.Fatal("lost identity secrets recreated retained instances")
	}
}

func TestHookRefusesUnsafeServiceWiringAndKeepsDiagnosticsPrivate(t *testing.T) {
	for key, value := range map[string]string{"GOPEED_SERVICE_API_URL": "http://untrusted", "GOPEED_SERVICE_API_CREDENTIALS_DIR": "/", "GOPEED_SERVICE_API_WORKSPACE": "../other", "GOPEED_MAX_USERS": "0"} {
		r := fixture(t)
		r.Env[key] = value
		raw, _ := json.Marshal(r)
		var output bytes.Buffer
		if err := run(bytes.NewReader(raw), &output); err == nil || output.Len() != 0 {
			t.Fatal("invalid input produced output", key)
		}
	}
	r := fixture(t)
	r.ABI = "other"
	if _, err := handle(r); err == nil {
		t.Fatal("wrong ABI accepted")
	}
}

func TestPersonalInstanceAlwaysRequiresApplicationGroup(t *testing.T) {
	for _, filter := range []string{"true", "false", ""} {
		r := fixture(t)
		r.Phase = "calculate"
		r.Env["SAMBA_DC_APP_FILTER"] = filter
		r.Env["SAMBA_DC_ADMIN_GROUP_NAME"] = "Admins"
		out, err := handle(r)
		if err != nil || out.Env["ANAS_IAM_CLIENT__GOPEED__ALLOW_GROUPS"] != "APP_gopeed,APP_all,Admins" {
			t.Fatalf("filter %q: %v", filter, err)
		}
	}
}

func TestManifestDefaultsPassValidation(t *testing.T) {
	var manifest struct {
		Config struct {
			Defaults map[string]string `yaml:"defaults"`
			Required []string          `yaml:"input_required"`
		} `yaml:"config"`
	}
	data, err := os.ReadFile("../module.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	r := fixture(t)
	for key := range r.Env {
		if strings.HasPrefix(key, "GOPEED_") && !strings.HasPrefix(key, "GOPEED_SERVICE_API_") {
			delete(r.Env, key)
		}
	}
	if len(manifest.Config.Defaults) != 15 || len(manifest.Config.Required) != 3 {
		t.Fatal("expected 15 defaults and three service inputs")
	}
	for _, key := range manifest.Config.Required {
		if r.Env["GOPEED_"+strings.ToUpper(key)] == "" {
			t.Fatalf("unexpected required input %s", key)
		}
	}
	for key, value := range manifest.Config.Defaults {
		r.Env["GOPEED_"+strings.ToUpper(key)] = value
	}
	if _, err := handle(r); err != nil {
		t.Fatal(err)
	}
}
