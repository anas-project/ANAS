package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consoleconfig"
)

func TestGopeedBootstrapPreviewAndRegistration(t *testing.T) {
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		if err := os.Chown(path, 1000, 1000); err != nil {
			t.Fatal(err)
		}
	}
	ws := consoleconfig.Workspace{ID: "lab", Path: path}
	c := consoleconfig.Config{Mode: consoleconfig.ModeLAN, Port: 18080, ConsoleStore: t.TempDir(), Workspaces: []consoleconfig.Workspace{ws}}
	restarts := 0
	b := gopeedBootstrap{base: c, reload: func() (consoleconfig.Config, error) { return c, nil }, restart: func() { restarts++ }}
	params := map[string]any{"service_api_url": "https://other.test", "service_api_credentials_dir": "/tmp/other", "service_api_workspace": "other"}
	doc := application.ConfigDocument{"global": map[string]any{"base_domain": "home.test"}, "modules": map[string]any{"gopeed": map[string]any{"config": params}}}
	preview, err := b.prepare("lab", doc, false)
	if err != nil || preview.Status != "pending" || params["service_api_workspace"] != "other" {
		t.Fatal("read changed configuration", err)
	}
	proposed, err := b.prepare("lab", doc, true)
	if err != nil || proposed.Commit == nil || params["service_api_url"] != "https://anas.home.test:18080" || params["service_api_workspace"] != "lab" || params["service_api_credentials_dir"] != filepath.Join(c.ConsoleStore, "gopeed-clients/gopeed") {
		t.Fatal("untrusted service values", err)
	}
	if _, err := os.Stat(gopeedRecord(c)); !os.IsNotExist(err) || restarts != 0 {
		t.Fatal("preview published authority")
	}
	if err := proposed.Commit(); err != nil || restarts != 1 {
		t.Fatal("registration", err)
	}
	info, err := os.Stat(gopeedRecord(c))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("registration mode", err)
	}
	if os.Geteuid() == 0 {
		_, b.active, err = loadGopeedRegistration(c)
		if err != nil {
			t.Fatal(err)
		}
		ready, err := b.prepare("lab", doc, true)
		if err != nil || ready.Status != "ready" || ready.Commit != nil {
			t.Fatal("repeated setup would restart", err)
		}
	}
	c.Port++
	if err := proposed.Commit(); err == nil || restarts != 1 {
		t.Fatal("concurrent host change ignored")
	}
}

func TestFirstDeploymentWithoutGopeedBindsConsoleCertificate(t *testing.T) {
	path := t.TempDir()
	ws := consoleconfig.Workspace{ID: "lab", Path: path}
	c := consoleconfig.Config{Mode: consoleconfig.ModeLAN, Port: 18080, ConsoleStore: t.TempDir(), Workspaces: []consoleconfig.Workspace{ws}}
	restarts := 0
	b := gopeedBootstrap{base: c, reload: func() (consoleconfig.Config, error) { return c, nil }, restart: func() { restarts++ }}
	doc := application.ConfigDocument{"global": map[string]any{"base_domain": "home.test"}, "modules": map[string]any{"lego": map[string]any{}, "traefik": map[string]any{}}}

	preview, err := b.prepare("lab", doc, false)
	if err != nil || preview.Status != "pending" || restarts != 0 {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	if _, err := os.Stat(gopeedRecord(c)); !os.IsNotExist(err) {
		t.Fatal("preview published the binding")
	}
	setup, err := b.prepare("lab", doc, true)
	if err != nil || setup.Commit == nil {
		t.Fatalf("setup = %+v, %v", setup, err)
	}
	if err := setup.Commit(); err != nil || restarts != 1 {
		t.Fatal("binding not published", err)
	}

	// What the restarted daemon reads back.
	raw, err := os.ReadFile(gopeedRecord(c))
	if err != nil {
		t.Fatal(err)
	}
	var reg gopeedRegistration
	if err := json.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	next, active, err := reg.apply(c)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := configuredEnrollmentOrigin(next)
	if err != nil || origin != "https://anas.home.test:18080" || next.ServiceAPI != nil ||
		next.TLS.Lego.Certificate != filepath.Join(path, "data/lego/certs/certificates/home.test.crt") ||
		len(next.AllowedDNSHosts) != 1 || next.AllowedDNSHosts[0] != "anas.home.test" {
		t.Fatalf("restarted configuration = %+v, origin %q, %v", next, origin, err)
	}
	b.active = active
	// The browser resumes on "available"; a second save must not restart again.
	if settled, err := b.prepare("lab", doc, true); err != nil || settled.Status != "available" || settled.Commit != nil {
		t.Fatalf("settled = %+v, %v", settled, err)
	}
	doc["global"] = map[string]any{"base_domain": "new.test"}
	if changed, err := b.prepare("lab", doc, true); err != nil || changed.Commit == nil {
		t.Fatalf("domain change = %+v, %v", changed, err)
	}
	doc["global"] = map[string]any{"base_domain": "Bad Domain"}
	if _, err := b.prepare("lab", doc, true); err == nil {
		t.Fatal("accepted an invalid domain")
	} else if applicationError, ok := application.ErrorOf(err); !ok || applicationError.Code != "config_candidate_invalid" {
		t.Fatal("invalid domain blamed on Gopeed", err)
	}

	// Later administrator changes supersede the record without blocking startup.
	manual := c
	manual.TLS.Lego = &consoleconfig.LegoTLSPaths{BaseDomain: "manual.test"}
	if got, active, err := reg.apply(manual); err != nil || got.TLS.Lego.BaseDomain != "manual.test" || active.Workspace.ID != "" {
		t.Fatal("manual tls.lego was overridden", err)
	}
	removed := c
	removed.Workspaces = nil
	if got, _, err := reg.apply(removed); err != nil || got.TLS.Lego != nil {
		t.Fatal("removed workspace blocks startup", err)
	}
	b = gopeedBootstrap{base: manual}
	if setup, err := b.prepare("lab", doc, true); err != nil || setup.Status != "available" || setup.Commit != nil {
		t.Fatalf("manual tls.lego = %+v, %v", setup, err)
	}
}

func TestDeselectingGopeedKeepsConsoleCertificate(t *testing.T) {
	ws := consoleconfig.Workspace{ID: "lab", Path: t.TempDir()}
	other := consoleconfig.Workspace{ID: "other", Path: t.TempDir()}
	c := consoleconfig.Config{Mode: consoleconfig.ModeLAN, Port: 18080, ConsoleStore: t.TempDir(), Workspaces: []consoleconfig.Workspace{ws, other}}
	b := gopeedBootstrap{base: c, active: gopeedRegistration{Workspace: ws, Domain: "home.test", UID: 1000, GID: 1000, ClientDir: "/clients/gopeed", ManagedClient: true},
		reload: func() (consoleconfig.Config, error) { return c, nil }, restart: func() {}}
	doc := application.ConfigDocument{"global": map[string]any{"base_domain": "home.test"}, "modules": map[string]any{}}
	if setup, err := b.prepare("other", doc, true); err != nil || setup.Status != "available" || setup.Commit != nil {
		t.Fatalf("another workspace replaced the Gopeed registration: %+v, %v", setup, err)
	}
	setup, err := b.prepare("lab", doc, true)
	if err != nil || setup.Commit == nil {
		t.Fatalf("setup = %+v, %v", setup, err)
	}
	if err := setup.Commit(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(gopeedRecord(c))
	if err != nil {
		t.Fatal(err)
	}
	var reg gopeedRegistration
	if err := json.Unmarshal(raw, &reg); err != nil {
		t.Fatal(err)
	}
	next, _, err := reg.apply(c)
	if err != nil || next.TLS.Lego == nil || next.ServiceAPI != nil {
		t.Fatalf("restarted configuration = %+v, %v", next, err)
	}
}
