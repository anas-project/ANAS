//go:build linux

package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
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
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleaudit"
	"github.com/anas-project/ANAS/internal/consoleauth"
	"github.com/anas-project/ANAS/internal/consolestate"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
	"github.com/go-jose/go-jose/v4"
)

const httpFixtureInstance = "u-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const httpFixtureEngine = "engine_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const httpFixtureIssuer = "https://127.0.0.1:18444"
const httpFixtureOrigin = "https://127.0.0.1:18445"
const httpFixtureAPI = "https://127.0.0.1:18443"

// TEST_CASES: GPD-T-007, GPD-T-008, GPD-T-010, GPD-T-011, GPD-T-012, GPD-T-017, GPD-T-040
// Real anasd and gateway binaries, real TLS/HTTP, Docker and installed hostd.
// The signed OIDC issuer and person are explicitly synthetic, not an IAM UI.
func TestGopeedInstalledHTTPGateway(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new native HTTP VM required")
	}
	pid1, err := os.ReadFile("/proc/1/comm")
	cloud, e := os.ReadFile("/var/lib/cloud/data/instance-id")
	if err != nil || e != nil || strings.TrimSpace(string(pid1)) != "systemd" || !strings.HasPrefix(string(cloud), "anas-fa-native-") {
		t.Fatal("not isolated systemd")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func configureHTTPGatewayCompose(t *testing.T, workspace string, compose map[string]any, ipc string) *deployment.UserInstanceTemplate {
	t.Helper()
	raw, err := os.ReadFile("/inputs/gopeed-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	policy.Users = map[string]config.User{"fixture": {Anchor: fileAccessTestAnchor, Enabled: true}}
	policy.MaxUsers = 1
	policy.MaxRunningUsers = 1
	policy.StartupTimeoutSeconds = 180
	policy.MinFreeBytes = 1 << 20
	policy.DefaultUserPolicy.StorageQuotaBytes = 0
	policy.DefaultUserPolicy.MemoryLimitBytes = 256 << 20
	policy.ControllerMemoryLimitBytes = 128 << 20
	policy.RuntimeMemoryBudgetBytes = 512 << 20
	if multiHTTPFixture() {
		policy.Users["second"] = config.User{Anchor: multiHTTPAnchor, Enabled: true}
		policy.MaxUsers = 2
		// Test the count limit first while memory independently admits both.
		policy.RuntimeMemoryBudgetBytes = 640 << 20
		policy.IdleTimeoutSeconds = 3600
	}
	if llngUIFixture() {
		policy.MaxRunningUsers = 2
	}
	if bandwidthFixture() {
		configureBandwidthPolicy(&policy)
	}
	if formalHookFixture() {
		policy.Users = map[string]config.User{}
		policy.MinFreeBytes = 4 << 20
	}
	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}
	c := gateway.Config{Origin: httpFixtureOrigin, Policy: policy, OIDC: iamoidc.OIDCConfig{Issuer: httpFixtureIssuer, ClientID: "anas-gopeed", Callback: httpFixtureOrigin + "/oidc/callback"}, StateDirectory: "/state/auth", CAFile: "/run/anas/fixture-ca.pem", ServiceOrigin: httpFixtureAPI, Workspace: "main", DeploymentID: "dep-admission", DeploymentFile: "/run/anas/gopeed/controller/deployment-id", TokenFile: "/run/anas/service/token", Instances: []gateway.Instance{{Anchor: fileAccessTestAnchor, ID: httpFixtureInstance, Socket: "/run/anas/engines/" + httpFixtureInstance + "/api.sock", Token: admissionToken}}}
	if publicTargetsFixture() {
		c.ServiceOrigin = "https://127.0.0.1:18448"
	}
	if llngUIFixture() {
		c.OIDC.Issuer = httpFixtureIssuer + "/"
	}
	if multiHTTPFixture() {
		c.Instances = append(c.Instances, gateway.Instance{Anchor: multiHTTPAnchor, ID: multiHTTPInstance, Socket: "/run/anas/engines/" + multiHTTPInstance + "/api.sock", Token: multiHTTPToken})
	}
	controllerDir := filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission/gopeed/controller")
	stateDir := filepath.Join(workspace, "data/gopeed/control")
	if formalHookFixture() {
		stateDir = filepath.Join(workspace, "data/gopeed/controller")
	}
	for _, dir := range []string{controllerDir, stateDir} {
		if os.MkdirAll(dir, 0700) != nil {
			t.Fatal("gateway directories")
		}
	}
	if formalHookFixture() {
		c.Automatic = true
		c.Instances = []gateway.Instance{}
	} else {
		// The synthetic preconfigured controller still uses the same read-only
		// projections as the service. Its JSON contains only token digests.
		dir := filepath.Join(controllerDir, "tokens")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for i, v := range c.Instances {
			if err := userinstance.ProjectToken(dir, "gopeed", v.Anchor, v.ID, v.Token); err != nil {
				t.Fatal("fixture projection", err)
			}
			c.Instances[i].TokenDigest = userinstance.TokenDigest(v.Token)
		}
	}
	if applyPublishFixture() && !selectiveApplyFixture() {
		upload := 2 << 20
		if releaseStackFixture() && os.Getenv("ANAS_RELEASE_DUAL_UPLOAD") == "1" {
			upload = dualUploadBudget
		}
		body, _ := json.Marshal(map[string]any{"global": map[string]int{"download": 6 << 20, "upload": upload}, "default": map[string]int{"download": 8 << 20, "upload": 1 << 20}, "users": map[string]any{multiHTTPAnchor: map[string]int{"download": 7 << 20, "upload": 512 << 10}}})
		if err := os.WriteFile(filepath.Join(stateDir, "engine-rates.json"), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	body, _ := json.Marshal(c)
	if os.WriteFile(filepath.Join(controllerDir, "config.json"), body, 0600) != nil || os.WriteFile(filepath.Join(controllerDir, "deployment-id"), []byte("dep-admission"), 0600) != nil {
		t.Fatal("gateway wiring")
	}
	compose["services"].(map[string]any)["gateway"] = map[string]any{
		"image": "anas-gopeed-admission:fixture", "user": "1000:1000", "network_mode": "host", "read_only": true, "cap_drop": []string{"ALL"}, "security_opt": []string{"no-new-privileges:true"}, "restart": "no", "entrypoint": []string{"/anas-gopeed"}, "command": []string{"/run/anas/gopeed/controller/config.json"},
		"volumes": []any{fileInstallBind(stateDir, "/state", false), fileInstallBind(controllerDir, "/run/anas/gopeed/controller", true), fileInstallBind("/fixture/http-credentials/downloads", "/run/anas/service", true), fileInstallBind("/etc/anas/http-tls/cert.pem", "/run/anas/fixture-ca.pem", true), fileInstallBind(filepath.Join(workspace, "data/gopeed/configs", httpFixtureInstance), "/run/anas/file-bindings/"+httpFixtureInstance, true), fileInstallBind(ipc, "/run/anas/engines/"+httpFixtureInstance, true)},
	}
	if formalHookFixture() {
		u := firstVisitTemplate(t, workspace, policy)
		services := compose["services"].(map[string]any)
		service := services["gateway"].(map[string]any)
		root := filepath.Join(dataDir(workspace), ".user-instances/gopeed")
		// The preliminary loopback issuer is distinct from the published
		// LLNG issuer. Preserve both revocation journals independently.
		loopbackAuth := filepath.Join(workspace, "data/gopeed/control/auth")
		// Precreate the bind destination as well. Otherwise Docker leaves a
		// root-owned mount point in the published controller state.
		for _, dir := range []string{loopbackAuth, filepath.Join(stateDir, "auth")} {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal("issuer state", err)
			}
		}
		service["volumes"] = append(service["volumes"].([]any)[:4],
			fileInstallBind(loopbackAuth, "/state/auth", false),
			fileInstallBind(filepath.Join(root, "tokens"), "/run/anas/instance-tokens", true),
			fileInstallBind(filepath.Join(root, "configs"), "/run/anas/file-bindings", true),
			fileInstallBind(filepath.Join(root, "registry.json"), "/run/anas/instance-registry.json", true),
			fileInstallBind(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications"), "/run/anas/engines", true))
		helper := services["prepare"].(map[string]any)
		delete(services, "prepare")
		helper["image"] = u.Image
		helper["pull_policy"] = "never"
		services[u.Guard.PreparationService] = helper
		return u
	}
	if multiHTTPFixture() {
		service := compose["services"].(map[string]any)["gateway"].(map[string]any)
		service["volumes"] = append(service["volumes"].([]any), fileInstallBind(filepath.Join(workspace, "data/gopeed/configs", multiHTTPInstance), "/run/anas/file-bindings/"+multiHTTPInstance, true), fileInstallBind(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", multiHTTPInstance), "/run/anas/engines/"+multiHTTPInstance, true))
	}
	return nil
}

func TestGopeedHTTPConsoleInitialize(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_HTTP_INIT") != "1" {
		return
	}
	if os.Geteuid() != 0 {
		t.Fatal("initializer identity")
	}
	marker, _ := os.ReadFile("/run/anas-fileaccess-install/marker")
	if string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" {
		t.Fatal("not fixture")
	}
	journal, err := audit.Open("/fixture/http-console")
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	state, err := consolestate.Open(t.Context(), "/fixture/http-console", consoleaudit.StateSink{Writer: journal})
	if err != nil {
		t.Fatal(err)
	}
	auth, err := consoleauth.Open("/fixture/http-console", consoleaudit.AuthSink{Writer: journal, Actor: "fixture-provisioning"}, consoleauth.StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetOwnerPassword(t.Context(), "Disposable-Owner-Fixture-Only-2026!"); err != nil {
		t.Fatal(err)
	}
	for _, next := range []consolestate.State{consolestate.StateEnrollment, consolestate.StateFull} {
		if _, err := state.Transition(t.Context(), next, "fixture-provisioning"); err != nil {
			t.Fatal(err)
		}
	}
}

type httpOIDCFixture struct {
	mu    sync.Mutex
	key   *rsa.PrivateKey
	codes map[string]struct {
		nonce, challenge, anchor string
		authTime                 int64
	}
}

func (f *httpOIDCFixture) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: f.key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(claims)
	signed, err := signer.Sign(body)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func (f *httpOIDCFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		json.NewEncoder(w).Encode(map[string]any{"issuer": httpFixtureIssuer, "authorization_endpoint": httpFixtureIssuer + "/authorize", "token_endpoint": httpFixtureIssuer + "/token", "jwks_uri": httpFixtureIssuer + "/jwks", "end_session_endpoint": httpFixtureIssuer + "/logout", "id_token_signing_alg_values_supported": []string{"RS256"}})
	case "/jwks":
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &f.key.PublicKey, KeyID: "fixture", Use: "sig", Algorithm: "RS256"}}})
	case "/token":
		if r.ParseForm() != nil {
			w.WriteHeader(400)
			return
		}
		f.mu.Lock()
		code, ok := f.codes[r.PostForm.Get("code")]
		delete(f.codes, r.PostForm.Get("code"))
		f.mu.Unlock()
		digest := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(digest[:]) != code.challenge || r.PostForm.Get("client_id") != "anas-gopeed" || r.PostForm.Get("redirect_uri") != httpFixtureOrigin+"/oidc/callback" {
			w.WriteHeader(400)
			return
		}
		now := time.Now().Unix()
		token := f.sign(t, map[string]any{"iss": httpFixtureIssuer, "sub": code.anchor, "aud": "anas-gopeed", "iat": now, "exp": now + 3600, "auth_time": code.authTime, "sid": "fixture-session-" + code.anchor, "nonce": code.nonce})
		json.NewEncoder(w).Encode(map[string]string{"id_token": token, "access_token": "synthetic-oidc-access", "token_type": "Bearer"})
	default:
		w.WriteHeader(404)
	}
}

func exerciseGopeedHTTPProcesses(t *testing.T, workspace string, child *exec.Cmd) ([]byte, error) {
	t.Helper()
	// Root provisions only this newly checked VM. Product processes remain UID
	// 1000; TLS and service authority remain root-controlled outside workspace.
	for _, dir := range []string{filepath.Join(workspace, ".anas"), "/fixture/http-console", "/fixture/http-credentials"} {
		owner := 0
		if strings.HasPrefix(dir, workspace+"/") {
			owner = 1000
		}
		if os.MkdirAll(dir, 0700) != nil || os.Chown(dir, owner, owner) != nil {
			t.Fatal("HTTP scope directories")
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "isolated test TLS"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, BasicConstraintsValid: true, IsCA: false, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if os.Mkdir("/etc/anas/http-tls", 0755) != nil || os.WriteFile("/etc/anas/http-tls/cert.pem", certPEM, 0644) != nil || os.Chmod("/etc/anas/http-tls/cert.pem", 0644) != nil || os.WriteFile("/etc/anas/http-tls/key.pem", keyPEM, 0600) != nil || os.Chmod("/etc/anas/http-tls/key.pem", 0600) != nil || os.Chown("/etc/anas/http-tls/key.pem", 0, 0) != nil {
		t.Fatal("root TLS fixture")
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(certPEM)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}, Timeout: 190 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	fixture := &httpOIDCFixture{key: key, codes: map[string]struct {
		nonce, challenge, anchor string
		authTime                 int64
	}{}}
	serveTLS := func(address string, handler http.Handler) *httptest.Server {
		t.Helper()
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewUnstartedServer(handler)
		server.Listener.Close()
		server.Listener = listener
		server.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
		server.StartTLS()
		t.Cleanup(server.Close)
		return server
	}
	if llngUIFixture() {
		setupInstalledLLNG(t)
		backend, _ := url.Parse("http://127.0.0.1:18088")
		realIssuer := httputil.NewSingleHostReverseProxy(backend)
		serveTLS("127.0.0.1:18444", realIssuer)
	} else {
		serveTLS("127.0.0.1:18444", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fixture.serve(t, w, r) }))
	}
	target, _ := url.Parse("http://127.0.0.1:8080")
	proxy := httputil.NewSingleHostReverseProxy(target)
	var recovery *adRecoveryDelivery
	var applicationProxy http.Handler = proxy
	if adRecoveryFixture() {
		recovery = &adRecoveryDelivery{}
		applicationProxy = recovery.handler(proxy)
	}
	serveTLS("127.0.0.1:18445", applicationProxy)
	if publicTargetsFixture() {
		serveTLS("127.0.0.1:18448", publicInitialCoreProxy(t, client.Transport))
	}
	original, err := os.ReadFile("/etc/anas/anasd.yml")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(original), "mode: loopback\n", "mode: loopback\nport: 18443\n", 1)
	body = strings.Replace(body, "console_store: /fixture/admission-console", "console_store: /fixture/http-console", 1)
	body += "tls:\n  temporary:\n    certificate: /etc/anas/http-tls/cert.pem\n    private_key: /etc/anas/http-tls/key.pem\n    ip_addresses: [127.0.0.1]\nservice_api:\n  credentials_dir: /fixture/http-credentials\n  clients:\n    - id: downloads\n      enabled: true\n      uid: 1000\n      gid: 1000\n      grants:\n        - permission: runtime.instances.control\n          workspace: main\n          resources: [gopeed]\n"
	if os.Getenv("ANAS_RELEASE_COPY") == "1" {
		body += "    - id: restored-downloads\n      enabled: true\n      uid: 1000\n      gid: 1000\n      grants:\n        - permission: runtime.instances.control\n          workspace: restored\n          resources: [gopeed]\n"
	}
	if hermesFixture() {
		for _, ws := range []string{"main", "restored"} {
			id := "dashboards"
			if ws == "restored" {
				if os.Getenv("ANAS_RELEASE_COPY") != "1" {
					continue
				}
				id = "restored-dashboards"
			}
			body += "    - id: " + id + "\n      enabled: true\n      uid: 1000\n      gid: 1000\n      grants:\n        - permission: runtime.instances.control\n          workspace: " + ws + "\n          resources: [hermes]\n"
		}
	}
	writeAuthority := func(enabled bool) {
		t.Helper()
		value := body
		if !enabled {
			value = strings.Replace(value, "enabled: true", "enabled: false", 1)
		}
		path := "/etc/anas/anasd.yml.next"
		if os.WriteFile(path, []byte(value), 0600) != nil || os.Chmod(path, 0600) != nil || os.Chown(path, 0, 0) != nil || os.Rename(path, "/etc/anas/anasd.yml") != nil {
			t.Fatal("fixture authority")
		}
	}
	writeAuthority(true)
	init := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestGopeedHTTPConsoleInitialize$")
	init.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "ANAS_GOPEED_HTTP_INIT=1", "HOME=" + workspace}
	init.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 0, Gid: 0, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("offline console preparation: %v %s", err, output)
	}
	daemon := exec.CommandContext(t.Context(), "/inputs/bin/anasd", "--config", "/etc/anas/anasd.yml")
	daemon.Env = []string{"PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin", "HOME=/fixture/http-console", "DOCKER_HOST=unix:///run/docker.sock"}
	daemon.SysProcAttr = init.SysProcAttr
	daemonLog, err := os.OpenFile("/fixture/anasd-http.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer daemonLog.Close()
	daemon.Stdout = daemonLog
	daemon.Stderr = daemonLog
	wait := func(reason string, timeout time.Duration, check func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for !check() {
			if time.Now().After(deadline) || t.Context().Err() != nil {
				t.Fatal(reason)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	childLog, err := os.OpenFile("/fixture/http-core.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer childLog.Close()
	child.Stdout = childLog
	child.Stderr = childLog
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	childDone := make(chan error, 1)
	go func() { childDone <- child.Wait() }()
	defer func() {
		os.WriteFile(filepath.Join(workspace, "http-finished"), []byte("done"), 0600)
		select {
		case <-childDone:
		case <-time.After(35 * time.Second):
			child.Process.Kill()
			<-childDone
			t.Error("Core cleanup timeout")
		}
		if adUIFixture() && t.Failed() {
			// Preserve the actual failed phase before the disposable workspace
			// is removed. Never print raw fixture authentication/configuration.
			if raw, err := os.ReadFile("/fixture/http-core.log"); err == nil {
				_ = os.WriteFile("/fixture/logs/ad-core-private.log", raw, 0600)
			}
		}
	}()
	preparationBudget := 150 * time.Second
	if adUIFixture() {
		preparationBudget = 360 * time.Second
	}
	wait("Core preparation did not finish", preparationBudget, func() bool {
		_, e := os.Stat(filepath.Join(workspace, "http-prepared"))
		if e == nil {
			return true
		}
		select {
		case err := <-childDone:
			childDone <- err
			raw, _ := os.ReadFile("/fixture/http-core.log")
			t.Fatalf("Core preparation exited: %v %s", err, raw)
		default:
		}
		return false
	})
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	daemonDone := make(chan error, 1)
	go func() { daemonDone <- daemon.Wait() }()
	defer func() {
		daemon.Process.Signal(syscall.SIGTERM)
		select {
		case <-daemonDone:
		case <-time.After(12 * time.Second):
			daemon.Process.Kill()
			<-daemonDone
			t.Error("daemon failed to drain")
		}
	}()
	defer func() {
		if t.Failed() {
			raw, _ := os.ReadFile("/fixture/anasd-http.log")
			t.Logf("actual anasd diagnostic: %s", raw)
			raw, _ = fileInstallDocker(context.Background(), nil, "logs", "--tail", "30", "admission_gopeed-gateway-1")
			t.Logf("actual gateway diagnostic: %s", raw)
		}
	}()
	tokenPath := "/fixture/http-credentials/downloads/token"
	wait("anasd did not deliver service token", 20*time.Second, func() bool { b, e := os.ReadFile(tokenPath); return e == nil && len(bytes.TrimSpace(b)) > 20 })
	if os.WriteFile(filepath.Join(workspace, "http-service-ready"), []byte("ready"), 0600) != nil {
		t.Fatal("service ready")
	}
	runtimeClient, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: "dep-admission", TokenFile: tokenPath, HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, cookie *http.Cookie, input string, headers map[string]string) (int, []byte, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, httpFixtureOrigin+path, strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("gateway HTTP transport", err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, raw, res.Header
	}
	wait("gateway did not become ready", 25*time.Second, func() bool {
		res, err := client.Get("http://127.0.0.1:8080/_anas/health")
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 200
	})
	var state engineRuntime.Result
	if formalHookFixture() {
		raw, e := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances/gopeed/registry.json"))
		reg, decodeErr := userinstance.DecodeRegistry(raw, "gopeed")
		if e != nil || decodeErr != nil || len(reg.People) != 0 {
			t.Fatal("expected empty registry before IAM login")
		}
	} else {
		state, err = runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 60)
		if err != nil || state.State != "created" {
			t.Fatal("actual anasd service inspection", state, err)
		}
	}
	if code, _, _ := call("GET", "/api/v1/tasks", nil, "", nil); code != 401 {
		t.Fatal("anonymous engine access")
	}
	if llngUIFixture() {
		exerciseInstalledLLNGUI(t, workspace, runtimeClient, certPEM, recovery)
		if os.WriteFile(filepath.Join(workspace, "http-finished"), []byte("real-iam-ui-verified"), 0600) != nil {
			t.Fatal("finish marker")
		}
		select {
		case err = <-childDone:
			childDone <- err
		case <-time.After(35 * time.Second):
			t.Fatal("Core cleanup did not finish")
		}
		output, _ := os.ReadFile("/fixture/http-core.log")
		return output, err
	}
	exchangeSubject := func(anchor string, authTime int64, reject bool) *http.Cookie {
		t.Helper()
		code, _, headers := call("GET", "/oidc/login", nil, "", nil)
		if code != 303 {
			t.Fatal("login start", code)
		}
		u, err := url.Parse(headers.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" {
			t.Fatal("PKCE missing")
		}
		randomCode := make([]byte, 24)
		rand.Read(randomCode)
		value := base64.RawURLEncoding.EncodeToString(randomCode)
		fixture.mu.Lock()
		fixture.codes[value] = struct {
			nonce, challenge, anchor string
			authTime                 int64
		}{q.Get("nonce"), q.Get("code_challenge"), anchor, authTime}
		fixture.mu.Unlock()
		response := &http.Response{Header: headers}
		var flow *http.Cookie
		for _, c := range response.Cookies() {
			if c.Name == "__Host-gopeed-flow" {
				flow = c
			}
		}
		if flow == nil {
			t.Fatal("flow cookie")
		}
		code, _, headers = call("GET", "/oidc/callback?"+url.Values{"state": {q.Get("state")}, "code": {value}}.Encode(), flow, "", nil)
		if reject {
			if code != 401 {
				t.Fatal("invalid OIDC subject accepted", code)
			}
			for _, c := range (&http.Response{Header: headers}).Cookies() {
				if c.Name == "__Host-gopeed-session" && c.Value != "" {
					t.Fatal("session issued to an invalid subject")
				}
			}
			return nil
		}
		if code != 303 {
			t.Fatal("verified callback", code)
		}
		response.Header = headers
		for _, c := range response.Cookies() {
			if c.Name == "__Host-gopeed-session" {
				if !c.Secure || !c.HttpOnly {
					t.Fatal("session flags")
				}
				return c
			}
		}
		t.Fatal("no session")
		return nil
	}
	loginAs := func(anchor string, authTime int64) *http.Cookie { return exchangeSubject(anchor, authTime, false) }
	if multiHTTPFixture() {
		for _, subject := range []string{"alice", "alice@example.test", "00000000-0000-0000-0000-000000000000"} {
			exchangeSubject(subject, time.Now().Unix(), true)
		}
		t.Log("OIDC_INVALID_SUBJECTS_DENIED count=3")
		exerciseGopeedMultiHTTP(t, workspace, fixture, client, runtimeClient, call, loginAs)
		if os.WriteFile(filepath.Join(workspace, "http-finished"), []byte("multi-verified"), 0600) != nil {
			t.Fatal("finish marker")
		}
		select {
		case err = <-childDone:
			childDone <- err
		case <-time.After(35 * time.Second):
			t.Fatal("Core cleanup did not finish")
		}
		output, _ := os.ReadFile("/fixture/http-core.log")
		return output, err
	}
	login := func(authTime int64) *http.Cookie { return loginAs(fileAccessTestAnchor, authTime) }
	cookie := login(time.Now().Add(-time.Minute).Unix())
	oldServiceToken, err := os.ReadFile(tokenPath)
	if err != nil {
		t.Fatal("read initial delivered token")
	}
	writeAuthority(false)
	if _, err := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 30); err != engineRuntime.ErrDenied {
		t.Fatal("live service revocation accepted", err)
	}
	if code, _, _ := call("GET", "/api/v1/info", cookie, "", nil); code != 503 {
		t.Fatal("gateway bypassed revoked service grant", code)
	}
	writeAuthority(true)
	oldRequest, err := http.NewRequestWithContext(t.Context(), "POST", httpFixtureAPI+"/api/v1/service/workspaces/main/applications/gopeed/instances/"+httpFixtureInstance+"/actions/inspect", strings.NewReader(`{"deployment_id":"dep-admission","request_id":"revoked-credential-check","timeout_seconds":30}`))
	if err != nil {
		t.Fatal(err)
	}
	oldRequest.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(oldServiceToken)))
	oldRequest.Header.Set("Content-Type", "application/json")
	oldResponse, err := client.Do(oldRequest)
	if err != nil {
		t.Fatal("withdrawn credential transport", err)
	}
	oldResponse.Body.Close()
	if oldResponse.StatusCode != 401 && oldResponse.StatusCode != 403 {
		t.Fatal("reenabling resurrected the withdrawn token", oldResponse.StatusCode)
	}
	// Actual Manager maintenance rotates a disabled credential; do not invoke
	// a private reconcile hook or weaken invalidation merely to speed up E2E.
	wait("fresh service credential was not delivered", 45*time.Second, func() bool {
		current, e := os.ReadFile(tokenPath)
		return e == nil && !bytes.Equal(current, oldServiceToken)
	})
	before, err := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 60)
	if err != nil || before.State != "created" || before.Generation != state.Generation {
		t.Fatal("revoked grant started engine", err)
	}
	if code, _, _ := call("GET", "/api/v1/info", cookie, "", map[string]string{"X-ANAS-User": "foreign", "X-Api-Token": "wrong"}); code != 200 {
		t.Fatal("real gateway wake", code)
	}
	if code, _, _ := call("POST", "/api/v1/config", cookie, `{}`, map[string]string{"Origin": httpFixtureOrigin}); code != 403 {
		t.Fatal("managed write bypass")
	}
	if code, _, _ := call("POST", "/api/v1/tasks", cookie, `{}`, nil); code != 403 {
		t.Fatal("CSRF origin bypass")
	}
	create := `{"req":{"url":"http://11.254.91.2:18080/admission.bin"},"opts":{"name":"admission.bin","path":"/downloads"}}`
	code, raw, _ := call("POST", "/api/v1/tasks", cookie, create, map[string]string{"Origin": httpFixtureOrigin, "Content-Type": "application/json"})
	var result struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	var task string
	if code != 200 || json.Unmarshal(raw, &result) != nil || result.Code != 0 || json.Unmarshal(result.Data, &task) != nil || task == "" {
		t.Fatal("gateway real download submission", code)
	}
	wait("gateway download incomplete", 40*time.Second, func() bool {
		code, raw, _ := call("GET", "/api/v1/tasks/"+task, cookie, "", nil)
		var v struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		return code == 200 && json.Unmarshal(raw, &v) == nil && v.Data.Status == "done"
	})
	csrf := func(c *http.Cookie) string {
		t.Helper()
		code, raw, _ := call("GET", "/_anas/session", c, "", nil)
		var v struct {
			CSRF string `json:"csrf_token"`
		}
		if code != 200 || json.Unmarshal(raw, &v) != nil || v.CSRF == "" {
			t.Fatal("session introspection")
		}
		return v.CSRF
	}
	code, _, _ = call("POST", "/oidc/logout", cookie, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(cookie)})
	if code != 200 {
		t.Fatal("ordinary logout", code)
	}
	if code, _, _ := call("GET", "/api/v1/tasks", cookie, "", nil); code != 401 {
		t.Fatal("logged-out cookie retained")
	}
	running, err := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 60)
	if err != nil || !running.Ready() {
		t.Fatal("ordinary logout stopped work", err)
	}
	cookie = login(time.Now().Add(-time.Minute).Unix())
	cutoff := time.Now().Add(-time.Second).Unix()
	event := fixture.sign(t, map[string]any{"iss": httpFixtureIssuer, "sub": fileAccessTestAnchor, "aud": "anas-gopeed", "iat": time.Now().Unix(), "jti": "fixture-policy-revoke", "sub_id": map[string]string{"format": "iss_sub", "iss": httpFixtureIssuer, "sub": fileAccessTestAnchor}, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}, "https://schemas.openid.net/secevent/caep/event-type/session-revoked": map[string]any{"initiating_entity": "policy", "event_timestamp": cutoff}}})
	code, _, _ = call("POST", "/oidc/backchannel-logout", nil, url.Values{"logout_token": {event}}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if code != 200 {
		t.Fatal("policy notification", code)
	}
	wait("actual revocation worker did not stop instance", 60*time.Second, func() bool {
		v, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 30)
		return e == nil && v.Stopped()
	})
	if code, _, _ := call("GET", "/api/v1/tasks", cookie, "", nil); code != 401 {
		t.Fatal("old policy session retained")
	}
	cookie = login(time.Now().Unix())
	if code, _, _ := call("GET", "/api/v1/tasks", cookie, "", nil); code != 403 {
		t.Fatal("policy latch bypassed", code)
	}
	wait("stop acknowledgment not persisted", 10*time.Second, func() bool {
		_, raw, _ := call("GET", "/_anas/session", cookie, "", nil)
		var v struct {
			Pending bool `json:"stop_pending"`
		}
		return json.Unmarshal(raw, &v) == nil && !v.Pending
	})
	code, _, _ = call("POST", "/_anas/resume", cookie, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(cookie)})
	if code != 204 {
		t.Fatal("explicit resume", code)
	}
	v, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 60)
	if e != nil || !v.Stopped() {
		t.Fatal("resume started engine without request", e)
	}
	code, raw, _ = call("GET", "/api/v1/tasks/"+task, cookie, "", nil)
	if code != 200 || !bytes.Contains(raw, []byte(`"done"`)) {
		t.Fatal("task was not retained after actual stop", code)
	}
	t.Log("REAL_ANASD_GATEWAY_HTTP_REVOCATION_VERIFIED")
	if os.WriteFile(filepath.Join(workspace, "http-finished"), []byte("verified"), 0600) != nil {
		t.Fatal("finish marker")
	}
	select {
	case err = <-childDone:
		childDone <- err
	case <-time.After(35 * time.Second):
		t.Fatal("Core cleanup did not finish")
	}
	output, _ := os.ReadFile("/fixture/http-core.log")
	return output, err
}

// Use the release Hook for the initial engines too. Only the test gateway's
// loopback transport differs from the subsequently published deployment.
func firstVisitTemplate(t *testing.T, workspace string, policy config.Config) *deployment.UserInstanceTemplate {
	t.Helper()
	env := map[string]string{"BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins", "DATA_PATH": dataDir(workspace), "USER_DATA_PATH": filepath.Join(workspace, "userdata"), "ANAS_DEPLOYMENT_ID": "dep-admission", "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(stateDir(workspace), "runtime-state/shared/gopeed"), "ANAS_TLS_CERTS_DIR": "/etc/anas/http-tls", "ANAS_TLS_TRUST_BUNDLE_NAME": "cert.pem", "ANAS_IAM_BINDING__GOPEED__INTERFACE": "oidc", "ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL": "https://auth.fixture.test/", "ANAS_IAM_BINDING__GOPEED__OIDC_CAEP_EVENTS": "session-revoked", "ANAS_IAM_BINDING__GOPEED__OIDC_LOGOUT_METHODS": "backchannel", "ANAS_USER_INSTANCE_TEMPLATE": "1", "GOPEED_SERVICE_API_CREDENTIALS_DIR": "/fixture/http-credentials/downloads"}
	raw, err := json.Marshal(policy)
	var fields map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &fields) != nil {
		t.Fatal("first visit policy")
	}
	for k, v := range fields {
		value := string(v)
		if v[0] == '"' && json.Unmarshal(v, &value) != nil {
			t.Fatal(k)
		}
		env["GOPEED_"+strings.ToUpper(k)] = value
	}
	var u deployment.UserInstanceTemplate
	for _, phase := range []string{"calculate", "render_env"} {
		body, err := json.Marshal(hookRequest{ABI: currentModuleABI, Phase: phase, Module: "gopeed", Workdir: workspace, Env: env, Secrets: map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "/inputs/bin/gopeed-hook")
		cmd.Stdin = bytes.NewReader(body)
		out, err := cmd.Output()
		var r hookResponse
		if err != nil || json.Unmarshal(out, &r) != nil || len(r.Secrets) != 0 {
			t.Fatal("first visit Hook", phase)
		}
		if phase == "render_env" && (json.Unmarshal([]byte(r.Files["user-instance.json"]), &u) != nil || u.Validate() != nil || u.Guard == nil || len(u.Overrides) != 0) {
			t.Fatal("first visit template")
		}
	}
	return &u
}
