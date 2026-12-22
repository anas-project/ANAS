package main

import (
	"context"
	"errors"
	"github.com/anas-project/ANAS/internal/userinstance"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdministratorRechecksEveryRequest(t *testing.T) {
	n := 0
	s := &instances{verifyAdmin: func(context.Context) error {
		n++
		if n > 1 {
			return errors.New("revoked")
		}
		return nil
	}}
	for i, path := range []string{adminPath, adminPath, adminPath + ".js", adminPath + "/state", adminPath + "/usage", adminPath + "/pause", adminPath + "/limit"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Admin", "true")
		s.administrator(w, req)
		if n != i+1 || i == 0 && w.Code != 200 || i > 0 && w.Code != 403 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.Code, n)
		}
	}
	s.verifyAdmin = func(context.Context) error { return nil }
	s.cfg.Origin = "https://test.example"
	req := httptest.NewRequest("POST", adminPath+"/pause", strings.NewReader("{}"))
	req.Header.Set("Origin", s.cfg.Origin)
	w := httptest.NewRecorder()
	s.administrator(w, req)
	if w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
}
func TestAdminPersonalLimits(t *testing.T) {
	s := new(instances)
	path := filepath.Join(t.TempDir(), "private", "rates.json")
	a := "11111111-1111-4111-8111-111111111111"
	b := "22222222-2222-4222-8222-222222222222"
	limit := native.Rates{Download: 1234, Upload: 5678}
	for owner, v := range map[string]native.Rates{a: limit, b: {}} {
		if e := s.setPersonalRate(owner, v, path); e != nil {
			t.Fatal(e)
		}
	}
	if s.setPersonalRate(a, native.Rates{Upload: -1}, path) == nil {
		t.Fatal("negative limit")
	}
	p, e := loadRates(path)
	if e != nil || p.personal(a) != limit || len(p.Users) != 2 {
		t.Fatal(p, e)
	}
}

func TestOwnerLimitCeilingsAndPersistence(t *testing.T) {
	a := "11111111-1111-4111-8111-111111111111"
	b := "22222222-2222-4222-8222-222222222222"
	path := filepath.Join(t.TempDir(), "state", "engine-rates.json")
	s := new(instances)
	if err := s.setPersonalRate(a, native.Rates{Download: 100, Upload: 20}, path); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []ownerLimit{{Tasks: 4}, {Tasks: 0}, {Tasks: 1, Rate: native.Rates{Download: 101}}, {Tasks: 1, Rate: native.Rates{Upload: 21}}, {Tasks: 1, Rate: native.Rates{Download: -1}}} {
		if s.setOwnerLimit(a, bad, 3, path) != 400 {
			t.Fatal(bad)
		}
	}
	if s.setOwnerLimit(a, ownerLimit{Tasks: 2, Rate: native.Rates{Download: 90}}, 3, path) != 204 {
		t.Fatal("save")
	}
	p, err := loadRates(path)
	if err != nil || p.effective(a, 3) != (ownerLimit{Rate: native.Rates{Download: 90, Upload: 20}, Tasks: 2}) || p.effective(b, 3) != (ownerLimit{Tasks: 3}) {
		t.Fatal(p, err)
	}
	if err := s.setPersonalRate(a, native.Rates{Download: 55, Upload: 12}, path); err != nil {
		t.Fatal(err)
	}
	p, err = loadRates(path)
	if err != nil || p.effective(a, 1) != (ownerLimit{Rate: native.Rates{Download: 55, Upload: 12}, Tasks: 1}) {
		t.Fatal(p, err)
	}
}

func TestAccountUsageNeverWakesOrGuesses(t *testing.T) {
	const a = "11111111-1111-4111-8111-111111111111"
	const id = "u-11111111111111111111111111111111"
	s := new(instances)
	calls := 0
	s.readHome = func(ctx context.Context, target string) (userinstance.HomeUsage, error) {
		calls++
		if target != id {
			t.Fatal(target)
		}
		if calls == 1 {
			return userinstance.HomeUsage{Known: true, UsedBytes: 3}, nil
		}
		return userinstance.HomeUsage{Known: true, UsedBytes: 3}, errors.New("denied")
	}
	if s.homeUsage(t.Context(), a).Known || calls != 0 {
		t.Fatal("missing instance")
	}
	s.routes.Store(a, &route{id: id})
	if !s.homeUsage(t.Context(), a).Known || s.homeUsage(t.Context(), a).Known || calls != 2 {
		t.Fatal("stale usage")
	}
}
