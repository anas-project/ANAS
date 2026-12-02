// TEST_CASES: MAILMOD-T-111
package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/runner"
)

type bindingTestObserver struct {
	result      application.MailVerificationBindingResult
	calls       int
	onObserve   func()
	scopes      []runner.MailVerificationScope
	invalidated []string
}

func (o *bindingTestObserver) Observe(_ context.Context, scope runner.MailVerificationScope, _ application.MailVerificationBindingRequest) application.MailVerificationBindingResult {
	o.calls++
	o.scopes = append(o.scopes, scope)
	if o.onObserve != nil {
		o.onObserve()
	}
	return o.result
}
func (o *bindingTestObserver) Invalidate(scope runner.MailVerificationScope, receipt string) {
	o.scopes = append(o.scopes, scope)
	if receipt != "" {
		o.invalidated = append(o.invalidated, receipt)
	}
}

func bindingHostFixture() (*bindingTestObserver, httpapi.ServiceMailVerificationCall) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	expires := now.Add(15 * time.Minute)
	o := &bindingTestObserver{result: application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expires, Receipt: "mvr-" + strings.Repeat("a", 64), Binding: &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-test"}}}
	call := httpapi.ServiceMailVerificationCall{WorkspaceID: "main", WorkspacePath: "/owned/workspace", ClientID: "mail-service", Request: application.MailVerificationBindingRequest{Action: "capture", Actor: "anchor", OperationID: "verify-0123456789abcdef0123456789abcdef"}, Reauthorize: func(context.Context) error { return nil }}
	return o, call
}

func TestMailVerificationHostAuthorizesAndAuditsWithoutReceipt(t *testing.T) {
	o, call := bindingHostFixture()
	writer := &recordingConfigAuditAppender{}
	checks := 0
	call.Reauthorize = func(context.Context) error { checks++; return nil }
	result, err := mailVerificationHandler(writer, o)(t.Context(), call)
	if err != nil || o.calls != 1 || checks != 4 || len(writer.events) != 2 || result.Binding.State != "complete" || result.Invalidate == nil {
		t.Fatal("host binding contract failed")
	}
	for _, scope := range o.scopes {
		if scope.WorkspacePath != call.WorkspacePath || scope.WorkspaceID != call.WorkspaceID || scope.ClientID != call.ClientID || scope.Actor != call.Request.Actor {
			t.Fatal("host scope was not exact")
		}
	}
	for _, event := range writer.events {
		raw, _ := json.Marshal(event)
		if strings.Contains(string(raw), o.result.Receipt) || strings.Contains(string(raw), "cfgv-test") || strings.Contains(string(raw), call.WorkspacePath) {
			t.Fatal("private binding data was audited")
		}
		if event.Type != "service.mail.verification.capture" || event.Actor != "service:mail-service" || event.Details["actor_source"] != "service_declared" {
			t.Fatal("audit attribution incorrect")
		}
	}
	if writer.events[0].Outcome != "authorized" || writer.events[1].Outcome != "observed" || writer.events[1].Details["binding_state"] != "complete" {
		t.Fatal("audit stages incomplete")
	}
	result.Invalidate()
	if len(o.invalidated) != 1 || o.invalidated[0] != o.result.Receipt {
		t.Fatal("HTTP final authorization cannot invalidate host receipt")
	}
}

func TestMailVerificationHostFailsClosedBeforeAndAfterObservation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		at           int
		auditFailure bool
		badOperation bool
		wantCalls    int
	}{
		{"entry denied", 1, false, false, 0},
		{"authorization before audit denied", 2, false, false, 0},
		{"after observation denied", 3, false, false, 1},
		{"result audit denied", 4, false, false, 1},
		{"audit unavailable", 0, true, false, 0},
		{"invalid operation", 0, false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, call := bindingHostFixture()
			writer := &recordingConfigAuditAppender{}
			checks := 0
			call.Request.Action = "revalidate"
			call.Request.Receipt = "mvr-" + strings.Repeat("b", 64)
			if tc.badOperation {
				call.Request.OperationID = "invalid"
			}
			if tc.auditFailure {
				writer.err = errors.New("private-marker")
			}
			call.Reauthorize = func(context.Context) error {
				checks++
				if checks == tc.at {
					return errors.New("private-marker")
				}
				return nil
			}
			result, err := mailVerificationHandler(writer, o)(t.Context(), call)
			if !errors.Is(err, httpapi.ErrMailVerificationUnknown) || o.calls != tc.wantCalls || result.Binding.Receipt != "" {
				t.Fatal("unauthorized or unaudited observation accepted")
			}
			if tc.wantCalls == 1 && (len(o.invalidated) != 2 || o.invalidated[0] != call.Request.Receipt || o.invalidated[1] != o.result.Receipt) {
				t.Fatal("failed reauthorization left a usable receipt")
			}
			if tc.wantCalls == 0 && !tc.badOperation && (len(o.invalidated) != 1 || o.invalidated[0] != call.Request.Receipt) {
				t.Fatal("pre-observation failure did not invalidate the same-scope receipt")
			}
			if tc.badOperation && len(o.invalidated) != 0 {
				t.Fatal("invalid call reached the receipt cache")
			}
		})
	}
	o, call := bindingHostFixture()
	if _, err := mailVerificationHandler(nil, o)(t.Context(), call); !errors.Is(err, httpapi.ErrMailVerificationUnknown) || o.calls != 0 {
		t.Fatal("nil audit accepted")
	}
	o, call = bindingHostFixture()
	writer := &recordingConfigAuditAppender{}
	o.onObserve = func() { writer.err = errors.New("private-marker") }
	if _, err := mailVerificationHandler(writer, o)(t.Context(), call); !errors.Is(err, httpapi.ErrMailVerificationUnknown) || len(o.invalidated) != 1 {
		t.Fatal("failed result audit left a receipt")
	}
}

// A scope-aware cache double makes the host's terminal invalidation wiring
// visible. The real cache's expiry, terminal state and cross-scope isolation
// have their separate runner tests; this exercises the authorization adapter.
type bindingScopedReceipt struct {
	scope   runner.MailVerificationScope
	receipt string
	valid   bool
	result  application.MailVerificationBindingResult
}

func (o *bindingScopedReceipt) Observe(_ context.Context, scope runner.MailVerificationScope, request application.MailVerificationBindingRequest) application.MailVerificationBindingResult {
	if o.valid && scope == o.scope && request.Receipt == o.receipt {
		return o.result
	}
	return application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "unknown", Reason: "authorization_changed"}
}

func (o *bindingScopedReceipt) Invalidate(scope runner.MailVerificationScope, receipt string) {
	if scope == o.scope && receipt == o.receipt {
		o.valid = false
	}
}

func TestMailVerificationHostEarlyFailureIsTerminalForExactScope(t *testing.T) {
	for _, name := range []string{"entry authorization", "authorization before audit", "audit append", "missing writer", "missing reauthorizer", "different client", "different actor", "different workspace"} {
		t.Run(name, func(t *testing.T) {
			original, call := bindingHostFixture()
			call.Request.Action, call.Request.Receipt = "revalidate", original.result.Receipt
			scope := runner.MailVerificationScope{WorkspaceID: call.WorkspaceID, WorkspacePath: call.WorkspacePath, ClientID: call.ClientID, Actor: call.Request.Actor}
			cache := &bindingScopedReceipt{scope: scope, receipt: call.Request.Receipt, valid: true, result: original.result}
			bad := call
			writer := &recordingConfigAuditAppender{}
			crossScope := false
			checks := 0
			bad.Reauthorize = func(context.Context) error {
				checks++
				if name != "authorization before audit" || checks == 2 {
					return errors.New("unavailable")
				}
				return nil
			}
			switch name {
			case "audit append":
				bad.Reauthorize = call.Reauthorize
				writer.err = errors.New("unavailable")
			case "missing reauthorizer":
				bad.Reauthorize = nil
			case "different client":
				bad.ClientID, crossScope = "other-service", true
			case "different actor":
				bad.Request.Actor, crossScope = "other-actor", true
			case "different workspace":
				bad.WorkspaceID, bad.WorkspacePath, crossScope = "other-workspace", "/other/workspace", true
			}
			handler := mailVerificationHandler(writer, cache)
			if name == "missing writer" {
				handler = mailVerificationHandler(nil, cache)
			}
			if result, err := handler(t.Context(), bad); !errors.Is(err, httpapi.ErrMailVerificationUnknown) || result.Binding.Receipt != "" {
				t.Fatal("failed entry was accepted")
			}
			// Recovering permission/audit must not revive an invalidated receipt;
			// conversely another exact scope must not revoke the original one.
			recovered, err := mailVerificationHandler(&recordingConfigAuditAppender{}, cache)(t.Context(), call)
			if err != nil || (recovered.Binding.State == "complete") != crossScope || cache.valid != crossScope {
				t.Fatal("terminal or cross-scope invalidation contract differs")
			}
		})
	}
}
