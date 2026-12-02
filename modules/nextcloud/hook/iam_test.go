// TEST_CASES: PORTAL-T-001
package main

import (
	"strings"
	"testing"
)

func TestApplyNextcloudOIDCBinding(t *testing.T) {
	e := map[string]string{
		"ANAS_IAM_BINDING__NEXTCLOUD__INTERFACE":          "oidc",
		"ANAS_IAM_BINDING__NEXTCLOUD__OIDC_ISSUER_URL":    "https://auth.example/application/o/nextcloud/",
		"ANAS_IAM_BINDING__NEXTCLOUD__OIDC_DISCOVERY_URL": "https://auth.example/application/o/nextcloud/.well-known/openid-configuration",
		"ANAS_IAM_PORTAL_URL":                             "https://auth.example",
		"NEXTCLOUD_OIDC_CLIENT_ID":                        "nextcloud",
		"NEXTCLOUD_OIDC_CLIENT_SECRET":                    "secret",
	}
	if err := applyIAMBinding(e); err != nil {
		t.Fatal(err)
	}
	if got := e["NEXTCLOUD_IAM_PROTOCOL"]; got != "oidc" {
		t.Fatalf("protocol = %q", got)
	}
	if got := e["NEXTCLOUD_OIDC_DISCOVERY_URL"]; got != e["ANAS_IAM_BINDING__NEXTCLOUD__OIDC_DISCOVERY_URL"] {
		t.Fatalf("discovery = %q", got)
	}
	if got := e["NEXTCLOUD_IAM_HOST"]; got != "auth.example" {
		t.Fatalf("IAM host = %q", got)
	}
}

func TestNextcloudRejectsSAMLBinding(t *testing.T) {
	e := map[string]string{"ANAS_IAM_BINDING__NEXTCLOUD__INTERFACE": "saml", "NEXTCLOUD_DOMAIN_FULL": "https://nc.example"}
	if err := publishClientRegistration(e, "APP_nextcloud", &secretStore{values: map[string]string{}}); err == nil {
		t.Fatal("SAML registration was accepted")
	}
	if err := applyIAMBinding(e); err == nil {
		t.Fatal("SAML binding was accepted")
	}
}

func TestNextcloudRegistrationDropsFormerSAMLFields(t *testing.T) {
	e := map[string]string{
		"ANAS_IAM_BINDING__NEXTCLOUD__INTERFACE": "oidc",
		"NEXTCLOUD_DOMAIN_FULL":                  "https://nc.example",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE":     "anasIdentityAnchor",
	}
	stale := []string{"SAML_SLS_URL", "SAML_SLS_BINDINGS", "SP_METADATA_URL", "SP_ENTITY_ID", "ACS_URL", "NAME_ID_FORMAT"}
	for _, suffix := range stale {
		e[iamClientPrefix+suffix] = "stale"
	}
	if err := publishClientRegistration(e, "APP_nextcloud", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range stale {
		if got, ok := e[iamClientPrefix+suffix]; ok {
			t.Errorf("former SAML %s = %q retained", suffix, got)
		}
	}
	if got := e[iamClientPrefix+"INTERFACE"]; got != "oidc" {
		t.Fatalf("interface = %q", got)
	}
}

func TestNativeLogoutReturnIsRegisteredAndProjected(t *testing.T) {
	e := map[string]string{"NEXTCLOUD_DOMAIN_FULL": "https://nc.example.test:9000", "BASE_DOMAIN": "example.test", "NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL": "https://portal.example.test:9000/signed-out?native=1"}
	if err := publishClientRegistration(e, "", &secretStore{values: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if e["NEXTCLOUD_OIDC_POST_LOGOUT_URI"] != e["NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL"] || !strings.Contains(e[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"], e["NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL"]) {
		t.Fatal("native return not registered/projected")
	}
	e["NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL"] = "https://evil.other/signed-out?native=1"
	if err := publishClientRegistration(e, "", &secretStore{values: map[string]string{}}); err == nil {
		t.Fatal("external callback accepted")
	}
}
