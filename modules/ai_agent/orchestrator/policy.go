package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const UsageGroup = "CAP_ai_agent_use"

type RepoPermission string

const (
	PermissionNone  RepoPermission = "none"
	PermissionRead  RepoPermission = "read"
	PermissionWrite RepoPermission = "write"
	PermissionAdmin RepoPermission = "admin"
	PermissionOwner RepoPermission = "owner"
)

// Principal comes from a trusted authentication source. Login names are only
// locators, never a directory identity or an authorization key.
type Principal struct {
	ForgejoUserID   int64
	AuthSourceID    int64
	DirectoryAnchor string
}
type Request struct {
	User    string
	UserID  int64
	Repo    Repo
	Issue   int
	Agent   string
	Action  Action
	Source  string
	EventID string
	// Frozen at approval; a changed binding must not inherit an old approval.
	ExpectedPrincipal Principal
}

// RequestForEvent accepts the original signed webhook's stored sender only.
// Reconciliation hints and issue authors cannot supply an approver identity.
func RequestForEvent(event InboxEvent, issue int, agent string, action Action) (Request, error) {
	var envelope deliveryEnvelope
	if event.Source != "webhook" || event.DeliveryID == "" || json.Unmarshal(event.Payload, &envelope) != nil ||
		envelope.Sender.ID <= 0 || envelope.Sender.Login == "" || envelope.Sender.Login != event.Sender ||
		envelope.Repository.FullName != event.Repo.String() {
		return Request{}, fmt.Errorf("event has no verified human sender")
	}
	return Request{User: envelope.Sender.Login, UserID: envelope.Sender.ID, Repo: event.Repo,
		Issue: issue, Agent: agent, Action: action, Source: event.Source, EventID: event.DeliveryID}, nil
}

type Decision struct {
	Allowed   bool
	Request   Request
	Principal Principal
	Reason    string
	Basis     []string
	At        time.Time
}

func (d Decision) auditRecord() AuditRecord {
	verdict := "denied"
	if d.Allowed {
		verdict = "allowed"
	}
	return AuditRecord{At: d.At, Subject: d.Request.User, ForgejoUserID: d.Request.UserID,
		AuthSourceID: d.Principal.AuthSourceID, DirectoryAnchor: d.Principal.DirectoryAnchor,
		Agent: d.Request.Agent, EventID: d.Request.EventID, Source: d.Request.Source,
		Action: string(d.Request.Action), Decision: verdict, Reason: d.Reason + " [" + strings.Join(d.Basis, "; ") + "]",
		Repo: d.Request.Repo.String(), Issue: d.Request.Issue}
}

type PolicyStore interface {
	AppendAudit(context.Context, AuditRecord) error
}
type RepoSettings struct {
	Enabled           bool
	AllowDirectCommit bool
}
type PermissionReader interface {
	Access(context.Context, Repo, int64, string) (Principal, RepoPermission, error)
}
type Membership struct {
	Anchor string
	Active bool
	Member bool
}
type MembershipReader interface {
	Membership(context.Context, string) (Membership, error)
}

// Each decision reads the directory and repository anew. There are no grant
// snapshots, team projections, personal overrides or administrator exceptions.
// Directory-event cancellation of running jobs is still a pending integration;
// a successful decision does not authorize a later publication.
type PolicyEngine struct {
	Store       PolicyStore
	Permissions PermissionReader
	Directory   MembershipReader
	Registry    *Registry
	Settings    func(Repo) RepoSettings
	Now         func() time.Time
}

func (p *PolicyEngine) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}
func (p *PolicyEngine) Decide(ctx context.Context, request Request) (Decision, error) {
	return p.record(ctx, p.evaluate(ctx, request))
}
func (p *PolicyEngine) record(ctx context.Context, decision Decision) (Decision, error) {
	if p.Store == nil {
		return Decision{}, fmt.Errorf("authorization audit is unavailable")
	}
	if err := p.Store.AppendAudit(ctx, decision.auditRecord()); err != nil {
		return Decision{}, fmt.Errorf("record the authorization decision: %w", err)
	}
	return decision, nil
}
func (p *PolicyEngine) evaluate(ctx context.Context, request Request) Decision {
	d := Decision{Request: request, At: p.now()}
	deny := func(reason string) Decision { d.Reason = reason; return d }
	if p.Settings == nil || !p.Settings(request.Repo).Enabled {
		return deny("agents are not enabled for this repository")
	}
	if request.UserID <= 0 || request.User == "" || request.EventID == "" || request.Source == "" || request.Source == "reconcile" {
		return deny("a verified sender and source event are required")
	}
	if request.Action != ActionReply && request.Action != ActionPlan && request.Action != ActionExecute && request.Action != ActionTerminal {
		return deny("unknown operation")
	}
	if p.Registry == nil {
		return deny("agent registry is unavailable")
	}
	if _, ok := p.Registry.Lookup(request.Agent); !ok {
		return deny("that agent is not enabled")
	}
	if p.Permissions == nil || p.Directory == nil {
		return deny("identity checks are unavailable")
	}
	principal, permission, err := p.Permissions.Access(ctx, request.Repo, request.UserID, request.User)
	if err != nil {
		return deny("identity or repository access could not be verified")
	}
	if principal.ForgejoUserID != request.UserID || principal.AuthSourceID <= 0 || !anchorPattern.MatchString(principal.DirectoryAnchor) {
		return deny("the sender has no verified directory identity")
	}
	d.Principal = principal
	if request.ExpectedPrincipal != (Principal{}) && request.ExpectedPrincipal != principal {
		return deny("the identity bound to the approval has changed")
	}
	if permission != PermissionRead && permission != PermissionWrite && permission != PermissionAdmin && permission != PermissionOwner {
		return deny("you cannot access this repository")
	}
	membership, err := p.Directory.Membership(ctx, principal.DirectoryAnchor)
	if err != nil {
		return deny("directory membership could not be verified")
	}
	if membership.Anchor != principal.DirectoryAnchor || !membership.Active || !membership.Member {
		return deny("an active account in " + UsageGroup + " is required")
	}
	d.Allowed, d.Reason = true, "allowed"
	d.Basis = []string{"active directory account", UsageGroup, "repository access " + string(permission)}
	return d
}

// Before starting, resuming or publishing, supply the principal frozen in the
// original approval. Never reconstruct it from the issue author or new groups.
func (p *PolicyEngine) Recheck(ctx context.Context, request Request) (Decision, error) {
	if request.ExpectedPrincipal == (Principal{}) {
		return p.record(ctx, Decision{Request: request, At: p.now(), Reason: "the approval has no frozen identity"})
	}
	return p.Decide(ctx, request)
}
