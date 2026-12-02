package dms

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// TEST_CASES:
// MAILMOD-T-068-NATIVE-ADMISSION: MAILMOD-R-068 — original RCPT pins, Apply's
// RCPT-only intended-generation probe, atomic multi-recipient EOM admission,
// immutable queue-identity retry and durable withdrawal history. These tests
// prove local behavior only; they do not supply a real Postfix queue witness.
func nativeTestConfig() *NativeInboundConfig {
	return &NativeInboundConfig{Schema: nativeAdmissionSchema,
		Generation: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", SMTPHost: "mx.example.net",
		SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1",
		AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{"example.test"}}
}

func nativeFixture(t *testing.T) (*Adapter, ApplyRequest) {
	t.Helper()
	a, in := fixture(t)
	a.NativeInbound = nativeTestConfig()
	spool := filepath.Join(t.TempDir(), "spool")
	for _, name := range []string{"active", "deferred", "hold", "incoming", "maildrop"} {
		if err := os.MkdirAll(filepath.Join(spool, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.prepareNativeAdmission([]string{spool}); err != nil {
		t.Fatal("native pre-start initialization", err)
	}
	return a, in
}

func nativeRequestResource(t *testing.T, in ApplyRequest) ApplyRequest {
	t.Helper()
	sum, _, err := store.ProjectionFingerprint(in.Projection.Resource)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Fingerprint = sum
	return in
}

func TestNativeAdmissionApplyProbeAndEnvelopeFence(t *testing.T) {
	a, in := nativeFixture(t)
	var during nativeRecipientPin
	a.probe = func(_ context.Context, _ map[string]entry) error {
		// Apply still owns a.mu here. RCPT must read its exact durable
		// intended snapshot without deadlocking or admitting DATA.
		var err error
		during, err = a.nativeRecipient(in.Projection.Resource.DefaultAddress)
		if err != nil {
			return err
		}
		current, err := a.load()
		if err != nil || current.Boxes[in.Projection.Mailbox.ID].Applied {
			return ErrNativeAdmission
		}
		return nil
	}
	if receipt, err := a.Apply(t.Context(), in); err != nil || !receipt.Applied {
		t.Fatal("intended RCPT-only probe", receipt, err)
	}
	reserved, err := a.reserveNative("QUEUE12345", strings.Repeat("a", 64), []nativeRecipientPin{during})
	if err != nil || reserved.Sequence != 1 || reserved.Recipients[0] != during ||
		reserved.Outcome != "reserved-native-outcome-unknown" {
		t.Fatal("same binding reservation", reserved, err)
	}

	revision := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	next := nextRequest(t, in, revision)
	a.probe = func(context.Context, map[string]entry) error { return ErrUnavailable }
	if receipt, err := a.Apply(t.Context(), next); err == nil || receipt.Applied {
		t.Fatal("failed Apply reported applied")
	}
	pending, err := a.nativeRecipient(next.Projection.Resource.DefaultAddress)
	if err != nil {
		t.Fatal("intended RCPT pin", err)
	}
	if _, err = a.reserveNative("QUEUE12346", strings.Repeat("b", 64), []nativeRecipientPin{pending}); !errors.Is(err, ErrNativeAdmission) {
		t.Fatal("unapplied generation admitted", err)
	}
	after, err := a.load()
	if err != nil || after.NativeAdmission.Sequence != 1 || len(after.NativeAdmission.Admissions) != 1 {
		t.Fatal("failed Apply or EOM allocated partial admission", err)
	}
	old, err := a.reserveNative("QUEUE12345", strings.Repeat("a", 64), []nativeRecipientPin{during})
	if err != nil || !reflect.DeepEqual(old, reserved) {
		t.Fatal("original queue retry lost original target", err)
	}
	if _, err = a.reserveNative("QUEUE12345", strings.Repeat("a", 64), []nativeRecipientPin{pending}); err == nil {
		t.Fatal("old queue identity rebound to new generation")
	}
}

func TestNativeAdmissionOwnerChangeIsAtomicAcrossRecipients(t *testing.T) {
	a, in := nativeFixture(t)
	in.Projection.Resource.Addresses = append(in.Projection.Resource.Addresses,
		identity.AddressResource{Address: "move@example.test", Kind: "alias", State: "active",
			Version: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", OperationID: in.Projection.Resource.OperationID, OperationState: "complete"})
	in = nativeRequestResource(t, in)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	old, err := a.nativeRecipient("move@example.test")
	if err != nil {
		t.Fatal(err)
	}
	defaultPin, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	external, err := a.nativeRecipient("person@example.org")
	if err != nil || external.Managed {
		t.Fatal("external recipient classification", err)
	}
	if _, err = a.nativeRecipient("absent@example.test"); err == nil {
		t.Fatal("managed-domain miss treated as external")
	}
	for _, bad := range []string{"bad\x00@example.org", "bad\r@example.org", "bad\n@example.org", "bad\t@example.org"} {
		if _, err = a.nativeRecipient(bad); err == nil {
			t.Fatal("control character classified external")
		}
	}

	next := nextRequest(t, in, "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee")
	next.Projection.Resource.Addresses[1].State = "retained"
	next = nativeRequestResource(t, next)
	if _, err = a.Apply(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	newBox := in
	newBox.ExpectedRevision = ""
	p := &newBox.Projection
	p.Mailbox.ID = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	p.Mailbox.OwnerAnchor = "99999999-9999-4999-8999-999999999999"
	p.Mailbox.ProtocolLogin = "mbx_" + strings.Repeat("d", 32)
	p.Mailbox.StorageRef = "store_" + strings.Repeat("e", 32)
	p.Mailbox.RoundcubeKey = "webmail_" + strings.Repeat("f", 32)
	p.Mailbox.DefaultAddress = "move@example.test"
	p.Resource = identity.MailboxResource{ID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, Kind: "primary",
		DefaultAddress: p.Mailbox.DefaultAddress, State: "active", Version: p.Mailbox.ID, OperationID: p.Mailbox.OwnerAnchor,
		OperationState: "complete", Addresses: []identity.AddressResource{{Address: p.Mailbox.DefaultAddress,
			Kind: "primary", State: "active", Version: p.Mailbox.ID, OperationID: p.Mailbox.OwnerAnchor, OperationState: "complete"}}}
	p.Revision = p.Mailbox.OwnerAnchor
	p.Epoch = 1
	newBox = nativeRequestResource(t, newBox)
	if _, err = a.Apply(t.Context(), newBox); err != nil {
		t.Fatal(err)
	}
	if _, err = a.reserveNative("QUEUE22222", strings.Repeat("a", 64), []nativeRecipientPin{old, defaultPin, external}); err == nil {
		t.Fatal("stale member partially admitted or reassigned")
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission.Sequence != 0 || len(state.NativeAdmission.Admissions) != 0 {
		t.Fatal("multi-recipient failure changed admission ledger", err)
	}
	current, err := a.nativeRecipient("move@example.test")
	if err != nil || current.OwnerAnchor == old.OwnerAnchor || nativeTarget(current) == nativeTarget(old) {
		t.Fatal("new owner control invalid", err)
	}
	ok, err := a.reserveNative("QUEUE22223", strings.Repeat("b", 64), []nativeRecipientPin{current, external})
	if err != nil || len(ok.Recipients) != 2 || ok.Sequence != 1 {
		t.Fatal("mixed normal control", err)
	}
	restarted := &Adapter{StateDir: a.StateDir, ConfigDir: a.ConfigDir, CapacityBytes: a.CapacityBytes, NativeInbound: cloneNativeConfig(a.NativeInbound)}
	again, err := restarted.reserveNative("QUEUE22223", strings.Repeat("b", 64), []nativeRecipientPin{current, external})
	if err != nil || !reflect.DeepEqual(ok, again) {
		t.Fatal("restart changed original admission", err)
	}
	if _, err = restarted.reserveNative("QUEUE22223", strings.Repeat("c", 64), []nativeRecipientPin{current, external}); err == nil {
		t.Fatal("queue identity accepted different original bytes")
	}
}

func TestNativeAdmissionLegacyQueueAndCapacity(t *testing.T) {
	a, in := nativeFixture(t)
	a.NativeInbound.MaxAdmissions = 1
	// This is a new isolated fixture generation, not a mutation of live state.
	state, err := a.load()
	if err == nil {
		t.Fatal("configured capacity drift should invalidate prior state", state.Schema)
	}
	a.NativeInbound.MaxAdmissions = 8
	if _, err = a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	pin, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		queue := "QCAP0000" + string(rune('0'+i))
		if _, err = a.reserveNative(queue, strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = a.reserveNative("QCAPOVER1", strings.Repeat("b", 64), []nativeRecipientPin{pin}); err == nil {
		t.Fatal("capacity did not apply retryable backpressure")
	}
	external, err := a.nativeRecipient("other@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.reserveNative("QEXTERNAL", strings.Repeat("c", 64), []nativeRecipientPin{external}); err != nil {
		t.Fatal("native capacity changed unrelated external routing", err)
	}
	b, _ := fixture(t)
	b.NativeInbound = nativeTestConfig()
	spool := filepath.Join(t.TempDir(), "spool")
	for _, name := range []string{"active", "deferred", "hold", "incoming", "maildrop"} {
		if err = os.MkdirAll(filepath.Join(spool, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(spool, "incoming", "legacy"), []byte("original unowned queued entry"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = b.prepareNativeAdmission([]string{spool}); err == nil {
		t.Fatal("unowned legacy queue was adopted")
	}
	if _, err = os.Stat(filepath.Join(spool, "incoming", "legacy")); err != nil {
		t.Fatal("legacy queue was modified")
	}
}

func TestNativeAdmissionClosedBindingsKeepOriginalMailboxIdentity(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	pin, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.reserveNative("QUEUESTABLE1", strings.Repeat("a", 64), []nativeRecipientPin{pin})
	if err != nil {
		t.Fatal(err)
	}
	next := nextRequest(t, in, "dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	next.Projection.Resource.State = "disabled"
	next = nativeRequestResource(t, next)
	if _, err = a.Apply(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	disabled, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal("disabled mailbox must continue receiving", err)
	}
	if _, err = a.reserveNative("QUEUEDISABLED1", strings.Repeat("b", 64), []nativeRecipientPin{disabled}); err != nil {
		t.Fatal("disabled receiving changed", err)
	}
	again, err := a.reserveNative("QUEUESTABLE1", strings.Repeat("a", 64), []nativeRecipientPin{pin})
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatal("closed original binding cannot recover", err)
	}
	path := filepath.Join(a.StateDir, "state.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	state.NativeAdmission.Bindings[0].Pin.ProtocolLogin = "mbx_" + strings.Repeat("f", 32)
	corrupt, err := json.Marshal(state)
	if err != nil || os.WriteFile(path, corrupt, 0600) != nil {
		t.Fatal("isolated corruption fixture", err)
	}
	if _, err = a.load(); err == nil {
		t.Fatal("closed reservation accepted changed stable mailbox target")
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdmissionRejectsCaseFoldedConfigurationKeys(t *testing.T) {
	if nativeUniqueJSON([]byte("{\"schema\":1,\"SCHEMA\":2}")) {
		t.Fatal("case-fold duplicate key accepted")
	}
	c := nativeTestConfig()
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseNativeInbound(string(raw), c.Domains); err != nil || !reflect.DeepEqual(parsed, c) {
		t.Fatal("explicit protected descriptor", err)
	}
	if parsed, err := ParseNativeInbound("", c.Domains); err != nil || parsed != nil {
		t.Fatal("unset descriptor became a native identity")
	}
}
