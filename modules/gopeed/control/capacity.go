// Package control implements Gopeed's local lifecycle decisions. It has no
// Docker client or privileged actions; the runtime must confirm its outcomes.
package control

import (
	"errors"
	"math"
	"sort"
	"sync"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

var (
	ErrDenied          = errors.New("Gopeed user is not enabled or provisioned")
	ErrCapacity        = errors.New("Gopeed running-user or memory capacity exhausted")
	ErrTransition      = errors.New("Gopeed instance transition is not confirmed")
	ErrRestartRequired = errors.New("stop the affected Gopeed instance before changing its policy")
)

type Phase string

const (
	Starting Phase = "starting"
	Running  Phase = "running"
	Stopping Phase = "stopping"
	Unknown  Phase = "unknown"
)

// Allocation is an internal observation, not browser input. Unknown outcomes
// retain capacity until a runtime check positively confirms process exit.
type Allocation struct {
	Anchor           string
	Phase            Phase
	MemoryLimitBytes int64
}

type Reservation struct {
	owner      *Capacity
	anchor     string
	generation uint64
}

type allocation struct {
	Allocation
	generation uint64
}

type userPolicy struct {
	enabled bool
	policy  config.Policy
}

type Capacity struct {
	mu                 sync.Mutex
	users              map[string]userPolicy
	active             map[string]allocation
	maxRunning         int64
	budget, controller int64
	generation         uint64
}

// NewCapacity takes a verified runtime inventory at controller startup. It
// never starts containers. Disabled but still running users consume capacity.
// Over-budget recovered state is retained, so it can be stopped safely.
func NewCapacity(c config.Config, observed []Allocation) (*Capacity, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	p := &Capacity{active: map[string]allocation{}}
	p.configure(c)
	for _, observation := range observed {
		u, exists := p.users[observation.Anchor]
		_, duplicate := p.active[observation.Anchor]
		if !exists || duplicate || !validPhase(observation.Phase) || observation.MemoryLimitBytes != u.policy.MemoryLimitBytes {
			return nil, ErrTransition
		}
		p.generation++
		p.active[observation.Anchor] = allocation{Allocation: observation, generation: p.generation}
	}
	if _, ok := p.memory(); !ok {
		return nil, ErrTransition
	}
	return p, nil
}

func validPhase(p Phase) bool { return p == Starting || p == Running || p == Stopping || p == Unknown }

func (p *Capacity) configure(c config.Config) {
	p.users = make(map[string]userPolicy, len(c.Users))
	for _, u := range c.Users {
		p.users[u.Anchor] = userPolicy{u.Enabled, u.Overrides.Apply(c.DefaultUserPolicy)}
	}
	p.maxRunning, p.budget, p.controller = c.MaxRunningUsers, c.RuntimeMemoryBudgetBytes, c.ControllerMemoryLimitBytes
}

// Reserve is atomic across users. Existing starting/running reservations are
// returned without adding another slot. Callers must still wait for health.
func (p *Capacity) Reserve(anchor string) (Reservation, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u, exists := p.users[anchor]
	if !exists || !u.enabled {
		return Reservation{}, false, ErrDenied
	}
	if a, exists := p.active[anchor]; exists {
		if a.Phase == Stopping || a.Phase == Unknown {
			return Reservation{}, false, ErrTransition
		}
		return p.ticket(a), false, nil
	}
	used, ok := p.memory()
	if !ok || int64(len(p.active)) >= p.maxRunning || used > p.budget || u.policy.MemoryLimitBytes > p.budget-used {
		return Reservation{}, false, ErrCapacity
	}
	if p.generation == math.MaxUint64 {
		return Reservation{}, false, ErrTransition
	}
	p.generation++
	a := allocation{Allocation: Allocation{anchor, Starting, u.policy.MemoryLimitBytes}, generation: p.generation}
	p.active[anchor] = a
	return p.ticket(a), true, nil
}

func (p *Capacity) ticket(a allocation) Reservation { return Reservation{p, a.Anchor, a.generation} }

func (p *Capacity) memory() (int64, bool) {
	total := p.controller
	for _, a := range p.active {
		if a.MemoryLimitBytes <= 0 || a.MemoryLimitBytes > math.MaxInt64-total {
			return 0, false
		}
		total += a.MemoryLimitBytes
	}
	return total, true
}

func (p *Capacity) current(t Reservation) (allocation, bool) {
	a, exists := p.active[t.anchor]
	return a, t.owner == p && exists && a.generation == t.generation
}

func (p *Capacity) MarkRunning(t Reservation) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.current(t)
	if !ok || a.Phase != Starting {
		return ErrTransition
	}
	a.Phase = Running
	p.active[t.anchor] = a
	return nil
}

// confirmRunning accepts an authoritative runtime re-observation after an
// uncertain reply. Callers serialize this with stop for the same user.
func (p *Capacity) confirmRunning(t Reservation) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.current(t)
	if !ok || a.Phase == Stopping {
		return ErrTransition
	}
	a.Phase = Running
	p.active[t.anchor] = a
	return nil
}

func (p *Capacity) BeginStop(t Reservation) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.current(t)
	if !ok {
		return ErrTransition
	}
	a.Phase = Stopping
	p.active[t.anchor] = a
	return nil
}

func (p *Capacity) MarkUnknown(t Reservation) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.current(t)
	if !ok {
		return ErrTransition
	}
	a.Phase = Unknown
	p.active[t.anchor] = a
	return nil
}

// ConfirmStopped is called only AFTER the trusted runtime observed process
// exit. A timeout or an HTTP error is not confirmation. The generation prevents
// a late response for an old stop from releasing a newer reservation.
func (p *Capacity) ConfirmStopped(t Reservation) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.current(t)
	if !ok || (a.Phase != Stopping && a.Phase != Unknown) {
		return ErrTransition
	}
	delete(p.active, t.anchor)
	return nil
}

// ReservationForStop permits revocation/maintenance of disabled or uncertain
// instances without granting permission to wake them.
func (p *Capacity) ReservationForStop(anchor string) (Reservation, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, exists := p.active[anchor]
	return p.ticket(a), exists
}

// trackObserved adopts an unexpectedly live registered instance, even when
// disabled or over budget. Recovery must count reality before admitting more.
func (p *Capacity) trackObserved(anchor string) (Reservation, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a, exists := p.active[anchor]; exists {
		return p.ticket(a), nil
	}
	u, exists := p.users[anchor]
	if !exists || p.generation == math.MaxUint64 {
		return Reservation{}, ErrTransition
	}
	p.generation++
	a := allocation{Allocation: Allocation{anchor, Unknown, u.policy.MemoryLimitBytes}, generation: p.generation}
	p.active[anchor] = a
	return p.ticket(a), nil
}

type CapacitySnapshot struct {
	RunningUsers        int64
	ReservedMemoryBytes int64
}

func (p *Capacity) Snapshot() CapacitySnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, ok := p.memory()
	if !ok {
		memory = math.MaxInt64
	}
	return CapacitySnapshot{int64(len(p.active)), memory}
}

// Reconfigure cannot pretend changed runtime limits are already applied. The
// lifecycle caller must stop/reconcile affected instances first. Disabling is
// accepted immediately but retains its slot until ConfirmStopped.
func (p *Capacity) Reconfigure(c config.Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	used, ok := p.memory()
	if !ok || int64(len(p.active)) > c.MaxRunningUsers {
		return ErrCapacity
	}
	// Use subtraction, so changing the controller's allowance cannot overflow.
	activeMemory := used - p.controller
	if activeMemory > c.RuntimeMemoryBudgetBytes-c.ControllerMemoryLimitBytes {
		return ErrCapacity
	}
	for anchor := range p.active {
		policy, _, exists := c.EffectivePolicy(anchor)
		if !exists || policy != p.users[anchor].policy {
			return ErrRestartRequired
		}
	}
	p.configure(c)
	return nil
}

// ActiveAnchors snapshots occupied slots for background probes; stopped users
// are excluded. It conveys no admission or public user inventory.
func (p *Capacity) ActiveAnchors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.active))
	for anchor := range p.active {
		out = append(out, anchor)
	}
	sort.Strings(out)
	return out
}
