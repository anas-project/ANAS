// TEST_CASES: MAILMOD-T-116
package store

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// These are controlled typed records. They prove no real DMS, PG, LDAP or
// receiving surface; the actual zero-row reservation/consume contract is separate.
func directReceivingTestFixture(t *testing.T) (directorymail.TransferRecord, *sourceproof.NativeReceivingEvidence, *sourceproof.NativeReceivingPolicy) {
	t.Helper()
	id := "10000000-0000-4000-8000-000000000001"
	claim := "20000000-0000-4000-8000-000000000002"
	r := directorymail.TransferRecord{OperationID: id, FromMailbox: id, FromOwner: id, Address: "old@example.test", FromClaimVersion: claim, RemainingDefault: "remaining@example.test"}
	p := Projection{Mailbox: Mailbox{ID: id, OwnerAnchor: id, ProtocolLogin: "mbx_" + strings.Repeat("b", 32), StorageRef: "store_" + strings.Repeat("c", 32)}, Revision: id, Fingerprint: strings.Repeat("a", 64), Epoch: 1,
		Resource: identity.MailboxResource{ID: id, OwnerAnchor: id, Version: id, DefaultAddress: r.RemainingDefault, Addresses: []identity.AddressResource{{Address: r.RemainingDefault, Version: id, State: "active", OperationState: "complete"}}}, Applied: true}
	native := receivingTestEvidence(t, p, r)
	policy := receivingTestPolicy(native)
	policy.ReceivingMode = "direct"
	return r, native, policy
}
func TestDirectReceivingUnionRequiresProtectedModeAndExplicitHistory(t *testing.T) {
	r, native, policy := directReceivingTestFixture(t)
	raw, err := receivingUnionForPolicy(policy, []withdrawalSourceVersion{}, native, nil, r)
	if err != nil {
		t.Fatal("new direct union", err)
	}
	out, err := decodeReceivingUnion(raw, r)
	if err != nil || out.Schema != directReceivingUnionSchema || out.ReceivingKind != directReceivingKind || string(out.OriginalSources) != "[]" || out.Sources == nil || !receivingPolicyMatchesUnion(policy, out) {
		t.Fatal("complete direct union unavailable", err)
	}
	cloud := policy.Clone()
	cloud.ReceivingMode = ""
	for _, p := range []*sourceproof.NativeReceivingPolicy{nil, &cloud} {
		if _, err := receivingUnionForPolicy(p, []withdrawalSourceVersion{}, native, nil, r); err == nil {
			t.Fatal("empty array selected its own direct authority")
		}
		if receivingPolicyMatchesUnion(p, out) {
			t.Fatal("direct union consumed without protected direct mode")
		}
	}
	if receivingSourceCountMatchesPolicy(policy, 1) {
		t.Fatal("direct declaration accepted a cloud member")
	}
	for _, old := range [][]byte{[]byte("[]"), []byte("null"), []byte(`{"schema":"anas.address-withdrawal-receiving-union/v1","sources":[],"original_sources":[]}`)} {
		if _, err := receivingUnionForPolicy(policy, []withdrawalSourceVersion{}, native, old, r); err == nil {
			t.Fatal("legacy empty source history promoted to direct")
		}
	}
	for _, name := range []string{"sources-null", "sources-omitted", "original-null", "original-omitted", "original-native-null", "kind-omitted", "v1-empty", "wrong-original-operation", "same-address", "missing-queue"} {
		t.Run(name, func(t *testing.T) {
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "sources-null":
				fields["sources"] = nil
			case "sources-omitted":
				delete(fields, "sources")
			case "original-null":
				fields["original_sources"] = nil
			case "original-omitted":
				delete(fields, "original_sources")
			case "original-native-null":
				fields["original_native"] = nil
			case "kind-omitted":
				delete(fields, "receiving_kind")
			case "v1-empty":
				fields["schema"] = "anas.address-withdrawal-receiving-union/v1"
				delete(fields, "receiving_kind")
			case "wrong-original-operation":
				fields["original_native"].(map[string]any)["scope"].(map[string]any)["operation_id"] = "30000000-0000-4000-8000-000000000003"
			case "same-address":
				fields["native"].(map[string]any)["scope"].(map[string]any)["address"] = r.RemainingDefault
			case "missing-queue":
				fields["native"].(map[string]any)["contracts"] = []any{}
			}
			changed, _ := json.Marshal(fields)
			if _, err := decodeReceivingUnion(changed, r); err == nil {
				t.Fatal("incomplete or relabeled history admitted")
			}
		})
	}
}
func TestDirectReceivingRefreshPreservesOriginalAndMonotonicEvidence(t *testing.T) {
	r, native, policy := directReceivingTestFixture(t)
	raw, err := receivingUnionForPolicy(policy, []withdrawalSourceVersion{}, native, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	first, err := decodeReceivingUnion(raw, r)
	if err != nil {
		t.Fatal(err)
	}
	next := *native
	next.Sequence++
	next.RetainedUnknownAdmissions++
	next.CheckedAt = next.CheckedAt.Add(time.Millisecond)
	refreshed, err := receivingUnionForPolicy(policy, []withdrawalSourceVersion{}, &next, raw, r)
	if err != nil {
		t.Fatal(err)
	}
	current, err := decodeReceivingUnion(refreshed, r)
	if err != nil || !reflect.DeepEqual(first.OriginalNative, current.OriginalNative) || string(first.OriginalSources) != string(current.OriginalSources) || current.Native.Sequence != next.Sequence {
		t.Fatal("original native history changed", err)
	}
	if receivingRefreshOrder(refreshed, native) == nil {
		t.Fatal("v2 time/sequence regression admitted")
	}
	changed := next
	changed.ConfigurationSHA256 = strings.Repeat("d", 64)
	changed.CheckedAt = changed.CheckedAt.Add(time.Millisecond)
	if receivingRefreshOrder(refreshed, &changed) == nil {
		t.Fatal("same generation changed native configuration")
	}
	changed = next
	changed.Sequence--
	changed.RetainedUnknownAdmissions--
	changed.CheckedAt = changed.CheckedAt.Add(time.Millisecond)
	if receivingRefreshOrder(refreshed, &changed) == nil {
		t.Fatal("later clock erased native sequence")
	}
	drift := policy.Clone()
	drift.ConfigurationSHA256 = strings.Repeat("d", 64)
	if receivingPolicyMatchesUnion(&drift, current) {
		t.Fatal("current protected configuration drift ignored")
	}
	// Refresh may replace a stale current receipt, but never renew its first receipt.
	stale := first
	stale.Native.CheckedAt = stale.Native.CheckedAt.Add(-2 * time.Minute)
	stale.Native.Contracts = append([]sourceproof.NativeQueueWitness(nil), stale.Native.Contracts...)
	stale.Native.Contracts[0].CheckedAt = stale.Native.CheckedAt
	original := stale.Native
	stale.OriginalNative = &original
	staleRaw, _ := json.Marshal(stale)
	refreshed, err = receivingUnionForPolicy(policy, []withdrawalSourceVersion{}, &next, staleRaw, r)
	if err != nil {
		t.Fatal("fresh independent observation could not replace stale current evidence", err)
	}
	current, err = decodeReceivingUnion(refreshed, r)
	if err != nil || !current.OriginalNative.CheckedAt.Equal(original.CheckedAt) {
		t.Fatal("historical original time renewed", err)
	}
}
func TestDirectReceivingDoesNotRelaxCloudUnion(t *testing.T) {
	r, native, policy := directReceivingTestFixture(t)
	policy.ReceivingMode = ""
	id := r.OperationID
	hash := strings.Repeat("a", 64)
	sources := []withdrawalSourceVersion{{SourceID: id, Generation: id, Fingerprint: hash, IdentityFingerprint: hash, ClosedBindings: []IngressRouteBinding{}}}
	raw, err := receivingUnionForPolicy(policy, sources, native, nil, r)
	if err != nil {
		t.Fatal("original cloud union writer changed", err)
	}
	out, err := decodeReceivingUnion(raw, r)
	if err != nil || out.Schema != "anas.address-withdrawal-receiving-union/v1" || out.ReceivingKind != "" || !receivingPolicyMatchesUnion(policy, out) {
		t.Fatal("original cloud union changed", err)
	}
	out.Sources = []withdrawalSourceVersion{}
	empty, _ := json.Marshal(out)
	if _, err = decodeReceivingUnion(empty, r); err == nil {
		t.Fatal("v1 zero-cloud history accepted")
	}
	direct := policy.Clone()
	direct.ReceivingMode = "direct"
	if _, err = receivingUnionForPolicy(&direct, []withdrawalSourceVersion{}, native, raw, r); err == nil {
		t.Fatal("cloud history relabeled as native direct")
	}
}
