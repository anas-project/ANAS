package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/hermes/config"
)

type request struct {
	ABI, Module, Phase string
	Env                map[string]string
}
type response struct {
	Env   map[string]string `json:"env,omitempty"`
	Files map[string]string `json:"files,omitempty"`
}

var invalid = errors.New("invalid Hermes deployment")

func validDirectory(v string) bool {
	return filepath.IsAbs(v) && filepath.Clean(v) == v && v != "/" && !strings.ContainsAny(v, "$:\r\n")
}
func handle(r request) (response, error) {
	e := r.Env
	if r.ABI != "anas.module-hook/v1" || r.Module != "hermes" {
		return response{}, invalid
	}
	limits := map[string]int64{}
	for _, key := range []string{"MAX_USERS", "MAX_RUNNING", "MEMORY_MIB", "CPU_MILLIS", "BUDGET_MIB", "CONTROLLER_MIB", "REVOKE_SECONDS", "IDLE_SECONDS"} {
		n, err := strconv.ParseInt(e["HERMES_"+key], 10, 32)
		if err != nil || n <= 0 {
			return response{}, invalid
		}
		limits[key] = n
	}
	if limits["MAX_RUNNING"] > limits["MAX_USERS"] || limits["MAX_RUNNING"]*limits["MEMORY_MIB"]+limits["CONTROLLER_MIB"] > limits["BUDGET_MIB"] {
		return response{}, invalid
	}
	// Validation sees only configured inputs. Core supplies the template flag
	// and provider exports in the deployment phases.
	dir := e["HERMES_SERVICE_API_CREDENTIALS_DIR"]
	if !validDirectory(dir) {
		return response{}, invalid
	}
	if r.Phase == "validate" {
		return response{}, nil
	}
	if e["ANAS_USER_INSTANCE_TEMPLATE"] != "1" {
		return response{}, invalid
	}
	out, err := config.Registration(e)
	if err != nil {
		return response{}, err
	}
	for _, key := range []string{"DATA_PATH", "ANAS_TLS_CERTS_DIR"} {
		v := e[key]
		if !validDirectory(v) {
			return response{}, invalid
		}
	}
	ca := e["ANAS_TLS_TRUST_BUNDLE_NAME"]
	if ca == "" || ca == "." || ca == ".." || filepath.Base(ca) != ca || strings.ContainsAny(ca, "$:\r\n") {
		return response{}, invalid
	}
	switch r.Phase {
	case "calculate":
		return response{Env: out}, nil
	case "render_env", "runtime_restore":
	default:
		return response{}, invalid
	}
	if os.Geteuid() == 0 || os.Getegid() == 0 {
		return response{}, invalid
	}
	_, err = instanceclient.NewClient(instanceclient.Options{Dashboard: true, Module: "hermes", Origin: e["HERMES_SERVICE_API_URL"], Workspace: e["HERMES_SERVICE_API_WORKSPACE"], DeploymentID: e["ANAS_DEPLOYMENT_ID"], TokenFile: "/run/anas/service/token", HTTPClient: http.DefaultClient})
	if err != nil {
		return response{}, invalid
	}
	registry := e["ANAS_IMAGE_REGISTRY"]
	if registry == "" {
		registry = "ghcr.io/anas-project"
	}
	template, err := config.InstanceTemplate(e, registry+"/anas-hermes-dashboard:0.1.0-r1", limits["MEMORY_MIB"]<<20, limits["CPU_MILLIS"], int(limits["MAX_USERS"]), int(limits["REVOKE_SECONDS"]))
	if err != nil {
		return response{}, err
	}
	if r.Phase == "runtime_restore" {
		dir := filepath.Join(e["DATA_PATH"], "hermes", "controller")
		f, created, err := securefs.OpenDirectory(dir, "Hermes controller")
		if err != nil {
			return response{}, err
		}
		defer f.Close()
		if err = securefs.SyncCreatedDirectoryEntries(created); err != nil {
			return response{}, err
		}
		return response{}, securefs.ReplaceFile(filepath.Join(e["DATA_PATH"], "hermes", "configs", "controller"), "deployment-id", []byte(e["ANAS_DEPLOYMENT_ID"]))
	}
	out["HERMES_GATEWAY_USER"] = strconv.Itoa(os.Geteuid()) + ":" + strconv.Itoa(os.Getegid())
	out["HERMES_ISSUER"] = template.OIDC.Issuer
	raw, err := json.Marshal(template)
	if err != nil {
		return response{}, err
	}
	return response{Env: out, Files: map[string]string{"user-instance.json": string(raw)}}, nil
}

func run(in io.Reader, out io.Writer) error {
	var req request
	dec := json.NewDecoder(io.LimitReader(in, 4<<20))
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		return invalid
	}
	reply, err := handle(req)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(reply)
}
func main() {
	if run(os.Stdin, os.Stdout) != nil {
		os.Exit(1)
	}
}
