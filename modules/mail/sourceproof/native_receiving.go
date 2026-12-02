package sourceproof

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
)

// Native proof is a separate component of a receiving-surface union. It does
// not add a new Source.Path, replace CF/forward rules, or assert public DNS/MX.
type NativeRecipientPin struct {
	Address       string `json:"address"`
	Managed       bool   `json:"managed"`
	ClaimVersion  string `json:"claim_version"`
	MailboxID     string `json:"mailbox_id"`
	OwnerAnchor   string `json:"owner_anchor"`
	ProtocolLogin string `json:"protocol_login"`
	StorageRef    string `json:"storage_ref"`
	Revision      string `json:"revision"`
	Fingerprint   string `json:"fingerprint"`
	Epoch         int64  `json:"epoch"`
	Generation    string `json:"generation"`
}

type NativeClosureFact struct {
	Revision        string `json:"revision"`
	Fingerprint     string `json:"fingerprint"`
	Epoch           int64  `json:"epoch"`
	ResourceVersion string `json:"resource_version"`
	ClaimVersion    string `json:"claim_version"`
	State           string `json:"state"`
}

type NativeBinding struct {
	Pin            NativeRecipientPin `json:"pin"`
	FirstSequence  int64              `json:"first_sequence"`
	ClosedSequence *int64             `json:"closed_sequence"`
	ClosedBy       *NativeClosureFact `json:"closed_by,omitempty"`
}

type NativeProcessIdentity struct {
	PID        int    `json:"pid"`
	Birth      string `json:"birth"`
	Executable string `json:"executable"`
	SHA256     string `json:"sha256"`
}

type NativeQueuePeer struct {
	Process       NativeProcessIdentity `json:"process"`
	Master        NativeProcessIdentity `json:"master"`
	Instance      string                `json:"instance"`
	Service       string                `json:"service"`
	RuntimeSHA256 string                `json:"runtime_sha256"`
}

type NativeQueueWitness struct {
	Schema              string          `json:"schema"`
	QueueID             string          `json:"queue_id"`
	WireSHA256          string          `json:"wire_sha256"`
	Sequence            int64           `json:"sequence"`
	Peer                NativeQueuePeer `json:"peer"`
	Arrival             int64           `json:"arrival"`
	MessageBytes        int64           `json:"message_bytes"`
	Recipients          []string        `json:"recipients"`
	NonceSHA256         string          `json:"nonce_sha256"`
	FilteredBodySHA256  string          `json:"filtered_body_sha256"`
	NativeMessageSHA256 string          `json:"native_message_sha256"`
	EnvelopeSHA256      string          `json:"envelope_sha256"`
	EnvelopeRecords     int64           `json:"envelope_records"`
	RecipientRecords    int64           `json:"recipient_records"`
	PostfixVersion      string          `json:"postfix_version"`
	PostcatSHA256       string          `json:"postcat_sha256"`
	PostqueueSHA256     string          `json:"postqueue_sha256"`
	CheckedAt           time.Time       `json:"checked_at"`
}

type NativeReceivingScope struct {
	OperationID      string `json:"operation_id"`
	MailboxID        string `json:"mailbox_id"`
	OwnerAnchor      string `json:"owner_anchor"`
	Address          string `json:"address"`
	ClaimVersion     string `json:"claim_version"`
	RemainingDefault string `json:"remaining_default"`
	Revision         string `json:"revision"`
	Fingerprint      string `json:"fingerprint"`
	Epoch            int64  `json:"epoch"`
	Withdrawn        bool   `json:"withdrawn"`
}
type NativeReceivingEvidence struct {
	Schema                    string                `json:"schema"`
	Scope                     NativeReceivingScope  `json:"scope"`
	Generation                string                `json:"generation"`
	ConfigurationSHA256       string                `json:"configuration_sha256"`
	Domains                   []string              `json:"domains"`
	Services                  []string              `json:"services"`
	CurrentMaster             NativeProcessIdentity `json:"current_master"`
	CurrentRuntimeSHA256      string                `json:"current_runtime_sha256"`
	ContainerInstance         string                `json:"container_instance"`
	InitialQueueBoundary      string                `json:"initial_queue_boundary"`
	Sequence                  int64                 `json:"sequence"`
	RetainedUnknownAdmissions int64                 `json:"retained_unknown_admissions"`
	CompleteStateSHA256       string                `json:"complete_state_sha256"`
	OriginalBindings          []NativeBinding       `json:"original_bindings"`
	RemainingDefault          NativeRecipientPin    `json:"remaining_default"`
	Contracts                 []NativeQueueWitness  `json:"contracts"`
	CheckedAt                 time.Time             `json:"checked_at"`
}

func (NativeReceivingEvidence) String() string     { return "[private native receiving evidence]" }
func (e NativeReceivingEvidence) GoString() string { return e.String() }
func (NativeQueueWitness) String() string          { return "[private native queue contract witness]" }
func (w NativeQueueWitness) GoString() string      { return w.String() }

var nativeProofService = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,120}/(inet|unix|pass)$`)
var nativeProofQueue = regexp.MustCompile(`^[A-Za-z0-9]{5,64}$`)
var nativeProofLogin = regexp.MustCompile(`^mbx_[a-f0-9]{32}$`)
var nativeProofStorage = regexp.MustCompile(`^store_[a-f0-9]{32}$`)

func NativeConfigurationDigest(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func NativeContractKey(peer NativeQueuePeer) string {
	raw, _ := json.Marshal(struct {
		Master                              NativeProcessIdentity
		Instance, Service, Program, Runtime string
	}{peer.Master, peer.Instance, peer.Service, peer.Process.SHA256, peer.RuntimeSHA256})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func nativeProofProcess(p NativeProcessIdentity, program string) bool {
	return p.PID > 1 && len(p.Birth) > 0 && len(p.Birth) < 24 && p.Birth[0] != '0' && strings.Trim(p.Birth, "0123456789") == "" &&
		filepath.IsAbs(p.Executable) && filepath.Base(p.Executable) == program && digest.MatchString(p.SHA256)
}
func (p NativeRecipientPin) ValidManaged(generation string) bool {
	local, domain, ok := strings.Cut(p.Address, "@")
	address, err := directorymail.Address(local, domain)
	return ok && err == nil && address == p.Address && p.Managed && uuid.MatchString(p.ClaimVersion) &&
		uuid.MatchString(p.MailboxID) && uuid.MatchString(p.OwnerAnchor) && uuid.MatchString(p.Revision) &&
		digest.MatchString(p.Fingerprint) && nativeProofLogin.MatchString(p.ProtocolLogin) && nativeProofStorage.MatchString(p.StorageRef) &&
		p.Epoch > 0 && p.Generation == generation
}
func (s NativeReceivingScope) Validate() error {
	for _, value := range []string{s.OperationID, s.MailboxID, s.OwnerAnchor, s.ClaimVersion, s.Revision} {
		if !uuid.MatchString(value) {
			return ErrInvalid
		}
	}
	if !digest.MatchString(s.Fingerprint) || s.Epoch < 1 || s.Address == s.RemainingDefault {
		return ErrInvalid
	}
	for _, value := range []string{s.Address, s.RemainingDefault} {
		local, domain, ok := strings.Cut(value, "@")
		address, err := directorymail.Address(local, domain)
		if !ok || err != nil || address != value {
			return ErrInvalid
		}
	}
	return nil
}

// This validates a receipt obtained from the authenticated DMS readback. It is
// not a public JSON admission endpoint; external caller data is never promoted.
func (e NativeReceivingEvidence) Validate() error {
	s := e.Scope
	if e.Schema != "anas.native-receiving-evidence/v1" || s.Validate() != nil || !uuid.MatchString(e.Generation) ||
		!digest.MatchString(e.ConfigurationSHA256) || !digest.MatchString(e.CompleteStateSHA256) ||
		!digest.MatchString(e.CurrentRuntimeSHA256) || !nativeProofProcess(e.CurrentMaster, "master") ||
		!strings.HasPrefix(e.ContainerInstance, "pid:[") || len(e.ContainerInstance) > 128 ||
		e.InitialQueueBoundary != "pre-start-empty-or-virgin" || e.Sequence < 0 || e.Sequence > MaxInteger ||
		e.RetainedUnknownAdmissions != e.Sequence || len(e.Domains) < 1 || len(e.Domains) > 100 ||
		len(e.Services) < 1 || len(e.Services) > 8 || len(e.Contracts) < len(e.Services) || len(e.Contracts) > 128 ||
		len(e.OriginalBindings) < 1 || len(e.OriginalBindings) > 32768 || e.CheckedAt.IsZero() {
		return ErrInvalid
	}
	for i, domain := range e.Domains {
		canonical, err := directorymail.Domain(domain, "")
		if err != nil || canonical != domain || i > 0 && e.Domains[i-1] >= domain {
			return ErrInvalid
		}
	}
	for i, service := range e.Services {
		if !nativeProofService.MatchString(service) || i > 0 && e.Services[i-1] >= service {
			return ErrInvalid
		}
	}
	for _, address := range []string{s.Address, s.RemainingDefault} {
		_, domain, _ := strings.Cut(address, "@")
		if !slices.Contains(e.Domains, domain) {
			return ErrInvalid
		}
	}
	remaining := e.RemainingDefault
	if !remaining.ValidManaged(e.Generation) || remaining.Address != s.RemainingDefault || remaining.MailboxID != s.MailboxID ||
		remaining.OwnerAnchor != s.OwnerAnchor || remaining.Revision != s.Revision || remaining.Fingerprint != s.Fingerprint || remaining.Epoch != s.Epoch {
		return ErrInvalid
	}
	seenBindings := map[string]bool{}
	exactClaim := false
	for _, binding := range e.OriginalBindings {
		pin := binding.Pin
		key := NativeConfigurationDigest(pin)
		if seenBindings[key] || !pin.ValidManaged(e.Generation) || pin.Address != s.Address || pin.MailboxID != s.MailboxID ||
			pin.OwnerAnchor != s.OwnerAnchor || pin.ProtocolLogin != remaining.ProtocolLogin || pin.StorageRef != remaining.StorageRef ||
			binding.FirstSequence < 1 || binding.FirstSequence > e.Sequence+1 ||
			binding.ClosedSequence != nil && (*binding.ClosedSequence < binding.FirstSequence-1 || *binding.ClosedSequence > e.Sequence) ||
			s.Withdrawn && binding.ClosedSequence == nil {
			return ErrInvalid
		}
		seenBindings[key] = true
		if !s.Withdrawn && binding.ClosedSequence == nil && pin.ClaimVersion == s.ClaimVersion {
			exactClaim = true
		}
		if close := binding.ClosedBy; close != nil {
			if binding.ClosedSequence == nil || !uuid.MatchString(close.Revision) || !digest.MatchString(close.Fingerprint) || close.Epoch < pin.Epoch ||
				!uuid.MatchString(close.ResourceVersion) || close.State != "active" && close.State != "retained" && close.State != "absent" ||
				close.State == "absent" && close.ClaimVersion != "" || close.State != "absent" && !uuid.MatchString(close.ClaimVersion) {
				return ErrInvalid
			}
			if s.Withdrawn && close.State == "retained" && close.ClaimVersion == s.ClaimVersion {
				exactClaim = true
			}
		}
	}
	if !exactClaim {
		return ErrInvalid
	}
	seen, current := map[string]bool{}, map[string]bool{}
	for _, witness := range e.Contracts {
		peer := witness.Peer
		key := NativeContractKey(peer)
		if witness.Schema != "anas.native-postfix-queue-rewrite/v1" || seen[key] || !nativeProofQueue.MatchString(witness.QueueID) ||
			!digest.MatchString(witness.WireSHA256) || witness.Sequence < 1 || witness.Sequence > e.Sequence ||
			!nativeProofProcess(peer.Process, "smtpd") || !nativeProofProcess(peer.Master, "master") || !digest.MatchString(peer.RuntimeSHA256) ||
			!slices.Contains(e.Services, peer.Service) || len(witness.Recipients) < 1 || len(witness.Recipients) > 100 ||
			witness.Arrival < 1 || witness.MessageBytes < 1 || witness.MessageBytes > 26<<20 ||
			witness.PostfixVersion != "3.10.13" || !digest.MatchString(witness.PostcatSHA256) || !digest.MatchString(witness.PostqueueSHA256) ||
			!digest.MatchString(witness.EnvelopeSHA256) || witness.EnvelopeRecords < 1 || witness.EnvelopeRecords > 8192 || witness.RecipientRecords < int64(len(witness.Recipients)) || witness.RecipientRecords > 300 ||
			!digest.MatchString(witness.NonceSHA256) || !digest.MatchString(witness.FilteredBodySHA256) || !digest.MatchString(witness.NativeMessageSHA256) ||
			witness.CheckedAt.IsZero() || witness.CheckedAt.After(e.CheckedAt) {
			return ErrInvalid
		}
		for i, target := range witness.Recipients {
			if target == "" || len(target) > 320 || strings.ContainsAny(target, "\x00\r\n<>") || i > 0 && witness.Recipients[i-1] >= target {
				return ErrInvalid
			}
		}
		seen[key] = true
		if peer.Master == e.CurrentMaster && peer.RuntimeSHA256 == e.CurrentRuntimeSHA256 && peer.Instance == e.ContainerInstance {
			current[peer.Service] = true
		}
	}
	for _, service := range e.Services {
		if !current[service] {
			return ErrInvalid
		}
	}
	return nil
}
func (e NativeReceivingEvidence) FreshAt(now time.Time) bool {
	return e.Validate() == nil && !now.IsZero() && !e.CheckedAt.After(now.Add(time.Second)) && now.Sub(e.CheckedAt) <= 90*time.Second
}

// The current policy is supplied by the protected runtime binding, separately
// from a receipt. An otherwise valid old receipt cannot select its own policy.
type NativeReceivingPolicy struct {
	ReceivingMode       string   `json:"receiving_mode,omitempty"`
	Generation          string   `json:"generation"`
	ConfigurationSHA256 string   `json:"configuration_sha256"`
	Domains             []string `json:"domains"`
	Services            []string `json:"services"`
}

func (p NativeReceivingPolicy) Validate() error {
	if p.ReceivingMode != "" && (p.ReceivingMode != "direct" || !slices.Contains(p.Services, "smtp/inet")) {
		return ErrInvalid
	}
	if !uuid.MatchString(p.Generation) || !digest.MatchString(p.ConfigurationSHA256) || len(p.Domains) < 1 || len(p.Domains) > 100 || len(p.Services) < 1 || len(p.Services) > 8 {
		return ErrInvalid
	}
	for i, domain := range p.Domains {
		actual, err := directorymail.Domain(domain, "")
		if err != nil || actual != domain || i > 0 && p.Domains[i-1] >= domain {
			return ErrInvalid
		}
	}
	for i, service := range p.Services {
		if !nativeProofService.MatchString(service) || i > 0 && p.Services[i-1] >= service {
			return ErrInvalid
		}
	}
	return nil
}
func (p NativeReceivingPolicy) Matches(e *NativeReceivingEvidence) bool {
	return p.Validate() == nil && e != nil && p.Generation == e.Generation && p.ConfigurationSHA256 == e.ConfigurationSHA256 && slices.Equal(p.Domains, e.Domains) && slices.Equal(p.Services, e.Services)
}
func (p NativeReceivingPolicy) Clone() NativeReceivingPolicy {
	p.Domains = slices.Clone(p.Domains)
	p.Services = slices.Clone(p.Services)
	return p
}
