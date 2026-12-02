package hostaction

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
)

const (
	installationSchema        = "anas.host-action-installation/v3"
	runtimeInstallationSchema = "anas.host-action-installation/v4"
	installationPath          = "/etc/anas/hostd.json"
	activationSocketPath      = "/run/anas/hostd.sock"
	maxInstallationBytes      = 4096
)

// ReleaseIdentity is supplied by the installed binary and frozen job, never
// negotiated from a request. Development builds cannot activate the boundary.
type ReleaseIdentity struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
var releaseCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (r ReleaseIdentity) Validate() error {
	if len(r.Version) > 128 || !releaseVersion.MatchString(r.Version) || !releaseCommit.MatchString(r.Commit) {
		return ErrUnavailable
	}
	return nil
}

// This is root installation data, not a public/Module configuration schema.
// v3 retains its root-only policy. v4 explicitly enrolls one non-root runtime
// service identity; it confers no Incus or other root-action authority.
type installationPolicy struct {
	Schema      string               `json:"schema"`
	Release     ReleaseIdentity      `json:"release"`
	RuntimePeer *RuntimePeerIdentity `json:"runtime_peer,omitempty"`
	// Setup switches first-time web setup on or off (SETUP-R-002). Only a
	// root-only (v3) installation can carry it; absent means off.
	Setup *SetupPolicy `json:"setup,omitempty"`
}

// setup is the effective first-time setup policy.
func (p installationPolicy) setup() SetupPolicy {
	if p.Setup == nil {
		return SetupPolicy{}
	}
	return *p.Setup
}

type RuntimePeerIdentity struct {
	UID uint32 `json:"uid"`
	GID uint32 `json:"gid"`
}

func (p *RuntimePeerIdentity) valid() bool {
	return p != nil && p.UID > 0 && p.GID > 0 && p.UID < ^uint32(0) && p.GID < ^uint32(0)
}

func decodeInstallation(body []byte, expected ReleaseIdentity) (installationPolicy, error) {
	var p installationPolicy
	if expected.Validate() != nil || len(body) == 0 || len(body) > maxInstallationBytes || json.Unmarshal(body, &p) != nil {
		return p, ErrUnavailable
	}
	// Exact canonical keys and numbers reject duplicates, aliases, unknowns,
	// nulls and escaped-key tricks without a second permissive JSON parser.
	canonical, err := json.Marshal(p)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, body) != nil || !bytes.Equal(canonical, compact.Bytes()) ||
		(p.Schema != installationSchema && p.Schema != runtimeInstallationSchema) ||
		(p.Schema == installationSchema && p.RuntimePeer != nil) ||
		(p.Schema == runtimeInstallationSchema && (!p.RuntimePeer.valid() || p.Setup != nil)) || !p.Setup.valid() || p.Release != expected {
		return installationPolicy{}, ErrUnavailable
	}
	return p, nil
}

func (p installationPolicy) peers() PeerPolicy { return PeerPolicy{runtime: p.RuntimePeer} }

func (p installationPolicy) socketGroup() uint32 {
	if p.RuntimePeer != nil {
		return p.RuntimePeer.GID
	}
	return admittedPeer.gid
}
func (p installationPolicy) socketMode() uint32 {
	if p.RuntimePeer != nil {
		return 0660
	}
	return 0600
}
func (p installationPolicy) fileMode() uint32 {
	if p.RuntimePeer != nil {
		return 0640
	}
	return 0600
}

// Accept=yes hands over one connected fd, rather than a listening socket.
// Environment markers describe that handoff; they are NOT peer authentication.
func checkActivationEnvironment(pid int, lookup func(string) string) error {
	if pid <= 0 || lookup == nil || lookup("LISTEN_PID") != strconv.Itoa(pid) ||
		lookup("LISTEN_FDS") != "1" || lookup("LISTEN_FDNAMES") != "connection" {
		return ErrUnavailable
	}
	return nil
}
