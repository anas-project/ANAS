// TEST_CASES: MAILMOD-T-116
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

type transferReviewWriter struct{ *httptest.ResponseRecorder }

func (transferReviewWriter) SetWriteDeadline(time.Time) error { return nil }

type transferReviewFixture struct {
	t            *testing.T
	s            *Server
	directory    *transferAuthorityDirectory
	record       transferJournalRecord
	review       directorymail.TransferReview
	session      Session
	root, action string
}

// Starts from the real durable order: prepared, with no Review.
func newTransferReviewFixture(t *testing.T) *transferReviewFixture {
	t.Helper()
	s, d, bound, v := transferAuthorityServerFixture(t)
	v.CSRF = "private-csrf"
	s.store.add(v)
	s.config.URL = "https://portal.example"
	f := &transferReviewFixture{t: t, s: s, directory: d, review: *bound.Review, session: v, root: filepath.Join(t.TempDir(), "private")}
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"sub": v.Subject})
	})
	mux.HandleFunc("/anas-account", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"schema": "llng-account/v1", "subject": v.Subject, "name": "current-person", "enabled": true, "groups": []string{"Administrators"}, "applications": []any{}})
	})
	mux.HandleFunc("/api/v1/service/", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			serviceauth.MailTransferEnvelope
			Ticket string `json:"ticket"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || f.action != "" && in.Action != f.action {
			w.WriteHeader(403)
			return
		}
		json.NewEncoder(w).Encode(serviceauth.MailTransferMachineBinding{Schema: "anas.mail-address-transfer-machine/v1", MailTransferEnvelope: in.MailTransferEnvelope, Workspace: "main", SourceClientID: "mail", TargetClientID: "portal", CheckedAt: time.Now().UTC()})
	})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	s.oidc = &OIDC{config: Config{Issuer: server.URL, AccountSchema: "llng-account/v1"}, client: server.Client()}
	s.config.ServiceAPIURL = server.URL
	s.config.ServiceAPITokenFile = filepath.Join(t.TempDir(), "token")
	if e := os.WriteFile(s.config.ServiceAPITokenFile, []byte("component-only-service-token"), 0600); e != nil {
		t.Fatal(e)
	}
	journal, e := openTransferJournal(f.root)
	if e != nil {
		t.Fatal(e)
	}
	s.transfers = newPortalTransferCoordinator(journal)
	t.Cleanup(func() { s.transfers.journal.close() })
	intent := cloneTransferRecord(bound)
	intent.Revision, intent.Phase, intent.Step, intent.Result, intent.Preparation, intent.Review = 1, "intent", "", "", nil, nil
	started := cloneTransferRecord(intent)
	started.Revision, started.Phase, started.Step = 2, "prepare-started", "prepare"
	f.record = cloneTransferRecord(bound)
	f.record.Review = nil
	for i, r := range []transferJournalRecord{intent, started, f.record} {
		if e = journal.append(uint64(i), r); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.bindTransferSession(f.record, v, false); e != nil {
		t.Fatal(e)
	}
	return f
}
func (f *transferReviewFixture) authority() portalTransferSession {
	f.s.transfers.mu.Lock()
	defer f.s.transfers.mu.Unlock()
	return f.s.transfers.authority[f.record.ID]
}
func (f *transferReviewFixture) current() transferJournalRecord {
	f.t.Helper()
	r, e := f.s.transfers.journal.read(f.record.ID)
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func (f *transferReviewFixture) peer(action string, review directorymail.TransferReview) *httptest.ResponseRecorder {
	f.t.Helper()
	now := time.Now().UTC()
	raw, _ := json.Marshal(directorymail.TransferPeerRequest{Schema: "anas.mail-address-transfer-peer/v1", PreparationID: f.record.ID, Actor: f.record.Actor, ActorGUID: f.record.ActorGUID, AuthorizationID: f.authority().ID, MailCheckedAt: now, MailExpiresAt: now.Add(time.Minute), Review: &review})
	r := httptest.NewRequest("POST", "https://portal.example/internal/mail-address-transfer/"+action, strings.NewReader(string(raw)))
	r.SetPathValue("action", action)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-ANAS-Mail-Transfer-Ticket", "mat1-"+strings.Repeat("a", 64))
	w := httptest.NewRecorder()
	f.s.mailTransferPeer(transferReviewWriter{w}, r)
	return w
}
func (f *transferReviewFixture) browser(version uint64, confirmed bool) *httptest.ResponseRecorder {
	f.t.Helper()
	raw, _ := json.Marshal(map[string]any{"version": version, "confirmed": confirmed})
	r := httptest.NewRequest("POST", "https://portal.example/api/mail-transfers/"+f.record.ID+"/authorize", strings.NewReader(string(raw)))
	r.SetPathValue("id", f.record.ID)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://portal.example")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("X-CSRF-Token", f.session.CSRF)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session.ID})
	w := httptest.NewRecorder()
	f.s.authorizeMailTransfer(transferReviewWriter{w}, r)
	return w
}
func (f *transferReviewFixture) want(w *httptest.ResponseRecorder, status int, code string) {
	f.t.Helper()
	if w.Code != status || code != "" && !strings.Contains(w.Body.String(), `"`+code+`"`) {
		f.t.Fatal("unexpected response", w.Code, w.Body.String())
	}
}

func TestPortalTransferReviewIsPublishedBeforeExplicitConfirmation(t *testing.T) {
	f := newTransferReviewFixture(t)
	initial := f.authority()
	f.want(f.browser(3, true), 409, "review_binding_required")
	f.want(f.peer("authorize", f.review), 409, "review_binding_required")
	if f.authority() != initial || f.current().Review != nil || f.current().Revision != 3 {
		t.Fatal("premature confirmation changed authority or published review")
	}
	f.want(f.peer("review", f.review), 200, "")
	if f.current().Revision != 4 || f.current().Review == nil || f.authority() != initial {
		t.Fatal("review was not durable or renewed/confirmed authority")
	}
	f.want(f.peer("authorize", f.review), 409, "review_confirmation_required")
	f.want(f.browser(3, true), 409, "operation_conflict")
	f.want(f.browser(4, false), 409, "review_confirmation_required")
	if f.authority() != initial {
		t.Fatal("stale page or renewal replaced authority")
	}
	f.want(f.browser(4, true), 200, "")
	confirmed := f.authority()
	if confirmed.ID == initial.ID || !f.s.transferReviewConfirmed(f.current(), confirmed.ID) {
		t.Fatal("explicit confirmation did not bind the published review")
	}
	f.want(f.peer("review", f.review), 200, "")
	f.want(f.peer("authorize", f.review), 200, "")
	changed := f.review
	changed.RemainingDefault = "different@example.test"
	f.want(f.peer("review", changed), 409, "operation_conflict")
	f.want(f.peer("authorize", changed), 409, "operation_conflict")
	if f.current().Revision != 4 || f.authority() != confirmed || f.directory.writes != 0 {
		t.Fatal("readback or conflict changed durable state")
	}
}

func TestPortalTransferReviewRenewsOnlyUnconfirmedAuthority(t *testing.T) {
	for _, mode := range []string{"expired", "restarted"} {
		t.Run(mode, func(t *testing.T) {
			f := newTransferReviewFixture(t)
			if mode == "expired" {
				a := f.authority()
				a.Expires = time.Now().Add(-time.Second)
				f.s.transfers.authority[f.record.ID] = a
			} else {
				f.s.transfers.journal.close()
				j, e := openTransferJournal(f.root)
				if e != nil {
					t.Fatal(e)
				}
				f.s.transfers = newPortalTransferCoordinator(j)
			}
			f.want(f.peer("review", f.review), map[string]int{"expired": 403, "restarted": 400}[mode], "")
			f.want(f.browser(3, false), 200, "")
			if a := f.authority(); a.ReviewSHA256 != "" || !a.Expires.After(time.Now()) || f.current().Revision != 3 {
				t.Fatal("renewal confirmed, changed state or stayed expired")
			}
			f.want(f.peer("review", f.review), 200, "")
			f.want(f.peer("authorize", f.review), 409, "review_confirmation_required")
			f.want(f.browser(4, true), 200, "")
			f.want(f.peer("authorize", f.review), 200, "")
		})
	}
}

func TestPortalTransferReviewRejectsUnboundRequests(t *testing.T) {
	for _, mode := range []string{"wrong-ticket-action", "changed-preparation", "person-revoked", "bad-csrf"} {
		t.Run(mode, func(t *testing.T) {
			f := newTransferReviewFixture(t)
			before := f.authority()
			review := f.review
			switch mode {
			case "wrong-ticket-action":
				f.action = "authorize"
				f.want(f.peer("review", review), 403, "machine_binding_unconfirmed")
			case "changed-preparation":
				review.Preparation.ToMailboxVersion = portalTransferTestID(t)
				f.want(f.peer("review", review), 409, "operation_conflict")
			case "person-revoked":
				p := f.directory.people[f.record.Actor]
				p.Groups = nil
				f.directory.people[f.record.Actor] = p
				f.want(f.peer("review", review), 403, "current_creation_authority_required")
				f.want(f.browser(3, false), 403, "access_denied")
			case "bad-csrf":
				f.session.CSRF = "forged"
				f.want(f.browser(3, false), 403, "access_denied")
			}
			if f.current().Review != nil || f.current().Revision != 3 || f.authority() != before || f.directory.writes != 0 {
				t.Fatal("rejected request changed state")
			}
		})
	}
}

func TestPortalTransferReviewConcurrentAndStartedEffects(t *testing.T) {
	f := newTransferReviewFixture(t)
	stale := f.current()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, e := f.s.bindTransferReview(stale, f.review)
			if e == nil && (got.Revision != 4 || got.Review == nil || *got.Review != f.review) {
				e = errTransferReviewConflict
			}
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal("identical concurrent review was not a readback", e)
		}
	}
	changed := f.review
	changed.RemainingDefault = "different@example.test"
	if _, e := f.s.bindTransferReview(stale, changed); e != errTransferReviewConflict || f.current().Revision != 4 {
		t.Fatal("stale different review replaced the winner", e)
	}
	for _, phase := range []string{"create-started", "unknown", "person-observed", "complete"} {
		started := f.current()
		started.Phase = phase
		if _, e := f.s.bindTransferReview(started, f.review); e != errTransferReviewConflict {
			t.Fatal("review accepted after effects started", phase)
		}
	}
	broken := f.current()
	broken.Review = nil
	f.s.transfers.journal.broken = true
	if _, e := f.s.bindTransferReview(broken, f.review); e != errTransferJournal {
		t.Fatal("uncertain journal write reported success", e)
	}
}

func TestPortalTransferInspectReportsRefusedPreparation(t *testing.T) {
	f := newTransferReviewFixture(t)
	intent := portalTransferRecordFixture(t)
	intent.Actor, intent.ActorGUID, intent.PortalConfigVersion = f.record.Actor, f.record.ActorGUID, f.record.PortalConfigVersion
	started := cloneTransferRecord(intent)
	started.Revision, started.Phase, started.Step = 2, "prepare-started", "prepare"
	refused := cloneTransferRecord(started)
	refused.Revision, refused.Phase, refused.Result = 3, "unknown", "conflict"
	for i, r := range []transferJournalRecord{intent, started, refused} {
		if e := f.s.transfers.journal.append(uint64(i), r); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC()
	raw, _ := json.Marshal(directorymail.TransferPeerRequest{Schema: "anas.mail-address-transfer-peer/v1", PreparationID: refused.ID, Actor: refused.Actor, ActorGUID: refused.ActorGUID, MailCheckedAt: now, MailExpiresAt: now.Add(time.Minute)})
	r := httptest.NewRequest("POST", "https://portal.example/internal/mail-address-transfer/inspect", strings.NewReader(string(raw)))
	r.SetPathValue("action", "inspect")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-ANAS-Mail-Transfer-Ticket", "mat1-"+strings.Repeat("a", 64))
	w := httptest.NewRecorder()
	f.s.mailTransferPeer(transferReviewWriter{w}, r)
	f.want(w, 409, "preparation_refused")
}
