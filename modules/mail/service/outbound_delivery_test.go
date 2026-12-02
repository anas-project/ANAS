// TEST_CASES: MAILMOD-T-115
// TEST_CASES: MAILMOD-T-114
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const deliveryServiceSource = "11111111-2222-4333-8444-555555555555"
const deliveryServiceOccurrence = "22222222-2222-4333-8444-555555555555"

type deliveryNativeFixture struct {
	bindings             map[string]dms.OutboundDeliveryBinding
	bindCalls, readCalls int
	bindErr, readErr     error
	wire                 dms.OutboundDeliveryBatch
	mutate               func(*dms.OutboundDeliveryBinding)
}

func (n *deliveryNativeFixture) BindOutboundDelivery(_ context.Context, in dms.OutboundDeliveryBindRequest) (dms.OutboundDeliveryBinding, error) {
	n.bindCalls++
	if n.bindErr != nil {
		return dms.OutboundDeliveryBinding{}, n.bindErr
	}
	if n.bindings == nil {
		n.bindings = map[string]dms.OutboundDeliveryBinding{}
	}
	if b, ok := n.bindings[in.RequestID]; ok {
		return b, nil
	}
	b := dms.OutboundDeliveryBinding{Schema: dms.OutboundDeliveryBindingSchema, SourceID: deliveryServiceSource, RequestID: in.RequestID, QueueID: in.QueueID, SMTPLogin: in.SMTPLogin, Envelope: in.Envelope, Recipients: append([]string{}, in.Recipients...), CheckedAt: time.Now().UTC(), State: "unknown", Reason: "native-birth-unobserved"}
	if n.mutate != nil {
		n.mutate(&b)
	}
	n.bindings[in.RequestID] = b
	return b, nil
}
func (n *deliveryNativeFixture) ReadOutboundDelivery(context.Context, string) (dms.OutboundDeliveryBatch, error) {
	n.readCalls++
	return n.wire, n.readErr
}

type deliveryProtocolFixture struct {
	*protocolHTTPStore
	trace                              []string
	canaryErr, recordErr, authorizeErr error
	saved                              []store.OutboundDeliveryBinding
	reads                              int
	afterRead                          func()
	page                               store.OutboundDeliveryPage
}

func (s *deliveryProtocolFixture) SenderGrant(_ context.Context, login, envelope, from string) (store.ProtocolIdentity, error) {
	s.trace = append(s.trace, "sender")
	if envelope != s.grant.DefaultAddress || from != s.grant.DefaultAddress {
		return store.ProtocolIdentity{}, store.ErrCredentialDenied
	}
	return store.ProtocolIdentity{CredentialID: deliveryServiceOccurrence, SMTPLogin: login, Grant: s.grant, Expires: time.Now().Add(time.Minute)}, s.err
}
func (s *deliveryProtocolFixture) CheckCanarySubmission(context.Context, store.ProtocolIdentity, string, string, string, []string) error {
	s.trace = append(s.trace, "canary")
	return s.canaryErr
}
func (s *deliveryProtocolFixture) AuthorizeSubmission(context.Context, store.ProtocolIdentity, string, string, string, string, int) error {
	s.trace = append(s.trace, "authorize")
	s.issued++
	return s.authorizeErr
}
func (s *deliveryProtocolFixture) RecordOutboundAuthorization(_ context.Context, _ store.ProtocolIdentity, _ string, b store.OutboundDeliveryBinding) error {
	s.trace = append(s.trace, "record")
	s.saved = append(s.saved, b)
	return s.recordErr
}
func (s *deliveryProtocolFixture) OutboundDeliveryForMailbox(context.Context, store.MailboxGrant, string) (store.OutboundDeliveryPage, error) {
	s.reads++
	if s.afterRead != nil {
		s.afterRead()
	}
	return s.page, nil
}
func deliveryHTTPFixture(t *testing.T) (*loginHandler, *deliveryProtocolFixture, *deliveryNativeFixture, *protocolHTTPDirectory) {
	t.Helper()
	h, p, dir, _ := protocolFixture(t)
	data := &deliveryProtocolFixture{protocolHTTPStore: p, page: store.OutboundDeliveryPage{Schema: "anas.mail-outbound-delivery/v1", Records: []store.OutboundDeliveryMessage{}, Observation: "unknown"}}
	native := &deliveryNativeFixture{}
	h.protocol.store = data
	h.outboundNative = native
	return h, data, native, dir
}
func deliverySubmissionRequest(t *testing.T, h *loginHandler, mutate func(map[string]any, *http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	data := map[string]any{"login": "sub_11111111111111111111111111111111@" + dms.ProtocolRealm, "request_id": strings.Repeat("a", 32), "queue_id": "ABC123456", "envelope": []string{"alice@example.test"}, "from": []string{"alice@example.test"}, "from_count": 1, "recipients": []string{"recipient@example.invalid"}}
	r := httptest.NewRequest("POST", "https://mail.example.test:8443/internal/protocol/sender", nil)
	r.TLS = &tls.ConnectionState{}
	r.Header.Set("Content-Type", "application/json")
	r.SetBasicAuth("sender", strings.Repeat("e", 64))
	if mutate != nil {
		mutate(data, r)
	}
	raw, _ := json.Marshal(data)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	w := httptest.NewRecorder()
	h.internalHandler().ServeHTTP(w, r)
	return w
}
func TestOutboundDeliverySenderNativeRecordAndCanaryBoundary(t *testing.T) {
	for _, mode := range []string{"unknown-native", "bound-native", "native-unavailable", "wrong-binding", "record-unknown", "canary-denied", "canary-unknown", "rate-limit", "foreign-sender", "missing-recipients", "forged-recipient", "cookie", "origin", "no-tls"} {
		t.Run(mode, func(t *testing.T) {
			h, data, native, _ := deliveryHTTPFixture(t)
			want := 204
			switch mode {
			case "bound-native":
				native.mutate = func(b *dms.OutboundDeliveryBinding) {
					b.State, b.Reason, b.OccurrenceID = "bound", "native-birth-bound", deliveryServiceOccurrence
					at := b.CheckedAt
					b.NativeBornAt = &at
				}
			case "native-unavailable":
				native.bindErr = errors.New("private native error")
				want = 503
			case "wrong-binding":
				native.mutate = func(b *dms.OutboundDeliveryBinding) { b.Recipients = []string{"foreign@example.invalid"} }
				want = 503
			case "record-unknown":
				data.recordErr = errors.New("private commit reply lost")
				want = 503
			case "canary-denied":
				data.canaryErr = store.ErrCredentialDenied
				want = 403
			case "canary-unknown":
				data.canaryErr = errors.New("private commit unknown")
				want = 503
			case "rate-limit":
				data.authorizeErr = store.ErrSendLimit
				want = 429
			case "foreign-sender", "missing-recipients", "forged-recipient":
				want = 403
			case "cookie", "origin":
				want = 401
			case "no-tls":
				want = 404
			}
			w := deliverySubmissionRequest(t, h, func(in map[string]any, r *http.Request) {
				switch mode {
				case "foreign-sender":
					in["from"] = []string{"foreign@example.invalid"}
				case "missing-recipients":
					delete(in, "recipients")
				case "forged-recipient":
					in["recipients"] = []string{"Name <recipient@example.invalid>"}
				case "cookie":
					r.Header.Set("Cookie", "x=synthetic")
				case "origin":
					r.Header.Set("Origin", "https://mail.example.test")
				case "no-tls":
					r.TLS = nil
				}
			})
			if w.Code != want || strings.Contains(w.Body.String(), "private") {
				t.Fatal("sender boundary", mode, w.Code, want)
			}
			if want == 204 {
				if !reflect.DeepEqual(data.trace, []string{"sender", "canary", "authorize", "record"}) || len(data.saved) != 1 || native.bindCalls != 1 {
					t.Fatal("record order differs")
				}
				if mode == "unknown-native" && (data.saved[0].OccurrenceID != "" || data.saved[0].NativeBornAt != nil) {
					t.Fatal("unknown observation became acceptance")
				}
			}
			if mode == "canary-denied" || mode == "canary-unknown" {
				if data.issued != 0 || native.bindCalls != 0 || len(data.saved) != 0 {
					t.Fatal("dedicated credential guard bypassed")
				}
			}
		})
	}
}

func TestOutboundDeliveryPublicMailboxReadReauthorizes(t *testing.T) {
	for _, mode := range []string{"own", "foreign-box", "foreign-owner", "revoked-after-read", "directory-after-read", "changed-epoch", "missing-cookie", "unknown-query"} {
		t.Run(mode, func(t *testing.T) {
			h, data, native, dir := deliveryHTTPFixture(t)
			want := 200
			query := "?mailbox_id=" + data.grant.MailboxID
			cookie := sessionCookie + "=session-secret"
			switch mode {
			case "foreign-box":
				query = "?mailbox_id=" + deliveryServiceSource
				want = 403
			case "foreign-owner":
				data.grant.OwnerAnchor = deliveryServiceSource
				want = 403
			case "revoked-after-read":
				data.afterRead = func() { data.err = store.ErrSessionDenied }
				want = 403
			case "directory-after-read":
				data.afterRead = func() { dir.err = identity.ErrDirectoryUnavailable }
				want = 503
			case "changed-epoch":
				data.afterRead = func() { data.grant.AuthorizationEpoch++ }
				want = 403
			case "missing-cookie":
				cookie = ""
				want = 401
			case "unknown-query":
				query += "&owner=foreign"
				want = 400
			}
			w := request(t, h, "GET", "/api/outbound-delivery"+query, cookie, "", "")
			if w.Code != want {
				t.Fatal("mailbox read scope", mode, w.Code, want)
			}
			if native.readCalls != 0 || native.bindCalls != 0 || data.issued != 0 {
				t.Fatal("GET triggered native observation or credentials")
			}
			if want != 200 && strings.Contains(w.Body.String(), "records") {
				t.Fatal("unauthorized historical content returned")
			}
		})
	}
}

type deliveryLedgerFixture struct {
	claim                        store.OutboundDeliveryClaim
	claimErr, commitErr, failErr error
	claims, commits, failures    int
	code                         string
}

func (d *deliveryLedgerFixture) ClaimOutboundDelivery(context.Context) (store.OutboundDeliveryClaim, error) {
	d.claims++
	return d.claim, d.claimErr
}
func (d *deliveryLedgerFixture) CommitOutboundDelivery(context.Context, store.OutboundDeliveryClaim, store.OutboundDeliveryBatch) error {
	d.commits++
	return d.commitErr
}
func (d *deliveryLedgerFixture) FailOutboundDelivery(_ context.Context, _ store.OutboundDeliveryClaim, code string) error {
	d.failures++
	d.code = code
	return d.failErr
}
func TestOutboundDeliveryCollectorDoesNotReplayUnknownCommit(t *testing.T) {
	for _, mode := range []string{"success", "busy", "read-failed", "wrong-cursor", "nil-events", "commit-unknown", "claim-lost", "failure-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			d := &deliveryLedgerFixture{claim: store.OutboundDeliveryClaim{Token: deliveryServiceOccurrence, Version: 1, StartedAt: time.Now().UTC()}}
			n := &deliveryNativeFixture{wire: dms.OutboundDeliveryBatch{Schema: dms.OutboundDeliverySchema, SourceID: deliveryServiceSource, SourceStarted: time.Now().UTC(), CursorAfter: "delivery1:" + deliveryServiceSource + ":0", CheckedAt: time.Now().UTC(), Coverage: "gap", Reason: "native-source-changed", Events: []dms.OutboundDeliveryEvent{}}}
			switch mode {
			case "busy":
				d.claimErr = store.ErrOutboundDeliveryBusy
			case "read-failed":
				n.readErr = errors.New("private read")
			case "wrong-cursor":
				n.wire.CursorBefore = "wrong"
			case "nil-events":
				n.wire.Events = nil
			case "commit-unknown":
				d.commitErr = errors.New("unknown commit")
				d.failErr = store.ErrOutboundDeliveryChanged
			case "claim-lost":
				d.commitErr = store.ErrOutboundDeliveryChanged
			case "failure-unavailable":
				n.readErr = errors.New("read")
				d.failErr = errors.New("db")
			}
			e := collectOutboundDeliveryOnce(t.Context(), d, n)
			if mode == "success" && e != nil {
				t.Fatal(e)
			}
			if mode != "success" && e == nil {
				t.Fatal("failure became success")
			}
			if d.claims != 1 || d.commits > 1 || n.readCalls > 1 || n.bindCalls != 0 {
				t.Fatal("unknown result replayed or submitted")
			}
			if mode == "claim-lost" && d.failures != 0 {
				t.Fatal("stale worker overwrote successor")
			}
		})
	}
}
