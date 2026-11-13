// TEST_CASES: MAILACCESS-T-009
package runner

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
)

// Use the actual consumer manifest rather than the old synthetic Resource
// fixture, so its interface selector and registration paths cannot drift.
func TestMailAccessBookkeepingManifestResourceBindings(t *testing.T) {
	reg, err := loadRegistry("../..")
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := loadContractRegistry(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	a := mailAccessApp(t)
	a.cfg = &config.File{}
	a.reg, a.contracts = reg, contracts
	// Provider endpoint facts are synthetic here; no Compose job is run.
	a.env["POSTGRES_HOST"] = "postgres"
	a.env["POSTGRES_PORT"] = "5432"
	a.env["POSTGRES_NETWORK_NAME"] = "bookkeeping_test_database"
	a.resolvedBindings = nil
	mod := reg["bookkeeping"]
	for key, value := range mod.Defaults {
		a.env[key] = value
	}
	for _, dep := range mod.RequiresContracts {
		if _, err := a.resolveContractDependency(mod.Name, mod, dep); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.materializeResourceSecrets(); err != nil {
		t.Fatal(err)
	}
	if len(a.resourceRequests) != 2 {
		t.Fatal("expected independent database and Mail Resources")
	}
	var registration ResourceRequest
	for _, r := range a.resourceRequests {
		if r.Contract == "mail_access" {
			registration = r
		}
	}
	if registration.Provider != "mail" || registration.Interface != "webhook" || registration.ID != "mail" {
		t.Fatal("consumer binding did not resolve")
	}
	job := map[string]string{}
	if err := a.projectMailAccessProviderEnv(job, registration); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Declaration struct {
			WebhookURI         string   `json:"webhook_uri"`
			ConfigurationURI   string   `json:"configuration_entry_uri"`
			RequiredMode       string   `json:"required_delivery_mode"`
			RequiredInterfaces []string `json:"required_interfaces"`
		} `json:"declaration"`
	}
	if json.Unmarshal([]byte(job["ANAS_MAIL_ACCESS_REQUEST"]), &request) != nil {
		t.Fatal("invalid registration request")
	}
	d := request.Declaration
	if d.WebhookURI != "https://book.example.test/api/mail/webhook" || d.ConfigurationURI != "https://book.example.test/settings/mail" || d.RequiredMode != "body" || len(d.RequiredInterfaces) != 4 {
		t.Fatal("consumer registration lost fixed destination or required interfaces")
	}
	if err := a.publishModuleResources("bookkeeping"); err != nil {
		t.Fatal(err)
	}
	p := mailAccessResourcePrefix("bookkeeping", "mail")
	if a.scopedEnv("bookkeeping")[p+"APPLICATION_SECRET"] == "" || a.scopedEnv("mail")[p+"APPLICATION_SECRET"] != "" {
		t.Fatal("consumer secret projection crossed module boundary")
	}
	if !mod.IdentityAppGroup || len(mod.Applications) != 1 || mod.Applications[0].URLFrom != "BOOKKEEPING_URL" {
		t.Fatal("catalog or admission declaration missing")
	}
}
