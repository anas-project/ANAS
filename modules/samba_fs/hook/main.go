package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// The runner sends the module-hook ABI it speaks; this unreleased format has no legacy aliases.
var supportedHookABIs = []string{"anas.module-hook/v1"}

func supportedABI(v string) bool {
	for _, abi := range supportedHookABIs {
		if v == abi {
			return true
		}
	}
	return false
}

type hookRequest struct {
	ABI     string            `json:"abi"`
	Phase   string            `json:"phase"`
	Module  string            `json:"module"`
	Workdir string            `json:"workdir"`
	Env     map[string]string `json:"env"`
	Secrets map[string]string `json:"secrets"`
}

type hookResponse struct {
	Env             map[string]string `json:"env,omitempty"`
	Secrets         map[string]string `json:"secrets,omitempty"`
	Files           map[string]string `json:"files,omitempty"`
	DisableServices []string          `json:"disable_services,omitempty"`
	DockerCopies    []dockerCopy      `json:"docker_copies,omitempty"`
}

type dockerCopy struct {
	Source      string `json:"source"`
	Container   string `json:"container"`
	Destination string `json:"destination"`
}

type secretStore struct {
	values map[string]string
}

func (s *secretStore) Ensure(key string, gen func() (string, error)) (string, error) {
	if v := s.values[key]; v != "" {
		return v, nil
	}
	v, err := gen()
	if err != nil {
		return "", err
	}
	s.values[key] = v
	return v, nil
}

func main() {
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		fail(err)
	}
	var req hookRequest
	if err := json.Unmarshal(b, &req); err != nil {
		fail(err)
	}
	if !supportedABI(req.ABI) {
		fail(fmt.Errorf("unsupported ABI %q", req.ABI))
	}
	resp, err := handle(req)
	if err != nil {
		fail(err)
	}
	if resp.Env == nil {
		resp.Env = map[string]string{}
	}
	if resp.Secrets == nil {
		resp.Secrets = map[string]string{}
	}
	out, err := json.Marshal(resp)
	if err != nil {
		fail(err)
	}
	fmt.Print(string(out))
}
func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
func handle(req hookRequest) (hookResponse, error) {
	env := cloneMap(req.Env)
	secrets := &secretStore{values: cloneMap(req.Secrets)}
	switch req.Phase {
	case "calculate":
		if err := calculate(req.Module, env, req.Workdir, secrets); err != nil {
			return hookResponse{}, err
		}
		return hookResponse{Env: changed(req.Env, env), Secrets: changed(req.Secrets, secrets.values)}, nil
	case "render_env":
		files, err := renderEnv(req.Module, env, req.Workdir)
		if err != nil {
			return hookResponse{}, err
		}
		return hookResponse{Env: changed(req.Env, env), Files: files}, nil
	case "services":
		return hookResponse{DisableServices: disabledServices(req.Module, env)}, nil
	case "after_start":
		return hookResponse{DockerCopies: afterStart(req.Module, env)}, nil
	default:
		return hookResponse{}, nil
	}
}
func calculate(module string, env map[string]string, workdir string, secrets *secretStore) error {
	if module != "samba_fs" {
		return nil
	}
	return calcSambaFS(env, workdir, secrets)
}
func renderEnv(module string, env map[string]string, workdir string) (map[string]string, error) {
	if module != "samba_fs" {
		return map[string]string{}, nil
	}
	return map[string]string{}, nil
}
func disabledServices(module string, env map[string]string) []string {
	if module != "samba_fs" {
		return nil
	}
	return nil
}
func afterStart(module string, env map[string]string) []dockerCopy {
	if module != "samba_fs" {
		return nil
	}
	return nil
}
func cloneMap(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}
func changed(old, cur map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range cur {
		if old[k] != v {
			out[k] = v
		}
	}
	return out
}
func calcSambaFS(e map[string]string, _ string, _ *secretStore) error {
	// Samba FS is attached to a macvlan network. Linux deliberately prevents a
	// macvlan child from reaching the parent interface's host address, which is
	// where samba_dc normally publishes its DNS address. ANAS creates a host-side
	// macvlan bridge specifically for this path, so use that address for transport
	// while retaining SAMBA_DC_DC_DOMAIN as the Kerberos and AD server identity.
	e["SAMBA_FS_DC_TRANSPORT_IP"] = defaultValue(e["VLAN_BRIDGE_IP"], e["SAMBA_DC_DNS_SERVER"])

	// The share tree is user content, so it lives under USER_DATA_PATH rather
	// than DATA_PATH. The distinction is not cosmetic: DATA_PATH is replaced
	// wholesale by a deployment rollback, which would rewind every file anyone
	// saved since the snapshot.
	//
	// The path is derived, not configured. It used to be assembled from
	// USERDATA_NAME, a deployment-wide setting that could not actually be
	// changed: the same value was the container's mount point and was baked
	// into smb.conf's share paths and the guest-ACL state file, so a new value
	// pointed Samba at an empty tree and stranded the old one. Moving the share
	// to another disk is done by mounting that disk at USER_DATA_PATH, which
	// moves every module's user content together and keeps one answer to "where
	// do the files live".
	e["SAMBA_FS_USERDATA_PATH"] = defaultValue(e["SAMBA_FS_USERDATA_PATH"],
		strings.TrimSuffix(e["USER_DATA_PATH"], "/")+"/samba_fs")
	e["ANAS_FILE_ACCESS_LOCAL_POSIX_ROOT"] = e["SAMBA_FS_USERDATA_PATH"]
	e["SAMBA_FS_USE_DEFAULT_DOMAIN"] = defaultValue(e["SAMBA_FS_USE_DEFAULT_DOMAIN"], e["USE_DEFAULT_DOMAIN"])
	e["SAMBA_FS_NETBIOS_NAME"] = strings.ToUpper(defaultValue(e["SAMBA_FS_NETBIOS_NAME"], e["SAMBA_FS_HOSTNAME"]))
	mode := strings.ToLower(defaultValue(e["SHARE_ACCESS_MODE"], "all_read_group_write"))
	domainGroup := func(name string) string {
		if strings.EqualFold(e["SAMBA_FS_USE_DEFAULT_DOMAIN"], "yes") ||
			strings.EqualFold(e["SAMBA_FS_USE_DEFAULT_DOMAIN"], "true") {
			return `@"` + name + `"`
		}
		return `@"` + e["SAMBA_DC_WORKGROUP"] + `+` + name + `"`
	}
	admins := domainGroup(e["SAMBA_DC_FS_ADMIN_GROUP_NAME"])
	writers := domainGroup(e["SAMBA_DC_FS_SHARE_RW_GROUP_NAME"])
	domainUsers := domainGroup("Domain Users")
	e["SAMBA_FS_ADMIN_USERS"] = admins
	e["SAMBA_FS_SHARE_VALID_USERS"] = "nobody, " + domainUsers + ", " + admins + ", " + writers
	switch mode {
	case "all_rw":
		e["SAMBA_FS_SHARE_WRITE_LIST"] = admins + ", " + writers + ", " + domainUsers
		e["SAMBA_FS_SHARE_DOMAIN_USERS_ACL"] = "rwx"
	case "all_read_group_write":
		e["SAMBA_FS_SHARE_WRITE_LIST"] = admins + ", " + writers
		e["SAMBA_FS_SHARE_DOMAIN_USERS_ACL"] = "r-x"
	default:
		return fmt.Errorf("unsupported SHARE_ACCESS_MODE %q: use all_rw or all_read_group_write", mode)
	}
	e["SHARE_ACCESS_MODE"] = mode
	return nil
}
func defaultValue(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
