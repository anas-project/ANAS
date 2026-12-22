package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
	"golang.org/x/sys/unix"
)

// The two bridges are owned by a single instance. Docker allocates addresses.
// Only the dashboard joins the egress bridge. Its entrypoint must bind the
// internal address, never a wildcard or the egress interface.
type instanceBridges struct{ Private, Egress, Instance string }

func dashboardBridges(id string) (instanceBridges, error) {
	if !userinstance.ValidID(id) {
		return instanceBridges{}, errInstanceRegistry
	}
	return instanceBridges{"anas-" + id + "-private", "anas-" + id + "-egress", id}, nil
}

func (s *workspaceManagedInstances) dashboardCompose(module, anchor, id string, u *deployment.UserInstanceTemplate, env map[string]string) ([]byte, error) {
	b, err := dashboardBridges(id)
	if err != nil || !userinstance.ValidAnchor(anchor) || u.Validate() != nil || u.OIDC == nil || u.Auth != "oidc" || u.Port == 0 || u.Guard != nil || len(u.Files) != 0 {
		return nil, errInstanceRegistry
	}
	service, err := s.serviceConfig(module, id, u)
	if err != nil {
		return nil, err
	}
	// Private state is owned by the registered workspace user. Do not
	// inherit a root image default, even with all capabilities dropped.
	var owner unix.Stat_t
	if unix.Lstat(s.workspace, &owner) != nil || owner.Mode&unix.S_IFMT != unix.S_IFDIR || owner.Uid == 0 || owner.Gid == 0 || owner.Uid == ^uint32(0) || owner.Gid == ^uint32(0) {
		return nil, errInstanceRegistry
	}
	service["user"] = fmt.Sprintf("%d:%d", owner.Uid, owner.Gid)
	service["init"] = true
	service["restart"] = "no"
	service["environment"] = map[string]string{"ANAS_INSTANCE_OIDC_ISSUER": u.OIDC.Issuer, "ANAS_INSTANCE_PUBLIC_URL": u.OIDC.PublicURL, "ANAS_INSTANCE_OIDC_CLIENT_ID": u.OIDC.ClientID, "ANAS_INSTANCE_OIDC_SCOPES": "openid profile email", "ANAS_INSTANCE_OWNER": anchor, "ANAS_INSTANCE_PORT": strconv.Itoa(u.Port), "ANAS_INSTANCE_BIND_NAME": id + "-private"}
	// Use the controller's sealed TLS and DNS settings for the dashboard's
	// own OIDC discovery, token exchange and key lookup.
	if env != nil {
		dir, name := env["ANAS_TLS_CERTS_DIR"], env["ANAS_TLS_TRUST_BUNDLE_NAME"]
		dns, err := netip.ParseAddr(env["LOCAL_DNS_SERVER"])
		if err != nil || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name || strings.ContainsAny(dir+name, "$:\r\n") {
			return nil, errInstanceRegistry
		}
		service["dns"] = []string{dns.String()}
		const ca = "/run/anas/ca.pem"
		service["environment"].(map[string]string)["SSL_CERT_FILE"] = ca
		service["volumes"] = append(service["volumes"].([]map[string]any), map[string]any{"type": "bind", "source": filepath.Join(dir, name), "target": ca, "read_only": true, "bind": map[string]bool{"create_host_path": false}})
	}
	// Only egress can route externally. Compose v2.21 rejects gw_priority.
	service["networks"] = map[string]any{"private": map[string]any{"aliases": []string{id + "-private"}}, "egress": map[string]any{}}
	networks := map[string]any{}
	for key, name := range map[string]string{"private": b.Private, "egress": b.Egress} {
		n := map[string]any{"name": name, "driver": "bridge", "internal": key == "private", "enable_ipv6": false, "labels": map[string]string{"anas.instance": id}}
		if key == "private" {
			n["driver_opts"] = map[string]string{"com.docker.network.bridge.gateway_mode_ipv4": "isolated"}
		}
		networks[key] = n
	}
	return json.Marshal(map[string]any{"services": map[string]any{dashboardService(u, id): service}, "networks": networks})
}

type instanceNetwork struct {
	ID, Name, Driver, Scope string
	Internal, EnableIPv6    bool
	Labels, Options         map[string]string
	Containers              map[string]struct{ IPv4Address string }
}

func (b instanceBridges) validPair(rows []instanceNetwork) bool {
	if len(rows) != 2 {
		return false
	}
	private, out := rows[0], rows[1]
	if private.Name == b.Egress {
		private, out = out, private
	}
	for _, r := range rows {
		if !managedContainerID.MatchString(r.ID) || r.Driver != "bridge" || r.Scope != "local" || r.EnableIPv6 || r.Labels["anas.instance"] != b.Instance {
			return false
		}
	}
	if private.ID == out.ID || private.Name != b.Private || out.Name != b.Egress || !private.Internal || out.Internal || private.Options["com.docker.network.bridge.gateway_mode_ipv4"] != "isolated" {
		return false
	}
	return true
}

// Check before starting a stopped dashboard so it cannot listen on a
// bridge shared with an unexpected container, even during startup.
func (b instanceBridges) safeToStart(rows []instanceNetwork, gateway string) bool {
	if !b.validPair(rows) || !managedContainerID.MatchString(gateway) {
		return false
	}
	for _, row := range rows {
		for member := range row.Containers {
			if row.Name != b.Private || member != gateway {
				return false
			}
		}
	}
	return true
}

func (a *app) inspectDashboardBridges(ctx context.Context, env map[string]string, b instanceBridges) ([]instanceNetwork, error) {
	body, err := a.managedDockerOutput(ctx, env, "network", "inspect", b.Private, b.Egress)
	var rows []instanceNetwork
	if err != nil || json.Unmarshal(body, &rows) != nil || !b.validPair(rows) {
		return nil, errInstanceRegistry
	}
	if rows[0].Name == b.Egress {
		rows[0], rows[1] = rows[1], rows[0]
	}
	return rows, nil
}

func (b instanceBridges) endpoint(rows []instanceNetwork, engine, gateway string, port int, detached bool) (string, error) {
	if !b.validPair(rows) || !managedContainerID.MatchString(engine) || !managedContainerID.MatchString(gateway) || gateway == engine || port < 1 || port > 65535 {
		return "", errInstanceRegistry
	}
	private, out := rows[0], rows[1]
	if private.Name == b.Egress {
		private, out = out, private
	}
	if len(out.Containers) != 1 {
		return "", errInstanceRegistry
	}
	addr, err := netip.ParsePrefix(private.Containers[engine].IPv4Address)

	exit, e2 := netip.ParsePrefix(out.Containers[engine].IPv4Address)
	if err != nil || e2 != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || !exit.Addr().Is4() || !exit.Addr().IsPrivate() || addr.Overlaps(exit) {
		return "", errInstanceRegistry
	}
	if detached {
		if len(private.Containers) != 1 {
			return "", errInstanceRegistry
		}
		return "", nil
	}
	peer, e := netip.ParsePrefix(private.Containers[gateway].IPv4Address)
	if len(private.Containers) != 2 || e != nil || addr.Masked() != peer.Masked() || addr.Addr() == peer.Addr() {
		return "", errInstanceRegistry
	}
	return net.JoinHostPort(addr.Addr().String(), strconv.Itoa(port)), nil
}

// Reattach only the verified controller to an otherwise solitary engine.
// A successful connect is never evidence of the resulting membership.
func (a *app) dashboardEndpoint(ctx context.Context, env map[string]string, id, engine, gateway string, port int, reconnect bool) (string, error) {
	b, err := dashboardBridges(id)
	if err != nil {
		return "", err
	}
	rows, err := a.inspectDashboardBridges(ctx, env, b)
	if err != nil {
		return "", err
	}
	private := rows[0]
	if reconnect && len(private.Containers) == 1 && private.Containers[engine].IPv4Address != "" {
		// Validate the actual single-member networks before attaching anything.
		if _, err = b.endpoint(rows, engine, gateway, port, true); err != nil {
			return "", err
		}
		if _, err = a.managedDockerOutput(ctx, env, "network", "connect", private.ID, gateway); err != nil {
			return "", errInstanceRegistry
		}
		rows, err = a.inspectDashboardBridges(ctx, env, b)
		if err != nil {
			return "", err
		}
	}
	body, e := a.managedDockerOutput(ctx, env, "inspect", "--format", "{{json .NetworkSettings.Networks}}", engine)
	var attached map[string]struct{ NetworkID string }
	if e != nil || json.Unmarshal(body, &attached) != nil || len(attached) != 2 || attached[b.Private].NetworkID != private.ID {
		return "", errInstanceRegistry
	}
	for _, row := range rows {
		if attached[row.Name].NetworkID != row.ID {
			return "", errInstanceRegistry
		}
	}
	return b.endpoint(rows, engine, gateway, port, false)
}

// Deletion runs only after the exact stopped container has been removed.
// A previous attempt may already have removed one of the networks.
func (a *app) removeDashboardBridges(ctx context.Context, mod Module, env map[string]string, project, id string) error {
	b, err := dashboardBridges(id)
	if err != nil {
		return err
	}
	for _, name := range []string{b.Private, b.Egress} {
		raw, err := a.managedDockerOutput(ctx, env, "network", "ls", "--no-trunc", "--format", "{{.ID}} {{.Name}}", "--filter", "name="+name)
		if err != nil {
			return err
		}
		var network string
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[1] != name || network != "" || !managedContainerID.MatchString(fields[0]) {
				return errInstanceRegistry
			}
			network = fields[0]
		}
		if network == "" {
			continue
		}
		raw, err = a.managedDockerOutput(ctx, env, "network", "inspect", network)
		var rows []instanceNetwork
		if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != 1 {
			return errInstanceRegistry
		}
		n := rows[0]
		if n.ID != network || n.Name != name || n.Driver != "bridge" || n.Scope != "local" || n.Internal != (name == b.Private) || n.Labels["anas.instance"] != id || n.Labels["com.docker.compose.project"] != project {
			return errInstanceRegistry
		}
		if len(n.Containers) != 0 {
			if name != b.Private || len(n.Containers) != 1 {
				return errInstanceRegistry
			}
			gateway, err := a.observeManagedContainer(ctx, mod, env, project, mod.UserInstance.Controller)
			if err != nil || n.Containers[gateway.ID].IPv4Address == "" {
				return errInstanceRegistry
			}
			if _, err = a.managedDockerOutput(ctx, env, "network", "disconnect", network, gateway.ID); err != nil {
				return err
			}
		}
		if _, err = a.managedDockerOutput(ctx, env, "network", "rm", network); err != nil {
			return err
		}
	}
	return nil
}
