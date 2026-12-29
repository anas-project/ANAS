package consoleconfig

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/anas-project/ANAS/internal/serviceauth"
)

// WithLegoWorkspace points the console at the certificate Lego issues for the
// registered workspace and accepts its management host. An existing tls.lego
// keeps its paths.
func (c Config) WithLegoWorkspace(ws Workspace, domain string) (Config, error) {
	invalid := errors.New("console HTTPS requires a registered workspace and a valid domain")
	if c.Mode != ModeLAN || !slices.ContainsFunc(c.Workspaces, func(w Workspace) bool { return w.ID == ws.ID && w.Path == ws.Path }) {
		return Config{}, invalid
	}
	if c.TLS.Lego == nil {
		name, err := normalizeDNSHost(domain)
		if err != nil || domain != name {
			return Config{}, invalid
		}
		dir := filepath.Join(ws.Path, "data", "lego", "certs", "certificates")
		c.TLS.Lego = &LegoTLSPaths{BaseDomain: name, Certificate: filepath.Join(dir, name+".crt"), PrivateKey: filepath.Join(dir, name+".key"),
			Issuer: filepath.Join(dir, name+".issuer.crt"), TrustBundle: filepath.Join(dir, "anas-trust-bundle.crt"),
			InternalCA: filepath.Join(dir, "anas-internal-ca.crt"), IssuerMark: filepath.Join(dir, ".issuer")}
	}
	host := "anas." + c.TLS.Lego.BaseDomain
	if _, err := normalizeDNSHost(host); err != nil {
		return Config{}, invalid
	}
	if !slices.Contains(c.AllowedDNSHosts, host) {
		c.AllowedDNSHosts = append(slices.Clone(c.AllowedDNSHosts), host)
	}
	return c, nil
}

// WithGopeed derives only the service grant and Lego paths needed for the
// registered workspace. No directory, client identity or port comes from HTTP.
func (c Config) WithGopeed(ws Workspace, domain string, uid, gid int) (Config, string, error) {
	invalid := errors.New("Gopeed requires a registered non-root workspace, a valid domain and an unambiguous dedicated service client")
	if uid <= 0 || gid <= 0 || c.Mode != ModeLAN || !slices.Contains(c.Workspaces, ws) {
		return Config{}, "", invalid
	}
	c, err := c.WithLegoWorkspace(ws, domain)
	if err != nil {
		return Config{}, "", invalid
	}
	api := serviceauth.Config{Directory: filepath.Join(c.ConsoleStore, "gopeed-clients")}
	if c.ServiceAPI != nil {
		api = *c.ServiceAPI
		api.Clients = slices.Clone(api.Clients)
	}
	id := ""
	for _, client := range api.Clients {
		for _, grant := range client.Grants {
			if grant.Workspace != ws.ID || grant.Permission != "runtime.instances.control" || !slices.Contains(grant.Resources, "gopeed") {
				continue
			}
			if id != "" || !client.Enabled || len(client.Grants) != 1 || len(grant.Resources) != 1 || client.UID != uid || client.GID != gid {
				return Config{}, "", invalid
			}
			id = client.ID
		}
	}
	if id == "" {
		id = "gopeed"
		api.Clients = append(api.Clients, serviceauth.Client{ID: id, Enabled: true, UID: uid, GID: gid, Grants: []serviceauth.Grant{{Permission: "runtime.instances.control", Workspace: ws.ID, Resources: []string{"gopeed"}}}})
	}
	c.ServiceAPI = &api
	if err := validateServiceAPI(&c); err != nil {
		return Config{}, "", err
	}
	if err := validateResolvedStorageBoundary(c); err != nil {
		return Config{}, "", err
	}
	return c, filepath.Join(api.Directory, id), nil
}
