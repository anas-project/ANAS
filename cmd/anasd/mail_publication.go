package main

import (
	"context"
	"path/filepath"
	"regexp"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleaudit"
	"github.com/anas-project/ANAS/internal/runner"
)

var mailPublicationUUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var mailPublicationHandle = regexp.MustCompile(`^mpb-[a-f0-9]{64}$`)
var mailPublicationReceipt = regexp.MustCompile(`^mvr-[a-f0-9]{64}$`)

func mailPublicationRequestValid(input application.MailPublicationBindingRequest) bool {
	cloud := input.Mode == "" && mailPublicationUUID.MatchString(input.SourceID) && mailPublicationUUID.MatchString(input.Generation)
	direct := input.Mode == "nas-direct" && input.SourceID == "" && input.Generation == ""
	if !mailVerificationOperation.MatchString(input.OperationID) || !(cloud || direct) {
		return false
	}
	if input.Action == "bind" {
		return mailPublicationUUID.MatchString(input.Actor) && mailPublicationReceipt.MatchString(input.Receipt) && input.Handle == ""
	}
	return input.Action == "observe" && input.Actor == "" && input.Receipt == "" && mailPublicationHandle.MatchString(input.Handle)
}

type mailPublicationObserver interface {
	Observe(context.Context, runner.MailVerificationScope, application.MailPublicationBindingRequest) application.MailPublicationBindingResult
	Invalidate(runner.MailVerificationScope, application.MailPublicationBindingRequest, string)
}

func mailPublicationHandler(writer consoleaudit.Appender, observer mailPublicationObserver) func(context.Context, httpapi.ServiceMailPublicationCall) (httpapi.ServiceMailPublicationResult, error) {
	return func(ctx context.Context, call httpapi.ServiceMailPublicationCall) (httpapi.ServiceMailPublicationResult, error) {
		empty := httpapi.ServiceMailPublicationResult{}
		if observer == nil || call.ClientID == "" || call.WorkspaceID == "" ||
			!filepath.IsAbs(call.WorkspacePath) || filepath.Clean(call.WorkspacePath) != call.WorkspacePath ||
			!mailPublicationRequestValid(call.Request) {
			return empty, httpapi.ErrMailVerificationUnknown
		}
		scope := runner.MailVerificationScope{WorkspaceID: call.WorkspaceID, WorkspacePath: call.WorkspacePath, ClientID: call.ClientID, Actor: call.Request.Actor}
		invalidate := func(handle string) { observer.Invalidate(scope, call.Request, handle) }
		if writer == nil || call.Reauthorize == nil || call.Reauthorize(ctx) != nil {
			invalidate(call.Request.Handle)
			return empty, httpapi.ErrMailVerificationUnknown
		}
		auditEvent := func(outcome, state, reason string) error {
			if call.Reauthorize(ctx) != nil {
				return audit.ErrUnavailable
			}
			actor := "mail-source-coordinator"
			if call.Request.Action == "bind" {
				actor = call.Request.Actor
			}
			details := map[string]any{
				"application": "mail", "actor_source": "service_declared", "declared_actor": actor,
				"operation_id": call.Request.OperationID, "action": call.Request.Action,
				"source_id": call.Request.SourceID, "generation": call.Request.Generation,
			}
			if call.Request.Mode == "nas-direct" {
				details["mode"] = call.Request.Mode
			}
			if state != "" {
				details["binding_state"], details["reason"] = state, reason
			}
			_, err := writer.AppendContext(ctx, audit.Event{Type: "service.mail.publication." + call.Request.Action,
				Actor: "service:" + call.ClientID, WorkspaceID: call.WorkspaceID, Outcome: outcome, Details: details})
			return err
		}
		if auditEvent("authorized", "", "") != nil {
			invalidate(call.Request.Handle)
			return empty, httpapi.ErrMailVerificationUnknown
		}
		result := observer.Observe(ctx, scope, call.Request)
		if call.Reauthorize(ctx) != nil || !application.MailPublicationBindingReason(result.Reason) ||
			result.State != "complete" && result.State != "mismatch" && result.State != "unknown" ||
			auditEvent("observed", result.State, result.Reason) != nil {
			invalidate(call.Request.Handle)
			invalidate(result.Handle)
			return empty, httpapi.ErrMailVerificationUnknown
		}
		return httpapi.ServiceMailPublicationResult{Binding: result, Invalidate: func() {
			invalidate(call.Request.Handle)
			invalidate(result.Handle)
		}}, nil
	}
}
