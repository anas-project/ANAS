package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// These are revocation references, never a directory or authorization source.
// The upstream cookie has an explicit seven-day lifetime in Compose.
const gatewayCookieLifetime = 7 * 24 * time.Hour
const maxRevocationReferences = 100000

type cookieReference struct {
	SID     string `json:"sid"`
	Subject string `json:"subject"`
	Expires int64  `json:"expires"`
}
type flowReference struct {
	State   string `json:"state"`
	Expires int64  `json:"expires"`
}
type revocationDocument struct {
	Version  int                        `json:"version"`
	SIDs     map[string]int64           `json:"sids"`
	Subjects map[string]float64         `json:"subjects"`
	Cookies  map[string]int64           `json:"cookies"`
	Seen     map[string]int64           `json:"seen"`
	Sessions map[string]cookieReference `json:"sessions"`
	Flows    map[string]flowReference   `json:"flows"`
}
type revocationStore struct {
	mu   sync.Mutex
	path string
	doc  revocationDocument
}

func reference(kind, value string) string {
	digest := sha256.Sum256([]byte(kind + "\x00" + value))
	return hex.EncodeToString(digest[:])
}
func newRevocationStore(path string) (*revocationStore, error) {
	s := &revocationStore{path: path, doc: revocationDocument{Version: 1, SIDs: map[string]int64{}, Subjects: map[string]float64{}, Cookies: map[string]int64{}, Seen: map[string]int64{}, Sessions: map[string]cookieReference{}, Flows: map[string]flowReference{}}}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, errors.New("gateway revocation directory unavailable")
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, errors.New("gateway revocation state unavailable")
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 64<<20 {
		return nil, errors.New("gateway revocation state invalid")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("gateway revocation state unavailable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("gateway revocation state changed")
	}
	decoder := json.NewDecoder(io.LimitReader(f, (64<<20)+1))
	decoder.DisallowUnknownFields()
	var doc revocationDocument
	if decoder.Decode(&doc) != nil || decoder.Decode(new(any)) != io.EOF || doc.Version != 1 || doc.SIDs == nil || doc.Subjects == nil || doc.Cookies == nil || doc.Seen == nil || doc.Sessions == nil || doc.Flows == nil {
		return nil, errors.New("gateway revocation state invalid")
	}
	validKey := func(k string) bool {
		b, e := hex.DecodeString(k)
		return e == nil && len(b) == sha256.Size && k == hex.EncodeToString(b)
	}
	for _, entries := range []map[string]int64{doc.SIDs, doc.Cookies, doc.Seen} {
		for k, value := range entries {
			if !validKey(k) || value <= 0 {
				return nil, errors.New("gateway revocation state invalid")
			}
		}
	}
	for k, value := range doc.Subjects {
		if !validKey(k) || value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, errors.New("gateway revocation state invalid")
		}
	}
	for k, value := range doc.Sessions {
		if !validKey(k) || !validKey(value.SID) || !validKey(value.Subject) || value.Expires <= 0 {
			return nil, errors.New("gateway revocation state invalid")
		}
	}
	for k, value := range doc.Flows {
		if !validKey(k) || !validKey(value.State) || value.Expires <= 0 {
			return nil, errors.New("gateway revocation state invalid")
		}
	}
	if doc.count() > maxRevocationReferences {
		return nil, errors.New("gateway revocation state capacity exceeded")
	}
	s.doc = doc
	return s, nil
}
func (d revocationDocument) count() int {
	return len(d.SIDs) + len(d.Subjects) + len(d.Cookies) + len(d.Seen) + len(d.Sessions) + len(d.Flows)
}
func (s *revocationStore) update(change func(*revocationDocument) bool) error {
	// Publish memory only after the same document is durable. A failed write
	// must never acknowledge logout or partially accept a browser flow.
	encoded, err := json.Marshal(s.doc)
	if err != nil {
		return err
	}
	var next revocationDocument
	if err := json.Unmarshal(encoded, &next); err != nil {
		return err
	}
	if !change(&next) {
		return nil
	}
	now := time.Now().Unix()
	for _, entries := range []map[string]int64{next.SIDs, next.Cookies, next.Seen} {
		for k, expiry := range entries {
			if expiry <= now {
				delete(entries, k)
			}
		}
	}
	for k, session := range next.Sessions {
		if session.Expires <= now {
			delete(next.Sessions, k)
		}
	}
	for k, flow := range next.Flows {
		if flow.Expires <= now {
			delete(next.Flows, k)
		}
	}
	if next.count() > maxRevocationReferences {
		return errors.New("gateway revocation state capacity exceeded")
	}
	encoded, err = json.Marshal(next)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".revocations-*")
	if err != nil {
		return errors.New("gateway revocation state write failed")
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(encoded)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, s.path)
	}
	if err == nil {
		var dir *os.File
		dir, err = os.Open(filepath.Dir(s.path))
		if err == nil {
			err = dir.Sync()
			_ = dir.Close()
		}
	}
	if err != nil {
		return errors.New("gateway revocation state write failed")
	}
	s.doc = next
	return nil
}
func (s *revocationStore) denied(cookie, sid, subject string, issued float64) bool {
	now := time.Now().Unix()
	return (cookie != "" && s.doc.Cookies[cookie] > now) || s.doc.SIDs[reference("sid", sid)] > now || s.doc.SIDs[reference("sid-sub", sid+"\x00"+subject)] > now || (s.doc.Subjects[reference("sub", subject)] > 0 && issued <= s.doc.Subjects[reference("sub", subject)])
}
func (s *revocationStore) observe(cookie, sid, subject string, issued float64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cookie != "" && s.doc.Cookies[cookie] > time.Now().Unix() {
		// A cookie may be signed out before its first protected request. The
		// native upstream can reveal its sid only when that old cookie is later
		// replayed, possibly while refreshing it. Persist the sid before denial
		// so a refreshed representation cannot revive the same session.
		key := reference("sid", sid)
		if s.doc.SIDs[key] < s.doc.Cookies[cookie] {
			err := s.update(func(d *revocationDocument) bool { d.SIDs[key] = d.Cookies[cookie]; return true })
			return false, err
		}
		return false, nil
	}
	if s.denied(cookie, sid, subject, issued) {
		return false, nil
	}
	if cookie == "" {
		return true, nil
	}
	if _, ok := s.doc.Sessions[cookie]; ok {
		return true, nil
	}
	err := s.update(func(d *revocationDocument) bool {
		d.Sessions[cookie] = cookieReference{SID: reference("sid", sid), Subject: reference("sub", subject), Expires: time.Now().Add(gatewayCookieLifetime).Unix()}
		return true
	})
	return err == nil, err
}
func (s *revocationStore) localLogout(cookie string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cookie == "" {
		return nil
	}
	return s.update(func(d *revocationDocument) bool {
		expires := time.Now().Add(gatewayCookieLifetime).Unix()
		d.Cookies[cookie] = expires
		if session, ok := d.Sessions[cookie]; ok {
			d.SIDs[session.SID] = expires
		}
		return true
	})
}
func (s *revocationStore) revoke(jti, sid, subject string, cutoff float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.update(func(d *revocationDocument) bool {
		key := reference("jti", jti)
		if d.Seen[key] > time.Now().Unix() {
			return false
		}
		d.Seen[key] = time.Now().Add(3 * time.Minute).Unix()
		if sid != "" {
			key := reference("sid", sid)
			if subject != "" {
				key = reference("sid-sub", sid+"\x00"+subject)
			}
			d.SIDs[key] = time.Now().Add(gatewayCookieLifetime).Unix()
		}
		if subject != "" && cutoff > d.Subjects[reference("sub", subject)] {
			d.Subjects[reference("sub", subject)] = cutoff
		}
		return true
	})
}
func (s *revocationStore) flow(cookie, state string, consume bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := reference("flow", state)
	if consume {
		cookie = ""
		for candidate, flow := range s.doc.Flows {
			if flow.State == key && flow.Expires > time.Now().Unix() {
				cookie = candidate
				break
			}
		}
		if cookie == "" {
			return fmt.Errorf("gateway logout flow expired")
		}
	}
	return s.update(func(d *revocationDocument) bool {
		if consume {
			delete(d.Flows, cookie)
		} else {
			// Repeated requests for one signed cookie replace one slot.
			d.Flows[cookie] = flowReference{State: key, Expires: time.Now().Add(5 * time.Minute).Unix()}
		}
		return true
	})
}
