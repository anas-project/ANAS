// TEST_CASES: MAILMOD-T-015
package sourceproof

import (
	"strings"
	"testing"
	"time"
)

// Controlled typed records test validation only, never actual runtime evidence.
func nativeEvidenceFixture() *NativeReceivingEvidence {
	id := "10000000-0000-4000-8000-000000000001"
	claim := "20000000-0000-4000-8000-000000000002"
	hash := strings.Repeat("a", 64)
	pin := NativeRecipientPin{Address: "old@example.test", Managed: true, ClaimVersion: id, MailboxID: id, OwnerAnchor: id, ProtocolLogin: "mbx_" + strings.Repeat("b", 32), StorageRef: "store_" + strings.Repeat("c", 32), Revision: id, Fingerprint: hash, Epoch: 1, Generation: id}
	remaining := pin
	remaining.Address = "remaining@example.test"
	closed := int64(1)
	now := time.Now().UTC()
	master := NativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: hash}
	peer := NativeQueuePeer{Process: NativeProcessIdentity{PID: 30, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: hash}, Master: master, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: hash}
	evidence := &NativeReceivingEvidence{Schema: "anas.native-receiving-evidence/v1", Scope: NativeReceivingScope{OperationID: id, MailboxID: id, OwnerAnchor: id, Address: pin.Address, ClaimVersion: claim, RemainingDefault: remaining.Address, Revision: id, Fingerprint: hash, Epoch: 1, Withdrawn: true}, Generation: id, ConfigurationSHA256: hash, Domains: []string{"example.test"}, Services: []string{"smtp/inet"}, CurrentMaster: master, CurrentRuntimeSHA256: hash, ContainerInstance: peer.Instance, InitialQueueBoundary: "pre-start-empty-or-virgin", Sequence: 1, RetainedUnknownAdmissions: 1, CompleteStateSHA256: hash, OriginalBindings: []NativeBinding{{Pin: pin, FirstSequence: 1, ClosedSequence: &closed, ClosedBy: &NativeClosureFact{Revision: id, Fingerprint: hash, Epoch: 1, ResourceVersion: id, ClaimVersion: claim, State: "retained"}}}, RemainingDefault: remaining, CheckedAt: now}
	evidence.Contracts = []NativeQueueWitness{{Schema: "anas.native-postfix-queue-rewrite/v1", QueueID: "QUEUEFIXTURE1", WireSHA256: hash, Sequence: 1, Peer: peer, Arrival: 1, MessageBytes: 128, Recipients: []string{pin.ProtocolLogin + "@mailboxes.anas.invalid"}, NonceSHA256: hash, FilteredBodySHA256: hash, NativeMessageSHA256: hash, EnvelopeSHA256: hash, EnvelopeRecords: 9, RecipientRecords: 2, PostfixVersion: "3.10.13", PostcatSHA256: hash, PostqueueSHA256: hash, CheckedAt: now}}
	return evidence
}
func TestNativeReceivingExactClosureAndCurrentPolicy(t *testing.T) {
	for _, mode := range []string{"complete", "no-queue-witness", "missing-closure", "wrong-retained-claim", "unreviewed-queue-version", "incomplete-envelope", "stale"} {
		t.Run(mode, func(t *testing.T) {
			e := nativeEvidenceFixture()
			switch mode {
			case "missing-closure":
				e.OriginalBindings[0].ClosedBy = nil
			case "wrong-retained-claim":
				e.OriginalBindings[0].ClosedBy.ClaimVersion = e.OriginalBindings[0].Pin.ClaimVersion
			case "no-queue-witness":
				// Production deliveries finish before a transfer read; witnesses are optional.
				e.Contracts = []NativeQueueWitness{}
			case "unreviewed-queue-version":
				e.Contracts[0].PostfixVersion = "3.10.1"
			case "incomplete-envelope":
				e.Contracts[0].EnvelopeSHA256 = ""
			case "stale":
				e.CheckedAt = e.CheckedAt.Add(-2 * time.Minute)
				e.Contracts[0].CheckedAt = e.CheckedAt
			}
			if got := e.FreshAt(time.Now().UTC()); got != (mode == "complete" || mode == "no-queue-witness") {
				t.Fatal("typed receiving gate", mode, got)
			}
		})
	}
	e := nativeEvidenceFixture()
	policy := NativeReceivingPolicy{Generation: e.Generation, ConfigurationSHA256: e.ConfigurationSHA256, Domains: e.Domains, Services: e.Services}
	if !policy.Matches(e) {
		t.Fatal("current policy rejected complete typed input")
	}
	changed := policy.Clone()
	changed.ConfigurationSHA256 = strings.Repeat("d", 64)
	if changed.Matches(e) {
		t.Fatal("old receipt selected its own runtime configuration")
	}
	changed = policy.Clone()
	changed.Generation = e.Scope.ClaimVersion
	if changed.Matches(e) {
		t.Fatal("generation replacement kept stale receipt authority")
	}
	changed = policy.Clone()
	changed.Domains[0] = "other.example.test"
	if !policy.Matches(e) || changed.Matches(e) {
		t.Fatal("policy copy aliases caller-owned slices")
	}
}
