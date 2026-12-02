// TEST_CASES: MAILMOD-T-116
package directorymail

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func transferDirectoryFixture(t *testing.T) (*managementMemory, *ManagementDirectory, TransferRecord, AccountIntent, string) {
	t.Helper()
	m, d, box := managementFixture(t)
	add := managementRequest(t, d, "alias.add", box, "new@example.test")
	applyManagement(t, d, add)
	remove := managementRequest(t, d, "alias.remove", box, add.Address)
	applyManagement(t, d, remove)
	fact, e := d.InspectTransferClaim(primaryTestOwner, primaryTestGUID, add.Address)
	if e != nil {
		t.Fatal(e)
	}
	owner, _ := newResourceUUID()
	intent := primaryIntent()
	intent.Username = "new"
	intent.PersonDN = "CN=new,OU=People," + primaryTestBase
	reg, e := d.PrepareAccount(owner, add.Address, intent)
	if e != nil {
		t.Fatal(e)
	}
	op, _ := newResourceUUID()
	proof, _ := newResourceUUID()
	record := TransferRecord{Schema: TransferRecordSchema, OperationID: op, ProofID: proof, Actor: primaryTestOwner, Address: add.Address, FromKind: "alias", FromOwner: primaryTestOwner, FromMailbox: box, FromClaimVersion: fact.ClaimVersion, FromMailboxVersion: fact.Mailbox.Version, RemainingDefault: fact.Mailbox.DefaultAddress, ToOwner: owner, ToMailbox: reg.MailboxID, ToCreationOperation: reg.OperationID}
	if !record.Valid() {
		t.Fatal("fixture proof invalid")
	}
	return m, d, record, intent, fact.ManagementVersion
}
func TestTransferDirectoryOneClaimCASAndUnknownReadback(t *testing.T) {
	for _, mode := range []string{"normal", "lost-ack", "revoked", "stale-claim", "wrong-target", "replayed"} {
		t.Run(mode, func(t *testing.T) {
			m, d, p, intent, version := transferDirectoryFixture(t)
			claim, _, _ := AddressClaimDN(primaryTestBase, p.Address)
			// LDAP objectGUID is arbitrary binary held in a Go string. JSON cloning
			// would replace invalid UTF-8 and corrupt the preimage oracle itself.
			saved := map[string]map[string][]string{}
			for dn, row := range m.rows {
				copy := map[string][]string{}
				for name, values := range row {
					if values == nil {
						copy[name] = nil
					} else {
						copy[name] = append([]string{}, values...)
					}
				}
				saved[dn] = copy
			}
			initialWrites := m.modifies
			writer := d
			if mode == "lost-ack" {
				fault := &interruptedManagement{ResourceLDAP: m, memory: m, at: 1, lost: true}
				writer, _ = NewManagementDirectory(fault, primaryTestBase, d.people, d.policy, d.check)
			}
			if mode == "revoked" {
				writer, _ = NewManagementDirectory(m, primaryTestBase, d.people, d.policy, func() error { return ErrDenied })
			}
			if mode == "stale-claim" {
				p.FromClaimVersion, _ = newResourceUUID()
			}
			if mode == "wrong-target" {
				p.ToCreationOperation, _ = newResourceUUID()
			}
			got, e := writer.TransferRetainedClaim(p, primaryTestGUID, version, intent)
			if mode == "revoked" || mode == "stale-claim" || mode == "wrong-target" {
				if e == nil || m.modifies != initialWrites {
					t.Fatal("unproven preimage changed claim")
				}
				return
			}
			if mode == "lost-ack" {
				if !errors.Is(e, ErrUnknown) {
					t.Fatal("lost response did not remain unknown")
				}
				got, e = d.ReadTransferredClaim(p, intent)
			}
			if e != nil || !TransferUUID(got) || m.modifies != initialWrites+1 {
				t.Fatal("single exact claim transition unavailable", e)
			}
			if len(saved) != len(m.rows) {
				t.Fatal("transfer created or deleted a resource")
			}
			for dn, row := range saved {
				if dn != claim && !reflect.DeepEqual(row, m.rows[dn]) {
					t.Fatal("old person/mailbox/default or unrelated resource changed")
				}
			}
			actual := m.rows[claim]
			if first(actual[OwnerAnchorAttribute]) != p.ToOwner || first(actual[MailboxIDAttribute]) != p.ToMailbox || first(actual["anasMailState"]) != "pending" || first(actual["anasMailOperationState"]) != "reserved" {
				t.Fatal("new target not exact pending owner")
			}
			history := actual["anasMailOwnershipHistory"]
			if len(history) != 1 {
				t.Fatal("history absent")
			}
			v, e := ParseTransferRecord(history[0])
			if e != nil || v != p {
				t.Fatal("proof history not exact")
			}
			before := m.modifies
			if _, e = d.TransferRetainedClaim(p, primaryTestGUID, version, intent); e == nil || m.modifies != before {
				t.Fatal("old effect replayed")
			}
			if _, e = d.ReadTransferredClaim(p, intent); e != nil || m.modifies != before {
				t.Fatal("readback wrote directory")
			}
		})
	}
}
func TestTransferDirectoryManagementReceiptIsNotCoincidentalState(t *testing.T) {
	for _, mode := range []string{"exact", "other-operation", "other-actor", "later-operation", "wrong-version"} {
		t.Run(mode, func(t *testing.T) {
			_, d, box := managementFixture(t)
			applyManagement(t, d, managementRequest(t, d, "alias.add", box, "new@example.test"))
			remove := managementRequest(t, d, "alias.remove", box, "new@example.test")
			applyManagement(t, d, remove)
			actor := primaryTestOwner
			switch mode {
			case "other-operation":
				remove.ID, _ = newResourceUUID()
			case "other-actor":
				actor, _ = newResourceUUID()
			case "later-operation":
				applyManagement(t, d, managementRequest(t, d, "alias.add", box, "other@example.test"))
			case "wrong-version":
				remove.Version, _ = newResourceUUID()
			}
			fact, e := d.ObserveTransferManagementResult(primaryTestOwner, primaryTestGUID, "new@example.test", actor, remove)
			if mode == "exact" {
				if e != nil || fact.ClaimState != "retained" {
					t.Fatal("exact original receipt rejected", e)
				}
			} else if e == nil {
				t.Fatal("same address state incorrectly proved original effect")
			}
		})
	}
}
func TestTransferAuthorityWireRequiresExactStepAndShortActualObservation(t *testing.T) {
	now := time.Now().UTC()
	id, _ := newResourceUUID()
	req := TransferAuthorityRequest{Schema: "anas.mail-address-transfer-authority-request/v1", OperationID: id, EffectID: id, Step: "create", ActorGUID: id, PreparationID: id, PortalAuthorizationID: id, ReviewSHA256: strings.Repeat("a", 64), ExpiresAt: now.Add(90 * time.Second)}
	proof := TransferAuthorityResult{Schema: "anas.mail-address-transfer-authority/v1", OperationID: id, EffectID: id, Step: "create", ActorGUID: id, ReviewSHA256: req.ReviewSHA256, CheckedAt: now, ExpiresAt: now.Add(5 * time.Second)}
	for _, mode := range []string{"exact", "old-observation", "extended-expiry", "other-effect", "other-step", "other-review", "future-check", "elapsed-original", "duplicate-json", "unknown-json"} {
		t.Run(mode, func(t *testing.T) {
			r, v := req, proof
			switch mode {
			case "old-observation":
				v.CheckedAt = now.Add(-6 * time.Second)
			case "extended-expiry":
				v.ExpiresAt = now.Add(90 * time.Second)
			case "other-effect":
				v.EffectID, _ = newResourceUUID()
			case "other-step":
				v.Step = "confirm"
			case "other-review":
				v.ReviewSHA256 = strings.Repeat("b", 64)
			case "future-check":
				v.CheckedAt = now.Add(2 * time.Second)
			case "elapsed-original":
				r.ExpiresAt = now.Add(-time.Second)
			}
			if mode == "duplicate-json" || mode == "unknown-json" {
				raw, _ := json.Marshal(r)
				extra := `,"step":"create"}`
				if mode == "unknown-json" {
					extra = `,"admin":true}`
				}
				raw = append(raw[:len(raw)-1], []byte(extra)...)
				var q TransferAuthorityRequest
				if CanonicalTransferJSON(raw, &q) == nil {
					t.Fatal("ambiguous browser proof accepted")
				}
				return
			}
			accepted := r.Valid(now) && v.Matches(r, now)
			if accepted != (mode == "exact") {
				t.Fatal("unexpected authority acceptance", mode)
			}
		})
	}
}
