// TEST_CASES: MAILMOD-T-116
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/appcatalog"
	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

type transferAuthorityDirectory struct {
	*fakeDirectory
	calls int
	hook  func()
}

func (d *transferAuthorityDirectory) TransferPerson(ctx context.Context, actor string) (Person, error) {
	d.calls++
	if d.hook != nil {
		d.hook()
	}
	if ctx.Err() != nil {
		return Person{}, ctx.Err()
	}
	return d.Person(actor)
}
func (d *transferAuthorityDirectory) Create(NewAccount, string, []byte, string) string {
	d.writes++
	return "denied"
}
func (d *transferAuthorityDirectory) PrepareTransferAccount(context.Context, transferJournalRecord, func() error) (directorymail.PrimaryRegistration, error) {
	d.writes++
	return directorymail.PrimaryRegistration{}, errDenied
}
func (d *transferAuthorityDirectory) ObserveTransferAccount(context.Context, transferJournalRecord, *directorymail.TransferRecord) (transferDirectoryObservation, error) {
	return transferDirectoryObservation{}, errDenied
}
func (d *transferAuthorityDirectory) ApplyTransferCreation(context.Context, transferJournalRecord, directorymail.TransferRecord, string, func() error) (transferDirectoryObservation, error) {
	d.writes++
	return transferDirectoryObservation{}, errDenied
}
func transferAuthorityServerFixture(t *testing.T) (*Server, *transferAuthorityDirectory, transferJournalRecord, Session) {
	t.Helper()
	record := portalTransferPreparedFixture(t, portalTransferRecordFixture(t))
	group := portalTransferTestID(t)
	p := Person{Anchor: record.Actor, GUID: record.ActorGUID, PasswordStateKnown: true, Groups: []Group{{Anchor: "actual-admin", GUID: group}}}
	d := &transferAuthorityDirectory{fakeDirectory: &fakeDirectory{people: map[string]Person{p.Anchor: p}}}
	c := Config{Administration: true, AdminGroup: "actual-admin", AdminGroupGUID: group, RecentWindow: 5 * time.Minute, MailDomain: "example.test", UPNSuffix: "example.test", CreateBindDN: "CN=private-create", CreateBindPassword: "component-only", Mail: &MailDirectoryConfig{}, ServiceAPIURL: "https://core.example.test", ServiceAPIWorkspace: "main", ServiceAPITokenFile: "unused"}
	s := &Server{config: c, directory: d, store: newStore(), digest: record.PortalConfigVersion, transfers: newPortalTransferCoordinator(&transferJournal{})}
	v := Session{ID: "original-private-session", DirectoryGUID: record.ActorGUID, Authentication: Authentication{Subject: record.Actor, AccessToken: "component-iam-token", AuthTime: time.Now()}, Expires: time.Now().Add(time.Hour)}
	s.store.add(v)
	return s, d, record, v
}
func TestPortalTransferCurrentAuthorityUsesIAMAndExactDirectoryPerson(t *testing.T) {
	for _, mode := range []string{"current", "iam-disabled", "iam-other-subject", "directory-admin-removed", "directory-other-guid", "directory-disabled", "session-closed-during-IAM", "session-changed-during-directory", "old-authentication", "no-create-permission"} {
		t.Run(mode, func(t *testing.T) {
			s, d, r, v := transferAuthorityServerFixture(t)
			calls := 0
			iam := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				calls++
				if q.Method != "GET" || q.Header.Get("Authorization") != "Bearer "+v.AccessToken || q.Header.Get("Cookie") != "" {
					t.Error("IAM current-read contract changed")
				}
				if mode == "session-closed-during-IAM" {
					s.store.delete(v.ID)
				}
				subject := r.Actor
				if mode == "iam-other-subject" {
					subject = portalTransferTestID(t)
				}
				switch q.URL.Path {
				case "/oauth2/userinfo":
					json.NewEncoder(w).Encode(map[string]any{"sub": subject})
				case "/anas-account":
					json.NewEncoder(w).Encode(map[string]any{"schema": "llng-account/v1", "subject": subject, "name": "current-person", "enabled": mode != "iam-disabled", "groups": []string{"Administrators"}, "applications": []any{}})
				default:
					t.Error("unexpected IAM endpoint")
					w.WriteHeader(404)
				}
			}))
			defer iam.Close()
			s.oidc = &OIDC{config: Config{Issuer: iam.URL, AccountSchema: "llng-account/v1"}, client: iam.Client()}
			p := d.people[r.Actor]
			switch mode {
			case "directory-admin-removed":
				p.Groups = nil
			case "directory-other-guid":
				p.GUID = portalTransferTestID(t)
			case "directory-disabled":
				p.Disabled = true
			case "session-changed-during-directory":
				d.hook = func() { changed := v; changed.LoginGeneration = "new-authentication-generation"; s.store.add(changed) }
			case "old-authentication":
				v.AuthTime = time.Now().Add(-10 * time.Minute)
				s.store.add(v)
			case "no-create-permission":
				s.config.CreateBindDN = ""
			}
			d.people[r.Actor] = p
			_, e := s.transferSessionAuthority(t.Context(), v.ID, r.Actor, r.ActorGUID)
			if (e == nil) != (mode == "current") {
				t.Fatal("current personnel permission incorrectly accepted", mode)
			}
			if mode == "current" && (calls != 2 || d.calls != 1) {
				t.Fatal("actual IAM/directory current checks missing")
			}
			if (mode == "old-authentication" || mode == "no-create-permission") && calls != 0 {
				t.Fatal("invalid original authority made external reads")
			}
			if d.writes != 0 {
				t.Fatal("authority check wrote directory")
			}
		})
	}
}
func TestPortalTransferReverseCallbackConfinesTicketsAndOriginalExpiry(t *testing.T) {
	for _, mode := range []string{"exact", "redirect-core", "redirect-mail", "wrong-effect", "expired-proof", "extended-proof", "consent-replaced", "foreign-catalog", "hidden-catalog"} {
		t.Run(mode, func(t *testing.T) {
			s, _, record, v := transferAuthorityServerFixture(t)
			if e := s.bindTransferSession(record, v, true); e != nil {
				t.Fatal(e)
			}
			binding := s.transfers.authority[record.ID]
			request := directorymail.TransferPeerRequest{Schema: "anas.mail-address-transfer-peer/v1", PreparationID: record.ID, Actor: record.Actor, ActorGUID: record.ActorGUID, MailCheckedAt: time.Now().UTC(), MailExpiresAt: binding.Expires, AuthorizationID: binding.ID, EffectID: portalTransferTestID(t), Step: "create", Review: record.Review}
			coreCalls, mailCalls := 0, 0
			token := "component-only-service-token"
			ticket := "mat1-" + strings.Repeat("d", 64)
			var issued serviceauth.MailTransferEnvelope
			core := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				coreCalls++
				if q.Method != "POST" || q.Header.Get("Authorization") != "Bearer "+token || q.Header.Get("Cookie") != "" || q.Header.Get("X-ANAS-Mail-Transfer-Ticket") != "" || q.Header.Get("Origin") != "" {
					t.Error("Core machine token transport changed")
				}
				if !strings.HasSuffix(q.URL.Path, "/applications/mail/mail-address-transfer-authority-ticket") {
					t.Error("wrong Core purpose")
				}
				raw, _ := io.ReadAll(q.Body)
				if directorymail.CanonicalTransferJSON(raw, &issued) != nil || issued.Action != "authority" || issued.Source != "user_portal" || issued.Target != "mail" {
					t.Error("wrong exact reverse envelope")
				}
				if mode == "redirect-core" {
					w.Header().Set("Location", "https://foreign.invalid")
					w.WriteHeader(302)
					return
				}
				until, _ := time.Parse(time.RFC3339Nano, issued.NotAfter)
				expires := time.Now().UTC().Add(15 * time.Second)
				if until.Before(expires) {
					expires = until
				}
				json.NewEncoder(w).Encode(serviceauth.MailTransferTicketResult{Schema: "anas.mail-address-transfer-ticket/v1", Workspace: "main", MailTransferEnvelope: issued, Ticket: ticket, IssuedAt: time.Now().UTC(), ExpiresAt: expires})
			}))
			defer core.Close()
			mail := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				mailCalls++
				if q.Method != "POST" || q.URL.Path != "/internal/mail-address-transfer-authority" || q.Header.Get("Authorization") != "" || q.Header.Get("Cookie") != "" || q.Header.Get("Origin") != "" || q.Header.Get("X-ANAS-Mail-Transfer-Ticket") != ticket {
					t.Error("machine or personnel token crossed to peer")
				}
				raw, _ := io.ReadAll(q.Body)
				sum := sha256.Sum256(raw)
				var input directorymail.TransferAuthorityRequest
				if hex.EncodeToString(sum[:]) != issued.BodySHA256 || directorymail.CanonicalTransferJSON(raw, &input) != nil || input.ExpiresAt.After(binding.Expires) || input.EffectID != request.EffectID {
					t.Error("callback lost exact operation/body/expiry")
				}
				if mode == "redirect-mail" {
					w.Header().Set("Location", "https://foreign.invalid")
					w.WriteHeader(302)
					return
				}
				now := time.Now().UTC()
				proof := directorymail.TransferAuthorityResult{Schema: "anas.mail-address-transfer-authority/v1", OperationID: input.OperationID, EffectID: input.EffectID, Step: input.Step, ActorGUID: input.ActorGUID, ReviewSHA256: input.ReviewSHA256, CheckedAt: now, ExpiresAt: now.Add(5 * time.Second)}
				switch mode {
				case "wrong-effect":
					proof.EffectID = portalTransferTestID(t)
				case "expired-proof":
					proof.CheckedAt = now.Add(-10 * time.Second)
					proof.ExpiresAt = now.Add(-5 * time.Second)
				case "extended-proof":
					proof.ExpiresAt = now.Add(time.Minute)
				case "consent-replaced":
					_ = s.bindTransferSession(record, v, true)
				}
				json.NewEncoder(w).Encode(proof)
			}))
			defer mail.Close()
			path := t.TempDir() + "/service-token"
			if e := os.WriteFile(path, []byte(token), 0600); e != nil {
				t.Fatal(e)
			}
			s.config.ServiceAPIURL = core.URL
			s.config.ServiceAPITokenFile = path
			roots := x509.NewCertPool()
			roots.AddCert(core.Certificate())
			roots.AddCert(mail.Certificate())
			jar, _ := cookiejar.New(nil)
			for _, origin := range []string{core.URL, mail.URL} {
				u, _ := url.Parse(origin)
				jar.SetCookies(u, []*http.Cookie{{Name: "private-browser-cookie", Value: "never-send"}})
			}
			s.oidc = &OIDC{client: &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, Jar: jar, Timeout: 10 * time.Second}}
			app := appcatalog.Application{}
			app.Name = "mail"
			app.URL = mail.URL
			app.Enabled = true
			app.Kind = "user"
			app.Source.Kind = "module"
			app.Source.Module = "mail"
			app.Access.Mode = "iam"
			app.Access.Client = "mail"
			if mode == "foreign-catalog" {
				app.Source.Module = "other"
			}
			if mode == "hidden-catalog" {
				app.Hidden = true
			}
			s.catalog.Applications = []appcatalog.Application{app}
			e := s.checkCurrentMailTransferAuthority(t.Context(), record, request)
			if (e == nil) != (mode == "exact") {
				t.Fatal("reverse callback accepted an unbound or expired authority", mode)
			}
			if mode == "exact" && (coreCalls != 1 || mailCalls != 1) {
				t.Fatal("fixed two-hop current authority missing")
			}
			if mode == "redirect-core" && mailCalls != 0 {
				t.Fatal("redirect triggered peer callback")
			}
			if (mode == "foreign-catalog" || mode == "hidden-catalog") && coreCalls != 0 {
				t.Fatal("invalid peer origin reached Core")
			}
		})
	}
}
