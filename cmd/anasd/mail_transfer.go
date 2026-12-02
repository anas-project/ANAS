package main

import (
	"context"
	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleaudit"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

func mailTransferAudit(ctx context.Context, writer consoleaudit.Appender, call httpapi.ServiceMailTransferCall, phase string) error {
	if writer == nil || call.Reauthorize == nil || call.Reauthorize(ctx) != nil {
		return audit.ErrUnavailable
	}
	// No ticket, body digest, business tuple, password or human-authority claim.
	_, e := writer.AppendContext(ctx, audit.Event{Type: "service.mail.address-transfer." + phase, Actor: "service:" + call.ClientID, WorkspaceID: call.WorkspaceID, Outcome: "authorized", Details: map[string]any{"source": call.Envelope.Source, "target": call.Envelope.Target, "action": call.Envelope.Action, "authority": "machine-only"}})
	return e
}
func mailTransferIssueHandler(writer consoleaudit.Appender, tickets *serviceauth.MailTransferTickets) func(context.Context, httpapi.ServiceMailTransferCall) (serviceauth.MailTransferTicketResult, func(), error) {
	return func(ctx context.Context, call httpapi.ServiceMailTransferCall) (serviceauth.MailTransferTicketResult, func(), error) {
		var empty serviceauth.MailTransferTicketResult
		if tickets == nil || mailTransferAudit(ctx, writer, call, "issue") != nil {
			return empty, nil, serviceauth.ErrMailTransferTicket
		}
		result, e := tickets.Issue(ctx, call.Token, call.WorkspaceID, call.Envelope)
		revoke := func() { tickets.Revoke(result.Ticket) }
		if e != nil || mailTransferAudit(ctx, writer, call, "issued") != nil {
			revoke()
			return empty, nil, serviceauth.ErrMailTransferTicket
		}
		return result, revoke, nil
	}
}
func mailTransferConsumeHandler(writer consoleaudit.Appender, tickets *serviceauth.MailTransferTickets) func(context.Context, httpapi.ServiceMailTransferCall) (serviceauth.MailTransferMachineBinding, error) {
	return func(ctx context.Context, call httpapi.ServiceMailTransferCall) (serviceauth.MailTransferMachineBinding, error) {
		var empty serviceauth.MailTransferMachineBinding
		if tickets == nil || mailTransferAudit(ctx, writer, call, "consume") != nil {
			return empty, serviceauth.ErrMailTransferTicket
		}
		result, e := tickets.Consume(ctx, call.Token, call.WorkspaceID, call.Ticket, call.Envelope)
		if e != nil || mailTransferAudit(ctx, writer, call, "consumed") != nil {
			return empty, serviceauth.ErrMailTransferTicket
		}
		return result, nil
	}
}
