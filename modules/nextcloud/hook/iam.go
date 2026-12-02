package main

import (
	"fmt"
	"net/url"
	"strings"
)

// Generic IAM contract implementation for Nextcloud's OIDC client.
//
// Nextcloud publishes a registration request in the generic namespace and
// reads back only its own binding, so it works against any IAM that satisfies
// the contract. OIDC is the only supported protocol; SAML was removed because
// every IAM provider serves OIDC.

const (
	iamClientPrefix  = "ANAS_IAM_CLIENT__NEXTCLOUD__"
	iamBindingPrefix = "ANAS_IAM_BINDING__NEXTCLOUD__"
)

// publishClientRegistration describes this service provider to whichever IAM
// the deployment selected.
func publishClientRegistration(e map[string]string, allowGroups string, secrets *secretStore) error {
	protocol := defaultValue(defaultValue(e[iamBindingPrefix+"INTERFACE"], e["NEXTCLOUD_IAM_PROTOCOL"]), "oidc")
	returnURL := e["NEXTCLOUD_BROWSER_LOGOUT_RETURN_URL"]
	if returnURL != "" {
		u, err := url.Parse(returnURL)
		if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), "."+e["BASE_DOMAIN"]) || u.Path != "/signed-out" || u.RawQuery != "native=1" || u.Fragment != "" || protocol != "oidc" {
			return fmt.Errorf("browser logout return URL requires OIDC and the same-site HTTPS portal /signed-out?native=1 callback")
		}
	}
	// calculate may be applied repeatedly to the same environment during a
	// domain migration, or to an environment left by a former SAML deployment.
	// Rebuild the registration so the provider never sees stale endpoints.
	for _, suffix := range []string{
		"CLIENT_ID", "CLIENT_SECRET", "REDIRECT_URIS", "POST_LOGOUT_REDIRECT_URIS",
		"OIDC_LOGOUT_URI", "OIDC_LOGOUT_METHODS", "OIDC_LOGOUT_SESSION_REQUIRED", "SCOPES",
		"SP_METADATA_URL", "SP_ENTITY_ID", "ACS_URL", "NAME_ID_FORMAT", "SAML_SLS_URL", "SAML_SLS_BINDINGS",
	} {
		delete(e, iamClientPrefix+suffix)
	}
	e[iamClientPrefix+"INTERFACE"] = protocol
	e[iamClientPrefix+"ATTRIBUTES"] = "name:displayName:1,preferred_username:sAMAccountName:1,email:mail:1," + e["SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"] + ":" + e["SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"] + ":1"
	e[iamClientPrefix+"ALLOW_GROUPS"] = allowGroups
	e[iamClientPrefix+"DOMAIN"] = e["NEXTCLOUD_DOMAIN"]
	switch protocol {
	case "oidc":
		secret, err := secrets.Ensure("NEXTCLOUD_OIDC_CLIENT_SECRET", func() (string, error) { return randomHexErr(32) })
		if err != nil {
			return err
		}
		e["NEXTCLOUD_OIDC_CLIENT_ID"] = "nextcloud"
		e["NEXTCLOUD_OIDC_CLIENT_SECRET"] = secret
		e["NEXTCLOUD_OIDC_SCOPES"] = "openid email profile"
		e[iamClientPrefix+"CLIENT_ID"] = e["NEXTCLOUD_OIDC_CLIENT_ID"]
		e[iamClientPrefix+"CLIENT_SECRET"] = secret
		e[iamClientPrefix+"REDIRECT_URIS"] = e["NEXTCLOUD_DOMAIN_FULL"] + "/apps/user_oidc/code"
		e["NEXTCLOUD_OIDC_POST_LOGOUT_URI"] = defaultValue(returnURL, e["NEXTCLOUD_DOMAIN_FULL"])
		e[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"] = e["NEXTCLOUD_DOMAIN_FULL"]
		e[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"] += "," + e["NEXTCLOUD_DOMAIN_FULL"] + "/apps/anas_oidc_logout/complete"
		e[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"] += "," + e["NEXTCLOUD_DOMAIN_FULL"] + "/index.php/apps/anas_oidc_logout/complete"
		if returnURL != "" {
			e[iamClientPrefix+"POST_LOGOUT_REDIRECT_URIS"] += "," + returnURL
		}
		e[iamClientPrefix+"OIDC_LOGOUT_URI"] = e["NEXTCLOUD_DOMAIN_FULL"] + "/index.php/apps/user_oidc/backchannel-logout/anas"
		e[iamClientPrefix+"OIDC_LOGOUT_METHODS"] = "backchannel"
		e[iamClientPrefix+"OIDC_LOGOUT_SESSION_REQUIRED"] = "true"
		e[iamClientPrefix+"SCOPES"] = "openid,profile,email"
	default:
		return fmt.Errorf("nextcloud requires an oidc IAM binding, got %q", protocol)
	}
	return nil
}

// applyIAMBinding maps this module's own binding onto the variables the
// container init script consumes. It never reads another consumer's binding
// and never names an IAM implementation.
func applyIAMBinding(e map[string]string) error {
	iface := e[iamBindingPrefix+"INTERFACE"]
	e["NEXTCLOUD_IAM_PROTOCOL"] = iface
	switch iface {
	case "oidc":
		for _, key := range []string{"NEXTCLOUD_SAML_IDP_ENTITY_ID", "NEXTCLOUD_SAML_IDP_SSO", "NEXTCLOUD_SAML_IDP_SLO", "NEXTCLOUD_SAML_IDP_SLO_RESPONSE", "NEXTCLOUD_SAML_IDP_CERT"} {
			delete(e, key)
		}
		for _, field := range []struct{ src, dst string }{
			{"OIDC_ISSUER_URL", "NEXTCLOUD_OIDC_ISSUER_URL"},
			{"OIDC_DISCOVERY_URL", "NEXTCLOUD_OIDC_DISCOVERY_URL"},
		} {
			value := e[iamBindingPrefix+field.src]
			if value == "" {
				return fmt.Errorf("%s%s is empty", iamBindingPrefix, field.src)
			}
			e[field.dst] = value
		}
		if e["NEXTCLOUD_OIDC_CLIENT_ID"] == "" || e["NEXTCLOUD_OIDC_CLIENT_SECRET"] == "" {
			return fmt.Errorf("nextcloud OIDC client credentials are empty")
		}
	default:
		return fmt.Errorf("nextcloud requires an oidc IAM binding, got %q", iface)
	}
	// The container adds a hosts entry so it can reach the portal through the
	// reverse proxy. Derived from the generic portal URL rather than from any
	// particular IAM's domain variable.
	e["NEXTCLOUD_IAM_HOST"] = urlHost(e["ANAS_IAM_PORTAL_URL"])
	return nil
}

// urlHost extracts the bare hostname from a URL, dropping scheme and port.
func urlHost(raw string) string {
	host := strings.TrimSpace(raw)
	if _, rest, ok := strings.Cut(host, "://"); ok {
		host = rest
	}
	host, _, _ = strings.Cut(host, "/")
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	return host
}
