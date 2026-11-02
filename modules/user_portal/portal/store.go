package main

import (
	"sync"
	"time"
)

type Session struct {
	ID, CSRF, DirectoryGUID string
	Authentication
	// Replaced sessions authorize only an in-flight logout, never API access.
	Family          string
	LoginGeneration string
	Replaced        bool
	Anonymous       bool
	Expires         time.Time
	// VerifiedAt is the last portal-side directory password check.
	VerifiedAt time.Time
}

type Store struct {
	mu            sync.Mutex
	logoutKey     string
	sessions      map[string]Session
	flows         map[string]Flow
	logoutIDs     map[string]time.Time
	confirmations map[string]Confirmation
}

func newStore() *Store {
	return &Store{logoutKey: randomID(), sessions: map[string]Session{}, flows: map[string]Flow{}, logoutIDs: map[string]time.Time{}, confirmations: map[string]Confirmation{}}
}

func (s *Store) prune() {
	now := time.Now()
	for k, v := range s.sessions {
		if !v.Expires.After(now) {
			delete(s.sessions, k)
		}
	}
	for k, v := range s.flows {
		if !v.Expires.After(now) {
			delete(s.flows, k)
		}
	}
	for k, v := range s.logoutIDs {
		if !v.After(now) {
			delete(s.logoutIDs, k)
		}
	}
	for k, v := range s.confirmations {
		if !v.Expires.After(now) {
			delete(s.confirmations, k)
		}
	}
}

func (s *Store) add(v Session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if len(s.sessions) >= 4096 {
		return false
	}
	s.sessions[v.ID] = v
	return true
}
func (s *Store) get(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[id]
	if ok && !v.Expires.After(time.Now()) {
		delete(s.sessions, id)
		ok = false
	}
	return v, ok && !v.Replaced
}
func (s *Store) delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	family := id
	if v, ok := s.sessions[id]; ok && v.Family != "" {
		family = v.Family
	}
	removed := map[string]bool{id: true}
	for key, v := range s.sessions {
		if key == id || v.Family == family {
			removed[key] = true
			delete(s.sessions, key)
		}
	}
	for k, v := range s.confirmations {
		if removed[v.Session] {
			delete(s.confirmations, k)
		}
	}
	for k, v := range s.flows {
		if removed[v.Session] {
			delete(s.flows, k)
		}
	}
}

func (s *Store) logoutSession(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	v, ok := s.sessions[id]
	return v, ok
}

func (s *Store) completeLoginLocked(id string, next Session) bool {
	old, ok := s.sessions[id]
	if !ok || old.Replaced || !old.Expires.After(time.Now()) || len(s.sessions) >= 4096 {
		return false
	}
	if old.Family == "" {
		old.Family = old.ID
	}
	next.Family = old.Family
	if next.LoginGeneration == "" {
		next.LoginGeneration = old.LoginGeneration
	}
	old.Replaced = true
	s.sessions[id] = old
	s.sessions[next.ID] = next
	for key, flow := range s.flows {
		if flow.Session == id {
			delete(s.flows, key)
		}
	}
	return true
}

func (s *Store) completeLogin(id string, next Session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	return s.completeLoginLocked(id, next)
}

func (s *Store) addConfirmation(key string, v Confirmation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if len(s.confirmations) >= 4096 {
		return false
	}
	s.confirmations[key] = v
	return true
}
func (s *Store) consumeConfirmation(key string) (Confirmation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.confirmations[key]
	delete(s.confirmations, key)
	return v, ok && v.Expires.After(time.Now())
}
func (s *Store) addFlow(f Flow) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if len(s.flows) >= 4096 {
		return false
	}
	s.flows[f.State] = f
	return true
}
func (s *Store) consumeFlow(state string) (Flow, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.flows[state]
	delete(s.flows, state)
	return f, ok && f.Expires.After(time.Now())
}
func (s *Store) verified(id, subject string, at time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[id]
	if !ok || v.Replaced || v.Anonymous || !v.Expires.After(time.Now()) || v.Subject != subject {
		return false
	}
	v.VerifiedAt = at
	s.sessions[id] = v
	return true
}
func (s *Store) reauthenticate(id string, a Authentication) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[id]
	if !ok || v.Replaced || !v.Expires.After(time.Now()) || v.Subject != a.Subject {
		return false
	}
	v.AuthTime = a.AuthTime
	s.sessions[id] = v
	return true
}
func (s *Store) revoke(subject, sid, jti string, expiry time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if _, ok := s.logoutIDs[jti]; ok {
		return false
	}
	if len(s.logoutIDs) >= 8192 {
		return false
	}
	s.logoutIDs[jti] = expiry
	for k, v := range s.sessions {
		if v.Anonymous {
			continue
		}
		if subject != "" && v.Subject != subject {
			continue
		}
		if sid != "" && v.SID != sid {
			continue
		}
		delete(s.sessions, k)
	}
	for key, flow := range s.flows {
		if flow.Pending != nil && (subject == "" || flow.Pending.Subject == subject) && (sid == "" || flow.Pending.SID == sid) {
			delete(s.flows, key)
		}
	}
	return true
}

type LimitBucket struct {
	count   int
	expires time.Time
}
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]LimitBucket
}

func newLimiter() *Limiter { return &Limiter{buckets: map[string]LimitBucket{}} }
func (l *Limiter) allow(account, ip string) bool {
	return l.take([]struct {
		key   string
		limit int
	}{{"global", 200}, {"ip:" + ip, 20}, {"account:" + account, 5}})
}

// A stable identity bucket joins username and UPN aliases after directory lookup.
// The network and submitted-label limits still run before that lookup.
func (l *Limiter) allowIdentity(anchor string) bool {
	return l.take([]struct {
		key   string
		limit int
	}{{"identity:" + anchor, 5}})
}

func (l *Limiter) take(limits []struct {
	key   string
	limit int
}) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, v := range l.buckets {
		if !v.expires.After(now) {
			delete(l.buckets, k)
		}
	}
	if len(l.buckets) > 20000 {
		return false
	}
	for _, v := range limits {
		if l.buckets[v.key].count >= v.limit {
			return false
		}
	}
	for _, v := range limits {
		b := l.buckets[v.key]
		if b.expires.IsZero() {
			b.expires = now.Add(5 * time.Minute)
		}
		b.count++
		l.buckets[v.key] = b
	}
	return true
}

// Explicit navigation may clear a pending browser intent after an interrupted
// logout. Silent checks never advance this non-authenticating generation.
func (s *Store) markExplicitLogin(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[id]
	if !ok || v.Replaced || !v.Expires.After(time.Now()) {
		return false
	}
	v.LoginGeneration = randomID()
	s.sessions[id] = v
	return true
}
