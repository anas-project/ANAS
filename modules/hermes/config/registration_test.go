package config

import (
	"strings"
	"testing"
)

func TestOneClientForGatewayAndDashboard(t *testing.T) {
	env := map[string]string{"HERMES_DOMAIN_PREFIX": "agent", "BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "18447", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins"}
	got, err := Registration(env)
	if err != nil {
		t.Fatal(err)
	}
	const origin = "https://agent.fixture.test:18447"
	const prefix = "ANAS_IAM_CLIENT__HERMES__"
	count := 0
	for key := range got {
		if strings.HasSuffix(key, "__CLIENT_ID") {
			count++
		}
		if strings.Contains(key, "SECRET") {
			t.Fatal("unexpected shared secret")
		}
	}
	if count != 1 || got[prefix+"PUBLIC_CLIENT"] != "true" || got[prefix+"CLIENT_ID"] != "anas-hermes" || got[prefix+"REDIRECT_URIS"] != origin+"/oidc/callback,"+origin+"/auth/callback" || got[prefix+"OIDC_LOGOUT_URI"] != origin+"/oidc/backchannel-logout" || got[prefix+"ALLOW_GROUPS"] != "APP_hermes,APP_all,Admins" || got[prefix+"ATTRIBUTES"] != "sub:anasIdentityAnchor:1" {
		t.Fatal("registration mismatch")
	}
	for k, v := range map[string]string{"BASE_DOMAIN": "elsewhere/", "HERMES_DOMAIN_PREFIX": "a,b", "TRAEFIK_BASE_PORT": "65536", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins,everyone"} {
		old := env[k]
		env[k] = v
		if _, err = Registration(env); err == nil {
			t.Fatal("accepted invalid", k)
		}
		env[k] = old
	}
}

func TestFreezeDashboardIdentity(t *testing.T) {
	const prefix = "ANAS_IAM_BINDING__HERMES__"
	env := map[string]string{"HERMES_DOMAIN_PREFIX": "agent", "BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins", prefix + "INTERFACE": "oidc", prefix + "OIDC_CAEP_EVENTS": "session-revoked", prefix + "OIDC_ISSUER_URL": "https://auth.fixture.test/"}
	build := func() error {
		u, err := InstanceTemplate(env, "example.test/dashboard:1", 1<<30, 500, 2, 60)
		if err == nil && (u.OIDC.ClientID != "anas-hermes" || u.OIDC.PublicURL != "https://agent.fixture.test" || u.OIDC.Issuer != "https://auth.fixture.test/" || u.DefaultPolicy != "always" || u.HealthPath != "/api/health") {
			t.Fatal("binding mismatch")
		}
		return err
	}
	if err := build(); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"OIDC_ISSUER_URL", "INTERFACE", "OIDC_CAEP_EVENTS"} {
		old := env[prefix+k]
		delete(env, prefix+k)
		if build() == nil {
			t.Fatal("accepted missing binding", k)
		}
		env[prefix+k] = old
	}
}
