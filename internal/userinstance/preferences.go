package userinstance

import "slices"

// PreferenceRequest is separate from provisioning. A service can neither
// select an engine ID nor grant membership or undo an administrative ban.
type PreferenceRequest struct {
	Anchor     string `json:"anchor"`
	Deployment string `json:"deployment"`
	Action     string `json:"action"`
}

func ValidPreferenceAction(action string) bool {
	switch action {
	case "read", "visit", "activity", "stop", "idle", "background", "always":
		return true
	}
	return false
}

type Preferences struct {
	Instance   string   `json:"instance"`
	Policy     string   `json:"policy"`
	Allowed    []string `json:"allowed"`
	ManualStop bool     `json:"manual_stop"`
}

func (p Preferences) Valid() bool {
	if !ValidID(p.Instance) || len(p.Allowed) == 0 || !slices.Contains(p.Allowed, p.Policy) {
		return false
	}
	for i, v := range p.Allowed {
		if !ValidPolicy(v) || slices.Contains(p.Allowed[:i], v) {
			return false
		}
	}
	return true
}
func ValidPolicy(v string) bool { return v == "background" || v == "always" || v == "idle" }
