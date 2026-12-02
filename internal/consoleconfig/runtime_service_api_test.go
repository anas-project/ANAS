package consoleconfig

import (
	"strings"
	"testing"
)

// TEST_CASES: GPD-T-006
func TestRuntimeInstanceServiceGrantUsesExactRegisteredScope(t *testing.T) {
	const source = `api_version: anas.console-config/v1
console_store: /var/lib/anas/console
workspaces: [{id: main, path: /srv/anas/main}]
service_api:
  credentials_dir: /var/lib/anas/service-clients
  clients:
    - id: downloads
      enabled: true
      uid: 1000
      gid: 1000
      grants:
        - permission: runtime.instances.control
          workspace: main
          resources: [gopeed]
`
	c, err := Parse([]byte(source))
	if err != nil || c.ServiceAPI == nil || c.ServiceAPI.Clients[0].Grants[0].Permission != "runtime.instances.control" {
		t.Fatal("existing instance API cannot be granted", err)
	}
	for _, change := range [][2]string{{"runtime.instances.control", "runtime.instances.create"}, {"runtime.instances.control", "runtime.limits.prepare"}, {"runtime.instances.control", "docker.exec"}, {"workspace: main", "workspace: other"}, {"resources: [gopeed]", "resources: ['*']"}, {"credentials_dir: /var/lib/anas/service-clients", "credentials_dir: /srv/anas/main/clients"}} {
		if _, err := Parse([]byte(strings.Replace(source, change[0], change[1], 1))); err == nil {
			t.Fatalf("unsupported grant accepted: %s", change[1])
		}
	}
}
