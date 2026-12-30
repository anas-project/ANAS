package runner

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/modulesource"
	"github.com/anas-project/ANAS/internal/modulestore"
	"gopkg.in/yaml.v3"
)

func TestModuleManagementEnableDisableUsesManagedConfigCAS(t *testing.T) {
	workspace := t.TempDir()
	if err := ensureRuntimeLayout(stateDir(workspace)); err != nil {
		t.Fatal(err)
	}
	body := []byte(`module_source: official
modules:
  lego:
    config: {}
global:
  base_domain: nas.test
  email: admin@nas.test
  timezone: UTC
`)
	if err := os.WriteFile(workspaceConfigPath(workspace), body, 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := managedConfigStateBytes(body, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedConfigStatePath(stateDir(workspace)), state, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveWorkspaceModuleView(workspace, modulestore.View{
		APIVersion: "anas.module-view/v1", Digest: "sha256:test", ModuleRoot: repoRoot(t) + "/modules",
	}); err != nil {
		t.Fatal(err)
	}

	service := NewWorkspaceModuleManagementService(workspace, application.NopEventSink{})
	listed, err := service.ListModules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// CONSOLEUX-R-051: catalog entries come from the workspace Module view.
	foundCatalogText := false
	for _, module := range listed.Modules {
		if module.Name == "nextcloud" {
			for _, app := range module.Applications {
				foundCatalogText = foundCatalogText || (app.Name == "nextcloud" && app.DisplayNames["ja"] != "" && app.Summaries["de"] != "")
			}
		}
	}
	if !foundCatalogText {
		t.Fatalf("nextcloud catalog text missing from Module list: %#v", listed.Modules)
	}
	observer := &configApplicationTestObserver{}
	enabled, err := service.SetModuleEnabled(context.Background(), application.ModuleEnabledRequest{
		Module: "traefik", Enabled: true, ExpectedConfigValidator: listed.ConfigValidator,
		OperationID: "cfg-0123456789abcdef0123456789abcdef",
	}, observer)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.PreviousValidator != listed.ConfigValidator || enabled.ConfigValidator == listed.ConfigValidator || len(observer.intents) != 1 {
		t.Fatalf("enable result=%#v intents=%#v", enabled, observer.intents)
	}
	afterEnable, err := service.ListModules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state := moduleConfigurationState(afterEnable.Modules, "traefik"); state != "selected" {
		t.Fatalf("traefik state after enable = %q", state)
	}

	disabled, err := service.SetModuleEnabled(context.Background(), application.ModuleEnabledRequest{
		Module: "traefik", Enabled: false, ExpectedConfigValidator: enabled.ConfigValidator,
		OperationID: "cfg-fedcba9876543210fedcba9876543210",
	}, &configApplicationTestObserver{})
	if err != nil {
		t.Fatal(err)
	}
	if disabled.ConfigValidator == enabled.ConfigValidator || disabled.Enabled {
		t.Fatalf("disable result = %#v", disabled)
	}
	afterDisable, err := service.ListModules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state := moduleConfigurationState(afterDisable.Modules, "traefik"); state != "available" {
		t.Fatalf("traefik state after disable = %q", state)
	}

	_, err = service.SetModuleEnabled(context.Background(), application.ModuleEnabledRequest{
		Module: "traefik", Enabled: true, ExpectedConfigValidator: listed.ConfigValidator,
		OperationID: "cfg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}, &configApplicationTestObserver{})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "config_precondition_failed")
}

// Disabling keeps settings and credentials in place, so enabling the Module
// again can be planned without entering anything.
func TestModuleManagementDisableKeepsSettingsForReenable(t *testing.T) {
	workspace := t.TempDir()
	if err := ensureRuntimeLayout(stateDir(workspace)); err != nil {
		t.Fatal(err)
	}
	body := []byte(`module_source: official
modules:
  samba_dc: {}
  llng: {}
  traefik: {}
  lego:
    config:
      dns_provider: cloudflare
  ddns_updater:
    config:
      dns_provider: cloudflare
      zone_identifier: 0123456789abcdef0123456789abcdef
global:
  base_domain: nas.test
  email: admin@nas.test
  timezone: UTC
identity:
  iam:
    provider: llng
secrets:
  CLOUDFLARE_DNS_API_TOKEN: fixture-dns-token
  DDNS_UPDATER_CLOUDFLARE_DNS_API_TOKEN: fixture-engine-token
`)
	if err := os.WriteFile(workspaceConfigPath(workspace), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeManagedConfigState(workspace, "test"); err != nil {
		t.Fatal(err)
	}
	if err := saveWorkspaceModuleView(workspace, modulestore.View{
		APIVersion: "anas.module-view/v1", Digest: "sha256:test", ModuleRoot: repoRoot(t) + "/modules",
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	service := NewWorkspaceModuleManagementService(workspace, application.NopEventSink{})
	planned := func() bool {
		t.Helper()
		plan, err := NewWorkspaceDeploymentPlanService(workspace).Plan(ctx, application.PlanRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return contains(plan.Modules, "ddns_updater")
	}
	toggle := func(module string, enabled bool, operation string) (application.ModuleEnabledResult, error) {
		t.Helper()
		listed, err := service.ListModules(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return service.SetModuleEnabled(ctx, application.ModuleEnabledRequest{
			Module: module, Enabled: enabled, ExpectedConfigValidator: listed.ConfigValidator, OperationID: operation,
		}, &configApplicationTestObserver{})
	}
	if !planned() {
		t.Fatal("ddns_updater is not in the initial plan")
	}

	disabled, err := toggle("ddns_updater", false, "cfg-00000000000000000000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(disabled.Changes) != 1 || disabled.Changes[0].Path != "modules.ddns_updater" || disabled.Changes[0].Change != "remove" {
		t.Fatalf("disable changes = %#v", disabled.Changes)
	}
	saved, err := config.Load(workspaceConfigPath(workspace))
	if err != nil {
		t.Fatal(err)
	}
	module := saved.Modules.Values["ddns_updater"]
	if module.IsEnabled() || module.Config["zone_identifier"] != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("disabled Module = %#v", module)
	}
	if len(saved.Secrets) != 2 {
		t.Fatalf("disable changed the stored secret keys: %d", len(saved.Secrets))
	}
	listed, err := service.ListModules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state := moduleConfigurationState(listed.Modules, "ddns_updater"); state != "available" {
		t.Fatalf("state after disable = %q", state)
	}
	if planned() {
		t.Fatal("disabled Module is still planned")
	}

	if _, err := toggle("ddns_updater", true, "cfg-00000000000000000000000000000002"); err != nil {
		t.Fatal(err)
	}
	if !planned() {
		t.Fatal("re-enabled Module is not planned")
	}

	// A Module others need cannot be disabled, and the job says why.
	_, err = toggle("lego", false, "cfg-00000000000000000000000000000003")
	assertDeploymentApplicationCode(t, err, application.ErrorKindInvalidArgument, "config_candidate_invalid")
	failure, _ := application.ErrorOf(err)
	if reason, _ := failure.Detail[application.PublicReasonDetailKey].(string); !strings.Contains(reason, `"lego" is disabled but required`) {
		t.Fatalf("reason = %q", reason)
	}
}

// Kept settings that no longer satisfy the schema, or whose Module is gone,
// do not block the rest of the configuration until the Module is enabled.
func TestDisabledModuleSettingsAreNotValidated(t *testing.T) {
	reg, err := loadRegistryDir(repoRoot(t) + "/modules")
	if err != nil {
		t.Fatal(err)
	}
	document := func(enabled string) []byte {
		return []byte(`modules:
  samba_dc: {}
  ddns_updater:
    enabled: ` + enabled + `
    config:
      ttl: not-a-number
      dropped_parameter: x
global:
  base_domain: nas.test
  email: admin@nas.test
`)
	}
	if err := validateNormalizedImportedConfigWithLockAndTaint(document("false"), reg, nil, nil); err != nil {
		t.Fatalf("disabled Module settings were validated: %v", err)
	}
	if err := validateNormalizedImportedConfigWithLockAndTaint(document("true"), reg, nil, nil); err == nil {
		t.Fatal("enabled Module settings were not validated")
	}

	parse := func(body string) *yaml.Node {
		var node yaml.Node
		if err := yaml.Unmarshal([]byte(body), &node); err != nil {
			t.Fatal(err)
		}
		return node.Content[0]
	}
	current := parse("{ddns_updater: {enabled: false, config: {dropped_parameter: x}}, gone: {enabled: false}}")
	if err := validateHTTPModuleTree(current, current, reg, nil); err != nil {
		t.Fatalf("kept settings were rejected: %v", err)
	}
	added := parse("{ddns_updater: {enabled: false, config: {new_unknown: x}}}")
	if err := validateHTTPModuleTree(added, current, reg, nil); err == nil {
		t.Fatal("a new undeclared parameter was accepted")
	}
}

func TestFreezeManagementSurfacesPublishesOnlySafeHTTPAddresses(t *testing.T) {
	module := Module{Name: "demo", ManagementSurfaces: []ManagementSurface{{ID: "admin", URIFrom: "DEMO_ADMIN_URL", Authentication: "local"}}}
	surfaces, err := freezeManagementSurfaces(module, map[string]string{"DEMO_ADMIN_URL": "https://demo.example.test/admin"})
	if err != nil {
		t.Fatal(err)
	}
	if len(surfaces) != 1 || surfaces[0].ID != "admin" || surfaces[0].URI != "https://demo.example.test/admin" || surfaces[0].Authentication != "local" {
		t.Fatalf("frozen surfaces = %#v", surfaces)
	}
	for _, uri := range []string{"/private/admin", "file:///private/admin", "https://owner:secret@demo.example.test/admin"} {
		if _, err := freezeManagementSurfaces(module, map[string]string{"DEMO_ADMIN_URL": uri}); err == nil || !strings.Contains(err.Error(), "public HTTP(S) URI") {
			t.Fatalf("unsafe URI %q was accepted: %v", uri, err)
		}
	}
}

func moduleConfigurationState(modules []application.ModuleState, name string) string {
	for _, module := range modules {
		if module.Name == name {
			return module.ConfigurationState
		}
	}
	return ""
}

// Every Module page asks for the catalog; only the first request may wait for
// the registry until the cached copy is due for renewal.
func TestConsoleCatalogIsReusedUntilItExpires(t *testing.T) {
	now := time.Unix(0, 0)
	cache := &catalogCache{now: func() time.Time { return now }, entries: map[string]cachedCatalog{}}
	official := modulesource.Profile{Catalog: "oci://a/catalog", CatalogMirrors: []string{"oci://b/catalog"}}
	if _, ok := cache.get(official); ok {
		t.Fatal("empty cache returned a catalog")
	}
	cache.put(official, modulestore.CatalogResult{OCIDigest: "sha256:one"})
	now = now.Add(catalogCacheTTL - time.Second)
	if got, ok := cache.get(official); !ok || got.OCIDigest != "sha256:one" {
		t.Fatalf("cached catalog = %+v, %t", got, ok)
	}
	if _, ok := cache.get(modulesource.Profile{Catalog: "oci://b/catalog"}); ok {
		t.Fatal("another source got the cached catalog")
	}
	now = now.Add(time.Second)
	if _, ok := cache.get(official); ok {
		t.Fatal("an expired catalog was reused")
	}
}

func TestConsoleCatalogRequestUsesTheCachedCopy(t *testing.T) {
	previousCache, previousFactory := consoleCatalogs, createModuleStore
	t.Cleanup(func() { consoleCatalogs, createModuleStore = previousCache, previousFactory })
	consoleCatalogs = &catalogCache{now: time.Now, entries: map[string]cachedCatalog{}}
	profile, ok := lookupModuleSourceProfile(modulesource.Official)
	if !ok {
		t.Fatal("official source is missing")
	}
	consoleCatalogs.put(profile, modulestore.CatalogResult{OCIDigest: "sha256:cached"})
	contacted := false
	createModuleStore = func(string) (*modulestore.Store, error) {
		contacted = true
		return nil, errors.New("no registry in this test")
	}
	request := application.ModuleCatalogRequest{Source: modulesource.Official}
	got, err := NewWorkspaceModuleManagementService(t.TempDir(), nil).CatalogModules(context.Background(), request)
	if err != nil || got.CatalogDigest != "sha256:cached" || contacted {
		t.Fatalf("console catalog = %+v, %v, contacted=%t", got, err, contacted)
	}
	// The command line always asks the registry.
	if _, err := newCLIModuleManagementService(t.TempDir(), nil).CatalogModules(context.Background(), request); err == nil || !contacted {
		t.Fatalf("command line used the console cache: %v", err)
	}
}
