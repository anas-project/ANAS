package main

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleaudit"
	"github.com/anas-project/ANAS/internal/runner"
)

var mailVerificationOperation = regexp.MustCompile(`^verify-[a-f0-9]{32}$`)

type mailVerificationObserver interface {
	Observe(context.Context, runner.MailVerificationScope, application.MailVerificationBindingRequest) application.MailVerificationBindingResult
	Invalidate(runner.MailVerificationScope, string)
}

func newMailVerificationHandler(writer consoleaudit.Appender) func(context.Context, httpapi.ServiceMailVerificationCall) (httpapi.ServiceMailVerificationResult, error) {
	// One bounded cache per daemon process, not one cache per HTTP request.
	return mailVerificationHandler(writer, runner.NewMailVerificationBindingService())
}

func mailVerificationHandler(writer consoleaudit.Appender, observer mailVerificationObserver) func(context.Context, httpapi.ServiceMailVerificationCall) (httpapi.ServiceMailVerificationResult, error) {
	return func(ctx context.Context, call httpapi.ServiceMailVerificationCall) (httpapi.ServiceMailVerificationResult, error) {
		empty := httpapi.ServiceMailVerificationResult{}
		if observer == nil ||
			call.ClientID == "" || call.WorkspaceID == "" || call.Request.Actor == "" ||
			!filepath.IsAbs(call.WorkspacePath) || filepath.Clean(call.WorkspacePath) != call.WorkspacePath ||
			len(call.Request.Actor) > 256 || strings.ContainsAny(call.Request.Actor, "\x00\r\n") || !mailVerificationOperation.MatchString(call.Request.OperationID) ||
			(call.Request.Action != "capture" && call.Request.Action != "revalidate") {
			return empty, httpapi.ErrMailVerificationUnknown
		}
		scope := runner.MailVerificationScope{WorkspaceID: call.WorkspaceID, WorkspacePath: call.WorkspacePath, ClientID: call.ClientID, Actor: call.Request.Actor}
		// This trusted call has already reached the authenticated route. A failed
		// revalidation is terminal only for the exact stored scope; Invalidate
		// cannot revoke another client/workspace/actor's receipt. Middleware
		// denials before decoding a call do not reach this cache.
		invalidateRequest := func() {
			if call.Request.Action == "revalidate" {
				observer.Invalidate(scope, call.Request.Receipt)
			}
		}
		if writer == nil || call.Reauthorize == nil || call.Reauthorize(ctx) != nil {
			invalidateRequest()
			return empty, httpapi.ErrMailVerificationUnknown
		}
		// Audit contains only fixed action/result codes and the preexisting
		// bounded declared-actor/operation context. Never include a receipt,
		// private snapshot, credential, runtime JSON, path or digest.
		auditEvent := func(outcome, state, reason string) error {
			if call.Reauthorize(ctx) != nil {
				return audit.ErrUnavailable
			}
			details := map[string]any{"application": "mail", "actor_source": "service_declared", "declared_actor": call.Request.Actor,
				"operation_id": call.Request.OperationID, "action": call.Request.Action}
			if state != "" {
				details["binding_state"], details["reason"] = state, reason
			}
			_, err := writer.AppendContext(ctx, audit.Event{Type: "service.mail.verification." + call.Request.Action,
				Actor: "service:" + call.ClientID, WorkspaceID: call.WorkspaceID, Outcome: outcome, Details: details})
			return err
		}
		if auditEvent("authorized", "", "") != nil {
			invalidateRequest()
			return empty, httpapi.ErrMailVerificationUnknown
		}
		result := observer.Observe(ctx, scope, call.Request)
		if call.Reauthorize(ctx) != nil || !application.MailVerificationBindingReason(result.Reason) ||
			(result.State != "complete" && result.State != "mismatch" && result.State != "unknown") ||
			auditEvent("observed", result.State, result.Reason) != nil {
			observer.Invalidate(scope, call.Request.Receipt)
			observer.Invalidate(scope, result.Receipt)
			return empty, httpapi.ErrMailVerificationUnknown
		}
		return httpapi.ServiceMailVerificationResult{Binding: result, Invalidate: func() {
			observer.Invalidate(scope, call.Request.Receipt)
			observer.Invalidate(scope, result.Receipt)
		}}, nil
	}
}
