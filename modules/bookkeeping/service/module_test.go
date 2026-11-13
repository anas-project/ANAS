// TEST_CASES: MAILACCESS-T-009
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the real Hook output through the service's strict private config
// reader. This catches mismatched field names and installation/runtime drift.
func TestModuleHookConfigurationLoadsInService(t *testing.T) {
	env := map[string]string{
		"BOOKKEEPING_DB_TYPE": "postgres", "BOOKKEEPING_IAM_PROTOCOL": "oidc", "BOOKKEEPING_MAIL_INTERFACE": "webhook",
		"BASE_DOMAIN": "example.test", "BOOKKEEPING_DOMAIN_PREFIX": "books", "TRAEFIK_BASE_PORT": "10443",
		"BOOKKEEPING_MAX_ORIGINAL_BYTES": "20971520", "SAMBA_DC_APP_FILTER": "false",
		"BOOKKEEPING_DB_HOST": "postgres", "BOOKKEEPING_DB_PORT": "5432", "BOOKKEEPING_DB_NAME": "bookkeeping",
		"BOOKKEEPING_DB_USERNAME": "bookkeeping", "BOOKKEEPING_DB_PASSWORD": "synthetic:pass@word",
		"ANAS_IAM_BINDING__BOOKKEEPING__INTERFACE": "oidc", "ANAS_IAM_BINDING__BOOKKEEPING__OIDC_ISSUER_URL": "https://iam.example.test/",
		"ANAS_TLS_CERTS_DIR": "/certs", "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.crt",
	}
	const p = "ANAS_MAIL_ACCESS_RESOURCE__BOOKKEEPING__MAIL__"
	for key, value := range map[string]string{"INTERFACE": "webhook", "BASE_URL": "https://mail.example.test/api/mail/v1", "APPLICATION_ID": testMailID, "APPLICATION_SECRET": "mwa_" + strings.Repeat("a", 64), "IDENTITY_DOMAIN": testMailDomain} {
		env[p+key] = value
	}
	raw, _ := json.Marshal(map[string]any{"abi": "anas.module-hook/v1", "module": "bookkeeping", "phase": "render_env", "env": env})
	cmd := exec.Command("go", "run", "../hook")
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal("module hook failed", err)
	}
	var response struct {
		Files map[string]string `json:"runtime_files"`
	}
	if json.Unmarshal(out, &response) != nil {
		t.Fatal("hook response invalid")
	}
	file := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(file, []byte(response.Files["config/config.json"]), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(file)
	if err != nil || c.URL != "https://books.example.test:10443" || c.MailAccess == nil || c.MailAccess.ApplicationID != testMailID || !c.ANAS {
		t.Fatal("generated config rejected or wrong binding", err)
	}
}

func TestHealthcheckUsesLoopbackAndPublicHost(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "books.example.test:10443" || r.URL.Path != "/health" || r.Header.Get("Authorization") != "" {
			t.Error("wrong probe target")
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	c := Config{Listen: u.Host, URL: "https://books.example.test:10443", DatabaseURL: "private", Issuer: "https://iam.example.test", ClientID: "anas-bookkeeping", TokenAuthMethod: "none", ANAS: true}
	raw, _ := json.Marshal(c)
	file := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := healthcheck(file); err != nil {
		t.Fatal("healthy server rejected", err)
	}
	status = http.StatusServiceUnavailable
	if healthcheck(file) == nil {
		t.Fatal("unavailable database accepted")
	}
	status = http.StatusFound
	if healthcheck(file) == nil {
		t.Fatal("redirect accepted")
	}
	server.Close()
	if healthcheck(file) == nil {
		t.Fatal("stopped server accepted")
	}
}

func TestBrowserFormPolicyAllowsOnlyConfiguredServices(t *testing.T) {
	c := Config{URL: "https://books.example.test", Issuer: "https://iam.example.test/tenant", MailAccess: &MailAccessConfig{BaseURL: "https://mail.example.test:10443/api/mail/v1"}}
	h := newHandler(c, nil, nil)
	r := httptest.NewRequest("GET", c.URL+"/assets/bookkeeping.css", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	policy := w.Header().Get("Content-Security-Policy")
	if !strings.HasSuffix(policy, "form-action 'self' https://iam.example.test https://mail.example.test:10443") || strings.Contains(policy, "/api/mail") || strings.Contains(policy, "*") || w.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("browser form redirects lost their fixed service boundary")
	}
	for _, unsafe := range []string{"http://other.example.test", "https://user:secret@other.example.test", "https://other.example.test?token=private", "https://other.example.test;script-src", "https://*.other.example.test"} {
		c.Issuer = unsafe
		c.MailAccess.BaseURL = unsafe
		w = httptest.NewRecorder()
		newHandler(c, nil, nil).ServeHTTP(w, r)
		if strings.Contains(w.Header().Get("Content-Security-Policy"), "other.example.test") {
			t.Fatal("unverified endpoint expanded form policy")
		}
	}
}
