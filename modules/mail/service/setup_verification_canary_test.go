// TEST_CASES: MAILMOD-T-115
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type canaryHTTPStore struct {
	*ledgerHTTPStore
	grant                                                                     store.MailboxGrant
	host                                                                      *ledgerHTTPHost
	dispatch                                                                  store.SetupVerificationCanaryDispatch
	preparations, targets, begins, canaryRecords, canaryFailures, canaryReads int
	beginError, canaryRecordError                                             error
	afterBegin, afterCanaryRecord                                             func()
	terminalRecord                                                            bool
}

func (f *canaryHTTPStore) PrepareSetupVerificationCanary(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationCanaryView, error) {
	f.preparations++
	return store.SetupVerificationCanaryView{OperationID: f.view.OperationID, Version: 2, State: "planned", Historical: true}, nil
}
func (f *canaryHTTPStore) SetupVerificationCanaryTarget(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationTarget, error) {
	f.targets++
	return store.SetupVerificationTarget{MailboxID: f.grant.MailboxID, Address: f.grant.DefaultAddress, AuthorizationEpoch: f.grant.AuthorizationEpoch}, nil
}
func (f *canaryHTTPStore) ClaimSetupVerification(_ context.Context, _ store.SetupVerificationAuthority, _ string, _ int64) (store.SetupVerificationClaim, error) {
	f.claims++
	return store.SetupVerificationClaim{RunID: "10000000-0000-4000-8000-000000000001", OperationID: f.view.OperationID, Version: 4, Lease: "20000000-0000-4000-8000-000000000002", LeaseUntil: time.Now().Add(time.Minute), Action: "revalidate", Receipt: f.host.result.Receipt, Binding: f.host.result.Binding, BindingExpiresAt: f.host.result.ExpiresAt}, f.claimError
}
func (f *canaryHTTPStore) BeginSetupVerificationCanary(_ context.Context, _ store.SetupVerificationAuthority, c store.SetupVerificationClaim, g store.MailboxGrant, _ application.MailVerificationBindingResult) (store.SetupVerificationCanaryDispatch, error) {
	f.begins++
	if f.afterBegin != nil {
		f.afterBegin()
	}
	if f.beginError != nil {
		return store.SetupVerificationCanaryDispatch{}, f.beginError
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	nonce := strings.Repeat("a", 64)
	to := "owned@example.test"
	sender := g.DefaultAddress
	domain := strings.Split(sender, "@")[1]
	raw := []byte("From: " + sender + "\r\nTo: " + to + "\r\nDate: " + now.Format(time.RFC1123Z) + "\r\nMessage-ID: <anas-verification." + nonce + "@" + domain + ">\r\nSubject: ANAS mail verification\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=us-ascii\r\nContent-Transfer-Encoding: 7bit\r\n\r\nThis is one explicitly authorized ANAS mail verification message.\r\nVerification nonce: " + nonce + "\r\nNo action is required.\r\n")
	sum := sha256.Sum256(raw)
	id := "30000000-0000-4000-8000-000000000003"
	f.dispatch = store.SetupVerificationCanaryDispatch{Effect: store.SetupVerificationEffectClaim{RunID: c.RunID, EffectID: id, OperationID: c.OperationID, Version: c.Version + 1, Kind: "outbound-canary", Lease: "40000000-0000-4000-8000-000000000004", LeaseUntil: now.Add(time.Minute)}, Host: c, Grant: g, Target: store.SetupVerificationTarget{MailboxID: g.MailboxID, Address: sender, AuthorizationEpoch: g.AuthorizationEpoch}, CredentialID: "50000000-0000-4000-8000-000000000005", SMTPUsername: "sub_" + strings.Repeat("a", 32), SMTPToken: "smt_" + strings.Repeat("b", 64), CredentialExpires: now.Add(90 * time.Second), StartedAt: now, Material: store.SetupVerificationCanaryMaterial{EffectID: id, Sender: sender, Recipient: to, Nonce: nonce, CreatedAt: now, Raw: raw, SHA256: hex.EncodeToString(sum[:])}}
	return f.dispatch, nil
}
func (f *canaryHTTPStore) RecordSetupVerificationCanary(_ context.Context, _ store.SetupVerificationAuthority, d store.SetupVerificationCanaryDispatch, r store.SetupVerificationCanarySMTPResult, _ application.MailVerificationBindingResult) (store.SetupVerificationCanaryView, error) {
	f.canaryRecords++
	if f.afterCanaryRecord != nil {
		f.afterCanaryRecord()
	}
	view := store.SetupVerificationCanaryView{OperationID: d.Effect.OperationID, Version: d.Effect.Version + 1, EffectID: d.Effect.EffectID, State: "observed", RunState: "waiting-producers", Historical: true, SMTP: &r}
	if r.State != "accepted" {
		view.State, view.RunState = "unknown", "unknown"
	}
	if f.terminalRecord {
		view.State, view.RunState, view.SMTP = "unknown", "invalidated", nil
	}
	return view, f.canaryRecordError
}
func (f *canaryHTTPStore) FailSetupVerificationCanary(ctx context.Context, _ store.SetupVerificationCanaryDispatch, _ *store.SetupVerificationCanarySMTPResult, _ string) error {
	f.canaryFailures++
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 3*time.Second {
		panic("unbounded canary negative tail")
	}
	return nil
}
func (f *canaryHTTPStore) SetupVerificationCanary(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationCanaryView, error) {
	f.canaryReads++
	return store.SetupVerificationCanaryView{OperationID: f.view.OperationID, State: "unknown", RunState: "unknown", Historical: true}, nil
}
func canaryHTTPFixture(t *testing.T) (*setupCanaryHandler, *canaryHTTPStore, *setupHTTPDirectory, *ledgerHTTPHost) {
	h, base, admin, host := ledgerHTTPFixture(t)
	p, protocol, _, _ := protocolFixture(t)
	h.protocol = p.protocol
	data := &canaryHTTPStore{ledgerHTTPStore: base, grant: protocol.grant, host: host}
	h.store = data
	host.after = func() { host.result.CheckedAt = time.Now().UTC() }
	_, trust := canarySMTPCertificate(t, "native.example.test")
	handler, e := newSetupCanaryHandler(h, dms.ClientConfig{URL: "https://native.example.test:9443"}, &tls.Config{RootCAs: trust})
	if e != nil {
		t.Fatal(e)
	}
	return handler, data, admin, host
}
func canaryDirectRequest(t *testing.T, method, path, body string, call func(http.ResponseWriter, *http.Request), mutate func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	r.Header.Set("Origin", "https://mail.example.test")
	r.Header.Set("Content-Type", "application/json")
	if mutate != nil {
		mutate(r)
	}
	w := httptest.NewRecorder()
	call(w, r)
	return w
}
func TestSetupVerificationCanaryHTTPNoClientProofOrGetEffect(t *testing.T) {
	for _, mode := range []string{"history", "wrong-origin", "client-pass", "client-receipt", "duplicate-version", "not-admin", "start-replay"} {
		t.Run(mode, func(t *testing.T) {
			h, data, admin, host := canaryHTTPFixture(t)
			body := `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`
			method, path := "POST", "/api/setup/verification/canary/send"
			call := h.Send
			want := 400
			var change func(*http.Request)
			switch mode {
			case "history":
				method, path, body, call, want = "GET", "/api/setup/verification/canary?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "", h.History, 200
			case "wrong-origin":
				change = func(r *http.Request) { r.Header.Set("Origin", "https://foreign.test") }
				want = 403
			case "client-pass":
				body = strings.TrimSuffix(body, "}") + `,"pass":true}`
			case "client-receipt":
				body = strings.TrimSuffix(body, "}") + `,"receipt":"private-client-proof"}`
			case "duplicate-version":
				body = strings.TrimSuffix(body, "}") + `,"version":3}`
			case "not-admin":
				admin.admin = false
				want = 403
			case "start-replay":
				data.created = false
				call = h.Start
				body = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","revision":1,"source_id":"","mailbox_id":"","address":"","recipient":"owned@example.test"}`
				want = 200
			}
			h.smtp.dial = func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("history/rejected input reached SMTP")
				return nil, errors.New("unreachable")
			}
			w := canaryDirectRequest(t, method, path, body, call, change)
			if w.Code != want || data.begins != 0 || data.canaryRecords != 0 || host.calls != 0 || data.preparations != 0 {
				t.Fatal("client proof/read/replay produced an effect")
			}
		})
	}
}
func TestSetupVerificationCanaryHTTPCommitAndAuthorityBoundaries(t *testing.T) {
	for _, mode := range []string{"accepted", "begin-commit-unknown", "after-host-unavailable", "after-record-authority-denied", "record-commit-unknown", "record-terminal-without-result", "lost-data-ack"} {
		t.Run(mode, func(t *testing.T) {
			h, data, admin, host := canaryHTTPFixture(t)
			cert, pool := canarySMTPCertificate(t, "native.example.test")
			h.smtp.trust.RootCAs = pool
			done := make(chan canarySMTPPeerResult, 1)
			dials := 0
			h.smtp.dial = func(context.Context, string, string) (net.Conn, error) {
				dials++
				left, right := net.Pipe()
				attempt, e := newCanarySMTPAttempt(data.dispatch, time.Now().UTC())
				if e != nil {
					t.Fatal("test dispatch fixture invalid")
				}
				peerMode := "accepted"
				if mode == "lost-data-ack" {
					peerMode = "lost-ack"
				}
				go canarySMTPPeer(right, cert, peerMode, attempt, done)
				return left, nil
			}
			want := 200
			switch mode {
			case "begin-commit-unknown":
				data.beginError = errors.New("private database error")
				want = 503
			case "after-host-unavailable":
				host.after = func() {
					host.result.CheckedAt = time.Now().UTC()
					if host.calls == 2 {
						host.err = errors.New("private remote error")
					}
				}
				want = 503
			case "after-record-authority-denied":
				data.afterCanaryRecord = func() { admin.admin = false }
				want = 403
			case "record-commit-unknown":
				data.canaryRecordError = errors.New("private commit error")
				want = 503
			case "record-terminal-without-result":
				data.terminalRecord = true
				want = 503
			case "lost-data-ack":
				want = 409
			}
			w := canaryDirectRequest(t, "POST", "/api/setup/verification/canary/send", `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`, h.Send, nil)
			if w.Code != want || data.begins != 1 {
				t.Fatal("wrong committed producer boundary")
			}
			if mode == "begin-commit-unknown" {
				if dials != 0 || data.failures != 1 || data.canaryFailures != 0 {
					t.Fatal("unknown begin dispatched or lost original negative")
				}
			} else {
				if dials != 1 {
					t.Fatal("SMTP not exactly once")
				}
				select {
				case p := <-done:
					if p.err != nil {
						t.Fatal("controlled SMTP fixture failed")
					}
				case <-time.After(4 * time.Second):
					t.Fatal("SMTP fixture did not stop")
				}
				if want != 200 && mode != "lost-data-ack" && data.canaryFailures != 1 {
					t.Fatal("failed producer did not preserve unknown")
				}
			}
			if mode == "accepted" && (data.canaryRecords != 1 || data.canaryFailures != 0 || host.calls != 2 || !strings.Contains(w.Body.String(), `"enabled":false`) || !strings.Contains(w.Body.String(), `"can_enable":false`)) {
				t.Fatal("native result incorrectly exposed ready")
			}
			if want != 200 && strings.Contains(w.Body.String(), `"state":"accepted"`) {
				t.Fatal("uncommitted or unauthorized positive exposed")
			}
			for _, private := range []string{"private-", "smt_", strings.Repeat("a", 64), data.dispatch.CredentialID} {
				if private != "" && strings.Contains(w.Body.String(), private) {
					t.Fatal("private material exposed in reply")
				}
			}
		})
	}
}

// A current ordinary sender grant cannot substitute for current administrator
// authority after the bounded host observation. No SMTP connection is permitted.
func TestSetupVerificationCanaryHTTPAuthorityAfterHostBeforeDispatch(t *testing.T) {
	h, data, admin, host := canaryHTTPFixture(t)
	dials := 0
	h.smtp.dial = func(context.Context, string, string) (net.Conn, error) {
		dials++
		return nil, errors.New("controlled connection was not authorized")
	}
	host.after = func() {
		host.result.CheckedAt = time.Now().UTC()
		if host.calls == 1 {
			// The person/session and ordinary sender grant stay valid; only the
			// administrator membership changes while the actual host call runs.
			admin.admin = false
		}
	}
	w := canaryDirectRequest(t, "POST", "/api/setup/verification/canary/send", `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`, h.Send, nil)
	if w.Code != http.StatusForbidden || data.claims != 1 || host.calls != 1 || data.begins != 0 || dials != 0 || data.failures != 1 || data.canaryFailures != 0 || data.canaryRecords != 0 {
		t.Fatalf("authority changed during host observation: status=%d claims=%d host=%d begin=%d dials=%d claim_negative=%d effect_negative=%d records=%d", w.Code, data.claims, host.calls, data.begins, dials, data.failures, data.canaryFailures, data.canaryRecords)
	}
	for _, value := range []string{`"state":"accepted"`, `"enabled":true`, `"can_enable":true`, "smt_", "private-"} {
		if strings.Contains(w.Body.String(), value) {
			t.Fatal("unauthorized or private result exposed")
		}
	}
}
