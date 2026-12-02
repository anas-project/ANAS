// TEST_CASES: PORTAL-T-001
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTrustedOIDCRoleUsesManagedGroupNotUserProperties(t *testing.T) {
	e := casdoorTestEnv()
	e["SAMBA_DC_ADMIN_GROUP_NAME"] = "DirectoryAdmins"
	e["ANAS_IAM_CLIENT__NEXTCLOUD__ATTRIBUTES"] = "anas_role:anasRole:1"
	app, err := oidcApplication(e, "nextcloud")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(app)
	if !strings.Contains(string(data), "ANASRole.DirectoryAdmins") || strings.Contains(string(data), "Properties.anasRole") {
		t.Fatalf("untrusted role mapping: %s", data)
	}
}

func casdoorTestEnv() map[string]string {
	return map[string]string{
		"CASDOOR_DOMAIN_FULL":                                   "https://auth.example:443",
		"CASDOOR_PORTAL_CLIENT_ID":                              "portal-id",
		"CASDOOR_PORTAL_CLIENT_SECRET":                          "portal-secret",
		"CASDOOR_LOCAL_ADMIN__BREAK_GLASS_USERNAME":             "admin_casdoor",
		"CASDOOR_SIGNING_CERT":                                  "certificate",
		"CASDOOR_SIGNING_MATERIAL":                              "managed-material",
		"CASDOOR_LDAP_HOST":                                     "samba_dc",
		"CASDOOR_LDAP_PORT":                                     "636",
		"CASDOOR_LDAP_BIND_DN":                                  "CN=svc,OU=Service Accounts,DC=example,DC=com",
		"CASDOOR_LDAP_BIND_PASSWORD":                            "ldap-secret",
		"CASDOOR_LDAP_BASE_DN":                                  "OU=Users,DC=example,DC=com",
		"CASDOOR_LDAP_FILTER":                                   "(&(objectClass=user)(anchor=*))",
		"CASDOOR_LDAP_AUTO_SYNC_MINUTES":                        "5",
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE":                    "anasIdentityAnchor",
		"ANAS_IDENTITY_OIDC_CLIENTS":                            "nextcloud",
		"ANAS_IDENTITY_SAML_CLIENTS":                            "paperless",
		"ANAS_IAM_BINDING__NEXTCLOUD__INTERFACE":                "oidc",
		"ANAS_IAM_BINDING__PAPERLESS__INTERFACE":                "saml",
		"ANAS_IAM_CLIENT__NEXTCLOUD__CLIENT_ID":                 "nextcloud-id",
		"ANAS_IAM_CLIENT__NEXTCLOUD__CLIENT_SECRET":             "nextcloud-secret",
		"ANAS_IAM_CLIENT__NEXTCLOUD__REDIRECT_URIS":             "https://cloud.example/callback",
		"ANAS_IAM_CLIENT__NEXTCLOUD__POST_LOGOUT_REDIRECT_URIS": "https://cloud.example",
		"ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_URI":           "https://cloud.example/backchannel",
		"ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_METHODS":       "backchannel",
		"ANAS_IAM_CLIENT__NEXTCLOUD__ATTRIBUTES":                "name:displayName:1,preferred_username:sAMAccountName:1,email:mail:1,anchor:anasIdentityAnchor:1,groups:groups:0",
		"ANAS_IAM_CLIENT__NEXTCLOUD__ALLOW_GROUPS":              "APP_nextcloud",
		"ANAS_IAM_CLIENT__PAPERLESS__SP_ENTITY_ID":              "https://paper.example/metadata",
		"ANAS_IAM_CLIENT__PAPERLESS__ACS_URL":                   "https://paper.example/acs",
		"ANAS_IAM_CLIENT__PAPERLESS__ATTRIBUTES":                "uid:sAMAccountName:1,email:mail:1,anchor:anasIdentityAnchor:1,groups:groups:0",
		"ANAS_IAM_CLIENT__PAPERLESS__ALLOW_GROUPS":              "APP_paperless",
	}
}

func TestPublishIAMEndpointsDoesNotInventSAMLLogout(t *testing.T) {
	e := casdoorTestEnv()
	e["ANAS_IAM_BINDING__PAPERLESS__OIDC_SELF_ACCOUNT_API_SCHEMA"] = "stale-schema"
	if err := publishIAMEndpoints(e); err != nil {
		t.Fatal(err)
	}
	if got, want := e["ANAS_IAM_BINDING__NEXTCLOUD__OIDC_DISCOVERY_URL"], "https://auth.example:443/.well-known/openid-configuration"; got != want {
		t.Fatalf("OIDC discovery = %q, want %q", got, want)
	}
	if got, want := e["ANAS_IAM_BINDING__PAPERLESS__SAML_METADATA_URL"], "https://auth.example:443/api/saml/metadata?application=admin/app-anas-paperless"; got != want {
		t.Fatalf("SAML metadata = %q, want %q", got, want)
	}
	if got := e["ANAS_IAM_BINDING__PAPERLESS__SAML_SLO_URL"]; got != "" {
		t.Fatalf("unexpected SAML SLO endpoint %q", got)
	}
	if e["ANAS_IAM_BINDING__NEXTCLOUD__OIDC_SELF_ACCOUNT_API_SCHEMA"] != "casdoor-account/v1" || e["ANAS_IAM_BINDING__PAPERLESS__OIDC_SELF_ACCOUNT_API_SCHEMA"] != "" {
		t.Fatal("self-account API schema missing or retained across a protocol switch")
	}
	if got := e["ANAS_IAM_BINDING__NEXTCLOUD__OIDC_END_SESSION_URL"]; got != "https://auth.example:443/api/logout" {
		t.Fatal("missing native end-session metadata", got)
	}
	if e["ANAS_IAM_BINDING__PAPERLESS__OIDC_END_SESSION_URL"] != "" {
		t.Fatal("OIDC endpoint leaked into SAML")
	}

}

func TestRenderInitDataRegistersDirectoryAndClients(t *testing.T) {
	rendered, err := renderInitData(casdoorTestEnv())
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(rendered, passwordPlaceholder); count != 1 {
		t.Fatalf("password placeholder count = %d", count)
	}
	var doc struct {
		Organizations []map[string]any `json:"organizations"`
		Applications  []map[string]any `json:"applications"`
		LDPs          []map[string]any `json:"ldaps"`
		Users         []map[string]any `json:"users"`
		Groups        []map[string]any `json:"groups"`
		Roles         []map[string]any `json:"roles"`
		Permissions   []map[string]any `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(rendered), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Applications) != 4 {
		t.Fatalf("applications = %d, want 4", len(doc.Applications))
	}
	if len(doc.Organizations) != 2 || doc.Organizations[0]["name"] != "built-in" || doc.Organizations[0]["hasPrivilegeConsent"] != true || doc.Organizations[0]["defaultApplication"] != "app-built-in" {
		t.Fatalf("built-in organization does not consent to the managed recovery administrator: %#v", doc.Organizations)
	}
	if doc.Organizations[1]["name"] != "anas" || doc.Organizations[1]["defaultApplication"] != "app-anas-directory" {
		t.Fatalf("ANAS organization does not select the managed directory application: %#v", doc.Organizations[1])
	}
	byName := map[string]map[string]any{}
	for _, app := range doc.Applications {
		byName[app["name"].(string)] = app
	}
	if directory := byName["app-anas-directory"]; directory["organization"] != "anas" || directory["enableSignUp"] != false {
		t.Fatalf("managed directory application = %#v", directory)
	}
	oidc := byName["app-anas-nextcloud"]
	if oidc["type"] != "OIDC" || oidc["clientId"] != "nextcloud-id" || oidc["backchannelLogoutUri"] != "https://cloud.example/backchannel" {
		t.Fatalf("OIDC application = %#v", oidc)
	}
	if oidc["expireInHours"] != float64(accessTokenExpireInHours) || oidc["refreshExpireInHours"] != float64(refreshTokenExpireInHours) {
		t.Fatalf("OIDC token lifetime = %#v", oidc)
	}
	if oidc["tokenFormat"] != "JWT-Custom" || oidc["tokenSigningMethod"] != "RS256" {
		t.Fatalf("OIDC token format = %#v", oidc)
	}
	tokenAttributes, ok := oidc["tokenAttributes"].([]any)
	if !ok || len(tokenAttributes) != 5 {
		t.Fatalf("OIDC token attributes = %#v", oidc["tokenAttributes"])
	}
	assertTokenAttribute(t, tokenAttributes, "anchor", "ExternalId", "String")
	assertTokenAttribute(t, tokenAttributes, "groups", "Roles", "Array")
	saml := byName["app-anas-paperless"]
	if saml["type"] != "SAML" || saml["samlReplyUrl"] != "https://paper.example/acs" {
		t.Fatalf("SAML application = %#v", saml)
	}
	assertSAMLAttribute(t, saml["samlAttributes"], "anchor", "$user.externalId")
	assertSAMLAttribute(t, saml["samlAttributes"], "groups", "$user.roles")
	if saml["backchannelLogoutUri"] != "" {
		t.Fatalf("SAML application retained stale back-channel logout URI: %#v", saml)
	}
	if len(doc.LDPs) != 1 || doc.LDPs[0]["host"] != "samba_dc" || doc.LDPs[0]["enableSsl"] != true {
		t.Fatalf("LDAP configuration = %#v", doc.LDPs)
	}
	customAttributes, ok := doc.LDPs[0]["customAttributes"].(map[string]any)
	if !ok || customAttributes["anasIdentityAnchor"] != "anasIdentityAnchor" || customAttributes["distinguishedName"] != "distinguishedName" || customAttributes["pwdLastSet"] != "pwdLastSet" {
		t.Fatalf("LDAP custom attributes = %#v", doc.LDPs[0]["customAttributes"])
	}
	if len(doc.Users) != 1 || doc.Users[0]["name"] != "admin_casdoor" {
		t.Fatalf("managed recovery user = %#v", doc.Users)
	}
	if len(doc.Groups) != 2 || len(doc.Roles) != 2 || len(doc.Permissions) != 2 {
		t.Fatalf("managed IAM access objects groups=%#v roles=%#v permissions=%#v", doc.Groups, doc.Roles, doc.Permissions)
	}
	permissionGroups, ok := doc.Permissions[0]["groups"].([]any)
	if !ok || len(permissionGroups) != 1 || permissionGroups[0] != "anas/APP_nextcloud" {
		t.Fatalf("OIDC application permission groups = %#v", doc.Permissions[0])
	}
}

func assertTokenAttribute(t *testing.T, attributes []any, name, value, typeName string) {
	t.Helper()
	for _, raw := range attributes {
		attribute := raw.(map[string]any)
		if attribute["name"] == name {
			if attribute["category"] != "Existing Field" || attribute["value"] != value || attribute["type"] != typeName {
				t.Fatalf("OIDC token attribute %s = %#v", name, attribute)
			}
			return
		}
	}
	t.Fatalf("OIDC token attribute %s not found in %#v", name, attributes)
}

func assertSAMLAttribute(t *testing.T, raw any, name, value string) {
	t.Helper()
	attributes, ok := raw.([]any)
	if !ok {
		t.Fatalf("SAML attributes = %#v", raw)
	}
	for _, item := range attributes {
		attribute := item.(map[string]any)
		if attribute["name"] == name {
			if attribute["value"] != value {
				t.Fatalf("SAML attribute %s = %#v", name, attribute)
			}
			return
		}
	}
	t.Fatalf("SAML attribute %s not found in %#v", name, attributes)
}

func TestRemovedOIDCLogoutDeclarationClearsImportedURI(t *testing.T) {
	e := casdoorTestEnv()
	delete(e, "ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_URI")
	delete(e, "ANAS_IAM_CLIENT__NEXTCLOUD__OIDC_LOGOUT_METHODS")
	application, err := oidcApplication(e, "nextcloud")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := application["backchannelLogoutUri"]; !ok || got != "" {
		t.Fatalf("backchannelLogoutUri = %#v (present %v), want explicit empty value", got, ok)
	}
}

func TestOIDCManagedGroupsClaimIsAlwaysPublished(t *testing.T) {
	attributes := oidcTokenAttributes(
		"preferred_username:sAMAccountName:1", "anasIdentityAnchor")
	assertTokenAttribute(t, attributes, "groups", "Roles", "Array")
}

func TestClaimGroupsCreateRolesWithoutApplicationAdmission(t *testing.T) {
	e := casdoorTestEnv()
	e["ANAS_IAM_CLIENT__NEXTCLOUD__CLAIM_GROUPS"] = `["Release Reviewers"]`
	body, err := renderInitData(e)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string][]map[string]any
	if err := json.Unmarshal([]byte(body), &document); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, role := range document["roles"] {
		found = found || role["name"] == "Release Reviewers"
	}
	if !found {
		t.Fatal("claim-only directory group has no role projection")
	}
	for _, permission := range document["permissions"] {
		for _, group := range permission["groups"].([]any) {
			if group == "anas/Release Reviewers" {
				t.Fatal("claim-only group received application admission")
			}
		}
	}
	for _, invalid := range []string{`null`, `"group"`, `[1]`, `[""]`, `["a,b"]`, `["a/b"]`} {
		e["ANAS_IAM_CLIENT__NEXTCLOUD__CLAIM_GROUPS"] = invalid
		if _, err := renderInitData(e); err == nil {
			t.Fatalf("invalid claim groups accepted: %s", invalid)
		}
	}
}

func TestSAMLManagedGroupsAttributeIsAlwaysPublished(t *testing.T) {
	attributes := samlAttributes(
		"preferred_username:sAMAccountName:1", "anasIdentityAnchor")
	assertSAMLAttribute(t, attributes, "groups", "$user.roles")
}

func TestSAMLDirectoryAttributesUsePatchedTemplates(t *testing.T) {
	attributes := samlAttributes(
		"name:displayName:1,anchor:anasIdentityAnchor:1", "anasIdentityAnchor")
	assertSAMLAttribute(t, attributes, "name", "$user.displayName")
	assertSAMLAttribute(t, attributes, "anchor", "$user.externalId")
}

func TestOIDCClientCredentialsAreRequired(t *testing.T) {
	e := casdoorTestEnv()
	delete(e, "ANAS_IAM_CLIENT__NEXTCLOUD__CLIENT_SECRET")
	if _, err := renderInitData(e); err == nil || !strings.Contains(err.Error(), "did not publish credentials") {
		t.Fatalf("error = %v", err)
	}
}

func TestOptionalCAEPRegistrationRequiresVerifiedSubjectWideReceiver(t *testing.T) {
	e := casdoorTestEnv()
	p := "ANAS_IAM_CLIENT__NEXTCLOUD__"
	e[p+"OIDC_CAEP_EVENTS"] = "session-revoked"
	e[p+"OIDC_LOGOUT_SESSION_REQUIRED"] = "false"
	e[p+"ATTRIBUTES"] = "sub:" + e["SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"] + ":1,anas_role:anasRole:1"
	app, err := oidcApplication(e, "nextcloud")
	if err != nil {
		t.Fatal(err)
	}
	if app["anasPolicyRevocation"] != true || app["tags"] != nil {
		t.Fatal(app)
	}
	for _, key := range []string{"OIDC_LOGOUT_URI", "OIDC_LOGOUT_METHODS", "OIDC_LOGOUT_SESSION_REQUIRED", "ATTRIBUTES"} {
		saved := e[p+key]
		e[p+key] = ""
		if _, err := oidcApplication(e, "nextcloud"); err == nil {
			t.Fatalf("accepted missing %s", key)
		}
		e[p+key] = saved
	}
	e[p+"OIDC_CAEP_EVENTS"] = "unknown"
	if _, err := oidcApplication(e, "nextcloud"); err == nil {
		t.Fatal("unknown event accepted")
	}
}

func TestPublicClientAndNativeReauthenticationApplication(t *testing.T) {
	e := map[string]string{"ANAS_IAM_CLIENT__TEST__CLIENT_ID": "public-test", "ANAS_IAM_CLIENT__TEST__PUBLIC_CLIENT": "true", "ANAS_IAM_CLIENT__TEST__REDIRECT_URIS": "https://portal.example.net/oidc/callback", "ANAS_IAM_CLIENT__TEST__REAUTHENTICATION_CLIENT_ID": "public-test-reauth", "ANAS_IAM_CLIENT__TEST__REAUTHENTICATION_REDIRECT_URI": "https://portal.example.net/oidc/reauth-callback"}
	app, err := oidcApplication(e, "test")
	if err != nil {
		t.Fatal(err)
	}
	if app["clientSecret"] != "" {
		t.Fatal("public client owns an API secret")
	}
	if app["enableAutoSignin"] != true || app["enableSigninSession"] != true {
		t.Fatal("ordinary OIDC client must reuse the existing IAM session automatically")
	}
	reauth, err := oidcReauthenticationApplication(e, "test")
	if err != nil {
		t.Fatal(err)
	}
	if reauth["clientId"] != "public-test-reauth" || reauth["enableAutoSignin"] != false || reauth["enableSigninSession"] != false {
		t.Fatal("native reauthentication configuration incorrect")
	}
	e["ANAS_IAM_CLIENT__TEST__PUBLIC_CLIENT"] = "false"
	if _, err := oidcApplication(e, "test"); err == nil {
		t.Fatal("confidential client accepted without secret")
	}
}

func TestOIDCSessionReuseWithoutReauthenticationClient(t *testing.T) {
	e := map[string]string{"ANAS_IAM_CLIENT__MAIL__CLIENT_ID": "anas-mail", "ANAS_IAM_CLIENT__MAIL__PUBLIC_CLIENT": "true", "ANAS_IAM_CLIENT__MAIL__REDIRECT_URIS": "https://mail.example.test/oidc/callback"}
	e["ANAS_IAM_CLIENT__MAIL__OIDC_LOGOUT_URI"] = "https://mail.example.test/oidc/backchannel-logout"
	e["ANAS_IAM_CLIENT__MAIL__OIDC_LOGOUT_METHODS"] = "backchannel"
	e["ANAS_IAM_CLIENT__MAIL__OIDC_LOGOUT_SESSION_REQUIRED"] = "true"
	app, err := oidcApplication(e, "mail")
	if err != nil {
		t.Fatal(err)
	}
	if app["enableAutoSignin"] != true || app["enableSigninSession"] != true {
		t.Fatal("a separate reauthentication client must not be required for ordinary SSO")
	}
	if app["backchannelLogoutUri"] != e["ANAS_IAM_CLIENT__MAIL__OIDC_LOGOUT_URI"] || app["anasPolicyRevocation"] != false {
		t.Fatal("session-bound Mail registration changed its backchannel or policy scope")
	}
	if app["disableSignin"] != false || app["enablePassword"] != true {
		t.Fatal("first login must still require normal IAM authentication")
	}
}
