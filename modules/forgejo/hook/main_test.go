package main

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func forgejoCalculateEnv() map[string]string {
	return map[string]string{
		"FORGEJO_DOMAIN_PREFIX":     "git",
		"FORGEJO_DB_TYPE":           "postgres",
		"FORGEJO_SSH_PORT":          "2222",
		"BASE_DOMAIN":               "example.test",
		"TRAEFIK_BASE_PORT":         "443",
		"DEFAULT_LANGUAGE":          "zh-Hant-HK",
		"SAMBA_DC_APP_FILTER":       "true",
		"SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
	}
}

func TestCalculatePublishesForgejoOIDCAndLauncher(t *testing.T) {
	env := forgejoCalculateEnv()
	secrets := &secretStore{values: map[string]string{}}
	if _, err := calculate(env, secrets); err != nil {
		t.Fatal(err)
	}
	if got := env["FORGEJO_DOMAIN_FULL"]; got != "https://git.example.test" {
		t.Fatalf("domain = %q", got)
	}
	other := forgejoCalculateEnv()
	other["TRAEFIK_BASE_PORT"] = "18443"
	if _, err := calculate(other, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	} else if got := other["FORGEJO_DOMAIN_FULL"]; got != "https://git.example.test:18443" {
		t.Fatalf("non-default port domain = %q", got)
	}
	if got := env[iamClientPrefix+"REDIRECT_URIS"]; got != "https://git.example.test/user/oauth2/anas/callback" {
		t.Fatalf("redirect URI = %q", got)
	}
	for key, want := range map[string]string{
		"OIDC_LOGOUT_URI":              "https://git.example.test/user/oauth2/anas/backchannel-logout",
		"OIDC_LOGOUT_METHODS":          "backchannel",
		"OIDC_LOGOUT_SESSION_REQUIRED": "true",
		"POST_LOGOUT_REDIRECT_URIS":    "https://git.example.test/user/oauth2/anas/logout-callback",
	} {
		if got := env[iamClientPrefix+key]; got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
	// The receiver is a server-to-server endpoint, never the browser logout page.
	if strings.HasSuffix(env[iamClientPrefix+"OIDC_LOGOUT_URI"], "/user/logout") {
		t.Fatal("the local logout page must not be registered as a back-channel endpoint")
	}
	if got := env[iamClientPrefix+"ALLOW_GROUPS"]; got != "APP_forgejo,APP_all,Admins" {
		t.Fatalf("allow groups = %q", got)
	}
	if got := env["FORGEJO_APPLICATION_URL"]; got != "https://git.example.test/user/oauth2/anas" {
		t.Fatalf("launcher URI = %q", got)
	}
	if env["FORGEJO_OIDC_CLIENT_SECRET"] == "" || env["FORGEJO_SECRET_KEY"] == "" || env["FORGEJO_ACTIONS_CONTROLLER_PASSWORD"] == "" {
		t.Fatal("managed secrets were not generated")
	}
	if env["FORGEJO_OIDC_CLIENT_SECRET"] == env["FORGEJO_SECRET_KEY"] {
		t.Fatal("OIDC and application secrets must be distinct")
	}
	if got := env["FORGEJO_LANGUAGE"]; got != "zh-HK" && got != "zh-TW" {
		t.Fatalf("language = %q, want a traditional-Chinese Forgejo locale", got)
	}
}

func TestCalculatePreservesManagedSecrets(t *testing.T) {
	secrets := &secretStore{values: map[string]string{
		"FORGEJO_OIDC_CLIENT_SECRET": "stable-oidc",
		"FORGEJO_SECRET_KEY":         "stable-app",
	}}
	env := forgejoCalculateEnv()
	if _, err := calculate(env, secrets); err != nil {
		t.Fatal(err)
	}
	if env["FORGEJO_OIDC_CLIENT_SECRET"] != "stable-oidc" || env["FORGEJO_SECRET_KEY"] != "stable-app" {
		t.Fatalf("secrets changed: %+v", secrets.values)
	}
}

func TestTeamMappingGroupsAreRequestedWithoutGrantingApplicationAccess(t *testing.T) {
	for _, filter := range []string{"true", "false"} {
		e := forgejoCalculateEnv()
		e["SAMBA_DC_APP_FILTER"] = filter
		e["FORGEJO_OIDC_GROUP_TEAM_MAP"] = `{"Release Reviewers":{"engineering":["reviewers"]}}`
		if _, err := calculate(e, &secretStore{values: map[string]string{}}); err != nil {
			t.Fatal(err)
		}
		var groups []string
		if err := json.Unmarshal([]byte(e[iamClientPrefix+"CLAIM_GROUPS"]), &groups); err != nil || !reflect.DeepEqual(groups, []string{"Admins", "Release Reviewers"}) {
			t.Fatalf("claim groups = %v, %v", groups, err)
		}
		if strings.Contains(e[iamClientPrefix+"ALLOW_GROUPS"], "Release Reviewers") {
			t.Fatal("team membership broadened application admission")
		}
	}
}

func TestRenderEnvMapsDatabasesAndSafeDefaults(t *testing.T) {
	for _, test := range []struct{ selected, upstream string }{{"postgres", "postgres"}} {
		t.Run(test.selected, func(t *testing.T) {
			env := map[string]string{
				iamBindingPrefix + "INTERFACE":          "oidc",
				iamBindingPrefix + "OIDC_ISSUER_URL":    "https://id.example.test",
				iamBindingPrefix + "OIDC_DISCOVERY_URL": "https://id.example.test/.well-known/openid-configuration",
				"FORGEJO_OIDC_CLIENT_ID":                "forgejo",
				"FORGEJO_OIDC_CLIENT_SECRET":            "oidc-secret",
				"FORGEJO_SECRET_KEY":                    "app-secret",
				"FORGEJO_DB_TYPE":                       test.selected,
				"FORGEJO_DB_HOST":                       "db",
				"FORGEJO_DB_PORT":                       "5432",
				"FORGEJO_DB_NAME":                       "forgejo",
				"FORGEJO_DB_USERNAME":                   "forgejo",
				"FORGEJO_DB_PASSWORD":                   "db-secret",
				"FORGEJO_NETWORK_DB":                    "anas_db",
				"FORGEJO_DOMAIN":                        "git.example.test",
				"FORGEJO_DOMAIN_FULL":                   "https://git.example.test:443",
				"FORGEJO_SSH_PORT":                      "2222",
				"FORGEJO_LANGUAGE":                      "en-US",
				"FORGEJO_CUSTOM_GIT_HOOKS_ENABLED":      "false",
				"FORGEJO_LOCAL_PATH_IMPORT_ENABLED":     "false",
				"FORGEJO_ACTIONS_ENABLED":               "false",
				"TZ":                                    "Asia/Singapore",
			}
			if err := renderEnv(env); err != nil {
				t.Fatal(err)
			}
			if got := env["FORGEJO__DATABASE__DB_TYPE"]; got != test.upstream {
				t.Fatalf("database type = %q", got)
			}
			if got := env["FORGEJO__ACTIONS__ENABLED"]; got != "false" {
				t.Fatalf("Actions enabled = %q", got)
			}
			if got := env["FORGEJO__SECURITY__DISABLE_GIT_HOOKS"]; got != "true" {
				t.Fatalf("Git hooks disabled = %q", got)
			}
			if got := env["FORGEJO__SECURITY__IMPORT_LOCAL_PATHS"]; got != "false" {
				t.Fatalf("local-path import enabled = %q", got)
			}
			if env["FORGEJO__SERVICE__ENABLE_INTERNAL_SIGNIN"] != "true" || env["FORGEJO__SERVICE__DISABLE_REGISTRATION"] != "true" {
				t.Fatal("local recovery or registration safety settings are wrong")
			}
			if proxies := env["FORGEJO__SECURITY__REVERSE_PROXY_TRUSTED_PROXIES"]; proxies == "" || strings.Contains(proxies, "*") {
				t.Fatalf("unsafe reverse-proxy trust = %q", proxies)
			}
			if got := env["FORGEJO__SECURITY__PASSWORD_HASH_ALGO"]; got != "bcrypt" {
				t.Fatalf("local-account hash algorithm = %q", got)
			}
			if first := strings.Split(env["FORGEJO__I18N__LANGS"], ",")[0]; first != "en-US" {
				t.Fatalf("default locale = %q", first)
			}
			for key := range env {
				if strings.HasPrefix(key, "FORGEJO__") && key != strings.ToUpper(key) {
					t.Fatalf("Forgejo upstream environment key is not ANAS-normalized: %q", key)
				}
			}
		})
	}
}

func TestRenderEnvMapsHighRiskFeaturesIndependently(t *testing.T) {
	tests := []struct {
		name                   string
		hooksEnabled           string
		localPathImportEnabled string
		wantDisableGitHooks    string
		wantImportLocalPaths   string
	}{
		{"both-disabled", "false", "false", "true", "false"},
		{"hooks-only", "true", "false", "false", "false"},
		{"local-import-only", "false", "true", "true", "true"},
		{"both-enabled", "true", "true", "false", "true"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := forgejoRenderEnv()
			env["FORGEJO_CUSTOM_GIT_HOOKS_ENABLED"] = test.hooksEnabled
			env["FORGEJO_LOCAL_PATH_IMPORT_ENABLED"] = test.localPathImportEnabled
			if err := renderEnv(env); err != nil {
				t.Fatal(err)
			}
			if got := env["FORGEJO__SECURITY__DISABLE_GIT_HOOKS"]; got != test.wantDisableGitHooks {
				t.Fatalf("DISABLE_GIT_HOOKS = %q, want %q", got, test.wantDisableGitHooks)
			}
			if got := env["FORGEJO__SECURITY__IMPORT_LOCAL_PATHS"]; got != test.wantImportLocalPaths {
				t.Fatalf("IMPORT_LOCAL_PATHS = %q, want %q", got, test.wantImportLocalPaths)
			}
		})
	}
}

func TestRenderEnvRejectsInvalidHighRiskFeatureFlags(t *testing.T) {
	for _, key := range []string{"FORGEJO_CUSTOM_GIT_HOOKS_ENABLED", "FORGEJO_LOCAL_PATH_IMPORT_ENABLED"} {
		t.Run(key, func(t *testing.T) {
			env := forgejoRenderEnv()
			env[key] = "yes"
			if err := renderEnv(env); err == nil || !strings.Contains(err.Error(), key+" must be true or false") {
				t.Fatalf("renderEnv error = %v", err)
			}
		})
	}
}

func TestRenderEnvUsesOneActionsSwitchAndRequiresExecutionPlane(t *testing.T) {
	env := forgejoRenderEnv()
	env["FORGEJO_ACTIONS_ENABLED"] = "true"
	if err := renderEnv(env); err == nil || !strings.Contains(err.Error(), "FORGEJO_ACTIONS_ALLOWED_SCOPES is required") {
		t.Fatalf("missing execution-plane prerequisites error = %v", err)
	}
	env["FORGEJO_ACTIONS_ALLOWED_SCOPES"] = "trusted,team/repo"
	env["FORGEJO_ACTIONS_CONTROLLER_PASSWORD"] = "controller-secret"
	env["ANAS_COMPUTE_RESOURCE__FORGEJO__RUNNERS__IMAGE_ALLOWLIST"] = strings.Repeat("a", 64)
	if err := renderEnv(env); err != nil {
		t.Fatal(err)
	}
	if got := env["FORGEJO__ACTIONS__ENABLED"]; got != "true" {
		t.Fatalf("Actions enabled = %q", got)
	}
	env = forgejoRenderEnv()
	env["FORGEJO_ACTIONS_ENABLED"] = "true"
	env["FORGEJO_ACTIONS_ALLOWED_SCOPES"] = "team/repo"
	env["FORGEJO_ACTIONS_CONTROLLER_PASSWORD"] = "controller-secret"
	env["ANAS_COMPUTE_RESOURCE__FORGEJO__RUNNERS__IMAGE_ALLOWLIST"] = strings.Repeat("a", 64)
	// The endpoint and certificates moved to the incus provider, so what this
	// hook still has to refuse is an unpinned runner image.
	env["ANAS_COMPUTE_RESOURCE__FORGEJO__RUNNERS__IMAGE_ALLOWLIST"] = "images:debian/13"
	if err := renderEnv(env); err == nil || !strings.Contains(err.Error(), "pinned SHA-256 fingerprint") {
		t.Fatalf("unpinned runner image error = %v", err)
	}

	env = forgejoRenderEnv()
	env["FORGEJO_ACTIONS_ENABLED"] = "true"
	env["FORGEJO_ACTIONS_ALLOWED_SCOPES"] = "*"
	env["FORGEJO_ACTIONS_CONTROLLER_PASSWORD"] = "controller-secret"
	env["ANAS_COMPUTE_RESOURCE__FORGEJO__RUNNERS__IMAGE_ALLOWLIST"] = strings.Repeat("a", 64)
	if err := renderEnv(env); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("global scope error = %v", err)
	}
}

func TestComposeDoesNotMountArbitraryImportPaths(t *testing.T) {
	body, err := os.ReadFile("../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			Volumes []string `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(body, &compose); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"${ANAS_TLS_CERTS_DIR}/${ANAS_TLS_INTERNAL_CA_NAME}:/etc/ssl/certs/anas-internal-ca.crt:ro",
		"${DATA_PATH}/forgejo:/var/lib/gitea",
	}
	if got := compose.Services["anas_forgejo"].Volumes; !reflect.DeepEqual(got, want) {
		t.Fatalf("Forgejo volumes = %#v, want only the managed CA and data mounts %#v", got, want)
	}
}

func TestModuleHighRiskFeatureDefaultsAndEffects(t *testing.T) {
	body, err := os.ReadFile("../module.yml")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Config struct {
			Defaults map[string]any `yaml:"defaults"`
			Types    map[string]any `yaml:"types"`
			Changes  map[string]struct {
				Effect string `yaml:"effect"`
				Apply  string `yaml:"apply"`
			} `yaml:"changes"`
		} `yaml:"config"`
	}
	if err := yaml.Unmarshal(body, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, parameter := range []string{"custom_git_hooks_enabled", "local_path_import_enabled"} {
		if value, ok := manifest.Config.Defaults[parameter]; !ok || value != false {
			t.Errorf("%s default = %#v, want false", parameter, value)
		}
		if kind, ok := manifest.Config.Types[parameter]; !ok || kind != "bool" {
			t.Errorf("%s type = %#v, want bool", parameter, kind)
		}
		change := manifest.Config.Changes[parameter]
		if change.Effect != "container_recreate" || change.Apply != "recreate-forgejo" {
			t.Errorf("%s change policy = %+v", parameter, change)
		}
	}
	if value, ok := manifest.Config.Defaults["actions_enabled"]; !ok || value != false {
		t.Errorf("actions_enabled default = %#v, want false", value)
	}
	if kind := manifest.Config.Types["actions_enabled"]; kind != "bool" {
		t.Errorf("actions_enabled type = %#v, want bool", kind)
	}
	for _, field := range []map[string]any{manifest.Config.Defaults, manifest.Config.Types} {
		for _, forbidden := range []string{"runner_enabled", "forgejo_runner_enabled"} {
			if _, exposed := field[forbidden]; exposed {
				t.Errorf("second Actions switch %s must not be exposed", forbidden)
			}
		}
	}
}

// The container tier is the default because the hardware this product targets
// does not reliably provide KVM. That makes it the tier most deployments
// actually run, so a silent flip -- in either direction -- has to fail here.
func TestModuleIsolationTierDefaultsToTheContainerTier(t *testing.T) {
	body, err := os.ReadFile("../module.yml")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Dependencies struct {
			Contracts []struct {
				Name       string   `yaml:"name"`
				SelectedBy string   `yaml:"selected_by"`
				EnabledBy  string   `yaml:"enabled_by"`
				Interfaces []string `yaml:"interfaces"`
				Default    string   `yaml:"default"`
			} `yaml:"contracts"`
		} `yaml:"dependencies"`
		Config struct {
			Defaults map[string]any `yaml:"defaults"`
			// Types is mixed: a plain scalar for simple kinds, a mapping for
			// the ones that carry an enum or a format.
			Types map[string]any `yaml:"types"`
		} `yaml:"config"`
	}
	if err := yaml.Unmarshal(body, &manifest); err != nil {
		t.Fatal(err)
	}

	var compute *struct {
		Name       string   `yaml:"name"`
		SelectedBy string   `yaml:"selected_by"`
		EnabledBy  string   `yaml:"enabled_by"`
		Interfaces []string `yaml:"interfaces"`
		Default    string   `yaml:"default"`
	}
	for index, contract := range manifest.Dependencies.Contracts {
		if contract.Name == "compute" {
			compute = &manifest.Dependencies.Contracts[index]
		}
	}
	if compute == nil {
		t.Fatal("the compute contract dependency is missing")
	}
	if compute.Default != "incus_container" {
		t.Errorf("compute default interface = %q, want incus_container", compute.Default)
	}
	if compute.SelectedBy != "actions_isolation" {
		t.Errorf("compute selected_by = %q, want actions_isolation", compute.SelectedBy)
	}
	if compute.EnabledBy != "actions_enabled" {
		t.Errorf("compute enabled_by = %q, want actions_enabled", compute.EnabledBy)
	}
	wantInterfaces := map[string]bool{"incus_container": true, "incus_vm": true}
	for _, name := range compute.Interfaces {
		if !wantInterfaces[name] {
			t.Errorf("compute interface %q is not one of the two declared tiers", name)
		}
		delete(wantInterfaces, name)
	}
	for name := range wantInterfaces {
		t.Errorf("compute interface %q is missing", name)
	}

	// auto is resolved by the contract default above, so the enum only has to
	// offer it alongside the two tiers -- and nothing else.
	wantEnum := []any{"auto", "incus_vm", "incus_container"}
	isolation, ok := manifest.Config.Types["actions_isolation"].(map[string]any)
	if !ok {
		t.Fatalf("actions_isolation type = %#v, want a mapping carrying an enum", manifest.Config.Types["actions_isolation"])
	}
	if got := isolation["enum"]; !reflect.DeepEqual(got, wantEnum) {
		t.Errorf("actions_isolation enum = %#v, want %#v", got, wantEnum)
	}
	if value, ok := manifest.Config.Defaults["actions_isolation"]; !ok || value != "auto" {
		t.Errorf("actions_isolation default = %#v, want auto", value)
	}
}

func forgejoRenderEnv() map[string]string {
	return map[string]string{
		iamBindingPrefix + "INTERFACE":          "oidc",
		iamBindingPrefix + "OIDC_ISSUER_URL":    "https://id.example.test",
		iamBindingPrefix + "OIDC_DISCOVERY_URL": "https://id.example.test/.well-known/openid-configuration",
		"FORGEJO_OIDC_CLIENT_ID":                "forgejo",
		"FORGEJO_OIDC_CLIENT_SECRET":            "oidc-secret",
		"FORGEJO_SECRET_KEY":                    "app-secret",
		"FORGEJO_DB_TYPE":                       "postgres",
		"FORGEJO_DB_HOST":                       "db",
		"FORGEJO_DB_PORT":                       "5432",
		"FORGEJO_DB_NAME":                       "forgejo",
		"FORGEJO_DB_USERNAME":                   "forgejo",
		"FORGEJO_DB_PASSWORD":                   "db-secret",
		"FORGEJO_NETWORK_DB":                    "anas_db",
		"FORGEJO_DOMAIN":                        "git.example.test",
		"FORGEJO_DOMAIN_FULL":                   "https://git.example.test:443",
		"FORGEJO_SSH_PORT":                      "2222",
		"FORGEJO_LANGUAGE":                      "en-US",
		"FORGEJO_CUSTOM_GIT_HOOKS_ENABLED":      "false",
		"FORGEJO_LOCAL_PATH_IMPORT_ENABLED":     "false",
		"FORGEJO_ACTIONS_ENABLED":               "false",
		"TZ":                                    "Asia/Singapore",
	}
}

func TestAfterStartPassesOIDCSecretOnlyThroughStdin(t *testing.T) {
	original := runContainerHelper
	defer func() { runContainerHelper = original }()
	runContainerHelper = func(_ context.Context, payload []byte, name string, args ...string) ([]byte, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		if strings.Contains(joined, "do-not-leak") {
			t.Fatal("OIDC secret leaked into docker argv")
		}
		var input oidcInput
		if err := json.Unmarshal(payload, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientSecret != "do-not-leak" || !strings.Contains(joined, "anas-forgejo-entrypoint oidc") {
			t.Fatalf("input = %+v, command = %s", input, joined)
		}
		return nil, nil
	}
	env := map[string]string{
		"CONTAINER_PREFIX": "anas_", "FORGEJO_OIDC_CLIENT_ID": "forgejo", "FORGEJO_OIDC_CLIENT_SECRET": "do-not-leak",
		iamBindingPrefix + "OIDC_DISCOVERY_URL": "https://id.example.test/.well-known/openid-configuration",
	}
	if err := reconcileOIDC(env); err != nil {
		t.Fatal(err)
	}
}

func TestActionsAccountPasswordPassesOnlyThroughStdin(t *testing.T) {
	original := runContainerHelper
	defer func() { runContainerHelper = original }()
	runContainerHelper = func(_ context.Context, payload []byte, name string, args ...string) ([]byte, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		if strings.Contains(joined, "actions-secret") || strings.Contains(joined, "owner-secret") {
			t.Fatal("Actions controller password leaked into docker argv")
		}
		var input struct {
			ControllerPassword string `json:"controller_password"`
			ManagerUsername    string `json:"manager_username"`
			ManagerPassword    string `json:"manager_password"`
			Enabled            bool   `json:"enabled"`
		}
		if err := json.Unmarshal(payload, &input); err != nil {
			t.Fatal(err)
		}
		if input.ManagerUsername != "admin_forgejo" || input.ControllerPassword != "actions-secret" || input.ManagerPassword != "owner-secret" || !input.Enabled {
			t.Fatal("typed account input is not bound to the distinct managed owner")
		}
		return nil, nil
	}
	if err := reconcileActionsAccount(map[string]string{
		"CONTAINER_PREFIX": "anas_", "FORGEJO_ACTIONS_ENABLED": "true",
		"FORGEJO_ACTIONS_CONTROLLER_PASSWORD": "actions-secret",
	}, localAdminInput{Username: "admin_forgejo", Password: "owner-secret"}); err != nil {
		t.Fatal(err)
	}
}

func TestComposeKeepsTheComputeLeaseOutOfTheForgejoApp(t *testing.T) {
	body, err := os.ReadFile("../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			EnvFile     []string          `yaml:"env_file"`
			Environment map[string]string `yaml:"environment"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(body, &compose); err != nil {
		t.Fatal(err)
	}
	forgejo := compose.Services["anas_forgejo"]
	if len(forgejo.EnvFile) != 0 {
		t.Fatal("Forgejo app must not consume the module-wide env file")
	}
	for key := range forgejo.Environment {
		if strings.Contains(key, "COMPUTE") || strings.Contains(key, "INCUS") ||
			key == "FORGEJO_ACTIONS_CONTROLLER_PASSWORD" {
			t.Fatalf("Forgejo app consumes controller credential %s", key)
		}
	}
	controller := compose.Services["anas_forgejo_actions_controller"]
	preflight := compose.Services["anas_forgejo_actions_preflight"]
	// The lease reaches only the two services that drive instances. The private
	// key is part of it, which is exactly why the app above must not see it.
	const leasePrefix = "ANAS_COMPUTE_RESOURCE__FORGEJO__RUNNERS__"
	for _, service := range []struct {
		name string
		env  map[string]string
	}{{"controller", controller.Environment}, {"preflight", preflight.Environment}} {
		for _, field := range []string{
			"INTERFACE", "ENDPOINT", "SANDBOX", "INSTANCE_PREFIX", "PROFILE",
			"SERVER_CERT", "SERVER_CERT_FINGERPRINT", "CLIENT_CERT", "CLIENT_KEY",
			"IMAGE_ALLOWLIST", "MAX_INSTANCES", "CPU", "MEMORY_MIB", "DISK_GIB",
		} {
			if service.env[leasePrefix+field] == "" {
				t.Errorf("%s environment is missing %s", service.name, leasePrefix+field)
			}
		}
	}
}

func TestLocalAccountApplyPassesPasswordOnlyThroughStdin(t *testing.T) {
	original := runContainerHelper
	defer func() { runContainerHelper = original }()
	runContainerHelper = func(_ context.Context, payload []byte, name string, args ...string) ([]byte, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		if strings.Contains(joined, "recovery-secret") {
			t.Fatal("local recovery password leaked into docker argv")
		}
		if args[len(args)-1] == "actions-account" {
			var input struct {
				ManagerUsername string `json:"manager_username"`
				ManagerPassword string `json:"manager_password"`
			}
			if json.Unmarshal(payload, &input) != nil || input.ManagerUsername != "admin_forgejo" || input.ManagerPassword != "recovery-secret" {
				t.Fatal("separate owner credentials not delivered privately")
			}
			return nil, nil
		}
		var input localAdminInput
		if err := json.Unmarshal(payload, &input); err != nil {
			t.Fatal(err)
		}
		if input.Username != "admin_forgejo" || input.Password != "recovery-secret" {
			t.Fatalf("input = %+v", input)
		}
		return nil, nil
	}
	req := hookRequest{
		Module: "forgejo", Phase: "local_account_apply", Env: map[string]string{"CONTAINER_PREFIX": "anas_", "FORGEJO_ACTIONS_ENABLED": "true", "FORGEJO_ACTIONS_CONTROLLER_PASSWORD": "controller-secret"},
		Secrets:      map[string]string{"candidate": "recovery-secret"},
		LocalAccount: &localAccountOperation{Handler: "apply-forgejo-break-glass", AccountID: "break_glass", Username: "admin_forgejo", CandidateSecretKey: "candidate"},
	}
	if err := handleLocalAccount(req); err != nil {
		t.Fatal(err)
	}
}

func TestCalculateDoesNotPublishLocalAdminPlaintext(t *testing.T) {
	env := forgejoCalculateEnv()
	env["FORGEJO_LOCAL_ADMIN__BREAK_GLASS_PASSWORD"] = "must-stay-in-hook-input"
	resp, err := handle(hookRequest{Module: "forgejo", Phase: "calculate", Env: env, Secrets: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range resp.Env {
		if value == "must-stay-in-hook-input" || strings.Contains(key, "LOCAL_ADMIN") && strings.Contains(key, "PASSWORD") {
			t.Fatalf("plaintext published as %s", key)
		}
	}
}

// Accounts exist only because someone signed in through OIDC, so there is no
// second source for a login to be linked to. If a directory-synchronised source
// is ever added back, linking and automatic registration both have to be
// reconsidered -- this keeps that from happening silently.
func TestOIDCIsTheOnlyAccountSource(t *testing.T) {
	env := forgejoCalculateEnv()
	if _, err := calculate(env, &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	for key := range env {
		if strings.HasPrefix(key, "FORGEJO_LDAP_") || strings.HasPrefix(key, "FORGEJO_DIRWATCH_") {
			t.Fatalf("directory synchronisation input published as %s", key)
		}
	}
	render := forgejoRenderEnv()
	if err := renderEnv(render); err != nil {
		t.Fatal(err)
	}
	if render["FORGEJO__OAUTH2_CLIENT__ACCOUNT_LINKING"] != "disabled" ||
		render["FORGEJO__OAUTH2_CLIENT__ENABLE_AUTO_REGISTRATION"] != "true" {
		t.Fatalf("linking=%q autoreg=%q", render["FORGEJO__OAUTH2_CLIENT__ACCOUNT_LINKING"], render["FORGEJO__OAUTH2_CLIENT__ENABLE_AUTO_REGISTRATION"])
	}
}

func TestMariaDBIsRejectedWithoutGeneratingSecrets(t *testing.T) {
	for _, engine := range []string{"mariadb", "mysql"} {
		env := forgejoCalculateEnv()
		env["FORGEJO_DB_TYPE"] = engine
		store := &secretStore{values: map[string]string{}}
		if _, err := calculate(env, store); err == nil {
			t.Fatalf("accepted %s", engine)
		}
		if len(store.values) != 0 {
			t.Fatal("rejected database selection changed secrets")
		}
		render := forgejoRenderEnv()
		render["FORGEJO_DB_TYPE"] = engine
		if err := renderEnv(render); err == nil || !strings.Contains(err.Error(), "PostgreSQL") {
			t.Fatalf("render did not reject %s explicitly: %v", engine, err)
		}
	}
}

func TestOIDCGroupTeamMapValidationAndPayload(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"dev":null}`, `{"dev":{"org":[]}}`, `{"dev":{"org":[""]}}`, `{"dev":{"org":"team"}}`, `{"dev":{"org":["team\n"]}}`} {
		env := forgejoCalculateEnv()
		env["FORGEJO_OIDC_GROUP_TEAM_MAP"] = raw
		store := &secretStore{values: map[string]string{}}
		if _, err := calculate(env, store); err == nil || len(store.values) != 0 {
			t.Fatalf("invalid mapping reached secret creation: %s", raw)
		}
	}
	original := runContainerHelper
	defer func() { runContainerHelper = original }()
	calls := 0
	runContainerHelper = func(_ context.Context, payload []byte, _ string, _ ...string) ([]byte, error) {
		calls++
		var input oidcInput
		if err := json.Unmarshal(payload, &input); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(input.GroupTeamMap, map[string]map[string][]string{"Developers": {"engineering": {"reviewers", "builders"}}}) {
			t.Fatalf("map=%v", input.GroupTeamMap)
		}
		return nil, nil
	}
	env := map[string]string{"CONTAINER_PREFIX": "test_", "FORGEJO_OIDC_CLIENT_ID": "client", "FORGEJO_OIDC_CLIENT_SECRET": "secret", iamBindingPrefix + "OIDC_DISCOVERY_URL": "https://id.test/.well-known/openid-configuration", "FORGEJO_OIDC_GROUP_TEAM_MAP": `{"Developers":{"engineering":["reviewers","builders"]}}`}
	if err := reconcileOIDC(env); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("mapping was not sent")
	}
}

func TestImageBuildsTheBackchannelReceiverFromPinnedSource(t *testing.T) {
	dockerfile, err := os.ReadFile("../forgejo/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"ARG FORGEJO_SOURCE_SHA256=d6b32ac77e71af0737f30613d985a0dc335b694b8b989d609a0cc88972f2fd4d",
		`sha256sum -c -`,
		"COPY oidclogout/ modules/oidclogout/",
		"patch -p1 < /tmp/0001-oidc-logout.patch",
		"go test -mod=vendor -count=1 ./modules/oidclogout/",
		"COPY --from=forgejo --chown=root:root /forgejo /app/gitea/gitea",
	} {
		if !strings.Contains(string(dockerfile), want) {
			t.Fatalf("Dockerfile lacks %q", want)
		}
	}
	patch, err := os.ReadFile("../forgejo/patches/0001-oidc-logout.patch")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`routes.Post("/user/oauth2/{provider}/backchannel-logout", auth.AnasBackchannelLogout)`,
		"oidclogout.LoginSession(source.Name, gothUser.IDToken)",
		"oidclogout.SessionIDToken},",
		// Local sign-out first, then the IAM's end_session_endpoint.
		"HandleSignOut(ctx)\n+\tif target := anasEndSessionURL(ctx, provider, idToken); target != \"\" {",
		`m.Get("/{provider}/logout-callback", auth.AnasLogoutCallback)`,
	} {
		if !strings.Contains(string(patch), want) {
			t.Fatalf("patch lacks %q", want)
		}
	}
}
