package deployment

import (
	"errors"
	"math"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

var ErrUserInstance = errors.New("invalid per-user instance template")

// UserInstanceFile fixes a single file purpose. Identity, service names and
// host paths cannot be supplied by a template or the visiting user.
type UserInstanceFile struct {
	Scope   string `yaml:"scope" json:"scope"`
	Purpose string `yaml:"purpose" json:"purpose"`
	Access  string `yaml:"access" json:"access"`
	Target  string `yaml:"target" json:"target"`
}

func (f UserInstanceFile) Spec(actor, service string) fileaccess.Spec {
	return fileaccess.Spec{Actor: actor, Service: service, Scope: f.Scope, Purpose: f.Purpose, Access: f.Access, Target: f.Target, DeletionPolicy: "retain"}
}

func mountsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// UserInstanceGuard selects the file and network guard used by socket engines.
// The host receives no commands, source paths or network names from the caller.
type UserInstanceGuard struct {
	QuotaBytes         int64  `yaml:"quota_bytes,omitempty" json:"quota_bytes,omitempty"`
	ConfigJSON         string `yaml:"config_json,omitempty" json:"config_json,omitempty"`
	TokenField         string `yaml:"token_field,omitempty" json:"token_field,omitempty"`
	PreparationService string `yaml:"preparation_service" json:"preparation_service"`
	FileTarget         string `yaml:"file_target" json:"file_target"`
	MinFreeBytes       int64  `yaml:"min_free_bytes" json:"min_free_bytes"`
	PidsLimit          int64  `yaml:"pids_limit" json:"pids_limit"`
}

// InstanceOIDC fixes one public client for the gateway and its backends.
type InstanceOIDC struct {
	Issuer    string `yaml:"issuer" json:"issuer"`
	PublicURL string `yaml:"public_url" json:"public_url"`
	ClientID  string `yaml:"client_id" json:"client_id"`
}

func (o InstanceOIDC) valid() bool {
	if !managedServiceName.MatchString(o.ClientID) {
		return false
	}
	for _, address := range []string{o.Issuer, o.PublicURL} {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(address, "$#\\ \t\r\n") || address == o.PublicURL && address != "https://"+u.Host {
			return false
		}
	}
	return true
}

// UserInstanceTemplate is an allowlist. It deliberately has no Docker flags,
// host paths or arbitrary mounts. StateTarget is a path inside the container.
// The source directory and service name are derived by Core at provision time.
type UserInstanceTemplate struct {
	OIDC          *InstanceOIDC      `yaml:"oidc,omitempty" json:"oidc,omitempty"`
	Overrides     []InstanceOverride `yaml:"overrides,omitempty" json:"overrides,omitempty"`
	Guard         *UserInstanceGuard `yaml:"guard,omitempty" json:"guard,omitempty"`
	Files         []UserInstanceFile `yaml:"files,omitempty" json:"files,omitempty"`
	Controller    string             `yaml:"controller" json:"controller"`
	Service       string             `yaml:"service" json:"service"`
	Image         string             `yaml:"image" json:"image"`
	Command       []string           `yaml:"command,omitempty" json:"command,omitempty"`
	StateTarget   string             `yaml:"state_target" json:"state_target"`
	Socket        string             `yaml:"socket,omitempty" json:"socket,omitempty"`
	Port          int                `yaml:"port,omitempty" json:"port,omitempty"`
	HealthPath    string             `yaml:"health_path" json:"health_path"`
	Auth          string             `yaml:"auth" json:"auth"`
	DefaultPolicy string             `yaml:"default_policy" json:"default_policy"`
	Policies      []string           `yaml:"policies" json:"policies"`
	MemoryBytes   int64              `yaml:"memory_bytes" json:"memory_bytes"`
	CPUMillis     int64              `yaml:"cpu_millis" json:"cpu_millis"`
	MaxUsers      int                `yaml:"max_users" json:"max_users"`
	// Zero means the module declares only a registration limit.
	MaxRunningUsers int `yaml:"max_running_users,omitempty" json:"max_running_users,omitempty"`
	RevokeSeconds   int `yaml:"revoke_seconds" json:"revoke_seconds"`
}

func templatePath(s string) bool {
	return path.IsAbs(s) && path.Clean(s) == s && !strings.ContainsAny(s, "$\\\x00\r\n?#:")
}

func (u *UserInstanceTemplate) Validate() error {
	if u == nil || !managedServiceName.MatchString(u.Controller) || !managedServiceName.MatchString(u.Service) || u.Service == u.Controller ||
		u.Image == "" || strings.HasPrefix(u.Image, "-") || strings.ContainsAny(u.Image, " $\t\r\n\x00") ||
		!templatePath(u.StateTarget) || u.StateTarget == "/" || !templatePath(u.HealthPath) ||
		u.MemoryBytes <= 0 || u.CPUMillis <= 0 || u.MaxUsers <= 0 || u.MaxRunningUsers < 0 || u.MaxRunningUsers > u.MaxUsers || u.RevokeSeconds <= 0 {
		return ErrUserInstance
	}
	if (u.Socket == "") == (u.Port == 0) || u.Port < 0 || u.Port > 65535 || u.Socket != "" && (!templatePath(u.Socket) || !strings.HasPrefix(u.Socket, "/run/") || path.Base(u.Socket) == "docker.sock") {
		return ErrUserInstance
	}
	switch u.Auth {
	case "none", "token", "trusted_header", "oidc":
	default:
		return ErrUserInstance
	}
	if !slices.Contains(u.Policies, u.DefaultPolicy) {
		return ErrUserInstance
	}
	for i, p := range u.Policies {
		if slices.Contains(u.Policies[:i], p) {
			return ErrUserInstance
		}
		switch p {
		case "idle", "background", "always":
		default:
			return ErrUserInstance
		}
	}
	if len(u.Files) > 16 || len(u.Service) > 95 {
		return ErrUserInstance
	}
	reserved := []string{u.StateTarget, "/state", "/run", "/proc", "/sys", "/dev"}
	for i, f := range u.Files {
		if f.Spec("", u.Service).ValidateIntent() != nil {
			return ErrUserInstance
		}
		for _, r := range reserved {
			if mountsOverlap(f.Target, r) {
				return ErrUserInstance
			}
		}
		for _, prior := range u.Files[:i] {
			if f.Scope == prior.Scope && f.Purpose == prior.Purpose {
				return ErrUserInstance
			}
		}
		reserved = append(reserved, f.Target)
	}
	if u.OIDC != nil && (!u.OIDC.valid() || u.Auth != "oidc" || u.Guard != nil || u.Port == 0 || len(u.Files) != 0) {
		return ErrUserInstance
	}
	if g := u.Guard; g != nil {
		if g.QuotaBytes < 0 {
			return ErrUserInstance
		}
		if g.TokenField != "" || g.ConfigJSON != "" {
			if _, err := g.configFields(); err != nil {
				return err
			}
		}
		ipc := path.Dir(u.Socket)
		if !managedServiceName.MatchString(g.PreparationService) || g.PreparationService == u.Controller || g.PreparationService == u.Service ||
			g.MinFreeBytes < 1 || g.PidsLimit < 1 || u.CPUMillis > math.MaxInt64/1_000_000 || u.Auth != "token" || u.StateTarget != "/state" || len(u.Command) != 0 ||
			!strings.HasPrefix(ipc, "/run/") || mountsOverlap(ipc, "/run/anas") || !slices.ContainsFunc(u.Files, func(f UserInstanceFile) bool {
			return f.Scope == "personal" && f.Target == g.FileTarget && f.Access == "read_write"
		}) {
			return ErrUserInstance
		}
	}
	if len(u.Overrides) > 0 {
		if u.Guard == nil || len(u.Overrides) > u.MaxUsers {
			return ErrUserInstance
		}
		seen := map[string]bool{}
		for _, p := range u.Overrides {
			if !profileAnchor.MatchString(p.Anchor) || p.Anchor == "00000000-0000-0000-0000-000000000000" || seen[p.Anchor] || p.ConfigJSON == "" || u.withOverride(p).Validate() != nil {
				return ErrUserInstance
			}
			seen[p.Anchor] = true
		}
	}
	for _, arg := range u.Command {
		if strings.ContainsAny(arg, "\x00$") {
			return ErrUserInstance
		}
	}
	return nil
}

func (u *UserInstanceTemplate) Clone() *UserInstanceTemplate {
	if u == nil {
		return nil
	}
	c := *u
	if u.OIDC != nil {
		o := *u.OIDC
		c.OIDC = &o
	}
	if u.Guard != nil {
		g := *u.Guard
		c.Guard = &g
	}
	c.Overrides = slices.Clone(u.Overrides)
	for i := range c.Overrides {
		c.Overrides[i].Files = slices.Clone(c.Overrides[i].Files)
	}
	c.Files = slices.Clone(u.Files)
	c.Command = slices.Clone(u.Command)
	c.Policies = slices.Clone(u.Policies)
	return &c
}

// ResolvePolicy applies an optional administrator restriction before a user's
// choice. An explicitly empty restriction is not an unrestricted policy.
func (u *UserInstanceTemplate) ResolvePolicy(allowed []string, choice string) (string, error) {
	if err := u.Validate(); err != nil {
		return "", err
	}
	if allowed == nil {
		allowed = u.Policies
	}
	for i, v := range allowed {
		if !slices.Contains(u.Policies, v) || slices.Contains(allowed[:i], v) {
			return "", ErrUserInstance
		}
	}
	if choice == "" {
		choice = u.DefaultPolicy
	}
	if !slices.Contains(allowed, choice) {
		return "", ErrUserInstance
	}
	return choice, nil
}
