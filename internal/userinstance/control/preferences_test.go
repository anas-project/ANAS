package control

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func TestPolicyManualStopSurvivesRestart(t *testing.T) {
	cfg := settings(t)
	delete(cfg.Users, "record_b")
	f := fakeInstances()
	id := "u-" + strings.Repeat("b", 32)
	r := f.state["private-1"]
	r.Instance = id
	f.state[id] = r
	p := userinstance.Preferences{Instance: id, Allowed: []string{"always", "background"}, Policy: "always"}
	var denied bool
	transientRead := true
	reports := 0
	newController := func() *Lifecycle {
		l, err := NewLifecycle(t.Context(), cfg, []Binding{{a, id}}, f, admitted)
		if err != nil {
			t.Fatal(err)
		}
		l.SetPreferenceAccess(func(ctx context.Context, anchor, action string) (userinstance.Preferences, error) {
			if denied || anchor != a {
				return userinstance.Preferences{}, ErrDenied
			}
			switch action {
			case "activity":
				reports++
			case "visit":
				p.ManualStop = false
			case "stop":
				p.ManualStop = true
			case "background":
				p.Policy = action
			case "read":
				if transientRead {
					transientRead = false
					return userinstance.Preferences{}, instanceclient.ErrUnknown
				}
			default:
				return userinstance.Preferences{}, ErrDenied
			}
			return p, nil
		})
		return l
	}
	l := newController()
	if err := l.RestorePolicy(t.Context(), a, admitted); err != nil || f.count("start") != 1 || l.IdleDue(a, time.Now().Add(24*time.Hour)) {
		t.Fatal("always", err)
	}
	if _, err := l.OwnerAction(t.Context(), a, "stop"); err != nil || !p.ManualStop || f.count("stop") != 1 {
		t.Fatal("manual stop", err)
	}
	l = newController()
	if err := l.RestorePolicy(t.Context(), a, admitted); err != nil || f.count("start") != 1 {
		t.Fatal("manual stop forgotten", err)
	}
	lease := acquire(t, l, a)
	lease.Close()
	acquire(t, l, a).Close()
	if reports != 0 {
		t.Fatal("reported every request")
	}
	l.lookup(a).lastReport = time.Now().Add(-time.Minute)
	acquire(t, l, a).Close()
	if reports != 1 {
		t.Fatal("missed activity")
	}
	if p.ManualStop || f.count("start") != 2 {
		t.Fatal("explicit visit did not resume")
	}
	if _, err := l.OwnerPolicy(t.Context(), a, "idle"); err == nil {
		t.Fatal("outside allowed set")
	}
	if _, err := l.OwnerPolicy(t.Context(), a, "background"); err != nil || !l.IdleDue(a, time.Now().Add(24*time.Hour)) {
		t.Fatal("background", err)
	}
	denied = true
	if err := l.RestorePolicy(t.Context(), a, admitted); err == nil || f.count("start") != 2 {
		t.Fatal("unknown authority admitted")
	}
}
