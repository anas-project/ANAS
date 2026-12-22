//go:build linux

package runner

// TEST_CASES: GPD-T-027, GPD-T-028, GPD-T-037, GPD-T-040
import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
	gopeedconfig "github.com/anas-project/ANAS/modules/gopeed/config"
	"gopkg.in/yaml.v3"
)

const formalHookBridge = "172.30.250.1"
const formalHookOrigin = "https://172.30.250.1:18446"
const formalHookSource = "http://11.254.92.2:18080/"

func formalHookFixture() bool { return os.Getenv("ANAS_GOPEED_FORMAL_HOOK") == "1" }

func TestGopeedInstalledFormalHookPublish(t *testing.T) {
	if !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("new isolated formal-Hook guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// Only dependency endpoint declarations are fixtures. The Gopeed manifest,
// assets, Hook, Compose output and runtime restoration are actual source.
// This does not claim installation of the complete IAM/edge release stack.
func prepareFormalGopeedBundle(t *testing.T, workspace, root string) string {
	t.Helper()
	if !formalHookFixture() || workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 1000 || root != filepath.Join(workspace, "publication-bundle/modules") {
		t.Fatal("formal bundle scope")
	}
	dir := filepath.Join(root, "gopeed")
	if err := copyDir("/inputs/formal-gopeed", dir); err != nil {
		t.Fatal("copy actual Gopeed bundle", err)
	}
	bin := filepath.Join(dir, "hook/bin/linux-amd64/anas-hook")
	if os.MkdirAll(filepath.Dir(bin), 0700) != nil || copyFileMode("/inputs/bin/gopeed-hook", bin, 0700) != nil {
		t.Fatal("stage actual precompiled Hook")
	}
	write := func(path string, value any) {
		t.Helper()
		body, err := yaml.Marshal(value)
		if err != nil || os.WriteFile(path, body, 0600) != nil {
			t.Fatal("formal dependency input", err)
		}
	}
	for _, name := range []string{"traefik", "fixture_iam"} {
		d := filepath.Join(root, name)
		if os.MkdirAll(d, 0700) != nil {
			t.Fatal("dependency directory")
		}
		manifest := map[string]any{"api_version": "anas.module/v1", "kind": "Module", "name": name, "version": "1.0.0", "revision": 1, "status": "developing", "abi": map[string]any{"supports": []string{currentModuleABI}}, "runtime": map[string]any{"type": "builtin"}, "upgrade": map[string]any{"data_breaking": []string{}}}
		out := hookResponse{Env: map[string]string{}}
		if name == "traefik" {
			out.Env = map[string]string{"TRAEFIK_BASE_PORT": "443", "ANAS_TLS_CERTS_DIR": "/fixture/formal-transport", "ANAS_TLS_TRUST_BUNDLE_NAME": "cert.pem"}
			manifest["config"] = map[string]any{"defaults": map[string]any{"base_port": 443}, "types": map[string]string{"base_port": "int"}, "exports": []string{"ANAS_TLS_CERTS_DIR", "ANAS_TLS_TRUST_BUNDLE_NAME"}}
			if formalOriginFixture() {
				out.Env["TRAEFIK_BASE_PORT"] = "18447"
				manifest["config"].(map[string]any)["defaults"].(map[string]any)["base_port"] = 18447
			}
		} else {
			manifest["capabilities"] = map[string]any{"provides": []any{map[string]any{"name": "iam", "interfaces": []string{"oidc", "saml"}}}}
			manifest["config"] = map[string]any{"defaults": map[string]any{"samba_dc_app_filter": true}, "types": map[string]string{"samba_dc_app_filter": "bool"}, "exports": []string{"ANAS_IAM_BINDING__GOPEED__*", "SAMBA_DC_APP_FILTER", "SAMBA_DC_ADMIN_GROUP_NAME"}}
			out.Env = map[string]string{"SAMBA_DC_APP_FILTER": "true", "SAMBA_DC_ADMIN_GROUP_NAME": "Domain Admins"}
			for suffix, value := range map[string]string{"INTERFACE": "oidc", "OIDC_ISSUER_URL": formalHookOrigin + "/", "OIDC_DISCOVERY_URL": formalHookOrigin + "/.well-known/openid-configuration", "OIDC_CAEP_EVENTS": "session-revoked", "OIDC_LOGOUT_METHODS": "backchannel"} {
				out.Env["ANAS_IAM_BINDING__GOPEED__"+suffix] = value
			}
		}
		manifest["logic"] = map[string]any{"hook": map[string]any{"phases": []string{"calculate"}, "command": []string{"sh", "-c", "cat >/dev/null; cat response.json"}}}
		publicationWrite(t, filepath.Join(d, "response.json"), out)
		write(filepath.Join(d, "module.yml"), manifest)
	}
	policyRaw, err := os.ReadFile("/inputs/gopeed-policy.json")
	policy, decodeErr := gopeedconfig.Decode(policyRaw)
	if err != nil || decodeErr != nil {
		t.Fatal("formal policy source", err, decodeErr)
	}
	policy.ServiceAPIURL, policy.ServiceAPIWorkspace, policy.ServiceAPICredentialsDir = formalHookOrigin, "main", "/fixture/http-credentials/downloads"
	policy.MaxUsers, policy.MaxRunningUsers = 2, 2
	if os.Getenv("ANAS_RELEASE_RENAME") == "1" {
		policy.MaxUsers = 3
	}
	policy.RuntimeMemoryBudgetBytes, policy.ControllerMemoryLimitBytes = 640<<20, 128<<20
	policy.MinFreeBytes = 4 << 20
	policy.DefaultUserPolicy.MemoryLimitBytes, policy.DefaultUserPolicy.StorageQuotaBytes = 256<<20, 0
	policy.IdleTimeoutSeconds = 3600
	if formalOriginFixture() {
		policy.DomainPrefix = "gopeed"
	}
	// Only the public-share tests need per-person permission overrides.
	// Neither the overrides nor the bundle contain engine IDs or tokens.
	policy.Users = map[string]gopeedconfig.User{}
	if publicTargetsFixture() {
		policy.Users = map[string]gopeedconfig.User{"alice": {Anchor: fileAccessTestAnchor, Enabled: true}, "bob": {Anchor: multiHTTPAnchor, Enabled: true}}
	}
	if policy.Validate() != nil {
		t.Fatal("bounded formal policy")
	}
	raw, _ := json.Marshal(policy)
	values := map[string]any{}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &fields) != nil {
		t.Fatal("policy fields")
	}
	for key, body := range fields {
		if key == "default_user_policy" || key == "users" {
			values[key] = string(body)
		} else if len(body) > 0 && body[0] == '"' {
			var value string
			if json.Unmarshal(body, &value) != nil {
				t.Fatal("policy string")
			}
			values[key] = value
		} else {
			// YAML must carry exact whole numbers, not float64 scientific
			// notation produced by decoding JSON into map[string]any.
			var value int64
			if json.Unmarshal(body, &value) != nil {
				t.Fatal("policy integer")
			}
			values[key] = value
		}
	}
	desired := map[string]any{"module_source": "official", "global": map[string]any{"base_domain": "fixture.test", "email": "owner@fixture.test", "timezone": "UTC", "container_prefix": "admission_", "network_prefix": "admission_"}, "identity": map[string]any{"iam": map[string]any{"provider": "fixture_iam"}}, "modules": map[string]any{"sample_files": map[string]any{}, "gopeed": map[string]any{"config": values}}}
	source := filepath.Join(filepath.Dir(root), "formal-desired.yml")
	if releaseStackFixture() {
		prepareReleaseGopeedBundle(t, workspace, root, desired)
	}
	write(source, desired)
	return source
}

// Host listeners and the external edge network exist only INSIDE the checked
// disposable guest. Discovery is an explicit startup dependency double: it
// issues no tokens. Initial AD/LLNG/UI login is tested separately, and no new
// formal-origin login or full edge/IAM package acceptance is claimed here.
func startFormalHookTransport(t *testing.T) {
	t.Helper()
	if !formalHookFixture() || os.Geteuid() != 0 {
		t.Fatal("formal transport scope")
	}
	if releaseStackFixture() {
		startReleaseStackTransport(t)
		startFormalHookSource(t)
		return
	}
	recoverEdge := powerFixture() && os.Getenv("ANAS_POWER_EDGE") == "1"
	if !recoverEdge {
		if _, err := fileInstallDocker(t.Context(), nil, "network", "create", "--subnet", "172.30.250.0/24", "--gateway", formalHookBridge, "admission_traefik"); err != nil {
			t.Fatal("private formal edge", err)
		}
		t.Cleanup(func() { _, _ = fileInstallDocker(context.Background(), nil, "network", "rm", "admission_traefik") })
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(29), Subject: pkix.Name{CommonName: "isolated formal Hook transport"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP(formalHookBridge)}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if formalOriginFixture() {
		cert.DNSNames = []string{"gopeed.fixture.test"}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if recoverEdge {
		raw, e := os.ReadFile("/fixture/power-edge.key")
		if e != nil {
			t.Fatal(e)
		}
		key, e = x509.ParsePKCS1PrivateKey(raw)
		if e != nil {
			t.Fatal(e)
		}
		certificate, e = os.ReadFile("/fixture/formal-transport/cert.pem")
		if e != nil {
			t.Fatal(e)
		}
		block, _ := pem.Decode(certificate)
		if block == nil {
			t.Fatal("missing edge certificate")
		}
		der = block.Bytes
	} else {
		if powerFixture() && os.WriteFile("/fixture/power-edge.key", x509.MarshalPKCS1PrivateKey(key), 0600) != nil {
			t.Fatal("persist private guest edge key")
		}
		if os.Mkdir("/fixture/formal-transport", 0755) != nil || os.WriteFile("/fixture/formal-transport/cert.pem", certificate, 0644) != nil {
			t.Fatal("test TLS trust")
		}
	}
	coreCert, err := os.ReadFile("/etc/anas/http-tls/cert.pem")
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(coreCert) {
		t.Fatal("actual Core TLS trust")
	}
	coreURL, _ := url.Parse(httpFixtureAPI)
	relay := httputil.NewSingleHostReverseProxy(coreURL)
	forwardCore := relay.Director
	relay.Director = func(r *http.Request) {
		forwardCore(r)
		// The fixture terminates the external TLS endpoint and explicitly
		// addresses Core's separate loopback listener. Preserve that listener's
		// Host/port policy instead of asking it to accept the proxy's address.
		r.Host = coreURL.Host
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	relay.Transport = transport
	relay.ModifyResponse = recordPublishedCoreResponse
	t.Cleanup(transport.CloseIdleConnections)
	mux := http.NewServeMux()
	mux.Handle("/api/", relay)
	if formalOriginFixture() {
		mux.Handle("/", startPublishedIdentity(t, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}))
	} else {
		mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": formalHookOrigin + "/", "authorization_endpoint": formalHookOrigin + "/not-used/authorize", "token_endpoint": formalHookOrigin + "/not-used/token", "jwks_uri": formalHookOrigin + "/not-used/jwks", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
		})
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(formalHookBridge, "18446"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(mux)
	server.Listener.Close()
	server.Listener = listener
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	if !recoverEdge {
		startFormalHookSource(t)
	}
}

func enableGopeedGuestRouting(t *testing.T) {
	t.Helper()
	forwardPath := "/proc/sys/net/ipv4/ip_forward"
	forward, err := os.ReadFile(forwardPath)
	if err != nil || (string(forward) != "0\n" && string(forward) != "1\n") {
		t.Fatal("guest routing observation", err)
	}
	if string(forward) == "0\n" {
		if err := os.WriteFile(forwardPath, []byte("1\n"), 0644); err != nil {
			t.Fatal("guest-only routing", err)
		}
		t.Cleanup(func() {
			if err := os.WriteFile(forwardPath, forward, 0644); err != nil {
				t.Error("guest routing restoration", err)
			}
		})
	}
}

func startFormalHookSource(t *testing.T) {
	t.Helper()
	// The production engine deliberately blocks private/host destinations.
	// Use a separate guest-only peer with a public-shaped address, as the
	// existing network fixture does, rather than disabling that protection.
	const sourceNetwork, sourceContainer = "anas-gopeed-formal-source", "anas-gopeed-formal-source"
	if _, err := fileInstallDocker(t.Context(), nil, "network", "create", "--subnet", "11.254.92.0/24", sourceNetwork); err != nil {
		t.Fatal("bounded source network", err)
	}
	t.Cleanup(func() { _, _ = fileInstallDocker(context.Background(), nil, "network", "rm", sourceNetwork) })
	args := []string{"run", "-d", "--name", sourceContainer, "--network", sourceNetwork, "--ip", "11.254.92.2", "--user", "1000:1000", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--memory", "134217728", "--pids-limit", "128"}
	if gopeedHTTPSFixture() && publicReleaseFixture() {
		fixedTLSRelay(t, "11.254.92.1:19443", "127.0.0.1:19443")
		args = append(args, "--env=ANAS_GOPEED_TLS_SOURCE=1")
	}
	if releaseStackFixture() && os.Getenv("ANAS_RELEASE_SEED") == "1" {
		if os.Mkdir(btFixtureSourceRoot, 0755) != nil || os.Chown(btFixtureSourceRoot, 1000, 1000) != nil || os.WriteFile(filepath.Join(btFixtureSourceRoot, "release"), nil, 0600) != nil {
			t.Fatal("new BT source")
		}
		t.Cleanup(func() {
			if body, err := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl")); err == nil {
				_ = os.WriteFile("/fixture/logs/bt-source-requests.jsonl", body, 0600)
			}
			_ = os.RemoveAll(btFixtureSourceRoot)
		})
		args = append(args, "--env=ANAS_GOPEED_BT_SEEDING=1", "--env=ANAS_RELEASE_SEED=1", "--mount", "type=bind,src="+btFixtureSourceRoot+",dst=/bt-source")
	}
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		if os.Mkdir(partialSourceRoot, 0755) != nil || os.Chown(partialSourceRoot, 1000, 1000) != nil {
			t.Fatal("copy source")
		}
		t.Cleanup(func() { _ = os.RemoveAll(partialSourceRoot) })
		args = append(args, "--mount", "type=bind,src="+partialSourceRoot+",dst=/partial-source")
	}
	args = append(args, "--entrypoint", "/fixture-test", "anas-gopeed-admission:fixture", "-test.run=^TestGopeedAdmissionHTTPSource$")
	if _, err := fileInstallDocker(t.Context(), nil, args...); err != nil {
		t.Fatal("bounded source", err)
	}
	t.Cleanup(func() { _, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", sourceContainer) })
	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	adRecoveryWait(t, "bounded formal source", 10*time.Second, func() bool {
		res, err := client.Get(formalHookSource + "published-source-check.bin")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, int64(len(admissionContent())+1)))
		return err == nil && res.StatusCode == 200 && bytes.Equal(body, admissionContent())
	})
}

func verifyFormalGopeedArtifact(t *testing.T, workspace, id string) {
	t.Helper()
	dir := filepath.Join(deploymentArtifactDir(stateDir(workspace), id), "modules/gopeed")
	manifest, hook := "/inputs/formal-gopeed/module.yml", "/inputs/bin/gopeed-hook"
	if powerFixture() && os.Getenv("ANAS_POWER_REBOOT") == "1" {
		manifest, hook = "/inputs/upgrade/gopeed/module.yml", "/inputs/upgrade/hook"
	}
	for _, pair := range [][2]string{{"module.yml", manifest}, {hookBinaryName, hook}} {
		got, e := os.ReadFile(filepath.Join(dir, pair[0]))
		want, e2 := os.ReadFile(pair[1])
		if e != nil || e2 != nil || !bytes.Equal(got, want) {
			t.Fatal("formal Module/Hook substituted", pair[0])
		}
	}
	for _, name := range []string{"managed-instances.json", "file-access.json", "runtime-limits.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal("unexpected preconfigured instance artifact", name)
		}
	}
	for _, name := range []string{"user-instance.json", "docker-compose.yml"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(body) == 0 {
			t.Fatal("formal output missing", name)
		}
	}
	body, err := os.ReadFile(filepath.Join(dir, hookBinaryName))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("REAL_GOPEED_HOOK_ARTIFACT_VERIFIED sha256=%x", sha256.Sum256(body))
	waitForPublishedGateway(t)
}

func waitForPublishedGateway(t *testing.T) {
	t.Helper()
	// Check the real gateway container, not the obsolete fixture service.
	// Core also checks Docker health before renewing owner receipts. The
	// HTTP endpoint can be ready before the first 30-second container probe.
	adRecoveryWait(t, "formal gateway health", 75*time.Second, func() bool {
		health, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Health.Status}}", "admission_gopeed")
		if err != nil || strings.TrimSpace(string(health)) != "healthy" {
			return false
		}
		body, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{(index .NetworkSettings.Networks \"admission_traefik\").IPAddress}}", "admission_gopeed")
		ip := strings.TrimSpace(string(body))
		if err != nil || net.ParseIP(ip) == nil {
			return false
		}
		client := &http.Client{Timeout: time.Second}
		res, err := client.Get("http://" + ip + ":8080/_anas/health")
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 200
	})
	if data, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.HostConfig.Privileged}} {{.HostConfig.ReadonlyRootfs}} {{json .Config.Entrypoint}}", "admission_gopeed"); err != nil || strings.TrimSpace(string(data)) != `false true ["/anas-gopeed"]` {
		t.Fatal("formal gateway execution differs from Module", err)
	}
}

// Read only the two expected directory anchors in this disposable guest.
// Never obtain an engine number or a credential from the browser.
func publishedOwners(t *testing.T, workspace string) [2]userinstance.Record {
	t.Helper()
	if !formalHookFixture() || workspace != dockerFileFixture+"/workspace" && !(os.Getenv("ANAS_RELEASE_COPY") == "1" && workspace == dockerFileFixture+"/empty-restore") {
		t.Fatal("formal owner scope")
	}
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
	if err != nil {
		t.Fatal("missing first-visit registrations")
	}
	reg, err := userinstance.DecodeRegistry(raw, "gopeed")
	if err != nil || len(reg.People) != 2 {
		t.Fatal("expected exactly two registrations")
	}
	var owners [2]userinstance.Record
	for i, anchor := range []string{fileAccessTestAnchor, multiHTTPAnchor} {
		r := reg.People[anchor]
		owner, err := reg.ReadyOwner(r.ID, 2)
		if err != nil || owner != anchor || r.Disabled {
			t.Fatal("unexpected ownership or incomplete provisioning")
		}
		owners[i] = r
	}
	if owners[0].TokenDigest == owners[1].TokenDigest {
		t.Fatal("shared engine credential")
	}
	return owners
}

func publishedBinding(t *testing.T, workspace string, i int) fileaccess.RuntimeBinding {
	t.Helper()
	r := publishedOwners(t, workspace)[i]
	active, err := loadActiveState(stateDir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), active.ActiveDeployment))
	if err != nil {
		t.Fatal(err)
	}
	set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, "gopeed", r.ID)[1], "runtime-binding.json"))
	anchor := []string{fileAccessTestAnchor, multiHTTPAnchor}[i]
	public := publicTargetsFixture() && active.ActiveDeployment != "dep-admission"
	if err != nil || userinstance.VerifyFileReceipt(m, "gopeed", anchor, r.ID, 1000, set) != nil || len(set.Bindings) == 0 || set.Bindings[0].Request.Spec.Scope != "personal" || set.Bindings[0].Request.Spec.Target != "/downloads" || (public && len(set.Bindings) != 2) || (!public && len(set.Bindings) != 1) {
		t.Fatal("published receipt does not match active owner")
	}
	return set.Bindings[0]
}

// Only the root test observer inside the disposable guest reads the engine
// config to exercise its private socket. Neither the token nor its source
// bytes are part of test output, command arguments or browser evidence.
func publishedEngineToken(t *testing.T, workspace string, r userinstance.Record) string {
	t.Helper()
	if !formalHookFixture() || os.Geteuid() != 0 || workspace != dockerFileFixture+"/workspace" || !userinstance.ValidID(r.ID) {
		t.Fatal("unexpected credential scope")
	}
	name := filepath.Join(instanceRoots(workspace, "gopeed", r.ID)[1], "config.json")
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 || info.Size() > 65536 {
		t.Fatal("untrusted engine configuration")
	}
	var cfg struct {
		Token string `json:"apiToken"`
	}
	body, err := os.ReadFile(name)
	if err != nil || json.Unmarshal(body, &cfg) != nil || len(cfg.Token) != 64 || userinstance.TokenDigest(cfg.Token) != r.TokenDigest {
		t.Fatal("engine token does not match registration")
	}
	return cfg.Token
}
