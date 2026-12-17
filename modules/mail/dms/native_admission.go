package dms

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/store"
)

var ErrNativeAdmission = errors.New("native recipient admission unavailable")

// nativeRecipientPin is an intended RCPT snapshot, not an admission receipt.
// Apply's native RCPT-only probe must be able to pin its own Applied=false
// generation. EOM alone requires the exact current Applied=true authority.
type nativeRecipientPin = sourceproof.NativeRecipientPin

type nativeBinding = sourceproof.NativeBinding

type nativeAdmission struct {
	QueueID    string               `json:"queue_id"`
	WireSHA256 string               `json:"wire_sha256"`
	Sequence   int64                `json:"sequence"`
	Recipients []nativeRecipientPin `json:"recipients"`
	Outcome    string               `json:"outcome"`
	Queue      *nativeQueueEvidence `json:"queue,omitempty"`
}

type nativeAdmissionState struct {
	Schema               string              `json:"schema"`
	Config               NativeInboundConfig `json:"config"`
	InitialQueueBoundary string              `json:"initial_queue_boundary"`
	Sequence             int64               `json:"sequence"`
	Bindings             []nativeBinding     `json:"bindings"`
	Admissions           []nativeAdmission   `json:"admissions"`
}

func nativePin(p store.Projection, address, version, generation string) nativeRecipientPin {
	return nativeRecipientPin{Address: address, Managed: true, ClaimVersion: version, MailboxID: p.Mailbox.ID,
		OwnerAnchor: p.Mailbox.OwnerAnchor, ProtocolLogin: p.Mailbox.ProtocolLogin,
		StorageRef: p.Mailbox.StorageRef, Revision: p.Revision, Fingerprint: p.Fingerprint,
		Epoch: p.Epoch, Generation: generation}
}

func nativePinKey(p nativeRecipientPin) string {
	raw, _ := json.Marshal(p)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func nativeDesired(state diskState, generation string) (map[string]nativeRecipientPin, error) {
	out := map[string]nativeRecipientPin{}
	for _, box := range state.Boxes {
		if !canonicalProjection(box.Projection) {
			return nil, ErrNativeAdmission
		}
		for _, address := range box.Projection.Resource.Addresses {
			if state.NativeAdmission == nil || !nativeManagedAddress(address.Address, &state.NativeAdmission.Config) {
				return nil, ErrNativeAdmission
			}
			if address.State != "active" {
				continue
			}
			if _, duplicate := out[address.Address]; duplicate {
				return nil, ErrNativeAdmission
			}
			out[address.Address] = nativePin(box.Projection, address.Address, address.Version, generation)
		}
	}
	return out, nil
}

func nativePinsEqual(a, b []nativeRecipientPin) bool {
	return slices.Equal(a, b)
}

func nativeStateValid(state diskState) bool {
	n := state.NativeAdmission
	if n == nil {
		return state.Schema == "anas.dms-state/v1"
	}
	if state.Schema != "anas.dms-state/v2" || n.Schema != nativeAdmissionStateSchema ||
		n.Config.Validate() != nil || n.Sequence < 0 || n.Sequence == math.MaxInt64 ||
		n.InitialQueueBoundary != "pre-start-empty-or-virgin" ||
		n.Bindings == nil || n.Admissions == nil || len(n.Bindings) > 32768 ||
		len(n.Admissions) > n.Config.MaxAdmissions {
		return false
	}
	desired, err := nativeDesired(state, n.Config.Generation)
	if err != nil {
		return false
	}
	byKey := map[string]nativeBinding{}
	open := map[string]nativeRecipientPin{}
	for _, b := range n.Bindings {
		key := nativePinKey(b.Pin)
		if _, exists := byKey[key]; exists {
			return false
		}
		box, knownMailbox := state.Boxes[b.Pin.MailboxID]
		if !knownMailbox || box.Projection.Mailbox.OwnerAnchor != b.Pin.OwnerAnchor ||
			box.Projection.Mailbox.ProtocolLogin != b.Pin.ProtocolLogin || box.Projection.Mailbox.StorageRef != b.Pin.StorageRef ||
			!nativeManagedAddress(b.Pin.Address, &n.Config) {
			return false
		}
		if !b.Pin.Managed || b.Pin.Generation != n.Config.Generation || !uuid.MatchString(b.Pin.MailboxID) ||
			!uuid.MatchString(b.Pin.OwnerAnchor) || !uuid.MatchString(b.Pin.ClaimVersion) ||
			!uuid.MatchString(b.Pin.Revision) || !serviceKey.MatchString(b.Pin.Fingerprint) ||
			!login.MatchString(b.Pin.ProtocolLogin) || !storage.MatchString(b.Pin.StorageRef) ||
			b.Pin.Epoch < 1 || b.FirstSequence < 1 || b.FirstSequence > n.Sequence+1 {
			return false
		}
		if b.ClosedSequence != nil {
			if *b.ClosedSequence < b.FirstSequence-1 || *b.ClosedSequence > n.Sequence {
				return false
			}
			if close := b.ClosedBy; close != nil {
				if !uuid.MatchString(close.Revision) || !serviceKey.MatchString(close.Fingerprint) || close.Epoch < b.Pin.Epoch ||
					!uuid.MatchString(close.ResourceVersion) || close.State != "active" && close.State != "retained" && close.State != "absent" ||
					close.State == "absent" && close.ClaimVersion != "" || close.State != "absent" && !uuid.MatchString(close.ClaimVersion) {
					return false
				}
			}
		} else {
			if b.ClosedBy != nil {
				return false
			}
			if _, duplicate := open[b.Pin.Address]; duplicate {
				return false
			}
			open[b.Pin.Address] = b.Pin
		}
		byKey[key] = b
	}
	if !reflect.DeepEqual(open, desired) {
		return false
	}
	queues := map[string]bool{}
	previous := int64(0)
	for _, record := range n.Admissions {
		if !postfixQueueID.MatchString(record.QueueID) || queues[record.QueueID] ||
			!serviceKey.MatchString(record.WireSHA256) || record.Sequence <= previous ||
			record.Sequence > n.Sequence || record.Outcome != "reserved-native-outcome-unknown" ||
			len(record.Recipients) < 1 || len(record.Recipients) > 100 || !nativeQueueWitnessValid(record, &n.Config) {
			return false
		}
		queues[record.QueueID], previous = true, record.Sequence
		for i, pin := range record.Recipients {
			if i > 0 && record.Recipients[i-1].Address >= pin.Address {
				return false
			}
			if !pin.Managed {
				if !nativeExternalPin(pin, &n.Config) {
					return false
				}
				continue
			}
			b, ok := byKey[nativePinKey(pin)]
			if !ok || b.Pin != pin || b.FirstSequence > record.Sequence ||
				b.ClosedSequence != nil && record.Sequence > *b.ClosedSequence ||
				i > 0 && record.Recipients[i-1].Address >= pin.Address {
				return false
			}
		}
	}
	// Admissions whose queue file Postfix removed are released, so the
	// retained list may be shorter than the sequence; sequences never reuse.
	return int64(len(n.Admissions)) <= n.Sequence
}

// Called only by Apply under the original Adapter.mu, before files are changed.
// Closing and replacing the projection share its single atomic state commit.
func (a *Adapter) nativeTransition(state *diskState) error {
	n := state.NativeAdmission
	if a.NativeInbound == nil {
		if n != nil {
			return ErrNativeAdmission
		}
		return nil
	}
	if n == nil || !reflect.DeepEqual(n.Config, *a.NativeInbound) {
		return ErrNativeAdmission
	}
	desired, err := nativeDesired(*state, n.Config.Generation)
	if err != nil {
		return err
	}
	for i := range n.Bindings {
		b := &n.Bindings[i]
		if b.ClosedSequence != nil {
			continue
		}
		if want, ok := desired[b.Pin.Address]; ok && want == b.Pin {
			delete(desired, b.Pin.Address)
			continue
		}
		closed := n.Sequence
		b.ClosedSequence = &closed
		// Record the real successor claim from this same durable Apply. A
		// retained claim has a new version; never rewrite the original RCPT pin.
		projection := state.Boxes[b.Pin.MailboxID].Projection
		close := &sourceproof.NativeClosureFact{Revision: projection.Revision, Fingerprint: projection.Fingerprint, Epoch: projection.Epoch,
			ResourceVersion: projection.Resource.Version, State: "absent"}
		for _, address := range projection.Resource.Addresses {
			if address.Address == b.Pin.Address {
				close.ClaimVersion, close.State = address.Version, address.State
				break
			}
		}
		b.ClosedBy = close
	}
	addresses := make([]string, 0, len(desired))
	for address := range desired {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	for _, address := range addresses {
		pin := desired[address]
		for _, b := range n.Bindings {
			if b.Pin == pin {
				return ErrNativeAdmission
			} // A closed grant never reopens.
		}
		n.Bindings = append(n.Bindings, nativeBinding{Pin: pin, FirstSequence: n.Sequence + 1})
	}
	if !nativeStateValid(*state) {
		return ErrNativeAdmission
	}
	return nil
}

// RCPT reads an atomic-rename snapshot without taking a.mu: Apply/Read hold
// that mutex while their unchanged native probe performs RCPT and QUIT.
// Any parse/version/config mismatch is a temporary failure, never a new pin.
func (a *Adapter) nativeRecipient(address string) (nativeRecipientPin, error) {
	var zero nativeRecipientPin
	if a.NativeInbound == nil || a.NativeInbound.Validate() != nil {
		return zero, ErrNativeAdmission
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission == nil {
		return zero, ErrNativeAdmission
	}
	desired, err := nativeDesired(state, a.NativeInbound.Generation)
	if err != nil {
		return zero, err
	}
	pin, ok := desired[strings.ToLower(address)]
	if ok {
		return pin, nil
	}
	external := nativeRecipientPin{Address: address, Generation: a.NativeInbound.Generation}
	if !nativeExternalPin(external, a.NativeInbound) {
		return zero, ErrNativeAdmission
	}
	return external, nil
}

// reserveNative is the only native admission mutation. Caller pins are private
// Milter RCPT snapshots, never decoded from HTTP or message headers.
func (a *Adapter) reserveNative(queue, wireDigest string, pins []nativeRecipientPin, queueInput ...nativeQueueInput) (nativeAdmission, error) {
	var zero nativeAdmission
	if !postfixQueueID.MatchString(queue) || !serviceKey.MatchString(wireDigest) ||
		len(pins) < 1 || len(pins) > 100 || len(queueInput) > 1 {
		return zero, ErrNativeAdmission
	}
	if len(queueInput) == 1 && !nativeQueueInputValid(queueInput[0], a.NativeInbound) {
		return zero, ErrNativeAdmission
	}
	ordered := slices.Clone(pins)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Address < ordered[j].Address })
	for i := range ordered {
		if i > 0 && ordered[i-1].Address == ordered[i].Address {
			return zero, ErrNativeAdmission
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	state, err := a.load()
	if err != nil || a.NativeInbound == nil || state.NativeAdmission == nil {
		return zero, ErrNativeAdmission
	}
	n := state.NativeAdmission
	for _, record := range n.Admissions {
		if record.QueueID != queue {
			continue
		}
		if record.WireSHA256 != wireDigest || !nativePinsEqual(record.Recipients, ordered) {
			return zero, ErrNativeAdmission
		}
		if len(queueInput) == 1 {
			if record.Queue == nil || record.Queue.Input.FilteredBodySHA256 != queueInput[0].FilteredBodySHA256 ||
				record.Queue.Input.Sender != queueInput[0].Sender || nativeQueueContractKey(record.Queue.Input.Peer) != nativeQueueContractKey(queueInput[0].Peer) {
				return zero, ErrNativeAdmission
			}
		}
		return record, nil
	}
	managed := false
	for _, pin := range ordered {
		if !pin.Managed {
			if !nativeExternalPin(pin, a.NativeInbound) {
				return zero, ErrNativeAdmission
			}
			for _, box := range state.Boxes {
				for _, address := range box.Projection.Resource.Addresses {
					if strings.EqualFold(address.Address, pin.Address) {
						return zero, ErrNativeAdmission
					}
				}
			}
			continue
		}
		managed = true
		box, ok := state.Boxes[pin.MailboxID]
		if !ok || !box.Applied {
			return zero, ErrNativeAdmission
		}
		found := false
		for _, b := range n.Bindings {
			if b.Pin == pin && b.ClosedSequence == nil {
				found = true
			}
		}
		if !found {
			return zero, ErrNativeAdmission
		}
	}
	if !managed {
		return nativeAdmission{QueueID: queue, WireSHA256: wireDigest, Recipients: ordered, Outcome: "external-only-no-native-admission"}, nil
	}
	if len(n.Admissions) >= n.Config.MaxAdmissions || n.Sequence >= math.MaxInt64-1 {
		return zero, ErrNativeAdmission
	}
	n.Sequence++
	record := nativeAdmission{QueueID: queue, WireSHA256: wireDigest, Sequence: n.Sequence,
		Recipients: ordered, Outcome: "reserved-native-outcome-unknown"}
	if len(queueInput) == 1 {
		nonce, err := newIntakeDeliveryToken()
		if err != nil {
			return zero, ErrNativeAdmission
		}
		record.Queue = &nativeQueueEvidence{Input: queueInput[0], Nonce: nonce}
	}
	n.Admissions = append(n.Admissions, record)
	if !nativeStateValid(state) || a.save(state) != nil {
		return zero, ErrNativeAdmission
	}
	a.captureDirect(record)
	return record, nil
}

// This runs from the existing container prepare entrypoint, before supervisord.
// It never drains, deletes or reattributes a legacy queued message.
func (a *Adapter) PrepareNativeAdmission() error {
	return a.prepareNativeAdmission([]string{"/var/mail-state/spool-postfix", "/var/spool/postfix"})
}

func (a *Adapter) prepareNativeAdmission(roots []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.NativeInbound.Validate() != nil {
		return ErrNativeAdmission
	}
	state, err := a.loadState()
	if err != nil {
		return err
	}
	if a.NativeInbound == nil {
		if state.NativeAdmission != nil {
			return ErrNativeAdmission
		}
		return nil
	}
	if state.NativeAdmission != nil {
		if reflect.DeepEqual(state.NativeAdmission.Config, *a.NativeInbound) {
			return nil
		}
		if err := a.archiveDrainedNativeAdmission(state, roots); err != nil {
			return err
		}
		// The old generation is archived; start the new one exactly like a
		// first preparation over the same proven-empty queue.
		state.NativeAdmission = nil
	}
	pending, queueErr := queuePending(roots)
	if pending || queueErr != nil && !virginQueue(a.StateDir, roots) && !recreatedQueueEmpty(a.StateDir, roots) {
		return ErrNativeAdmission
	}
	state.Schema = "anas.dms-state/v2"
	state.NativeAdmission = &nativeAdmissionState{Schema: nativeAdmissionStateSchema,
		Config: *cloneNativeConfig(a.NativeInbound), InitialQueueBoundary: "pre-start-empty-or-virgin",
		Bindings: []nativeBinding{}, Admissions: []nativeAdmission{}}
	if a.nativeTransition(&state) != nil {
		return ErrNativeAdmission
	}
	if os.MkdirAll(a.StateDir, 0700) != nil {
		return ErrNativeAdmission
	}
	return a.save(state)
}

// archiveDrainedNativeAdmission permits a changed native_inbound declaration
// (for example leaving direct receipt for a cloud source) only after the old
// generation is fully drained: no retained admission and an empty Postfix
// queue. The new declaration must use a generation never used before. The old
// native state is kept unchanged under native-history/<generation>.json before
// the new state is written, so a crash between the two steps retries the same
// archive. Otherwise startup refuses and Core keeps the previous deployment.
func (a *Adapter) archiveDrainedNativeAdmission(state diskState, roots []string) error {
	old := state.NativeAdmission
	if !nativeStateValid(state) || old.Config.Generation == a.NativeInbound.Generation || len(old.Admissions) != 0 {
		return ErrNativeAdmission
	}
	pending, queueErr := queuePending(roots)
	if pending || queueErr != nil && !recreatedQueueEmpty(a.StateDir, roots) {
		return ErrNativeAdmission
	}
	dir := filepath.Join(a.StateDir, nativeHistoryDir)
	if _, err := os.Lstat(filepath.Join(dir, a.NativeInbound.Generation+".json")); !errors.Is(err, os.ErrNotExist) {
		return ErrNativeAdmission
	}
	raw, err := json.Marshal(old)
	if err != nil {
		return ErrNativeAdmission
	}
	path := filepath.Join(dir, old.Config.Generation+".json")
	if existing, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(existing, raw) {
			return ErrNativeAdmission
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return ErrNativeAdmission
	}
	if os.MkdirAll(dir, 0700) != nil || atomicFile(path, raw, 0600) != nil {
		return ErrNativeAdmission
	}
	return nil
}

const nativeHistoryDir = "native-history"

func nativeTarget(pin nativeRecipientPin) string { return pin.ProtocolLogin + "@" + ProtocolRealm }

func nativeEnvelopeAddress(value string) (string, error) {
	if len(value) < 3 || value[0] != '<' || value[len(value)-1] != '>' {
		return "", ErrNativeAdmission
	}
	address := value[1 : len(value)-1]
	if strings.ContainsAny(address, "\x00\r\n<> ") || strings.HasSuffix(strings.ToLower(address), "@"+ProtocolRealm) {
		return "", ErrNativeAdmission
	}
	return address, nil
}

// Native v2 state is never silently written back by a disabled/old adapter.
func (a *Adapter) nativeStateConfiguration(state diskState) bool {
	if !nativeStateValid(state) {
		return false
	}
	if state.NativeAdmission == nil {
		return true
	} // Preparation performs the explicit migration.
	return a.NativeInbound != nil && reflect.DeepEqual(state.NativeAdmission.Config, *a.NativeInbound)
}

// Exact private domain coverage is supplied by the managed mailbox policy.
// Missing an active alias is never enough to classify a recipient as external.
func nativeExternalPin(pin nativeRecipientPin, c *NativeInboundConfig) bool {
	if c == nil || pin.Managed || pin.Generation != c.Generation ||
		pin != (nativeRecipientPin{Address: pin.Address, Generation: c.Generation}) {
		return false
	}
	local, domain, ok := strings.Cut(pin.Address, "@")
	if !ok || local == "" || domain == "" || len(pin.Address) > 254 ||
		strings.ContainsAny(pin.Address, "\x00\r\n<> ") {
		return false
	}
	domain = strings.ToLower(domain)
	if domain == ProtocolRealm || domain == c.SMTPHost || domain == "localhost" || strings.HasPrefix(domain, "localhost.") {
		return false
	}
	if normalized, err := directorymail.Domain(domain, ""); err != nil || normalized != domain {
		return false
	}
	for _, char := range pin.Address {
		if char < 32 || char == 127 {
			return false
		}
	}
	for _, managed := range c.Domains {
		if domain == managed {
			return false
		}
	}
	return true
}

func nativeManagedAddress(address string, c *NativeInboundConfig) bool {
	if c == nil {
		return false
	}
	local, domain, ok := strings.Cut(address, "@")
	if !ok {
		return false
	}
	canonical, err := directorymail.Address(local, domain)
	if err != nil || canonical != address {
		return false
	}
	return slices.Contains(c.Domains, domain)
}
