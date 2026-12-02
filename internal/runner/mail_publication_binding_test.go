// TEST_CASES: MAILMOD-T-119 (source activation integration pending)
package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

type publicationFixture struct {
	service *MailPublicationBindingService
	a       *MailVerificationBindingService
	scope   MailVerificationScope
	request application.MailPublicationBindingRequest
	now     *time.Time
	actual  *mailBindingObservation
}

func newPublicationFixture(t *testing.T) publicationFixture {
	t.Helper()
	a, scope, now, actual := bindingReceiptFixture(t)
	scope.Actor = "33333333-3333-3333-3333-333333333333"
	actual.public.MailArtifactID = "artifact-a"
	actual.public.MailOrigin = "https://mail.nas.test"
	actual.public.Sources = []application.MailVerificationSource{{ID: "11111111-1111-1111-1111-111111111111", Generation: "22222222-2222-2222-2222-222222222222", Domains: []string{"nas.test"}}}
	capture := a.Observe(t.Context(), scope, bindingRequest(scope, "capture", ""))
	if capture.State != "complete" {
		t.Fatal("A capture fixture failed")
	}
	s := NewMailPublicationBindingService(a)
	s.now = a.now
	var counter byte = 20
	s.random = func(out []byte) (int, error) {
		counter++
		for i := range out {
			out[i] = counter
		}
		return len(out), nil
	}
	request := application.MailPublicationBindingRequest{Action: "bind", OperationID: bindingRequest(scope, "capture", "").OperationID, SourceID: actual.public.Sources[0].ID, Generation: actual.public.Sources[0].Generation, Actor: scope.Actor, Receipt: capture.Receipt}
	return publicationFixture{s, a, scope, request, now, actual}
}

func (f publicationFixture) bind(t *testing.T) application.MailPublicationBindingResult {
	t.Helper()
	r := f.service.Observe(t.Context(), f.scope, f.request)
	if r.State != "complete" || r.Verification == nil || r.Verification.Receipt != f.request.Receipt || !mailPublicationHandle.MatchString(r.Handle) {
		t.Fatal("genuine A bind failed")
	}
	return r
}

func (f publicationFixture) observe(t *testing.T, handle string) application.MailPublicationBindingResult {
	t.Helper()
	scope, request := f.scope, f.request
	scope.Actor = ""
	request.Action = "observe"
	request.Actor = ""
	request.Receipt = ""
	request.Handle = handle
	return f.service.Observe(t.Context(), scope, request)
}

func TestMailPublicationRequiresOriginalLiveReceiptAndExactSource(t *testing.T) {
	for _, name := range []string{"unknown-receipt", "expired-receipt", "foreign-actor", "foreign-source", "foreign-generation", "duplicate-source", "malformed-action", "observe-human-fields"} {
		t.Run(name, func(t *testing.T) {
			f := newPublicationFixture(t)
			switch name {
			case "unknown-receipt":
				f.request.Receipt = "mvr-" + strings.Repeat("f", 64)
			case "expired-receipt":
				*f.now = f.now.Add(15 * time.Minute)
			case "foreign-actor":
				f.request.Actor = "44444444-4444-4444-4444-444444444444"
				f.scope.Actor = f.request.Actor
			case "foreign-source":
				f.request.SourceID = "44444444-4444-4444-4444-444444444444"
			case "foreign-generation":
				f.request.Generation = "44444444-4444-4444-4444-444444444444"
			case "duplicate-source":
				f.actual.public.Sources = append(f.actual.public.Sources, f.actual.public.Sources[0])
				f.a.receipts[f.request.Receipt] = mailBindingReceipt{scope: f.scope, observation: *f.actual, expires: f.now.Add(15 * time.Minute)}
			case "malformed-action":
				f.request.Action = "activate"
			case "observe-human-fields":
				f.request.Action = "observe"
				f.request.Handle = "mpb-" + strings.Repeat("1", 64)
			}
			got := f.service.Observe(t.Context(), f.scope, f.request)
			if got.State == "complete" || got.Handle != "" || got.Binding != nil || got.Verification != nil || got.ExpiresAt != nil || len(f.service.rows) != 0 {
				t.Fatal("unproven original scope created a publication binding")
			}
		})
	}
}

func TestMailPublicationContinuesActualObservationWithoutRenewingReceipt(t *testing.T) {
	f := newPublicationFixture(t)
	bound := f.bind(t)
	expiry := *bound.Verification.ExpiresAt
	*f.now = f.now.Add(20 * time.Minute)
	expired := f.a.Observe(t.Context(), f.scope, bindingRequest(f.scope, "revalidate", f.request.Receipt))
	if expired.Reason != "receipt_expired" || len(f.a.receipts) != 0 {
		t.Fatal("original A expiry was changed")
	}
	got := f.observe(t, bound.Handle)
	if got.State != "complete" || got.Handle != bound.Handle || got.Verification != nil || !got.CheckedAt.Equal(*f.now) || !got.ExpiresAt.Equal(f.now.Add(60*time.Second)) || len(f.a.receipts) != 0 {
		t.Fatal("machine observation renewed A or lost exact runtime")
	}
	got.Binding.Sources[0].Domains[0] = "other.invalid"
	if f.observe(t, bound.Handle).Binding.Sources[0].Domains[0] != "nas.test" {
		t.Fatal("result aliases private baseline")
	}
	if !expiry.Equal(time.Date(2026, 1, 1, 0, 15, 0, 0, time.UTC)) {
		t.Fatal("original expiry changed")
	}
	if f.service.Observe(t.Context(), f.scope, f.request).State == "complete" {
		t.Fatal("expired original bind renewed")
	}
	fresh := NewMailPublicationBindingService(f.a)
	fresh.now = f.a.now
	scope, request := f.scope, f.request
	scope.Actor = ""
	request.Action = "observe"
	request.Actor = ""
	request.Receipt = ""
	request.Handle = bound.Handle
	if fresh.Observe(t.Context(), scope, request).Reason != "publication_binding_unknown" {
		t.Fatal("new Core process revived a handle")
	}
}

func TestMailPublicationEachPrivateDriftAndUnknownAreTerminal(t *testing.T) {
	cases := []struct {
		name, reason string
		change       func(*mailBindingObservation)
	}{
		{"config-version", "configuration_changed", func(o *mailBindingObservation) { o.versions.configVersion = "other" }},
		{"config-bytes", "configuration_changed", func(o *mailBindingObservation) { o.versions.config[0]++ }},
		{"secrets", "secret_changed", func(o *mailBindingObservation) { o.versions.secrets[0]++ }},
		{"deployment", "deployment_changed", func(o *mailBindingObservation) { o.versions.deployment = "other" }},
		{"artifact-id", "deployment_changed", func(o *mailBindingObservation) { o.versions.artifact = "other" }},
		{"frozen", "artifact_changed", func(o *mailBindingObservation) { o.versions.frozen[0]++ }},
		{"policy", "policy_changed", func(o *mailBindingObservation) { o.versions.policy[0]++ }},
		{"runtime", "runtime_binding_changed", func(o *mailBindingObservation) { o.versions.runtime[0]++ }},
		{"instances", "runtime_changed", func(o *mailBindingObservation) { o.versions.instances[0]++ }},
		{"unknown", "runtime_not_observed", func(o *mailBindingObservation) { o.state = "unknown"; o.reason = "runtime_not_observed" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPublicationFixture(t)
			bound := f.bind(t)
			before := *f.actual
			tc.change(f.actual)
			got := f.observe(t, bound.Handle)
			if got.State == "complete" || got.Reason != tc.reason || got.Handle != "" || got.Binding != nil {
				t.Fatal("private drift or unknown accepted")
			}
			*f.actual = before
			if again := f.observe(t, bound.Handle); again.State == "complete" || again.Reason != tc.reason {
				t.Fatal("matching later observation revived a terminal handle")
			}
			if f.service.Observe(t.Context(), f.scope, f.request).State == "complete" {
				t.Fatal("same original operation rebound a terminal handle")
			}
		})
	}
}

func TestMailPublicationScopeInvalidationReplacementAndCapacity(t *testing.T) {
	f := newPublicationFixture(t)
	first := f.bind(t)
	if again := f.bind(t); again.Handle != first.Handle || len(f.service.rows) != 1 {
		t.Fatal("same bind was not idempotent")
	}
	for _, name := range []string{"workspace", "client", "source", "generation", "operation"} {
		t.Run(name, func(t *testing.T) {
			scope, req := f.scope, f.request
			scope.Actor = ""
			req.Action = "observe"
			req.Actor = ""
			req.Receipt = ""
			req.Handle = first.Handle
			switch name {
			case "workspace":
				scope.WorkspaceID = "other"
			case "client":
				scope.ClientID = "other"
			case "source":
				req.SourceID = "44444444-4444-4444-4444-444444444444"
			case "generation":
				req.Generation = "44444444-4444-4444-4444-444444444444"
			case "operation":
				req.OperationID = "verify-" + strings.Repeat("2", 32)
			}
			if f.service.Observe(t.Context(), scope, req).Reason != "publication_binding_scope_mismatch" {
				t.Fatal("cross-scope handle accepted")
			}
			f.service.Invalidate(scope, req, first.Handle)
			if f.observe(t, first.Handle).State != "complete" {
				t.Fatal("foreign scope revoked original")
			}
		})
	}
	newA := f.a.Observe(t.Context(), f.scope, bindingRequest(f.scope, "capture", ""))
	f.request.Receipt = newA.Receipt
	f.request.OperationID = "verify-" + strings.Repeat("2", 32)
	second := f.bind(t)
	if first.Handle == second.Handle || len(f.service.rows) != 1 || f.observe(t, first.Handle).Reason != "publication_binding_unknown" {
		t.Fatal("fresh explicit bind did not retire old handle")
	}
	f.service.Invalidate(f.scope, f.request, second.Handle)
	if f.observe(t, second.Handle).Reason != "publication_binding_revoked" {
		t.Fatal("authenticated exact invalidation failed")
	}
	full := newPublicationFixture(t)
	for i := 0; i < mailPublicationCapacity; i++ {
		key := mailPublicationKey{workspace: "other", path: "/other", client: "other", source: fmt.Sprint(i), generation: "other"}
		handle := fmt.Sprint(i)
		full.service.current[key] = handle
		full.service.rows[handle] = mailPublicationRow{key: key}
	}
	if got := full.service.Observe(t.Context(), full.scope, full.request); got.Reason != "publication_binding_capacity" || len(full.service.rows) != mailPublicationCapacity {
		t.Fatal("capacity not enforced")
	}
	entropy := newPublicationFixture(t)
	entropy.service.random = func([]byte) (int, error) { return 0, errors.New("synthetic private entropy error") }
	if got := entropy.service.Observe(t.Context(), entropy.scope, entropy.request); got.State == "complete" || strings.Contains(fmt.Sprint(got), "synthetic") || len(entropy.service.rows) != 0 {
		t.Fatal("entropy error escaped or created authority")
	}
}

func TestMailPublicationConcurrentFailureWinsAgainstMatchingRead(t *testing.T) {
	f := newPublicationFixture(t)
	bound := f.bind(t)
	good := *f.actual
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	f.a.observe = func(context.Context, string) mailBindingObservation {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
			return good
		}
		return mailBindingObservation{state: "unknown", reason: "runtime_not_observed"}
	}
	completed := make(chan application.MailPublicationBindingResult, 1)
	go func() { completed <- f.observe(t, bound.Handle) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first observation not entered")
	}
	bad := f.observe(t, bound.Handle)
	if bad.Reason != "runtime_not_observed" {
		t.Fatal("failure not recorded")
	}
	close(release)
	select {
	case later := <-completed:
		if later.State == "complete" || later.Reason != "runtime_not_observed" {
			t.Fatal("later success revived binding")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("observation did not finish")
	}
}
