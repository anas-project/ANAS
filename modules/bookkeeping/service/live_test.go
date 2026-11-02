package main

// TEST_CASES: BOOK-T-004, BOOK-T-007

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
	"github.com/jackc/pgx/v5"
	"golang.org/x/net/html"
)

// This test uses an actual Dex process and PostgreSQL. The fixture is confined
// to the run's network namespace; the application is the compiled candidate.
type liveConfig struct {
	DatabaseURL  string                                 `json:"database_url"`
	Binary       string                                 `json:"binary"`
	Cert         string                                 `json:"cert"`
	Key          string                                 `json:"key"`
	ClientSecret string                                 `json:"client_secret"`
	Users        []struct{ Email, Password, ID string } `json:"users"`
}

const liveOrigin = "https://bookkeeping.test:19443"
const liveIssuer = "https://iam.bookkeeping.test:19443/dex"

func TestLiveIAMAndOwnership(t *testing.T) {
	path := os.Getenv("BOOKKEEPING_LIVE_CONFIG")
	if path == "" {
		t.Skip("real IAM fixture not configured: BOOKKEEPING_LIVE_CONFIG")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		t.Fatal("invalid private live fixture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read live fixture")
	}
	var fixture liveConfig
	if json.Unmarshal(raw, &fixture) != nil || len(fixture.Users) != 2 || fixture.Binary == "" {
		t.Fatal("invalid live fixture data")
	}
	database, err := pgx.ParseConfig(fixture.DatabaseURL)
	if err != nil || database.Host != "127.0.0.1" || !strings.HasPrefix(database.Database, "bookkeeping_test_") || !filepath.IsAbs(fixture.Binary) {
		t.Fatal("live fixture requires an isolated local test database and absolute candidate path")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	store, err := ledger.Open(ctx, fixture.DatabaseURL)
	if err != nil {
		t.Fatal("live database initialization failed")
	}
	defer store.Close()
	backend, _ := url.Parse("http://127.0.0.1:18080")
	dex, _ := url.Parse("http://127.0.0.1:5556")
	appProxy := httputil.NewSingleHostReverseProxy(backend)
	iamProxy := httputil.NewSingleHostReverseProxy(dex)
	proxyError := func(w http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(w, "fixture upstream unavailable", 502)
	}
	appProxy.ErrorHandler = proxyError
	iamProxy.ErrorHandler = proxyError
	gateway := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "bookkeeping.test:19443":
			appProxy.ServeHTTP(w, r)
		case "iam.bookkeeping.test:19443":
			iamProxy.ServeHTTP(w, r)
		default:
			http.Error(w, "unknown fixture host", 400)
		}
	}), ReadHeaderTimeout: 5 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	listener, err := net.Listen("tcp", "127.0.0.1:19443")
	if err != nil {
		t.Fatal("fixture TLS port unavailable")
	}
	go func() { _ = gateway.ServeTLS(listener, fixture.Cert, fixture.Key) }()
	defer gateway.Close()
	c := Config{Listen: "127.0.0.1:18080", URL: liveOrigin, DatabaseURL: fixture.DatabaseURL, Issuer: liveIssuer, ClientID: "bookkeeping", ClientSecret: fixture.ClientSecret, TokenAuthMethod: "client_secret_basic", CAFile: fixture.Cert, MaxOriginalBytes: 4096}
	configPath := filepath.Join(t.TempDir(), "app.json")
	raw, _ = json.Marshal(c)
	if os.WriteFile(configPath, raw, 0600) != nil {
		t.Fatal("cannot write application fixture")
	}
	process := exec.CommandContext(ctx, fixture.Binary, configPath)
	var output bytes.Buffer
	process.Stdout = &output
	process.Stderr = &output
	if process.Start() != nil {
		t.Fatal("candidate application did not start")
	}
	defer func() { _ = process.Process.Kill(); _ = process.Wait() }()
	baseClient, err := identityClient(c)
	if err != nil {
		t.Fatal("fixture trust setup failed")
	}
	baseClient.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 12 || (r.URL.Host != "bookkeeping.test:19443" && r.URL.Host != "iam.bookkeeping.test:19443") || r.URL.Scheme != "https" {
			return errors.New("unexpected live fixture redirect")
		}
		return nil
	}
	// Check the real fixture's trust/routing before interpreting app readiness.
	discovery, discoveryErr := baseClient.Get(liveIssuer + "/.well-known/openid-configuration")
	if discoveryErr != nil {
		t.Fatalf("live discovery transport failed: %v", discoveryErr)
	}
	discovery.Body.Close()
	if discovery.StatusCode != 200 {
		t.Fatalf("live discovery status=%d", discovery.StatusCode)
	}
	ready := false
	for range 100 {
		response, e := baseClient.Get(liveOrigin + "/health")
		if e == nil {
			response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("candidate readiness timed out")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !ready {
		// The candidate only emits fixed startup errors, never private config.
		_ = process.Process.Kill()
		_ = process.Wait()
		t.Fatalf("candidate readiness failed: %s", output.String())
	}
	newClient := func() *http.Client { client := *baseClient; client.Jar, _ = cookiejar.New(nil); return &client }
	a, b := newClient(), newClient()
	// A real wrong-password response must never establish an application session.
	liveLogin(t, a, fixture.Users[0].Email, "definitely-wrong", false)
	liveStatus(t, a, "GET", "/api/me", nil, "", 401)
	liveLogin(t, a, fixture.Users[0].Email, fixture.Users[0].Password, true)
	liveLogin(t, b, fixture.Users[1].Email, fixture.Users[1].Password, true)
	me := func(client *http.Client) (ledger.Session, string) {
		var reply struct {
			Session ledger.Session `json:"session"`
			CSRF    string         `json:"csrf"`
		}
		body := liveStatus(t, client, "GET", "/api/me", nil, "", 200)
		if json.Unmarshal(body, &reply) != nil || reply.Session.LedgerID == "" || reply.Session.Issuer != liveIssuer || reply.CSRF == "" {
			t.Fatal("real IAM session missing")
		}
		return reply.Session, reply.CSRF
	}
	sa, csrf := me(a)
	sb, _ := me(b)
	if sa.LedgerID == sb.LedgerID || sa.Subject == sb.Subject {
		t.Fatal("real identities conflated")
	}
	for i, s := range []ledger.Session{sa, sb} {
		decoded, e := base64.RawURLEncoding.DecodeString(s.Subject)
		if e != nil || !bytes.Contains(decoded, []byte(fixture.Users[i].ID)) {
			t.Fatal("session does not represent the selected Dex user")
		}
	}
	transactions := make([]ledger.Transaction, 2)
	materials := make([]ledger.Material, 2)
	for i, s := range []ledger.Session{sa, sb} {
		m := ledger.Material{ID: ledger.NewID(), Origin: "upload", Name: "synthetic.txt", MediaType: "text/plain", SourceLocator: "fixture:" + ledger.NewID()}
		if store.RegisterMaterial(ctx, s.LedgerID, m) != nil {
			t.Fatal("live material seed failed")
		}
		tr := ledger.Transaction{ID: ledger.NewID(), Kind: "expense", Description: "Synthetic owner " + fixture.Users[i].ID, Evidence: []ledger.Evidence{{ID: ledger.NewID(), Category: "receipt", MaterialID: m.ID, Fields: map[string]json.RawMessage{"reference": json.RawMessage(`"fixture-only"`)}}}}
		if _, err = store.Save(ctx, s.LedgerID, tr, 0); err != nil {
			t.Fatal("live transaction seed failed")
		}
		transactions[i] = tr
		materials[i] = m
	}
	for i, client := range []*http.Client{a, b} {
		own, other := transactions[i], transactions[1-i]
		liveStatus(t, client, "GET", "/api/transactions/"+own.ID, nil, "", 200)
		liveStatus(t, client, "GET", "/api/transactions/"+other.ID, nil, "", 404)
		liveStatus(t, client, "GET", "/api/materials/"+materials[1-i].ID, nil, "", 404)
		body := liveStatus(t, client, "GET", "/api/transactions?ledger_id="+[]ledger.Session{sb, sa}[i].LedgerID, nil, "", 200)
		if !bytes.Contains(body, []byte(own.ID)) || bytes.Contains(body, []byte(other.ID)) {
			t.Fatal("cross-user list disclosure")
		}
		liveStatus(t, client, "POST", "/api/transactions", url.Values{"ledger_id": {[]ledger.Session{sb, sa}[i].LedgerID}}, liveOrigin, 404)
	}
	bad := ledger.Transaction{ID: ledger.NewID(), Kind: "expense", Evidence: []ledger.Evidence{{ID: ledger.NewID(), Category: "bank", MaterialID: materials[1].ID}}}
	if _, err = store.Save(ctx, sa.LedgerID, bad, 0); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatal("cross-ledger write reference accepted")
	}
	if _, err = store.Get(ctx, sa.LedgerID, bad.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatal("rejected write left partial data")
	}
	liveStatus(t, newClient(), "GET", "/api/transactions/"+transactions[0].ID, nil, "", 401)
	liveOriginals(t, ctx, store, a, b, sa, csrf)
	liveStatus(t, a, "POST", "/logout", url.Values{"csrf": {csrf}}, "https://other.test", 400)
	me(a)
	origin, _ := url.Parse(liveOrigin)
	old := a.Jar.Cookies(origin)
	liveStatus(t, a, "POST", "/logout", url.Values{"csrf": {csrf}}, liveOrigin, 200)
	liveStatus(t, a, "GET", "/api/me", nil, "", 401)
	replay := newClient()
	replay.Jar.SetCookies(origin, old)
	liveStatus(t, replay, "GET", "/api/me", nil, "", 401)
	me(b)
	liveLogin(t, a, fixture.Users[0].Email, fixture.Users[0].Password, true)
	again, _ := me(a)
	if again.LedgerID != sa.LedgerID {
		t.Fatal("reauthentication changed ownership")
	}
}

func liveStatus(t *testing.T, client *http.Client, method, path string, form url.Values, origin string, want int) []byte {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, liveOrigin+path, body)
	if err != nil {
		t.Fatal("fixture request invalid")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal("fixture request failed")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || response.StatusCode != want {
		t.Fatalf("live API status: method=%s path=%s got=%d want=%d", method, path, response.StatusCode, want)
	}
	return data
}
func liveLogin(t *testing.T, client *http.Client, email, password string, success bool) {
	t.Helper()
	response, err := client.Get(liveOrigin + "/login")
	if err != nil {
		t.Fatal("real IAM authorization redirect failed")
	}
	defer response.Body.Close()
	document, err := html.Parse(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatal("real IAM login page invalid")
	}
	action := ""
	fields := url.Values{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" {
			for _, a := range n.Attr {
				if a.Key == "action" {
					action = a.Val
				}
			}
		}
		if n.Type == html.ElementNode && n.Data == "input" {
			var name, value string
			for _, a := range n.Attr {
				if a.Key == "name" {
					name = a.Val
				}
				if a.Key == "value" {
					value = a.Val
				}
			}
			if name != "" {
				fields.Set(name, value)
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	if action == "" {
		t.Fatal("real IAM password form missing")
	}
	target, err := response.Request.URL.Parse(action)
	if err != nil || target.Host != "iam.bookkeeping.test:19443" || target.Scheme != "https" {
		t.Fatal("real IAM form target invalid")
	}
	fields.Set("login", email)
	fields.Set("password", password)
	result, err := client.PostForm(target.String(), fields)
	if err != nil {
		t.Fatal("real IAM password submission failed")
	}
	result.Body.Close()
	if success {
		if result.StatusCode != 200 || result.Request.URL.Host != "bookkeeping.test:19443" {
			t.Fatalf("real IAM login failed: status=%d host=%s path=%s", result.StatusCode, result.Request.URL.Host, result.Request.URL.Path)
		}
	} else if result.StatusCode != 200 && result.StatusCode != 400 && result.StatusCode != 401 && result.StatusCode != 403 {
		t.Fatalf("unexpected wrong-password response: status=%d", result.StatusCode)
	}
}
