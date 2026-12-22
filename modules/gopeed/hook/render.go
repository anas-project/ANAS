package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
	"gopkg.in/yaml.v3"
)

const bindingKey = "GOPEED_INSTANCE_BINDINGS"

type binding struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

var idPattern = regexp.MustCompile(`^u-[0-9a-f]{32}$`)
var tokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", errBinding
	}
	return hex.EncodeToString(b), nil
}
func bindingsFor(r request, c config.Config, create bool) (map[string]binding, error) {
	bindings := map[string]binding{}
	if raw := r.Secrets[bindingKey]; raw != "" {
		if len(raw) > 2<<20 || json.Unmarshal([]byte(raw), &bindings) != nil || bindings == nil {
			return nil, errBinding
		}
		canonical, err := json.Marshal(bindings)
		if err != nil || string(canonical) != raw {
			return nil, errBinding
		}
	}
	ids := map[string]bool{}
	for anchor, b := range bindings {
		if !config.ValidAnchor(anchor) || !idPattern.MatchString(b.ID) || !tokenPattern.MatchString(b.Token) || ids[b.ID] {
			return nil, errBinding
		}
		ids[b.ID] = true
	}
	if create {
		data := r.Env["DATA_PATH"]
		if !filepath.IsAbs(data) {
			return nil, errBinding
		}
		stateRoot := filepath.Join(data, "gopeed")
		if _, err := os.Lstat(stateRoot); err == nil && r.Secrets[bindingKey] == "" {
			return nil, errBinding
		} else if err != nil && !os.IsNotExist(err) {
			return nil, errBinding
		}
		entries, err := os.ReadDir(filepath.Join(stateRoot, "instances"))
		if err != nil && !os.IsNotExist(err) {
			return nil, errBinding
		}
		for _, entry := range entries {
			if !entry.IsDir() || !ids[entry.Name()] {
				return nil, errBinding
			}
		}
	}
	for _, user := range c.Users {
		if _, exists := bindings[user.Anchor]; exists {
			continue
		}
		if !create {
			return nil, errBinding
		}
		id, err := randomHex(16)
		if err != nil {
			return nil, err
		}
		token, err := randomHex(32)
		if err != nil {
			return nil, err
		}
		bindings[user.Anchor] = binding{ID: "u-" + id, Token: token}
	}
	return bindings, nil
}
func bind(source, target string, readOnly bool) map[string]any {
	return map[string]any{"type": "bind", "source": source, "target": target, "read_only": readOnly, "bind": map[string]any{"create_host_path": false}}
}
func privateDirectory(path string) error {
	d, created, err := securefs.OpenDirectory(path, "Gopeed state directory")
	if err != nil {
		return errBinding
	}
	defer d.Close()
	if securefs.SyncCreatedDirectoryEntries(created) != nil {
		return errBinding
	}
	return nil
}

func render(r request, c config.Config, derived map[string]string) (response, error) {
	// Match the existing 0600/0700 workspace owner instead of weakening file
	// modes. This initial supported executor is a non-root Linux workspace user.
	if os.Geteuid() == 0 {
		return response{}, errBinding
	}
	for _, key := range []string{"DATA_PATH", "USER_DATA_PATH", "ANAS_TLS_CERTS_DIR", "GOPEED_SERVICE_API_CREDENTIALS_DIR"} {
		if !filepath.IsAbs(r.Env[key]) || strings.ContainsAny(r.Env[key], "\x00\r\n$") {
			return response{}, errBinding
		}
	}
	ca := r.Env["ANAS_TLS_TRUST_BUNDLE_NAME"]
	if ca == "" || ca == "." || filepath.Base(ca) != ca || strings.ContainsAny(ca, "\\\x00\r\n") {
		return response{}, errBinding
	}
	if _, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: r.Env["GOPEED_SERVICE_API_URL"], Workspace: r.Env["GOPEED_SERVICE_API_WORKSPACE"], DeploymentID: r.Env["ANAS_DEPLOYMENT_ID"], TokenFile: "/run/anas/service/token", HTTPClient: http.DefaultClient}); err != nil {
		return response{}, errBinding
	}
	const prefix = "ANAS_IAM_BINDING__GOPEED__"
	if r.Env[prefix+"INTERFACE"] != "oidc" || r.Env[prefix+"OIDC_CAEP_EVENTS"] != "session-revoked" {
		return response{}, errBinding
	}
	issuer, err := url.Parse(r.Env[prefix+"OIDC_ISSUER_URL"])
	if err != nil || issuer.Scheme != "https" || issuer.Hostname() == "" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		return response{}, errBinding
	}
	automatic := r.Env["ANAS_USER_INSTANCE_TEMPLATE"] == "1"
	var template *deployment.UserInstanceTemplate
	if automatic {
		template, err = engineTemplate(c, r.Env["ANAS_IMAGE_REGISTRY"])
		if err != nil {
			return response{}, errBinding
		}
	}
	legacy := c
	if automatic {
		legacy.Users = nil
	}
	bindings, err := bindingsFor(r, legacy, false)
	if err != nil {
		return response{}, err
	}
	origins := map[string]deployment.InstanceOrigin{}
	if raw := r.Env["ANAS_MANAGED_INSTANCE_ORIGINS"]; r.Phase == "runtime_restore" && raw != "" && raw != "null" {
		if actionabi.DecodeTypedObject([]byte(raw), &origins) != nil {
			return response{}, errBinding
		}
		known := map[string]bool{}
		for _, u := range c.Users {
			known[bindings[u.Anchor].ID] = true
		}
		for id, origin := range origins {
			if automatic && !userinstance.ValidID(id) || !automatic && !known[id] || deployment.ValidateID(origin.Deployment) != nil || deployment.ValidateID(origin.Artifact) != nil {
				return response{}, errBinding
			}
		}
	}
	users := make([]config.User, 0, len(c.Users))
	for _, user := range legacy.Users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Anchor < users[j].Anchor })
	d := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "file_prepare", Instances: []fileaccess.InstanceRequest{}}
	for _, user := range users {
		b := bindings[user.Anchor]
		service := "engine_" + strings.TrimPrefix(b.ID, "u-")
		instance := fileaccess.InstanceRequest{ID: b.ID, Service: service, IPCTargets: []string{"/run/gopeed", "/run/anas/guard"}}
		for _, target := range user.DownloadTargets() {
			prefix := "downloads_"
			if target.Scope == "shared" {
				prefix = "shared_downloads_"
			}
			instance.Resources = append(instance.Resources, fileaccess.ResourceIntent{ID: prefix + strings.TrimPrefix(b.ID, "u-"), Spec: fileaccess.Spec{Actor: user.Anchor, Scope: target.Scope, Purpose: "downloads", Access: target.Access, Service: service, Target: target.Path, DeletionPolicy: "retain"}})
		}
		d.Instances = append(d.Instances, instance)
	}
	if !automatic && d.Validate() != nil {
		return response{}, errBinding
	}
	if !automatic && r.Phase == "runtime_restore" {
		root, err := os.OpenRoot(r.Workdir)
		if err != nil {
			return response{}, errBinding
		}
		defer root.Close()
		info, err := root.Lstat("file-access.json")
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			return response{}, errBinding
		}
		raw, err := root.ReadFile("file-access.json")
		if err != nil {
			return response{}, errBinding
		}
		frozen, err := fileaccess.ParseDeclaration(raw)
		if err != nil {
			return response{}, errBinding
		}
		want, _ := d.Marshal()
		got, _ := frozen.Marshal()
		if string(want) != string(got) {
			return response{}, errBinding
		}
	}
	grants := map[string]fileaccess.InstanceRequest{}
	for _, instance := range d.Instances {
		grants[instance.Resources[0].Spec.Actor] = instance
	}
	uid, gid := strconv.Itoa(os.Geteuid()), strconv.Itoa(os.Getegid())
	derived["GOPEED_RUNTIME_UID"], derived["GOPEED_RUNTIME_GID"] = uid, gid
	// Client ID and back-channel registration are this consumer's declaration,
	// not provider endpoint fields. Use the same derived ID sent to IAM.
	cfg := gateway.Config{Origin: derived["GOPEED_URL"], Policy: c, OIDC: iamoidc.OIDCConfig{Issuer: issuer.String(), ClientID: derived["ANAS_IAM_CLIENT__GOPEED__CLIENT_ID"], Callback: derived["GOPEED_URL"] + "/oidc/callback"}, CAFile: "/certs/" + ca, StateDirectory: "/state/auth", ServiceOrigin: r.Env["GOPEED_SERVICE_API_URL"], Workspace: r.Env["GOPEED_SERVICE_API_WORKSPACE"], DeploymentID: r.Env["ANAS_DEPLOYMENT_ID"], DeploymentFile: "/run/anas/gopeed/controller/deployment-id", TokenFile: "/run/anas/service/token", Instances: []gateway.Instance{}}
	services := map[string]any{}
	runtimeFiles := map[string]string{}
	networks := map[string]any{"proxy": map[string]any{"external": true, "name": "${NETWORK_PREFIX}traefik"}}
	instances := map[string]string{}
	configurationDigests := map[string]string{}
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: c.MinFreeBytes, Instances: map[string]deployment.InstanceLimits{}}
	controllerVolumes := []any{bind("${DATA_PATH}/gopeed/controller", "/state", false), bind("${DATA_PATH}/gopeed/configs/controller", "/run/anas/gopeed/controller", true), bind("${ANAS_MODULE_SHARED_RUNTIME_STATE_PATH}/communications", "/run/anas/engines", true), bind("${GOPEED_SERVICE_API_CREDENTIALS_DIR}", "/run/anas/service", true), bind("${ANAS_TLS_CERTS_DIR}/"+ca, "/certs/"+ca, true)}
	services["gateway"] = map[string]any{
		"image":          "${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/" + gopeedImage,
		"build":          map[string]any{"context": ".", "dockerfile": "service/Dockerfile", "additional_contexts": map[string]string{"shared": "${ANAS_SHARED_BUILD_CONTEXT:-../..}"}},
		"container_name": "${CONTAINER_PREFIX}gopeed",
		"restart":        "unless-stopped",
		"user":           uid + ":" + gid,
		"read_only":      true,
		"cap_drop":       []string{"ALL"},
		"security_opt":   []string{"no-new-privileges:true"},
		"mem_limit":      c.ControllerMemoryLimitBytes,
		"volumes":        controllerVolumes,
		"networks":       []string{"proxy"},
		"dns":            []string{"${LOCAL_DNS_SERVER}"},
		"healthcheck":    map[string]any{"test": []string{"CMD", "/anas-gopeed", "healthcheck", "/run/anas/gopeed/controller/config.json"}, "interval": "30s", "timeout": "5s", "retries": 3},
		"labels":         []string{"traefik.enable=true", "anas.client-ip.mode=edge", "anas.traefik.instance=${NETWORK_PREFIX}traefik", "traefik.docker.network=${NETWORK_PREFIX}traefik", "traefik.http.routers.gopeed.entrypoints=https", "traefik.http.routers.gopeed.rule=Host(`${GOPEED_DOMAIN}`)", "traefik.http.routers.gopeed.tls=true", "traefik.http.services.gopeed.loadbalancer.server.port=8080"},
	}
	services[d.PreparationService] = map[string]any{
		"image":      "${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/" + gopeedImage,
		"entrypoint": []string{"/file-access-prepare"}, "command": []string{},
		"user": "0:0", "read_only": true, "restart": "no", "network_mode": "none",
		"cap_drop": []string{"ALL"}, "cap_add": []string{"CHOWN", "DAC_OVERRIDE", "FOWNER"},
		"security_opt": []string{"no-new-privileges:true"}, "pids_limit": 32, "mem_limit": 67108864,
	}
	if automatic {
		cfg.Automatic = true
		cfg.RetainedBindings = map[string]string{}
		for id, origin := range origins {
			cfg.RetainedBindings[id] = origin.Deployment
		}
		services["gateway"].(map[string]any)["image"] = template.Image
		helper := services[d.PreparationService].(map[string]any)
		helper["image"] = template.Image
		helper["pull_policy"] = "never"
		const root = "${DATA_PATH}/.user-instances/gopeed"
		services["gateway"].(map[string]any)["volumes"] = append(controllerVolumes, bind(root+"/tokens", "/run/anas/instance-tokens", true), bind(root+"/configs", "/run/anas/file-bindings", true), bind(root+"/registry.json", "/run/anas/instance-registry.json", true))
	}
	sharedRoot := r.Env["ANAS_MODULE_SHARED_RUNTIME_STATE_PATH"]
	if sharedRoot == "" || strings.ContainsAny(sharedRoot, "\x00\r\n$") {
		return response{}, errBinding
	}
	if !filepath.IsAbs(sharedRoot) {
		sharedRoot = filepath.Clean(filepath.Join(r.Workdir, sharedRoot))
	}
	communications := filepath.Join(sharedRoot, "communications")
	stateRoot := filepath.Join(r.Env["DATA_PATH"], "gopeed")
	if r.Phase == "runtime_restore" {
		for _, dir := range []string{stateRoot, sharedRoot, filepath.Join(stateRoot, "controller"), filepath.Join(stateRoot, "configs"), filepath.Join(stateRoot, "configs", "controller"), filepath.Join(stateRoot, "instances"), communications} {
			if privateDirectory(dir) != nil {
				return response{}, errBinding
			}
		}
	}
	for _, u := range users {
		b := bindings[u.Anchor]
		grant := grants[u.Anchor]
		service := grant.Service
		controller := services["gateway"].(map[string]any)
		controller["volumes"] = append(controller["volumes"].([]any), bind("${DATA_PATH}/gopeed/configs/"+b.ID, "/run/anas/file-bindings/"+b.ID, true))
		instances[b.ID] = service
		cfg.Instances = append(cfg.Instances, gateway.Instance{Anchor: u.Anchor, ID: b.ID, Socket: "/run/anas/engines/" + b.ID + "/api.sock", TokenDigest: userinstance.TokenDigest(b.Token), BindingDeployment: origins[b.ID].Deployment})
		policy := u.Overrides.Apply(c.DefaultUserPolicy)
		shared := c
		shared.Users, shared.DefaultUserPolicy = nil, config.Policy{}
		input, err := json.Marshal(struct {
			Shared  config.Config
			Policy  config.Policy
			Enabled bool
			Binding binding
			Targets []config.DownloadTarget
		}{shared, policy, u.Enabled, b, u.DownloadTargets()})
		if err != nil {
			return response{}, errBinding
		}
		digest := sha256.Sum256(input)
		configurationDigests[b.ID] = hex.EncodeToString(digest[:])
		limits.Instances[b.ID] = deployment.InstanceLimits{Service: service, FileTarget: "/downloads", QuotaBytes: policy.StorageQuotaBytes}
		network := "network_" + strings.TrimPrefix(b.ID, "u-")
		networks[network] = map[string]any{"driver": "bridge", "driver_opts": map[string]string{"com.docker.network.bridge.enable_icc": "false"}}
		services[service] = map[string]any{
			"healthcheck":    map[string]any{"disable": true},
			"image":          "${ANAS_IMAGE_REGISTRY:-ghcr.io/anas-project}/" + gopeedImage,
			"build":          map[string]any{"context": ".", "dockerfile": "service/Dockerfile", "additional_contexts": map[string]string{"shared": "${ANAS_SHARED_BUILD_CONTEXT:-../..}"}},
			"entrypoint":     []string{"/file-access-guard", "/engine-guard"},
			"command":        []string{},
			"container_name": "${CONTAINER_PREFIX}gopeed-" + b.ID,
			"restart":        "no",
			"user":           "65534:65534", // Replaced only by the platform after Provider preparation.
			"read_only":      true,
			"cap_drop":       []string{"ALL"},
			"security_opt":   []string{"no-new-privileges:true"},
			"mem_limit":      policy.MemoryLimitBytes,
			"cpus":           float64(policy.CPULimitMillicores) / 1000,
			"pids_limit":     policy.PidsLimit,
			"tmpfs":          []string{"/tmp:rw,noexec,nosuid,nodev,size=67108864,mode=1777"},
			"volumes":        []any{bind("${DATA_PATH}/gopeed/instances/"+b.ID, "/state", false), bind("${DATA_PATH}/gopeed/configs/"+b.ID, "/run/anas/file-access", true), bind("${ANAS_MODULE_SHARED_RUNTIME_STATE_PATH}/communications/"+b.ID, "/run/gopeed", false), bind("${ANAS_MODULE_SHARED_RUNTIME_STATE_PATH}/communications/"+b.ID, "/run/anas/guard", false)},
			"networks":       []string{network},
		}
		if r.Phase == "runtime_restore" {
			if userinstance.ProjectToken(filepath.Join(stateRoot, "configs", "controller", "tokens"), "gopeed", u.Anchor, b.ID, b.Token) != nil {
				return response{}, errBinding
			}
			raw, _ := json.Marshal(map[string]any{"storageDir": "/state", "whiteDownloadDirs": config.EngineWhitelist(u.DownloadTargets()), "apiToken": b.Token, "downloadConfig": map[string]any{"maxRunning": policy.MaxRunningTasks, "downloadDir": config.PersonalDownloadTarget}})
			runtimeFiles["applications/"+b.ID+"/config.json"] = string(raw)
		}
	}
	if r.Phase == "runtime_restore" {
		raw, err := json.Marshal(cfg)
		if err != nil {
			return response{}, errBinding
		}
		if _, err := gateway.Decode(raw); err != nil {
			return response{}, errBinding
		}
		for name, body := range map[string][]byte{"config.json": raw, "deployment-id": []byte(cfg.DeploymentID)} {
			if securefs.ReplaceFile(filepath.Join(stateRoot, "configs", "controller"), name, body) != nil {
				return response{}, errBinding
			}
		}
		return response{RuntimeFiles: runtimeFiles}, nil
	}
	compose, err := yaml.Marshal(map[string]any{"services": services, "networks": networks})
	if err != nil {
		return response{}, errBinding
	}
	if automatic {
		raw, err := json.Marshal(template)
		if err != nil || len(raw) > 64<<10 {
			return response{}, errBinding
		}
		return response{Env: derived, Files: map[string]string{"docker-compose.yml": string(compose), "user-instance.json": string(raw)}}, nil
	}
	grantsRaw, err := d.Marshal()
	if err != nil {
		return response{}, errBinding
	}
	limitsRaw, err := json.Marshal(limits)
	if err != nil || limits.Validate() != nil {
		return response{}, errBinding
	}
	registry, _ := json.Marshal(map[string]any{"schema": "anas.managed-instances/v1", "controller_service": "gateway", "instances": instances, "configuration_digests": configurationDigests})
	return response{Env: derived, Files: map[string]string{"docker-compose.yml": string(compose), "file-access.json": string(grantsRaw), "managed-instances.json": string(registry), "runtime-limits.json": string(limitsRaw)}}, nil
}
