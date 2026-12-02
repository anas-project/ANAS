package store

import (
	"context"
	"database/sql"
	"time"
)

// Only the normal authenticated SourceClient and DMS Read producer construct
// these values. They are private persisted observations, never browser input.
type IngressActivationRead struct {
	SourceID, Generation                                string
	CapacityBytes, UsedBytes                            int64
	DeliveredDays, PendingReservations                  int
	Notifications, ForwardDomain, ExpectedForwardDomain string
	PressureScan, Alert                                 bool
	StatusStarted, StatusChecked                        time.Time
	Routes                                              IngressRouteResult
	RoutesStarted, RoutesChecked                        time.Time
	NativeMailboxID, NativeRevision, NativeFingerprint  string
	NativeApplied                                       bool
	NativeStarted, NativeChecked                        time.Time
}

func (IngressActivationRead) String() string     { return "[private actual source and native reads]" }
func (x IngressActivationRead) GoString() string { return x.String() }
func activationReadTime(start, checked, begin, now time.Time) bool {
	return !start.IsZero() && !start.Before(begin) && !checked.Before(start) && !checked.After(now) && now.Sub(checked) <= 120*time.Second
}
func validateIngressActivationRead(ctx context.Context, tx *sql.Tx, c SetupVerificationInboundClaim, r IngressActivationRead, now time.Time) error {
	if r.SourceID != c.SourceID || r.Generation != c.Generation || c.Input.Source == nil || c.Input.Source.ID != c.SourceID || c.Input.Source.Generation != c.Generation || c.Input.Source.Mode != "active" || r.CapacityBytes != c.Input.Source.CapacityBytes || r.DeliveredDays != c.Input.Source.DeliveredDays || r.UsedBytes < 0 || r.UsedBytes >= r.CapacityBytes || r.PendingReservations < 0 || r.PendingReservations >= 64 || r.PressureScan || r.Alert || r.ForwardDomain != r.ExpectedForwardDomain {
		return ErrIngressActivationRequired
	}
	notification := "unconfigured"
	if c.Input.Source.Notifications {
		notification = "configured"
	}
	if r.Notifications != notification {
		return ErrIngressActivationRequired
	}
	if !activationReadTime(r.StatusStarted, r.StatusChecked, c.StartedAt, now) || !activationReadTime(r.RoutesStarted, r.RoutesChecked, c.StartedAt, now) || !activationReadTime(r.NativeStarted, r.NativeChecked, c.StartedAt, now) {
		return ErrIngressChanged
	}
	if !r.NativeApplied || r.NativeMailboxID != c.Target.MailboxID || r.NativeRevision != c.Target.ProjectionRevision || r.NativeFingerprint != c.Input.ProjectionFingerprint || !ingressDigest.MatchString(r.NativeFingerprint) {
		return ErrIngressActivationRequired
	}
	q := r.Routes
	if q.SourceID != c.SourceID || q.Generation != c.Generation || q.Revision < 0 || q.Sequence < 0 || len(q.Bindings) > 5000 {
		return ErrIngressChanged
	}
	var revision, sequence int64
	var fp string
	if e := tx.QueryRowContext(ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, c.SourceID, c.Generation).Scan(&revision, &sequence, &fp); e != nil {
		return e
	}
	if q.Revision != revision || q.Sequence < sequence || q.Fingerprint != fp {
		return ErrIngressChanged
	}
	seen := map[string]IngressRouteBinding{}
	active := []IngressRoute{}
	for _, b := range q.Bindings {
		if !b.IngressBinding.valid() || b.SourceID != q.SourceID || b.Generation != q.Generation || b.FirstSequence > q.Sequence+1 || b.ClosedSequence != nil && (*b.ClosedSequence < b.FirstSequence-1 || *b.ClosedSequence > q.Sequence) {
			return ErrIngressChanged
		}
		if _, exists := seen[b.Key()]; exists {
			return ErrIngressChanged
		}
		seen[b.Key()] = b
		if b.ClosedSequence == nil {
			active = append(active, IngressRoute{Address: b.Address, MailboxID: b.MailboxID, OwnerAnchor: b.OwnerAnchor, ClaimVersion: b.ClaimVersion})
		}
	}
	actual, _, e := IngressRoutesFingerprint(active)
	if e != nil || actual != fp {
		return ErrIngressChanged
	}
	rows, e := tx.QueryContext(ctx, `SELECT id,address,mailbox_id::text,owner_anchor,claim_version::text,first_sequence,closed_sequence FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2`, q.SourceID, q.Generation)
	if e != nil {
		return e
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id, address, mailbox, owner, claim string
		var first int64
		var closed *int64
		if e = rows.Scan(&id, &address, &mailbox, &owner, &claim, &first, &closed); e != nil {
			return e
		}
		b, ok := seen[id]
		if !ok || b.Address != address || b.MailboxID != mailbox || b.OwnerAnchor != owner || b.ClaimVersion != claim || b.FirstSequence != first || (b.ClosedSequence == nil) != (closed == nil) || closed != nil && *b.ClosedSequence != *closed {
			return ErrIngressChanged
		}
		count++
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if count != len(q.Bindings) {
		return ErrIngressChanged
	}
	return nil
}
