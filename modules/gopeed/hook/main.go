// The Hook owns Gopeed's policy and IAM registration. Persistent ownership
// changes belong to the platform lifecycle, never calculate/validate/render.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

var errBinding = errors.New("invalid Gopeed Hook configuration or binding")
var dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type request struct {
	ABI     string            `json:"abi"`
	Module  string            `json:"module"`
	Phase   string            `json:"phase"`
	Workdir string            `json:"workdir"`
	Env     map[string]string `json:"env"`
	Secrets map[string]string `json:"secrets"`
}
type response struct {
	Env          map[string]string `json:"env,omitempty"`
	Secrets      map[string]string `json:"secrets,omitempty"`
	Files        map[string]string `json:"files,omitempty"`
	RuntimeFiles map[string]string `json:"runtime_files,omitempty"`
}

// Both Hook phases and the developer CLI reach config.Decode. Structured
// objects remain raw JSON until that decoder checks duplicate and exact keys.
func readConfig(e map[string]string) (config.Config, error) {
	fields := map[string]json.RawMessage{}
	t := reflect.TypeFor[config.Config]()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		key := field.Tag.Get("json")
		raw, exists := e["GOPEED_"+strings.ToUpper(key)]
		if !exists || raw == "" {
			return config.Config{}, errBinding
		}
		if field.Type.Kind() == reflect.String {
			b, _ := json.Marshal(raw)
			fields[key] = b
		} else {
			fields[key] = json.RawMessage(raw)
		}
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return config.Config{}, errBinding
	}
	c, err := config.Decode(body)
	if err != nil {
		return config.Config{}, errBinding
	}
	return c, nil
}

func settings(e map[string]string, c config.Config) (map[string]string, error) {
	if len(e["BASE_DOMAIN"]) > 253 {
		return nil, errBinding
	}
	for _, label := range strings.Split(e["BASE_DOMAIN"], ".") {
		if !dnsLabel.MatchString(label) {
			return nil, errBinding
		}
	}
	port, err := strconv.Atoi(e["TRAEFIK_BASE_PORT"])
	if err != nil || port < 1 || port > 65535 {
		return nil, errBinding
	}
	domain := c.DomainPrefix + "." + e["BASE_DOMAIN"]
	origin := "https://" + domain
	if port != 443 {
		origin += ":" + strconv.Itoa(port)
	}
	out := map[string]string{"GOPEED_DOMAIN": domain, "GOPEED_URL": origin, "GOPEED_SEEDING_URL": origin + "/_anas/seeding"}
	const prefix = "ANAS_IAM_CLIENT__GOPEED__"
	for key, value := range map[string]string{
		"INTERFACE": "oidc", "CLIENT_ID": "anas-gopeed", "PUBLIC_CLIENT": "true",
		"REDIRECT_URIS": origin + "/oidc/callback", "POST_LOGOUT_REDIRECT_URIS": origin + "/oidc/logout-callback",
		"SCOPES": "openid profile email", "ATTRIBUTES": "sub:anasIdentityAnchor:1", "DOMAIN": domain,
		"OIDC_LOGOUT_URI": origin + "/oidc/backchannel-logout", "OIDC_LOGOUT_METHODS": "backchannel", "OIDC_LOGOUT_SESSION_REQUIRED": "false", "OIDC_CAEP_EVENTS": "session-revoked",
	} {
		out[prefix+key] = value
	}
	return out, nil
}

func handle(r request) (response, error) {
	if r.ABI != "anas.module-hook/v1" || r.Module != "gopeed" {
		return response{}, errBinding
	}
	c, err := readConfig(r.Env)
	if err != nil {
		return response{}, err
	}
	if r.Phase == "validate" {
		_, err := settings(r.Env, c)
		return response{}, err
	}
	e, err := settings(r.Env, c)
	if err != nil {
		return response{}, err
	}
	admin := strings.TrimSpace(r.Env["SAMBA_DC_ADMIN_GROUP_NAME"])
	if admin == "" || strings.ContainsAny(admin, ",\x00\r\n") {
		return response{}, errBinding
	}
	e["ANAS_IAM_CLIENT__GOPEED__ALLOW_GROUPS"] = "APP_gopeed,APP_all," + admin
	switch r.Phase {
	case "calculate":
		if r.Env["ANAS_USER_INSTANCE_TEMPLATE"] == "1" {
			// A legacy installation must retain its original identity bindings.
			if raw := r.Secrets[bindingKey]; raw != "" && raw != "{}" {
				return response{}, errBinding
			}
			if entries, err := os.ReadDir(filepath.Join(r.Env["DATA_PATH"], "gopeed", "instances")); len(entries) != 0 || err != nil && !os.IsNotExist(err) {
				return response{}, errBinding
			}
			return response{Env: e}, nil
		}
		bindings, err := bindingsFor(r, c, true)
		if err != nil {
			return response{}, err
		}
		raw, err := json.Marshal(bindings)
		if err != nil {
			return response{}, errBinding
		}
		return response{Env: e, Secrets: map[string]string{bindingKey: string(raw)}}, nil
	case "render_env", "runtime_restore":
		return render(r, c, e)
	default:
		return response{}, errBinding
	}
}

func run(input io.Reader, output io.Writer) error {
	d := json.NewDecoder(io.LimitReader(input, 4<<20))
	d.DisallowUnknownFields()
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
	return json.NewEncoder(output).Encode(result)
}
func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, errBinding)
		os.Exit(2)
	}
}
