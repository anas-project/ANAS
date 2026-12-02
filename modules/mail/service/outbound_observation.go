package main

import (
	"context"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const outboundObservationInterval = time.Minute
const outboundObservationAttemptBudget = 25 * time.Second

type outboundObservationLedger interface {
	ClaimOutboundObservation(context.Context) (store.OutboundObservationClaim, error)
	CommitOutboundObservation(context.Context, store.OutboundObservationClaim, store.OutboundObservationBatch) error
	FailOutboundObservation(context.Context, store.OutboundObservationClaim, string) error
}
type outboundObservationReader interface {
	ReadOutboundObservations(context.Context, string) (dms.OutboundObservationBatch, error)
}

// The private response has a separate DTO so dms does not become a dependency
// of store. Copy only the reviewed safe semantic fields, never a raw native log.
func outboundObservationForStore(v dms.OutboundObservationBatch) (store.OutboundObservationBatch, error) {
	if v.Events == nil || len(v.Events) > store.OutboundObservationMaximumEvents {
		return store.OutboundObservationBatch{}, store.ErrOutboundObservationInvalid
	}
	out := store.OutboundObservationBatch{Schema: v.Schema, SourceID: v.SourceID, SegmentID: v.SegmentID, SourceStartedAt: v.SourceStartedAt,
		CursorBefore: v.CursorBefore, CursorAfter: v.CursorAfter, ReadStartedAt: v.ReadStartedAt, CheckedAt: v.CheckedAt,
		Coverage: v.Coverage, GapReason: v.GapReason, HasMore: v.HasMore, Events: make([]store.OutboundObservationEvent, len(v.Events))}
	for i, e := range v.Events {
		value := store.OutboundObservationEvent{Offset: e.Offset, Kind: e.Kind, Category: e.Category, ClassificationSource: e.ClassificationSource}
		if e.NativeAt != nil {
			at := *e.NativeAt
			value.NativeAt = &at
		}
		if e.SMTPCode != nil {
			code := *e.SMTPCode
			value.SMTPCode = &code
		}
		if e.EnhancedStatus != nil {
			status := *e.EnhancedStatus
			value.EnhancedStatus = &status
		}
		out.Events[i] = value
	}
	return out, nil
}

func outboundObservationFailure(ctx context.Context, data outboundObservationLedger, claim store.OutboundObservationClaim, code string) error {
	persist, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := data.FailOutboundObservation(persist, claim, code); err != nil {
		if errors.Is(err, store.ErrOutboundObservationChanged) {
			return store.ErrOutboundObservationChanged
		}
		return store.ErrOutboundObservationUnavailable
	}
	return store.ErrOutboundObservationUnavailable
}

// Each attempt is bounded below the persistent 120 second lease. A failed or
// ambiguous commit is not followed by another native read: the next scheduled
// attempt must claim the database's actual cursor again. No SMTP/queue operation
// exists in either interface. All outward errors are fixed safe sentinels.
func collectOutboundObservationOnce(ctx context.Context, data outboundObservationLedger, native outboundObservationReader) error {
	if data == nil || native == nil || ctx.Err() != nil {
		return store.ErrOutboundObservationUnavailable
	}
	work, cancel := context.WithTimeout(ctx, outboundObservationAttemptBudget)
	defer cancel()
	claimCtx, claimCancel := context.WithTimeout(work, 2*time.Second)
	claim, err := data.ClaimOutboundObservation(claimCtx)
	claimCancel()
	if err != nil {
		if errors.Is(err, store.ErrOutboundObservationBusy) {
			return store.ErrOutboundObservationBusy
		}
		return store.ErrOutboundObservationUnavailable
	}
	read, readCancel := context.WithTimeout(work, 20*time.Second)
	wire, err := native.ReadOutboundObservations(read, claim.Cursor)
	readCancel()
	if err != nil {
		return outboundObservationFailure(work, data, claim, "native-read-unavailable")
	}
	batch, err := outboundObservationForStore(wire)
	if err != nil || wire.CursorBefore != claim.Cursor {
		return outboundObservationFailure(work, data, claim, "native-response-invalid")
	}
	persist, persistCancel := context.WithTimeout(work, 3*time.Second)
	err = data.CommitOutboundObservation(persist, claim, batch)
	persistCancel()
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrOutboundObservationChanged) {
		return store.ErrOutboundObservationChanged
	}
	code := "observation-store-unavailable"
	if errors.Is(err, store.ErrOutboundObservationInvalid) {
		code = "native-response-invalid"
	}
	if errors.Is(err, store.ErrOutboundObservationConflict) {
		code = "observation-conflict"
	}
	return outboundObservationFailure(work, data, claim, code)
}

func outboundObservationLoop(ctx context.Context, data outboundObservationLedger, native outboundObservationReader, ticks <-chan time.Time) {
	for ctx.Err() == nil {
		_ = collectOutboundObservationOnce(ctx, data, native)
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticks:
			if !ok {
				return
			}
		}
	}
}

// HasMore intentionally does not create an eager drain/retry loop. This reader
// is diagnostic; the native Postfix queue alone owns delivery retries.
func collectOutboundObservations(ctx context.Context, data outboundObservationLedger, native outboundObservationReader) {
	ticker := time.NewTicker(outboundObservationInterval)
	defer ticker.Stop()
	outboundObservationLoop(ctx, data, native, ticker.C)
}
