package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

// The console writes DNS provider credentials as shared workspace secrets
// through the sensitive operation map (CONSOLEUX-R-056).
func TestWorkspaceConfigDNSCredentials(t *testing.T) {
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	reg := map[string]Module{"lego": modules["lego"]}
	body := "module_source: official\nmodules:\n  lego:\n    config:\n      dns_provider: cloudflare\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, workspace := newConfigApplicationTestServiceWithRegistry(t, body, false, reg)

	credential := func(fields []application.ConfigField) application.ConfigCredential {
		t.Helper()
		field := fieldByPath(t, fields, "lego.dns_provider")
		for _, option := range field.Options {
			if option.Value == "cloudflare" {
				if len(option.Credentials) != 1 {
					t.Fatalf("cloudflare credentials = %+v", option.Credentials)
				}
				return option.Credentials[0]
			}
		}
		t.Fatalf("cloudflare is not offered: %+v", field.Options)
		return application.ConfigCredential{}
	}
	put := func(path string, mutation application.ConfigSensitiveMutation) (application.ConfigPutResult, error) {
		snapshot, err := service.GetConfig(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		candidate := publicCandidateFromConfigSnapshot(t, snapshot)
		candidate.Sensitive = map[string]application.ConfigSensitiveMutation{path: mutation}
		return service.PutConfig(context.Background(), application.ConfigPutRequest{
			OperationID: configTransactionTestOperationID, Candidate: candidate,
			Precondition: application.ConfigPreconditionMatch, ExpectedValidator: snapshot.Validator,
		}, &configApplicationTestObserver{})
	}

	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := credential(snapshot.Fields); got.Key != "CLOUDFLARE_DNS_API_TOKEN" || got.Path != "secrets.CLOUDFLARE_DNS_API_TOKEN" || got.Optional || got.State != "unset" {
		t.Fatalf("credential before = %+v", got)
	}

	result, err := put("secrets.CLOUDFLARE_DNS_API_TOKEN", application.ConfigSensitiveMutation{Operation: application.ConfigSensitiveSet, Value: stringPointer("cf-private-token")})
	if err != nil {
		t.Fatal(err)
	}
	if got := credential(result.Fields); got.State != "set" {
		t.Fatalf("credential after set = %+v", got)
	}
	saved := mustReadConfigApplicationFile(t, workspaceConfigPath(workspace))
	if !bytes.Contains(saved, []byte("CLOUDFLARE_DNS_API_TOKEN")) || !bytes.Contains(saved, []byte("cf-private-token")) {
		t.Fatalf("saved config lacks the credential:\n%s", saved)
	}
	response, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(response, []byte("cf-private-token")) {
		t.Fatalf("PUT response leaked the credential: %s", response)
	}

	if _, err := put("secrets.UNRELATED_SECRET", application.ConfigSensitiveMutation{Operation: application.ConfigSensitiveSet, Value: stringPointer("x")}); err == nil || !strings.Contains(err.Error(), "DNS credential") {
		t.Fatalf("unknown secret accepted: %v", err)
	}

	result, err = put("secrets.CLOUDFLARE_DNS_API_TOKEN", application.ConfigSensitiveMutation{Operation: application.ConfigSensitiveUnset})
	if err != nil {
		t.Fatal(err)
	}
	if got := credential(result.Fields); got.State != "unset" {
		t.Fatalf("credential after unset = %+v", got)
	}
	if saved := mustReadConfigApplicationFile(t, workspaceConfigPath(workspace)); bytes.Contains(saved, []byte("cf-private-token")) {
		t.Fatalf("unset left the credential:\n%s", saved)
	}
}

// CONSOLEUX-R-061: the deployment's domain DNS provider is a global field,
// editable from the console, and engine providers inherit it.
func TestWorkspaceConfigDomainDNSProvider(t *testing.T) {
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	reg := map[string]Module{"lego": modules["lego"]}
	body := "module_source: official\nmodules:\n  lego: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, _ := newConfigApplicationTestServiceWithRegistry(t, body, false, reg)
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	domain := fieldByPath(t, snapshot.Fields, "dynamic_dns.dns_provider")
	if domain.Module != "global" || len(domain.Options) == 0 || !domain.Editable {
		t.Fatalf("domain DNS field = %+v", domain)
	}
	// Nothing is saved yet, but the console must still learn where lego's
	// provider comes from to show an unsaved global choice.
	if lego := fieldByPath(t, snapshot.Fields, "lego.dns_provider"); lego.DefaultSource != "none" || lego.InheritsFrom != domain.Path {
		t.Fatalf("lego provider before = source %q inherits_from %q", lego.DefaultSource, lego.InheritsFrom)
	}
	candidate := publicCandidateFromConfigSnapshot(t, snapshot)
	candidate.Document["dynamic_dns"] = map[string]any{"dns_provider": "cloudflare"}
	candidate.Sensitive = map[string]application.ConfigSensitiveMutation{}
	result, err := service.PutConfig(context.Background(), application.ConfigPutRequest{
		OperationID: configTransactionTestOperationID, Candidate: candidate,
		Precondition: application.ConfigPreconditionMatch, ExpectedValidator: snapshot.Validator,
	}, &configApplicationTestObserver{})
	if err != nil {
		t.Fatal(err)
	}
	lego := fieldByPath(t, result.Fields, "lego.dns_provider")
	if lego.DefaultSource != "inherited" || lego.Default != "cloudflare" {
		t.Fatalf("lego provider = %q from %q, want inherited cloudflare", lego.Default, lego.DefaultSource)
	}
	if lego.InheritsFrom != domain.Path {
		t.Fatalf("lego inherits_from = %q", lego.InheritsFrom)
	}
}

// CONSOLEUX-R-061: every bundled field that falls back to a global field names
// it, and the named field exists.
func TestWorkspaceConfigInheritsFrom(t *testing.T) {
	reg, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	// ddns_go has its own provider, which still names what it overrides.
	body := "module_source: official\nmodules:\n  lego: {}\n  ddns_go:\n    config:\n      dns_provider: cloudflare\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, _ := newConfigApplicationTestServiceWithRegistry(t, body, false, reg)
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, field := range snapshot.Fields {
		if field.InheritsFrom != "" {
			got[field.Path] = field.InheritsFrom
			fieldByPath(t, snapshot.Fields, field.InheritsFrom)
		}
	}
	want := map[string]string{
		"lego.dns_provider":         "dynamic_dns.dns_provider",
		"ddns_go.dns_provider":      "dynamic_dns.dns_provider",
		"ddns_updater.dns_provider": "dynamic_dns.dns_provider",
		"ai_agent.language":         "global.default_language",
		"forgejo.language":          "global.default_language",
		"lam.language":              "global.default_language",
		"mail.language":             "global.default_language",
		"nextcloud.language":        "global.default_language",
		"nextcloud.locale":          "global.default_locale",
		"user_portal.language":      "global.default_language",
		"vikunja.language":          "global.default_language",
		"samba_dc.domain":           "global.base_domain",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("inherits_from = %v, want %v", got, want)
	}
	document, err := json.Marshal(fieldByPath(t, snapshot.Fields, "lego.dns_provider"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(document, []byte(`"inherits_from":"dynamic_dns.dns_provider"`)) {
		t.Fatalf("field document lacks inherits_from: %s", document)
	}
	if document, err = json.Marshal(fieldByPath(t, snapshot.Fields, "samba_dc.realm")); err != nil || bytes.Contains(document, []byte("inherits_from")) {
		t.Fatalf("samba_dc.realm names a source: %s, %v", document, err)
	}
}

// CONSOLEUX-R-064: a deployment has exactly one IAM provider; saving two is
// rejected with both names.
func TestWorkspaceConfigRejectsTwoIAMProviders(t *testing.T) {
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	reg := map[string]Module{}
	for _, name := range []string{"lego", "traefik", "samba_dc", "llng"} {
		reg[name] = modules[name]
	}
	// A second IAM provider is a renamed copy of LLNG; only the provided
	// capability matters for the conflict.
	second := modules["llng"]
	second.Name = "iam_fixture"
	reg["iam_fixture"] = second
	body := "module_source: official\nmodules:\n  lego: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, _ := newConfigApplicationTestServiceWithRegistry(t, body, false, reg)
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	candidate := publicCandidateFromConfigSnapshot(t, snapshot)
	candidate.Document["modules"] = map[string]any{"lego": map[string]any{}, "traefik": map[string]any{}, "samba_dc": map[string]any{"config": map[string]any{"domain": "nas.test"}}, "llng": map[string]any{}, "iam_fixture": map[string]any{}}
	candidate.Sensitive = map[string]application.ConfigSensitiveMutation{}
	_, err = service.ValidateConfig(context.Background(), candidate)
	if applicationError, ok := application.ErrorOf(err); !ok || applicationError.Code != "config_iam_provider_conflict" || !strings.Contains(err.Error(), "iam_fixture, llng") {
		t.Fatalf("two IAM providers = %v", err)
	}
}

// The selection page writes identity.iam.provider with the provider Module.
func TestWorkspaceConfigAcceptsIAMProviderFromConsole(t *testing.T) {
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	reg := map[string]Module{}
	for _, name := range []string{"lego", "traefik", "samba_dc", "llng", "postgres"} {
		reg[name] = modules[name]
	}
	body := "module_source: official\nmodules:\n  lego: {}\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n"
	service, _ := newConfigApplicationTestServiceWithRegistry(t, body, false, reg)
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	candidate := publicCandidateFromConfigSnapshot(t, snapshot)
	candidate.Document["modules"] = map[string]any{"lego": map[string]any{}, "traefik": map[string]any{}, "samba_dc": map[string]any{}, "llng": map[string]any{}, "postgres": map[string]any{}}
	candidate.Document["identity"] = map[string]any{"iam": map[string]any{"provider": "llng"}}
	candidate.Sensitive = map[string]application.ConfigSensitiveMutation{}
	result, err := service.PutConfig(context.Background(), application.ConfigPutRequest{
		OperationID: configTransactionTestOperationID, Candidate: candidate,
		Precondition: application.ConfigPreconditionMatch, ExpectedValidator: snapshot.Validator,
	}, &configApplicationTestObserver{})
	if err != nil {
		t.Fatal(err)
	}
	identity, _ := result.Config["identity"].(map[string]any)
	iam, _ := identity["iam"].(map[string]any)
	if iam["provider"] != "llng" {
		t.Fatalf("identity = %#v", result.Config["identity"])
	}
}
