package control

import (
	"context"
	"errors"
	"os"
	"testing"

	shared "github.com/anas-project/ANAS/internal/userinstance/control"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

const anchorA = "00000000-0000-4000-8000-000000000001"

func fixture(t *testing.T) config.Config {
	t.Helper()
	body, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSettingsCarryCapacityAndWholePolicyAsRestartKey(t *testing.T) {
	cfg := fixture(t)
	s := Settings(cfg)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.MaxRunningUsers != cfg.MaxRunningUsers || s.IdleTimeoutSeconds != cfg.IdleTimeoutSeconds || s.StartupTimeoutSeconds != cfg.StartupTimeoutSeconds ||
		s.StopTimeoutSeconds != cfg.StopTimeoutSeconds || s.RuntimeMemoryBudgetBytes != cfg.RuntimeMemoryBudgetBytes ||
		s.ControllerMemoryLimitBytes != cfg.ControllerMemoryLimitBytes || len(s.Users) != len(cfg.Users) {
		t.Fatalf("settings = %+v", s)
	}
	policy, enabled, _ := cfg.EffectivePolicy(anchorA)
	if u := s.Users["record_a"]; u.Anchor != anchorA || u.Enabled != enabled || u.MemoryLimitBytes != policy.MemoryLimitBytes || u.Restart != policy {
		t.Fatalf("user = %+v", u)
	}

	// Any effective-policy change for a running engine needs a restart, and a
	// renamed configuration record keeps ownership by anchor.
	p, err := shared.NewCapacity(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Reserve(anchorA); err != nil {
		t.Fatal(err)
	}
	cfg.Users["renamed"] = cfg.Users["record_a"]
	delete(cfg.Users, "record_a")
	if err := p.Reconfigure(Settings(cfg)); err != nil {
		t.Fatal("record rename changed ownership", err)
	}
	u := cfg.Users["renamed"]
	zero := int64(0)
	u.Overrides.FileServeBPS = &zero
	cfg.Users["renamed"] = u
	if err := p.Reconfigure(Settings(cfg)); !errors.Is(err, ErrRestartRequired) {
		t.Fatal("unapplied policy claimed effective", err)
	}
}

func TestLifecycleRejectsInvalidGopeedConfigurationBeforeRuntime(t *testing.T) {
	cfg := fixture(t)
	cfg.MaxUsers = 0
	called := false
	api := apiFunc(func() { called = true })
	if _, err := NewLifecycle(t.Context(), cfg, []Binding{{Anchor: anchorA, Instance: "private-1"}}, api, func(context.Context, string) error { return nil }); !errors.Is(err, ErrLifecycleConfig) || called {
		t.Fatal("invalid configuration reached the runtime", err)
	}
}

func TestWorkReducesToSharedHoldReasons(t *testing.T) {
	for name, tc := range map[string]struct {
		work Work
		want shared.Work
	}{
		"idle":             {Work{Known: true}, shared.Work{Known: true}},
		"unknown":          {Work{Queued: 1}, shared.Work{}},
		"negative counter": {Work{Known: true, Checking: -1}, shared.Work{}},
		"queued":           {Work{Known: true, Queued: 1}, shared.Work{Known: true, Hold: "background_work"}},
		"extension":        {Work{Known: true, OtherWork: true}, shared.Work{Known: true, Hold: "background_work"}},
		"seeding":          {Work{Known: true, SeedingRequired: true}, shared.Work{Known: true, Hold: "seeding_required"}},
		"work and seeding": {Work{Known: true, Downloading: 1, SeedingRequired: true}, shared.Work{Known: true, Hold: "background_work"}},
	} {
		if got := tc.work.Shared(); got != tc.want {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	failing := errors.New("socket")
	if w, err := Observer(func(context.Context) (Work, error) { return Work{Known: true, SeedingRequired: true}, failing })(t.Context()); !errors.Is(err, failing) || w.Hold != "seeding_required" {
		t.Fatal(w, err)
	}
	if Observer(nil) != nil {
		t.Fatal("nil observer must stay nil so StopIfIdle keeps the instance")
	}
	if w, err := AnchorObserver(func(_ context.Context, anchor string) (Work, error) { return Work{Known: anchor == anchorA}, nil })(t.Context(), anchorA); err != nil || !w.Known {
		t.Fatal(w, err)
	}
}

type apiFunc func()

func (f apiFunc) Control(context.Context, string, string, string, int64) (instanceclient.Result, error) {
	f()
	return instanceclient.Result{}, errors.New("unexpected runtime call")
}
