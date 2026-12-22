//go:build linux

package runner

// TEST_CASES: GPD-T-032, GPD-T-036, GPD-T-039, GPD-T-037, GPD-T-040
import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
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

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"gopkg.in/yaml.v3"
)

const releaseCoreOrigin = "https://172.17.0.1:18446"
const releaseIAMOrigin = "https://auth.fixture.test:18447/"
const releaseTrustRoot = "/fixture/release-stack-trust"

func hermesFixture() bool { return os.Getenv("ANAS_RELEASE_HERMES") == "1" }
func releaseModules(names ...string) []string {
	if hermesFixture() {
		names = append(names, "hermes")
	}
	return names
}
func releaseCatalog() string {
	if hermesFixture() {
		return "Admins,APP_all,APP_gopeed,APP_hermes"
	}
	return "Admins,APP_all,APP_gopeed"
}
func releaseClientPath(path string) bool {
	for _, app := range releaseModules("gopeed") {
		for _, ws := range []string{"main", "restored"} {
			if ws == "restored" && os.Getenv("ANAS_RELEASE_COPY") != "1" {
				continue
			}
			if strings.HasPrefix(path, "/api/v1/service/workspaces/"+ws+"/applications/"+app+"/instances/") {
				return true
			}
		}
	}
	return false
}
func releaseStackFixture() bool { return os.Getenv("ANAS_GOPEED_RELEASE_STACK") == "1" }

func TestGopeedInstalledReleaseStack(t *testing.T) {
	if !releaseStackFixture() || !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("new release-stack guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// Core, not this helper, runs all four real application Hooks, resolves the
// database resource, materializes, seals and activates the deployment. Only
// the already-created disposable directory and certificate authority remain
// explicit bootstrap providers. There is no fake IAM or proxy declaration.
func prepareReleaseGopeedBundle(t *testing.T, workspace, root string, desired map[string]any) {
	t.Helper()
	if os.Geteuid() != 1000 || !releaseStackFixture() || root != filepath.Join(workspace, "publication-bundle/modules") {
		t.Fatal("release bundle scope")
	}
	for _, name := range []string{"traefik", "fixture_iam"} {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range releaseModules("traefik", "postgres", "llng") {
		dir := filepath.Join(root, name)
		if copyDir("/inputs/release-modules/"+name, dir) != nil || os.MkdirAll(filepath.Join(dir, "hook/bin/linux-amd64"), 0700) != nil ||
			copyFileMode("/inputs/bin/"+name+"-hook", filepath.Join(dir, "hook/bin/linux-amd64/anas-hook"), 0700) != nil {
			t.Fatal("actual release Module staging", name)
		}
	}
	if copyDir("/inputs/relational-database-contract", filepath.Join(filepath.Dir(root), "contracts/relational_database")) != nil {
		t.Fatal("database contract staging")
	}
	bootstrap := func(name string, values map[string]string) {
		t.Helper()
		dir := filepath.Join(root, name)
		if os.MkdirAll(dir, 0700) != nil {
			t.Fatal("bootstrap directory")
		}
		exports := make([]string, 0, len(values))
		for key := range values {
			exports = append(exports, key)
		}
		m := map[string]any{"api_version": "anas.module/v1", "kind": "Module", "name": name, "version": "1.0.0", "revision": 1,
			"status": "developing", "abi": map[string]any{"supports": []string{currentModuleABI}}, "runtime": map[string]any{"type": "builtin"},
			"upgrade": map[string]any{"data_breaking": []string{}}, "config": map[string]any{"exports": exports},
			"logic": map[string]any{"hook": map[string]any{"phases": []string{"calculate"}, "command": []string{"sh", "-c", "cat >/dev/null; cat bootstrap.json"}}}}
		if name == "samba_dc" {
			// Match the real directory Module's desired-state default. Core
			// validates Gopeed before any provider calculate Hook is run.
			cfg := m["config"].(map[string]any)
			cfg["defaults"] = map[string]any{"app_filter": true}
			cfg["types"] = map[string]string{"app_filter": "bool"}
			m["identity"] = map[string]any{"roles": map[string]string{"platform_admin": "SAMBA_DC_ADMIN_GROUP_NAME"}, "groups_from": "SAMBA_DC_APPLICATION_CATALOG_GROUPS"}
		}
		body, err := yaml.Marshal(m)
		if err != nil || os.WriteFile(filepath.Join(dir, "module.yml"), body, 0600) != nil {
			t.Fatal("bootstrap manifest")
		}
		publicationWrite(t, filepath.Join(dir, "bootstrap.json"), hookResponse{Env: values})
	}
	bootstrap("lego", map[string]string{"LEGO_CERTS_PATH": releaseTrustRoot, "LEGO_CERT_NAME": "cert.pem", "LEGO_KEY_NAME": "key.pem",
		"ANAS_TLS_CERTS_DIR": releaseTrustRoot, "ANAS_TLS_INTERNAL_CA_NAME": "directory-ca.crt", "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.pem"})
	bootstrap("samba_dc", map[string]string{
		"SAMBA_DC_APP_FILTER": "true", "SAMBA_DC_ADMIN_GROUP_NAME": "Admins",
		"SAMBA_DC_APPLICATION_CATALOG_GROUPS": releaseCatalog(),
		// The release fixture creates application groups under OU=Apps,OU=Groups.
		// CN=Users contains only the standalone login fixture's legacy group.
		"SAMBA_DC_BASE_GROUPS_DN": "OU=Groups,DC=fileaccess,DC=test", "SAMBA_DC_BASE_GROUPS_ROLE_DN": "OU=Role,OU=Groups,DC=fileaccess,DC=test",
		"SAMBA_DC_BASE_USERS_DN": "OU=People,DC=fileaccess,DC=test", "SAMBA_DC_LDAPS_PORT": "636", "SAMBA_DC_LDAPS_SERVER_URL": "ldaps://dc.fileaccess.test",
		"SAMBA_DC_PASSWORD_BIND_DN": "CN=svc_reader,OU=Service Accounts,DC=fileaccess,DC=test", "SAMBA_DC_PASSWORD_BIND_PASSWORD": "Only-Disposable-Fixture-2026!",
		"SAMBA_DC_USER_CLASS_FILTER": "(objectClass=user)", "SAMBA_DC_USER_ENABLED_FILTER": "(!(userAccountControl:1.2.840.113556.1.4.803:=2))",
		"SAMBA_DC_USER_NAME": "sAMAccountName", "SAMBA_DC_USER_EMAIL": "mail", "SAMBA_DC_USER_COMPLEX_PASS": "true",
		"SAMBA_DC_USER_MIN_PASS_LENGTH": "8", "SAMBA_DC_USER_PASSWORD_HISTORY": "24",
		"ANAS_DIRECTORY_EVENTS_DIR": adFixtureRoot + "/events", "ANAS_DIRECTORY_EVENTS_FILE_NAME": "events.jsonl"})
	desired["identity"] = map[string]any{"iam": map[string]any{"provider": "llng"}}
	// LOCAL_DNS_SERVER is a Core-owned host fact, not a Module override.
	// Publish the disposable DC's actual DNS on this actual guest interface.
	desired["global"].(map[string]any)["host_ip"] = "172.17.0.1"
	mods := desired["modules"].(map[string]any)
	mods["traefik"] = map[string]any{"config": map[string]any{"base_port": 18447, "domain_prefix": "proxy"}}
	mods["postgres"] = map[string]any{"config": map[string]any{"adminer_enabled": false}}
	mods["llng"] = map[string]any{"config": map[string]any{"enable_test": false, "workers": 2, "db_type": "postgres"}}
	if hermesFixture() {
		mods["hermes"] = map[string]any{"config": map[string]any{"max_users": 2, "max_running": 2, "memory_mib": 768, "cpu_millis": 1000, "controller_mib": 128, "budget_mib": 1664, "revoke_seconds": 300, "service_api_url": releaseCoreOrigin, "service_api_workspace": "main", "service_api_credentials_dir": "/fixture/http-credentials/dashboards"}}
	}
	cfg := mods["gopeed"].(map[string]any)["config"].(map[string]any)
	cfg["domain_prefix"], cfg["service_api_url"] = "gopeed", releaseCoreOrigin
	if publicTargetsFixture() {
		publicTargetUsers(t, cfg)
	}
}

// The only relay is a bounded adapter to the existing loopback Core service
// listener. It neither terminates application/IAM TLS nor issues tokens.
// Real Traefik owns the application and IAM HTTPS entrypoint throughout.
func startReleaseStackTransport(t *testing.T) {
	t.Helper()
	if !releaseStackFixture() || os.Geteuid() != 0 || os.Mkdir(releaseTrustRoot, 0755) != nil {
		t.Fatal("fresh release transport required")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	serverAuth, _ := asn1.Marshal([]asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 1}})
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "Disposable release stack"},
		DNSNames:    []string{"hermes.fixture.test", "auth.fixture.test", "auth-manager.fixture.test", "auth-test.fixture.test", "gopeed.fixture.test", "proxy.fixture.test"},
		IPAddresses: []net.IP{net.ParseIP("172.17.0.1")}, ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 37}, Value: serverAuth}}}, key)
	if err != nil {
		t.Fatal(err)
	}
	// Use the same disposable internal CA that the unchanged LLNG entrypoint
	// installs. Sign inside the new DC; its private CA key is never exported.
	signed, err := fileInstallDocker(t.Context(), bytes.NewReader(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr})),
		"exec", "-i", adFixtureDC, "openssl", "x509", "-req", "-in", "/dev/stdin", "-CA", "/fixture-trust/ca.crt", "-CAkey", "/var/lib/samba/private/tls/ca.key", "-set_serial", "32", "-days", "1", "-copy_extensions", "copy", "-out", "/dev/stdout")
	block, _ := pem.Decode(signed)
	if err != nil || block == nil || block.Type != "CERTIFICATE" {
		t.Fatal("disposable application certificate signing")
	}
	der := block.Bytes
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal("signed application certificate")
	}
	certPEM := pem.EncodeToMemory(block)
	ca, err := os.ReadFile(adFixtureRoot + "/trust/ca.crt")
	if err != nil {
		t.Fatal("directory authority")
	}
	rootBlock, _ := pem.Decode(ca)
	if rootBlock == nil {
		t.Fatal("internal authority encoding")
	}
	authority, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil || leaf.CheckSignatureFrom(authority) != nil || leaf.VerifyHostname("gopeed.fixture.test") != nil || leaf.VerifyHostname("auth.fixture.test") != nil {
		t.Fatal("signed authority or names differ")
	}
	for name, value := range map[string][]byte{"cert.pem": certPEM, "key.pem": pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), "directory-ca.crt": ca, "trust.pem": append(bytes.Clone(certPEM), ca...)} {
		mode := os.FileMode(0644)
		if name == "key.pem" {
			mode = 0600
		}
		if os.WriteFile(filepath.Join(releaseTrustRoot, name), value, mode) != nil {
			t.Fatal("private certificate write")
		}
	}
	hosts, err := os.ReadFile("/etc/hosts")
	if err != nil || bytes.Contains(hosts, []byte("gopeed.fixture.test")) {
		t.Fatal("guest name state")
	}
	if os.WriteFile("/etc/hosts", append(bytes.Clone(hosts), []byte("\n127.0.0.1 hermes.fixture.test gopeed.fixture.test auth.fixture.test auth-manager.fixture.test proxy.fixture.test\n")...), 0644) != nil {
		t.Fatal("guest application names")
	}
	t.Cleanup(func() { _ = os.WriteFile("/etc/hosts", hosts, 0644) })
	adDocker(t, "exec", adFixtureDC, "samba-tool", "dns", "zonecreate", "127.0.0.1", "fixture.test", "-UAdministrator%Only-Disposable-Fixture-2026!")
	for _, name := range releaseModules("auth", "auth-manager", "auth-test", "gopeed", "proxy") {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "dns", "add", "127.0.0.1", "fixture.test", name, "A", "172.17.0.1", "-UAdministrator%Only-Disposable-Fixture-2026!")
	}
	startReleaseRelay(t, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key})
}

func startReleaseRelay(t *testing.T, cert tls.Certificate) {
	t.Helper()
	coreCert, err := os.ReadFile("/etc/anas/http-tls/cert.pem")
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(coreCert) {
		t.Fatal("Core certificate unavailable")
	}
	u, _ := url.Parse(httpFixtureAPI)
	relay := httputil.NewSingleHostReverseProxy(u)
	forward := relay.Director
	relay.Director = func(r *http.Request) { forward(r); r.Host = u.Host }
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	relay.Transport = tr
	relay.ModifyResponse = func(resp *http.Response) error {
		op := filepath.Base(resp.Request.URL.Path)
		switch op {
		case "start", "stop", "inspect", "preferences", "provision":
			if resp.StatusCode >= 400 || op == "start" || op == "stop" || strings.Contains(resp.Request.URL.Path, "/applications/hermes/") {
				t.Logf("RELEASE_CONTROL operation=%s status=%d", op, resp.StatusCode)
			}
		}
		return nil
	}
	t.Cleanup(tr.CloseIdleConnections)
	l, err := net.Listen("tcp", "172.17.0.1:18446")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "172.17.0.1:18446" || !releaseClientPath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		started := time.Now()
		relay.ServeHTTP(w, r)
		// Include canceled role checks, for which ModifyResponse never runs.
		// Only fixed operation names are safe for this evidence.
		switch op := filepath.Base(r.URL.Path); op {
		case "administrator", "preferences", "usage", "inspect", "start", "stop", "provision":
			elapsed := time.Since(started)
			if op == "administrator" || elapsed >= 5*time.Second {
				t.Logf("RELEASE_CONTROL_DURATION operation=%s elapsed_ms=%d canceled=%t", op, elapsed.Milliseconds(), r.Context().Err() != nil)
			}
		}
	}))
	srv.Listener.Close()
	srv.Listener = l
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		for _, name := range []string{"admission_traefik", "admission_postgres", "admission_llng", "admission_llng_dirwatch", "admission_gopeed"} {
			body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "100", name)
			_ = os.WriteFile("/fixture/logs/release-"+name+"-private.log", body, 0600)
		}
	})
}

func verifyReleaseStackArtifacts(t *testing.T, workspace, id string) {
	t.Helper()
	root := filepath.Join(deploymentArtifactDir(stateDir(workspace), id), "modules")
	var expected struct {
		Images map[string]struct {
			ImageID string `json:"image_id"`
		} `json:"images"`
	}
	for _, name := range []string{"built-images.json", "postgres-built.json"} {
		raw, err := os.ReadFile("/inputs/release/" + name)
		if err != nil || json.Unmarshal(raw, &expected) != nil {
			t.Fatal("built image provenance")
		}
	}
	modules := releaseModules("traefik", "postgres", "llng", "gopeed")
	for _, name := range modules {
		source := "/inputs/release-modules/" + name
		if name == "gopeed" {
			source = "/inputs/formal-gopeed"
		}
		for _, pair := range [][2]string{{"module.yml", source + "/module.yml"}, {hookBinaryName, "/inputs/bin/" + name + "-hook"}} {
			a, err := os.ReadFile(filepath.Join(root, name, pair[0]))
			b, e := os.ReadFile(pair[1])
			if err != nil || e != nil || !bytes.Equal(a, b) {
				t.Fatal("real Module/Hook was substituted", name, pair[0])
			}
		}
		if name != "gopeed" {
			a, err := os.ReadFile(filepath.Join(root, name, "docker-compose.yml"))
			b, e := os.ReadFile(source + "/docker-compose.yml")
			if err != nil || e != nil || !bytes.Equal(a, b) {
				t.Fatal("real Compose was substituted", name)
			}
		}
		container := "admission_" + name
		imageID := expected.Images[name].ImageID
		if name == "hermes" {
			container += "-gateway-1"
			body, err := os.ReadFile("/inputs/release/gateway.id")
			if err != nil {
				t.Fatal(err)
			}
			imageID = strings.TrimSpace(string(body))
		}
		if name == "gopeed" && publicTargetsFixture() {
			// This is an explicit test derivative: current controller/guard
			// binaries and patched engine over the original UI filesystem. It is
			// not relabeled as a newly built original release image.
			imageID = publicRuntimeImageID(t)
		}
		raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Image}}", container)
		if err != nil || strings.TrimSpace(string(raw)) != imageID || imageID == "" {
			t.Fatal("running release image differs", name)
		}
	}
	if publicReleaseFixture() {
		t.Logf("REAL_CORE_PUBLIC_ARTIFACTS_VERIFIED modules=%d original_compose=true original_release_images=true", len(modules))
	} else if publicTargetsFixture() {
		t.Log("REAL_CORE_PUBLIC_ARTIFACTS_VERIFIED modules=4 original_compose=true current_runtime_derivative=true")
	} else {
		t.Log("REAL_CORE_RELEASE_ARTIFACTS_VERIFIED modules=4 original_compose=true original_images=true")
	}
}

func exerciseReleaseStackOrigin(t *testing.T, workspace string, api *engineRuntime.Client) {
	t.Helper()
	certPEM, err := os.ReadFile(releaseTrustRoot + "/cert.pem")
	block, _ := pem.Decode(certPEM)
	if err != nil || block == nil {
		t.Fatal("release TLS evidence")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	spki := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	// Docker's health transition and Traefik's provider snapshot are asynchronous.
	// Internal gateway health is not proof that the real HTTPS route exists.
	// Keep authentication assertions intact; wait for the exact protected route
	// and native issuer, not a generic TLS success or a proxy 404.
	pool := x509.NewCertPool()
	ca, e := os.ReadFile(releaseTrustRoot + "/directory-ca.crt")
	if e != nil || !pool.AppendCertsFromPEM(ca) {
		t.Fatal("release route authority")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", "127.0.0.1:18447")
	}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	observations := []map[string]any{}
	defer func() {
		raw, _ := json.MarshalIndent(observations, "", "  ")
		_ = os.WriteFile("/fixture/logs/release-route-observations.json", raw, 0600)
	}()
	adRecoveryWait(t, "actual release proxy routes", 35*time.Second, func() bool {
		status := 0
		if r, e := client.Get(publishedGopeedOrigin + "/main.dart.js"); e == nil {
			status = r.StatusCode
			r.Body.Close()
		}
		issuerOK := false
		if r, e := client.Get(releaseIAMOrigin + ".well-known/openid-configuration"); e == nil {
			var d struct {
				Issuer string `json:"issuer"`
			}
			issuerOK = r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&d) == nil && d.Issuer == releaseIAMOrigin
			r.Body.Close()
		}
		health, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Health.Status}}", "admission_gopeed")
		h := strings.TrimSpace(string(health))
		if e != nil || h != "starting" && h != "healthy" && h != "unhealthy" {
			h = "unknown"
		}
		observations = append(observations, map[string]any{"app_status": status, "issuer_ready": issuerOK, "docker_health": h})
		return status == 401 && issuerOK && h == "healthy"
	})
	var ui struct {
		Files map[string]string `json:"files"`
	}
	uiManifest := "/inputs/release/ui-manifest.json"
	if publicReleaseFixture() {
		uiManifest = "/fixture/public-release-ui.json"
	}
	raw, err := os.ReadFile(uiManifest)
	if err != nil || json.Unmarshal(raw, &ui) != nil {
		t.Fatal("release UI provenance")
	}
	ready := map[string]any{"schema": publishedBrowserSchema, "origin": publishedGopeedOrigin, "issuer": releaseIAMOrigin, "spki": base64.StdEncoding.EncodeToString(spki[:]), "ui": ui.Files, "release_stack": true}
	if hermesFixture() {
		ready["hermes"] = true
		ready["hermes_revocation"] = true
		ready["hermes_accounts"] = os.Getenv("ANAS_HERMES_ACCOUNTS") == "1"
	}
	if publicTargetsFixture() {
		ready["public_targets"] = true
	}
	if os.Getenv("ANAS_RELEASE_COPY") == "1" && publicReleaseFixture() {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "Admins", "bob")
		ready["verify_management"] = true
		if gopeedHomeFixture() {
			ready["verify_restore_sessions"] = true
			ready["home_usage"] = gopeedHomeReading(t, workspace, 0, true)
			gopeedHomeReading(t, workspace, 1, true)
		}
	}
	if os.Getenv("ANAS_RELEASE_POLICY") == "1" {
		ready["verify_policy"] = true
	}
	if os.Getenv("ANAS_RELEASE_STREAM") == "1" {
		ready["verify_stream"] = true
	}
	if gopeedRemovalFixture() {
		ready["verify_removal"] = true
	}
	httpsSource := gopeedHTTPSFixture() && publicReleaseFixture()
	var httpsEngine string
	if httpsSource {
		ready["https_source"] = true
		httpsEngine = publishedOwners(t, workspace)[0].Engine.Container
	}
	raw, _ = json.Marshal(ready)
	if writeFileAtomic("/fixture/origin-ui-ready.json", raw, 0600) != nil {
		t.Fatal("release browser checkpoint")
	}
	var result struct {
		CredentialDigests []string                            `json:"credential_digests"`
		Schema            string                              `json:"schema"`
		Passed            bool                                `json:"passed"`
		Checks            map[string]bool                     `json:"checks"`
		Tasks             []struct{ Person, ID, Name string } `json:"tasks"`
	}
	adRecoveryWait(t, "release stack browser", 300*time.Second, func() bool {
		if httpsEngine != "" && pinGopeedHTTPS(t, httpsEngine) {
			httpsEngine = ""
		}
		b, e := os.ReadFile("/fixture/origin-ui-browser-result.json")
		if os.IsNotExist(e) {
			return false
		}
		if e != nil || json.Unmarshal(b, &result) != nil {
			t.Fatal("invalid release browser proof")
		}
		return true
	})
	if httpsSource && (httpsEngine != "" || !result.Checks["trusted_https_download"]) {
		t.Fatal("missing verified HTTPS download")
	}
	if !result.Passed || result.Schema != publishedBrowserSchema || len(result.Tasks) != 2 {
		for i, r := range publishedOwners(t, workspace) {
			state, e := api.Control(t.Context(), r.ID, "inspect", "", 15)
			t.Logf("RELEASE_BROWSER_FAILURE owner=%d state=%s ready=%t health=%s limits=%s manual=%t inspect_failed=%t", i, state.State, state.Ready(), state.Health, state.LimitsProblem, r.ManualStop, e != nil)
		}
		t.Error("release stack browser failed")
		verifyBrowserCredentials(t, workspace, result.CredentialDigests)
		t.FailNow()
	}
	verifyBrowserCredentials(t, workspace, result.CredentialDigests)
	if os.Getenv("ANAS_RELEASE_POLICY") == "1" && (!result.Checks["instance_console"] || !result.Checks["official_sign_out"]) {
		t.Fatal("missing browser policy test")
	}
	if os.Getenv("ANAS_RELEASE_STREAM") == "1" && (!result.Checks["file_stream_limits"] || !result.Checks["iam_stream_revoked"]) {
		t.Fatal("missing browser Range or logout interruption proof")
	}
	if ready["verify_management"] == true {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "removemembers", "Admins", "bob")
		homeCheck := "home_usage_unavailable"
		if gopeedHomeFixture() {
			homeCheck = "home_usage_verified"
			if !result.Checks["official_managed_concurrency"] {
				t.Fatal("official UI configuration protection not verified")
			}
			if !result.Checks["sessions_before_backup"] {
				t.Fatal("live sessions required before backup")
			}
		}
		for _, k := range []string{homeCheck, "management_write_denials", "admin_private_limits", "self_limit_and_concurrency", "admin_pause_owner_continue", "admin_pause_stopped_no_wake"} {
			if !result.Checks[k] {
				t.Fatal("missing management check", k)
			}
		}
	}
	for _, k := range []string{"real_oidc_login", "official_ui", "two_users", "private_tasks", "verified_file_response", "ordinary_logout", "iam_backchannel_logout", "unauthenticated_denied", "credential_boundary"} {
		if !result.Checks[k] {
			t.Fatal("missing release browser check", k)
		}
	}
	if publicTargetsFixture() {
		for _, key := range []string{"public_target_listing", "official_public_target_download", "readonly_public_create_denied", "public_task_isolation"} {
			if !result.Checks[key] {
				t.Fatal("missing actual public browser proof", key)
			}
		}
	}
	for i, person := range []string{"alice", "bob"} {
		id := publishedOwners(t, workspace)[i].ID
		task := result.Tasks[i]
		if task.Person != person || task.Name != "origin-"+person+".bin" || task.ID == "" {
			t.Fatal("release task owner")
		}
		state, e := api.Control(t.Context(), id, "inspect", "", 30)
		if e != nil || !state.Ready() {
			t.Fatal("ordinary logout stopped release engine", e)
		}
		p := filepath.Join(workspace, gopeedFixtureData()+"/Home", person, "Downloads", task.Name)
		body, e := os.ReadFile(p)
		info, e2 := os.Stat(p)
		binding := publishedBinding(t, workspace, i)
		if e != nil || e2 != nil || !bytes.Equal(body, admissionContent()) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != binding.Result.Identity.UID || info.Sys().(*syscall.Stat_t).Gid != binding.Result.Identity.GID {
			t.Fatal("release file identity or content")
		}
	}
	if publicTargetsFixture() {
		p := filepath.Join(workspace, gopeedFixtureData()+"/CollectiveDownloads/Downloads/browser-public-alice.bin")
		body, err := os.ReadFile(p)
		info, e := os.Stat(p)
		parent, e2 := os.Stat(filepath.Dir(p))
		alice := publishedBinding(t, workspace, 0).Result.Identity
		if err != nil || e != nil || e2 != nil || !bytes.Equal(body, admissionContent()) || info.Sys().(*syscall.Stat_t).Uid != alice.UID || info.Sys().(*syscall.Stat_t).Gid != parent.Sys().(*syscall.Stat_t).Gid || info.Mode().Perm()&0117 != 0 {
			t.Fatal("browser public result identity/bytes/sharing mode")
		}
	}
	log, e := fileInstallDocker(t.Context(), nil, "logs", "admission_traefik")
	if e != nil {
		t.Fatal("real proxy observations")
	}
	// Preserve the exact log used for the protocol counts before teardown.
	// The later diagnostic tail can omit token/JWKS exchanges once Flutter
	// emits more requests, so it cannot independently reproduce these counts.
	// This raw fixture log is private and must never be printed in reports.
	if os.WriteFile("/fixture/logs/release-proxy-protocol-private.log", log, 0600) != nil {
		t.Fatal("real proxy protocol evidence could not be retained")
	}
	counts := map[string]int{"token": 0, "jwks": 0, "backchannel": 0}
	for _, line := range strings.Split(string(log), "\n") {
		var entry struct {
			Path   string `json:"RequestPath"`
			Status int    `json:"DownstreamStatus"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil || entry.Status != 200 {
			continue
		}
		switch entry.Path {
		case "/oauth2/token":
			counts["token"]++
		case "/oauth2/jwks":
			counts["jwks"]++
		case "/oidc/backchannel-logout":
			counts["backchannel"]++
		}
	}
	if counts["token"] < 2 || counts["jwks"] < 1 || counts["backchannel"] < 1 {
		t.Fatal("actual proxy did not witness native protocol", counts)
	}
	proof := map[string]any{"passed": true, "actual_core_publication": true, "real_module_images": true, "actual_uid_files": true, "ordinary_logout_retained_engines": true, "protocol_counts": counts, "scope": "real Core two-generation publication of Gopeed/Traefik/LLNG/PostgreSQL; original release images; browser authentication/download/logout; directory/certificate bootstrap and Core loopback API adapter remain explicit fixtures"}
	if publicTargetsFixture() {
		proof["public_targets"] = true
		proof["real_module_images"] = false
		proof["current_runtime_derivative"] = true
		proof["scope"] = "actual Core publication/current Hook/controller/guard/patched engine with original UI and real Traefik/LLNG; public target browser, filesystem and RO refusal; explicit test derivative image and directory/certificate bootstrap"
	}
	if publicReleaseFixture() {
		verifyPublishedCredentialBoundary(t, workspace, log)
		proof["real_module_images"] = true
		proof["current_runtime_derivative"] = false
		proof["original_release_image"] = true
		proof["scope"] = "original Dockerfile rebuilt public-target Gopeed/Traefik/LLNG images in real Core two-generation publication; browser, file identity, RO refusal and bidirectional logout; directory/certificate bootstrap and Core service adapter remain"
	}
	raw, _ = json.MarshalIndent(proof, "", "  ")
	if os.WriteFile("/fixture/logs/release-stack.json", raw, 0600) != nil {
		t.Fatal("release proof write")
	}
	t.Log("REAL_CORE_RELEASE_STACK_VERIFIED native_auth=true browser_files=true bidirectional_logout=true engines_retained=true")
}

// Compare raw bytes only inside the disposable guest. Never include matched
// data, command output or credentials in the failure message.
func verifyPublishedCredentialBoundary(t *testing.T, workspace string, proxyLog []byte) {
	t.Helper()
	owners := publishedOwners(t, workspace)
	tokens := [][]byte{[]byte(publishedEngineToken(t, workspace, owners[0])), []byte(publishedEngineToken(t, workspace, owners[1]))}
	check := func(source string, data []byte) {
		for _, token := range tokens {
			if bytes.Contains(data, token) {
				t.Fatal("instance credential exposed in", source)
			}
		}
	}
	check("proxy log", proxyLog)
	for _, name := range []string{"admission_gopeed", "admission_llng"} {
		data, err := fileInstallDocker(t.Context(), nil, "logs", name)
		if err != nil {
			t.Fatal("cannot verify service log", name)
		}
		check(name, data)
	}
	for _, owner := range owners {
		if owner.Engine == nil {
			t.Fatal("missing published engine")
		}
		data, err := fileInstallDocker(t.Context(), nil, "logs", owner.Engine.Container)
		if err != nil {
			t.Fatal("cannot verify engine log")
		}
		check("engine log", data)
	}
	for _, name := range []string{"anas-gopeed", "engine-guard", "file-access-guard", "file-access-prepare", "gopeed"} {
		data, err := os.ReadFile(filepath.Join("/fixture/public-release-extraction", name))
		if err != nil || len(data) == 0 {
			t.Fatal("missing release executable", name)
		}
		check(name, data)
	}
	config, err := os.ReadFile("/fixture/artifacts/gopeed-inspect.json")
	if err != nil || !json.Valid(config) {
		t.Fatal("missing original image metadata")
	}
	check("image metadata", config)
	t.Log("PUBLISHED_CREDENTIAL_BOUNDARY_VERIFIED owners=2 logs=5 binaries=5 image_metadata=true")
}
