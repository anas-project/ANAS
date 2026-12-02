package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

type request struct {
	ABI    string            `json:"abi"`
	Module string            `json:"module"`
	Phase  string            `json:"phase"`
	Env    map[string]string `json:"env"`
}
type response struct {
	Env          map[string]string `json:"env,omitempty"`
	RuntimeFiles map[string]string `json:"runtime_files,omitempty"`
}

var label = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var errBinding = errors.New("bookkeeping requires valid private database, OIDC and Mail resource bindings")

func httpsURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	return u, err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.ContainsAny(raw, "\x00\r\n")
}

func configSettings(e map[string]string) (map[string]string, error) {
	if e["BOOKKEEPING_DB_TYPE"] != "postgres" || e["BOOKKEEPING_IAM_PROTOCOL"] != "oidc" || e["BOOKKEEPING_MAIL_INTERFACE"] != "webhook" {
		return nil, errBinding
	}
	for _, part := range strings.Split(e["BASE_DOMAIN"], ".") {
		if !label.MatchString(part) {
			return nil, errBinding
		}
	}
	if !label.MatchString(e["BOOKKEEPING_DOMAIN_PREFIX"]) {
		return nil, errBinding
	}
	port, err := strconv.Atoi(e["TRAEFIK_BASE_PORT"])
	if err != nil || port < 1 || port > 65535 {
		return nil, errBinding
	}
	limit, err := strconv.ParseInt(e["BOOKKEEPING_MAX_ORIGINAL_BYTES"], 10, 64)
	if err != nil || limit < 1 || limit > 1073740800 {
		return nil, errBinding
	}
	if e["SAMBA_DC_APP_FILTER"] != "true" && e["SAMBA_DC_APP_FILTER"] != "false" {
		return nil, errBinding
	}
	host := e["BOOKKEEPING_DOMAIN_PREFIX"] + "." + e["BASE_DOMAIN"]
	origin := "https://" + host
	if port != 443 {
		origin += ":" + strconv.Itoa(port)
	}
	// Runner writes runtime_files as the same OS user that executes this Hook.
	// Match that owner in the container rather than bypassing 0600 permissions.
	out := map[string]string{"BOOKKEEPING_DOMAIN": host, "BOOKKEEPING_URL": origin,
		"BOOKKEEPING_RUNTIME_UID": strconv.Itoa(os.Geteuid()), "BOOKKEEPING_RUNTIME_GID": strconv.Itoa(os.Getegid())}
	return out, nil
}

func settings(e map[string]string) (map[string]string, error) {
	out, err := configSettings(e)
	if err != nil {
		return nil, err
	}
	host, origin := out["BOOKKEEPING_DOMAIN"], out["BOOKKEEPING_URL"]
	groups := ""
	if e["SAMBA_DC_APP_FILTER"] == "true" {
		admin := e["SAMBA_DC_ADMIN_GROUP_NAME"]
		if admin == "" || strings.ContainsAny(admin, ",\x00\r\n") {
			return nil, errBinding
		}
		groups = "APP_bookkeeping,APP_all," + admin
	}
	const p = "ANAS_IAM_CLIENT__BOOKKEEPING__"
	for key, value := range map[string]string{
		"INTERFACE": "oidc", "CLIENT_ID": "anas-bookkeeping", "PUBLIC_CLIENT": "true",
		"REDIRECT_URIS": origin + "/oidc/callback", "POST_LOGOUT_REDIRECT_URIS": origin + "/oidc/logout-callback",
		"SCOPES": "openid", "ATTRIBUTES": "sub:anasIdentityAnchor:1", "ALLOW_GROUPS": groups, "DOMAIN": host,
		"OIDC_LOGOUT_URI": origin + "/oidc/backchannel-logout", "OIDC_LOGOUT_METHODS": "backchannel", "OIDC_LOGOUT_SESSION_REQUIRED": "false",
	} {
		out[p+key] = value
	}
	return out, nil
}

func runtimeConfig(e, derived map[string]string) (string, error) {
	const iam = "ANAS_IAM_BINDING__BOOKKEEPING__"
	if e[iam+"INTERFACE"] != "oidc" {
		return "", errBinding
	}
	if _, ok := httpsURL(e[iam+"OIDC_ISSUER_URL"]); !ok {
		return "", errBinding
	}
	for _, key := range []string{"HOST", "PORT", "NAME", "USERNAME", "PASSWORD"} {
		if value := e["BOOKKEEPING_DB_"+key]; value == "" || strings.ContainsAny(value, "\x00\r\n") {
			return "", errBinding
		}
	}
	port, err := strconv.Atoi(e["BOOKKEEPING_DB_PORT"])
	if err != nil || port < 1 || port > 65535 {
		return "", errBinding
	}
	if strings.ContainsAny(e["BOOKKEEPING_DB_HOST"], "/@?#[] ") {
		return "", errBinding
	}
	db := url.URL{Scheme: "postgres", Host: net.JoinHostPort(e["BOOKKEEPING_DB_HOST"], strconv.Itoa(port)), Path: "/" + e["BOOKKEEPING_DB_NAME"], User: url.UserPassword(e["BOOKKEEPING_DB_USERNAME"], e["BOOKKEEPING_DB_PASSWORD"])}
	db.RawQuery = "sslmode=disable" // Dedicated Provider network, as with other managed PostgreSQL consumers.
	const mail = "ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__"
	u, ok := httpsURL(e[mail+"BASE_URL"])
	secret, domain := e[mail+"APPLICATION_SECRET"], e[mail+"IDENTITY_DOMAIN"]
	if !ok || u.Path != "/api/mail/v1" || u.RawPath != "" || e[mail+"INTERFACE"] != "webhook" || !uuid.MatchString(e[mail+"APPLICATION_ID"]) || !strings.HasPrefix(domain, "ldap-dn:") || len(domain) <= 8 || len(domain) > 512 || strings.ContainsAny(domain, "\x00\r\n") || len(secret) != 68 || !strings.HasPrefix(secret, "mwa_") {
		return "", errBinding
	}
	if _, err := hex.DecodeString(secret[4:]); err != nil {
		return "", errBinding
	}
	ca := e["ANAS_TLS_TRUST_BUNDLE_NAME"]
	if ca == "" || ca == "." || path.Base(ca) != ca || strings.ContainsAny(ca, "\\\x00\r\n") || e["ANAS_TLS_CERTS_DIR"] == "" {
		return "", errBinding
	}
	limit, _ := strconv.ParseInt(e["BOOKKEEPING_MAX_ORIGINAL_BYTES"], 10, 64)
	raw, err := json.Marshal(map[string]any{
		"listen": "0.0.0.0:8080", "url": derived["BOOKKEEPING_URL"], "database_url": db.String(),
		"issuer": e[iam+"OIDC_ISSUER_URL"], "client_id": "anas-bookkeeping", "token_auth_method": "none",
		"ca_file": "/certs/" + ca, "anas": true, "max_original_bytes": limit, "default_language": e["DEFAULT_LANGUAGE"],
		"mail_access": map[string]string{"base_url": e[mail+"BASE_URL"], "identity_domain": domain, "application_id": e[mail+"APPLICATION_ID"], "application_secret": secret},
	})
	return string(raw), err
}

func handle(r request) (response, error) {
	if r.ABI != "anas.module-hook/v1" || r.Module != "bookkeeping" {
		return response{}, errBinding
	}
	switch r.Phase {
	case "calculate", "validate", "render_env", "runtime_restore":
	default:
		return response{}, errors.New("unsupported bookkeeping hook phase")
	}
	if r.Phase == "validate" {
		// Core validates declared inputs before upstream calculate hooks run.
		// Directory role names and private Provider bindings do not exist yet.
		_, err := configSettings(r.Env)
		return response{}, err
	}
	e, err := settings(r.Env)
	if err != nil {
		return response{}, err
	}
	result := response{Env: e}
	if r.Phase != "calculate" {
		raw, err := runtimeConfig(r.Env, e)
		if err != nil {
			return response{}, err
		}
		result.RuntimeFiles = map[string]string{"config/config.json": raw}
	}
	return result, nil
}

func run(in io.Reader, out io.Writer) error {
	d := json.NewDecoder(io.LimitReader(in, 4<<20))
	var r request
	if d.Decode(&r) != nil {
		return errBinding
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errBinding
	}
	result, err := handle(r)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
