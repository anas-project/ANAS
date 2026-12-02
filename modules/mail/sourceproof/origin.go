// Package sourceproof contains bounded private values shared by the actual
// source, public observation and durable admission producers. It has no Store,
// HTTP handler or activation authority of its own.
package sourceproof

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

const (
	OriginSchema             = "anas.mail-source-origin/v1"
	WorkerEmailKind          = "cloudflare-email-event"
	RelaySMTPKind            = "cloud-relay-smtp"
	WorkerEmailVersion       = "worker-email/v1"
	RelaySMTPVersion         = "relay-smtp/v1"
	OriginMaxBytes           = 512
	MaxInteger         int64 = 9007199254740991
)

var (
	ErrInvalid = errors.New("mail source proof invalid")
	uuid       = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
	eventUUID  = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)
	digest     = regexp.MustCompile(`^[a-f0-9]{64}$`)
	providerID = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

// Origin is the optional authenticated source wire record, not a receipt or a
// permission. Only the actual email/SMTP entry producer may create it. Public
// activation also requires the enclosing exact source/raw/native chain and
// current independently observed provider artifact and public transport.
// An absent legacy record remains unknown; callers must never synthesize it.
type Origin struct {
	Schema           string    `json:"schema"`
	Kind             string    `json:"kind"`
	EntryVersion     string    `json:"entry_version"`
	EventID          string    `json:"event_id"`
	ObservedAt       time.Time `json:"observed_at"`
	RouteRevision    int64     `json:"route_revision"`
	RouteFingerprint string    `json:"route_fingerprint"`
	BindingID        string    `json:"binding_id"`
}

func (Origin) String() string   { return "[private source origin]" }
func (Origin) GoString() string { return "[private source origin]" }

func (o Origin) Validate() error {
	if o.Schema != OriginSchema || !eventUUID.MatchString(o.EventID) || o.ObservedAt.IsZero() || o.ObservedAt.Year() < 1970 || o.ObservedAt.Year() > 9999 || o.RouteRevision < 1 || o.RouteRevision > MaxInteger || !digest.MatchString(o.RouteFingerprint) || !digest.MatchString(o.BindingID) {
		return ErrInvalid
	}
	_, offset := o.ObservedAt.Zone()
	if offset != 0 || o.Kind == WorkerEmailKind && o.EntryVersion != WorkerEmailVersion || o.Kind == RelaySMTPKind && o.EntryVersion != RelaySMTPVersion || o.Kind != WorkerEmailKind && o.Kind != RelaySMTPKind {
		return ErrInvalid
	}
	type wire Origin
	raw, err := json.Marshal(wire(o))
	if err != nil || len(raw) > OriginMaxBytes {
		return ErrInvalid
	}
	return nil
}

// ValidateBinding requires the caller's independently computed immutable
// source/generation/address/claim/mailbox/owner binding. The entry must precede
// the accepted message, never a later status read or repair timestamp.
func (o Origin) ValidateBinding(bindingID string, receivedAt time.Time) error {
	if o.Validate() != nil || o.BindingID != bindingID || receivedAt.IsZero() || o.ObservedAt.After(receivedAt) {
		return ErrInvalid
	}
	return nil
}

func (o Origin) Equal(other Origin) bool {
	return o.Schema == other.Schema && o.Kind == other.Kind && o.EntryVersion == other.EntryVersion && o.EventID == other.EventID && o.ObservedAt.Equal(other.ObservedAt) && o.RouteRevision == other.RouteRevision && o.RouteFingerprint == other.RouteFingerprint && o.BindingID == other.BindingID
}

// UnmarshalJSON refuses omitted, duplicated, folded, unknown and null fields.
// SourceMessage separately rejects an explicitly null optional origin, because
// encoding/json bypasses this method when a pointer receives JSON null.
func (o *Origin) UnmarshalJSON(raw []byte) error {
	if o == nil || len(raw) > OriginMaxBytes {
		return ErrInvalid
	}
	fields := map[string]bool{"schema": true, "kind": true, "entry_version": true, "event_id": true, "observed_at": true, "route_revision": true, "route_fingerprint": true, "binding_id": true}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err = decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || !fields[name] || seen[name] {
			return ErrInvalid
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return ErrInvalid
		}
		if name == "observed_at" {
			var stamp string
			if json.Unmarshal(value, &stamp) != nil || len(stamp) < 20 || len(stamp) > 30 || stamp[len(stamp)-1] != 'Z' {
				return ErrInvalid
			}
		}
		seen[name] = true
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') || len(seen) != len(fields) {
		return ErrInvalid
	}
	if _, err = decoder.Token(); err != io.EOF {
		return ErrInvalid
	}
	type wire Origin
	var value wire
	if json.Unmarshal(raw, &value) != nil || Origin(value).Validate() != nil {
		return ErrInvalid
	}
	*o = Origin(value)
	return nil
}
