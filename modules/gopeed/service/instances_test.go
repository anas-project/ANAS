package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

func TestFirstVisitRequiresSessionAndRechecksAccess(t *testing.T) {
	const anchor = "11111111-1111-4111-8111-111111111111"
	var provision, checks atomic.Int32
	s := &instances{cfg: gateway.Config{Automatic: true},
		check: func(context.Context, string) error {
			if checks.Add(1) > 1 {
				return control.ErrDenied
			}
			return nil
		},
		provision: func(context.Context) (string, error) {
			provision.Add(1)
			return "u-1234567890abcdef1234567890abcdef", nil
		}}
	req := httptest.NewRequest("GET", "https://example.test/", nil)
	req.Header.Set("X-Forwarded-User", anchor)
	req.Header.Set("Authorization", "Bearer fake")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 401 || provision.Load() != 0 || checks.Load() != 0 {
		t.Fatal("untrusted identity")
	}
	if !errors.Is(s.enroll(t.Context(), anchor), control.ErrDenied) || s.get(anchor) != nil || provision.Load() != 1 || checks.Load() != 2 {
		t.Fatal("access changed during provisioning")
	}
	s.check = func(context.Context, string) error { return nil }
	s.provision = func(context.Context) (string, error) { return "", userinstance.ErrEnrollmentLimit }
	if !errors.Is(s.enroll(t.Context(), anchor), userinstance.ErrEnrollmentLimit) || s.get(anchor) != nil {
		t.Fatal("capacity rejection")
	}
}

func TestDefaultMemberAndExplicitPolicy(t *testing.T) {
	const anchor = "11111111-1111-4111-8111-111111111111"
	c := gateway.Config{Automatic: true}
	if u := policyUser(c, anchor); !u.Enabled || u.Anchor != anchor || len(u.DownloadTargets()) != 1 {
		t.Fatal("missing default policy")
	}
	c.Policy.Users = map[string]config.User{"override": {Anchor: anchor, Enabled: false}}
	if policyUser(c, anchor).Enabled || policyUser(c, "invalid").Enabled {
		t.Fatal("disabled identity admitted")
	}
	c.Automatic = false
	if policyUser(c, "22222222-2222-4222-8222-222222222222").Enabled {
		t.Fatal("legacy access widened")
	}
}
