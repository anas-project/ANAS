package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
)

func TestUserInstanceGopeedFreeze(t *testing.T) {
	bin := os.Getenv("ANAS_TEST_GOPEED_HOOK")
	if !filepath.IsAbs(bin) || os.Geteuid() == 0 {
		t.Skip("requires compiled Gopeed Hook and unprivileged workspace")
	}
	root := repoRoot(t)
	load := func(name string) Module {
		dir := filepath.Join(root, "modules", name)
		m, err := loadModuleManifest(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		m.SourceDir = dir
		return m
	}
	mod, provider := load("gopeed"), load("samba_fs")
	ws := t.TempDir()
	const id = "dep-current"
	a := &app{base: stateDir(ws), workspace: ws, cfg: &config.File{}, secrets: &secretStore{}, reg: map[string]Module{"gopeed": mod, "samba_fs": provider}, order: []string{"samba_fs", "gopeed"}, hookBins: map[string]string{"gopeed": bin}, resolvedBindings: map[string]map[string]string{"gopeed": {fileaccess.Contract: "samba_fs", fileaccess.Contract + ".interface": fileaccess.Interface}}}
	env := map[string]string{"BASE_DOMAIN": "example.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins", "DATA_PATH": dataDir(ws), "USER_DATA_PATH": filepath.Join(ws, "userdata"), "ANAS_DEPLOYMENT_ID": id, "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(a.base, "runtime-state", "shared", "gopeed"), "ANAS_TLS_CERTS_DIR": filepath.Join(ws, "certs"), "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.pem", "ANAS_IAM_BINDING__GOPEED__INTERFACE": "oidc", "ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL": "https://iam.example.test", "ANAS_IAM_BINDING__GOPEED__OIDC_CAEP_EVENTS": "session-revoked", "ANAS_IAM_BINDING__GOPEED__OIDC_LOGOUT_METHODS": "backchannel"}
	body, err := os.ReadFile(filepath.Join(mod.SourceDir, "testdata", "config.json"))
	var settings map[string]json.RawMessage
	if err != nil || json.Unmarshal(body, &settings) != nil {
		t.Fatal("test configuration")
	}
	for k, v := range settings {
		value := string(v)
		if v[0] == '"' {
			if json.Unmarshal(v, &value) != nil {
				t.Fatal(k)
			}
		}
		env["GOPEED_"+strings.ToUpper(k)] = value
	}
	env["GOPEED_SERVICE_API_CREDENTIALS_DIR"] = filepath.Join(ws, "credentials")
	env["GOPEED_USERS"] = "{}"
	a.env = env
	cfg := filepath.Join(ws, "anas.yml")
	if err := os.WriteFile(cfg, []byte("api_version: anas.config/v1\nglobal: {}\nmodules: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(a.base, "staging", id, "modules")
	for _, name := range a.order {
		if err := os.MkdirAll(filepath.Join(staged, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(staged, "gopeed")
	for _, phase := range []string{"calculate", "render_env"} {
		out, err := a.runHook(mod, phase, dir, env)
		if err != nil || len(out.Secrets) != 0 {
			t.Fatal(phase, err)
		}
		for name, value := range out.Files {
			if filepath.Base(name) != name || os.WriteFile(filepath.Join(dir, name), []byte(value), 0600) != nil {
				t.Fatal(name)
			}
		}
	}
	// Exercise publication over a running deployment, which also validates
	// instance origins before the candidate manifest is written.
	prev := &deploymentManifest{APIVersion: deployment.ManifestAPIVersion, ID: "dep-previous", Modules: map[string]deploymentModule{}}
	prior := deploymentArtifactDir(a.base, prev.ID)
	if err := os.MkdirAll(filepath.Join(prior, "modules"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeYAMLAtomic(filepath.Join(prior, "deployment.yml"), prev, 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveActiveState(a.base, &activeDeploymentState{ActiveDeployment: prev.ID, RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	frozen, err := buildDeploymentManifest(a, id, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := deployment.ValidateFileAccessManifest(frozen); err != nil {
		t.Fatal(err)
	}
	u := frozen.Modules["gopeed"].UserInstance
	if frozen.APIVersion != deployment.UserInstanceManifestAPIVersion || u.Validate() != nil || u.Guard == nil || u.Guard.TokenField != "apiToken" || len(u.Overrides) != 0 {
		t.Fatal("invalid deployment")
	}
	if err := os.WriteFile(filepath.Join(dir, mod.UserInstanceFile), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := buildDeploymentManifest(a, id, cfg, false); err == nil {
		t.Fatal("damaged template accepted")
	}
	if _, err := u.PrivateConfig(strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
}

func TestUserInstanceSharedRuntimeRender(t *testing.T) {
	const key = "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH"
	for _, template := range []string{"", "user-instance.json"} {
		mod := Module{Name: "demo", EnvPrefix: "DEMO", SourceDir: t.TempDir(), UserInstanceFile: template}
		a := hookBoundaryApp(t, mod, nil, nil)
		work := filepath.Join(t.TempDir(), "rendered")
		if err := a.renderAll(work); err != nil {
			t.Fatal(err)
		}
		env, err := parseEnvFile(filepath.Join(work, mod.Name, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		want := ""
		if template != "" {
			want = a.moduleSharedRuntimeStatePath(mod.Name)
		}
		if env[key] != want {
			t.Fatalf("template %q: shared runtime %q, want %q", template, env[key], want)
		}
	}
}
