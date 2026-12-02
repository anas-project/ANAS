//go:build unix

// TEST_CASES: MAILMOD-T-116
package serviceauth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func transferTicketFixture(t *testing.T) (*MailTransferTickets, *Config, string, string) {
	t.Helper()
	cfg := testConfig(t)
	cfg.Clients = []Client{{ID: "mail-main", Enabled: true, UID: os.Geteuid(), GID: os.Getegid(), Grants: []Grant{{Permission: MailTransferIssuePermission, Workspace: "main", Resources: []string{"mail"}}}}, {ID: "portal-main", Enabled: true, UID: os.Geteuid(), GID: os.Getegid(), Grants: []Grant{{Permission: MailTransferConsumePermission, Workspace: "main", Resources: []string{"mail"}}}}}
	m := testManager(t, &cfg)
	reconcile(t, m)
	get := func(id string) string {
		b, e := os.ReadFile(filepath.Join(cfg.Directory, id, "token"))
		if e != nil {
			t.Fatal("test token delivery unavailable")
		}
		return strings.TrimSpace(string(b))
	}
	return NewMailTransferTickets(m), &cfg, get("mail-main"), get("portal-main")
}
func transferTicketInput() MailTransferEnvelope {
	return MailTransferEnvelope{Source: "mail", Target: "user_portal", Action: "authorize", BodySHA256: strings.Repeat("a", 64)}
}
func TestMailTransferTicketsBindCurrentDistinctServices(t *testing.T) {
	for _, name := range []string{"valid", "source-disabled", "source-permission", "source-uid", "source-rotation", "wrong-body", "wrong-action", "swapped-services", "wrong-workspace"} {
		t.Run(name, func(t *testing.T) {
			c, cfg, mail, portal := transferTicketFixture(t)
			ctx := context.Background()
			in := transferTicketInput()
			issued, e := c.Issue(ctx, mail, "main", in)
			if e != nil {
				t.Fatal("issue", e)
			}
			use, ws := portal, "main"
			altered := in
			switch name {
			case "source-disabled":
				cfg.Clients[0].Enabled = false
			case "source-permission":
				cfg.Clients[0].Grants[0].Permission = "mail.verification.read"
			case "source-uid":
				cfg.Clients[0].UID++
			case "source-rotation":
				c.auth.mu.Lock()
				v := c.auth.tokens["mail-main"]
				v.digest[0] ^= 1
				c.auth.tokens["mail-main"] = v
				c.auth.mu.Unlock()
			case "wrong-body":
				altered.BodySHA256 = strings.Repeat("b", 64)
			case "wrong-action":
				altered.Action = "commit"
			case "swapped-services":
				use = mail
			case "wrong-workspace":
				ws = "other"
			}
			result, e := c.Consume(ctx, use, ws, issued.Ticket, altered)
			if name == "valid" {
				if e != nil || result.SourceClientID != "mail-main" || result.TargetClientID != "portal-main" || result.Workspace != "main" || result.MailTransferEnvelope != in {
					t.Fatal("exact machine binding missing")
				}
				b, _ := json.Marshal(result)
				for _, word := range []string{"actor", "admin", "permission", "cookie", "password", "receipt", "ticket"} {
					if strings.Contains(string(b), word) {
						t.Fatal("machine result claimed person authority")
					}
				}
			} else if !errors.Is(e, ErrMailTransferTicket) {
				t.Fatal("changed scope accepted")
			}
			if name != "swapped-services" && name != "wrong-workspace" {
				cfg.Clients[0].Enabled = true
				cfg.Clients[0].Grants[0].Permission = MailTransferIssuePermission
				if _, e = c.Consume(ctx, portal, "main", issued.Ticket, in); e == nil {
					t.Fatal("consumed ticket revived")
				}
			}
		})
	}
}
func TestMailTransferReviewTicketCannotAuthorize(t *testing.T) {
	c, _, mail, portal := transferTicketFixture(t)
	in := transferTicketInput()
	in.Action = "review"
	for _, altered := range []MailTransferEnvelope{
		{Source: in.Source, Target: in.Target, Action: "authorize", BodySHA256: in.BodySHA256},
		{Source: in.Source, Target: in.Target, Action: in.Action, BodySHA256: strings.Repeat("b", 64)},
	} {
		issued, e := c.Issue(t.Context(), mail, "main", in)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = c.Consume(t.Context(), portal, "main", issued.Ticket, altered); !errors.Is(e, ErrMailTransferTicket) {
			t.Fatal("review ticket accepted another action or body", e)
		}
	}
	issued, e := c.Issue(t.Context(), mail, "main", in)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Consume(t.Context(), portal, "main", issued.Ticket, in); e != nil {
		t.Fatal("exact review ticket rejected", e)
	}
}
func TestMailTransferTicketsOnceExpiryAndBounds(t *testing.T) {
	c, _, mail, portal := transferTicketFixture(t)
	ctx := context.Background()
	in := transferTicketInput()
	issued, e := c.Issue(ctx, mail, "main", in)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := c.Consume(ctx, portal, "main", issued.Ticket, in); results <- e }()
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("ticket consumed more or less than once")
	}
	now := time.Now().UTC()
	c.now = func() time.Time { return now }
	first := ""
	for n := 0; n < MailTransferMaximumTickets; n++ {
		v, e := c.Issue(ctx, mail, "main", in)
		if e != nil {
			t.Fatal("bounded ticket issue")
		}
		if n == 0 {
			first = v.Ticket
		}
	}
	if _, e := c.Issue(ctx, mail, "main", in); e == nil {
		t.Fatal("live ticket eviction/overflow")
	}
	now = now.Add(MailTransferTicketLifetime)
	if _, e := c.Consume(ctx, portal, "main", first, in); e == nil {
		t.Fatal("expired ticket accepted")
	}
	if _, e := c.Issue(ctx, mail, "main", in); e != nil {
		t.Fatal("expired tickets not pruned")
	}
	restarted := NewMailTransferTickets(c.auth)
	if _, e := restarted.Consume(ctx, portal, "main", first, in); e == nil {
		t.Fatal("restart revived ticket")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := c.Issue(cancelled, mail, "main", in); e == nil {
		t.Fatal("cancelled issue")
	}
}
func TestMailTransferTicketConfigAndEnvelopeNarrow(t *testing.T) {
	c, cfg, mail, _ := transferTicketFixture(t)
	_ = c
	if ValidateMailTransferConfig(*cfg) != nil {
		t.Fatal("exact registration rejected")
	}
	for _, name := range []string{"same-client", "multiple-source", "missing-target", "wrong-resource"} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(cfg)
			var bad Config
			_ = json.Unmarshal(raw, &bad)
			switch name {
			case "same-client":
				bad.Clients[0].Grants = append(bad.Clients[0].Grants, bad.Clients[1].Grants...)
				bad.Clients = bad.Clients[:1]
			case "multiple-source":
				extra := bad.Clients[0]
				extra.ID = "mail-second"
				bad.Clients = append(bad.Clients, extra)
			case "missing-target":
				bad.Clients = bad.Clients[:1]
			case "wrong-resource":
				bad.Clients[0].Grants[0].Resources = []string{"user_portal"}
			}
			if ValidateMailTransferConfig(bad) == nil {
				t.Fatal("ambiguous machine registration")
			}
		})
	}
	for _, name := range []string{"source", "target", "action", "digest", "human-proof"} {
		t.Run(name, func(t *testing.T) {
			in := transferTicketInput()
			switch name {
			case "source":
				in.Source = "user_portal"
			case "target":
				in.Target = "mail"
			case "action":
				in.Action = "create-user"
			case "digest":
				in.BodySHA256 = "A" + in.BodySHA256[1:]
			case "human-proof":
				in.Action = "admin-confirmed"
			}
			if _, e := c.Issue(context.Background(), mail, "main", in); e == nil {
				t.Fatal("unsupported contract accepted")
			}
		})
	}
}

func TestMailTransferReverseTicketsBindOriginalExpiryAndCurrentPair(t *testing.T) {
	for _, name := range []string{"valid", "expired-original", "noncanonical-time", "wrong-source", "wrong-peer-registration", "revoked-source", "revoked-receiver", "scope-once"} {
		t.Run(name, func(t *testing.T) {
			c, cfg, mail, portal := transferTicketFixture(t)
			cfg.Clients[0].Grants = append(cfg.Clients[0].Grants, Grant{Permission: MailTransferAuthorityConsumePermission, Workspace: "main", Resources: []string{"mail"}})
			cfg.Clients[1].Grants = append(cfg.Clients[1].Grants, Grant{Permission: MailTransferAuthorityIssuePermission, Workspace: "main", Resources: []string{"mail"}})
			now := time.Now().UTC()
			c.now = func() time.Time { return now }
			in := MailTransferEnvelope{Source: "user_portal", Target: "mail", Action: "authority", BodySHA256: strings.Repeat("c", 64), NotAfter: now.Add(5 * time.Second).Format(time.RFC3339Nano)}
			if name == "expired-original" {
				in.NotAfter = now.Format(time.RFC3339Nano)
			}
			if name == "noncanonical-time" {
				in.NotAfter = now.Add(5 * time.Second).Format("2006-01-02T15:04:05.999999999+00:00")
			}
			source := portal
			if name == "wrong-source" {
				source = mail
			}
			if name == "wrong-peer-registration" {
				cfg.Clients[0].Grants[1].Permission = MailTransferAuthorityIssuePermission
				cfg.Clients[1].Grants[1].Permission = MailTransferAuthorityConsumePermission
			}
			got, e := c.Issue(context.Background(), source, "main", in)
			if name == "expired-original" || name == "noncanonical-time" || name == "wrong-source" || name == "wrong-peer-registration" {
				if e == nil {
					t.Fatal("invalid reverse scope issued")
				}
				return
			}
			if e != nil || !got.ExpiresAt.Equal(now.Add(5*time.Second)) {
				t.Fatal("original expiry not clamped")
			}
			if name == "revoked-source" {
				cfg.Clients[1].Enabled = false
			}
			if name == "revoked-receiver" {
				cfg.Clients[0].Enabled = false
			}
			altered := in
			if name == "scope-once" {
				altered.BodySHA256 = strings.Repeat("d", 64)
			}
			result, e := c.Consume(context.Background(), mail, "main", got.Ticket, altered)
			if name == "valid" {
				if e != nil || result.SourceClientID != "portal-main" || result.TargetClientID != "mail-main" || result.MailTransferEnvelope != in {
					t.Fatal("reverse exact pair missing")
				}
			} else if e == nil {
				t.Fatal("changed reverse authority accepted")
			}
			if name != "revoked-receiver" {
				cfg.Clients[0].Enabled = true
				cfg.Clients[1].Enabled = true
				if _, e = c.Consume(context.Background(), mail, "main", got.Ticket, in); e == nil {
					t.Fatal("terminal reverse ticket revived")
				}
			}
		})
	}
}
