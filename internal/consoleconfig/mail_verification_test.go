// TEST_CASES: MAILMOD-T-111
package consoleconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mailVerificationConfigFixture = `api_version: anas.console-config/v1
mode: loopback
port: 18445
console_store: /var/lib/anas/console
workspaces: [{id: main, path: /srv/anas/work}]
service_api:
  credentials_dir: /var/lib/anas/clients
  clients:
    - id: mail
      enabled: true
      uid: 65532
      gid: 65532
      grants:
        - permission: mail.verification.read
          workspace: main
          resources: [mail]
mail_install_socket:
  directory: /run/anas/mail-install
  group_id: 65532
tls:
  temporary:
    certificate: /var/lib/anas/tls/temp-console.crt
    private_key: /var/lib/anas/tls/temp-console.key
    dns_names: [console.test]
`

func TestMailVerificationGrantConfigAndSocketBoundaries(t *testing.T) {
	config, err := Parse([]byte(mailVerificationConfigFixture))
	if err != nil {
		t.Fatal("normal scoped verification configuration rejected", err)
	}
	grant := config.ServiceAPI.Clients[0].Grants[0]
	if grant.Permission != "mail.verification.read" || grant.Workspace != "main" || len(grant.Resources) != 1 || grant.Resources[0] != "mail" {
		t.Fatal("normal parsing changed the exact grant")
	}
	withoutSocket := strings.Replace(mailVerificationConfigFixture, "mail_install_socket:\n  directory: /run/anas/mail-install\n  group_id: 65532\n", "", 1)
	if _, err := Parse([]byte(withoutSocket)); err != nil {
		t.Fatal("normal TLS service configuration rejected", err)
	}
	for _, tc := range []struct{ name, old, replacement string }{
		{"other resource", "resources: [mail]", "resources: [other]"},
		{"multiple resources", "resources: [mail]", "resources: [mail, other]"},
		{"wildcard resource", "resources: [mail]", "resources: ['*']"},
		{"other workspace", "workspace: main", "workspace: other"},
		{"wrong group", "group_id: 65532", "group_id: 65533"},
		{"root group", "group_id: 65532", "group_id: 0"},
		{"disabled client", "enabled: true", "enabled: false"},
		{"unsupported write", "permission: mail.verification.read", "permission: mail.verification.write"},
		{"workspace socket", "/run/anas/mail-install", "/srv/anas/work/socket"},
		{"credentials socket", "/run/anas/mail-install", "/var/lib/anas/clients/socket"},
		{"TLS key in socket", "/var/lib/anas/tls/temp-console.key", "/run/anas/mail-install/temp-console.key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(mailVerificationConfigFixture, tc.old, tc.replacement, 1)
			if _, err := Parse([]byte(source)); err == nil {
				t.Fatal("unsafe verification grant configuration accepted")
			}
		})
	}
}

func TestMailVerificationGrantKeepsResolvedPrivateIsolation(t *testing.T) {
	root := t.TempDir()
	workspace, socket := filepath.Join(root, "workspace"), filepath.Join(root, "socket")
	for _, dir := range []string{workspace, socket} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	config, err := Parse([]byte(mailVerificationConfigFixture))
	if err != nil {
		t.Fatal(err)
	}
	config.ConsoleStore = filepath.Join(root, "console")
	config.Workspaces[0].Path = workspace
	config.ServiceAPI.Directory = filepath.Join(root, "clients")
	config.MailInstallSocket.Directory = socket
	config.TLS.Temporary.Certificate = filepath.Join(root, "tls", "temp-console.crt")
	config.TLS.Temporary.PrivateKey = filepath.Join(root, "tls", "temp-console.key")
	if err := validateResolvedStorageBoundary(config); err != nil {
		t.Fatal("isolated verification configuration rejected", err)
	}
	state := filepath.Join(root, "mail-installations")
	if err := os.Symlink(workspace, state); err != nil {
		t.Fatal(err)
	}
	if err := validateResolvedStorageBoundary(config); err == nil {
		t.Fatal("verification grant bypassed resolved Mail private-state boundary")
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(socket, alias); err != nil {
		t.Fatal(err)
	}
	config.TLS.Temporary.PrivateKey = filepath.Join(alias, "temp-console.key")
	if err := validateResolvedStorageBoundary(config); err == nil {
		t.Fatal("resolved TLS private key exposed through the restricted socket mount")
	}
}
