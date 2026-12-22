package userinstance

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
)

const RegistryLimit = 4 << 20

var ErrRegistry = errors.New("user instance registry unavailable")
var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

// EngineOrigin pins the daemon's immutable container identity across releases.
// File authorization always belongs to the active deployment.
type EngineOrigin struct {
	Artifact  string `json:"artifact"`
	Container string `json:"container"`
	Hash      string `json:"hash"`
}

var artifactPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

type Record struct {
	Engine      *EngineOrigin `json:"engine,omitempty"`
	DefaultOnly bool          `json:"default_only,omitempty"`
	LastVisit   int64         `json:"last_visit,omitempty"`
	Policy      string        `json:"policy,omitempty"`
	ManualStop  bool          `json:"manual_stop,omitempty"`
	Disabled    bool          `json:"disabled,omitempty"`
	TokenDigest string        `json:"token_digest,omitempty"`
	ID          string        `json:"id"`
	Stage       string        `json:"stage"`
	Failure     string        `json:"failure,omitempty"`
}

type Registry struct {
	Module string            `json:"module"`
	People map[string]Record `json:"people"`
}

func DecodeRegistry(raw []byte, module string) (Registry, error) {
	var registry Registry
	if len(raw) > RegistryLimit || json.Unmarshal(raw, &registry) != nil || registry.Module != module || registry.People == nil {
		return registry, ErrRegistry
	}
	canonical, err := json.Marshal(registry)
	if err != nil || !bytes.Equal(raw, canonical) {
		return registry, ErrRegistry
	}
	seen := map[string]bool{}
	for anchor, r := range registry.People {
		if r.DefaultOnly && r.Policy != "" || r.LastVisit < 0 || r.Policy != "" && !ValidPolicy(r.Policy) || !ValidAnchor(anchor) || !ValidID(r.ID) || seen[r.ID] {
			return registry, ErrRegistry
		}
		if r.TokenDigest != "" && !digestPattern.MatchString(r.TokenDigest) {
			return registry, ErrRegistry
		}
		if e := r.Engine; e != nil && (r.TokenDigest == "" || !artifactPattern.MatchString(e.Artifact) || !digestPattern.MatchString(e.Container) || !digestPattern.MatchString(e.Hash)) {
			return registry, ErrRegistry
		}
		seen[r.ID] = true
		switch r.Stage {
		case "directory", "container":
			if r.Failure != "" && r.Failure != r.Stage+"_failed" {
				return registry, ErrRegistry
			}
		case "deleting":
			if !r.Disabled || !r.ManualStop || r.Failure != "" || r.Engine == nil {
				return registry, ErrRegistry
			}
		case "ready":
			if r.Failure != "" {
				return registry, ErrRegistry
			}
		default:
			return registry, ErrRegistry
		}
	}
	return registry, nil
}

// ReadyOwner never selects an unfinished or ambiguous registration.
func (r Registry) ReadyOwner(id string, limit int) (string, error) {
	if len(r.People) > limit || !ValidID(id) {
		return "", ErrRegistry
	}
	for anchor, v := range r.People {
		if v.ID == id && v.Stage == "ready" && v.TokenDigest != "" {
			return anchor, nil
		}
	}
	return "", ErrRegistry
}
