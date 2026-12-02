// TEST_CASES: MAILMOD-T-117
package dms

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// The transport invokes the actual authenticated Handler and actual Client.
// Native commands and native SMTP are controlled boundaries; this is neither
// a real DMS deployment nor a TLS/PG acceptance claim.
type PendingChainExchange struct {
	Method   string
	Status   int
	Category string
}
type PendingChainFixture struct {
	Adapter      *Adapter
	Client       *Client
	Metadata     IntakeMetadata
	Raw          string
	Initial      IntakeReceipt
	InitialError error
	Exchanges    []PendingChainExchange
	Submissions  int
	proof        *nativeProof
	record       intakeRecord
	target       string
	transport    []byte
	completed    bool
	queueMode    string
}

func NewPendingChainFixture(t *testing.T) *PendingChainFixture {
	t.Helper()
	a, m, raw := intakeFixture(t)
	f := &PendingChainFixture{Adapter: a, Metadata: m, Raw: raw}
	p := &nativeProof{root: filepath.Join(t.TempDir(), "proof"), intakeRoot: filepath.Join(a.StateDir, "intake"), capacity: 64 << 20}
	f.proof, a.nativeProof = p, p
	a.intakeSubmit = func(_ context.Context, r intakeRecord, target string, body io.Reader) intakeSubmission {
		f.Submissions++
		original, e := io.ReadAll(body)
		if e != nil || string(original) != raw {
			t.Fatal("controlled native input changed")
		}
		transport, e := p.prepare(r, target, original)
		clear(original)
		if e != nil {
			t.Fatal("controlled native preparation", e)
		}
		headers, bodyBytes, e := splitProofMessage(transport)
		if e != nil {
			t.Fatal("controlled native framing", e)
		}
		frames := [][]byte{}
		for _, header := range headers {
			name, value, _ := bytes.Cut(header, []byte(":"))
			frame := append(append(bytes.Clone(name), 0), bytes.ReplaceAll(value, []byte("\r\n"), []byte{'\n'})...)
			frames = append(frames, append(frame, 0))
		}
		if e = p.filtered(r.DeliveryToken, target, frames, bodyBytes, nil, false); e != nil {
			t.Fatal("controlled filter proof", e)
		}
		f.record, f.target, f.transport = r, target, transport
		return intakeSubmission{State: "queued", QueueID: "ABC123456", Check: "native-delivery", SMTPCode: 250}
	}
	a.intakeObserve = func(ctx context.Context, r intakeRecord, target string) (string, string) {
		if f.completed {
			state, e := a.provenIntakeState(ctx, r, target)
			if e != nil {
				return "unknown", r.QueueID
			}
			return state, r.QueueID
		}
		return observeNativeIntake(ctx, r, target, func(_ context.Context, name string, args ...string) (string, error) {
			switch name {
			case "/usr/sbin/postqueue":
				if f.queueMode == "io" {
					return "", errors.New("controlled queue read unavailable")
				}
				return "{\"queue_id\":\"ABC123456\"}\n", nil
			case "/usr/sbin/postcat":
				if f.queueMode == "wrong-token" {
					return intakeHeader + ": " + strings.Repeat("f", 64) + "\n", nil
				}
				return intakeHeader + ": " + r.DeliveryToken + "\n", nil
			default:
				t.Fatal("unexpected controlled native command")
				return "", ErrUnavailable
			}
		}, func() string { return "" })
	}
	token := strings.Repeat("a", 64)
	h := Handler{Adapter: a, Token: token, Host: "mail.example.test:9443"}
	client, e := NewClient(ClientConfig{URL: "https://mail.example.test:9443", ServiceToken: token}, &tls.Config{RootCAs: x509.NewCertPool()})
	if e != nil {
		t.Fatal(e)
	}
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		controlled := r.Clone(r.Context())
		controlled.TLS = &tls.ConnectionState{}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, controlled)
		var envelope struct {
			Error string `json:"error"`
		}
		if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil {
			t.Fatal("invalid real handler JSON")
		}
		f.Exchanges = append(f.Exchanges, PendingChainExchange{r.Method, w.Code, envelope.Error})
		return w.Result(), nil
	})
	f.Client = client
	f.Initial, f.InitialError = client.Intake(t.Context(), m, strings.NewReader(raw))
	// Keep the actual persisted receipt, not the submitting callback argument.
	f.record, e = loadIntake(filepath.Join(a.StateDir, "intake", m.Key()))
	if e != nil {
		t.Fatal("controlled persisted intake", e)
	}
	return f
}

func (f *PendingChainFixture) Complete(t *testing.T) {
	t.Helper()
	incoming := append([]byte("Received: controlled local trace\r\n"), f.transport...)
	if code := f.proof.deliver(f.record.DeliveryToken, f.target, incoming, func(string, []byte) proofNativeResult { return proofNativeResult{250, "processed", false} }); code != 250 {
		t.Fatal("controlled native completion", code)
	}
	dir := filepath.Join(f.proof.root, f.record.DeliveryToken)
	if e := f.proof.saveJSON(dir, "stored.json", proofStored{deliveryProofSchema, f.record.DeliveryToken, strings.Repeat("a", 32), proofDigest(f.transport), int64(len(f.transport))}); e != nil {
		t.Fatal(e)
	}
	f.completed = true
}
