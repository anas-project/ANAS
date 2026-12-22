// Package config resolves the shared IAM registration for the Hermes gateway
// and its dashboards. Neither owners nor instance IDs are registration inputs.
package config

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var dnsLabel = regexp.MustCompile("^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$")
var errRegistration = errors.New("invalid Hermes domain, port or platform administrator group")

func Registration(env map[string]string) (map[string]string, error) {
	prefix := env["HERMES_DOMAIN_PREFIX"]
	domain := prefix + "." + env["BASE_DOMAIN"]
	admin := strings.TrimSpace(env["SAMBA_DC_ADMIN_GROUP_NAME"])
	port, err := strconv.Atoi(env["TRAEFIK_BASE_PORT"])
	if err != nil || port < 1 || port > 65535 || len(domain) > 253 || !dnsLabel.MatchString(prefix) || admin == "" || strings.ContainsAny(admin, ",\r\n\x00") {
		return nil, errRegistration
	}
	for _, label := range strings.Split(domain, ".") {
		if !dnsLabel.MatchString(label) {
			return nil, errRegistration
		}
	}
	origin := "https://" + domain
	if port != 443 {
		origin += ":" + strconv.Itoa(port)
	}
	out := map[string]string{"HERMES_DOMAIN": domain, "HERMES_URL": origin}
	for k, v := range map[string]string{
		"INTERFACE": "oidc", "CLIENT_ID": "anas-hermes", "PUBLIC_CLIENT": "true",
		"REDIRECT_URIS":             origin + "/oidc/callback," + origin + "/auth/callback",
		"POST_LOGOUT_REDIRECT_URIS": origin + "/oidc/logout-callback",
		"SCOPES":                    "openid profile email", "ATTRIBUTES": "sub:anasIdentityAnchor:1", "DOMAIN": domain,
		"ALLOW_GROUPS":        "APP_hermes,APP_all," + admin,
		"OIDC_LOGOUT_URI":     origin + "/oidc/backchannel-logout",
		"OIDC_LOGOUT_METHODS": "backchannel", "OIDC_LOGOUT_SESSION_REQUIRED": "false", "OIDC_CAEP_EVENTS": "session-revoked",
	} {
		out["ANAS_IAM_CLIENT__HERMES__"+k] = v
	}
	return out, nil
}
