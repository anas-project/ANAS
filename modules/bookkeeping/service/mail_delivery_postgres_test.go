// TEST_CASES: MAILACCESS-T-016
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Actual receiver, durable ledger and recovery worker with a TLS Provider
// protocol fixture. Native DMS/Provider and real IAM have separate acceptance.
func TestPostgresSignedReceiverPersistsAndRecoversOriginals(t *testing.T) {
	path := os.Getenv("BOOKKEEPING_TEST_CONFIG")
	if path == "" {
		t.Skip("explicit disposable PostgreSQL configuration required")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private fixture required")
	}
	var config struct {
		DatabaseURL string `json:"database_url"`
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &config) != nil {
		t.Fatal("fixture unavailable")
	}
	parsed, err := pgx.ParseConfig(config.DatabaseURL)
	if err != nil || !strings.HasPrefix(parsed.Database, "bookkeeping_test_") {
		t.Fatal("disposable bookkeeping database required")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, config.DatabaseURL)
	if err != nil {
		t.Fatal("test database unavailable")
	}
	defer admin.Close(context.Background())
	schema := "bk_receiver_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(config.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	q := dsn.Query()
	q.Set("search_path", schema)
	dsn.RawQuery = q.Encode()
	data, err := ledger.Open(ctx, dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		data.Close()
		_, err := admin.Exec(context.Background(), "SELECT lo_unlink(content_oid) FROM "+pgx.Identifier{schema, "bk_mail_source"}.Sanitize())
		if err != nil {
			t.Error(err)
		}
		if _, err = admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	e := receiverEvent()
	e.EventID = uuid.NewString()
	e.MessageID = uuid.NewString()
	e.OwnerAnchor = uuid.NewString()
	token, user, err := data.CreateSession(ctx, ledger.Authentication{Issuer: "https://iam.receiver.test", Subject: e.OwnerAnchor, SID: uuid.NewString(), IssuedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	binding := ledger.MailBinding{ProviderID: e.ProviderID, ApplicationID: e.ApplicationID, IdentityDomain: e.IdentityDomain, OwnerAnchor: e.OwnerAnchor}
	state, err := data.BeginMailFlow(ctx, token, binding)
	if err != nil {
		t.Fatal(err)
	}
	if err = data.CompleteMailFlow(ctx, token, state, binding); err != nil {
		t.Fatal(err)
	}
	second := e
	second.EventID = uuid.NewString()
	second.MessageID = uuid.NewString()
	second.Sequence = 2
	stranger := e
	stranger.EventID = uuid.NewString()
	stranger.MessageID = uuid.NewString()
	stranger.OwnerAnchor = uuid.NewString()
	stranger.Sequence = 3
	otherToken, otherUser, err := data.CreateSession(ctx, ledger.Authentication{Issuer: user.Issuer, Subject: stranger.OwnerAnchor, SID: uuid.NewString(), IssuedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	content := append([]byte("From: sender@example.test\r\nContent-Type: application/octet-stream\r\n\r\n"), bytes.Repeat([]byte("abcd"), (21<<20)/4)...)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var denied atomic.Bool
	var truncated atomic.Bool
	var ready atomic.Bool
	ready.Store(true)
	events := map[string]access.Event{}
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app, secret, ok := r.BasicAuth()
		if r.URL.Path != "/api/mail/v1/discovery" && (!ok || app != e.ApplicationID || secret != "mwa_"+strings.Repeat("a", 64)) {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		path := strings.TrimPrefix(r.URL.Path, "/api/mail/v1")
		switch path {
		case "/discovery":
			json.NewEncoder(w).Encode(map[string]any{"api_version": "anas.mail/v1", "event_version": access.Version, "contract": "mail_access", "provider_id": e.ProviderID, "identity_domain": e.IdentityDomain, "base_url": "https://" + r.Host + "/api/mail/v1", "configuration_url": "https://" + r.Host + "/mail-access/settings", "capabilities": map[string]bool{"identity_binding": true, "subscription_configuration": true, "content": ready.Load(), "webhooks": true, "pagination": true}, "configuration_interfaces": []string{"message_content", "attachments", "raw_mime", "pagination"}})
			return
		case "/application/signing-keys":
			json.NewEncoder(w).Encode(map[string]any{"provider_id": e.ProviderID, "application_id": e.ApplicationID, "keys": map[string]string{access.KeyID(public): base64.RawURLEncoding.EncodeToString(public)}})
			return
		case "/application/subscriptions":
			json.NewEncoder(w).Encode(map[string]any{"subscriptions": []map[string]any{{"id": e.SubscriptionID, "provider_id": e.ProviderID, "application_id": e.ApplicationID, "identity_domain": e.IdentityDomain, "owner_anchor": e.OwnerAnchor, "version": int64(1), "revoked": false}}})
			return
		case "/subscriptions/" + e.SubscriptionID + "/messages":
			json.NewEncoder(w).Encode(map[string]any{"provider_id": e.ProviderID, "application_id": e.ApplicationID, "identity_domain": e.IdentityDomain, "owner_anchor": e.OwnerAnchor, "subscription_id": e.SubscriptionID, "authorization_version": int64(1), "items": []access.Event{events[second.EventID]}, "resume_cursor": "resume-2", "through_sequence": int64(2), "complete": true, "backfill_status": "complete"})
			return
		}
		for id, event := range events {
			base := strings.TrimPrefix(access.EventPath(event.SubscriptionID, id), "/api/mail/v1")
			if path == base+"/status" {
				if denied.Load() {
					w.WriteHeader(403)
				} else {
					json.NewEncoder(w).Encode(event)
				}
				return
			}
			if path == base+"/source" {
				json.NewEncoder(w).Encode(map[string]string{"provider_id": event.ProviderID, "message_id": event.MessageID, "mailbox_id": event.MailboxID, "mailbox_address": "box@example.test"})
				return
			}
			if path == base+"/raw" {
				if denied.Load() {
					w.WriteHeader(403)
					return
				}
				w.Header().Set("Content-Type", "message/rfc822")
				if truncated.Load() {
					w.Header().Set("Content-Length", strconv.Itoa(len(content)+1000))
				}
				w.Write(content)
				return
			}
		}
		w.WriteHeader(404)
	}))
	defer provider.Close()
	for _, event := range []access.Event{e, second, stranger} {
		event.RawURL = provider.URL + access.EventPath(event.SubscriptionID, event.EventID) + "/raw"
		events[event.EventID] = event
	}
	h := newHandler(Config{URL: "https://bookkeeping.example", ANAS: true, Issuer: user.Issuer, MaxOriginalBytes: 32 << 20, MailAccess: &MailAccessConfig{BaseURL: provider.URL + "/api/mail/v1", ApplicationID: e.ApplicationID, ApplicationSecret: "mwa_" + strings.Repeat("a", 64), IdentityDomain: e.IdentityDomain}}, data, nil).(*handler)
	h.mailClient = provider.Client()
	server := httptest.NewTLSServer(h)
	defer server.Close()
	h.config.URL = server.URL
	u, _ := url.Parse(server.URL)
	h.host = u.Host
	send := func(event access.Event) int {
		t.Helper()
		raw, _ := json.Marshal(events[event.EventID])
		r, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/mail/webhook", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		if err := access.Sign(r.Header, h.config.URL+"/api/mail/webhook", uuid.NewString(), time.Now(), private, raw); err != nil {
			t.Fatal(err)
		}
		response, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	ready.Store(false)
	if status := send(e); status != 503 {
		t.Fatal("missing required capability accepted", status)
	}
	ready.Store(true)
	if status := send(e); status != 202 {
		t.Fatal("signed durable receipt", status)
	}
	if status := send(e); status != 202 {
		t.Fatal("duplicate delivery", status)
	}
	receipts, err := data.MailReceipts(ctx, user.LedgerID)
	if err != nil || len(receipts) != 1 || receipts[0].Status != "pending" {
		t.Fatal("ACK did not preserve pending fetch", err)
	}
	job, err := data.ClaimMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	truncated.Store(true)
	h.saveReceivedMail(ctx, data, job)
	if saved, err := data.MailSourceExists(ctx, user.LedgerID, e.ProviderID, e.MessageID); err != nil || saved {
		t.Fatal("truncated HTTP original committed as saved", err)
	}
	truncated.Store(false)
	if err = data.RetryMail(ctx, user.LedgerID, e.ProviderID, e.EventID); err != nil {
		t.Fatal(err)
	}
	job, err = data.ClaimMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h.saveReceivedMail(ctx, data, job)
	original, meta, err := data.OpenMailSource(ctx, user.LedgerID, e.ProviderID, e.MessageID)
	if err != nil {
		t.Fatal("saved source unavailable", err)
	}
	hash := sha256.New()
	n, err := io.Copy(hash, original)
	original.Close()
	expected := sha256.Sum256(content)
	if err != nil || n != int64(len(content)) || meta.SHA256 != hex.EncodeToString(expected[:]) || meta.SHA256 != hex.EncodeToString(hash.Sum(nil)) {
		t.Fatal("saved original incomplete", err)
	}
	// Provider authorization/retention is independent of an already saved
	// business original, which is still protected by the local owner session.
	denied.Store(true)
	download := func(sessionToken string) (int, []byte) {
		t.Helper()
		request, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/mail/received/"+e.ProviderID+"/"+e.MessageID+"/raw", nil)
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: sessionToken})
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, raw
	}
	status, copy := download(token)
	if status != 200 || !bytes.Equal(copy, content) {
		t.Fatal("saved business copy depended on Provider permission", status)
	}
	if status, _ := download(otherToken); status == 200 {
		t.Fatal("another local user downloaded the saved copy")
	}
	denied.Store(false)
	if status := send(stranger); status == 202 {
		t.Fatal("unmapped local user received mail")
	}
	if items, err := data.MailReceipts(ctx, otherUser.LedgerID); err != nil || len(items) != 0 {
		t.Fatal("cross-user data created", err)
	}
	// No webhook for the second event: the real consumer commits its page cursor
	// with a pending receipt and then obeys current authorization before fetching.
	h.pollMailPages(ctx, data)
	cursor, through, err := data.MailProgress(ctx, binding, e.SubscriptionID, 1)
	if err != nil || cursor != "resume-2" || through != 2 {
		t.Fatal("missed webhook recovery cursor", err)
	}
	denied.Store(true)
	job, err = data.ClaimMail(ctx)
	if err != nil || job.Event.EventID != second.EventID {
		t.Fatal("missing pending recovery", err)
	}
	h.saveReceivedMail(ctx, data, job)
	if saved, err := data.MailSourceExists(ctx, user.LedgerID, e.ProviderID, second.MessageID); err != nil || saved {
		t.Fatal("denied source imported", err)
	}
	denied.Store(false)
	if _, err = data.ClaimMail(ctx); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatal("authoritative denial automatically revived", err)
	}
	if err = data.RetryMail(ctx, user.LedgerID, e.ProviderID, second.EventID); err != nil {
		t.Fatal(err)
	}
	job, err = data.ClaimMail(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h.saveReceivedMail(ctx, data, job)
	if saved, err := data.MailSourceExists(ctx, user.LedgerID, e.ProviderID, second.MessageID); err != nil || !saved {
		t.Fatal("explicit authorized recovery did not save", err)
	}
	receipts, err = data.MailReceipts(ctx, user.LedgerID)
	if err != nil || len(receipts) != 2 {
		t.Fatal(err)
	}
	for _, r := range receipts {
		if r.Status != "saved" {
			t.Fatal("pending material not saved", r.Status)
		}
	}
}
