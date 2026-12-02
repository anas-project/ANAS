package cloudrelay

import (
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// This private capability is assigned only by the real SMTP connection entry.
// It is never accepted from JSON, a message header or the public Store method.
type smtpEntryCapability struct{ marker byte }

var realSMTPEntry = &smtpEntryCapability{marker: 1}

type smtpOriginEntry struct {
	capability *smtpEntryCapability
	eventID    string
	observedAt time.Time
}

func (e *smtpOriginEntry) valid(id string) bool {
	return e != nil && e.capability == realSMTPEntry && e.eventID == id && identifier.MatchString(id) && !e.observedAt.IsZero()
}

func (e *smtpOriginEntry) origin(revision int64, fingerprint, binding string) *sourceproof.Origin {
	return &sourceproof.Origin{Schema: sourceproof.OriginSchema, Kind: sourceproof.RelaySMTPKind, EntryVersion: sourceproof.RelaySMTPVersion, EventID: e.eventID, ObservedAt: e.observedAt, RouteRevision: revision, RouteFingerprint: fingerprint, BindingID: binding}
}

func (e *smtpOriginEntry) matches(reservation EnvelopeReservation) bool {
	if !e.valid(reservation.ID) {
		return false
	}
	for _, recipient := range reservation.Recipients {
		o := recipient.Origin
		if o == nil || o.Kind != sourceproof.RelaySMTPKind || o.EventID != e.eventID || !o.ObservedAt.Equal(e.observedAt) {
			return false
		}
	}
	return true
}

func (s *OriginalStore) storeSMTP(id, from string, recipients []string, raw []byte, entry *smtpOriginEntry) (EnvelopeReservation, error) {
	if !entry.valid(id) {
		return EnvelopeReservation{}, ErrConfiguration
	}
	return s.storeWithOriginCheckpoint(id, from, recipients, raw, entry, nil)
}
