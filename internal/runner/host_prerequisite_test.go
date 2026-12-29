package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/dns"
	"github.com/anas-project/ANAS/internal/modulestore"
)

func useIncusHostBundle(t *testing.T, path string) {
	t.Helper()
	old := incusHostBundlePath
	incusHostBundlePath = path
	t.Cleanup(func() { incusHostBundlePath = old })
}

// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-066
func TestIncusNeedsAPreparedHostDuringBootstrap(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "connection.json")
	useIncusHostBundle(t, bundle)
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	body := "module_source: official\nmodules:\n  incus: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, workspace := newConfigApplicationTestServiceWithRegistry(t, body, false, map[string]Module{"incus": modules["incus"]})
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	validate := func(bootstrap bool) error {
		candidate := publicCandidateFromConfigSnapshot(t, snapshot)
		candidate.Bootstrap = bootstrap
		_, err := service.ValidateConfig(context.Background(), candidate)
		return err
	}
	applicationError, ok := application.ErrorOf(validate(true))
	if !ok || applicationError.Code != hostNotPreparedCode || applicationError.Kind != application.ErrorKindFailedPrecondition {
		t.Fatalf("bootstrap validation = %+v", applicationError)
	}
	// Later the workspace may be configured before the host is prepared.
	if err := validate(false); err != nil {
		t.Fatal(err)
	}

	if err := saveWorkspaceModuleView(workspace, modulestore.View{
		APIVersion: "anas.module-view/v1", Digest: "sha256:test", ModuleRoot: repoRoot(t) + "/modules",
	}); err != nil {
		t.Fatal(err)
	}
	prerequisites := func() map[string]string {
		listed, err := NewWorkspaceModuleManagementService(workspace, nil).ListModules(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, module := range listed.Modules {
			if module.HostPrerequisite != "" {
				out[module.Name] = module.HostPrerequisite
			}
		}
		return out
	}
	if got := prerequisites(); len(got) != 1 || got["incus"] != "incus" {
		t.Fatalf("prerequisites = %v", got)
	}

	if err := os.WriteFile(bundle, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := prerequisites(); len(got) != 0 {
		t.Fatalf("prerequisites on a prepared host = %v", got)
	}
	if err := validate(true); err != nil {
		t.Fatal(err)
	}
}

func TestIncusHostPrerequisiteSkipsAnExplicitDaemon(t *testing.T) {
	useIncusHostBundle(t, filepath.Join(t.TempDir(), "absent"))
	if moduleHostPrerequisite("incus", false) != hostPrerequisiteIncus {
		t.Fatal("missing bundle was not reported")
	}
	if moduleHostPrerequisite("incus", true) != "" || moduleHostPrerequisite("lego", false) != "" {
		t.Fatal("prerequisite reported for a Module that has none")
	}
	if !incusEndpointSet([]application.ConfigField{{Path: "incus.endpoint", SensitiveState: "set"}}) ||
		incusEndpointSet([]application.ConfigField{{Path: "incus.endpoint", SensitiveState: "unset"}}) {
		t.Fatal("endpoint state misread")
	}
}

// REQUIREMENTS: CONSOLEUX-R-061 CONSOLE-R-030
func TestDNSProviderRequiredParameters(t *testing.T) {
	registry, err := dns.Load()
	if err != nil {
		t.Fatal(err)
	}
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range registry.Names() {
		platform, _ := registry.Lookup(name)
		for _, engine := range dns.Engines() {
			for _, parameter := range platform.RequiredParameters(engine) {
				if !contains(modules[engine].Parameters, parameter) {
					t.Errorf("%s names %s.%s, which the Module does not declare", name, engine, parameter)
				}
			}
		}
	}

	for _, option := range configFieldOptions("ddns_updater", dnsProviderParameter, nil, modules["ddns_updater"].Presentation[dnsProviderParameter], "DDNS_UPDATER", nil) {
		want := ""
		if option.Value == "cloudflare" {
			want = "zone_identifier"
		}
		if got := strings.Join(option.RequiredParameters, ","); got != want {
			t.Errorf("%s requires %q, want %q", option.Value, got, want)
		}
	}

	// The provider is inherited from the deployment, as the console sets it up.
	materialize := func(zone string) error {
		a := &app{
			reg: modules, order: []string{"ddns_updater"}, envOwner: map[string]string{},
			cfg: &config.File{DynamicDNS: config.DynamicDNS{DNSProvider: "cloudflare"}},
			env: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "token", "DDNS_UPDATER_ZONE_IDENTIFIER": zone},
		}
		return a.materializeDNSCredentials()
	}
	if err := materialize(" "); err == nil || !strings.Contains(err.Error(), "modules.ddns_updater.config.zone_identifier") {
		t.Fatalf("missing zone error = %v", err)
	}
	if err := materialize("zone"); err != nil {
		t.Fatal(err)
	}
}

// Every plan is refused, not only the console's first deployment.
func TestPlanNeedsAPreparedIncusHost(t *testing.T) {
	useIncusHostBundle(t, filepath.Join(t.TempDir(), "absent"))
	body := "module_source: official\nmodules:\n  incus: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	_, workspace := newConfigApplicationTestServiceWithRegistry(t, body, false, nil)
	_, err := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), repoRoot(t)+"/modules", nil).Plan(context.Background(), application.PlanRequest{})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, hostNotPreparedCode)
}
