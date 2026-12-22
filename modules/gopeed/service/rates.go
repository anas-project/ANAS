package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

const ratePath = "/state/engine-rates.json"

// Stored in the gateway's private data directory. The engine's persisted
// config may contain a temporary cap, so never use it as policy input.
type ownerLimit struct {
	Rate  native.Rates `json:"rate"`
	Tasks int64        `json:"tasks"`
}

type ratePolicy struct {
	Preferences map[string]ownerLimit   `json:"preferences,omitempty"`
	Global      native.Rates            `json:"global"`
	Default     native.Rates            `json:"default"`
	Users       map[string]native.Rates `json:"users"`
}

func loadRates(path string) (ratePolicy, error) {
	var p ratePolicy
	f, err := securefs.OpenExistingNamedFileReadOnly(path, "Gopeed rate policy")
	if err != nil {
		return p, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 65537))
	var disk struct {
		Preferences map[string]json.RawMessage `json:"preferences,omitempty"`
		Global      native.Rates               `json:"global"`
		Default     native.Rates               `json:"default"`
		Users       map[string]json.RawMessage `json:"users"`
	}
	if err != nil || len(raw) > 65536 || actionabi.DecodeTypedObject(raw, &disk) != nil || !disk.Global.Valid() || !disk.Default.Valid() || disk.Users == nil {
		return p, native.ErrObservation
	}
	p = ratePolicy{Global: disk.Global, Default: disk.Default, Users: make(map[string]native.Rates)}
	for anchor, body := range disk.Users {
		var r native.Rates
		if !userinstance.ValidAnchor(anchor) || actionabi.DecodeTypedObject(body, &r) != nil || !r.Valid() {
			return ratePolicy{}, native.ErrObservation
		}
		p.Users[anchor] = r
	}
	for a, b := range disk.Preferences {
		var v ownerLimit
		if !userinstance.ValidAnchor(a) || actionabi.DecodeTypedObject(b, &v) != nil || !v.Rate.Valid() || v.Tasks < 1 {
			return ratePolicy{}, native.ErrObservation
		}
		if p.Preferences == nil {
			p.Preferences = make(map[string]ownerLimit)
		}
		p.Preferences[a] = v
	}
	return p, nil
}
func (p ratePolicy) personal(anchor string) native.Rates {
	if r, ok := p.Users[anchor]; ok {
		return r
	}
	return p.Default
}

// Zero in the owner preference follows the administrator ceiling.
func (p ratePolicy) effective(a string, maxTasks int64) ownerLimit {
	cap := p.personal(a)
	v, ok := p.Preferences[a]
	if !ok {
		return ownerLimit{Rate: cap, Tasks: maxTasks}
	}
	clamp := func(n, limit int64) int64 {
		if n == 0 || limit > 0 && n > limit {
			return limit
		}
		return n
	}
	return ownerLimit{Rate: native.Rates{Download: clamp(v.Rate.Download, cap.Download), Upload: clamp(v.Rate.Upload, cap.Upload)}, Tasks: min(v.Tasks, maxTasks)}
}

func (s *instances) policy() (ratePolicy, error) {
	return s.policyAt(ratePath)
}
func (s *instances) policyAt(path string) (ratePolicy, error) {
	p, err := loadRates(path)
	if errors.Is(err, os.ErrNotExist) && !s.havePolicy {
		return ratePolicy{}, nil
	}
	if err == nil {
		s.havePolicy = true
	}
	return p, err
}
func (s *instances) prepareRates(ctx context.Context, anchor string, r *route) error {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	p, err := s.policy()
	if err != nil {
		return err
	}
	limit := p.effective(anchor, r.maxTasks)
	if err = r.observer.PrepareLimited(ctx, limit.Tasks, limit.Rate); err != nil {
		return err
	}
	r.applied, r.appliedTasks = limit.Rate, limit.Tasks
	r.temporary = native.Rates{}
	return nil
}

// Divide only the excess. Low-volume transfers keep their current allowance.
// Retain a temporary ceiling while demand is close to it, avoiding oscillation.
func capRates(global int64, speeds, personal, previous []int64) []int64 {
	out := append([]int64(nil), personal...)
	if global == 0 {
		return out
	}
	var total int64
	for _, speed := range speeds {
		total += speed
		if total > global {
			break
		}
	}
	// An already capped engine can sample just below its share while
	// another samples above it. Keep the first ceiling through that excess
	// instead of restoring the personal limit on every other tick.
	if total >= global*8/10 {
		for i, speed := range speeds {
			if previous[i] > 0 && speed > 0 && speed >= previous[i]*8/10 && (out[i] == 0 || previous[i] < out[i]) {
				out[i] = previous[i]
			}
		}
	}
	if total <= global {
		return out
	}
	low, high := int64(0), global
	for low < high {
		mid := (low + high + 1) / 2
		var sum int64
		for _, speed := range speeds {
			sum += min(speed, mid)
			if sum > global {
				break
			}
		}
		if sum > global {
			high = mid - 1
		} else {
			low = mid
		}
	}
	for i, speed := range speeds {
		if speed > low && (out[i] == 0 || out[i] > low) {
			out[i] = max(1, low)
		}
	}
	return out
}

func (s *instances) adjustRates(ctx context.Context) {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	p, err := s.policy()
	var anchors []string
	var down, up, ownDown, ownUp, lastDown, lastUp []int64
	for _, anchor := range s.lifecycle.ActiveAnchors() {
		r := s.get(anchor)
		if r == nil || !s.lifecycle.Ready(anchor) {
			continue
		}
		if err != nil {
			s.lifecycle.Invalidate(anchor)
			continue
		}
		var speed native.Rates
		if p.Global != (native.Rates{}) {
			var e error
			speed, e = r.observer.Throughput(ctx)
			if e != nil {
				// Unknown demand must not increase the aggregate allowance.
				speed = p.Global
			}
		}
		own := p.effective(anchor, r.maxTasks).Rate
		anchors = append(anchors, anchor)
		down = append(down, speed.Download)
		up = append(up, speed.Upload)
		ownDown = append(ownDown, own.Download)
		ownUp = append(ownUp, own.Upload)
		lastDown = append(lastDown, r.temporary.Download)
		lastUp = append(lastUp, r.temporary.Upload)
	}
	downloads := capRates(p.Global.Download, down, ownDown, lastDown)
	uploads := capRates(p.Global.Upload, up, ownUp, lastUp)
	for i, anchor := range anchors {
		r := s.get(anchor)
		next := native.Rates{Download: downloads[i], Upload: uploads[i]}
		tasks := p.effective(anchor, r.maxTasks).Tasks
		// Only temporary caps carry over. A raised personal limit must not
		// stick at the old setting when total speed is near the global budget.
		r.temporary = native.Rates{}
		if next.Download != ownDown[i] {
			r.temporary.Download = next.Download
		}
		if next.Upload != ownUp[i] {
			r.temporary.Upload = next.Upload
		}
		if (r.applied == next && tasks == r.appliedTasks) || !s.lifecycle.Ready(anchor) {
			continue
		}
		if r.observer.PrepareLimited(ctx, tasks, next) != nil {
			s.lifecycle.Invalidate(anchor)
			continue
		}
		r.applied, r.appliedTasks = next, tasks
	}
}
func (s *instances) runRates(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			child, cancel := context.WithTimeout(ctx, 5*time.Second)
			s.adjustRates(child)
			cancel()
		}
	}
}
