// TEST_CASES: MAILMOD-T-119
package main

import (
	"context"
	"errors"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Unused producers panic through the nil embedded interface if a supposedly
// read-only/denied branch unexpectedly reaches them.
type inboundUnusedMethods interface {
	ClaimSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, string, int64, int64, string, string) (store.SetupVerificationInboundClaim, error)
	RecordSetupVerificationInboundPreparation(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationRead, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	AuthorizeIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, application.MailVerificationBindingResult) error
	SetupVerificationInboundRoutes(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim) ([]store.IngressRoute, error)
	FinishIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	FailSetupVerificationInbound(context.Context, store.SetupVerificationInboundClaim, string) error
	SetupVerificationInboundHistory(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationInboundView, error)
	SetupVerificationInboundMessage(context.Context, store.SetupVerificationAuthority, string) ([]byte, error)
	SetupVerificationInboundPublicScope(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim) (sourceproof.Scope, error)
	BeginSetupVerificationPublicSend(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, sourceproof.PublicObservation, application.MailVerificationBindingResult) (store.SetupVerificationPublicDispatch, error)
	RecordSetupVerificationPublicSMTP(context.Context, store.SetupVerificationPublicDispatch, store.SetupVerificationPublicSMTPResult) error
	CompleteSetupVerificationPublicSend(context.Context, store.SetupVerificationAuthority, store.SetupVerificationPublicDispatch, sourceproof.PublicObservation, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	ActivateSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationRead, sourceproof.PublicObservation, application.MailPublicationBindingResult) (store.SetupVerificationInboundView, error)
	ClaimIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, string, int64, string) (store.SetupVerificationInboundClaim, error)
	AuthorizeIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, time.Time) error
	FinishIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult) error
	CancelSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationInboundView, error)
	IngressCanaryReconciliation(context.Context, store.SetupVerificationAuthority, string, string) (store.SetupVerificationInboundClaim, error)
	RecordIngressCanaryReconciliation(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult) error
}
type inboundHTTPStore struct {
	*ledgerHTTPStore
	inboundUnusedMethods
	claim                                                         store.SetupVerificationInboundClaim
	view                                                          store.SetupVerificationInboundView
	claimErr, finishErr                                           error
	claimed, authorized, finished, negative, histories, cancelled int
	afterHistory, afterFinish                                     func()
}

func (f *inboundHTTPStore) ClaimSetupVerificationInbound(_ context.Context, _ store.SetupVerificationAuthority, _ string, _ int64, _ int64, action, mode string) (store.SetupVerificationInboundClaim, error) {
	f.claimed++
	c := f.claim
	c.Action, c.Mode = action, mode
	return c, f.claimErr
}
func (f *inboundHTTPStore) SetupVerificationInboundRoutes(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim) ([]store.IngressRoute, error) {
	return []store.IngressRoute{}, nil
}
func (f *inboundHTTPStore) AuthorizeIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, application.MailVerificationBindingResult) error {
	f.authorized++
	return nil
}
func (f *inboundHTTPStore) FinishIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error) {
	f.finished++
	if f.afterFinish != nil {
		f.afterFinish()
	}
	return f.view, f.finishErr
}
func (f *inboundHTTPStore) FailSetupVerificationInbound(ctx context.Context, _ store.SetupVerificationInboundClaim, _ string) error {
	f.negative++
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 3*time.Second {
		panic("unbounded negative tail")
	}
	return nil
}
func (f *inboundHTTPStore) SetupVerificationInboundHistory(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationInboundView, error) {
	f.histories++
	if f.afterHistory != nil {
		f.afterHistory()
	}
	return f.view, nil
}
func (f *inboundHTTPStore) CancelSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationInboundView, error) {
	f.cancelled++
	return f.view, nil
}
func inboundHTTPFixture(t *testing.T) (*loginHandler, *inboundHTTPStore, *setupHTTPDirectory, *ledgerHTTPHost) {
	h, base, admin, host := ledgerHTTPFixture(t)
	now := time.Now().UTC()
	source := application.MailVerificationSource{ID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002", Provider: "cloud-relay", Mode: "active", Origin: "https://source.example.test", Domains: []string{"example.test"}, CapacityBytes: 1024, DeliveredDays: 7}
	host.result.Binding.Sources = []application.MailVerificationSource{source}
	host.result.Binding.IngressCapacityBytes = 1024
	claim := store.SetupVerificationInboundClaim{Host: store.SetupVerificationClaim{RunID: "30000000-0000-4000-8000-000000000003", OperationID: base.view.OperationID, Version: 4, Lease: "40000000-0000-4000-8000-000000000004", LeaseUntil: now.Add(300 * time.Second), Action: "revalidate", Receipt: host.result.Receipt, Binding: host.result.Binding, BindingExpiresAt: host.result.ExpiresAt}, SourceID: source.ID, Generation: source.Generation, CanaryID: "50000000-0000-4000-8000-000000000005", StepID: "60000000-0000-4000-8000-000000000006", StartedAt: now.Add(-time.Second), Mode: store.InboundAutomaticPublic, GateVersion: 2, Target: store.SetupVerificationTarget{Address: "one@example.test", MailboxID: "70000000-0000-4000-8000-000000000007"}, Input: store.SetupVerificationChecksInput{Source: &source}}
	data := &inboundHTTPStore{ledgerHTTPStore: base, claim: claim, view: store.SetupVerificationInboundView{OperationID: base.view.OperationID, Version: 5, RunState: "waiting-producers", State: "waiting", Steps: []store.SetupVerificationInboundStep{}}}
	h.store = data
	h.sources = &ingressRuntime{entries: map[string]ingressEntry{source.ID: {client: &ingress.SourceClient{}, spec: ingress.SourceSpec{ID: source.ID, Generation: source.Generation, Provider: source.Provider, Mode: source.Mode, Origin: source.Origin, Domains: source.Domains, CapacityBytes: source.CapacityBytes, DeliveredDays: source.DeliveredDays}}}}
	host.after = func() { host.result.CheckedAt = time.Now().UTC() }
	return h, data, admin, host
}
func TestIngressActivationHTTPNoBrowserProofAndHistoricalReads(t *testing.T) {
	body := `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3,"gate_version":2,"stimulus_mode":"automatic-public-mx-once"}`
	for _, mode := range []string{"get-history", "late-history-revocation", "client-pass", "client-mime", "cross-origin", "not-admin", "claim-conflict", "fixed-start-consent", "cancel-without-host"} {
		t.Run(mode, func(t *testing.T) {
			h, data, admin, host := inboundHTTPFixture(t)
			method, path, input := http.MethodPost, "/api/setup/verification/inbound/public-rule", body
			want := 400
			var mutate func(*http.Request)
			switch mode {
			case "get-history":
				method, path, input = http.MethodGet, "/api/setup/verification/inbound?operation_id="+data.view.OperationID, ""
				want = 200
			case "late-history-revocation":
				method, path, input = http.MethodGet, "/api/setup/verification/inbound?operation_id="+data.view.OperationID, ""
				data.afterHistory = func() { admin.admin = false }
				want = 403
			case "client-pass":
				input = strings.TrimSuffix(body, "}") + `,"pass":true}`
			case "client-mime":
				input = strings.TrimSuffix(body, "}") + `,"raw":"browser-controlled"}`
			case "cross-origin":
				mutate = func(r *http.Request) { r.Header.Set("Origin", "https://other.example.test") }
				want = 403
			case "not-admin":
				admin.admin = false
				want = 403
			case "claim-conflict":
				data.claimErr = store.ErrSetupVerificationConflict
				want = 409
			case "fixed-start-consent":
				path = "/api/setup/verification/inbound"
				data.created = false
				input = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","revision":1,"source_id":"10000000-0000-4000-8000-000000000001","mailbox_id":"70000000-0000-4000-8000-000000000007","address":"one@example.test","stimulus_mode":"automatic-public-mx-once"}`
				want = 200
			case "cancel-without-host":
				path = "/api/setup/verification/inbound/cancel"
				want = 200
			}
			w := canaryDirectRequest(t, method, path, input, h.inboundVerification, mutate)
			if w.Code != want {
				t.Fatalf("status %d want %d", w.Code, want)
			}
			if host.calls != 0 || data.authorized != 0 || data.finished != 0 {
				t.Fatal("read/denied request invoked external producer")
			}
			if mode == "fixed-start-consent" {
				if data.starts != 1 || len(data.request.Effects) != 1 || data.request.Effects[0].Kind != "inbound-canary" || data.request.Effects[0].Sender != data.request.Address || data.request.Effects[0].Recipient != data.request.Address || data.request.Effects[0].StimulusMode != store.InboundAutomaticPublic {
					t.Fatal("browser selected effect or foreign receiver")
				}
			}
			if w.Code == 200 && (strings.Contains(w.Body.String(), "mvr-") || strings.Contains(w.Body.String(), "mpb-") || strings.Contains(w.Body.String(), `"enabled":true`)) {
				t.Fatal("historical response exposed capability/ready")
			}
		})
	}
}
func TestIngressActivationHTTPAuthorityAndCommittedResponseOnly(t *testing.T) {
	for _, mode := range []string{"actual-not-applicable", "authority-after-first-host", "authority-after-final-host", "authority-after-commit", "commit-unknown", "terminal-view", "foreign-response"} {
		t.Run(mode, func(t *testing.T) {
			h, data, admin, host := inboundHTTPFixture(t)
			want := 200
			host.after = func() {
				host.result.CheckedAt = time.Now().UTC()
				if mode == "authority-after-first-host" && host.calls == 1 || mode == "authority-after-final-host" && host.calls == 2 {
					admin.admin = false
				}
			}
			switch mode {
			case "authority-after-first-host", "authority-after-final-host", "authority-after-commit":
				want = 403
			case "commit-unknown":
				data.finishErr = errors.New("private db acknowledgement")
				want = 503
			case "terminal-view":
				data.view.RequiresRevalidation = true
				data.view.RunState = "invalidated"
				want = 409
			case "foreign-response":
				data.view.OperationID = "verify-" + strings.Repeat("b", 32)
				want = 409
			}
			if mode == "authority-after-commit" {
				data.afterFinish = func() { admin.admin = false }
			}
			w := canaryDirectRequest(t, http.MethodPost, "/api/setup/verification/inbound/public-rule", `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":3,"gate_version":2,"stimulus_mode":"automatic-public-mx-once"}`, h.inboundVerification, nil)
			if w.Code != want {
				t.Fatalf("status %d want %d", w.Code, want)
			}
			if mode == "actual-not-applicable" {
				if data.authorized != 1 || data.finished != 1 || host.calls != 2 || data.negative != 0 {
					t.Fatal("actual explicit no-provider step not recorded")
				}
			} else {
				if data.negative != 1 || strings.Contains(w.Body.String(), `"state":"waiting"`) {
					t.Fatal("unknown/unauthorized result was positive or did not revoke remaining permission")
				}
			}
			if mode == "authority-after-first-host" && (data.authorized != 0 || data.finished != 0) {
				t.Fatal("stale admin after A reached effect admission")
			}
			if strings.Contains(w.Body.String(), "private db acknowledgement") {
				t.Fatal("raw failure escaped")
			}
		})
	}
}
func TestIngressActivationLocalPendingIsNotPublicReadiness(t *testing.T) {
	for _, tc := range []struct {
		name string
		e    error
		want bool
	}{
		{"staged", activationSourcePending{}, true},
		{"with-known-forward-pending", activationSourcePending{cause: ingress.ErrDestinationPending}, true},
		{"mixed-auth-failure", activationSourcePending{cause: errors.Join(ingress.ErrDestinationPending, ingress.ErrAuthentication)}, false},
		{"raw-source-error", activationSourcePending{cause: ingress.ErrUnavailable}, false},
		{"forward-only", forwardPublicPending{cause: ingress.ErrDestinationPending}, false},
		{"mixed-outer", errors.Join(activationSourcePending{}, errors.New("unrelated actual native failure")), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if onlyActivationSourcePending(tc.e) != tc.want {
				t.Fatal("only local dependency pending may permit local ConfirmMailbox")
			}
		})
	}
	for _, tc := range []struct {
		path        string
		work, write time.Duration
	}{{"prepare", 135, 140}, {"source-route", 260, 265}, {"public-send", 330, 335}, {"activate", 195, 200}, {"cancel", 35, 40}} {
		w, x, ok := inboundVerificationWindow("/api/setup/verification/inbound/"+tc.path, http.MethodPost)
		if !ok || w != tc.work*time.Second || x != tc.write*time.Second {
			t.Fatal("dedicated envelope lost original bounded calls")
		}
	}
	if _, _, ok := inboundVerificationWindow("/api/setup/verification/inbound/client-pass", http.MethodPost); ok {
		t.Fatal("arbitrary action received special producer window")
	}
}
