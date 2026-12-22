//go:build linux

package runner

// TEST_CASES: GPD-T-029
import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

const publishedGopeedOrigin = "https://gopeed.fixture.test:18447"
const publishedBrowserSchema = "anas-gopeed-published-origin/v1"

func formalOriginFixture() bool { return os.Getenv("ANAS_GOPEED_FORMAL_ORIGIN") == "1" }

func TestGopeedInstalledFormalOrigin(t *testing.T) {
	if !formalOriginFixture() || !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("new isolated published-origin guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// This is real LLNG/AD and the published application, behind a bounded TLS
// transport fixture. It does not install the Traefik or LLNG Module packages.
// There is no synthetic discovery document, signing code or token response.
type publishedIdentityWitness struct {
	target                   atomic.Pointer[url.URL]
	token, jwks, backchannel atomic.Int64
	spki                     string
	mu                       sync.Mutex
	core                     []map[string]any
}

var publishedIdentity *publishedIdentityWitness

func recordPublishedCoreResponse(r *http.Response) error {
	if !formalOriginFixture() || publishedIdentity == nil {
		return nil
	}
	// Diagnostic receipt only: preserve the exact real response, and record
	// fixed enum-like fields rather than headers, credentials or raw errors.
	body, err := io.ReadAll(io.LimitReader(r.Body, 8193))
	if err != nil || len(body) > 8192 {
		return io.ErrUnexpectedEOF
	}
	r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(body))
	var decoded struct {
		Code     string `json:"code"`
		State    string `json:"state"`
		Problem  string `json:"limits_problem"`
		Prepared bool   `json:"limits_prepared"`
		Ready    bool   `json:"limits_ready"`
		Error    struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &decoded)
	if decoded.Code != "" {
		decoded.Error.Code = decoded.Code
	}
	valid := func(v string) string {
		if len(v) > 80 {
			return "unclassified"
		}
		for _, c := range v {
			if !(c >= 'a' && c <= 'z' || c == '_') {
				return "unclassified"
			}
		}
		return v
	}
	action := filepath.Base(r.Request.URL.Path)
	w := publishedIdentity
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.core) < 40 {
		w.core = append(w.core, map[string]any{"status": r.StatusCode, "action": valid(action), "state": valid(decoded.State), "prepared": decoded.Prepared, "ready": decoded.Ready, "problem": valid(decoded.Problem), "error": valid(decoded.Error.Code)})
	}
	return nil
}

func startPublishedIdentity(t *testing.T, pair tls.Certificate) http.Handler {
	t.Helper()
	if !formalOriginFixture() || os.Geteuid() != 0 || publishedIdentity != nil {
		t.Fatal("published identity scope")
	}
	witness := &publishedIdentityWitness{}
	publishedIdentity = witness
	t.Cleanup(func() { publishedIdentity = nil })
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "80", "admission_gopeed")
		_ = os.WriteFile("/fixture/logs/origin-gateway-private.log", body, 0600)
		counts, _ := json.Marshal(map[string]int64{"token_exchanges": witness.token.Load(), "jwks_reads": witness.jwks.Load(), "backchannel": witness.backchannel.Load()})
		_ = os.WriteFile("/fixture/logs/origin-protocol-failure.json", counts, 0600)
	})
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	spki := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	witness.spki = base64.StdEncoding.EncodeToString(spki[:])
	const root = "/fixture/llng-published"
	if os.Mkdir(root, 0700) != nil || os.Mkdir(filepath.Join(root, "dirwatch"), 0700) != nil || os.Chown(filepath.Join(root, "dirwatch"), 33, 33) != nil {
		t.Fatal("new published identity directories")
	}
	raw, err := os.ReadFile("/fixture/llng-native/configuration.json")
	var cfg map[string]any
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("original native identity input")
	}
	cfg["portal"], cfg["domain"] = formalHookOrigin+"/", formalHookBridge
	client := cfg["oidcRPMetaDataOptions"].(map[string]any)["gopeed"].(map[string]any)
	client["oidcRPMetaDataOptionsRedirectUris"] = publishedGopeedOrigin + "/oidc/callback"
	client["oidcRPMetaDataOptionsPostLogoutRedirectUris"] = publishedGopeedOrigin + "/oidc/logout-callback"
	client["oidcRPMetaDataOptionsLogoutUrl"] = publishedGopeedOrigin + "/oidc/backchannel-logout"
	client["oidcRPMetaDataOptionsLogoutSessionRequired"] = 1
	raw, _ = json.Marshal(cfg)
	if os.WriteFile(filepath.Join(root, "configuration.json"), raw, 0600) != nil {
		t.Fatal("native origin configuration")
	}
	// Only this disposable guest's name lookup changes; never the lab host.
	hosts, err := os.ReadFile("/etc/hosts")
	if err != nil || bytes.Contains(hosts, []byte("gopeed.fixture.test")) {
		t.Fatal("unexpected guest hosts")
	}
	if os.WriteFile("/etc/hosts", append(bytes.Clone(hosts), []byte("\n127.0.0.1 gopeed.fixture.test\n")...), 0644) != nil {
		t.Fatal("guest name")
	}
	t.Cleanup(func() {
		if os.WriteFile("/etc/hosts", hosts, 0644) != nil {
			t.Error("guest name restoration")
		}
	})
	const name = "anas-llng-published-origin-fixture"
	t.Cleanup(func() {
		if t.Failed() {
			body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "60", name)
			_ = os.WriteFile("/fixture/logs/origin-llng-private.log", body, 0600)
		}
		_, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", name)
	})
	args := []string{"run", "-d", "--name", name, "--network", "host", "--entrypoint", "/bin/sh",
		"--add-host", "gopeed.fixture.test:127.0.0.1", "--env", "SSODOMAIN=" + formalHookBridge, "--env", "PORT=18089", "--env", "IPV4_ONLY=true", "--env", "PORTAL_HOSTNAME=" + formalHookBridge, "--env", "LOGLEVEL=notice",
		"--env", "PERL_LWP_SSL_CA_FILE=/fixture-native-ca.pem", "--mount", "type=bind,src=/fixture/formal-transport/cert.pem,dst=/fixture-native-ca.pem,readonly",
		"--mount", "type=bind,src=" + root + ",dst=/fixture-native,readonly", "sha256:4b23395bdbb0d3075d51792e6737bff5a83dcf8a43daf9d25435ac0a08a14ffd", "-ec",
		"cp /fixture-native/configuration.json /var/lib/lemonldap-ng/conf/lmConf-1.json; chown www-data:www-data /var/lib/lemonldap-ng/conf/lmConf-1.json; sed -i -e 's/listen 80;/listen 18089;/' -e '/listen \\[::\\]:80;/d' /etc/nginx/sites-enabled/*; sed -i '/fastcgi_param LLTYPE/a\\    fastcgi_param HTTPS on;' /etc/nginx/sites-enabled/portal-nginx.conf; exec /docker-entrypoint.sh"}
	args = adLLNGArguments(args)
	for i, a := range args {
		args[i] = strings.ReplaceAll(a, "/fixture/llng-native/dirwatch", root+"/dirwatch")
	}
	if _, err := fileInstallDocker(t.Context(), nil, args...); err != nil {
		t.Fatal("published native IAM startup", err)
	}
	var discovery struct {
		Issuer string `json:"issuer"`
		Token  string `json:"token_endpoint"`
		JWKS   string `json:"jwks_uri"`
	}
	hc := &http.Client{Timeout: 2 * time.Second}
	defer hc.CloseIdleConnections()
	adRecoveryWait(t, "published native IAM discovery", 45*time.Second, func() bool {
		req, e := http.NewRequestWithContext(t.Context(), "GET", "http://127.0.0.1:18089/.well-known/openid-configuration", nil)
		if e != nil {
			return false
		}
		// Select the actual portal vhost. The default manager-api vhost is
		// deliberately protected; never remove its access rules for a probe.
		req.Host = formalHookBridge + ":18446"
		r, e := hc.Do(req)
		if e != nil {
			return false
		}
		defer r.Body.Close()
		b, e := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		return e == nil && r.StatusCode == 200 && json.Unmarshal(b, &discovery) == nil && discovery.Issuer == formalHookOrigin+"/"
	})
	token, e1 := url.Parse(discovery.Token)
	jwks, e2 := url.Parse(discovery.JWKS)
	if e1 != nil || e2 != nil || token.Scheme+"://"+token.Host != formalHookOrigin || jwks.Scheme+"://"+jwks.Host != formalHookOrigin {
		t.Fatal("native discovery authority")
	}
	backend, _ := url.Parse("http://127.0.0.1:18089")
	issuer := httputil.NewSingleHostReverseProxy(backend)
	issuer.ErrorLog = nil
	issuer.ModifyResponse = func(r *http.Response) error {
		if r.StatusCode == 200 && r.Request.URL.Path == token.Path {
			witness.token.Add(1)
		}
		if r.StatusCode == 200 && r.Request.URL.Path == jwks.Path {
			witness.jwks.Add(1)
		}
		return nil
	}
	proxy := &httputil.ReverseProxy{Director: func(r *http.Request) {
		if target := witness.target.Load(); target != nil {
			r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		}
		r.Header.Set("X-Forwarded-Proto", "https")
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, e error) { http.Error(w, "Unavailable", 503) }, ModifyResponse: func(r *http.Response) error {
		if r.Request.URL.Path == "/oidc/backchannel-logout" && r.StatusCode == 200 {
			witness.backchannel.Add(1)
		}
		return nil
	}}
	listener, err := net.Listen("tcp", "127.0.0.1:18447")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "gopeed.fixture.test:18447" || witness.target.Load() == nil {
			http.Error(w, "Unavailable", 503)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	server.Listener.Close()
	server.Listener = listener
	server.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	t.Log("REAL_PUBLISHED_LLNG_DISCOVERY_READY")
	return issuer
}

func exercisePublishedOrigin(t *testing.T, workspace string, api *engineRuntime.Client) {
	t.Helper()
	if !formalOriginFixture() || publishedIdentity == nil || os.Geteuid() != 0 {
		t.Fatal("published browser scope")
	}
	w := publishedIdentity
	defer func() {
		if !t.Failed() {
			return
		}
		w.mu.Lock()
		requests := append([]map[string]any(nil), w.core...)
		w.mu.Unlock()
		states := []map[string]any{}
		for _, id := range []string{httpFixtureInstance, multiHTTPInstance} {
			v, e := api.Control(t.Context(), id, "inspect", "", 15)
			states = append(states, map[string]any{"confirmed": e == nil, "state": v.State, "prepared": v.LimitsPrepared, "ready": v.LimitsReady, "problem": v.LimitsProblem})
		}
		body, _ := json.MarshalIndent(map[string]any{"core_responses": requests, "instances": states}, "", "  ")
		_ = os.WriteFile("/fixture/logs/origin-runtime-failure.json", body, 0600)
		body, _ = fileInstallDocker(context.Background(), nil, "logs", "--tail", "80", "admission_gopeed")
		_ = os.WriteFile("/fixture/logs/origin-gateway-private.log", body, 0600)
	}()
	raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{(index .NetworkSettings.Networks \"admission_traefik\").IPAddress}}", "admission_gopeed")
	ip := strings.TrimSpace(string(raw))
	if err != nil || net.ParseIP(ip) == nil {
		t.Fatal("published gateway address")
	}
	target, _ := url.Parse("http://" + ip + ":8080")
	w.target.Store(target)
	manifest, err := os.ReadFile("/inputs/official-ui-manifest.json")
	var ui struct {
		Files map[string]string `json:"files"`
	}
	if err != nil || json.Unmarshal(manifest, &ui) != nil {
		t.Fatal("UI evidence")
	}
	ready := map[string]any{"schema": publishedBrowserSchema, "origin": publishedGopeedOrigin, "issuer": formalHookOrigin + "/", "spki": w.spki, "ui": ui.Files}
	raw, _ = json.Marshal(ready)
	if writeFileAtomic("/fixture/origin-ui-ready.json", raw, 0600) != nil {
		t.Fatal("origin browser checkpoint")
	}
	var result struct {
		CredentialDigests []string                            `json:"credential_digests"`
		Schema            string                              `json:"schema"`
		Passed            bool                                `json:"passed"`
		Checks            map[string]bool                     `json:"checks"`
		Tasks             []struct{ Person, ID, Name string } `json:"tasks"`
	}
	adRecoveryWait(t, "published origin browser result", 300*time.Second, func() bool {
		b, e := os.ReadFile("/fixture/origin-ui-browser-result.json")
		if os.IsNotExist(e) {
			return false
		}
		if e != nil || json.Unmarshal(b, &result) != nil {
			t.Fatal("origin browser result")
		}
		return true
	})
	if !result.Passed || result.Schema != publishedBrowserSchema || len(result.Tasks) != 2 {
		t.Error("published browser failed")
		verifyBrowserCredentials(t, workspace, result.CredentialDigests)
		t.FailNow()
	}
	verifyBrowserCredentials(t, workspace, result.CredentialDigests)
	for _, k := range []string{"real_oidc_login", "official_ui", "two_users", "private_tasks", "verified_file_response", "ordinary_logout", "iam_backchannel_logout", "unauthenticated_denied", "credential_boundary"} {
		if !result.Checks[k] {
			t.Fatal("missing published browser assertion", k)
		}
	}
	if w.token.Load() < 2 || w.jwks.Load() < 1 || w.backchannel.Load() < 1 {
		t.Fatal("native protocol not witnessed")
	}
	for i, person := range []string{"alice", "bob"} {
		task := result.Tasks[i]
		if task.Person != person || task.Name != "origin-"+person+".bin" || task.ID == "" {
			t.Fatal("published task identity")
		}
		id := publishedOwners(t, workspace)[i].ID
		state, e := api.Control(t.Context(), id, "inspect", "", 30)
		if e != nil || !state.Ready() {
			t.Fatal("ordinary logout stopped user instance", e)
		}
		path := filepath.Join(workspace, gopeedFixtureData()+"/Home", person, "Downloads", task.Name)
		body, e := os.ReadFile(path)
		info, e2 := os.Stat(path)
		binding := publishedBinding(t, workspace, i)
		if e != nil || e2 != nil || !bytes.Equal(body, admissionContent()) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != binding.Result.Identity.UID || info.Sys().(*syscall.Stat_t).Gid != binding.Result.Identity.GID {
			t.Fatal("published browser file or owner")
		}
	}
	proof := map[string]any{"passed": true, "native_token_exchanges": w.token.Load(), "native_jwks_reads": w.jwks.Load(), "accepted_backchannel_logouts": w.backchannel.Load(), "actual_uid_files": true, "ordinary_logout_retained_engines": true, "scope": "actual post-publication Module/Hook gateway and native LLNG/AD; bounded TLS transport, not Traefik package/image or directory-revocation acceptance"}
	raw, _ = json.MarshalIndent(proof, "", "  ")
	if os.WriteFile("/fixture/logs/published-origin.json", raw, 0600) != nil {
		t.Fatal("published origin proof")
	}
	t.Log("REAL_PUBLISHED_ORIGIN_VERIFIED native_tokens=true jwks=true backchannel=true browser_files=true engines_retained=true")
}
