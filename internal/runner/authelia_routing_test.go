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

// Exercise the shipped provider manifest. The SAML-only application is a
// fixture because none of the currently bundled applications requires SAML.
func TestAutheliaProtocolRouting(t *testing.T) {
	manifest, err := loadModuleManifest(filepath.Join("..", "..", "modules", "authelia"), "authelia")
	if err != nil {
		t.Fatal(err)
	}
	samlConsumer := strings.NewReplacer("netbird", "saml_app", "[oidc]", "[saml]").Replace(fixtureOIDCConsumerModule)
	reg := writeModules(t, map[string]string{
		"core":     fixtureCoreModule,
		"traefik":  strings.Replace(fixtureCoreModule, "name: core", "name: traefik", 1),
		"samba_dc": strings.Replace(fixtureCoreModule, "name: core", "name: samba_dc", 1),
		"forgejo":  strings.Replace(fixtureOIDCConsumerModule, "name: netbird", "name: forgejo", 1),
		"saml_app": samlConsumer,
		"llng":     strings.Replace(fixtureProviderModule, "%s", "llng", 1),
	})
	reg["authelia"] = manifest
	for _, tc := range []struct {
		name   string
		iam    config.IAM
		apps   []string
		reason string
	}{
		{"OIDC only", config.IAM{OIDCProvider: "authelia"}, []string{"forgejo"}, ""},
		{"independent SAML", config.IAM{OIDCProvider: "authelia", SAMLProvider: "llng"}, []string{"saml_app", "forgejo"}, ""},
		{"missing SAML", config.IAM{OIDCProvider: "authelia"}, []string{"forgejo", "saml_app"}, "identity.iam.saml_provider"},
		{"wrong SAML provider", config.IAM{Provider: "authelia"}, []string{"saml_app"}, "offers [oidc]"},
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
			if a.iamProviderFor("forgejo") != "authelia" || a.iamBindings["forgejo"] != "oidc" {
				t.Fatal("Forgejo missing OIDC binding")
			}
			view := a.calculateEnvFor("authelia")
			if view["ANAS_IDENTITY_OIDC_CLIENTS"] != "forgejo" || view["ANAS_IDENTITY_SAML_CLIENTS"] != "" {
				t.Fatal("Authelia received incorrect client list")
			}
			if len(tc.apps) == 2 && (a.iamProviderFor("saml_app") != "llng" || a.iamBindings["saml_app"] != "saml") {
				t.Fatal("SAML consumer missing independent binding")
			}
		})
	}
}
