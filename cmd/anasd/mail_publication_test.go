// TEST_CASES: MAILMOD-T-119 (source activation integration pending)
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

type publicationAuditObserver struct {
	result      application.MailPublicationBindingResult
	calls       int
	scopes      []runner.MailVerificationScope
	invalidated []string
}

func (o *publicationAuditObserver) Observe(_ context.Context, scope runner.MailVerificationScope, _ application.MailPublicationBindingRequest) application.MailPublicationBindingResult {
	o.calls++
	o.scopes = append(o.scopes, scope)
	return o.result
}
func (o *publicationAuditObserver) Invalidate(scope runner.MailVerificationScope, _ application.MailPublicationBindingRequest, handle string) {
	o.scopes = append(o.scopes, scope)
	if handle != "" {
		o.invalidated = append(o.invalidated, handle)
	}
}
func publicationAuditFixture() (*publicationAuditObserver, httpapi.ServiceMailPublicationCall) {
	now := time.Now().UTC()
	expires := now.Add(60 * time.Second)
	handle := "mpb-" + strings.Repeat("a", 64)
	o := &publicationAuditObserver{result: application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expires, Handle: handle, Binding: &application.MailVerificationPublicBinding{DesiredConfigVersion: "private-cfgv-marker"}}}
	call := httpapi.ServiceMailPublicationCall{WorkspaceID: "main", WorkspacePath: "/owned/workspace", ClientID: "mail-service", Request: application.MailPublicationBindingRequest{Action: "observe", OperationID: "verify-" + strings.Repeat("1", 32), SourceID: "11111111-1111-1111-1111-111111111111", Generation: "22222222-2222-2222-2222-222222222222", Handle: handle}, Reauthorize: func(context.Context) error { return nil }}
	return o, call
}

func TestMailPublicationHostUsesCurrentMachineAuthorityAndSafeAudit(t *testing.T) {
	o, call := publicationAuditFixture()
	writer := &recordingConfigAuditAppender{}
	result, err := mailPublicationHandler(writer, o)(t.Context(), call)
	if err != nil || o.calls != 1 || len(writer.events) != 2 || result.Invalidate == nil {
		t.Fatal("audited current observation unavailable")
	}
	for _, scope := range o.scopes {
		if scope.Actor != "" || scope.ClientID != call.ClientID || scope.WorkspaceID != call.WorkspaceID || scope.WorkspacePath != call.WorkspacePath {
			t.Fatal("machine scope impersonated a human or another workspace")
		}
	}
	for _, event := range writer.events {
		raw, _ := json.Marshal(event)
		text := string(raw)
		for _, private := range []string{call.Request.Handle, "private-cfgv-marker", call.WorkspacePath} {
			if strings.Contains(text, private) {
				t.Fatal("private runtime binding leaked to audit")
			}
		}
		if !strings.Contains(text, "mail-source-coordinator") || !strings.Contains(text, "service_declared") {
			t.Fatal("machine audit context not explicit")
		}
	}
	result.Invalidate()
	if len(o.invalidated) != 2 {
		t.Fatal("failed final response cannot invalidate exact binding")
	}
}

func TestMailPublicationHostFailureBeforeAndAfterObservationIsClosed(t *testing.T) {
	for _, tc := range []struct {
		name                string
		denyAt              int
		auditFail, badInput bool
		observations        int
	}{
		{"entry-revoked", 1, false, false, 0}, {"audit-authority-revoked", 2, false, false, 0}, {"post-observation-revoked", 3, false, false, 1}, {"post-audit-revoked", 4, false, false, 1}, {"audit-unavailable", 0, true, false, 0}, {"malformed-audit-source", 0, false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, call := publicationAuditFixture()
			writer := &recordingConfigAuditAppender{}
			checks := 0
			if tc.auditFail {
				writer.err = errors.New("synthetic private audit failure")
			}
			if tc.badInput {
				call.Request.SourceID = "invalid\nprivate-input"
			}
			call.Reauthorize = func(context.Context) error {
				checks++
				if checks == tc.denyAt {
					return errors.New("synthetic revoked grant")
				}
				return nil
			}
			result, err := mailPublicationHandler(writer, o)(t.Context(), call)
			if !errors.Is(err, httpapi.ErrMailVerificationUnknown) || o.calls != tc.observations || result.Binding.Handle != "" {
				t.Fatal("unauthorized or unaudited observation accepted")
			}
			if !tc.badInput && len(o.invalidated) == 0 {
				t.Fatal("exact supplied handle was not invalidated")
			}
			if tc.badInput && len(writer.events) != 0 {
				t.Fatal("malformed audit input reached writer")
			}
		})
	}
}

func TestMailPublicationDirectScope(t *testing.T) {
	_, call := publicationAuditFixture()
	req := call.Request
	req.Mode = "nas-direct"
	if mailPublicationRequestValid(req) {
		t.Fatal("direct mode accepted cloud identity")
	}
	req.SourceID, req.Generation = "", ""
	if !mailPublicationRequestValid(req) {
		t.Fatal("direct observe rejected")
	}
	req.Actor, req.Action, req.Handle, req.Receipt = call.Request.SourceID, "bind", "", "mvr-"+strings.Repeat("a", 64)
	if !mailPublicationRequestValid(req) {
		t.Fatal("direct bind rejected")
	}
	for _, mode := range []string{"", "other"} {
		req.Mode = mode
		if mailPublicationRequestValid(req) {
			t.Fatal("missing or unknown scope accepted")
		}
	}
}
