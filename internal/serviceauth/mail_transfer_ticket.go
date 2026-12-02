package serviceauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"regexp"
	"sync"
	"time"
)

// These grants authenticate two specific servers. Neither grant confers any
// person's Mail address-maintenance or Portal account-creation permission.
const MailTransferIssuePermission = "mail.address-transfer.issue"
const MailTransferConsumePermission = "mail.address-transfer.consume"
const MailTransferAuthorityIssuePermission = "mail.address-transfer.authority.issue"
const MailTransferAuthorityConsumePermission = "mail.address-transfer.authority.consume"
const MailTransferTicketLifetime = 15 * time.Second
const MailTransferMaximumTickets = 128

var ErrMailTransferTicket = errors.New("mail transfer machine binding unavailable")
var transferDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var transferTicket = regexp.MustCompile(`^mat1-[a-f0-9]{64}$`)

type MailTransferEnvelope struct {
	Source     string `json:"source"`
	Target     string `json:"target"`
	Action     string `json:"action"`
	BodySHA256 string `json:"body_sha256"`
	NotAfter   string `json:"not_after,omitempty"`
}

func (v MailTransferEnvelope) Valid() bool {
	if !transferDigest.MatchString(v.BodySHA256) {
		return false
	}
	if v.Source == "user_portal" && v.Target == "mail" && v.Action == "authority" {
		at, e := time.Parse(time.RFC3339Nano, v.NotAfter)
		return e == nil && !at.IsZero() && at.UTC().Format(time.RFC3339Nano) == v.NotAfter
	}
	if v.Source != "mail" || v.Target != "user_portal" || v.NotAfter != "" {
		return false
	}
	switch v.Action {
	case "inspect", "review", "authorize", "commit", "recover":
		return true
	}
	return false
}

// Direction is a fixed purpose, never an arbitrary caller-supplied service pair.
func TransferPermissions(v MailTransferEnvelope) (string, string, bool) {
	if !v.Valid() {
		return "", "", false
	}
	if v.Action == "authority" {
		return MailTransferAuthorityIssuePermission, MailTransferAuthorityConsumePermission, true
	}
	return MailTransferIssuePermission, MailTransferConsumePermission, true
}

type MailTransferTicketResult struct {
	Schema string `json:"schema"`
	MailTransferEnvelope
	Workspace string    `json:"workspace"`
	Ticket    string    `json:"ticket"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
}
type MailTransferMachineBinding struct {
	Schema string `json:"schema"`
	MailTransferEnvelope
	Workspace      string    `json:"workspace"`
	SourceClientID string    `json:"source_client_id"`
	TargetClientID string    `json:"target_client_id"`
	CheckedAt      time.Time `json:"checked_at"`
}
type transferPrincipal struct {
	id         string
	credential credential
}
type transferTicketState struct {
	envelope  MailTransferEnvelope
	workspace string
	source    transferPrincipal
	targetID  string
	expires   time.Time
}

// MailTransferTickets is one purpose-specific, process-local bounded cache.
// Restart loses every ticket; it never attempts to reconstruct authority from
// delivery files, audit, the browser, or a prior workspace snapshot.
type MailTransferTickets struct {
	auth    *Manager
	mu      sync.Mutex
	now     func() time.Time
	tickets map[[sha256.Size]byte]transferTicketState
}

func NewMailTransferTickets(auth *Manager) *MailTransferTickets {
	return &MailTransferTickets{auth: auth, now: time.Now, tickets: map[[sha256.Size]byte]transferTicketState{}}
}
func transferGrant(c Client, permission, workspace string) bool {
	if !c.Enabled {
		return false
	}
	for _, g := range c.Grants {
		if g.Permission == permission && g.Workspace == workspace && len(g.Resources) == 1 && g.Resources[0] == "mail" {
			return true
		}
	}
	return false
}

// One enabled source and one enabled destination per workspace. The identity
// pair is host configuration, not client-supplied service names.
func transferPair(config Config, workspace string) (Client, Client, error) {
	return transferPurposePair(config, workspace, MailTransferIssuePermission, MailTransferConsumePermission)
}
func transferPurposePair(config Config, workspace, issuePermission, consumePermission string) (Client, Client, error) {
	var source, target Client
	if ValidateMailTransferConfig(config) != nil {
		return source, target, ErrMailTransferTicket
	}
	for _, c := range config.Clients {
		issue := transferGrant(c, issuePermission, workspace)
		consume := transferGrant(c, consumePermission, workspace)
		if issue && consume || issue && source.ID != "" || consume && target.ID != "" {
			return source, target, ErrMailTransferTicket
		}
		if issue {
			source = c
		}
		if consume {
			target = c
		}
	}
	if source.ID == "" || target.ID == "" || source.ID == target.ID {
		return source, target, ErrMailTransferTicket
	}
	return source, target, nil
}
func (m *Manager) transferPrincipal(ctx context.Context, token, permission, workspace, issuePermission, consumePermission string) (transferPrincipal, string, error) {
	var out transferPrincipal
	id, e := m.Authenticate(ctx, token, permission, workspace, "mail")
	if e != nil {
		return out, "", ErrMailTransferTicket
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return out, "", ErrMailTransferTicket
	}
	config, e := m.load()
	if e != nil || config.Directory != m.directory {
		return out, "", ErrMailTransferTicket
	}
	source, target, e := transferPurposePair(config, workspace, issuePermission, consumePermission)
	if e != nil {
		return out, "", e
	}
	self, peer := source, target
	if permission == consumePermission {
		self, peer = target, source
	} else if permission != issuePermission {
		return out, "", ErrMailTransferTicket
	}
	c, ok := m.tokens[id]
	digest := sha256.Sum256([]byte(token))
	if !ok || id != self.ID || self.UID != c.uid || self.GID != c.gid || !m.now().Before(c.expires) || subtle.ConstantTimeCompare(digest[:], c.digest[:]) != 1 {
		return out, "", ErrMailTransferTicket
	}
	return transferPrincipal{id: id, credential: c}, peer.ID, nil
}

// Authenticate the receiver independently before looking up its own ticket.
// Source revocation is checked after one-use consumption, so re-enabling the
// source cannot revive a ticket whose authorized consume has already failed.
func (m *Manager) transferConsumer(ctx context.Context, token, workspace, consumePermission string) (transferPrincipal, error) {
	var out transferPrincipal
	id, e := m.Authenticate(ctx, token, consumePermission, workspace, "mail")
	if e != nil {
		return out, ErrMailTransferTicket
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	config, e := m.load()
	if e != nil || ctx.Err() != nil || config.Directory != m.directory {
		return out, ErrMailTransferTicket
	}
	var self *Client
	for i := range config.Clients {
		if config.Clients[i].ID == id {
			self = &config.Clients[i]
			break
		}
	}
	current, ok := m.tokens[id]
	digest := sha256.Sum256([]byte(token))
	if self == nil || !transferGrant(*self, consumePermission, workspace) || !ok || self.UID != current.uid || self.GID != current.gid || !m.now().Before(current.expires) || subtle.ConstantTimeCompare(digest[:], current.digest[:]) != 1 {
		return out, ErrMailTransferTicket
	}
	return transferPrincipal{id: id, credential: current}, nil
}
func (m *Manager) transferStillCurrent(ctx context.Context, workspace, issuePermission, consumePermission string, source, target transferPrincipal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return ErrMailTransferTicket
	}
	config, e := m.load()
	if e != nil || config.Directory != m.directory {
		return ErrMailTransferTicket
	}
	a, b, e := transferPurposePair(config, workspace, issuePermission, consumePermission)
	if e != nil || a.ID != source.id || b.ID != target.id {
		return ErrMailTransferTicket
	}
	for i, want := range []transferPrincipal{source, target} {
		actual, ok := m.tokens[want.id]
		cfg := a
		if i == 1 {
			cfg = b
		}
		if !ok || actual.uid != cfg.UID || actual.gid != cfg.GID || want.credential.uid != cfg.UID || want.credential.gid != cfg.GID || !m.now().Before(actual.expires) || subtle.ConstantTimeCompare(actual.digest[:], want.credential.digest[:]) != 1 {
			return ErrMailTransferTicket
		}
	}
	return nil
}
func (t *MailTransferTickets) Issue(ctx context.Context, token, workspace string, input MailTransferEnvelope) (MailTransferTicketResult, error) {
	var empty MailTransferTicketResult
	if t == nil || t.auth == nil || !validScope(workspace) || !input.Valid() {
		return empty, ErrMailTransferTicket
	}
	issuePermission, consumePermission, _ := TransferPermissions(input)
	source, target, e := t.auth.transferPrincipal(ctx, token, issuePermission, workspace, issuePermission, consumePermission)
	if e != nil {
		return empty, e
	}
	var random [32]byte
	if _, e = rand.Read(random[:]); e != nil {
		return empty, ErrMailTransferTicket
	}
	opaque := "mat1-" + hex.EncodeToString(random[:])
	key := sha256.Sum256([]byte(opaque))
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now().UTC()
	for k, v := range t.tickets {
		if !now.Before(v.expires) {
			delete(t.tickets, k)
		}
	}
	if ctx.Err() != nil || len(t.tickets) >= MailTransferMaximumTickets {
		return empty, ErrMailTransferTicket
	}
	until := now.Add(MailTransferTicketLifetime)
	if input.NotAfter != "" {
		limit, _ := time.Parse(time.RFC3339Nano, input.NotAfter)
		if limit.Before(until) {
			until = limit
		}
	}
	if source.credential.expires.Before(until) {
		until = source.credential.expires
	}
	if !until.After(now) {
		return empty, ErrMailTransferTicket
	}
	t.tickets[key] = transferTicketState{input, workspace, source, target, until}
	return MailTransferTicketResult{Schema: "anas.mail-address-transfer-ticket/v1", MailTransferEnvelope: input, Workspace: workspace, Ticket: opaque, IssuedAt: now, ExpiresAt: until}, nil
}
func (t *MailTransferTickets) Consume(ctx context.Context, token, workspace, opaque string, input MailTransferEnvelope) (MailTransferMachineBinding, error) {
	var empty MailTransferMachineBinding
	if t == nil || t.auth == nil || !validScope(workspace) || !input.Valid() || !transferTicket.MatchString(opaque) {
		return empty, ErrMailTransferTicket
	}
	issuePermission, consumePermission, _ := TransferPermissions(input)
	target, e := t.auth.transferConsumer(ctx, token, workspace, consumePermission)
	if e != nil {
		return empty, e
	}
	key := sha256.Sum256([]byte(opaque))
	t.mu.Lock()
	v, ok := t.tickets[key]
	if !ok || v.workspace != workspace || v.targetID != target.id {
		t.mu.Unlock()
		return empty, ErrMailTransferTicket
	}
	// A correctly scoped consume attempt is terminal, including a wrong body or
	// revoked source. Losing the response grants no permission to retry an effect.
	delete(t.tickets, key)
	now := t.now().UTC()
	t.mu.Unlock()
	if ctx.Err() != nil || !now.Before(v.expires) || v.envelope != input {
		return empty, ErrMailTransferTicket
	}
	if e = t.auth.transferStillCurrent(ctx, workspace, issuePermission, consumePermission, v.source, target); e != nil {
		return empty, e
	}
	now = t.now().UTC()
	if ctx.Err() != nil || !now.Before(v.expires) {
		return empty, ErrMailTransferTicket
	}
	return MailTransferMachineBinding{Schema: "anas.mail-address-transfer-machine/v1", MailTransferEnvelope: input, Workspace: workspace, SourceClientID: v.source.id, TargetClientID: target.id, CheckedAt: now}, nil
}

// Revoke is used only when a just-issued response cannot be authorized/audited.
// It never changes user authority or the durable business-operation ledger.
func (t *MailTransferTickets) Revoke(opaque string) {
	if t == nil || !transferTicket.MatchString(opaque) {
		return
	}
	key := sha256.Sum256([]byte(opaque))
	t.mu.Lock()
	delete(t.tickets, key)
	t.mu.Unlock()
}

// ValidateMailTransferConfig rejects ambiguous role registration before token
// delivery. Disabling either registered client is allowed and fails live calls.
func ValidateMailTransferConfig(config Config) error {
	pairs := map[string][4]string{}
	for _, c := range config.Clients {
		for _, g := range c.Grants {
			slot := -1
			switch g.Permission {
			case MailTransferIssuePermission:
				slot = 0
			case MailTransferConsumePermission:
				slot = 1
			case MailTransferAuthorityIssuePermission:
				slot = 2
			case MailTransferAuthorityConsumePermission:
				slot = 3
			}
			if slot < 0 {
				continue
			}
			if len(g.Resources) != 1 || g.Resources[0] != "mail" {
				return ErrMailTransferTicket
			}
			pair := pairs[g.Workspace]
			if pair[slot] != "" && pair[slot] != c.ID {
				return ErrMailTransferTicket
			}
			pair[slot] = c.ID
			pairs[g.Workspace] = pair
		}
	}
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" || pair[0] == pair[1] {
			return ErrMailTransferTicket
		}
		// The reverse purpose is registered only for the same two real clients.
		// Legacy one-direction configuration stays valid but cannot use the callback.
		if (pair[2] != "" || pair[3] != "") && (pair[2] != pair[1] || pair[3] != pair[0]) {
			return ErrMailTransferTicket
		}
	}
	return nil
}
