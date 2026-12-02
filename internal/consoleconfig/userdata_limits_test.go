package consoleconfig

import (
	"strings"
	"testing"
)

func TestUserdataLimitGrantsAreScopedToUserdata(t *testing.T) {
	fixture := strings.NewReplacer("id: mail", "id: user-portal", "        - permission: mail.verification.read\n          workspace: main\n          resources: [mail]\n",
		"        - permission: userdata.limits.read\n          workspace: main\n          resources: [userdata]\n        - permission: userdata.limits.write\n          workspace: main\n          resources: [userdata]\n",
		"mail_install_socket:\n  directory: /run/anas/mail-install\n  group_id: 65532\n", "").Replace(mailVerificationConfigFixture)
	config, err := Parse([]byte(fixture))
	if err != nil {
		t.Fatal("userdata limit grants rejected", err)
	}
	if grants := config.ServiceAPI.Clients[0].Grants; len(grants) != 2 || grants[1].Permission != "userdata.limits.write" {
		t.Fatal("grants changed while parsing", grants)
	}
	for _, bad := range []string{"resources: [mail]", "resources: [userdata, mail]", "resources: ['*']"} {
		if _, err := Parse([]byte(strings.Replace(fixture, "resources: [userdata]", bad, 1))); err == nil {
			t.Fatal("userdata grant accepted with", bad)
		}
	}
}
