package directorymail

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-ldap/ldap/v3"
)

func ldapEntry(row map[string][]string) *ldap.Entry { return ldap.NewEntry("CN=x", row) }

func defaultSwapFixture(t *testing.T) (*managementMemory, *ManagementDirectory, string) {
	t.Helper()
	m, d, _ := managementFixture(t)
	box := applyManagement(t, d, managementRequest(t, d, "additional.create", "", "project@example.test")).MailboxID
	applyManagement(t, d, managementRequest(t, d, "alias.add", box, "team@example.test"))
	return m, d, box
}

func assertDefault(t *testing.T, d *ManagementDirectory, box, want, demoted string) {
	t.Helper()
	view, err := d.View(primaryTestOwner, primaryTestGUID)
	if err != nil || view.Pending != nil {
		t.Fatal("not converged", err)
	}
	for _, b := range view.Boxes {
		if b.ID == box && b.DefaultAddress != want {
			t.Fatal("default not switched", b.DefaultAddress)
		}
	}
	found := 0
	for _, a := range view.Addresses {
		switch a.Address {
		case want:
			found++
			if a.Kind != "additional" || a.State != "active" || a.Removable {
				t.Fatal("new default", a)
			}
		case demoted:
			found++
			if a.Kind != "alias" || a.State != "active" || !a.Removable || a.MailboxID != box {
				t.Fatal("old default not kept as removable alias", a)
			}
		}
	}
	if found != 2 {
		t.Fatal("addresses missing", view.Addresses)
	}
}

func TestManagementAdditionalDefaultSwapThenOldAddressCanBeRetained(t *testing.T) {
	m, d, box := defaultSwapFixture(t)
	r := managementRequest(t, d, "additional.default", box, "team@example.test")
	result := applyManagement(t, d, r)
	if result.MailboxID != box {
		t.Fatal("mailbox identity changed")
	}
	assertDefault(t, d, box, "team@example.test", "project@example.test")
	if again := applyManagement(t, d, r); again != result {
		t.Fatal("replay changed result")
	}
	person := m.rows["CN=alice,OU=People,"+primaryTestBase]
	if first(person["mail"]) != "alice@example.test" || len(smtpValues(ldapEntry(person), "team@example.test")) != 1 || len(smtpValues(ldapEntry(person), "project@example.test")) != 1 {
		t.Fatal("person addresses changed")
	}
	// The demoted old default is now an ordinary alias: removing it keeps the
	// claim retained (the precondition for a later confirmed transfer).
	applyManagement(t, d, managementRequest(t, d, "alias.remove", box, "project@example.test"))
	dn, _, _ := AddressClaimDN(primaryTestBase, "project@example.test")
	if first(m.rows[dn]["anasMailState"]) != "retained" {
		t.Fatal("old default released")
	}
	// Swapping back is a new intent, not a replay.
	applyManagement(t, d, managementRequest(t, d, "alias.add", box, "project@example.test"))
	applyManagement(t, d, managementRequest(t, d, "additional.default", box, "project@example.test"))
	assertDefault(t, d, box, "project@example.test", "team@example.test")
}

func TestManagementAdditionalDefaultRejectsUnsafeTargets(t *testing.T) {
	m, d, box := defaultSwapFixture(t)
	d.policy.MaxAliases = 10
	_, _, primary := func() (any, any, string) {
		view, _ := d.View(primaryTestOwner, primaryTestGUID)
		for _, b := range view.Boxes {
			if b.Kind == "primary" {
				return nil, nil, b.ID
			}
		}
		return nil, nil, ""
	}()
	applyManagement(t, d, managementRequest(t, d, "alias.add", primary, "self@example.test"))
	applyManagement(t, d, managementRequest(t, d, "alias.add", box, "old@example.test"))
	applyManagement(t, d, managementRequest(t, d, "alias.remove", box, "old@example.test"))
	cases := []struct {
		name, box, address string
		want               error
	}{
		{"primary box default stays read-only", primary, "self@example.test", ErrConflict},
		{"current default", box, "project@example.test", ErrConflict},
		{"retained alias", box, "old@example.test", ErrConflict},
		{"alias of another box", box, "self@example.test", ErrConflict},
		{"unclaimed address", box, "free@example.test", ErrConflict},
		{"protected address", box, "postmaster@example.test", ErrProtected},
	}
	for _, c := range cases {
		before := m.modifies
		_, err := d.Apply(primaryTestOwner, primaryTestGUID, primaryTestOwner, managementRequest(t, d, "additional.default", c.box, c.address))
		if !errors.Is(err, c.want) || m.modifies != before {
			t.Fatal(c.name, err, m.modifies-before)
		}
	}
	if (MailRequest{ID: primaryTestOwner, Version: primaryTestOwner, Action: "additional.default", Address: "x@example.test"}).Valid() {
		t.Fatal("default change without mailbox accepted")
	}
	stale := managementRequest(t, d, "additional.default", box, "team@example.test")
	applyManagement(t, d, managementRequest(t, d, "alias.add", box, "later@example.test"))
	if _, err := d.Apply(primaryTestOwner, primaryTestGUID, primaryTestOwner, stale); !errors.Is(err, ErrConflict) {
		t.Fatal("stale version accepted", err)
	}
}

func TestManagementAdditionalDefaultEveryWriteInterruptionRecovers(t *testing.T) {
	for _, lost := range []bool{false, true} {
		for at := 1; at <= 5; at++ {
			t.Run(fmt.Sprintf("%t/%d", lost, at), func(t *testing.T) {
				m, d, box := defaultSwapFixture(t)
				r := managementRequest(t, d, "additional.default", box, "team@example.test")
				fault := &interruptedManagement{ResourceLDAP: m, memory: m, at: at, lost: lost}
				interrupted, _ := NewManagementDirectory(fault, primaryTestBase, d.people, d.policy, d.check)
				_, _ = interrupted.Apply(primaryTestOwner, primaryTestGUID, primaryTestOwner, r)
				if fault.step < at {
					t.Fatal("fault boundary not reached", fault.step)
				}
				if _, err := d.View(primaryTestOwner, primaryTestGUID); err != nil {
					t.Fatal("pending swap cannot be displayed for recovery", err)
				}
				// A different operation cannot start while the swap is pending.
				_, st, _ := d.primary(primaryTestOwner, primaryTestGUID)
				if st.Pending != nil {
					other := managementRequest(t, d, "alias.add", box, "other@example.test")
					if _, err := d.Apply(primaryTestOwner, primaryTestGUID, primaryTestOwner, other); !errors.Is(err, ErrConflict) {
						t.Fatal("second operation overlapped pending swap", err)
					}
				}
				restarted, _ := NewManagementDirectory(m, primaryTestBase, d.people, d.policy, d.check)
				if result := applyManagement(t, restarted, r); result.MailboxID != box {
					t.Fatal("mailbox identity changed")
				}
				assertDefault(t, restarted, box, "team@example.test", "project@example.test")
			})
		}
	}
}
