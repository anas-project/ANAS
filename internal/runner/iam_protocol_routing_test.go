package runner

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
)

func TestBuiltinOIDCConsumersOnlyOfferOIDC(t *testing.T) {
	modules, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	for name, mod := range modules {
		for _, dep := range mod.RequiresCapabilities {
			if dep.Name != "iam" || !slices.Contains(dep.AnyOf, "oidc") {
				continue
			}
			if !slices.Equal(dep.AnyOf, []string{"oidc"}) || slices.Contains(mod.Types[dep.InterfaceSelectedBy].Enum, "saml") {
				t.Errorf("%s offers SAML alongside OIDC in its capability or configuration menu", name)
			}
		}
	}
}

// An IAM provider may serve only OIDC; SAML consumers then need an independent
// SAML provider. Both the OIDC-only provider and the SAML-only application are
// fixtures because no bundled module has either shape.
func TestOIDCOnlyProviderProtocolRouting(t *testing.T) {
	samlConsumer := strings.NewReplacer("netbird", "saml_app", "[oidc]", "[saml]").Replace(fixtureOIDCConsumerModule)
	reg := writeModules(t, map[string]string{
		"core":     fixtureCoreModule,
		"traefik":  strings.Replace(fixtureCoreModule, "name: core", "name: traefik", 1),
		"samba_dc": strings.Replace(fixtureCoreModule, "name: core", "name: samba_dc", 1),
		"forgejo":  strings.Replace(fixtureOIDCConsumerModule, "name: netbird", "name: forgejo", 1),
		"saml_app": samlConsumer,
		"llng":     strings.Replace(fixtureProviderModule, "%s", "llng", 1),
		"oidc_idp": strings.Replace(strings.Replace(fixtureProviderModule, "%s", "oidc_idp", 1), "[oidc, saml]", "[oidc]", 1),
	})
	for _, tc := range []struct {
		name   string
		iam    config.IAM
		apps   []string
		reason string
	}{
		{"OIDC only", config.IAM{OIDCProvider: "oidc_idp"}, []string{"forgejo"}, ""},
		{"independent SAML", config.IAM{OIDCProvider: "oidc_idp", SAMLProvider: "llng"}, []string{"saml_app", "forgejo"}, ""},
		{"missing SAML", config.IAM{OIDCProvider: "oidc_idp"}, []string{"forgejo", "saml_app"}, "identity.iam.saml_provider"},
		{"wrong SAML provider", config.IAM{Provider: "oidc_idp"}, []string{"saml_app"}, "offers [oidc]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := iamConfig(tc.apps, "", "", nil)
			cfg.IAM = tc.iam
			a := newIAMApp(reg, cfg)
			order, err := a.resolveOrder(cfg.Modules.Order)
			if tc.reason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), "saml_app") {
					t.Fatalf("incompatible binding diagnostic: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			a.publishIAMEnv(order)
			if a.iamProviderFor("forgejo") != "oidc_idp" || a.iamBindings["forgejo"] != "oidc" {
				t.Fatal("Forgejo missing OIDC binding")
			}
			view := a.calculateEnvFor("oidc_idp")
			if view["ANAS_IDENTITY_OIDC_CLIENTS"] != "forgejo" || view["ANAS_IDENTITY_SAML_CLIENTS"] != "" {
				t.Fatal("OIDC-only provider received incorrect client list")
			}
			if len(tc.apps) == 2 && (a.iamProviderFor("saml_app") != "llng" || a.iamBindings["saml_app"] != "saml") {
				t.Fatal("SAML consumer missing independent binding")
			}
		})
	}
}
