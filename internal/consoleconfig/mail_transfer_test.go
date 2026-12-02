// TEST_CASES: MAILMOD-T-116
package consoleconfig

import (
	"fmt"
	"strings"
	"testing"
)

func TestMailTransferServiceGrantPairIsExplicit(t *testing.T) {
	dir := t.TempDir()
	base := fmt.Sprintf("api_version: anas.console-config/v1\nconsole_store: %s/console\nworkspaces: [{id: main, path: %s/workspace}]\n", dir, dir)
	socket := "mail_install_socket: {directory: /run/anas-r068-transfer-test, group_id: 65532}\n"
	service := fmt.Sprintf("service_api:\n  credentials_dir: %s/clients\n  clients:\n    - id: mail-source\n      enabled: true\n      uid: 65532\n      gid: 65532\n      grants: [{permission: mail.address-transfer.issue, workspace: main, resources: [mail]}]\n    - id: portal-target\n      enabled: true\n      uid: 65532\n      gid: 65532\n      grants: [{permission: mail.address-transfer.consume, workspace: main, resources: [mail]}]\n", dir)
	if _, e := Parse([]byte(base + service + socket)); e != nil {
		t.Fatal("separate exact grants rejected", e)
	}
	for _, name := range []string{"old permission is not issuer", "wrong target resource", "wrong workspace", "missing target", "same client"} {
		t.Run(name, func(t *testing.T) {
			v := service
			switch name {
			case "old permission is not issuer":
				v = strings.Replace(v, "mail.address-transfer.issue", "mail.verification.read", 1)
			case "wrong target resource":
				v = strings.ReplaceAll(v, "resources: [mail]", "resources: [user_portal]")
			case "wrong workspace":
				v = strings.ReplaceAll(v, "workspace: main", "workspace: other")
			case "missing target":
				v = strings.Split(v, "    - id: portal-target")[0]
			case "same client":
				v = strings.Replace(v, "portal-target", "mail-source", 1)
			}
			if _, e := Parse([]byte(base + v + socket)); e == nil {
				t.Fatal("ambiguous or missing pair accepted")
			}
		})
	}
	// Parsing does not create a socket; keep the fixture path within the real Unix path limit.
	if _, e := Parse([]byte(base + service + socket)); e != nil {
		t.Fatal("issuer not admitted on existing restricted socket", e)
	}
	v := strings.Replace(service, "gid: 65532", "gid: 65533", 1)
	if _, e := Parse([]byte(base + v + socket)); e == nil {
		t.Fatal("consumer grant incorrectly authorized Mail socket group")
	}
}

func TestMailTransferReverseRegistrationRequiresExactSocketPair(t *testing.T) {
	base := "api_version: anas.console-config/v1\nconsole_store: /var/lib/anas-test/console\nworkspaces: [{id: main, path: /srv/anas-test/workspace}]\n"
	grants := "service_api:\n  credentials_dir: /var/lib/anas-test/clients\n  clients:\n    - id: mail-source\n      enabled: true\n      uid: 65532\n      gid: 65532\n      grants: [{permission: mail.address-transfer.issue, workspace: main, resources: [mail]}, {permission: mail.address-transfer.authority.consume, workspace: main, resources: [mail]}]\n    - id: portal-target\n      enabled: true\n      uid: 65532\n      gid: 65532\n      grants: [{permission: mail.address-transfer.consume, workspace: main, resources: [mail]}, {permission: mail.address-transfer.authority.issue, workspace: main, resources: [mail]}]\n"
	socket := "mail_install_socket: {directory: /run/anas-r068-transfer-test, group_id: 65532}\n"
	for _, tc := range []struct {
		name, yaml string
		ok         bool
	}{
		{"exact reverse pair", base + grants + socket, true},
		{"missing actual socket", base + grants, false},
		{"wrong socket group", base + grants + strings.Replace(socket, "65532", "65533", 1), false},
		{"swapped purpose", base + strings.ReplaceAll(strings.ReplaceAll(grants, "authority.consume", "authority.TEMP"), "authority.issue", "authority.consume") + socket, false},
		{"missing reverse receiver", base + strings.Replace(grants, ", {permission: mail.address-transfer.authority.consume, workspace: main, resources: [mail]}", "", 1) + socket, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := Parse([]byte(tc.yaml))
			if (e == nil) != tc.ok {
				t.Fatalf("parse accepted=%t want=%t", e == nil, tc.ok)
			}
		})
	}
}
