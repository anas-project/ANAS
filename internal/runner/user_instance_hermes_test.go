package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/modules/hermes/config"
)

func TestHermesInstanceManifest(t *testing.T) {
	root := filepath.Join("..", "..", "modules", "hermes")
	m, e := loadModuleManifest(root, "hermes")
	if e != nil {
		t.Fatal(e)
	}
	u, e := config.InstanceTemplate(map[string]string{
		"HERMES_DOMAIN_PREFIX": "agent", "BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
		"ANAS_IAM_BINDING__HERMES__INTERFACE": "oidc", "ANAS_IAM_BINDING__HERMES__OIDC_CAEP_EVENTS": "session-revoked", "ANAS_IAM_BINDING__HERMES__OIDC_ISSUER_URL": "https://auth.fixture.test/",
	}, "example.test/dashboard:1", 1<<30, 500, 2, 60)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	b, e := json.Marshal(u)
	if e != nil || os.WriteFile(filepath.Join(dir, m.UserInstanceFile), b, 0600) != nil {
		t.Fatal("template")
	}
	m.UserInstance, e = readInstanceTemplate(m, dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = validateInstanceController(m, root); e != nil {
		t.Fatal(e)
	}
}

func TestHermesRequiresApplicationAuthority(t *testing.T) {
	u := dashboardTestTemplate()
	m := deployment.Manifest{APIVersion: deployment.UserInstanceManifestAPIVersion, Modules: map[string]deployment.Module{"hermes": {RuntimeType: "compose", UserInstance: u}}}
	if deployment.ValidateFileAccessManifest(&m) == nil {
		t.Fatal("absent authority accepted")
	}
	m.Bindings = map[string]map[string]string{"hermes": {fileaccess.Contract: "samba_fs", fileaccess.Contract + ".interface": fileaccess.Interface}}
	ops := map[string]deployment.ProviderOperation{}
	m.Modules["samba_fs"] = deployment.Module{Providers: []deployment.ContractProvider{{Name: fileaccess.Contract, Interface: fileaccess.Interface, Version: fileaccess.Version, Operations: ops}}}
	if deployment.ValidateFileAccessManifest(&m) == nil {
		t.Fatal("absent identity operation accepted")
	}
	ops["inspect_application"] = deployment.ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"provider", "inspect-application"}}
	if err := deployment.ValidateFileAccessManifest(&m); err != nil {
		t.Fatal(err)
	}
}
