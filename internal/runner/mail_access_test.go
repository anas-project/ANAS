// TEST_CASES: MAILACCESS-T-008
package runner

import (
	"encoding/json"
	"github.com/anas-project/ANAS/internal/compose"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mailAccessSpec() map[string]any {
	return map[string]any{"display_name": "Bookkeeping", "webhook_path": "/api/mail/webhook", "configuration_path": "/settings/mail", "event_version": "anas.mail.event/v1", "delivery_modes": []any{"body"}, "interfaces": []any{"raw_mime", "pagination"}, "required_interfaces": []any{"raw_mime", "pagination"}, "supports_history": true, "credential": map[string]any{"policy": "generated"}, "deletion_policy": "retain"}
}
func mailAccessApp(t *testing.T) *app {
	t.Helper()
	return &app{base: t.TempDir(), order: []string{"bookkeeping"}, reg: map[string]Module{"bookkeeping": {Name: "bookkeeping", Resources: []ResourceRequirement{{ID: "mail", Contract: "mail_access", Spec: mailAccessSpec()}}}}, contracts: map[string]Contract{"mail_access": {Name: "mail_access", Version: "1.0.0", Interfaces: []string{"webhook"}}}, resolvedBindings: map[string]map[string]string{"bookkeeping": {"mail_access": "mail", "mail_access.interface": "webhook"}}, env: map[string]string{"MAIL_URL": "https://mail.example.test", "BOOKKEEPING_URL": "https://book.example.test", "ANAS_MAIL_ACCESS_WEBHOOK_IDENTITY_DOMAIN": "ldap-dn:dc=example,dc=test"}, envOwner: map[string]string{}, secrets: &secretStore{values: map[string]string{}, metadata: map[string]secretMetadata{}}}
}
func TestMailAccessResourceCredentialAndProjection(t *testing.T) {
	a := mailAccessApp(t)
	if err := a.materializeResourceSecrets(); err != nil {
		t.Fatal(err)
	}
	first := a.resourceRequests[0]
	if err := a.materializeResourceSecrets(); err != nil {
		t.Fatal(err)
	}
	if first.Credential != a.resourceRequests[0].Credential {
		t.Fatal("retry changed credential")
	}
	if err := a.publishModuleResources("bookkeeping"); err != nil {
		t.Fatal(err)
	}
	prefix := mailAccessResourcePrefix("bookkeeping", "mail")
	secret := a.env[prefix+"APPLICATION_SECRET"]
	if !strings.HasPrefix(secret, "mwa_") || !a.runnerSensitive[prefix+"APPLICATION_SECRET"] || a.scopedEnv("other")[prefix+"APPLICATION_SECRET"] != "" {
		t.Fatal("credential scope")
	}
	env := map[string]string{}
	if err := a.projectMailAccessProviderEnv(env, first); err != nil {
		t.Fatal(err)
	}
	var req struct {
		ID          string         `json:"application_id"`
		Secret      string         `json:"application_secret"`
		Declaration map[string]any `json:"declaration"`
	}
	if json.Unmarshal([]byte(env["ANAS_MAIL_ACCESS_REQUEST"]), &req) != nil || req.Secret != secret || req.Declaration["webhook_uri"] != "https://book.example.test/api/mail/webhook" || req.Declaration["instance_key"] != "anas/"+req.ID {
		t.Fatal("invalid provider request")
	}
	if err := a.saveResourceReady(first, env, nil); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(a.base, "state", "resources", "bookkeeping.mail.yml"))
	if err != nil || strings.Contains(string(body), secret) || strings.Contains(string(body), first.Credential) {
		t.Fatal("state leaked secret", err)
	}
	if err = a.validateMailAccessBinding(first); err != nil {
		t.Fatal(err)
	}
	first.Provider = "other"
	if a.validateMailAccessBinding(first) == nil {
		t.Fatal("provider switched silently")
	}
}
func TestMailAccessRejectsUntrustedEndpoints(t *testing.T) {
	a := mailAccessApp(t)
	if err := a.materializeResourceSecrets(); err != nil {
		t.Fatal(err)
	}
	r := a.resourceRequests[0]
	for _, value := range []string{"http://book.example.test", "https://book.example.test/path", "https://book.example.test?x=1", "https://user@book.example.test"} {
		a.env["BOOKKEEPING_URL"] = value
		if a.projectMailAccessProviderEnv(map[string]string{}, r) == nil {
			t.Fatal("bad consumer origin", value)
		}
	}
	for _, value := range []string{"//other.test/hook", "/hook?redirect=x", "/hook#frag", "/hook\\escape"} {
		s := mailAccessSpec()
		s["webhook_path"] = value
		if validateMailAccessSpec(s) == nil {
			t.Fatal("bad path", value)
		}
	}
}

func TestMailAccessFrozenEndpointsIgnoreCurrentGlobalEnvironment(t *testing.T) {
	a := mailAccessApp(t)
	if err := a.materializeResourceSecrets(); err != nil {
		t.Fatal(err)
	}
	r := a.resourceRequests[0]
	a.useFrozenHooks = true
	a.artifactRoot = t.TempDir()
	a.reg["mail"] = Module{Name: "mail"}
	for name, env := range map[string]map[string]string{
		"mail":        {"MAIL_URL": "https://frozen-mail.example.test", "ANAS_MAIL_ACCESS_WEBHOOK_IDENTITY_DOMAIN": "ldap-dn:dc=frozen,dc=test", "MAIL_DB_PASSWORD": "provider-private"},
		"bookkeeping": {"BOOKKEEPING_URL": "https://frozen-books.example.test", "BOOKKEEPING_DB_PASSWORD": "consumer-private"},
	} {
		dir := filepath.Join(a.artifactRoot, name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := writeEnv(filepath.Join(dir, ".env"), env); err != nil {
			t.Fatal(err)
		}
	}
	a.env["MAIL_URL"] = "https://changed-mail.example.test"
	a.env["BOOKKEEPING_URL"] = "https://changed-books.example.test"
	values, err := a.mailAccessValues(r)
	if err != nil || values["BASE_URL"] != "https://frozen-mail.example.test/api/mail/v1" || values["IDENTITY_DOMAIN"] != "ldap-dn:dc=frozen,dc=test" {
		t.Fatal("frozen Provider binding lost", err)
	}
	env := map[string]string{}
	if err := a.projectMailAccessProviderEnv(env, r); err != nil {
		t.Fatal(err)
	}
	var req struct {
		Declaration map[string]any `json:"declaration"`
	}
	if json.Unmarshal([]byte(env["ANAS_MAIL_ACCESS_REQUEST"]), &req) != nil || req.Declaration["webhook_uri"] != "https://frozen-books.example.test/api/mail/webhook" || len(env) != 1 || strings.Contains(env["ANAS_MAIL_ACCESS_REQUEST"], "private") {
		t.Fatal("frozen consumer target or private scope changed")
	}
	if err := os.Remove(filepath.Join(a.artifactRoot, "bookkeeping", ".env")); err != nil {
		t.Fatal(err)
	}
	if a.projectMailAccessProviderEnv(map[string]string{}, r) == nil {
		t.Fatal("missing frozen environment fell back to current configuration")
	}
}

func TestMailAccessRemovedRegistrationRevokesAndFailsClosed(t *testing.T) {
	for _, exitCode := range []string{"0", "1"} {
		t.Run(exitCode, func(t *testing.T) {
			a := mailAccessApp(t)
			a.artifactRoot = t.TempDir()
			dir := filepath.Join(a.artifactRoot, "mail")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			mod, err := loadModuleManifest(filepath.Join("..", "..", "modules", "mail"), "mail")
			if err != nil {
				t.Fatal(err)
			}
			a.reg["mail"] = mod
			if err = a.materializeResourceSecrets(); err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(t.TempDir(), "compose-probe")
			log := filepath.Join(t.TempDir(), "calls")
			if err = os.WriteFile(script, []byte("#!/bin/sh\nset -eu\ntest -n \"$ANAS_MAIL_ACCESS_REQUEST\"\nprintf '%s\\n' \"$*\" >> '"+log+"'\nexit "+exitCode+"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			a.compose = compose.CLI{Bin: []string{script}}
			previous := inspectComposeProjectOwners
			t.Cleanup(func() { inspectComposeProjectOwners = previous })
			inspectComposeProjectOwners = func(string) ([]string, error) { return nil, nil }
			if exitCode == "0" {
				if err := a.ensureResourcesFor("bookkeeping", a.artifactRoot); err != nil {
					t.Fatal("formal ensure", err)
				}
			}
			current := &deploymentManifest{Resources: []deploymentResource{{Consumer: "bookkeeping", ID: "mail", Contract: "mail_access", Provider: "mail", Interface: "webhook"}}}
			if outcomes, err := revokeRemovedMailApplications(a, current, current); err != nil || len(outcomes) != 0 {
				t.Fatal("kept registration revoked", err)
			}
			outcomes, err := revokeRemovedMailApplications(a, current, &deploymentManifest{})
			if exitCode == "0" {
				if err != nil || outcomes["bookkeeping.mail"] != resourceRevocationConfirmed {
					t.Fatal("revoke", err)
				}
			} else if err == nil || len(outcomes) != 0 {
				t.Fatal("failed revoke reported success")
			}
			if exitCode == "0" {
				if err := retainRemovedResources(a.base, current, &deploymentManifest{}, outcomes); err != nil {
					t.Fatal(err)
				}
				if a.validateMailAccessBinding(a.resourceRequests[0]) == nil {
					t.Fatal("removed registration silently re-added")
				}
			}
			body, _ := os.ReadFile(log)
			if !strings.Contains(string(body), "anas_mail_access_provision revoke") || strings.Contains(string(body), a.resourceRequests[0].Credential) {
				t.Fatal("wrong command or secret on command line")
			}
		})
	}
}
