package consoleconfig

import (
	"path/filepath"
	"testing"
)

func TestLegoWorkspaceScope(t *testing.T) {
	ws := Workspace{ID: "lab", Path: t.TempDir()}
	c := Config{ConsoleStore: t.TempDir(), Mode: ModeLAN, Port: 18080, Workspaces: []Workspace{ws}}
	next, err := c.WithLegoWorkspace(ws, "home.test")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(ws.Path, "data/lego/certs/certificates")
	want := LegoTLSPaths{BaseDomain: "home.test", Certificate: dir + "/home.test.crt", PrivateKey: dir + "/home.test.key", Issuer: dir + "/home.test.issuer.crt",
		TrustBundle: dir + "/anas-trust-bundle.crt", InternalCA: dir + "/anas-internal-ca.crt", IssuerMark: dir + "/.issuer"}
	if *next.TLS.Lego != want || len(next.AllowedDNSHosts) != 1 || next.AllowedDNSHosts[0] != "anas.home.test" || next.ServiceAPI != nil {
		t.Fatalf("wrong console binding: %+v", next)
	}
	if c.TLS.Lego != nil || len(c.AllowedDNSHosts) != 0 {
		t.Fatal("original mutated")
	}
	for _, domain := range []string{"", "../../etc", "Home.test"} {
		if _, err := c.WithLegoWorkspace(ws, domain); err == nil {
			t.Fatalf("accepted domain %q", domain)
		}
	}
	if _, err := c.WithLegoWorkspace(Workspace{ID: "other", Path: ws.Path}, "home.test"); err == nil {
		t.Fatal("accepted an unregistered workspace")
	}
	c.Mode = ModeLoopback
	if _, err := c.WithLegoWorkspace(ws, "home.test"); err == nil {
		t.Fatal("accepted loopback mode")
	}
}

func TestGopeedRegistrationScope(t *testing.T) {
	ws := Workspace{ID: "lab", Path: t.TempDir()}
	c := Config{ConsoleStore: t.TempDir(), Mode: ModeLAN, Port: 18080, AllowedDNSHosts: []string{"lab.test"}, Workspaces: []Workspace{ws}}
	next, dir, err := c.WithGopeed(ws, "home.test", 1000, 1001)
	if err != nil {
		t.Fatal(err)
	}
	if c.ServiceAPI != nil || c.TLS.Lego != nil || len(c.AllowedDNSHosts) != 1 {
		t.Fatal("preview mutated original")
	}
	if dir != filepath.Join(c.ConsoleStore, "gopeed-clients/gopeed") || next.TLS.Lego.PrivateKey != filepath.Join(ws.Path, "data/lego/certs/certificates/home.test.key") || next.AllowedDNSHosts[1] != "anas.home.test" {
		t.Fatal("wrong host binding")
	}
	cl := next.ServiceAPI.Clients[0]
	if len(next.ServiceAPI.Clients) != 1 || !cl.Enabled || cl.UID != 1000 || cl.GID != 1001 || len(cl.Grants) != 1 || cl.Grants[0].Permission != "runtime.instances.control" || cl.Grants[0].Workspace != "lab" || len(cl.Grants[0].Resources) != 1 || cl.Grants[0].Resources[0] != "gopeed" {
		t.Fatal("excessive grant")
	}
	again, _, err := next.WithGopeed(ws, "home.test", 1000, 1001)
	if err != nil || len(again.ServiceAPI.Clients) != 1 || len(again.AllowedDNSHosts) != 2 {
		t.Fatal("not idempotent", err)
	}
	next.ServiceAPI.Clients[0].Enabled = false
	if _, _, err = next.WithGopeed(ws, "home.test", 1000, 1001); err == nil {
		t.Fatal("revoked access restored")
	}
	if _, _, err = c.WithGopeed(ws, "../../etc", 1000, 1001); err == nil {
		t.Fatal("accepted path as domain")
	}
	if _, _, err = c.WithGopeed(ws, "home.test", 0, 1001); err == nil {
		t.Fatal("root controller")
	}
}
