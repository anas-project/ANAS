package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type request struct {
	ABI, Phase, Module string
	Env, Secrets       map[string]string
}

type response struct {
	Env          map[string]string `json:"env,omitempty"`
	Secrets      map[string]string `json:"secrets,omitempty"`
	RuntimeFiles map[string]string `json:"runtime_files,omitempty"`
	Warnings     []string          `json:"warnings,omitempty"`
}

type object map[string]any

func main() {
	var r request
	if err := json.NewDecoder(os.Stdin).Decode(&r); err != nil {
		fmt.Fprintln(os.Stderr, "invalid hook request")
		os.Exit(1)
	}
	out, err := handle(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		os.Exit(1)
	}
}

func handle(r request) (response, error) {
	if r.ABI != "anas.module-hook/v1" || r.Module != "authelia" {
		return response{}, fmt.Errorf("unsupported Authelia hook request")
	}
	switch r.Phase {
	case "calculate":
		return calculate(r)
	case "render_env", "runtime_restore":
		config, err := configuration(r)
		if err != nil {
			return response{}, err
		}
		data, err := yaml.Marshal(config)
		if err != nil {
			return response{}, err
		}
		digest := sha256.Sum256(data)
		out := response{Env: map[string]string{"AUTHELIA_CONFIG_DIGEST": hex.EncodeToString(digest[:])}, RuntimeFiles: map[string]string{"config/configuration.yml": string(data)}}
		for _, app := range list(r.Env["ANAS_IDENTITY_OIDC_CLIENTS"]) {
			prefix := "ANAS_IAM_CLIENT__" + strings.ToUpper(app) + "__"
			if r.Env[prefix+"OIDC_LOGOUT_URI"] != "" || r.Env[prefix+"POST_LOGOUT_REDIRECT_URIS"] != "" {
				out.Warnings = append(out.Warnings, fmt.Sprintf("%s can sign in using OIDC; Authelia 4.39.28 cannot notify the application of logout or handle RP-initiated logout", app))
			}
		}
		return out, nil
	}
	return response{}, fmt.Errorf("unsupported Authelia hook phase")
}

var keys = []string{"AUTHELIA_STORAGE_KEY", "AUTHELIA_SESSION_KEY", "AUTHELIA_OIDC_HMAC", "AUTHELIA_SIGNING_KEY"}

func calculate(r request) (response, error) {
	e := r.Env
	domain := e["AUTHELIA_DOMAIN_PREFIX"] + "." + e["BASE_DOMAIN"]
	host := domain
	if port := e["TRAEFIK_BASE_PORT"]; port != "" && port != "443" {
		host = net.JoinHostPort(domain, port)
	}
	issuer := "https://" + host
	out := response{Env: map[string]string{"AUTHELIA_DOMAIN": domain, "AUTHELIA_DOMAIN_FULL": issuer, "ANAS_IAM_PORTAL_URL": issuer}, Secrets: map[string]string{}}
	for _, name := range list(e["ANAS_IDENTITY_OIDC_CLIENTS"]) {
		if name == "netbird" {
			return response{}, fmt.Errorf("Authelia cannot register netbird: it projects the directory identity anchor into user API URLs (DIRKEY-R-013)")
		}
		p := "ANAS_IAM_BINDING__" + strings.ToUpper(name) + "__"
		if e[p+"INTERFACE"] != "oidc" {
			return response{}, fmt.Errorf("%s requires a separate SAML provider; Authelia serves only OIDC", name)
		}
		out.Env[p+"OIDC_ISSUER_URL"] = issuer
		out.Env[p+"OIDC_DISCOVERY_URL"] = issuer + "/.well-known/openid-configuration"
	}
	for _, key := range keys {
		if r.Secrets[key] != "" {
			continue
		}
		if key == "AUTHELIA_SIGNING_KEY" {
			private, err := rsa.GenerateKey(rand.Reader, 3072)
			if err != nil {
				return response{}, err
			}
			out.Secrets[key] = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(private)}))
		} else {
			var buf [32]byte
			rand.Read(buf[:])
			out.Secrets[key] = hex.EncodeToString(buf[:])
		}
	}
	return out, nil
}

func list(s string) []string {
	var entries []string
	for _, value := range strings.Split(s, ",") {
		if value = strings.TrimSpace(value); value != "" {
			entries = append(entries, value)
		}
	}
	return entries
}

func configuration(r request) (object, error) {
	e := r.Env
	for _, key := range keys {
		if r.Secrets[key] == "" {
			return nil, fmt.Errorf("missing managed key %s", key)
		}
	}
	for _, key := range []string{"AUTHELIA_DOMAIN", "AUTHELIA_DOMAIN_FULL", "SAMBA_DC_LDAP_BIND_PASSWORD", "SAMBA_DC_LDAP_BIND_DN", "SAMBA_DC_BASE_DN", "SAMBA_DC_USER_CLASS_FILTER", "SAMBA_DC_USER_ENABLED_FILTER"} {
		if e[key] == "" {
			return nil, fmt.Errorf("missing %s", key)
		}
	}
	address, err := url.Parse(e["SAMBA_DC_LDAPS_SERVER_URL_PORT"])
	if err != nil || address.Scheme != "ldaps" || address.Hostname() == "" || address.User != nil {
		return nil, fmt.Errorf("Authelia requires the Samba LDAPS address")
	}
	// Use the directory anchor as Authelia's canonical username so a rename
	// cannot transfer sessions or subject mappings to a recycled login name.
	ldap := object{
		"implementation": "activedirectory", "address": address.String(),
		"base_dn": e["SAMBA_DC_BASE_DN"], "user": e["SAMBA_DC_LDAP_BIND_DN"], "password": e["SAMBA_DC_LDAP_BIND_PASSWORD"],
		"users_filter":  "(&" + e["SAMBA_DC_USER_CLASS_FILTER"] + e["SAMBA_DC_USER_ENABLED_FILTER"] + "(anasIdentityAnchor=*)(|(sAMAccountName={input})({username_attribute}={input})))",
		"groups_filter": "(&(objectClass=group)(member:1.2.840.113556.1.4.1941:={dn}))",
		"attributes": object{"username": "anasIdentityAnchor", "display_name": "displayName", "mail": "mail", "group_name": "cn",
			"extra": object{"sAMAccountName": object{"name": "anas_login", "value_type": "string"}, "cn": object{"name": "anas_cn", "value_type": "string"}}},
	}
	oidc, definitions, err := registrations(r)
	if err != nil {
		return nil, err
	}
	oidc["public_subject_from_uuid_username"] = true
	oidc["jwks"] = []object{{"algorithm": "RS256", "use": "sig", "key": r.Secrets["AUTHELIA_SIGNING_KEY"]}}
	oidc["hmac_secret"] = r.Secrets["AUTHELIA_OIDC_HMAC"]
	config := object{
		"certificates_directory": "/trust",
		"authentication_backend": object{"ldap": ldap, "password_change": object{"disable": true}, "password_reset": object{"disable": true}},
		"access_control":         object{"default_policy": "deny", "rules": []object{{"domain": e["AUTHELIA_DOMAIN"], "policy": "deny"}}},
		"storage":                object{"local": object{"path": "/data/db.sqlite3"}, "encryption_key": r.Secrets["AUTHELIA_STORAGE_KEY"]},
		"notifier":               object{"filesystem": object{"filename": "/data/notification.txt"}},
		"session":                object{"secret": r.Secrets["AUTHELIA_SESSION_KEY"], "cookies": []object{{"domain": e["AUTHELIA_DOMAIN"], "authelia_url": e["AUTHELIA_DOMAIN_FULL"]}}},
	}
	if len(list(e["ANAS_IDENTITY_OIDC_CLIENTS"])) > 0 {
		config["identity_providers"] = object{"oidc": oidc}
	}
	if len(definitions) > 0 {
		config["definitions"] = object{"user_attributes": definitions}
	}
	return config, nil
}

func clientDigest(id, secret, key string) (string, error) {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(id))
	salt := mac.Sum(nil)[:16]
	digest, err := pbkdf2.Key(sha512.New, secret, salt, 310000, 64)
	encoding := base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789./").WithPadding(base64.NoPadding)
	return "$pbkdf2-sha512$310000$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(digest), err
}

func registrations(r request) (object, object, error) {
	e := r.Env
	clients := []object{}
	policies, claimPolicies, definitions := object{}, object{}, object{}
	ids := map[string]bool{}
	for _, app := range list(e["ANAS_IDENTITY_OIDC_CLIENTS"]) {
		p := "ANAS_IAM_CLIENT__" + strings.ToUpper(app) + "__"
		get := func(key string) string { return e[p+key] }
		id := get("CLIENT_ID")
		if id == "" || ids[id] || get("INTERFACE") != "oidc" || len(list(get("REDIRECT_URIS"))) == 0 {
			return nil, nil, fmt.Errorf("invalid OIDC registration for %s", app)
		}
		ids[id] = true
		for _, capability := range []string{"OIDC_CAEP_EVENTS", "REAUTHENTICATION_CLIENT_ID"} {
			if get(capability) != "" {
				return nil, nil, fmt.Errorf("%s requires %s, which Authelia does not support", app, capability)
			}
		}
		scopes := list(get("SCOPES"))
		c := object{"client_id": id, "redirect_uris": list(get("REDIRECT_URIS")), "scopes": scopes,
			"authorization_policy": "one_factor", "consent_mode": "implicit"}
		public := get("PUBLIC_CLIENT")
		if public != "" && public != "true" && public != "false" {
			return nil, nil, fmt.Errorf("invalid public client flag for %s", app)
		}
		if public == "true" {
			if get("CLIENT_SECRET") != "" {
				return nil, nil, fmt.Errorf("public client %s published a secret", app)
			}
			c["public"], c["require_pkce"], c["pkce_challenge_method"] = true, true, "S256"
			c["token_endpoint_auth_method"] = "none"
		} else {
			if get("CLIENT_SECRET") == "" {
				return nil, nil, fmt.Errorf("missing OIDC secret for %s", app)
			}
			digest, err := clientDigest(id, get("CLIENT_SECRET"), r.Secrets["AUTHELIA_OIDC_HMAC"])
			if err != nil {
				return nil, nil, err
			}
			c["client_secret"] = digest
		}
		if groups := list(get("ALLOW_GROUPS")); len(groups) > 0 {
			subjects := make([][]string, 0, len(groups))
			for _, group := range groups {
				subjects = append(subjects, []string{"group:" + group})
			}
			policies[app] = object{"default_policy": "deny", "rules": []object{{"policy": "one_factor", "subject": subjects}}}
			c["authorization_policy"] = app
		}
		attributes := map[string]string{"displayName": "display_name", "cn": "anas_cn", "sAMAccountName": "anas_login", "email": "email", "mail": "email", "groups": "groups", "anasIdentityAnchor": "username"}
		if raw := get("CLAIM_GROUPS"); raw != "" {
			var groups []string
			if err := json.Unmarshal([]byte(raw), &groups); err != nil || groups == nil {
				return nil, nil, fmt.Errorf("invalid group projection for %s", app)
			}
			allowed, _ := json.Marshal(groups)
			attributes["groups"] = app + "_groups"
			definitions[attributes["groups"]] = object{"expression": "groups.filter(g, g in " + string(allowed) + ")"}
		}
		custom := object{}
		var claims []string
		for _, entry := range list(get("ATTRIBUTES")) {
			f := strings.Split(entry, ":")
			if len(f) != 3 || f[0] == "" || attributes[f[1]] == "" || (f[2] != "0" && f[2] != "1") {
				return nil, nil, fmt.Errorf("unsupported OIDC attribute for %s", app)
			}
			if f[0] == "sub" {
				if f[1] != "anasIdentityAnchor" {
					return nil, nil, fmt.Errorf("%s requires sub to identify the directory anchor", app)
				}
				continue
			}
			claims = append(claims, f[0])
			scope := "profile"
			switch f[1] {
			case "groups":
				scope = "groups"
			case "email", "mail":
				scope = "email"
			}
			custom[f[0]] = object{"name": f[0], "attribute": attributes[f[1]], "scope": scope}
		}
		if len(custom) > 0 {
			c["claims_policy"] = app
			claimPolicies[app] = object{"custom_claims": custom, "id_token": claims}
		}
		clients = append(clients, c)
	}
	return object{"clients": clients, "authorization_policies": policies, "claims_policies": claimPolicies}, definitions, nil
}
