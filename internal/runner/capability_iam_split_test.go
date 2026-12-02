package runner

import (
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
)

// splitIAMApp binds nextcloud over SAML and netbird over OIDC with a separate
// IAM for each protocol.
func splitIAMApp(t *testing.T, iam config.IAM, modules []string) *app {
	t.Helper()
	reg := writeModules(t, map[string]string{
		"core":      fixtureCoreModule,
		"llng":      strings.Replace(fixtureProviderModule, "%s", "llng", 1),
		"saml_iam":  strings.Replace(strings.Replace(fixtureProviderModule, "%s", "saml_iam", 1), "[oidc, saml]", "[saml]", 1),
		"nextcloud": fixtureDualConsumerModule,
		"netbird":   fixtureOIDCConsumerModule,
	})
	cfg := iamConfig(modules, "", "", map[string]config.ModuleConfig{
		"nextcloud": {Config: map[string]any{"iam_protocol": "saml"}},
	})
	cfg.IAM = iam
	a := newIAMApp(reg, cfg)
	a.env["NEXTCLOUD_IAM_PROTOCOL"] = "saml"
	return a
}

func TestIAMSplitBindsEachProtocolToItsProvider(t *testing.T) {
	a := splitIAMApp(t, config.IAM{OIDCProvider: "llng", SAMLProvider: "saml_iam"}, []string{"nextcloud", "netbird", "saml_iam"})
	order, err := a.resolveOrder(a.cfg.Modules.Order)
	if err != nil {
		t.Fatal(err)
	}
	if a.iamProviderFor("nextcloud") != "saml_iam" || a.iamProviderFor("netbird") != "llng" {
		t.Fatalf("providers = %v bindings = %v", a.iamProviders, a.iamBindings)
	}
	if index(order, "saml_iam") > index(order, "nextcloud") || index(order, "llng") > index(order, "netbird") {
		t.Fatalf("order = %v, want each provider before its consumer", order)
	}
	if a.resolvedBindings["nextcloud"]["iam"] != "saml_iam" || a.resolvedBindings["netbird"]["iam"] != "llng" {
		t.Fatalf("bindings = %v", a.resolvedBindings)
	}
	if got := a.iamLockRecord(); got == nil || *got != (moduleLockIAM{OIDCProvider: "llng", SAMLProvider: "saml_iam"}) {
		t.Fatalf("lock = %+v", got)
	}
	if a.primaryIAMProvider() != "llng" {
		t.Fatalf("primary = %q, want the OIDC provider", a.primaryIAMProvider())
	}
	document := a.iamPlanDocument()
	if document["provider"] != nil {
		t.Fatalf("plan provider = %v, want null for a split deployment", document["provider"])
	}
	if !strings.Contains(a.iamPlanSummary(), "nextcloud -> saml_iam/saml") || !strings.Contains(a.iamPlanSummary(), "netbird -> llng/oidc") {
		t.Fatalf("plan summary = %q", a.iamPlanSummary())
	}

	a.publishIAMEnv(order)
	if a.envOwner[iamBindingKey("nextcloud", "INTERFACE")] != "saml_iam" || a.envOwner[iamBindingKey("netbird", "INTERFACE")] != "llng" {
		t.Fatalf("binding owners = %v", a.envOwner)
	}
	if a.env["ANAS_IAM_PROVIDER"] != "llng" {
		t.Fatalf("ANAS_IAM_PROVIDER = %q", a.env["ANAS_IAM_PROVIDER"])
	}
	// Each IAM sees only the consumers of the protocols it serves.
	oidcView := a.calculateEnvFor("llng")
	if oidcView["ANAS_IDENTITY_OIDC_CLIENTS"] != "netbird" || oidcView["ANAS_IDENTITY_SAML_CLIENTS"] != "" {
		t.Fatalf("llng view = oidc %q saml %q", oidcView["ANAS_IDENTITY_OIDC_CLIENTS"], oidcView["ANAS_IDENTITY_SAML_CLIENTS"])
	}
	samlView := a.calculateEnvFor("saml_iam")
	if samlView["ANAS_IDENTITY_SAML_CLIENTS"] != "nextcloud" || samlView["ANAS_IDENTITY_OIDC_CLIENTS"] != "" {
		t.Fatalf("saml_iam view = oidc %q saml %q", samlView["ANAS_IDENTITY_OIDC_CLIENTS"], samlView["ANAS_IDENTITY_SAML_CLIENTS"])
	}
	if a.env["ANAS_IDENTITY_OIDC_CLIENTS"] != "netbird" || a.env["ANAS_IDENTITY_SAML_CLIENTS"] != "nextcloud" {
		t.Fatal("provider view changed the deployment environment")
	}

	// The deployment-wide portal stays with the OIDC IAM.
	patch := map[string]string{"ANAS_IAM_PORTAL_URL": "https://saml.example", iamBindingKey("nextcloud", "SAML_SSO_URL"): "https://saml.example/sso"}
	a.dropSecondaryIAMPortal("saml_iam", patch)
	if _, ok := patch["ANAS_IAM_PORTAL_URL"]; ok || patch[iamBindingKey("nextcloud", "SAML_SSO_URL")] == "" {
		t.Fatalf("secondary patch = %v", patch)
	}
	primary := map[string]string{"ANAS_IAM_PORTAL_URL": "https://auth.example"}
	a.dropSecondaryIAMPortal("llng", primary)
	if primary["ANAS_IAM_PORTAL_URL"] == "" {
		t.Fatal("primary IAM portal was dropped")
	}
}

func TestIAMSingleProviderKeepsLegacyLockAndView(t *testing.T) {
	a := splitIAMApp(t, config.IAM{Provider: "llng"}, []string{"nextcloud", "netbird"})
	order, err := a.resolveOrder(a.cfg.Modules.Order)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.iamLockRecord(); got == nil || *got != (moduleLockIAM{Provider: "llng"}) {
		t.Fatalf("lock = %+v, want the single-provider form", got)
	}
	a.publishIAMEnv(order)
	view := a.calculateEnvFor("llng")
	if view["ANAS_IDENTITY_OIDC_CLIENTS"] != "netbird" || view["ANAS_IDENTITY_SAML_CLIENTS"] != "nextcloud" {
		t.Fatalf("single IAM view = oidc %q saml %q", view["ANAS_IDENTITY_OIDC_CLIENTS"], view["ANAS_IDENTITY_SAML_CLIENTS"])
	}
	if a.iamPlanDocument()["provider"] != "llng" {
		t.Fatalf("plan provider = %v", a.iamPlanDocument()["provider"])
	}
}

func TestIAMAutoProtocolTakesTheOneWithAProvider(t *testing.T) {
	a := splitIAMApp(t, config.IAM{SAMLProvider: "saml_iam"}, []string{"nextcloud"})
	a.env["NEXTCLOUD_IAM_PROTOCOL"] = "auto"
	if _, err := a.resolveOrder(a.cfg.Modules.Order); err != nil {
		t.Fatal(err)
	}
	if a.iamBindings["nextcloud"] != interfaceSAML || a.iamProviderFor("nextcloud") != "saml_iam" {
		t.Fatalf("binding = %q via %q, want saml via saml_iam", a.iamBindings["nextcloud"], a.iamProviderFor("nextcloud"))
	}
}

func TestIAMProtocolWithoutProviderNamesTheSetting(t *testing.T) {
	a := splitIAMApp(t, config.IAM{SAMLProvider: "saml_iam"}, []string{"netbird"})
	_, err := a.resolveOrder(a.cfg.Modules.Order)
	if err == nil || !strings.Contains(err.Error(), "identity.iam.oidc_provider") || !strings.Contains(err.Error(), "llng") {
		t.Fatalf("error = %v, want the missing OIDC provider setting and its candidates", err)
	}
}

func TestIAMProviderMustServeTheBoundProtocol(t *testing.T) {
	a := splitIAMApp(t, config.IAM{OIDCProvider: "saml_iam"}, []string{"netbird"})
	_, err := a.resolveOrder(a.cfg.Modules.Order)
	if err == nil || !strings.Contains(err.Error(), "identity.iam.oidc_provider saml_iam offers [saml]") {
		t.Fatalf("error = %v, want a SAML-only IAM rejected for OIDC", err)
	}
}

func TestIAMUnselectedThirdIAMFails(t *testing.T) {
	reg := writeModules(t, map[string]string{
		"core":      fixtureCoreModule,
		"llng":      strings.Replace(fixtureProviderModule, "%s", "llng", 1),
		"saml_iam":  strings.Replace(fixtureProviderModule, "%s", "saml_iam", 1),
		"other_iam": strings.Replace(fixtureProviderModule, "%s", "other_iam", 1),
		"netbird":   fixtureOIDCConsumerModule,
	})
	cfg := iamConfig([]string{"netbird", "saml_iam", "other_iam"}, "", "", nil)
	cfg.IAM = config.IAM{OIDCProvider: "llng", SAMLProvider: "saml_iam"}
	a := newIAMApp(reg, cfg)
	_, err := a.resolveOrder(a.cfg.Modules.Order)
	if err == nil || !strings.Contains(err.Error(), "other_iam is active but not selected") {
		t.Fatalf("error = %v, want the unselected IAM rejected", err)
	}
}

func TestConsoleIAMSelectionAcceptsConfiguredPair(t *testing.T) {
	reg := writeModules(t, map[string]string{
		"llng":     strings.Replace(fixtureProviderModule, "%s", "llng", 1),
		"saml_iam": strings.Replace(fixtureProviderModule, "%s", "saml_iam", 1),
		"third":    strings.Replace(fixtureProviderModule, "%s", "third", 1),
	})
	pair := configIAMProviders([]byte("identity:\n  iam:\n    oidc_provider: LLNG\n    saml_provider: saml_iam\n"))
	if strings.Join(pair, ",") != "llng,saml_iam" {
		t.Fatalf("configured = %v", pair)
	}
	if err := checkIAMProviderSelection(map[string]bool{"llng": true, "saml_iam": true}, pair, reg); err != nil {
		t.Fatalf("configured pair rejected: %v", err)
	}
	if err := checkIAMProviderSelection(map[string]bool{"llng": true, "third": true}, pair, reg); err == nil {
		t.Fatal("IAM outside the configured pair accepted")
	}
	if err := checkIAMProviderSelection(map[string]bool{"llng": true, "saml_iam": true}, []string{"llng"}, reg); err == nil {
		t.Fatal("two IAMs accepted with one configured provider")
	}
}

// An IAM listed in modules but bound by no consumer (saml_provider without a
// SAML consumer) must not see, register or claim the OIDC IAM's applications.
func TestIAMListedWithoutConsumersSeesNoClients(t *testing.T) {
	a := splitIAMApp(t, config.IAM{OIDCProvider: "llng", SAMLProvider: "saml_iam"}, []string{"netbird", "saml_iam"})
	order, err := a.resolveOrder(a.cfg.Modules.Order)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(order, "saml_iam") || strings.Join(a.activeIAMProviders(), ",") != "llng" {
		t.Fatalf("order = %v, active = %v", order, a.activeIAMProviders())
	}
	if got := a.iamLockRecord(); got == nil || *got != (moduleLockIAM{Provider: "llng"}) {
		t.Fatalf("lock = %+v", got)
	}
	a.publishIAMEnv(order)
	view := a.calculateEnvFor("saml_iam")
	if view["ANAS_IDENTITY_OIDC_CLIENTS"] != "" {
		t.Fatalf("unbound IAM sees OIDC clients %q", view["ANAS_IDENTITY_OIDC_CLIENTS"])
	}
	if a.scopedEnv("saml_iam")["ANAS_IDENTITY_OIDC_CLIENTS"] != "" {
		t.Fatal("unbound IAM render scope sees OIDC clients")
	}
	if a.calculateEnvFor("llng")["ANAS_IDENTITY_OIDC_CLIENTS"] != "netbird" {
		t.Fatal("bound IAM lost its clients")
	}
	patch := map[string]string{"ANAS_IAM_PORTAL_URL": "https://saml.example"}
	a.dropSecondaryIAMPortal("saml_iam", patch)
	if _, ok := patch["ANAS_IAM_PORTAL_URL"]; ok {
		t.Fatal("unbound IAM claimed the deployment portal")
	}
}

func TestIAMViewHidesOtherIAMsRegistrations(t *testing.T) {
	a := splitIAMApp(t, config.IAM{OIDCProvider: "llng", SAMLProvider: "saml_iam"}, []string{"nextcloud", "netbird", "saml_iam"})
	order, err := a.resolveOrder(a.cfg.Modules.Order)
	if err != nil {
		t.Fatal(err)
	}
	a.publishIAMEnv(order)
	a.env["ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET"] = "oidc-secret"
	a.env["ANAS_IAM_CLIENT__NEXTCLOUD__SP_ENTITY_ID"] = "https://nc.example"
	saml := a.calculateEnvFor("saml_iam")
	if _, ok := saml["ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET"]; ok {
		t.Fatal("SAML IAM received the OIDC consumer's client secret")
	}
	if _, ok := saml[iamBindingKey("netbird", "INTERFACE")]; ok {
		t.Fatal("SAML IAM received the OIDC consumer's binding")
	}
	if saml["ANAS_IAM_CLIENT__NEXTCLOUD__SP_ENTITY_ID"] == "" || saml[iamBindingKey("nextcloud", "INTERFACE")] != interfaceSAML {
		t.Fatal("SAML IAM lost its own consumer")
	}
	oidc := a.calculateEnvFor("llng")
	if _, ok := oidc["ANAS_IAM_CLIENT__NEXTCLOUD__SP_ENTITY_ID"]; ok || oidc["ANAS_IAM_CLIENT__NETBIRD__CLIENT_SECRET"] != "oidc-secret" {
		t.Fatalf("OIDC IAM view = %v", oidc)
	}
}
