// TEST_CASES: MAILACCESS-T-015
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/google/uuid"
)

// Production Provider handlers/worker + PostgreSQL + pinned native DMS. Directory
// facts are controlled here; formal Core/IAM installation is a separate stage.
func TestPostgreSQLNativeMailDelivery(t *testing.T) {
	if os.Getenv("MAIL_DELIVERY_NATIVE") != "1" {
		t.Skip("explicit disposable native content fixture required")
	}
	var native struct{ Token, CAFile string }
	raw, err := os.ReadFile(os.Getenv("MAIL_DMS_NATIVE_CONFIG"))
	if err != nil || json.Unmarshal(raw, &native) != nil {
		t.Fatal("native config")
	}
	var source struct {
		Request      dms.ApplyRequest
		GUID, RawSHA string
		Size         int64
	}
	raw, err = os.ReadFile("/input/access-state.json")
	if err != nil || json.Unmarshal(raw, &source) != nil {
		t.Fatal("native source baseline")
	}
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(native.CAFile)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("native trust")
	}
	trust := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	client, err := dms.NewClient(dms.ClientConfig{URL: "https://mail.mailtest.invalid:9443", ServiceToken: native.Token}, trust)
	if err != nil {
		t.Fatal(err)
	}
	data := store.Store{DB: loginTestDatabase(t)}
	ctx := t.Context()
	resource := source.Request.Projection.Resource
	projection, err := data.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = data.ConfirmMailbox(ctx, resource.ID, projection.Revision, projection.Fingerprint); err != nil {
		t.Fatal(err)
	}
	_, cookie, err := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: resource.OwnerAnchor, Issuer: fixtureIssuer, SID: uuid.NewString(), AuthenticatedAt: time.Now(), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := data.MailboxForSession(ctx, cookie, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	directory := &protocolHTTPDirectory{resource: resource}
	h, err := newLoginHandler("https://mail.example.test", fixtureIssuer, data, &httpIAM{}, directory)
	if err != nil {
		t.Fatal(err)
	}
	h.protocol = &protocolBinding{store: data, directory: directory}
	h.dms = client
	h.mailIdentityDomain = "ldap-dn:dc=example,dc=test"
	delivery, err := newMailDelivery(h, data, trust, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.delivery = delivery
	provider := httptest.NewTLSServer(h)
	defer provider.Close()
	h.origin, _ = url.Parse(provider.URL)
	var received atomic.Int32
	var last access.Event
	// A real TLS receiver verifies the exact bytes using the Provider's separate
	// public signing key. It fails once so retry must reuse the event identity.
	var app store.WebhookRegistration
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		_, keys, err := data.DeliverySigningKeys(r.Context(), app.Application.ID)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		public, err := base64.RawURLEncoding.DecodeString(keys[r.Header.Get("X-ANAS-Mail-Key")])
		if err != nil {
			w.WriteHeader(403)
			return
		}
		if _, err = access.Verify(r.Header, "https://"+r.Host+"/hooks/mail", time.Now(), public, raw); err != nil {
			w.WriteHeader(403)
			return
		}
		var e access.Event
		if access.Decode(raw, &e) != nil || e.Validate() != nil {
			w.WriteHeader(400)
			return
		}
		last = e
		if received.Add(1) == 1 {
			w.WriteHeader(503)
		} else {
			w.WriteHeader(202)
		}
	}))
	defer receiver.Close()
	declaration := store.WebhookDeclaration{InstanceKey: "native-delivery/" + uuid.NewString(), DisplayName: "Native receiver", IdentityDomain: h.mailIdentityDomain, WebhookURI: receiver.URL + "/hooks/mail", ConfigurationEntryURI: receiver.URL + "/settings", EventVersion: access.Version, DeliveryModes: []string{"body", "notification"}, Interfaces: []string{"message_content", "attachments", "raw_mime", "pagination"}, SupportsHistory: true}
	app, err = data.RegisterWebhookApplication(ctx, declaration)
	if err != nil {
		t.Fatal(err)
	}
	link, err := data.CreateWebhookLink(ctx, app.Application.ID, app.Secret, h.mailIdentityDomain, resource.OwnerAnchor, strings.Repeat("a", 43))
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := delivery.boundary(ctx, resource.OwnerAnchor, resource.ID, "all")
	if err != nil {
		t.Fatal(err)
	}
	req := store.SaveWebhookSubscription{ApplicationID: app.Application.ID, MailboxID: resource.ID, Boundary: boundary, Configuration: store.WebhookConfiguration{DeliveryMode: "body", AddressScope: "mailbox", History: "all", Interfaces: declaration.Interfaces}}
	sub, _, err := data.SaveWebhookSubscription(ctx, grant, h.mailIdentityDomain, link.Request, req)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := delivery.fresh(ctx, app.Application.ID, sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	delivery.scan(ctx, scope)
	scope, err = delivery.fresh(ctx, app.Application.ID, sub.ID)
	if err != nil || scope.ScanStatus != "complete" || scope.Through < 3 {
		t.Fatal("native history scan", scope.ScanStatus, scope.Through, err)
	}
	var message string
	if err = data.DB.QueryRowContext(ctx, `SELECT id FROM mail.access_message WHERE mailbox_id=$1 AND backend_guid=$2`, resource.ID, source.GUID).Scan(&message); err != nil {
		t.Fatal(err)
	}
	event, err := data.DeliveryEvent(ctx, sub.ID, message, true)
	if err != nil {
		t.Fatal(err)
	}
	lastConnection := ""
	call := func(path string) (int, []byte) {
		t.Helper()
		r, _ := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { lastConnection = info.Conn.LocalAddr().String() }}), "GET", provider.URL+path, nil)
		r.SetBasicAuth(app.Application.ID, app.Secret)
		response, err := provider.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal("incomplete response", err)
		}
		return response.StatusCode, raw
	}
	t.Run("complete native MIME and attachment via authorized Provider", func(t *testing.T) {
		status, raw := call(access.EventPath(sub.ID, event.ID) + "/raw")
		sum := sha256.Sum256(raw)
		if status != 200 || int64(len(raw)) != source.Size || hex.EncodeToString(sum[:]) != source.RawSHA {
			t.Fatal("native raw changed", status, len(raw))
		}
		status, raw = call(access.EventPath(sub.ID, event.ID))
		var envelope access.Event
		if status != 200 || access.Decode(raw, &envelope) != nil || envelope.Mode != "body" || len(envelope.Attachments) != 1 {
			t.Fatal("content envelope", status)
		}
		status, raw = call(access.EventPath(sub.ID, event.ID) + "/attachments/" + envelope.Attachments[0].ID)
		sum = sha256.Sum256(raw)
		if status != 200 || int64(len(raw)) != envelope.Attachments[0].Size || hex.EncodeToString(sum[:]) != envelope.Attachments[0].SHA256 {
			t.Fatal("attachment incomplete", status)
		}
		request, _ := http.NewRequestWithContext(ctx, "GET", envelope.SourceURL, nil)
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		response, err := provider.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 501 {
			t.Fatal("unsupported original navigation not explicit", response.StatusCode)
		}
		if !strings.HasPrefix(envelope.SourceURL, provider.URL+"/mail-access/original?") {
			t.Fatal("source entry missing")
		}
	})
	t.Run("certificate validation signature retry and ACK do not clear content", func(t *testing.T) {
		// Receiver CA is deliberately absent first: no insecure fallback or callback.
		delivery.send(ctx, scope, event)
		if received.Load() != 0 {
			t.Fatal("untrusted certificate accepted")
		}
		receiverRoots := roots.Clone()
		receiverRoots.AddCert(receiver.Certificate())
		delivery.http.Transport.(*http.Transport).TLSClientConfig.RootCAs = receiverRoots
		delivery.send(ctx, scope, event)
		if received.Load() != 1 {
			t.Fatal("signed attempt not received")
		}
		first := last.EventID
		delivery.send(ctx, scope, event)
		if received.Load() != 2 || last.EventID != first || last.MessageID != message {
			t.Fatal("retry changed event identity")
		}
		status, raw := call(access.EventPath(sub.ID, event.ID) + "/raw")
		if status != 200 || int64(len(raw)) != source.Size {
			t.Fatal("ACK removed snapshot")
		}
	})
	t.Run("large body notification full streaming and omitted-event recovery", func(t *testing.T) {
		body := []byte("Message-ID: <native-large-body@example.test>\nContent-Type: text/plain; charset=utf-8\n\n" + strings.Repeat("完整正文", 150000))
		cmd := exec.CommandContext(ctx, "/usr/bin/doveadm", "save", "-u", source.Request.Projection.Mailbox.ProtocolLogin+"@"+dms.ProtocolRealm, "-m", "INBOX")
		cmd.Stdin = bytes.NewReader(body)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		delivery.scan(ctx, scope)
		var message, eventID string
		if err := data.DB.QueryRowContext(ctx, `SELECT m.id,e.id FROM mail.access_event e JOIN mail.access_message m ON m.id=e.message_id WHERE e.subscription_id=$1 ORDER BY e.sequence DESC LIMIT 1`, sub.ID).Scan(&message, &eventID); err != nil {
			t.Fatal(err)
		}
		large, err := data.DeliveryEvent(ctx, sub.ID, eventID, false)
		if err != nil {
			t.Fatal(err)
		}
		envelope, err := delivery.envelope(ctx, scope, large, true)
		if err != nil || envelope.Mode != "notification" || envelope.Body != nil || envelope.BodyURL == "" {
			t.Fatal("oversize was truncated or lost", err)
		}
		savedLimits := delivery.limits
		delivery.limits.SnapshotBytes = 1
		delivery.send(ctx, scope, large)
		delivery.limits = savedLimits
		if last.EventID != eventID || last.Mode != "notification" || last.ContentStatus != "capacity_exceeded" || last.Body != nil {
			t.Fatal("oversize or capacity failure not visible")
		}
		durable, err := data.DeliveryEvent(ctx, sub.ID, eventID, false)
		if err != nil || durable.LastError != "capacity_exceeded" {
			t.Fatal("ACK lost capacity warning", err)
		}
		status, raw := call(access.EventPath(sub.ID, eventID) + "/body")
		var full access.Body
		if status != 200 || access.Decode(raw, &full) != nil || len(full.Text) != len(body)-bytes.Index(body, []byte("\n\n"))-2 {
			t.Fatal("full body unavailable", status, len(full.Text))
		}
		// Simulate a lost event/index transaction, then force the persisted sweep.
		if _, err = data.DB.ExecContext(ctx, `DELETE FROM mail.access_event WHERE id=$1`, eventID); err != nil {
			t.Fatal(err)
		}
		if _, err = data.DB.ExecContext(ctx, `UPDATE mail.access_scan SET last_complete_at=clock_timestamp()-interval '6 minutes' WHERE subscription_id=$1`, sub.ID); err != nil {
			t.Fatal(err)
		}
		delivery.scan(ctx, scope)
		var recoveredMessage string
		if err = data.DB.QueryRowContext(ctx, `SELECT message_id FROM mail.access_event WHERE subscription_id=$1 AND message_id=$2`, sub.ID, message).Scan(&recoveredMessage); err != nil || recoveredMessage != message {
			t.Fatal("source scan did not rebuild event", err)
		}
	})
	t.Run("new-only cutover excludes moved history and resumes without clock guesses", func(t *testing.T) {
		declaration.InstanceKey = "native-cutover/" + uuid.NewString()
		other, err := data.RegisterWebhookApplication(ctx, declaration)
		if err != nil {
			t.Fatal(err)
		}
		link, err := data.CreateWebhookLink(ctx, other.Application.ID, other.Secret, h.mailIdentityDomain, resource.OwnerAnchor, strings.Repeat("b", 43))
		if err != nil {
			t.Fatal(err)
		}
		boundary, err := delivery.boundary(ctx, resource.OwnerAnchor, resource.ID, "none")
		if err != nil {
			t.Fatal(err)
		}
		req := store.SaveWebhookSubscription{ApplicationID: other.Application.ID, MailboxID: resource.ID, Boundary: boundary, Configuration: store.WebhookConfiguration{DeliveryMode: "body", AddressScope: "mailbox", History: "none", Interfaces: declaration.Interfaces}}
		subscription, _, err := data.SaveWebhookSubscription(ctx, grant, h.mailIdentityDomain, link.Request, req)
		if err != nil {
			t.Fatal(err)
		}
		scope, err := delivery.fresh(ctx, other.Application.ID, subscription.ID)
		if err != nil {
			t.Fatal(err)
		}
		delivery.scan(ctx, scope)
		scope, err = delivery.fresh(ctx, other.Application.ID, subscription.ID)
		if err != nil || scope.Through != 0 || scope.ScanStatus != "complete" {
			t.Fatal("new-only imported existing history", scope.Through, err)
		}
		user := source.Request.Projection.Mailbox.ProtocolLogin + "@" + dms.ProtocolRealm
		folder := "AfterConsent-" + uuid.NewString()
		run := func(args ...string) {
			t.Helper()
			if out, err := exec.CommandContext(ctx, "/usr/bin/doveadm", args...).CombinedOutput(); err != nil {
				t.Fatal("cutover native operation", err, string(out))
			}
		}
		run("mailbox", "create", "-u", user, folder)
		run("move", "-u", user, folder, "MAILBOX", "*", "GUID", source.GUID)
		run("mailbox", "update", "-u", user, "--uid-validity", "1900000002", folder)
		body := []byte("Message-ID: <same-access@example.test>\nContent-Type: text/plain\n\nnew independent delivery after consent\n")
		cmd := exec.CommandContext(ctx, "/usr/bin/doveadm", "save", "-u", user, "-m", folder)
		cmd.Stdin = bytes.NewReader(body)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		delivery.scan(ctx, scope)
		scope, err = delivery.fresh(ctx, other.Application.ID, subscription.ID)
		if err != nil || scope.Through != 1 {
			t.Fatal("moved old mail was included or new mail omitted", scope.Through, err)
		}
		page, err := data.DeliveryPage(ctx, scope, "", 50)
		if err != nil || len(page.Items) != 1 || page.Items[0].Message.Facts.GUID == source.GUID {
			t.Fatal("wrong new-only identity", err)
		}
		messageID, eventID := page.Items[0].Message.ID, page.Items[0].ID
		// Losing the scan checkpoint must retain the consent baseline and IDs.
		if _, err = data.DB.ExecContext(ctx, `DELETE FROM mail.access_scan WHERE subscription_id=$1`, subscription.ID); err != nil {
			t.Fatal(err)
		}
		restarted, err := newMailDelivery(h, data, trust, nil)
		if err != nil {
			t.Fatal(err)
		}
		restarted.scan(ctx, scope)
		page, err = data.DeliveryPage(ctx, scope, "", 50)
		if err != nil || len(page.Items) != 1 || page.Items[0].Message.ID != messageID || page.Items[0].ID != eventID {
			t.Fatal("restart lost cutover or identity", err)
		}
	})
	t.Run("revocation cancels in-flight retrieval and durable cleanup recovers", func(t *testing.T) {
		status, _ := call(access.EventPath(sub.ID, event.ID) + "/status")
		if status != 200 {
			t.Fatal("pre-revocation status", status)
		}
		connection := lastConnection
		transport := provider.Client().Transport.(*http.Transport).Clone()
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, address)
			if err == nil {
				if tcp, ok := conn.(*net.TCPConn); ok {
					if err = tcp.SetReadBuffer(1024); err != nil {
						conn.Close()
						return nil, err
					}
				}
			}
			return conn, err
		}
		streamClient := &http.Client{Transport: transport}
		defer streamClient.CloseIdleConnections()
		request, _ := http.NewRequestWithContext(ctx, "GET", provider.URL+access.EventPath(sub.ID, event.ID)+"/raw", nil)
		request.SetBasicAuth(app.Application.ID, app.Secret)
		response, err := streamClient.Do(request)
		if err != nil || response.StatusCode != 200 {
			t.Fatal("start raw stream", err)
		}
		defer response.Body.Close()
		if _, err = io.CopyN(io.Discard, response.Body, 1024); err != nil {
			t.Fatal(err)
		}
		delivery.mu.Lock()
		active := len(delivery.operations[sub.ID])
		delivery.mu.Unlock()
		if active < 1 {
			t.Fatal("raw stream did not remain in flight")
		}
		// A real PostgreSQL fault after revocation commits must retain pending,
		// even when cancellation and byte cleanup have already succeeded.
		name := "test_cleanup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err = data.DB.ExecContext(ctx, `CREATE FUNCTION mail.`+name+`() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.id='`+sub.ID+`'::uuid AND NEW.cleanup_state='complete' THEN RAISE EXCEPTION 'fixture cleanup unavailable'; END IF; RETURN NEW; END;$$; CREATE TRIGGER `+name+` BEFORE UPDATE OF cleanup_state ON mail.webhook_subscription FOR EACH ROW EXECUTE FUNCTION mail.`+name+`()`); err != nil {
			t.Fatal(err)
		}
		drop := func() {
			if _, err := data.DB.ExecContext(ctx, `DROP TRIGGER IF EXISTS `+name+` ON mail.webhook_subscription; DROP FUNCTION IF EXISTS mail.`+name+`() `); err != nil {
				t.Error(err)
			}
		}
		defer drop()
		body, _ := json.Marshal(map[string]any{"id": sub.ID, "version": sub.Version})
		request, _ = http.NewRequestWithContext(ctx, "POST", provider.URL+"/api/mail/v1/subscriptions/revoke", bytes.NewReader(body))
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", provider.URL)
		revocation, err := provider.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(revocation.Body)
		revocation.Body.Close()
		if err != nil || revocation.StatusCode != 202 || !bytes.Contains(raw, []byte(`"cleanup_status":"pending"`)) {
			t.Fatal("cleanup fault was reported complete", revocation.StatusCode, string(raw), err)
		}
		delivery.mu.Lock()
		active = len(delivery.operations[sub.ID])
		delivery.mu.Unlock()
		if active != 0 {
			t.Fatal("in-flight retrieval was not canceled")
		}
		response.Body.Close()
		var cleanup string
		if err = data.DB.QueryRowContext(ctx, `SELECT cleanup_state FROM mail.webhook_subscription WHERE id=$1`, sub.ID).Scan(&cleanup); err != nil || cleanup != "pending" {
			t.Fatal("cleanup state was not durable", err)
		}
		drop()
		restarted, err := newMailDelivery(h, data, trust, nil)
		if err != nil {
			t.Fatal(err)
		}
		restarted.cycle(ctx)
		if err = data.DB.QueryRowContext(ctx, `SELECT cleanup_state FROM mail.webhook_subscription WHERE id=$1`, sub.ID).Scan(&cleanup); err != nil || cleanup != "complete" {
			t.Fatal("cleanup did not recover after restart", err)
		}
		for _, path := range []string{access.EventPath(sub.ID, event.ID) + "/raw", "/api/mail/v1/subscriptions/" + sub.ID + "/messages"} {
			status, _ := call(path)
			if status != 403 {
				t.Fatal("revocation bypass", status)
			}
			if lastConnection != connection {
				t.Fatal("revocation check did not reuse the same HTTP connection")
			}
		}
		q := url.Values{"subscription": {sub.ID}, "event": {event.ID}}
		request, _ = http.NewRequestWithContext(ctx, "GET", provider.URL+"/mail-access/original?"+q.Encode(), nil)
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		original, err := provider.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		original.Body.Close()
		if original.StatusCode != 403 {
			t.Fatal("source reference granted access", original.StatusCode)
		}
		request, _ = http.NewRequestWithContext(ctx, "GET", provider.URL+"/api/me", nil)
		request.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		session, err := provider.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		session.Body.Close()
		if session.StatusCode != 200 {
			t.Fatal("single subscription revocation logged user out", session.StatusCode)
		}
	})

}

func TestNewOnlyBoundaryUsesIdentityNotInternalDate(t *testing.T) {
	b := deliveryBoundary{At: time.Now(), ExistingGUIDs: []string{"old-delivery"}}
	moved := store.DeliveryMessage{Received: time.Now().Add(time.Hour), Facts: store.MessageFacts{GUID: "old-delivery", UID: 999, UIDValidity: 999, FolderGUID: "new-folder"}}
	if deliveryWithinBoundary(b, moved) {
		t.Fatal("moved old mail expanded new-only consent")
	}
	independent := moved
	independent.Facts.GUID = "new-independent-delivery"
	independent.Received = time.Unix(1, 0)
	if !deliveryWithinBoundary(b, independent) {
		t.Fatal("backdated independent append was silently omitted")
	}
	b.ExistingGUIDs = nil
	if deliveryWithinBoundary(b, independent) {
		t.Fatal("legacy boundary without identity inventory guessed permission")
	}
}
