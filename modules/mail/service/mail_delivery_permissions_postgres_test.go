// TEST_CASES: MAILACCESS-T-023
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/google/uuid"
)

// Real PG, snapshot bytes and HTTPS handlers. Directory facts are controlled;
// this does not replace the native AD mutation and outage acceptance.
func TestPostgreSQLDeliveryHTTPConsentAndTransientDirectory(t *testing.T) {
	data := store.Store{DB: loginTestDatabase(t)}
	ctx := t.Context()
	owner, box, version := uuid.NewString(), uuid.NewString(), uuid.NewString()
	address := "permission-" + box + "@example.test"
	alias := "alias-" + address
	resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: address, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{{Address: address, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"}, {Address: alias, Kind: "alias", State: "active", Version: version, OperationID: version, OperationState: "complete"}}}
	projection, err := data.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = data.ConfirmMailbox(ctx, box, projection.Revision, projection.Fingerprint); err != nil {
		t.Fatal(err)
	}
	_, cookie, err := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: fixtureIssuer, SID: uuid.NewString(), AuthenticatedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := data.MailboxForSession(ctx, cookie, box)
	if err != nil {
		t.Fatal(err)
	}
	domain := "ldap-dn:dc=example,dc=test"
	app, err := data.RegisterWebhookApplication(ctx, store.WebhookDeclaration{InstanceKey: "http-permission/" + box, DisplayName: "Receiver", IdentityDomain: domain, WebhookURI: "https://receiver.example.test/hooks/mail", ConfigurationEntryURI: "https://receiver.example.test/settings/mail", EventVersion: access.Version, DeliveryModes: []string{"notification", "body"}, Interfaces: []string{"message_content", "raw_mime", "attachments", "pagination"}, SupportsHistory: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{`SELECT lo_unlink(content_oid) FROM mail.access_snapshot WHERE application_id=$1 AND content_oid IS NOT NULL`, `DELETE FROM mail.access_snapshot WHERE application_id=$1`, `DELETE FROM mail.access_scan_gap WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`, `DELETE FROM mail.access_scan WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`, `DELETE FROM mail.access_event WHERE subscription_id IN(SELECT id FROM mail.webhook_subscription WHERE application_id=$1)`, `DELETE FROM mail.webhook_subscription WHERE application_id=$1`, `DELETE FROM mail.webhook_binding WHERE application_id=$1`, `DELETE FROM mail.webhook_link WHERE application_id=$1`, `DELETE FROM mail.webhook_application WHERE id=$1`} {
			if _, err := data.DB.ExecContext(context.Background(), q, app.Application.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := data.DB.ExecContext(context.Background(), `DELETE FROM mail.access_message WHERE mailbox_id=$1`, box); err != nil {
			t.Error(err)
		}
	})
	link, err := data.CreateWebhookLink(ctx, app.Application.ID, app.Secret, domain, owner, strings.Repeat("s", 43))
	if err != nil {
		t.Fatal(err)
	}
	request := store.SaveWebhookSubscription{ApplicationID: app.Application.ID, MailboxID: box, Boundary: json.RawMessage(`{"at":"2020-01-01T00:00:00Z","existing_guids":[]}`), Configuration: store.WebhookConfiguration{DeliveryMode: "notification", Interfaces: []string{"raw_mime", "pagination"}, AddressScope: "mailbox", History: "all"}}
	subscription, _, err := data.SaveWebhookSubscription(ctx, grant, domain, link.Request, request)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := data.DeliveryScope(ctx, app.Application.ID, subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("From: sender@example.test\r\nTo: " + address + "\r\nSubject: scoped original\r\n\r\ncomplete saved bytes\r\n")
	digest := sha256.Sum256(raw)
	message, err := data.ObserveDeliveryMessage(ctx, box, time.Now(), store.MessageFacts{GUID: strings.ReplaceAll(uuid.NewString(), "-", ""), AddressFactsKnown: true, Addresses: []string{address}, SourceSHA256: hex.EncodeToString(digest[:])})
	if err != nil {
		t.Fatal(err)
	}
	event, err := data.EnsureDeliveryEvent(ctx, scope, message)
	if err != nil {
		t.Fatal(err)
	}
	if err = data.StoreDeliverySnapshot(ctx, app.Application.ID, message.ID, bytes.NewReader(raw), access.DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	directory := &protocolHTTPDirectory{resource: resource}
	h, err := newLoginHandler("https://mail.example.test", fixtureIssuer, data, &httpIAM{}, directory)
	if err != nil {
		t.Fatal(err)
	}
	h.protocol = &protocolBinding{store: data, directory: directory}
	h.mailIdentityDomain = domain
	delivery, err := newMailDelivery(h, data, &tls.Config{MinVersion: tls.VersionTLS12}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.delivery = delivery
	server := httptest.NewTLSServer(h)
	defer server.Close()
	h.origin, _ = url.Parse(server.URL)
	client := server.Client()
	defer client.CloseIdleConnections()
	base := "/api/mail/v1/subscriptions/" + subscription.ID
	get := func(path string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest("GET", server.URL+path, nil)
		req.SetBasicAuth(app.Application.ID, app.Secret)
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, body
	}
	eventPath := base + "/events/" + event.ID
	if code, body := get(eventPath + "/raw"); code != 200 || !bytes.Equal(body, raw) {
		t.Fatal("positive original retrieval", code)
	}
	update := func() {
		t.Helper()
		request.ID = subscription.ID
		request.Version = subscription.Version
		var err error
		subscription, _, err = data.SaveWebhookSubscription(ctx, grant, domain, "", request)
		if err != nil {
			t.Fatal(err)
		}
	}
	request.Configuration.DeliveryMode = "body"
	request.Configuration.Interfaces = []string{"raw_mime", "message_content", "attachments", "pagination"}
	update()
	if code, _ := get(eventPath + "/body"); code != 403 {
		t.Fatal("old event gained a new body permission", code)
	}
	if code, body := get(eventPath + "/status"); code != 200 || !bytes.Contains(body, []byte(`"mode":"notification"`)) {
		t.Fatal("old notification expanded to body push", code)
	}
	request.Configuration.AddressScope = "addresses"
	request.Configuration.Addresses = []string{alias}
	update()
	if code, _ := get(eventPath + "/raw"); code != 403 {
		t.Fatal("narrowed address still retrieved queued event", code)
	}
	code, body := get(base + "/messages")
	var page struct {
		Items []json.RawMessage `json:"items"`
	}
	if code != 200 || json.Unmarshal(body, &page) != nil || len(page.Items) != 0 {
		t.Fatal("page exposed excluded event", code)
	}
	request.Configuration.AddressScope = "mailbox"
	request.Configuration.Addresses = nil
	update()
	if code, body := get(eventPath + "/raw"); code != 200 || !bytes.Equal(body, raw) {
		t.Fatal("fresh consent lost permitted original", code)
	}
	directory.err = identity.ErrDirectoryUnavailable
	if code, _ := get(eventPath + "/raw"); code != 503 {
		t.Fatal("directory outage did not fail closed", code)
	}
	directory.err = nil
	if code, body := get(eventPath + "/raw"); code != 200 || !bytes.Equal(body, raw) {
		t.Fatal("temporary outage permanently revoked consent", code)
	}
	directory.resource.State = "disabled"
	if code, _ := get(eventPath + "/raw"); code != 403 {
		t.Fatal("disabled mailbox still accessible", code)
	}
	directory.resource.State = "active"
	if code, _ := get(eventPath + "/raw"); code != 403 {
		t.Fatal("mailbox re-enable revived old consent", code)
	}
}
