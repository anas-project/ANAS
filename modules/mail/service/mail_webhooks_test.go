// TEST_CASES: MAILACCESS-T-005
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

func TestWebhookIdentityDomain(t *testing.T) {
	a, err := mailAccessIdentityDomain("DC=Example,DC=Test")
	if err != nil || a != "ldap-dn:dc=example,dc=test" {
		t.Fatal("directory domain", err)
	}
	if _, err = mailAccessIdentityDomain(""); err == nil {
		t.Fatal("empty domain accepted")
	}
}
func TestWebhookPageAndInstallationGuards(t *testing.T) {
	h, _, _, _ := loginFixture(t)
	if w := request(t, h, "GET", "/mail-access/settings", "", "", ""); w.Code != 503 {
		t.Fatal("unsupported settings advertised", w.Code)
	}
	root := t.TempDir()
	req := filepath.Join(root, "request.json")
	result := filepath.Join(root, "result.json")
	if err := os.WriteFile(req, []byte(`{}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := mailWebhookCommand([]string{"mail-access-register", req, result}); err == nil {
		t.Fatal("public installation input accepted")
	}
	if err := os.Chmod(req, 0600); err != nil {
		t.Fatal(err)
	}
	if err := mailWebhookCommand([]string{"mail-access-register", req, result}); err == nil {
		t.Fatal("missing declaration accepted")
	}
}

// Real TLS, PostgreSQL, browser cookies and native installation command. IAM
// and directory facts are controlled input, not real-host identity acceptance.
func TestPostgreSQLWebhookHTTP(t *testing.T) {
	db := loginTestDatabase(t)
	data := store.Store{DB: db}
	ctx := t.Context()
	if err := data.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, box, version := uuid.NewString(), uuid.NewString(), uuid.NewString()
	resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: "webhook-" + box + "@example.test", State: "active", Version: version, OperationID: version, OperationState: "complete"}
	resource.Addresses = []identity.AddressResource{{Address: resource.DefaultAddress, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"}}
	projection, err := data.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = data.ConfirmMailbox(ctx, box, projection.Revision, projection.Fingerprint); err != nil {
		t.Fatal(err)
	}
	_, cookie, err := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: fixtureIssuer, SID: uuid.NewString(), AuthenticatedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	domain := "ldap-dn:dc=example,dc=test"
	declaration := store.WebhookDeclaration{InstanceKey: "http-webhook/" + box, DisplayName: "Receiver", IdentityDomain: domain, WebhookURI: "https://receiver.example.test/hooks/mail", ConfigurationEntryURI: "https://receiver.example.test/settings/mail", EventVersion: "anas.mail.event/v1", DeliveryModes: []string{"notification", "body"}, Interfaces: []string{"message_content", "attachments", "raw_mime", "pagination"}, RequiredInterfaces: []string{}, SupportsHistory: true}
	app := webhookNativeRegistration(t, declaration)
	if app.Application.ProviderID == "" || app.Secret == "" {
		t.Fatal("installation result incomplete")
	}
	dir := &protocolHTTPDirectory{resource: resource}
	h, err := newLoginHandler("https://mail.example.test", fixtureIssuer, data, &httpIAM{}, dir)
	if err != nil {
		t.Fatal(err)
	}
	h.protocol = &protocolBinding{store: data, directory: dir}
	h.mailIdentityDomain = domain
	server := httptest.NewTLSServer(h)
	defer server.Close()
	h.origin, _ = url.Parse(server.URL)
	client := server.Client()
	client.Timeout = 10 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	link := ""
	call := func(method, path string, body any, auth, origin string) (int, []byte, []*http.Cookie) {
		t.Helper()
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if auth == "cookie" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
			if link != "" {
				req.AddCookie(&http.Cookie{Name: webhookLinkCookie, Value: link})
			}
		} else if auth == "app" {
			req.SetBasicAuth(app.Application.ID, app.Secret)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("configuration cacheable")
		}
		return res.StatusCode, out, res.Cookies()
	}
	status, raw, _ := call("GET", "/api/mail/v1/discovery", nil, "", "")
	if status != 200 || !strings.Contains(string(raw), `"subscription_configuration":true`) || !strings.Contains(string(raw), `"webhooks":false`) || !strings.Contains(string(raw), `"address_filtering":false`) || !strings.Contains(string(raw), server.URL+"/mail-access/settings") {
		t.Fatal("discovery", status, string(raw))
	}
	status, _, _ = call("GET", "/mail-access/settings", nil, "", "")
	if status != 303 {
		t.Fatal("settings login", status)
	}
	status, raw, _ = call("GET", "/mail-access/settings", nil, "cookie", "")
	if status != 200 || !strings.Contains(string(raw), "subscription-form") {
		t.Fatal("settings page", status)
	}
	for _, path := range []string{"/assets/mail-access.js", "/assets/mail-access-words.js"} {
		status, _, _ = call("GET", path, nil, "", "")
		if status != 200 {
			t.Fatal("settings asset", status)
		}
	}
	payload := store.SaveWebhookSubscription{ApplicationID: app.Application.ID, MailboxID: box, Configuration: store.WebhookConfiguration{DeliveryMode: "notification", Interfaces: []string{}, AddressScope: "mailbox", Addresses: []string{}, History: "none"}}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 403 {
		t.Fatal("registration alone authorized", status)
	}
	state := strings.Repeat("s", 43)
	create := func(expectedOwner string) {
		t.Helper()
		status, raw, _ = call("POST", "/api/mail/v1/link-requests", map[string]string{"identity_domain": domain, "owner_anchor": expectedOwner, "state": state}, "app", "")
		if status != 201 {
			t.Fatal("create link", status, string(raw))
		}
		var response struct {
			ConfigurationURL string `json:"configuration_url"`
		}
		if json.Unmarshal(raw, &response) != nil {
			t.Fatal("link json")
		}
		u, _ := url.Parse(response.ConfigurationURL)
		link = u.Query().Get("link_request")
	}
	create(uuid.NewString())
	status, _, _ = call("POST", "/api/mail/v1/configuration", map[string]any{}, "cookie", server.URL)
	if status != 403 {
		t.Fatal("mismatched account displayed target", status)
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 403 {
		t.Fatal("mismatched account saved", status)
	}
	create(owner)
	status, _, cookies := call("GET", "/mail-access/settings?link_request="+link, nil, "cookie", "")
	if status != 303 || len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatal("clean link URL", status)
	}
	if status, _, _ = call("GET", "/mail-access/settings?lang=zh-CN", nil, "cookie", ""); status != 200 {
		t.Fatal("language-only settings URL", status)
	}
	for _, query := range []string{"lang=xx", "lang=en&lang=de", "lang=en&link_request=" + link} {
		if status, _, _ = call("GET", "/mail-access/settings?"+query, nil, "cookie", ""); status != 400 {
			t.Fatal("ambiguous settings query", query, status)
		}
	}
	status, raw, _ = call("POST", "/api/mail/v1/configuration", map[string]any{}, "cookie", server.URL)
	if status != 200 || !strings.Contains(string(raw), `"linked_application_id":"`+app.Application.ID+`"`) || strings.Contains(string(raw), app.Secret) {
		t.Fatal("configuration identity", status, string(raw))
	}
	for _, origin := range []string{"", "https://attacker.example.test"} {
		status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", origin)
		if status != 403 {
			t.Fatal("cross-origin save", status)
		}
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions?owner_anchor="+owner, payload, "cookie", server.URL)
	if status != 400 {
		t.Fatal("query authorization", status)
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "app", "")
	if status != 403 {
		t.Fatal("module self-authorized", status)
	}
	status, raw, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 200 {
		t.Fatal("save subscription", status, string(raw))
	}
	var saved struct {
		Subscription store.WebhookSubscription `json:"subscription"`
		ReturnURL    string                    `json:"return_url"`
	}
	if json.Unmarshal(raw, &saved) != nil {
		t.Fatal("saved json")
	}
	callback, _ := url.Parse(saved.ReturnURL)
	if callback.Host != "receiver.example.test" || callback.Path != "/settings/mail" || callback.Query().Get("state") != state || saved.Subscription.OwnerAnchor != owner || saved.Subscription.ProviderID != app.Application.ProviderID {
		t.Fatal("binding/callback mismatch")
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 403 {
		t.Fatal("link replay", status)
	}
	link = ""
	status, raw, _ = call("POST", "/api/mail/v1/application/subscriptions", map[string]string{"identity_domain": domain, "owner_anchor": owner}, "app", "")
	if status != 200 || !strings.Contains(string(raw), saved.Subscription.ID) {
		t.Fatal("authenticated readback", status)
	}
	payload.ID = saved.Subscription.ID
	payload.Version = 1
	payload.Configuration.DeliveryMode = "body"
	payload.Configuration.History = "all"
	payload.Configuration.Interfaces = []string{"attachments", "raw_mime", "pagination"}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 200 {
		t.Fatal("update", status)
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 409 {
		t.Fatal("stale version", status)
	}
	dir.err = context.DeadlineExceeded
	status, _, _ = call("POST", "/api/mail/v1/subscriptions", payload, "cookie", server.URL)
	if status != 503 {
		t.Fatal("directory outage", status)
	}
	dir.err = nil
	subs, err := data.WebhookSubscriptions(ctx, domain, owner, app.Application.ID)
	if err != nil || len(subs) != 1 || subs[0].Revoked {
		t.Fatal("outage permanently revoked", err)
	}
	status, _, _ = call("POST", "/api/mail/v1/subscriptions/revoke", map[string]any{"id": saved.Subscription.ID, "version": 2}, "cookie", server.URL)
	if status != 200 {
		t.Fatal("revoke", status)
	}
	if _, err = data.Session(ctx, cookie); err != nil {
		t.Fatal("revocation ended session", err)
	}
}
func webhookNativeRegistration(t *testing.T, declaration store.WebhookDeclaration) store.WebhookRegistration {
	t.Helper()
	binary := os.Getenv("MAIL_API_TEST_BINARY")
	if binary == "" {
		t.Fatal("native mail binary required")
	}
	raw, err := os.ReadFile(os.Getenv("MAIL_STORE_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	var connection struct {
		DSN string `json:"dsn"`
	}
	if json.Unmarshal(raw, &connection) != nil {
		t.Fatal("test config")
	}
	pg, err := pgx.ParseConfig(connection.DSN)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	identityPath := filepath.Join(root, "identity.json")
	reqPath := filepath.Join(root, "request.json")
	cfg := loginConfig{URL: "https://mail.example.test", OIDC: identity.OIDCConfig{Callback: "https://mail.example.test/oidc/callback"}, Directory: identity.DirectoryConfig{BaseDN: "DC=example,DC=test"}}
	b, _ := json.Marshal(cfg)
	if err = os.WriteFile(identityPath, b, 0600); err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(map[string]any{"declaration": declaration})
	if err = os.WriteFile(reqPath, b, 0600); err != nil {
		t.Fatal(err)
	}
	call := func(operation string, input any, index string) store.WebhookRegistration {
		t.Helper()
		b, _ := json.Marshal(input)
		if err = os.WriteFile(reqPath, b, 0600); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(root, index+".json")
		cmd := exec.CommandContext(t.Context(), binary, operation, reqPath, out)
		cmd.Env = append(os.Environ(), "MAIL_IDENTITY_CONFIG="+identityPath, "MAIL_DB_HOST="+pg.Host, "MAIL_DB_PORT="+strconv.Itoa(int(pg.Port)), "MAIL_DB_NAME="+pg.Database, "MAIL_DB_USERNAME="+pg.User, "MAIL_DB_PASSWORD="+pg.Password)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("installation failed: %v %s", err, output)
		}
		if len(output) != 0 {
			t.Fatal("installation wrote stdout")
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(out)
		if info.Mode().Perm() != 0600 {
			t.Fatal("public result")
		}
		var result store.WebhookRegistration
		if json.Unmarshal(raw, &result) != nil {
			t.Fatal("registration result")
		}
		return result
	}
	app := call("mail-access-register", map[string]any{"declaration": declaration}, "register")
	again := call("mail-access-register", map[string]any{"declaration": declaration}, "retry")
	if again.Created || again.Secret != "" || again.Application.ID != app.Application.ID {
		t.Fatal("registration retry changed identity")
	}
	// The formal Contract Provider receives a Core-owned credential and never
	// emits it, including retries, inspect and idempotent teardown.
	coreID := app.Application.ID[:35] + "0"
	if coreID == app.Application.ID {
		coreID = app.Application.ID[:35] + "1"
	}
	coreDeclaration := declaration
	coreDeclaration.InstanceKey = "anas/" + coreID
	coreRequest, _ := json.Marshal(map[string]any{"application_id": coreID, "application_secret": app.Secret, "declaration": coreDeclaration})
	providerCall := func(operation string, request []byte, succeeds bool) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, "mail-access-provider", operation)
		cmd.Env = append(os.Environ(), "MAIL_IDENTITY_CONFIG="+identityPath, "MAIL_DB_HOST="+pg.Host, "MAIL_DB_PORT="+strconv.Itoa(int(pg.Port)), "MAIL_DB_NAME="+pg.Database, "MAIL_DB_USERNAME="+pg.User, "MAIL_DB_PASSWORD="+pg.Password, "ANAS_MAIL_ACCESS_REQUEST="+string(request))
		output, err := cmd.CombinedOutput()
		if (err == nil) != succeeds || strings.Contains(string(output), app.Secret) {
			t.Fatalf("provider %s failed or exposed a secret: %v %s", operation, err, output)
		}
		if succeeds {
			var result store.WebhookRegistration
			if json.Unmarshal(output, &result) != nil || result.Application.ID != coreID || result.Secret != "" {
				t.Fatal("invalid formal provider result")
			}
		}
	}
	providerCall("ensure", coreRequest, true)
	providerCall("ensure", coreRequest, true)
	providerCall("inspect", coreRequest, true)
	wrongRequest := bytes.Replace(coreRequest, []byte(app.Secret), []byte("mwa_"+strings.Repeat("0", 64)), 1)
	providerCall("ensure", wrongRequest, false)
	providerCall("revoke", wrongRequest, false)
	providerCall("revoke", coreRequest, true)
	providerCall("revoke", coreRequest, true)
	providerCall("ensure", coreRequest, false)
	inspected := call("mail-access-inspect", map[string]any{"application_id": app.Application.ID}, "inspect")
	if inspected.Secret != "" || inspected.Application.ID != app.Application.ID {
		t.Fatal("inspect")
	}
	return app
}

func TestWebhookRejectsAmbiguousJSON(t *testing.T) {
	for _, body := range []string{
		`{"application_id":"first","application_id":"second"}`,
		`{"Application_id":"first"}`,
		`{"version":null}`,
		`{"configuration":{"history":"none","history":"all"}}`,
		`{"configuration":{"history":"none","interfaces":null}}`,
		`{"configuration":{"History":"all"}}`,
		`{"owner_anchor":"forged"}`,
		`{}`, // decodable but incomplete is validated by the store, below
	} {
		r := httptest.NewRequest("POST", "https://mail.example.test/api/mail/v1/subscriptions", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		var req store.SaveWebhookSubscription
		ok := decodeWebhook(w, r, &req)
		if body == "{}" {
			if !ok {
				t.Fatal("empty shape must reach semantic validation")
			}
		} else if ok || w.Code != 400 {
			t.Fatal("ambiguous JSON accepted", body)
		}
	}
}
