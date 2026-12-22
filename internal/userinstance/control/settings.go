package control

import (
	"errors"
	"math"
	"reflect"
	"time"
)

// ErrSettings reports settings that cannot bound capacity or timing.
var ErrSettings = errors.New("invalid user instance settings")

// User is one person's admission record. The anchor is the permanent directory
// identity; the map key in Settings.Users is only a configuration label.
type User struct {
	Anchor           string
	Enabled          bool
	RunPolicy        string // Empty retains the existing probe-based behavior.
	MemoryLimitBytes int64
	// Restart is the Module's effective runtime policy for this person. It is
	// opaque here and must be comparable: a different value while the instance
	// is active means the instance has to stop before the change applies.
	Restart any
}

// Settings is the Module-neutral input of Capacity and Lifecycle. A Module
// derives it from its own validated configuration.
type Settings struct {
	MaxRunningUsers            int64
	IdleTimeoutSeconds         int64
	StartupTimeoutSeconds      int64
	StopTimeoutSeconds         int64
	RuntimeMemoryBudgetBytes   int64
	ControllerMemoryLimitBytes int64
	Users                      map[string]User
}

// Validate checks only what capacity and lifecycle decisions depend on. It
// does not replace the Module's own configuration validation.
func (s Settings) Validate() error {
	if s.MaxRunningUsers <= 0 || s.Users == nil {
		return ErrSettings
	}
	for _, seconds := range []int64{s.IdleTimeoutSeconds, s.StartupTimeoutSeconds, s.StopTimeoutSeconds} {
		if seconds <= 0 || seconds > math.MaxInt64/int64(time.Second) {
			return ErrSettings
		}
	}
	if s.StartupTimeoutSeconds > 300 || s.StopTimeoutSeconds > 300 ||
		s.ControllerMemoryLimitBytes <= 0 || s.RuntimeMemoryBudgetBytes <= s.ControllerMemoryLimitBytes {
		return ErrSettings
	}
	seen := map[string]bool{}
	for _, u := range s.Users {
		if seen[u.Anchor] || !u.valid(s.RuntimeMemoryBudgetBytes-s.ControllerMemoryLimitBytes) {
			return ErrSettings
		}
		seen[u.Anchor] = true
	}
	return nil
}

func (s Settings) user(anchor string) (User, bool) {
	for _, u := range s.Users {
		if u.Anchor == anchor {
			return u, true
		}
	}
	return User{}, false
}

func (u User) valid(budget int64) bool {
	switch u.RunPolicy {
	case "", "idle", "background", "always":
	default:
		return false
	}
	return u.Anchor != "" && u.MemoryLimitBytes > 0 && u.MemoryLimitBytes <= budget && (u.Restart == nil || reflect.ValueOf(u.Restart).Comparable())
}
