// TEST_CASES: MAILMOD-T-115
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// These assertions bind the production concrete Store, not a handler-only
// substitute, to every new constructor and native submission dependency.
var _ setupVerificationCanaryStore = store.Store{}
var _ setupVerificationLedgerStore = store.Store{}
var _ canarySubmissionGuard = store.Store{}

func TestCanaryIntegrationPreparedRuntimeBinding(t *testing.T) {
	for _, key := range []string{"MAIL_SERVICE_API_URL", "MAIL_SERVICE_API_WORKSPACE", "MAIL_SERVICE_API_TOKEN_FILE", "MAIL_SERVICE_API_SOCKET_FILE"} {
		t.Setenv(key, "")
	}
	var issuer *httptest.Server
	var discoveries atomic.Int32
	issuer = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/.well-known/openid-configuration" {
			t.Error("constructor made an unrequested authorization operation")
			http.NotFound(w, r)
			return
		}
		discoveries.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer.URL, "authorization_endpoint": issuer.URL + "/authorize", "token_endpoint": issuer.URL + "/token", "jwks_uri": issuer.URL + "/keys", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}})
	}))
	defer issuer.Close()
	native, _ := canarySMTPCertificate(t, "native.example.test")
	ca := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuer.Certificate().Raw}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: native.Certificate[0]})...)
	caPath := filepath.Join(t.TempDir(), "private-ca.pem")
	if e := os.WriteFile(caPath, ca, 0600); e != nil {
		t.Fatal(e)
	}
	base := loginConfig{
		URL: "https://mail.example.test", CAFile: caPath,
		OIDC:      identity.OIDCConfig{Issuer: issuer.URL, ClientID: "mail", Callback: "https://mail.example.test/oidc/callback"},
		Directory: identity.DirectoryConfig{URL: "ldaps://directory.example.test:636", BindDN: "cn=reader,dc=example,dc=test", BindPassword: "synthetic-fixture", BaseDN: "dc=example,dc=test", UsersDN: "ou=users,dc=example,dc=test", MailDomain: "example.test", AllowGroups: []identity.Group{{Anchor: fixtureAnchor, DN: "cn=mail-users,dc=example,dc=test"}}},
		Webmail:   &webmailConfig{URL: "https://webmail.example.test", ServiceToken: strings.Repeat("1", 64)},
		Protocol:  &protocolConfig{InternalURL: "https://mail.example.test:8443", CertFile: "/certs/internal.crt", KeyFile: "/certs/internal.key", DovecotToken: strings.Repeat("2", 64), SenderToken: strings.Repeat("3", 64), SendPerMinute: 30},
		DMS:       &dms.ClientConfig{URL: "https://native.example.test:9443", ServiceToken: strings.Repeat("4", 64)},
	}
	for _, mode := range []string{"normal-private-config", "no-native-binding", "no-protocol-binding", "invalid-native-endpoint", "different-service-role-token", "untrusted-ca"} {
		t.Run(mode, func(t *testing.T) {
			cfg := base
			want := true
			switch mode {
			case "no-native-binding":
				cfg.DMS = nil
			case "no-protocol-binding":
				cfg.Protocol = nil
			case "invalid-native-endpoint":
				copy := *cfg.DMS
				copy.URL = "https://native.example.test:587"
				cfg.DMS, want = &copy, false
			case "different-service-role-token":
				copy := *cfg.DMS
				copy.ServiceToken = cfg.Protocol.SenderToken
				cfg.DMS, want = &copy, false
			case "untrusted-ca":
				cfg.CAFile = filepath.Join(t.TempDir(), "untrusted-ca.pem")
				if e := os.WriteFile(cfg.CAFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: native.Certificate[0]}), 0600); e != nil {
					t.Fatal(e)
				}
				want = false
			}
			private := filepath.Join(t.TempDir(), "identity.json")
			body, e := json.Marshal(cfg)
			if e != nil || os.WriteFile(private, body, 0600) != nil {
				t.Fatal("cannot construct private identity fixture")
			}
			t.Setenv("MAIL_IDENTITY_CONFIG", private)
			actual, e := configuredLogin(t.Context(), nil)
			if (e == nil) != want || !want && actual != nil {
				t.Fatal("private runtime constructor outcome differs", e != nil)
			}
			if !want {
				return
			}
			h, ok := actual.(*loginHandler)
			if !ok {
				t.Fatal("normal constructor did not return actual login handler")
			}
			if mode != "normal-private-config" {
				if h.canary != nil {
					t.Fatal("incomplete runtime acquired canary sender")
				}
				return
			}
			if h.canary == nil || h.canary.s != h || h.canary.smtp == nil || h.protocol == nil || h.dms == nil {
				t.Fatal("normal constructor omitted actual native producer")
			}
			smtp := h.canary.smtp
			if smtp.host != "native.example.test" || smtp.endpoint != "native.example.test:587" || smtp.trust.ServerName != "native.example.test" || smtp.trust.InsecureSkipVerify || smtp.trust.MinVersion < tls.VersionTLS12 || smtp.trust.VerifyPeerCertificate != nil || smtp.trust.VerifyConnection != nil || smtp.trust.RootCAs == nil {
				t.Fatal("prepared runtime endpoint/trust was not used")
			}
			leaf, e := x509.ParseCertificate(native.Certificate[0])
			if e != nil {
				t.Fatal(e)
			}
			if _, e = leaf.Verify(x509.VerifyOptions{Roots: smtp.trust.RootCAs, DNSName: smtp.host}); e != nil {
				t.Fatal("actual private CA was not preserved")
			}
			if _, e = leaf.Verify(x509.VerifyOptions{Roots: smtp.trust.RootCAs, DNSName: "different.example.test"}); e == nil {
				t.Fatal("native hostname verification was weakened")
			}
			if _, ok = h.protocol.store.(canarySubmissionGuard); !ok {
				t.Fatal("normal Store missing native canary gate")
			}
		})
	}
	if discoveries.Load() != 3 {
		t.Fatal("constructor performed unexpected IAM requests", discoveries.Load())
	}
}

func TestCanaryIntegrationActualRoutesAndDeadlines(t *testing.T) {
	for _, mode := range []string{"start", "start-replay", "prepare", "send", "history", "foreign-origin", "not-admin", "unsupported-write-deadline", "missing-native-producer", "method-mismatch", "lookalike-path"} {
		t.Run(mode, func(t *testing.T) {
			canary, data, admin, host := canaryHTTPFixture(t)
			h := canary.s
			h.canary = canary
			method, path := "POST", "/api/setup/verification/canary"
			body := `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","revision":1,"source_id":"","mailbox_id":"","address":"alice@example.test","recipient":"owned@example.test"}`
			want, expectedWrite := 200, 145*time.Second
			writer := &checksWriter{ResponseRecorder: httptest.NewRecorder()}
			switch mode {
			case "start-replay":
				data.created = false
			case "prepare", "send", "foreign-origin", "not-admin", "unsupported-write-deadline", "missing-native-producer":
				path += "/send"
				body = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3}`
				if mode == "prepare" {
					path = "/api/setup/verification/canary/prepare"
				}
				if mode == "foreign-origin" || mode == "not-admin" {
					want = 403
				}
				if mode == "not-admin" {
					admin.admin = false
				}
				if mode == "unsupported-write-deadline" {
					writer.fail, want = true, 503
				}
				if mode == "missing-native-producer" {
					h.canary, want = nil, 503
				}
			case "history":
				method, body, expectedWrite = "GET", "", 30*time.Second
				path += "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "method-mismatch":
				method, path, want, expectedWrite = "GET", path+"/send", 404, 0
			case "lookalike-path":
				path, want, expectedWrite = path+"/send/extra", 404, 0
			}
			dials := 0
			done := make(chan canarySMTPPeerResult, 1)
			if mode == "send" {
				cert, roots := canarySMTPCertificate(t, "native.example.test")
				canary.smtp.trust.RootCAs = roots
				canary.smtp.dial = func(context.Context, string, string) (net.Conn, error) {
					dials++
					left, right := net.Pipe()
					attempt, e := newCanarySMTPAttempt(data.dispatch, time.Now().UTC())
					if e != nil {
						t.Fatal("invalid committed fixture")
					}
					go canarySMTPPeer(right, cert, "accepted", attempt, done)
					return left, nil
				}
			} else {
				canary.smtp.dial = func(context.Context, string, string) (net.Conn, error) {
					dials++
					return nil, errors.New("unrequested native call")
				}
			}
			r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			r.Header.Set("Origin", "https://mail.example.test")
			r.Header.Set("Content-Type", "application/json")
			if mode == "foreign-origin" {
				r.Header.Set("Origin", "https://different.example.test")
			}
			started := time.Now()
			h.ServeHTTP(writer, r)
			if writer.Code != want {
				t.Fatal("actual router status differs", writer.Code, want)
			}
			if expectedWrite == 0 {
				if !writer.deadline.IsZero() {
					t.Fatal("lookalike route gained long deadline")
				}
			} else if left := writer.deadline.Sub(started); left < expectedWrite || left > expectedWrite+time.Second {
				t.Fatal("actual write deadline differs")
			}
			switch mode {
			case "start":
				if data.starts != 1 || data.preparations != 1 || data.records != 1 || host.calls != 1 || len(data.request.Effects) != 1 || data.request.Effects[0].Kind != "outbound-canary" || data.begins != 0 || dials != 0 {
					t.Fatal("start route did not record explicit consent and A-only observation")
				}
			case "start-replay":
				if data.starts != 1 || data.preparations != 0 || data.claims != 0 || host.calls != 0 || dials != 0 {
					t.Fatal("start replay repeated an effect")
				}
			case "prepare":
				if data.preparations != 1 || data.starts != 0 || data.begins != 0 || host.calls != 0 || dials != 0 {
					t.Fatal("prepare route crossed single-dispatch boundary")
				}
			case "send":
				select {
				case p := <-done:
					if p.err != nil {
						t.Fatal("controlled peer failed")
					}
				case <-time.After(4 * time.Second):
					t.Fatal("controlled peer did not stop")
				}
				if dials != 1 || data.begins != 1 || data.canaryRecords != 1 || host.calls != 2 {
					t.Fatal("router did not reach the single-use SMTP producer")
				}
			case "history":
				if data.canaryReads != 1 || data.begins != 0 || data.preparations != 0 || data.claims != 0 || host.calls != 0 || dials != 0 {
					t.Fatal("history performed producer or host work")
				}
			default:
				if data.starts != 0 || data.preparations != 0 || data.begins != 0 || data.claims != 0 || host.calls != 0 || dials != 0 {
					t.Fatal("denied or unmapped route reached a producer")
				}
			}
			for _, private := range []string{"session-secret", "mvr-", "smt_", `"enabled":true`, `"can_enable":true`} {
				if strings.Contains(writer.Body.String(), private) {
					t.Fatal("route published a private value or unproved readiness")
				}
			}
		})
	}
}

// The real Store gate executes against this deliberately small SQL transport.
// It proves dispatch, parameter binding and fail-closed ordering; it does not
// stand in for the separately scheduled PostgreSQL transaction/lease tests.
type canaryIntegrationSQL struct {
	trace           *[]string
	associated      bool
	queryError      error
	queries, begins int
}
type canaryIntegrationConnector struct{ state *canaryIntegrationSQL }

func (c canaryIntegrationConnector) Connect(context.Context) (driver.Conn, error) {
	return &canaryIntegrationConn{state: c.state}, nil
}
func (c canaryIntegrationConnector) Driver() driver.Driver { return canaryIntegrationDriver{} }

type canaryIntegrationDriver struct{}

func (canaryIntegrationDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector required")
}

type canaryIntegrationConn struct{ state *canaryIntegrationSQL }

func (*canaryIntegrationConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepared statement")
}
func (*canaryIntegrationConn) Close() error { return nil }
func (c *canaryIntegrationConn) Begin() (driver.Tx, error) {
	c.state.begins++
	return nil, errors.New("controlled transaction unavailable")
}
func (c *canaryIntegrationConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if q != `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_canary WHERE credential_id=$1)` || len(args) != 1 || args[0].Value != deliveryServiceOccurrence {
		return nil, errors.New("unexpected or unbound credential lookup")
	}
	c.state.queries++
	*c.state.trace = append(*c.state.trace, "actual-canary-sql")
	if c.state.queryError != nil {
		return nil, c.state.queryError
	}
	return &canaryIntegrationRows{value: c.state.associated}, nil
}

type canaryIntegrationRows struct {
	value bool
	used  bool
}

func (*canaryIntegrationRows) Columns() []string { return []string{"exists"} }
func (*canaryIntegrationRows) Close() error      { return nil }
func (r *canaryIntegrationRows) Next(values []driver.Value) error {
	if r.used {
		return io.EOF
	}
	r.used = true
	values[0] = r.value
	return nil
}

type canaryIntegrationProtocol struct {
	*deliveryProtocolFixture
	actual store.Store
}

func (s *canaryIntegrationProtocol) CheckMailboxGrant(ctx context.Context, g store.MailboxGrant) (store.MailboxGrant, error) {
	s.trace = append(s.trace, "fresh-grant")
	return s.protocolHTTPStore.CheckMailboxGrant(ctx, g)
}
func (s *canaryIntegrationProtocol) CheckCanarySubmission(ctx context.Context, i store.ProtocolIdentity, request, envelope, from string, recipients []string) error {
	return s.actual.CheckCanarySubmission(ctx, i, request, envelope, from, recipients)
}
func TestCanaryIntegrationActualStoreSubmissionGate(t *testing.T) {
	for _, mode := range []string{"ordinary-credential", "credential-lookup-unknown", "dedicated-multiple-recipients", "dedicated-transaction-unknown", "normal-sender-denied", "fresh-grant-denied"} {
		t.Run(mode, func(t *testing.T) {
			h, data, native, dir := deliveryHTTPFixture(t)
			transport := &canaryIntegrationSQL{trace: &data.trace}
			db := sql.OpenDB(canaryIntegrationConnector{state: transport})
			t.Cleanup(func() { _ = db.Close() })
			h.protocol.store = &canaryIntegrationProtocol{deliveryProtocolFixture: data, actual: store.Store{DB: db}}
			want := 204
			switch mode {
			case "credential-lookup-unknown":
				transport.queryError = errors.New("private query unavailable")
				want = 503
			case "dedicated-multiple-recipients":
				transport.associated = true
				want = 403
			case "dedicated-transaction-unknown":
				transport.associated = true
				want = 503
			case "normal-sender-denied":
				data.err = store.ErrCredentialDenied
				want = 403
			case "fresh-grant-denied":
				dir.resource.State = "disabled"
				want = 403
			}
			w := deliverySubmissionRequest(t, h, func(in map[string]any, _ *http.Request) {
				if mode == "dedicated-multiple-recipients" {
					in["recipients"] = []string{"recipient@example.invalid", "other@example.invalid"}
				}
			})
			if w.Code != want {
				t.Fatal("actual native gate outcome differs", w.Code, want)
			}
			if mode == "ordinary-credential" {
				if !reflect.DeepEqual(data.trace, []string{"sender", "fresh-grant", "actual-canary-sql", "authorize", "record"}) || data.issued != 1 || native.bindCalls != 1 || len(data.saved) != 1 {
					t.Fatal("normal authorization/actual guard/native record order changed")
				}
			} else if data.issued != 0 || native.bindCalls != 0 || len(data.saved) != 0 {
				t.Fatal("failed actual Store gate reached authorization or native binding")
			}
			if mode == "normal-sender-denied" || mode == "fresh-grant-denied" {
				if transport.queries != 0 || transport.begins != 0 {
					t.Fatal("canary gate bypassed ordinary live authorization")
				}
			} else if transport.queries != 1 {
				t.Fatal("actual credential association was not read exactly once")
			}
			if (transport.begins == 1) != (mode == "dedicated-transaction-unknown") {
				t.Fatal("unexpected transaction or retry")
			}
			if strings.Contains(w.Body.String(), "private") {
				t.Fatal("private SQL failure exposed")
			}
		})
	}
}
