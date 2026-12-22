package userinstance

import "errors"

var ErrUsageDenied = errors.New("instance usage denied")

// The actor comes from the authenticated gateway session. Only Core resolves
// the target instance number to a directory owner.
type UsageRequest struct {
	Anchor     string `json:"anchor"`
	Deployment string `json:"deployment"`
	Instance   string `json:"instance"`
}

type HomeUsage struct {
	Known      bool   `json:"known"`
	UsedBytes  uint64 `json:"used_bytes"`
	HasLimit   bool   `json:"has_limit"`
	LimitBytes uint64 `json:"limit_bytes"`
}

func (u HomeUsage) Valid() bool {
	if !u.Known {
		return u == (HomeUsage{})
	}
	return u.HasLimit == (u.LimitBytes > 0)
}
