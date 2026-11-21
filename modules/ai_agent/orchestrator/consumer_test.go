package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixedClients struct{ issues ForgejoIssues }

func (f fixedClients) For(string, Repo) (ForgejoIssues, error) { return f.issues, nil }

type scriptedResponder struct {
	answer string
	err    error
	calls  []ReplyRequest
}

func (s *scriptedResponder) Reply(_ context.Context, request ReplyRequest) (string, error) {
	s.calls = append(s.calls, request)
	return s.answer, s.err
}

type consumerFixture struct {
	consumer   *Consumer
	ingress    *Ingress
	store      *MemoryStore
	issues     *fakeIssues
	responder  *scriptedResponder
	membership *fakeMembership
}

func newConsumerFixture(t *testing.T) *consumerFixture {
	t.Helper()
	ingress, store, _ := testIngress(t)
	issues := newFakeIssues()
	issues.seedIssue(7, "alice", "plain issue")
	responder := &scriptedResponder{answer: "Here is my answer."}
	membership := &fakeMembership{value: Membership{"anchor-1", true, true}}
	cfg := ingress.Config
	consumer := &Consumer{
		Config: cfg, Store: store, Outbox: &Outbox{Store: store},
		Policy: &PolicyEngine{
			Store: store, Registry: cfg.Runtimes, Directory: membership,
			Permissions: &fakePermissions{principal: Principal{42, 7, "anchor-1"}, permission: PermissionRead},
			Settings:    func(repo Repo) RepoSettings { return RepoSettings{Enabled: cfg.AllowsRepo(repo)} },
		},
		Clients: fixedClients{issues}, Responder: responder, Log: func(string) {},
	}
	return &consumerFixture{consumer, ingress, store, issues, responder, membership}
}

func commentEvent(action, body string) []byte {
	encoded, _ := json.Marshal(map[string]any{
		"action":     action,
		"repository": map[string]any{"full_name": "anas-project/ANAS"},
		"sender":     map[string]any{"id": 42, "login": "alice"},
		"issue":      map[string]any{"number": 7},
		"comment":    map[string]any{"id": 900, "body": body},
	})
	return encoded
}

func (f *consumerFixture) deliver(t *testing.T, event, delivery string, payload []byte) {
	t.Helper()
	if _, err := f.ingress.Accept(context.Background(), event, delivery, "webhook", payload); err != nil {
		t.Fatalf("Accept: %v", err)
	}
}

func (f *consumerFixture) drain(t *testing.T) {
	t.Helper()
	if _, err := f.consumer.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

func (f *consumerFixture) replies(t *testing.T) []Comment {
	t.Helper()
	comments, err := f.issues.Comments(context.Background(), testRepo(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	return comments
}

// AGENT-R-011/R-034/R-044/R-068: a signed mention is consumed off the request
// path, authorized and audited, and answered exactly once.
func TestConsumerRepliesOnceToAuthorizedMention(t *testing.T) {
	f := newConsumerFixture(t)
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "@agent-codex what does this do?"))
	f.drain(t)
	f.drain(t)

	comments := f.replies(t)
	if len(comments) != 1 || !strings.HasPrefix(comments[0].Body, "Here is my answer.") ||
		RunIDFromPayload(commentEvent("created", comments[0].Body)) == "" {
		t.Fatalf("comments = %+v, want one marked reply", comments)
	}
	if len(f.responder.calls) != 1 || f.responder.calls[0].Runtime.ID != "codex" || f.responder.calls[0].Sender != "alice" {
		t.Fatalf("responder calls = %+v", f.responder.calls)
	}
	if pending, _ := f.store.PendingEvents(context.Background(), 10); len(pending) != 0 {
		t.Fatalf("pending = %d, want the event processed", len(pending))
	}
	audit, _ := f.store.Audit(context.Background(), 10)
	if len(audit) != 1 || audit[0].Decision != "allowed" || audit[0].Action != string(ActionReply) || audit[0].EventID != "d-1" {
		t.Fatalf("audit = %+v", audit)
	}

	// The reply's own delivery comes back from the agent account and is
	// dropped by the ingress, so the agent never answers itself.
	ownReply, _ := json.Marshal(map[string]any{
		"action": "created", "repository": map[string]any{"full_name": "anas-project/ANAS"},
		"sender": map[string]any{"id": 5, "login": "agent-codex"},
		"issue":  map[string]any{"number": 7}, "comment": map[string]any{"body": comments[0].Body},
	})
	if status, _ := f.ingress.Accept(context.Background(), "issue_comment", "d-2", "webhook", ownReply); status != DeliverySelf {
		t.Fatalf("own reply status = %s", status)
	}
}

// The model boundary is reported as such; no answer text is invented.
func TestConsumerReportsUnavailableModelInsteadOfAnswering(t *testing.T) {
	f := newConsumerFixture(t)
	f.consumer.Responder = UnavailableResponder{}
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "@agent-codex hi"))
	f.drain(t)
	comments := f.replies(t)
	if len(comments) != 1 || !strings.Contains(comments[0].Body, "model execution is not connected") ||
		!strings.Contains(comments[0].Body, "no answer was generated") {
		t.Fatalf("comments = %+v", comments)
	}
}

// AGENT-R-032/R-034: a refused sender gets the reason, the refusal is audited
// and the model is never called.
func TestConsumerRefusesNonMemberWithoutCallingModel(t *testing.T) {
	f := newConsumerFixture(t)
	f.membership.value.Member = false
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "@agent-codex hi"))
	f.drain(t)
	comments := f.replies(t)
	if len(comments) != 1 || !strings.Contains(comments[0].Body, UsageGroup) {
		t.Fatalf("comments = %+v", comments)
	}
	if len(f.responder.calls) != 0 {
		t.Fatalf("responder called for a refused request")
	}
	audit, _ := f.store.Audit(context.Background(), 10)
	if len(audit) != 1 || audit[0].Decision != "denied" {
		t.Fatalf("audit = %+v", audit)
	}
}

// The deployment wiring has no identity readers yet; it must refuse, not allow.
func TestConsumerRefusesWhenIdentityChecksAreNotConfigured(t *testing.T) {
	f := newConsumerFixture(t)
	f.consumer.Policy.Permissions, f.consumer.Policy.Directory = nil, nil
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "@agent-codex hi"))
	f.drain(t)
	comments := f.replies(t)
	if len(comments) != 1 || !strings.Contains(comments[0].Body, "identity checks are unavailable") || len(f.responder.calls) != 0 {
		t.Fatalf("comments = %+v calls = %d", comments, len(f.responder.calls))
	}
}

// AGENT-R-068: only an explicit @ of an agent account starts the reply path.
func TestConsumerIgnoresEventsThatDoNotMentionAnAgent(t *testing.T) {
	f := newConsumerFixture(t)
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "thanks, codex"))
	f.deliver(t, "issue_comment", "d-2", commentEvent("created", "@agent-codex-staging hi"))
	f.deliver(t, "issue_comment", "d-3", commentEvent("edited", "@agent-codex hi"))
	f.deliver(t, "issues", "d-4", payloadFor("anas-project/ANAS", "alice", "@agent-codex hi"))
	pr, _ := json.Marshal(map[string]any{
		"action": "created", "repository": map[string]any{"full_name": "anas-project/ANAS"},
		"sender":  map[string]any{"id": 42, "login": "alice"},
		"issue":   map[string]any{"number": 7, "pull_request": map[string]any{"merged": false}},
		"comment": map[string]any{"body": "@agent-codex hi"},
	})
	f.deliver(t, "issue_comment", "d-5", pr)
	// A reconstructed event has no verifiable sender and cannot be answered.
	if _, err := f.ingress.Accept(context.Background(), "issue_comment", "reconcile:x", "reconcile",
		commentEvent("created", "@agent-codex hi")); err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	if comments := f.replies(t); len(comments) != 0 {
		t.Fatalf("comments = %+v, want none", comments)
	}
	if pending, _ := f.store.PendingEvents(context.Background(), 10); len(pending) != 0 {
		t.Fatalf("pending = %d, want all processed", len(pending))
	}
	if audit, _ := f.store.Audit(context.Background(), 10); len(audit) != 0 {
		t.Fatalf("audit = %+v, want no decisions", audit)
	}
}

// AGENT-R-044: a write with an unknown outcome is never repeated blindly; the
// event stays pending and the error stays visible.
func TestConsumerKeepsEventPendingWhenReplyOutcomeIsUnknown(t *testing.T) {
	f := newConsumerFixture(t)
	f.issues.failOn["CreateComment"] = errors.New("connection reset")
	f.deliver(t, "issue_comment", "d-1", commentEvent("created", "@agent-codex hi"))
	if _, err := f.consumer.Drain(context.Background()); err == nil {
		t.Fatal("Drain succeeded despite an unresolved write")
	}
	delete(f.issues.failOn, "CreateComment")
	if _, err := f.consumer.Drain(context.Background()); !errors.Is(err, ErrWriteUnresolved) {
		t.Fatalf("second Drain = %v, want ErrWriteUnresolved", err)
	}
	if pending, _ := f.store.PendingEvents(context.Background(), 10); len(pending) != 1 {
		t.Fatalf("pending = %d, want the event kept", len(pending))
	}
	if f.issues.countCalls("CreateComment") != 1 {
		t.Fatalf("CreateComment called %d times", f.issues.countCalls("CreateComment"))
	}
}

// AGENT-R-003/R-007: tokens are memory-only, so a restart rotates recorded
// identities once to get a usable credential, and never a second time.
func TestTokenHolderRecoversCredentialsAfterRestart(t *testing.T) {
	ctx := context.Background()
	bootstrapper, admin, store := testBootstrapper(t, ScopingRepositories)
	if err := bootstrapper.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	holder := &TokenHolder{ForgejoURL: "https://forgejo.example", Redactor: NewRedactor(testSecret)}
	if _, err := holder.For("codex", testRepo(t)); err == nil {
		t.Fatal("restarted holder claims a credential it never received")
	}
	bootstrapper.TokenSink = holder.Accept
	if err := holder.Recover(ctx, store, bootstrapper, bootstrapper.Config.Runtimes); err != nil {
		t.Fatal(err)
	}
	if err := holder.Recover(ctx, store, bootstrapper, bootstrapper.Config.Runtimes); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.For("codex", testRepo(t)); err != nil {
		t.Fatalf("For: %v", err)
	}
	identities, _ := store.Identities(ctx)
	if len(identities) != 1 || identities[0].Generation != 2 || admin.liveTokens("agent-codex") != 1 {
		t.Fatalf("identities = %+v live = %d, want one rotation and one live token", identities, admin.liveTokens("agent-codex"))
	}
}

// AGENT-R-032: the Forgejo reader is always built from the administrator
// credentials; a missing directory binding leaves that check nil (refuse), a
// malformed one stops start-up.
func TestIdentityReadersFollowDeliveredConfiguration(t *testing.T) {
	cfg := testConfig(t)
	cfg.ForgejoURL, cfg.AdminUsername, cfg.AdminPassword = "https://forgejo.example", "admin", "secret-password"
	redactor := NewRedactor(testSecret)

	permissions, directory, missing, err := IdentityReaders(cfg, redactor)
	if err != nil || permissions == nil || directory != nil || len(missing) != 1 {
		t.Fatalf("unconfigured: %v %v %v %v", permissions, directory, missing, err)
	}

	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(caFile, certificate, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Directory, cfg.DirectoryCAFile = directoryTestConfig(), caFile
	permissions, directory, missing, err = IdentityReaders(cfg, redactor)
	if err != nil || permissions == nil || directory == nil || len(missing) != 0 {
		t.Fatalf("configured: %v %v %v %v", permissions, directory, missing, err)
	}

	for name, mutate := range map[string]func(*Config){
		"missing CA":   func(c *Config) { c.DirectoryCAFile = filepath.Join(t.TempDir(), "absent.pem") },
		"empty CA":     func(c *Config) { _ = os.WriteFile(caFile, []byte("not a certificate"), 0o600) },
		"plain ldap":   func(c *Config) { c.Directory.URL = "ldap://directory.example:389" },
		"wrong group":  func(c *Config) { c.Directory.UsageGroupDN = "CN=CAP_other,OU=Cap,OU=Groups,DC=example" },
		"no bind cred": func(c *Config) { c.Directory.Password = "" },
	} {
		broken := cfg
		mutate(&broken)
		if _, _, _, err := IdentityReaders(broken, redactor); err == nil {
			t.Errorf("%s: start-up accepted a broken directory binding", name)
		}
		_ = os.WriteFile(caFile, certificate, 0o600)
	}
}

func TestLoadConfigReadsDirectory(t *testing.T) {
	cfg, err := loadConfig(envFor(map[string]string{
		"AI_AGENT_LDAP_URL": "ldaps://dc.example:636", "AI_AGENT_LDAP_CAP_DN": "OU=Cap,OU=Groups,DC=example",
		"AI_AGENT_LDAP_BIND_PASSWORD": "bind-secret",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Directory.UsageGroupDN != "CN=CAP_ai_agent_use,OU=Cap,OU=Groups,DC=example" ||
		cfg.Directory.Password != "bind-secret" ||
		cfg.DirectoryCAFile != "/etc/ssl/certs/anas-internal-ca.crt" {
		t.Fatalf("cfg = %+v", cfg.Directory)
	}
}
