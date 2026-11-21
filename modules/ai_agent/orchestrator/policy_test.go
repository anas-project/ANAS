package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

type fakePermissions struct {
	principal  Principal
	permission RepoPermission
	err        error
}

func (f *fakePermissions) Access(context.Context, Repo, int64, string) (Principal, RepoPermission, error) {
	return f.principal, f.permission, f.err
}

type fakeMembership struct {
	value Membership
	err   error
	reads int
}

func (f *fakeMembership) Membership(context.Context, string) (Membership, error) {
	f.reads++
	return f.value, f.err
}
func policyFixture(t *testing.T) (*PolicyEngine, *fakePermissions, *fakeMembership, Request) {
	t.Helper()
	p := &fakePermissions{principal: Principal{42, 7, "anchor-1"}, permission: PermissionRead}
	d := &fakeMembership{value: Membership{"anchor-1", true, true}}
	engine := &PolicyEngine{Store: NewMemoryStore(), Permissions: p, Directory: d, Registry: testRegistry(t), Settings: func(Repo) RepoSettings { return RepoSettings{Enabled: true} }}
	request := Request{User: "alice", UserID: 42, Repo: testRepo(t), Issue: 1, Agent: "codex", Action: ActionExecute, Source: "webhook", EventID: "delivery-1"}
	return engine, p, d, request
}

// AGENT-R-032/R-098: repository roles establish visibility, not action ranks.
func TestSingleGroupAllowsReadMembersAllOperationsAndAgents(t *testing.T) {
	for _, level := range []RepoPermission{PermissionRead, PermissionWrite, PermissionAdmin, PermissionOwner} {
		for _, action := range []Action{ActionReply, ActionPlan, ActionExecute, ActionTerminal} {
			for _, agent := range []string{"codex", "claude_code", "pi"} {
				e, p, _, r := policyFixture(t)
				p.permission = level
				r.Action = action
				r.Agent = agent
				got, err := e.Decide(context.Background(), r)
				if err != nil || !got.Allowed {
					t.Fatalf("%s %s %s: %+v %v", level, action, agent, got, err)
				}
			}
		}
	}
}
func TestPolicyRefusesMissingOrUntrustedInputs(t *testing.T) {
	cases := map[string]func(*PolicyEngine, *fakePermissions, *fakeMembership, *Request){
		"administrator outside group": func(_ *PolicyEngine, p *fakePermissions, d *fakeMembership, _ *Request) {
			p.permission = PermissionAdmin
			d.value.Member = false
		},
		"disabled account": func(_ *PolicyEngine, _ *fakePermissions, d *fakeMembership, _ *Request) { d.value.Active = false },
		"private repository": func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) {
			p.permission = PermissionNone
		},
		"unknown repository role": func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) { p.permission = "future-role" },
		"directory failure": func(_ *PolicyEngine, _ *fakePermissions, d *fakeMembership, _ *Request) {
			d.err = errors.New("offline")
		},
		"forgejo failure": func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) {
			p.err = errors.New("offline")
		},
		"reused login":   func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) { p.principal.ForgejoUserID++ },
		"missing source": func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) { p.principal.AuthSourceID = 0 },
		"missing anchor": func(_ *PolicyEngine, p *fakePermissions, _ *fakeMembership, _ *Request) {
			p.principal.DirectoryAnchor = ""
		},
		"wrong directory identity": func(_ *PolicyEngine, _ *fakePermissions, d *fakeMembership, _ *Request) {
			d.value.Anchor = "anchor-other"
		},
		"no sender ID":      func(_ *PolicyEngine, _ *fakePermissions, _ *fakeMembership, r *Request) { r.UserID = 0 },
		"no source event":   func(_ *PolicyEngine, _ *fakePermissions, _ *fakeMembership, r *Request) { r.EventID = "" },
		"synthetic author":  func(_ *PolicyEngine, _ *fakePermissions, _ *fakeMembership, r *Request) { r.Source = "reconcile" },
		"unknown operation": func(_ *PolicyEngine, _ *fakePermissions, _ *fakeMembership, r *Request) { r.Action = "superuser" },
		"disabled agent":    func(_ *PolicyEngine, _ *fakePermissions, _ *fakeMembership, r *Request) { r.Agent = "absent" },
		"disabled repo": func(e *PolicyEngine, _ *fakePermissions, _ *fakeMembership, _ *Request) {
			e.Settings = func(Repo) RepoSettings { return RepoSettings{} }
		},
		"missing directory": func(e *PolicyEngine, _ *fakePermissions, _ *fakeMembership, _ *Request) { e.Directory = nil },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e, p, d, r := policyFixture(t)
			change(e, p, d, &r)
			got, err := e.Decide(context.Background(), r)
			if err != nil || got.Allowed || got.Reason == "" {
				t.Fatalf("decision=%+v err=%v", got, err)
			}
			audit, _ := e.Store.(*MemoryStore).Audit(context.Background(), 10)
			if len(audit) != 1 || audit[0].Decision != "denied" || audit[0].ForgejoUserID != r.UserID || audit[0].EventID != r.EventID {
				t.Fatalf("audit=%+v", audit)
			}
		})
	}
}
func TestPolicyRechecksEveryTimeAndBindsApprovalIdentity(t *testing.T) {
	e, p, d, r := policyFixture(t)
	ctx := context.Background()
	first, err := e.Decide(ctx, r)
	if err != nil || !first.Allowed {
		t.Fatal(first, err)
	}
	r.ExpectedPrincipal = first.Principal
	if got, err := e.Recheck(ctx, r); err != nil || !got.Allowed {
		t.Fatal(got, err)
	}
	d.value.Member = false
	if got, err := e.Recheck(ctx, r); err != nil || got.Allowed {
		t.Fatal("stale membership", got, err)
	}
	d.value.Member = true
	p.permission = PermissionNone
	if got, err := e.Recheck(ctx, r); err != nil || got.Allowed {
		t.Fatal("stale repo access", got, err)
	}
	p.permission = PermissionRead
	p.principal.DirectoryAnchor = "anchor-new"
	d.value.Anchor = "anchor-new"
	if got, err := e.Recheck(ctx, r); err != nil || got.Allowed {
		t.Fatal("approval changed identity", got, err)
	}
	r.ExpectedPrincipal = Principal{}
	if got, err := e.Recheck(ctx, r); err != nil || got.Allowed {
		t.Fatal("missing frozen identity", got, err)
	}
	if d.reads != 3 {
		t.Fatalf("fresh membership reads=%d", d.reads)
	}
}

type failingAudit struct{}

func (failingAudit) AppendAudit(context.Context, AuditRecord) error { return errors.New("unavailable") }
func TestPolicyAuditFailureCannotReturnPermission(t *testing.T) {
	e, _, _, r := policyFixture(t)
	e.Store = failingAudit{}
	got, err := e.Decide(context.Background(), r)
	if err == nil || got.Allowed {
		t.Fatalf("audit failure authorized %+v %v", got, err)
	}
}
func TestPolicyAuditPreservesStableIdentity(t *testing.T) {
	e, _, _, r := policyFixture(t)
	_, err := e.Decide(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := e.Store.(*MemoryStore).Audit(context.Background(), 10)
	if len(entries) != 1 || entries[0].ForgejoUserID != 42 || entries[0].AuthSourceID != 7 || entries[0].DirectoryAnchor != "anchor-1" || entries[0].Agent != "codex" || entries[0].EventID != "delivery-1" {
		t.Fatalf("audit=%+v", entries)
	}
}
func TestRequestForEventRejectsSyntheticApprovers(t *testing.T) {
	event := InboxEvent{Source: "webhook", DeliveryID: "delivery-1", Repo: testRepo(t), Sender: "alice", Payload: []byte(`{"repository":{"full_name":"anas-project/ANAS"},"sender":{"id":42,"login":"alice"},"issue":{"user":{"id":99,"login":"author"}}}`)}
	got, err := RequestForEvent(event, 1, "codex", ActionExecute)
	if err != nil || got.UserID != 42 || got.User != "alice" {
		t.Fatal(got, err)
	}
	event.Source = "reconcile"
	if _, err := RequestForEvent(event, 1, "codex", ActionExecute); err == nil {
		t.Fatal("synthetic author authorized")
	}
	event.Source = "webhook"
	event.Payload = []byte(`{"repository":{"full_name":"anas-project/ANAS"},"sender":{"login":"alice"}}`)
	if _, err := RequestForEvent(event, 1, "codex", ActionExecute); err == nil {
		t.Fatal("missing fixed ID authorized")
	}
}

func TestForgejoPermissionReaderChecksIdentityAndAccess(t *testing.T) {
	// The permission response embeds a user without source_id, login_name or
	// active, exactly as Forgejo 17.0.1 returns it; the binding comes from
	// /users/{login}.
	permission := func(id int, level string) string {
		return fmt.Sprintf(`{"permission":%q,"user":{"id":%d,"source_id":0,"login_name":"","active":false}}`, level, id)
	}
	for name, c := range map[string]struct{ user, access string }{
		"member":              {`{"id":42,"source_id":7,"login_name":"anchor-1","active":true}`, permission(42, "read")},
		"reused name":         {`{"id":43,"source_id":7,"login_name":"anchor-1","active":true}`, permission(43, "admin")},
		"renamed between":     {`{"id":42,"source_id":7,"login_name":"anchor-1","active":true}`, permission(43, "admin")},
		"local administrator": {`{"id":42,"source_id":0,"login_name":"anchor-1","active":true,"is_admin":true}`, permission(42, "owner")},
		"other external":      {`{"id":42,"source_id":8,"login_name":"anchor-1","active":true}`, permission(42, "write")},
		"agent account":       {`{"id":42,"source_id":0,"login_name":"codex","active":true}`, permission(42, "write")},
		"disabled":            {`{"id":42,"source_id":7,"login_name":"anchor-1","active":false}`, permission(42, "read")},
		"prohibited":          {`{"id":42,"source_id":7,"login_name":"anchor-1","active":true,"prohibit_login":true}`, permission(42, "read")},
		"hidden user":         {"", permission(42, "read")},
	} {
		t.Run(name, func(t *testing.T) {
			base, stub, _ := newStubClient(t, func(req recordedRequest) (int, string) {
				switch req.Path {
				case "/api/v1/users/alice":
					if c.user == "" {
						return http.StatusNotFound, `{"message":"user does not exist"}`
					}
					return http.StatusOK, c.user
				case "/api/v1/repos/anas-project/ANAS/collaborators/alice/permission":
					return http.StatusOK, c.access
				}
				t.Errorf("unexpected path=%s", req.Path)
				return http.StatusNotFound, ""
			})
			reader := forgejoPermissions{base.(*forgejoClient)}
			identity, level, err := reader.Access(context.Background(), testRepo(t), 42, "alice")
			switch name {
			case "member":
				if err != nil || identity != (Principal{42, 7, "anchor-1"}) || level != PermissionRead {
					t.Fatal(identity, level, err)
				}
			case "other external":
				// Any external source is trusted: ANAS configures exactly one.
				if err != nil || identity != (Principal{42, 8, "anchor-1"}) || level != PermissionWrite {
					t.Fatal(identity, level, err)
				}
			default:
				if err == nil {
					t.Fatal("untrusted identity accepted")
				}
			}
			for _, r := range stub.requests {
				if r.Sudo != "" {
					t.Fatal("identity reads must not impersonate")
				}
			}
			if _, _, err := reader.Access(context.Background(), testRepo(t), 0, "alice"); err == nil {
				t.Fatal("missing fixed user ID trusted")
			}
		})
	}
}
