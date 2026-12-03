package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

const nativeAdmissionHeader = "X-ANAS-Native-Admission"

type nativeProcessIdentity = sourceproof.NativeProcessIdentity
type nativeQueuePeer = sourceproof.NativeQueuePeer
type nativeQueueInput struct {
	Peer               nativeQueuePeer         `json:"peer"`
	Sender             string                  `json:"sender"`
	FilteredBodySHA256 string                  `json:"filtered_body_sha256"`
	Direct             *sourceproof.DirectSMTP `json:"direct,omitempty"`
}
type nativeQueueEvidence struct {
	Input   nativeQueueInput    `json:"input"`
	Nonce   string              `json:"nonce"`
	Witness *nativeQueueWitness `json:"witness,omitempty"`
}
type nativeQueueWitness = sourceproof.NativeQueueWitness

func nativeProcessValid(p nativeProcessIdentity, program string) bool {
	return p.PID > 1 && p.Birth != "" && strings.Trim(p.Birth, "0123456789") == "" &&
		filepath.IsAbs(p.Executable) && filepath.Base(p.Executable) == program && serviceKey.MatchString(p.SHA256)
}
func nativeQueueInputValid(in nativeQueueInput, c *NativeInboundConfig) bool {
	return c != nil && nativeProcessValid(in.Peer.Process, "smtpd") && nativeProcessValid(in.Peer.Master, "master") &&
		strings.HasPrefix(in.Peer.Instance, "pid:[") && len(in.Peer.Instance) < 128 &&
		slices.Contains(c.SMTPDServices, in.Peer.Service) && serviceKey.MatchString(in.Peer.RuntimeSHA256) && serviceKey.MatchString(in.FilteredBodySHA256) &&
		(in.Direct == nil || c.ReceivingMode == "direct" && in.Direct.Valid()) &&
		len(in.Sender) <= 320 && !strings.ContainsAny(in.Sender, "\x00\r\n<>")
}
func nativeQueuedRecipients(record nativeAdmission) []string {
	unique := map[string]bool{}
	for _, pin := range record.Recipients {
		target := pin.Address
		if pin.Managed {
			target = nativeTarget(pin)
		}
		unique[target] = true
	}
	out := make([]string, 0, len(unique))
	for target := range unique {
		out = append(out, target)
	}
	slices.Sort(out)
	return out
}
func nativeQueueWitnessValid(record nativeAdmission, c *NativeInboundConfig) bool {
	if record.Queue == nil {
		return true
	} // Existing unknown local reservations are never promoted.
	q := record.Queue
	if !nativeQueueInputValid(q.Input, c) || !serviceKey.MatchString(q.Nonce) {
		return false
	}
	w := q.Witness
	if w == nil {
		return true
	}
	return w.Schema == "anas.native-postfix-queue-rewrite/v1" && w.QueueID == record.QueueID &&
		w.WireSHA256 == record.WireSHA256 && w.Sequence == record.Sequence && w.Peer == q.Input.Peer &&
		w.Arrival > 0 && w.MessageBytes > 0 && w.MessageBytes <= proofMessageMax &&
		slices.Equal(w.Recipients, nativeQueuedRecipients(record)) && w.PostfixVersion == nativePostfixGrammarVersion &&
		serviceKey.MatchString(w.PostcatSHA256) && serviceKey.MatchString(w.PostqueueSHA256) && serviceKey.MatchString(w.EnvelopeSHA256) && w.EnvelopeRecords > 0 && w.RecipientRecords >= int64(len(w.Recipients)) && w.RecipientRecords <= 300 && w.NonceSHA256 == proofDigest([]byte(q.Nonce)) &&
		w.FilteredBodySHA256 == q.Input.FilteredBodySHA256 && serviceKey.MatchString(w.NativeMessageSHA256) && !w.CheckedAt.IsZero()
}
func nativeQueueContractKey(peer nativeQueuePeer) string {
	raw, _ := json.Marshal(struct {
		Master                              nativeProcessIdentity
		Instance, Service, Program, Runtime string
	}{peer.Master, peer.Instance, peer.Service, peer.Process.SHA256, peer.RuntimeSHA256})
	return proofDigest(raw)
}

type nativeQueueEntry struct {
	QueueName    string `json:"queue_name"`
	QueueID      string `json:"queue_id"`
	Arrival      int64  `json:"arrival_time"`
	MessageBytes int64  `json:"message_size"`
	Sender       string `json:"sender"`
	Recipients   []struct {
		Address string `json:"address"`
	} `json:"recipients"`
}

// postqueue's inventory is not an empty-queue or delivery proof. Only a complete
// exact entry, present both before and after the original postcat read, is used.
func nativeQueueEntryFor(raw []byte, record nativeAdmission) (nativeQueueEntry, error) {
	var out nativeQueueEntry
	if record.Queue == nil || len(raw) == 0 || len(raw) > 2<<20 || raw[len(raw)-1] != '\n' {
		return out, ErrNativeAdmission
	}
	found := false
	for _, line := range bytes.Split(raw[:len(raw)-1], []byte{'\n'}) {
		var entry nativeQueueEntry
		if len(line) == 0 || !nativeUniqueJSON(line) || json.Unmarshal(line, &entry) != nil || !postfixQueueID.MatchString(entry.QueueID) {
			return out, ErrNativeAdmission
		}
		if entry.QueueID != record.QueueID {
			continue
		}
		if found || entry.Arrival < 1 || entry.MessageBytes < 1 || entry.MessageBytes > proofMessageMax || entry.Sender != record.Queue.Input.Sender ||
			entry.QueueName != "active" && entry.QueueName != "deferred" && entry.QueueName != "hold" && entry.QueueName != "incoming" {
			return out, ErrNativeAdmission
		}
		targets := make([]string, 0, len(entry.Recipients))
		for _, target := range entry.Recipients {
			targets = append(targets, target.Address)
		}
		slices.Sort(targets)
		for i, target := range targets {
			if !slices.Contains(nativeQueuedRecipients(record), target) || i > 0 && targets[i-1] == target {
				return out, ErrNativeAdmission
			}
		}
		out, found = entry, true
	}
	if !found {
		return out, ErrNativeAdmission
	}
	return out, nil
}

// -bh selects message content without envelope records. The original complete
// queued message stays private; only its digest is persisted. Native Received,
// Date and Message-ID additions do not invalidate a filtered body comparison.
// The unforgeable Milter-added nonce binds these bytes to the original queue ID.
func nativeQueueMessage(raw []byte, record nativeAdmission) (string, error) {
	if record.Queue == nil || len(raw) == 0 || len(raw) > proofMessageMax {
		return "", ErrNativeAdmission
	}
	lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte{'\n'})
	if bytes.IndexByte(lf, '\r') >= 0 {
		return "", ErrNativeAdmission
	}
	canonical := bytes.ReplaceAll(lf, []byte{'\n'}, []byte("\r\n"))
	defer clear(canonical)
	defer clear(lf)
	headers, body, err := splitProofMessage(canonical)
	if err != nil || proofDigest(body) != record.Queue.Input.FilteredBodySHA256 {
		return "", ErrNativeAdmission
	}
	count := 0
	for _, header := range headers {
		name, value, _ := bytes.Cut(header, []byte(":"))
		if bytes.EqualFold(name, []byte(nativeAdmissionHeader)) {
			count++
			if string(bytes.TrimSpace(value)) != record.Queue.Nonce {
				return "", ErrNativeAdmission
			}
		}
	}
	if count != 1 {
		return "", ErrNativeAdmission
	}
	return proofDigest(canonical), nil
}
func nativeQueueRead(ctx context.Context, name string, args ...string) ([]byte, error) {
	limit := int64(2 << 20)
	if name == "/usr/sbin/postcat" {
		limit = proofMessageMax
	} else if name != "/usr/sbin/postqueue" {
		return nil, ErrNativeAdmission
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(work, name, args...)
	cmd.Stderr = io.Discard
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, ErrNativeAdmission
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, limit+1))
	if readErr != nil || int64(len(raw)) > limit {
		cancel()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || int64(len(raw)) > limit {
		clear(raw)
		return nil, ErrNativeAdmission
	}
	return raw, nil
}
func observeNativeQueue(ctx context.Context, record nativeAdmission, tools nativeQueueTools, read func(context.Context, string, ...string) ([]byte, error)) (nativeQueueWitness, error) {
	var zero nativeQueueWitness
	if record.Queue == nil || !postfixQueueID.MatchString(record.QueueID) || tools.PostfixVersion != nativePostfixGrammarVersion || !serviceKey.MatchString(tools.PostcatSHA256) || !serviceKey.MatchString(tools.PostqueueSHA256) {
		return zero, ErrNativeAdmission
	}
	before, err := read(ctx, "/usr/sbin/postqueue", "-j")
	if err != nil {
		return zero, ErrNativeAdmission
	}
	defer clear(before)
	entry, err := nativeQueueEntryFor(before, record)
	if err != nil {
		return zero, err
	}
	envelopeRaw, err := read(ctx, "/usr/sbin/postcat", "-ev", "-q", record.QueueID)
	if err != nil {
		return zero, ErrNativeAdmission
	}
	defer clear(envelopeRaw)
	envelope, err := nativeCompleteQueueEnvelope(envelopeRaw, record, entry)
	if err != nil {
		return zero, err
	}
	message, err := read(ctx, "/usr/sbin/postcat", "-bh", "-q", record.QueueID)
	if err != nil {
		return zero, ErrNativeAdmission
	}
	defer clear(message)
	digest, err := nativeQueueMessage(message, record)
	if err != nil {
		return zero, err
	}
	after, err := read(ctx, "/usr/sbin/postqueue", "-j")
	if err != nil {
		return zero, ErrNativeAdmission
	}
	defer clear(after)
	final, err := nativeQueueEntryFor(after, record)
	if err != nil || !reflect.DeepEqual(entry, final) {
		return zero, ErrNativeAdmission
	}
	return nativeQueueWitness{Schema: "anas.native-postfix-queue-rewrite/v1", QueueID: record.QueueID,
		WireSHA256: record.WireSHA256, Sequence: record.Sequence, Peer: record.Queue.Input.Peer,
		Arrival: entry.Arrival, MessageBytes: entry.MessageBytes, Recipients: nativeQueuedRecipients(record),
		NonceSHA256: proofDigest([]byte(record.Queue.Nonce)), FilteredBodySHA256: record.Queue.Input.FilteredBodySHA256,
		NativeMessageSHA256: digest, EnvelopeSHA256: envelope.SHA256, EnvelopeRecords: envelope.Records, RecipientRecords: envelope.RecipientRecords, PostfixVersion: tools.PostfixVersion, PostcatSHA256: tools.PostcatSHA256, PostqueueSHA256: tools.PostqueueSHA256, CheckedAt: time.Now().UTC()}, nil
}

// Only the real native readback path writes this evidence, into the same atomic
// Adapter state. Missing/fast-delivered/read-failed queues leave every original
// reservation unknown. No queue is drained, held, retried or deleted here.
func (a *Adapter) refreshNativeQueueWitnesses(ctx context.Context) error {
	master, err := nativeMasterIdentity()
	if err != nil {
		return err
	}
	tools, err := nativeQueueToolchain(ctx)
	if err != nil {
		return err
	}
	instance, err := nativeContainerInstance()
	if err != nil {
		return err
	}
	a.mu.Lock()
	state, err := a.load()
	a.mu.Unlock()
	if err != nil || state.NativeAdmission == nil {
		return ErrNativeAdmission
	}
	candidates := map[string]nativeAdmission{}
	for _, record := range state.NativeAdmission.Admissions {
		if record.Queue != nil && record.Queue.Witness == nil && record.Queue.Input.Peer.Master == master && record.Queue.Input.Peer.Instance == instance {
			candidates[record.Queue.Input.Peer.Service] = record
		}
	}
	for _, service := range a.NativeInbound.SMTPDServices {
		record, ok := candidates[service]
		if !ok {
			continue
		}
		witness, readErr := observeNativeQueue(ctx, record, tools, nativeQueueRead)
		if readErr != nil {
			continue
		}
		current, err := nativeMasterIdentity()
		if err != nil || current != master {
			return ErrNativeAdmission
		}
		currentTools, err := nativeQueueToolchain(ctx)
		if err != nil || currentTools != tools {
			return ErrNativeAdmission
		}
		a.mu.Lock()
		currentState, loadErr := a.load()
		if loadErr == nil && currentState.NativeAdmission != nil {
			for i := range currentState.NativeAdmission.Admissions {
				existing := &currentState.NativeAdmission.Admissions[i]
				if existing.QueueID == record.QueueID && reflect.DeepEqual(*existing, record) {
					existing.Queue.Witness = &witness
					if !nativeQueueWitnessValid(*existing, a.NativeInbound) || a.save(currentState) != nil {
						loadErr = ErrNativeAdmission
					}
					break
				}
			}
		}
		a.mu.Unlock()
		if loadErr != nil {
			return ErrNativeAdmission
		}
	}
	return nil
}

func (a *Adapter) nativeRuntimeFingerprint(ctx context.Context) (nativeProcessIdentity, string, error) {
	var zero nativeProcessIdentity
	if a.NativeInbound == nil {
		return zero, "", ErrNativeAdmission
	}
	master, err := nativeMasterIdentity()
	if err != nil {
		return zero, "", err
	}
	tools, err := nativeQueueToolchain(ctx)
	if err != nil {
		return zero, "", err
	}
	seal, err := nativeReadSeal(a.NativeInbound)
	if err != nil || !nativeAfterInstallation(master, seal) {
		return zero, "", ErrNativeAdmission
	}
	static, err := nativeStaticConfiguration(ctx, nativeCommand(command))
	if err != nil || static != seal.ConfigurationSHA256 {
		return zero, "", ErrNativeAdmission
	}
	if _, err = nativeVerifyHooks(ctx, a.NativeInbound, nativeCommand(command)); err != nil {
		return zero, "", err
	}
	configuration, err := command(ctx, "/usr/sbin/postconf", "-M")
	if err != nil {
		return zero, "", err
	}
	overrides, err := command(ctx, "/usr/sbin/postconf", "-P")
	if err != nil {
		return zero, "", err
	}
	protocols, err := command(ctx, "/usr/sbin/postconf", "-xh", "inet_protocols")
	if err != nil {
		return zero, "", err
	}
	interfaces, err := command(ctx, "/usr/sbin/postconf", "-xh", "inet_interfaces")
	if err != nil {
		return zero, "", err
	}
	expected, err := nativeExpectedListeners(configuration, protocols, interfaces)
	if err != nil {
		return zero, "", err
	}
	actual, err := nativeMasterListeners(master)
	if err != nil || !slices.Equal(expected, actual) {
		return zero, "", ErrNativeAdmission
	}
	daemon, err := command(ctx, "/usr/sbin/postconf", "-xh", "daemon_directory")
	daemon = strings.TrimSpace(daemon)
	if err != nil || !filepath.IsAbs(daemon) || strings.ContainsAny(daemon, "\x00\r\n") {
		return zero, "", ErrNativeAdmission
	}
	smtpd, err := nativeExecutableHash(filepath.Join(daemon, "smtpd"))
	if err != nil {
		return zero, "", err
	}
	cleanup, err := nativeExecutableHash(filepath.Join(daemon, "cleanup"))
	if err != nil {
		return zero, "", err
	}
	parameters, err := nativeParameterMap(overrides)
	if err != nil || nativeWorkersMatch(master, seal, parameters, smtpd, cleanup) != nil {
		return zero, "", ErrNativeAdmission
	}
	instance, err := nativeContainerInstance()
	if err != nil {
		return zero, "", err
	}
	after, err := nativeMasterIdentity()
	if err != nil || after != master {
		return zero, "", ErrNativeAdmission
	}
	raw, _ := json.Marshal(struct {
		Master                                                     nativeProcessIdentity
		Instance, Config, Installation, SMTPD, Services, Overrides string
		Tools                                                      nativeQueueTools
		Listeners                                                  []nativeListenerIdentity
	}{
		master, instance, nativeConfigDigest(a.NativeInbound), static, smtpd, configuration, overrides, tools, actual})
	return master, proofDigest(raw), nil
}

func nativeReceivingScope(q NativeAdmissionQuery) sourceproof.NativeReceivingScope {
	return sourceproof.NativeReceivingScope{OperationID: q.OperationID, MailboxID: q.MailboxID, OwnerAnchor: q.OwnerAnchor,
		Address: q.Address, ClaimVersion: q.ClaimVersion, RemainingDefault: q.RemainingDefault, Revision: q.Revision,
		Fingerprint: q.Fingerprint, Epoch: q.Epoch, Withdrawn: q.Withdrawn}
}
func nativeAddressPending(n *nativeAdmissionState, address string) bool {
	for _, record := range n.Admissions {
		for _, pin := range record.Recipients {
			if pin.Address == address {
				return true
			}
		}
	}
	return false
}

func nativeReceivingEvidence(state diskState, q NativeAdmissionQuery, original []nativeBinding, remaining nativeRecipientPin,
	master nativeProcessIdentity, runtimeDigest, instance string, now time.Time) (*sourceproof.NativeReceivingEvidence, error) {
	n := state.NativeAdmission
	if n == nil || !nativeStateValid(state) || !serviceKey.MatchString(runtimeDigest) {
		return nil, ErrNativeAdmission
	}
	// A managed message for the transferring address that Postfix has not yet
	// finished could still be delivered under the old binding: wait for it.
	// The fixed queue rewrite itself is covered by the install seal and the
	// runtime hook/configuration checks, not by a live queue snapshot.
	if nativeAddressPending(n, q.Address) {
		return nil, ErrNativeAdmission
	}
	contracts := map[string]nativeQueueWitness{}
	for _, record := range n.Admissions {
		if record.Queue != nil && record.Queue.Witness != nil && nativeQueueWitnessValid(record, &n.Config) {
			key := nativeQueueContractKey(record.Queue.Input.Peer)
			if _, exists := contracts[key]; !exists {
				contracts[key] = *record.Queue.Witness
			}
		}
	}
	keys := make([]string, 0, len(contracts))
	for key := range contracts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	evidence := &sourceproof.NativeReceivingEvidence{Schema: "anas.native-receiving-evidence/v1", Scope: nativeReceivingScope(q),
		Generation: n.Config.Generation, ConfigurationSHA256: nativeConfigDigest(&n.Config), Domains: slices.Clone(n.Config.Domains), Services: slices.Clone(n.Config.SMTPDServices),
		CurrentMaster: master, CurrentRuntimeSHA256: runtimeDigest, ContainerInstance: instance, InitialQueueBoundary: n.InitialQueueBoundary,
		Sequence: n.Sequence, RetainedUnknownAdmissions: int64(len(n.Admissions)), CompleteStateSHA256: sourceproof.NativeConfigurationDigest(n),
		OriginalBindings: original, RemainingDefault: remaining, Contracts: []nativeQueueWitness{}, CheckedAt: now}
	for _, key := range keys {
		evidence.Contracts = append(evidence.Contracts, contracts[key])
	}
	if evidence.Validate() != nil {
		return nil, ErrNativeAdmission
	}
	return evidence, nil
}
