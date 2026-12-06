package control

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

const a = "00000000-0000-4000-8000-000000000001"
const b = "00000000-0000-4000-8000-000000000002"
const c = "00000000-0000-4000-8000-000000000003"

const userMemory = 536870912

// settings mirrors a two-person Module configuration: two running slots and
// room for the controller plus two instances.
func settings(t *testing.T) Settings {
	t.Helper()
	cfg := Settings{MaxRunningUsers: 2, IdleTimeoutSeconds: 600, StartupTimeoutSeconds: 60, StopTimeoutSeconds: 30,
		RuntimeMemoryBudgetBytes: 1342177280, ControllerMemoryLimitBytes: 268435456,
		Users: map[string]User{
			"record_a": {Anchor: a, Enabled: true, MemoryLimitBytes: userMemory, Restart: "policy-a"},
			"record_b": {Anchor: b, Enabled: true, MemoryLimitBytes: userMemory, Restart: "policy-b"},
		}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}
func pool(t *testing.T, cfg Settings) *Capacity {
	t.Helper()
	p, err := NewCapacity(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConcurrentWakeupsConsumeOneReservation(t *testing.T) {
	cfg := settings(t)
	p := pool(t, cfg)
	var created atomic.Int64
	var wg sync.WaitGroup
	for range 128 {
		wg.Go(func() {
			_, fresh, err := p.Reserve(a)
			if err != nil {
				t.Error(err)
			}
			if fresh {
				created.Add(1)
			}
		})
	}
	wg.Wait()
	s := p.Snapshot()
	if created.Load() != 1 || s.RunningUsers != 1 || s.ReservedMemoryBytes != 805306368 {
		t.Fatalf("wrong allocation: %d %+v", created.Load(), s)
	}
}

func TestAtomicRunningLimitAcrossUsers(t *testing.T) {
	cfg := settings(t)
	cfg.Users["record_c"] = User{Anchor: c, Enabled: true, MemoryLimitBytes: userMemory}
	p := pool(t, cfg)
	var admitted atomic.Int64
	var wg sync.WaitGroup
	for _, anchor := range []string{a, b, c} {
		wg.Go(func() {
			_, _, err := p.Reserve(anchor)
			if err == nil {
				admitted.Add(1)
			} else if !errors.Is(err, ErrCapacity) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if admitted.Load() != 2 || p.Snapshot().RunningUsers != 2 {
		t.Fatal("running limit was not atomic")
	}
}

func TestMemoryBudgetCanRejectWithFreeUserSlots(t *testing.T) {
	cfg := settings(t)
	cfg.RuntimeMemoryBudgetBytes = 805306368
	p := pool(t, cfg)
	if _, _, err := p.Reserve(a); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Reserve(b); !errors.Is(err, ErrCapacity) {
		t.Fatal("memory budget bypassed", err)
	}
	if p.Snapshot().RunningUsers != 1 {
		t.Fatal("failed reservation consumed capacity")
	}
}

func TestStopAndUncertainOutcomeRetainSlotAndRejectStaleRelease(t *testing.T) {
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	p := pool(t, cfg)
	first, _, _ := p.Reserve(a)
	if err := p.ConfirmStopped(first); !errors.Is(err, ErrTransition) {
		t.Fatal("running/starting slot released without stop")
	}
	if err := p.MarkRunning(first); err != nil {
		t.Fatal(err)
	}
	if err := p.BeginStop(first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Reserve(a); !errors.Is(err, ErrTransition) {
		t.Fatal("wake during stop")
	}
	if _, _, err := p.Reserve(b); !errors.Is(err, ErrCapacity) {
		t.Fatal("stopping freed slot")
	}
	if err := p.MarkUnknown(first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Reserve(b); !errors.Is(err, ErrCapacity) {
		t.Fatal("unknown stop freed slot")
	}
	if err := p.ConfirmStopped(first); err != nil {
		t.Fatal(err)
	}
	next, fresh, err := p.Reserve(a)
	if err != nil || !fresh {
		t.Fatal("confirmed stop did not release", err)
	}
	if err := p.ConfirmStopped(first); !errors.Is(err, ErrTransition) {
		t.Fatal("old stop released new start")
	}
	if err := p.MarkRunning(next); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().RunningUsers != 1 {
		t.Fatal("new slot lost")
	}
}

func TestDisabledAndUnknownUsersCannotWake(t *testing.T) {
	cfg := settings(t)
	p := pool(t, cfg)
	ticket, _, _ := p.Reserve(a)
	u := cfg.Users["record_a"]
	u.Enabled = false
	cfg.Users["record_a"] = u
	if err := p.Reconfigure(cfg); err != nil {
		t.Fatal(err)
	}
	for _, anchor := range []string{a, "not-provisioned"} {
		if _, _, err := p.Reserve(anchor); !errors.Is(err, ErrDenied) {
			t.Fatal("denied wake admitted", err)
		}
	}
	stop, exists := p.ReservationForStop(a)
	if !exists || stop != ticket || p.Snapshot().RunningUsers != 1 {
		t.Fatal("disabled running instance lost")
	}
	if err := p.BeginStop(stop); err != nil {
		t.Fatal(err)
	}
	if err := p.ConfirmStopped(stop); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().ReservedMemoryBytes != cfg.ControllerMemoryLimitBytes {
		t.Fatal("controller budget not preserved")
	}
}

func TestRecoveredInstancesCountEvenWhenDisabledOrOverBudget(t *testing.T) {
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	cfg.RuntimeMemoryBudgetBytes = 805306368
	u := cfg.Users["record_a"]
	u.Enabled = false
	cfg.Users["record_a"] = u
	observed := []Allocation{{a, Running, 536870912}, {b, Unknown, 536870912}}
	p, err := NewCapacity(cfg, observed)
	if err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().RunningUsers != 2 || p.Snapshot().ReservedMemoryBytes != 1342177280 {
		t.Fatal("recovery hid existing allocation")
	}
	if _, _, err := p.Reserve(b); !errors.Is(err, ErrTransition) {
		t.Fatal("unknown state admitted", err)
	}
	for _, broken := range [][]Allocation{{{c, Running, 536870912}}, {{a, Running, 1}}, {{a, Running, 536870912}, {a, Running, 536870912}}, {{a, "stopped", 536870912}}} {
		if _, err := NewCapacity(cfg, broken); !errors.Is(err, ErrTransition) {
			t.Fatal("unverified recovery accepted", err)
		}
	}
}

func TestReconfigureAndCallerMutationCannotBypassAllocation(t *testing.T) {
	cfg := settings(t)
	p := pool(t, cfg)
	ticket, _, _ := p.Reserve(a)
	cfg.Users["renamed"] = cfg.Users["record_a"]
	delete(cfg.Users, "record_a")
	if err := p.Reconfigure(cfg); err != nil {
		t.Fatal("record rename changed ownership", err)
	}
	u := cfg.Users["renamed"]
	u.Restart = "changed policy"
	cfg.Users["renamed"] = u
	if err := p.Reconfigure(cfg); !errors.Is(err, ErrRestartRequired) {
		t.Fatal("unapplied policy claimed effective", err)
	}
	delete(cfg.Users, "renamed")
	if _, fresh, err := p.Reserve(a); err != nil || fresh {
		t.Fatal("caller map mutation changed current policy", err)
	}
	other := pool(t, settings(t))
	if err := other.BeginStop(ticket); !errors.Is(err, ErrTransition) {
		t.Fatal("foreign ticket accepted")
	}
	if err := p.BeginStop(Reservation{}); !errors.Is(err, ErrTransition) {
		t.Fatal("zero ticket accepted")
	}
}
