// TEST_CASES: MAILACCESS-T-003
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestMailAPIUnknownVersionAndCapabilityTruth(t *testing.T) {
	h, _, _, _ := loginFixture(t)
	for _, path := range []string{"/api/mail/v2/discovery", "/api/mail/v1/messages"} {
		w := request(t, h, "GET", path, "", "", "")
		if w.Code != 503 {
			t.Fatal("unsupported store exposed API", w.Code)
		}
	}
}
func TestMailAPIInstallationFileGuard(t *testing.T) {
	root := t.TempDir()
	req := filepath.Join(root, "request.json")
	out := filepath.Join(root, "result.json")
	if err := os.WriteFile(req, []byte(`{}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := mailAPICommand([]string{"mail-api-register", req, out}); err == nil {
		t.Fatal("public request accepted")
	}
	if err := os.Chmod(req, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := mailAPICommand([]string{"mail-api-register", req, out}); err == nil {
		t.Fatal("existing output accepted")
	}
	raw, _ := os.ReadFile(out)
	if string(raw) != "sentinel" {
		t.Fatal("existing result overwritten")
	}
}

// This is a live HTTPS+PostgreSQL foundation check. Its controlled directory is
// not real IAM/AD and it exercises no DMS content or Webhook delivery.
func TestMailAPIPostgreSQLHTTP(t *testing.T) {
	file := os.Getenv("MAIL_API_TEST_CONFIG")
	if file == "" {
		t.Skip("requires isolated PostgreSQL; not a real IAM/mail acceptance")
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private test configuration required")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DSN string `json:"dsn"`
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.DSN == "" {
		t.Fatal("invalid fixture")
	}
	db, err := sql.Open("pgx", cfg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	var database string
	if db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&database) != nil || database != "anas_mail_model_1025" {
		t.Fatal("refusing non-fixture database")
	}
	data := store.Store{DB: db}
	if err = data.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, box, version := uuid.NewString(), uuid.NewString(), uuid.NewString()
	address := "http-" + box + "@example.test"
	resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: address, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{{Address: address, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"}}}
	p, err := data.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = data.ConfirmMailbox(ctx, box, p.Revision, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	_, cookie, err := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: fixtureIssuer, SID: uuid.NewString(), AuthenticatedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	binary := os.Getenv("MAIL_API_TEST_BINARY")
	if binary == "" {
		t.Fatal("native mail binary required for private registration test")
	}
	root := t.TempDir()
	registration := filepath.Join(root, "request.json")
	body, _ := json.Marshal(map[string]string{"instance_key": "http/" + box, "display_name": "Bookkeeping", "redirect_uri": "https://bookkeeping.example.test/mail/callback"})
	if err = os.WriteFile(registration, body, 0600); err != nil {
		t.Fatal(err)
	}
	pg, err := pgx.ParseConfig(cfg.DSN)
	if err != nil {
		t.Fatal("invalid test database")
	}
	command := func(phase, input, output string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, phase, input, output)
		cmd.Env = append(os.Environ(), "MAIL_DB_HOST="+pg.Host, "MAIL_DB_PORT="+strconv.Itoa(int(pg.Port)), "MAIL_DB_NAME="+pg.Database, "MAIL_DB_USERNAME="+pg.User, "MAIL_DB_PASSWORD="+pg.Password)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("private install operation failed (%v): %s", err, output)
		}
	}
	result := filepath.Join(root, "result.json")
	command("mail-api-register", registration, result)
	raw, err = os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	var app store.APIRegistration
	if json.Unmarshal(raw, &app) != nil || !app.Created || app.Secret == "" {
		t.Fatal("private registration failed")
	}
	info, err = os.Stat(result)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("result file is public")
	}
	retry := filepath.Join(root, "retry.json")
	command("mail-api-register", registration, retry)
	raw, err = os.ReadFile(retry)
	if err != nil {
		t.Fatal(err)
	}
	var repeated store.APIRegistration
	if json.Unmarshal(raw, &repeated) != nil || repeated.Secret != "" || repeated.Created || repeated.Application.ID != app.Application.ID {
		t.Fatal("install retry reissued identity or secret")
	}

	dir := &protocolHTTPDirectory{resource: resource}
	h, err := newLoginHandler("https://mail.example.test", fixtureIssuer, data, &httpIAM{}, dir)
	if err != nil {
		t.Fatal(err)
	}
	h.protocol = &protocolBinding{store: data, directory: dir}
	server := httptest.NewTLSServer(h)
	defer server.Close()
	h.origin, _ = url.Parse(server.URL)
	client := server.Client()
	client.Timeout = 10 * time.Second
	var lastConnection net.Conn
	call := func(method, path, body, credential, origin string) (int, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if credential == "cookie" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		} else if strings.HasPrefix(credential, "Bearer ") {
			req.Header.Set("Authorization", credential)
		} else if credential == "app" {
			req.SetBasicAuth(app.Application.ID, app.Secret)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		got := make(chan httptrace.GotConnInfo, 1)
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { got <- info }}))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		lastConnection = (<-got).Conn
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("private response cacheable")
		}
		return resp.StatusCode, b
	}
	status, raw := call("GET", "/api/mail/v1/discovery", "", "", "")
	if status != 200 || !strings.Contains(string(raw), `"content":false`) || !strings.Contains(string(raw), `"webhooks":false`) {
		t.Fatal("unimplemented capabilities advertised", status)
	}
	status, _ = call("GET", "/api/mail/v2/discovery", "", "", "")
	if status != 404 {
		t.Fatal("unknown version accepted", status)
	}
	verifier := strings.Repeat("a", 43)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	consent, _ := json.Marshal(map[string]any{"application_id": app.Application.ID, "mailbox_id": box, "redirect_uri": app.Application.RedirectURI, "code_challenge": challenge, "code_challenge_method": "S256", "scope": "mailbox.read", "consent": true})
	status, _ = call("POST", "/api/mail/v1/authorizations", string(consent), "cookie", "")
	if status != 403 {
		t.Fatal("missing Origin accepted", status)
	}
	status, _ = call("POST", "/api/mail/v1/authorizations", strings.Replace(string(consent), `"consent":true`, `"consent":false`, 1), "cookie", server.URL)
	if status != 400 {
		t.Fatal("missing consent accepted", status)
	}
	status, raw = call("POST", "/api/mail/v1/authorizations", string(consent), "cookie", server.URL)
	if status != 200 {
		t.Fatalf("authorization failed: %d %s", status, raw)
	}
	var code struct {
		Code  string `json:"code"`
		Owner string `json:"owner_anchor"`
	}
	if json.Unmarshal(raw, &code) != nil || code.Code == "" || code.Owner != owner {
		t.Fatal("authorization owner missing")
	}
	request, _ := json.Marshal(map[string]string{"grant_type": "authorization_code", "code": code.Code, "redirect_uri": app.Application.RedirectURI, "code_verifier": verifier})
	status, _ = call("POST", "/api/mail/v1/token", string(request), "app", server.URL)
	if status != 401 {
		t.Fatal("browser token delivery accepted", status)
	}
	dir.err = identity.ErrDirectoryUnavailable
	status, _ = call("POST", "/api/mail/v1/token", string(request), "app", "")
	if status != 503 {
		t.Fatal("directory outage accepted exchange", status)
	}
	dir.err = nil
	status, raw = call("POST", "/api/mail/v1/token", string(request), "app", "")
	if status != 200 {
		t.Fatalf("token failed %d %s", status, raw)
	}
	var token store.APIToken
	if json.Unmarshal(raw, &token) != nil || token.Grant.OwnerAnchor != owner || token.AccessToken == "" {
		t.Fatal("token scope wrong")
	}
	status, _ = call("POST", "/api/mail/v1/token", string(request), "app", "")
	if status != 403 {
		t.Fatal("code replay accepted", status)
	}
	status, _ = call("GET", "/api/mail/v1/grant", "", "Bearer "+token.AccessToken, "")
	if status != 200 {
		t.Fatal("valid token denied", status)
	}
	connectionBeforeRevoke := lastConnection
	dir.err = identity.ErrDirectoryUnavailable
	status, _ = call("GET", "/api/mail/v1/grant", "", "Bearer "+token.AccessToken, "")
	if status != 503 {
		t.Fatal("directory outage not fail closed", status)
	}
	dir.err = nil
	status, _ = call("POST", "/api/mail/v1/grants/revoke", `{"grant_id":"`+token.Grant.ID+`"}`, "cookie", server.URL)
	if status != 200 {
		t.Fatal("revoke failed", status)
	}
	status, _ = call("GET", "/api/mail/v1/grant", "", "Bearer "+token.AccessToken, "")
	if status != 403 {
		t.Fatal("same client reused revoked token", status)
	}
	if lastConnection != connectionBeforeRevoke {
		t.Fatal("revocation must also be verified on the same HTTP connection")
	}
	status, _ = call("GET", "/api/me", "", "cookie", "")
	if status != 200 {
		t.Fatal("Webmail session affected", status)
	}
	// An authoritative disabled mailbox permanently withdraws this grant,
	// even if the local projection has not caught up and the mailbox reappears.
	status, raw = call("POST", "/api/mail/v1/authorizations", string(consent), "cookie", server.URL)
	if status != 200 {
		t.Fatal("reauthorize failed", status)
	}
	if json.Unmarshal(raw, &code) != nil {
		t.Fatal("bad code")
	}
	request, _ = json.Marshal(map[string]string{"grant_type": "authorization_code", "code": code.Code, "redirect_uri": app.Application.RedirectURI, "code_verifier": verifier})
	status, raw = call("POST", "/api/mail/v1/token", string(request), "app", "")
	if status != 200 {
		t.Fatal("second grant failed", status)
	}
	if json.Unmarshal(raw, &token) != nil {
		t.Fatal("bad token")
	}
	dir.resource.State = "disabled"
	status, _ = call("GET", "/api/mail/v1/grant", "", "Bearer "+token.AccessToken, "")
	if status != 403 {
		t.Fatal("disabled directory mailbox admitted", status)
	}
	dir.resource.State = "active"
	status, _ = call("GET", "/api/mail/v1/grant", "", "Bearer "+token.AccessToken, "")
	if status != 403 {
		t.Fatal("directory reenable resurrected grant", status)
	}
	// Real PostgreSQL also proves a separate app registration grants no access.
	other, err := data.RegisterAPIApplication(ctx, "empty/"+box, "Empty", app.Application.RedirectURI)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = data.IssueAPIToken(ctx, other.Application.ID, other.Secret, token.Grant.ID); err == nil {
		t.Fatal("other app renewed grant")
	}
}
