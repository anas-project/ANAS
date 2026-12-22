package runner

// TEST_CASES: GPD-T-027
import (
	"path/filepath"
	"testing"
)

// Read the real manifest rather than recreating its consumes list in a Hook
// fixture. A direct handle(request) test cannot detect Core dropping an input.
func TestGopeedModuleClaimsRequiredRuntimeInputs(t *testing.T) {
	mod, err := loadModuleManifest(filepath.Join(repoRoot(t), "modules", "gopeed"), "gopeed")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{reg: map[string]Module{"gopeed": mod}, env: map[string]string{}, envOwner: map[string]string{}}
	for _, key := range []string{"ANAS_DEPLOYMENT_ID", "ANAS_TLS_CERTS_DIR", "ANAS_TLS_TRUST_BUNDLE_NAME", "ANAS_IAM_BINDING__GOPEED__OIDC_CAEP_EVENTS", "ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL", "SAMBA_DC_APP_FILTER", "SAMBA_DC_ADMIN_GROUP_NAME", "TRAEFIK_BASE_PORT"} {
		a.env[key], a.envOwner[key] = "required-fixed-value", runnerScope
	}
	a.env["ANAS_UNRELATED_PRIVATE_INPUT"], a.envOwner["ANAS_UNRELATED_PRIVATE_INPUT"] = "must-not-cross", runnerScope
	scoped := a.scopedEnv("gopeed")
	for key := range a.env {
		if key == "ANAS_UNRELATED_PRIVATE_INPUT" || key == "SAMBA_DC_APP_FILTER" {
			if _, exists := scoped[key]; exists {
				t.Fatal("unrelated runner input crossed Module boundary")
			}
			continue
		}
		if scoped[key] != a.env[key] {
			t.Errorf("formal Gopeed manifest does not consume required runtime input %s", key)
		}
	}
}

func TestGopeedRequiresApplicationGroup(t *testing.T) {
	mod, err := loadModuleManifest(filepath.Join(repoRoot(t), "modules", "gopeed"), "gopeed")
	if err != nil {
		t.Fatal(err)
	}
	if !mod.IdentityRequireAppGroup || !mod.IdentityAppGroup {
		t.Fatal("Gopeed must require APP_gopeed")
	}
	for _, group := range []string{"", "APP_all", "APP_gopeed,Domain Admins", "APP_gopeed", "APP_gopeed,APP_all,Domain Admins", "APP_gopeed,APP_all", "APP_gopeed,APP_all,Admins"} {
		a := &app{reg: map[string]Module{"gopeed": mod}, iamBindings: map[string]string{"gopeed": interfaceOIDC}, iamProviders: map[string]string{interfaceOIDC: "llng"}, env: map[string]string{"ANAS_IAM_CLIENT__GOPEED__ALLOW_GROUPS": group, "SAMBA_DC_ADMIN_GROUP_NAME": "Admins"}}
		if err := a.validateIAMClientRegistrations(); (err == nil) != (group == "APP_gopeed,APP_all,Admins") {
			t.Errorf("groups=%q err=%v", group, err)
		}
	}
}
