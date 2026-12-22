package control

import (
	"testing"
	"time"
)

func TestIdleRequiresWorkAndResponsesToEnd(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	base := Activity{LastAuthenticatedRequest: now.Add(-10 * time.Minute), Work: Work{Known: true}}
	if d := EvaluateIdle(now, 10*time.Minute, base); !d.Stop || d.Reason != "idle" {
		t.Fatal(d)
	}
	cases := map[string]struct {
		edit   func(*Activity)
		reason string
	}{
		"recent request":      {func(a *Activity) { a.LastAuthenticatedRequest = now.Add(-time.Second) }, "recent_request"},
		"observation restart": {func(a *Activity) { a.ObservationStartedAt = now.Add(-time.Second) }, "recent_request"},
		"inflight response":   {func(a *Activity) { a.InflightResponses = 1 }, "response_inflight"},
		"module hold":         {func(a *Activity) { a.Work.Hold = "background_work" }, "background_work"},
		"other module hold":   {func(a *Activity) { a.Work.Hold = "scheduled_job" }, "scheduled_job"},
		"failed observation":  {func(a *Activity) { a.Work.Known = false }, "work_unknown"},
		"unknown with hold":   {func(a *Activity) { a.Work = Work{Hold: "background_work"} }, "work_unknown"},
		"negative response":   {func(a *Activity) { a.InflightResponses = -1 }, "work_unknown"},
		"missing activity":    {func(a *Activity) { a.LastAuthenticatedRequest = time.Time{} }, "activity_unknown"},
		"clock moved back":    {func(a *Activity) { a.LastAuthenticatedRequest = now.Add(time.Second) }, "activity_unknown"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			value := base
			tc.edit(&value)
			if d := EvaluateIdle(now, 10*time.Minute, value); d.Stop || d.Reason != tc.reason {
				t.Fatal(d)
			}
		})
	}
	if EvaluateIdle(now, 0, base).Stop || EvaluateIdle(time.Time{}, time.Minute, base).Stop {
		t.Fatal("invalid timer admitted stop")
	}
}

func TestSettingsRejectUnboundedOrAmbiguousInput(t *testing.T) {
	valid := func() Settings {
		return Settings{MaxRunningUsers: 1, IdleTimeoutSeconds: 1, StartupTimeoutSeconds: 1, StopTimeoutSeconds: 1, RuntimeMemoryBudgetBytes: 3, ControllerMemoryLimitBytes: 1,
			Users: map[string]User{"a": {Anchor: "a", Enabled: true, MemoryLimitBytes: 2, Restart: 1}}}
	}
	if err := valid().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Settings){
		"no running slot":       func(s *Settings) { s.MaxRunningUsers = 0 },
		"nil users":             func(s *Settings) { s.Users = nil },
		"zero idle":             func(s *Settings) { s.IdleTimeoutSeconds = 0 },
		"start beyond runtime":  func(s *Settings) { s.StartupTimeoutSeconds = 301 },
		"stop beyond runtime":   func(s *Settings) { s.StopTimeoutSeconds = 301 },
		"no controller memory":  func(s *Settings) { s.ControllerMemoryLimitBytes = 0 },
		"budget below overhead": func(s *Settings) { s.RuntimeMemoryBudgetBytes = 1 },
		"empty anchor":          func(s *Settings) { s.Users["a"] = User{MemoryLimitBytes: 2} },
		"duplicate anchor":      func(s *Settings) { s.Users["b"] = s.Users["a"] },
		"no memory limit":       func(s *Settings) { s.Users["a"] = User{Anchor: "a"} },
		"memory over budget":    func(s *Settings) { s.Users["a"] = User{Anchor: "a", MemoryLimitBytes: 3} },
		"uncomparable policy":   func(s *Settings) { s.Users["a"] = User{Anchor: "a", MemoryLimitBytes: 2, Restart: []int{1}} },
	} {
		s := valid()
		edit(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRunPoliciesKeepBusyAndAlwaysRunning(t *testing.T) {
	for _, policy := range []string{"always", "idle", "background"} {
		t.Run(policy, func(t *testing.T) {
			cfg := settings(t)
			user := cfg.Users["record_a"]
			user.RunPolicy = policy
			cfg.Users["record_a"] = user
			f := fakeInstances()
			l := lifecycle(t, cfg, f, admitted)
			lease := acquire(t, l, a)
			if d, err := l.StopIfIdle(t.Context(), a, nil); err != nil || d.Stop {
				t.Fatal(d, err)
			}
			lease.Close()
			u := l.users[a]
			u.activityMu.Lock()
			u.lastRequest = time.Now().Add(-time.Hour)
			u.observationStarted = u.lastRequest
			u.activityMu.Unlock()
			if l.IdleDue(a, time.Now()) != (policy != "always") {
				t.Fatal("wrong idle schedule")
			}
			d, err := l.StopIfIdle(t.Context(), a, nil)
			if err != nil || d.Stop != (policy == "idle") {
				t.Fatal(d, err)
			}
		})
	}
}
