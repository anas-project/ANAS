package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// consumeEvery is how often the inbox is polled. The ingress only writes the
// event down (AGENT-R-011); this loop is what turns a recorded mention into a
// reply, so it runs far more often than the reconciliation sweep.
const consumeEvery = 2 * time.Second

// consumeBatch bounds one pass. Events that cannot be finished stay pending and
// are retried on the next pass, so a stuck event never hides newer ones for
// longer than one batch.
const consumeBatch = 50

// ErrModelUnavailable is the boundary of the reply path. Running a model turn
// needs a bidirectional persistent CLI channel into the agent's work instance
// and a confirmed guest job exit, and the compute contract provides neither
// yet. The responder says so instead of producing text no model generated.
var ErrModelUnavailable = errors.New("model execution is not connected: compute has no bidirectional persistent CLI channel or guest job exit confirmation")

// ReplyRequest is what a responder needs to answer one mention.
type ReplyRequest struct {
	Repo    Repo
	Issue   int
	Runtime Runtime
	Sender  string
	Comment string
}

// Responder produces an agent's answer to a mention. The deployment's only
// implementation is UnavailableResponder until the upstream channel exists.
type Responder interface {
	Reply(ctx context.Context, request ReplyRequest) (string, error)
}

// UnavailableResponder is the explicit not-implemented boundary.
type UnavailableResponder struct{}

func (UnavailableResponder) Reply(context.Context, ReplyRequest) (string, error) {
	return "", ErrModelUnavailable
}

// IssueClients returns the collaboration client that acts as one agent
// identity in one repository.
type IssueClients interface {
	For(runtime string, repo Repo) (ForgejoIssues, error)
}

// Consumer drains the inbox. The only path wired today is the minimal reply:
// an issue comment that @-mentions an agent account is authorized by the
// policy engine and answered with one new comment in the same issue. Every
// other event is marked processed without side effects.
type Consumer struct {
	Config    Config
	Store     Store
	Outbox    *Outbox
	Policy    *PolicyEngine
	Clients   IssueClients
	Responder Responder
	Log       func(string)
}

func (c *Consumer) log(format string, args ...any) {
	if c.Log != nil {
		c.Log(fmt.Sprintf(format, args...))
	}
}

// Drain handles one batch and reports how many events it finished. An event
// that fails stays pending; the failure is returned after the rest of the batch
// has been attempted.
func (c *Consumer) Drain(ctx context.Context) (int, error) {
	events, err := c.Store.PendingEvents(ctx, consumeBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	var failures []error
	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		if err := c.handle(ctx, event); err != nil {
			failures = append(failures, fmt.Errorf("event %s: %w", event.DeliveryID, err))
			continue
		}
		if err := c.Store.MarkProcessed(ctx, event.DeliveryID); err != nil {
			failures = append(failures, fmt.Errorf("event %s: %w", event.DeliveryID, err))
			continue
		}
		done++
	}
	return done, errors.Join(failures...)
}

// commentPayload is the part of an issue_comment delivery the reply path reads.
type commentPayload struct {
	Action string `json:"action"`
	Issue  struct {
		Number      int             `json:"number"`
		PullRequest json.RawMessage `json:"pull_request"`
	} `json:"issue"`
	Comment struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	} `json:"comment"`
}

func (c *Consumer) handle(ctx context.Context, event InboxEvent) error {
	if event.Event != "issue_comment" {
		return nil
	}
	var payload commentPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		c.log("skipped event %s: payload is not an issue comment", event.DeliveryID)
		return nil
	}
	pull := len(payload.Issue.PullRequest) > 0 && string(payload.Issue.PullRequest) != "null"
	if payload.Action != "created" || payload.Issue.Number <= 0 || pull {
		return nil
	}
	account, mentioned := mentionedAccount(payload.Comment.Body, c.Config.Runtimes)
	if !mentioned {
		return nil
	}
	runtime, _ := c.Config.Runtimes.ByAccount(account)

	request, err := RequestForEvent(event, payload.Issue.Number, runtime.ID, ActionReply)
	if err != nil {
		// Only a signed webhook carries a verifiable sender. A reconstructed
		// event cannot be answered as if a person had asked.
		c.log("skipped event %s: %s", event.DeliveryID, err)
		return nil
	}
	decision, err := c.Policy.Decide(ctx, request)
	if err != nil {
		return err
	}

	body := ""
	if !decision.Allowed {
		c.log("refused event %s from %s: %s", event.DeliveryID, request.User, decision.Reason)
		body = c.text("refused", decision.Reason)
	} else {
		answer, err := c.Responder.Reply(ctx, ReplyRequest{
			Repo: event.Repo, Issue: payload.Issue.Number, Runtime: runtime,
			Sender: request.User, Comment: payload.Comment.Body,
		})
		switch {
		case err == nil && strings.TrimSpace(answer) != "":
			body = answer
		case errors.Is(err, ErrModelUnavailable):
			body = c.text("unavailable", "")
		default:
			if err == nil {
				err = errors.New("the responder returned an empty answer")
			}
			c.log("reply for event %s failed: %s", event.DeliveryID, err)
			body = c.text("failed", "")
		}
	}

	issues, err := c.Clients.For(runtime.ID, event.Repo)
	if err != nil {
		return err
	}
	conversation := &Conversation{
		Repo: event.Repo, Number: payload.Issue.Number, Issues: issues,
		Store: c.Store, Outbox: c.Outbox, Registry: c.Config.Runtimes,
		ForgejoURL: c.Config.ForgejoURL,
	}
	// The key is the delivery: a redelivery, a restart between the write and
	// MarkProcessed, or a second consumer all resolve to one comment
	// (AGENT-R-044). The run marker is the second self-trigger guard.
	runID := "reply-" + fingerprint(event.DeliveryID)[:24]
	_, err = conversation.Say(ctx, runID, "reply:"+event.DeliveryID, body)
	return err
}

func (c *Consumer) text(kind, reason string) string {
	zh := c.Config.Language == "zh-CN"
	switch kind {
	case "refused":
		if zh {
			return "无法处理这条请求：" + reason + "。"
		}
		return "This request cannot be handled: " + reason + "."
	case "unavailable":
		if zh {
			return "已收到请求并通过使用权检查，但本部署尚未接通模型执行（compute 缺少双向持久 CLI 通道和作业退出确认），因此没有生成回答。"
		}
		return "The request was received and authorized, but model execution is not connected in this deployment yet " +
			"(compute has no bidirectional persistent CLI channel or job exit confirmation), so no answer was generated."
	default:
		if zh {
			return "生成回答失败，请稍后重试。"
		}
		return "Generating the answer failed; please try again later."
	}
}

// TokenHolder keeps each agent identity's token in process memory only. The
// bootstrapper hands every minted token to Accept; nothing writes it to disk or
// to the database.
type TokenHolder struct {
	ForgejoURL string
	Redactor   *Redactor

	mu     sync.Mutex
	tokens map[string]string
}

func (h *TokenHolder) Accept(identity AgentIdentity, token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tokens == nil {
		h.tokens = map[string]string{}
	}
	h.Redactor.Add(token)
	h.tokens[identity.Runtime+"|"+identity.Scope] = token
}

func (h *TokenHolder) has(identity AgentIdentity) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tokens[identity.Runtime+"|"+identity.Scope] != ""
}

// For prefers a repository-scoped identity (the degraded per-repository
// account path) and falls back to the runtime's shared identity.
func (h *TokenHolder) For(runtime string, repo Repo) (ForgejoIssues, error) {
	h.mu.Lock()
	token := h.tokens[runtime+"|"+repo.String()]
	if token == "" {
		token = h.tokens[runtime+"|"]
	}
	h.mu.Unlock()
	if token == "" {
		return nil, fmt.Errorf("no live credential for agent %s in %s", runtime, repo)
	}
	return NewForgejoIssues(h.ForgejoURL, token, h.Redactor), nil
}

// Recover gives every enabled identity a usable token after a restart. Tokens
// are never persisted, so an identity recorded before the restart has only
// metadata; rotating it mints a replacement and revokes the old one, keeping
// exactly one live credential (AGENT-R-007).
func (h *TokenHolder) Recover(ctx context.Context, store Store, bootstrapper *Bootstrapper, runtimes *Registry) error {
	identities, err := store.Identities(ctx)
	if err != nil {
		return err
	}
	for _, identity := range identities {
		if _, enabled := runtimes.Lookup(identity.Runtime); !enabled || identity.TokenID == 0 || h.has(identity) {
			continue
		}
		if err := bootstrapper.Rotate(ctx, identity); err != nil {
			return err
		}
	}
	return nil
}

// IdentityReaders builds the policy engine's two identity checks from what the
// deployment delivered. The Forgejo reader needs only the administrator
// credentials the module already has. The directory reader stays nil when no
// LDAPS binding was delivered, so the engine refuses every request with
// "identity checks are unavailable"; a binding that is configured but invalid
// stops start-up rather than degrading silently. The returned notes say which
// checks are missing.
func IdentityReaders(cfg Config, redactor *Redactor) (PermissionReader, MembershipReader, []string, error) {
	permissions := NewPermissionReader(cfg.ForgejoURL, cfg.AdminUsername, cfg.AdminPassword, redactor)
	var directory MembershipReader
	var missing []string
	if cfg.Directory.URL == "" {
		missing = append(missing, "no LDAPS directory binding")
		return permissions, nil, missing, nil
	}
	pem, err := os.ReadFile(cfg.DirectoryCAFile)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read the directory CA %s: %w", cfg.DirectoryCAFile, err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, nil, nil, fmt.Errorf("directory CA %s holds no certificate", cfg.DirectoryCAFile)
	}
	reader, err := NewLDAPMembershipReader(cfg.Directory, roots)
	if err != nil {
		return nil, nil, nil, err
	}
	directory = reader
	return permissions, directory, missing, nil
}
