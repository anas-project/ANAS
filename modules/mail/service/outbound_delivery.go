package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type outboundDeliveryRecorder interface {
	RecordOutboundAuthorization(context.Context, store.ProtocolIdentity, string, store.OutboundDeliveryBinding) error
}
type outboundDeliveryNative interface {
	BindOutboundDelivery(context.Context, dms.OutboundDeliveryBindRequest) (dms.OutboundDeliveryBinding, error)
	ReadOutboundDelivery(context.Context, string) (dms.OutboundDeliveryBatch, error)
}
type outboundDeliveryLedger interface {
	ClaimOutboundDelivery(context.Context) (store.OutboundDeliveryClaim, error)
	CommitOutboundDelivery(context.Context, store.OutboundDeliveryClaim, store.OutboundDeliveryBatch) error
	FailOutboundDelivery(context.Context, store.OutboundDeliveryClaim, string) error
}
type outboundDeliveryMailboxReader interface {
	OutboundDeliveryForMailbox(context.Context, store.MailboxGrant, string) (store.OutboundDeliveryPage, error)
}

// Work package D adds this method to the actual Store when its dedicated
// credential issuer is integrated. No browser capability or request flag can
// select/bypass it. Ordinary credentials return nil; a dedicated canary must
// commit its first exact scan/envelope/recipient tuple before DATA is allowed.
type canarySubmissionGuard interface {
	CheckCanarySubmission(context.Context, store.ProtocolIdentity, string, string, string, []string) error
}

func recordOutboundSubmission(ctx context.Context, ledger outboundDeliveryRecorder, native outboundDeliveryNative, i store.ProtocolIdentity, request, queue, envelope, visibleFrom string, recipients []string) error {
	if ledger == nil || native == nil {
		return store.ErrOutboundDeliveryUnavailable
	}
	in := dms.OutboundDeliveryBindRequest{RequestID: request, QueueID: queue, SMTPLogin: i.SMTPLogin, Envelope: envelope, Recipients: append([]string{}, recipients...)}
	if !dms.ValidOutboundDeliveryBindRequest(in) {
		return store.ErrOutboundDeliveryInvalid
	}
	wire, err := native.BindOutboundDelivery(ctx, in)
	if err != nil || !dms.ValidOutboundDeliveryBinding(wire, in) {
		return store.ErrOutboundDeliveryUnavailable
	}
	binding := store.OutboundDeliveryBinding{Schema: wire.Schema, SourceID: wire.SourceID, OccurrenceID: wire.OccurrenceID, RequestID: wire.RequestID, QueueID: wire.QueueID, SMTPLogin: wire.SMTPLogin, Envelope: wire.Envelope, Recipients: append([]string{}, wire.Recipients...), NativeBornAt: wire.NativeBornAt, CheckedAt: wire.CheckedAt, State: wire.State, Reason: wire.Reason}
	return ledger.RecordOutboundAuthorization(ctx, i, visibleFrom, binding)
}

func deliveryBatchForStore(w dms.OutboundDeliveryBatch) (store.OutboundDeliveryBatch, error) {
	if w.Events == nil || len(w.Events) > store.OutboundDeliveryMaximumEvents {
		return store.OutboundDeliveryBatch{}, store.ErrOutboundDeliveryInvalid
	}
	out := store.OutboundDeliveryBatch{Schema: w.Schema, SourceID: w.SourceID, SourceStarted: w.SourceStarted, CursorBefore: w.CursorBefore, CursorAfter: w.CursorAfter, CheckedAt: w.CheckedAt, Coverage: w.Coverage, Reason: w.Reason, HasMore: w.HasMore, Events: make([]store.OutboundDeliveryEvent, len(w.Events))}
	for n, e := range w.Events {
		out.Events[n] = store.OutboundDeliveryEvent(e)
		if e.SMTPCode != nil {
			v := *e.SMTPCode
			out.Events[n].SMTPCode = &v
		}
		if e.EnhancedStatus != nil {
			v := *e.EnhancedStatus
			out.Events[n].EnhancedStatus = &v
		}
	}
	return out, nil
}

func collectOutboundDeliveryOnce(ctx context.Context, data outboundDeliveryLedger, native outboundDeliveryNative) error {
	if data == nil || native == nil {
		return store.ErrOutboundDeliveryUnavailable
	}
	work, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	claimCtx, stop := context.WithTimeout(work, 2*time.Second)
	claim, err := data.ClaimOutboundDelivery(claimCtx)
	stop()
	if err != nil {
		return err
	}
	fail := func(code string) error {
		persist, done := context.WithTimeout(work, 3*time.Second)
		defer done()
		if e := data.FailOutboundDelivery(persist, claim, code); e != nil {
			return e
		}
		return store.ErrOutboundDeliveryUnavailable
	}
	read, done := context.WithTimeout(work, 10*time.Second)
	wire, err := native.ReadOutboundDelivery(read, claim.Cursor)
	done()
	if err != nil {
		return fail("native-read-unavailable")
	}
	batch, err := deliveryBatchForStore(wire)
	if err != nil || wire.CursorBefore != claim.Cursor {
		return fail("native-response-invalid")
	}
	persist, stop := context.WithTimeout(work, 3*time.Second)
	err = data.CommitOutboundDelivery(persist, claim, batch)
	stop()
	if err == nil || errors.Is(err, store.ErrOutboundDeliveryChanged) {
		return err
	}
	code := "store-unavailable"
	if errors.Is(err, store.ErrOutboundDeliveryInvalid) {
		code = "native-response-invalid"
	}
	// A lost commit reply does not send or replay SMTP. A later scheduled claim
	// reads the database's actual cursor, never an assumed in-memory progress.
	return fail(code)
}

func collectOutboundDeliveries(ctx context.Context, data outboundDeliveryLedger, native outboundDeliveryNative) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		_ = collectOutboundDeliveryOnce(ctx, data, native)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func deliveryPublicError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrCredentialDenied) || errors.Is(err, store.ErrHandoffDenied) || errors.Is(err, store.ErrSessionDenied) || errors.Is(err, identity.ErrAdmission) {
		loginError(w, 403, "mailbox-access-denied")
		return
	}
	loginError(w, 503, "delivery-observation-unavailable")
}

func (s *loginHandler) outboundDeliveryResults(w http.ResponseWriter, r *http.Request) {
	if s.protocol == nil {
		loginError(w, 404, "not-found")
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 512 || len(q) < 1 || len(q) > 2 || len(q["mailbox_id"]) != 1 || len(q["before"]) > 1 {
		loginError(w, 400, "invalid-request")
		return
	}
	for k := range q {
		if k != "mailbox_id" && k != "before" {
			loginError(w, 400, "invalid-request")
			return
		}
	}
	person, ok := s.currentPerson(w, r)
	if !ok {
		return
	}
	cookie, ok := uniqueCookie(r, sessionCookie)
	if !ok {
		loginError(w, 401, "session-required")
		return
	}
	grant, err := s.protocol.store.MailboxForSession(r.Context(), cookie, q.Get("mailbox_id"))
	if err == nil {
		grant, err = s.freshGrant(r.Context(), grant)
	}
	if err != nil {
		deliveryPublicError(w, err)
		return
	}
	if grant.OwnerAnchor != person.Anchor {
		loginError(w, 403, "mailbox-access-denied")
		return
	}
	data, ok := s.protocol.store.(outboundDeliveryMailboxReader)
	if !ok {
		loginError(w, 503, "delivery-observation-unavailable")
		return
	}
	result, err := data.OutboundDeliveryForMailbox(r.Context(), grant, q.Get("before"))
	if err != nil {
		deliveryPublicError(w, err)
		return
	}
	current, err := s.protocol.store.MailboxForSession(r.Context(), cookie, q.Get("mailbox_id"))
	if err == nil {
		current, err = s.freshGrant(r.Context(), current)
	}
	if err != nil {
		deliveryPublicError(w, err)
		return
	}
	if current != grant {
		loginError(w, 403, "mailbox-access-denied")
		return
	}
	// Close the LDAP-read window with the same actual cookie, not administrator
	// privileges or a mailbox/owner value supplied by the browser.
	current, err = s.protocol.store.MailboxForSession(r.Context(), cookie, q.Get("mailbox_id"))
	if err != nil {
		deliveryPublicError(w, err)
		return
	}
	if current != grant {
		loginError(w, 403, "mailbox-access-denied")
		return
	}
	reply(w, 200, result)
}

func (s *loginHandler) outboundDeliveryPage(w http.ResponseWriter, r *http.Request) {
	if s.protocol == nil {
		loginError(w, 404, "not-found")
		return
	}
	if _, ok := s.currentPerson(w, r); !ok {
		return
	}
	raw, err := mailUI.ReadFile("ui/outbound-delivery.html")
	if err != nil {
		loginError(w, 503, "delivery-observation-unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Write(raw)
}
