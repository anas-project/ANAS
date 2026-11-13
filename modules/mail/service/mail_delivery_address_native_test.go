// TEST_CASES: MAILACCESS-T-015 MAILMOD-T-007
package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/google/uuid"
)

// Actual Go native proof -> native GUID -> PostgreSQL scan -> address-scoped
// events, signed delivery and full raw retrieval. IAM/directory remain controlled
// facts here; this is not formal installation acceptance.
func TestPostgreSQLNativeAddressFiltering(t *testing.T) {
	if os.Getenv("MAIL_DELIVERY_NATIVE") != "1" {
		t.Skip("explicit disposable PostgreSQL/native DMS fixture required")
	}
	var native struct{ Token, CAFile string }
	raw, e := os.ReadFile(os.Getenv("MAIL_DMS_NATIVE_CONFIG"))
	if e != nil || json.Unmarshal(raw, &native) != nil {
		t.Fatal("native configuration unavailable")
	}
	roots := x509.NewCertPool()
	pem, e := os.ReadFile(native.CAFile)
	if e != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("native trust unavailable")
	}
	trust := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	client, e := dms.NewClient(dms.ClientConfig{URL: "https://mail.mailtest.invalid:9443", ServiceToken: native.Token}, trust)
	if e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	data := store.Store{DB: loginTestDatabase(t)}
	id, owner, version := uuid.NewString(), uuid.NewString(), uuid.NewString()
	address := "proof-" + id + "@example.test"
	alias := "alias-" + id + "@example.test"
	resource := identity.MailboxResource{ID: id, OwnerAnchor: owner, Kind: "primary", DefaultAddress: address, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{{Address: address, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"}, {Address: alias, Kind: "alias", State: "active", Version: version, OperationID: version, OperationState: "complete"}}}
	projection, e := data.StageMailbox(ctx, resource, "")
	if e != nil {
		t.Fatal(e)
	}
	for until := time.Now().Add(75 * time.Second); ; {
		if _, e = client.Apply(ctx, dms.ApplyRequest{Projection: projection}); e == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("actual native projection not applied", e)
		}
		time.Sleep(time.Second)
	}
	if _, e = data.ConfirmMailbox(ctx, id, projection.Revision, projection.Fingerprint); e != nil {
		t.Fatal(e)
	}
	_, cookie, e := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: fixtureIssuer, SID: uuid.NewString(), AuthenticatedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	grant, e := data.MailboxForSession(ctx, cookie, id)
	if e != nil {
		t.Fatal(e)
	}
	directory := &protocolHTTPDirectory{resource: resource}
	h, e := newLoginHandler("https://mail.example.test", fixtureIssuer, data, &httpIAM{}, directory)
	if e != nil {
		t.Fatal(e)
	}
	h.protocol = &protocolBinding{store: data, directory: directory}
	h.dms = client
	h.mailIdentityDomain = "ldap-dn:dc=example,dc=test"
	delivery, e := newMailDelivery(h, data, trust, nil)
	if e != nil {
		t.Fatal(e)
	}
	h.delivery = delivery
	provider := httptest.NewTLSServer(h)
	defer provider.Close()
	h.origin, _ = url.Parse(provider.URL)
	discovery, e := provider.Client().Get(provider.URL + "/api/mail/v1/discovery")
	if e != nil {
		t.Fatal(e)
	}
	var capabilities struct {
		Capabilities map[string]bool `json:"capabilities"`
	}
	e = json.NewDecoder(discovery.Body).Decode(&capabilities)
	discovery.Body.Close()
	if e != nil || discovery.StatusCode != 200 || !capabilities.Capabilities["address_filtering"] {
		t.Fatal("trusted address capability not published with backend", e)
	}

	original := "From: sender@example.test\r\nTo: " + alias + "\r\nSubject: trusted original\r\n\r\nComplete address proof content.\r\n"
	sum := sha256.Sum256([]byte(original))
	metadata := dms.IntakeMetadata{SourceID: uuid.NewString(), MessageID: uuid.NewString(), MailboxID: id, OwnerAnchor: owner, AcceptedAddress: address, ClaimVersion: version, SHA256: hex.EncodeToString(sum[:])}
	client.Intake(ctx, metadata, strings.NewReader(original))
	for until := time.Now().Add(45 * time.Second); ; {
		r, e := client.IntakeStatus(ctx, metadata.Key())
		if e == nil && r.State == "stored" {
			break
		}
		if time.Now().After(until) {
			t.Fatal("actual native proof did not complete", r.State, r.Check, e)
		}
		time.Sleep(100 * time.Millisecond)
	}
	// An ordinary append with plausible To and reserved headers has no private
	// proof. It must remain a visible gap, even when its To names the chosen scope.
	appendMail := exec.CommandContext(ctx, "/usr/bin/doveadm", "save", "-u", projection.Mailbox.ProtocolLogin+"@"+dms.ProtocolRealm, "-m", "INBOX")
	appendMail.Stdin = strings.NewReader("From: attacker@example.test\r\nTo: " + address + "\r\nX-ANAS-Ingress-Key: " + strings.Repeat("a", 64) + "\r\nSubject: forged facts\r\n\r\nUntrusted address claim.\r\n")
	if e = appendMail.Run(); e != nil {
		t.Fatal("untrusted native append fixture failed", e)
	}
	type captured struct {
		header http.Header
		raw    []byte
	}
	received := make(chan captured, 4)
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		received <- captured{r.Header.Clone(), raw}
		w.WriteHeader(202)
	}))
	defer receiver.Close()
	receiverRoots := roots.Clone()
	receiverRoots.AddCert(receiver.Certificate())
	delivery.http.Transport.(*http.Transport).TLSClientConfig.RootCAs = receiverRoots
	type binding struct {
		app   store.WebhookRegistration
		scope store.DeliveryScope
	}
	bindings := []binding{}
	for _, selected := range []string{address, alias} {
		declaration := store.WebhookDeclaration{InstanceKey: "native-address/" + uuid.NewString(), DisplayName: "Native address receiver", IdentityDomain: h.mailIdentityDomain, WebhookURI: receiver.URL + "/hooks/mail", ConfigurationEntryURI: receiver.URL + "/settings", EventVersion: access.Version, DeliveryModes: []string{"body"}, Interfaces: []string{"message_content", "raw_mime", "pagination"}, SupportsHistory: true}
		app, e := data.RegisterWebhookApplication(ctx, declaration)
		if e != nil {
			t.Fatal(e)
		}
		link, e := data.CreateWebhookLink(ctx, app.Application.ID, app.Secret, h.mailIdentityDomain, owner, strings.Repeat("a", 43))
		if e != nil {
			t.Fatal(e)
		}
		boundary, e := delivery.boundary(ctx, owner, id, "all")
		if e != nil {
			t.Fatal(e)
		}
		sub, _, e := data.SaveWebhookSubscription(ctx, grant, h.mailIdentityDomain, link.Request, store.SaveWebhookSubscription{ApplicationID: app.Application.ID, MailboxID: id, Boundary: boundary, Configuration: store.WebhookConfiguration{DeliveryMode: "body", AddressScope: "addresses", Addresses: []string{selected}, History: "all", Interfaces: declaration.Interfaces}})
		if e != nil {
			t.Fatal(e)
		}
		scope, e := delivery.fresh(ctx, app.Application.ID, sub.ID)
		if e != nil {
			t.Fatal(e)
		}
		delivery.scan(ctx, scope)
		scope, e = delivery.fresh(ctx, app.Application.ID, sub.ID)
		if e != nil || scope.ScanStatus != "gap" || scope.ScanError != "address_facts_unavailable" {
			t.Fatal("unknown address did not remain a visible durable gap", scope.ScanStatus, scope.ScanError, e)
		}
		bindings = append(bindings, binding{app, scope})
	}
	allowed, denied := bindings[0], bindings[1]
	page, e := data.DeliveryPage(ctx, allowed.scope, "", 50)
	if e != nil || len(page.Items) != 1 {
		t.Fatal("trusted envelope selection lost or expanded delivery", len(page.Items), e)
	}
	other, e := data.DeliveryPage(ctx, denied.scope, "", 50)
	if e != nil || len(other.Items) != 0 {
		t.Fatal("To header granted alias scope", e)
	}
	event := page.Items[0]
	if !event.Message.Facts.AddressFactsKnown || len(event.Message.Facts.SourceSHA256) != 64 || len(event.Message.Facts.Addresses) != 1 || event.Message.Facts.Addresses[0] != address {
		t.Fatal("actual proof digest/address not propagated to PostgreSQL")
	}
	claimed, e := data.ClaimDelivery(ctx, allowed.scope.Subscription.ID)
	if e != nil {
		t.Fatal(e)
	}
	delivery.send(ctx, allowed.scope, claimed)
	select {
	case packet := <-received:
		_, keys, e := data.DeliverySigningKeys(ctx, allowed.app.Application.ID)
		if e != nil {
			t.Fatal(e)
		}
		public, e := base64.RawURLEncoding.DecodeString(keys[packet.header.Get("X-ANAS-Mail-Key")])
		if e != nil {
			t.Fatal(e)
		}
		if _, e = access.Verify(packet.header, receiver.URL+"/hooks/mail", time.Now(), public, packet.raw); e != nil {
			t.Fatal("native address event signature invalid", e)
		}
		var envelope access.Event
		if access.Decode(packet.raw, &envelope) != nil || !bytes.Contains(packet.raw, []byte("Complete address proof content.")) {
			t.Fatal("signed body does not include complete trusted content")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("trusted address event not delivered")
	}
	call := func(b binding, path string) (int, []byte) {
		t.Helper()
		r, e := http.NewRequestWithContext(ctx, "GET", provider.URL+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		r.SetBasicAuth(b.app.Application.ID, b.app.Secret)
		response, e := provider.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		raw, e := io.ReadAll(response.Body)
		if e != nil {
			t.Fatal(e)
		}
		return response.StatusCode, raw
	}
	path := access.EventPath(allowed.scope.Subscription.ID, event.ID) + "/raw"
	status, saved := call(allowed, path)
	hash := sha256.Sum256(saved)
	if status != 200 || hex.EncodeToString(hash[:]) != event.Message.Facts.SourceSHA256 {
		t.Fatal("full raw does not match native sealed content", status)
	}
	if status, _ = call(denied, path); status != 403 {
		t.Fatal("other address scope read trusted full original", status)
	}
	t.Log("actual Go native proof, trusted envelope scope, visible unknown gap, signed full content and cross-scope denial passed")
}
