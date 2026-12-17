package ingress

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type SourceOrigin = sourceproof.Origin

func (c *SourceClient) validMessageOrigin(message SourceMessage) bool {
	if message.Origin == nil {
		return true // Legacy messages stay usable, without public-entry proof.
	}
	m := message.Metadata
	binding := store.IngressBinding{SourceID: c.cfg.ID, Generation: c.cfg.Generation, Address: m.AcceptedAddress, ClaimVersion: m.ClaimVersion, MailboxID: m.MailboxID, OwnerAnchor: m.OwnerAnchor}.Key()
	return message.Origin.ValidateBinding(binding, message.ReceivedAt) == nil
}

func sourceOriginRevision(message SourceMessage, current int64) bool {
	return message.Origin == nil || message.Origin.RouteRevision <= current
}

// Preserve the original SourceMessage wire fields while making origin absence
// unambiguous. A literal null, duplicate/folded field or partially typed origin
// cannot silently become a legacy message or override an earlier identity.
func (m *SourceMessage) UnmarshalJSON(raw []byte) error {
	if m == nil || len(raw) > 4096 {
		return ErrIdentity
	}
	fields, ok := strictObject(raw, map[string]bool{"metadata": true, "sequence": true, "bytes": true, "etag": true, "received_at": true, "delivery": true, "notification": true, "origin": true})
	if !ok {
		return ErrIdentity
	}
	// A second or case-folded target field could replace a missing or
	// conflicting value before the per-item binding check.
	if _, ok := strictObject(fields["metadata"], map[string]bool{
		"source_id": true, "message_id": true, "mailbox_id": true, "owner_anchor": true,
		"accepted_address": true, "claim_version": true, "envelope_from": true, "sha256": true,
	}); !ok {
		return ErrIdentity
	}
	if origin, present := fields["origin"]; present && bytes.Equal(bytes.TrimSpace(origin), []byte("null")) {
		return ErrIdentity
	}
	type plain SourceMessage
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&value) != nil || decoder.Decode(&extra) != io.EOF {
		return ErrIdentity
	}
	*m = SourceMessage(value)
	return nil
}
