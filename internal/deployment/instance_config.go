package deployment

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/anas-project/ANAS/internal/actionabi"
)

var tokenFieldName = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_]{0,63}$")
var instanceSecret = regexp.MustCompile("^[a-f0-9]{64}$")

// ConfigJSON is the non-secret JSON object frozen at apply. Only the
// top-level token field can change. RawMessage preserves integer precision.
func (g *UserInstanceGuard) configFields() (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if g == nil || !tokenFieldName.MatchString(g.TokenField) || len(g.ConfigJSON) > 32768 || actionabi.DecodeTypedObject([]byte(g.ConfigJSON), &fields) != nil || len(fields) == 0 {
		return nil, ErrUserInstance
	}
	for name := range fields {
		if strings.EqualFold(name, g.TokenField) {
			return nil, ErrUserInstance
		}
	}
	return fields, nil
}

func (u *UserInstanceTemplate) PrivateConfig(token string) (map[string][]byte, error) {
	if u.Validate() != nil || !instanceSecret.MatchString(token) {
		return nil, ErrUserInstance
	}
	fields, err := u.Guard.configFields()
	if err != nil {
		return nil, err
	}
	fields[u.Guard.TokenField], _ = json.Marshal(token)
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, ErrUserInstance
	}
	return map[string][]byte{"config.json": raw}, nil
}

var profileAnchor = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

// An override can only adjust an individual's resources and file purposes.
// Image, entrypoint, authentication and controller stay module-wide.
type InstanceOverride struct {
	Disabled    bool               `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	Anchor      string             `yaml:"anchor" json:"anchor"`
	Files       []UserInstanceFile `yaml:"files" json:"files"`
	ConfigJSON  string             `yaml:"config_json" json:"config_json"`
	MemoryBytes int64              `yaml:"memory_bytes" json:"memory_bytes"`
	CPUMillis   int64              `yaml:"cpu_millis" json:"cpu_millis"`
	PidsLimit   int64              `yaml:"pids_limit" json:"pids_limit"`
	QuotaBytes  int64              `yaml:"quota_bytes" json:"quota_bytes"`
}

func (u *UserInstanceTemplate) withOverride(p InstanceOverride) *UserInstanceTemplate {
	c := *u
	g := *u.Guard
	c.Guard = &g
	c.Overrides = nil
	c.Files, c.MemoryBytes, c.CPUMillis = p.Files, p.MemoryBytes, p.CPUMillis
	g.ConfigJSON, g.PidsLimit, g.QuotaBytes = p.ConfigJSON, p.PidsLimit, p.QuotaBytes
	return &c
}

// AllowsAnchor checks the local deny list on the original template. Directory
// membership is checked separately. Shutdown still needs the disabled profile.
func (u *UserInstanceTemplate) AllowsAnchor(anchor string) bool {
	if u == nil || !profileAnchor.MatchString(anchor) || anchor == "00000000-0000-0000-0000-000000000000" {
		return false
	}
	for _, p := range u.Overrides {
		if p.Anchor == anchor && p.Disabled {
			return false
		}
	}
	return true
}

// ForAnchor returns the selected, immutable view of a validated template.
func (u *UserInstanceTemplate) ForAnchor(anchor string) *UserInstanceTemplate {
	if u == nil || u.Guard == nil || len(u.Overrides) == 0 {
		return u
	}
	for _, p := range u.Overrides {
		if p.Anchor == anchor {
			return u.withOverride(p)
		}
	}
	c := *u
	c.Overrides = nil
	return &c
}
