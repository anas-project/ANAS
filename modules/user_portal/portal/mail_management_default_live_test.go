// TEST_CASES: MAILMOD-T-084
package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/directorymail"
	mailidentity "github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/go-ldap/ldap/v3"
)

// These tests use the existing, opt-in MAILSCHEMA.INVALID fixture. They prove
// the directory default-address precondition, not cross-person transfer, IAM
// authorization, PostgreSQL projection, delivery or Roundcube readiness.
type liveDefaultFixture struct {
	d                      *LDAPDirectory
	p                      Person
	conn                   *ldap.Conn
	m                      *directorymail.ManagementDirectory
	reader                 *mailidentity.Directory
	adapter                *mailidentity.AddressManager
	box, primary           string
	oldAddress, newAddress string
}

func liveDefault(t *testing.T) *liveDefaultFixture {
	t.Helper()
	d, p, conn, m := liveManagement(t)
	f := &liveDefaultFixture{d: d, p: p, conn: conn, m: m, primary: mustPrimary(t, m, p), oldAddress: "default-" + p.Username + "@mailschema.invalid", newAddress: "next-" + p.Username + "@mailschema.invalid"}
	f.box = liveManageApply(t, m, p, liveManagementRequest(t, m, p, "additional.create", "", f.oldAddress)).MailboxID
	liveManageApply(t, m, p, liveManagementRequest(t, m, p, "alias.add", f.box, f.newAddress))
	groups, err := conn.Search(ldap.NewSearchRequest("CN=Domain Users,CN=Users,"+d.config.BaseDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=group)", []string{"anasIdentityAnchor"}, nil))
	if err != nil || groups == nil || len(groups.Entries) != 1 {
		t.Fatal("default-address allowed group fixture", err)
	}
	cfg := mailidentity.DirectoryConfig{URL: d.config.LDAPURL, BindDN: d.config.LDAPBindDN, BindPassword: d.config.LDAPBindPassword, BaseDN: d.config.BaseDN, UsersDN: d.config.UsersDN, MailDomain: d.config.MailDomain, AllowGroups: []mailidentity.Group{{DN: groups.Entries[0].DN, Anchor: groups.Entries[0].GetAttributeValue("anasIdentityAnchor")}}}
	f.reader, err = mailidentity.NewDirectory(cfg, d.tls)
	if err != nil {
		t.Fatal("default-address read-only binding", err)
	}
	f.adapter, err = mailidentity.NewAddressManager(cfg, mailidentity.AddressConfig{BindDN: d.config.Mail.BindDN, BindPassword: d.config.Mail.BindPassword, Policy: d.config.Mail.Policy}, d.tls)
	if err != nil {
		t.Fatal("default-address restricted binding", err)
	}
	return f
}

func (f *liveDefaultFixture) view(t *testing.T) directorymail.ManagementView {
	t.Helper()
	v, err := f.m.View(f.p.Anchor, f.p.GUID)
	if err != nil {
		t.Fatal("default-address inventory", err)
	}
	return v
}

func (f *liveDefaultFixture) entry(t *testing.T, dn string, attrs ...string) *ldap.Entry {
	t.Helper()
	rows, err := f.conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", attrs, nil))
	if err != nil || rows == nil || len(rows.Entries) != 1 {
		t.Fatal("default-address LDAP evidence", err)
	}
	return rows.Entries[0]
}

func (f *liveDefaultFixture) assertDefault(t *testing.T, oldState string) {
	t.Helper()
	v := f.view(t)
	if v.Pending != nil || v.MailReady || len(v.Boxes) != 2 || len(v.Addresses) != 3 {
		t.Fatal("default-address inventory did not converge")
	}
	foundPrimary, foundBox, foundNew, foundOld := false, false, false, false
	for _, b := range v.Boxes {
		switch b.ID {
		case f.primary:
			foundPrimary = b.Kind == "primary" && b.DefaultAddress == f.p.Email
		case f.box:
			foundBox = b.Kind == "additional" && b.DefaultAddress == f.newAddress
		}
	}
	for _, a := range v.Addresses {
		switch a.Address {
		case f.newAddress:
			foundNew = a.MailboxID == f.box && a.Kind == "additional" && a.State == "active" && !a.Removable
		case f.oldAddress:
			foundOld = a.MailboxID == f.box && a.Kind == "alias" && a.State == oldState && a.Removable == (oldState == "active")
		}
	}
	if !foundPrimary || !foundBox || !foundNew || !foundOld {
		t.Fatal("default, old alias or stable mailbox identity disagrees")
	}
	person := f.entry(t, f.p.DN, "mail", "proxyAddresses")
	if person.GetAttributeValue("mail") != f.p.Email {
		t.Fatal("system main address changed")
	}
	for address, want := range map[string]int{f.newAddress: 1, f.oldAddress: 1} {
		if address == f.oldAddress && oldState == "retained" {
			want = 0
		}
		count := 0
		for _, value := range person.GetAttributeValues("proxyAddresses") {
			if strings.EqualFold(value, "smtp:"+address) {
				count++
			}
		}
		if count != want {
			t.Fatal("person proxy address count", count, want)
		}
	}
	boxDN, err := directorymail.AdditionalMailboxDN(f.d.config.BaseDN, f.box)
	if err != nil {
		t.Fatal(err)
	}
	box := f.entry(t, boxDN, directorymail.MailboxIDAttribute, directorymail.OwnerAnchorAttribute, "anasMailDefaultAddress")
	if box.GetAttributeValue(directorymail.MailboxIDAttribute) != f.box || box.GetAttributeValue(directorymail.OwnerAnchorAttribute) != f.p.Anchor || box.GetAttributeValue("anasMailDefaultAddress") != f.newAddress {
		t.Fatal("raw LDAP mailbox identity or default changed incorrectly")
	}
	for address, kind := range map[string]string{f.newAddress: "additional", f.oldAddress: "alias"} {
		dn, _, err := directorymail.AddressClaimDN(f.d.config.BaseDN, address)
		if err != nil {
			t.Fatal(err)
		}
		claim := f.entry(t, dn, directorymail.MailboxIDAttribute, directorymail.OwnerAnchorAttribute, "anasMailAddress", "anasMailAddressKind", "anasMailState", "anasMailOperationState", "anasMailOwnershipHistory")
		state := "active"
		if address == f.oldAddress {
			state = oldState
		}
		if claim.GetAttributeValue(directorymail.MailboxIDAttribute) != f.box || claim.GetAttributeValue(directorymail.OwnerAnchorAttribute) != f.p.Anchor || claim.GetAttributeValue("anasMailAddress") != address || claim.GetAttributeValue("anasMailAddressKind") != kind || claim.GetAttributeValue("anasMailState") != state || claim.GetAttributeValue("anasMailOperationState") != "complete" || len(claim.GetAttributeValues("anasMailOwnershipHistory")) != 0 {
			t.Fatal("raw LDAP address claim released, moved or inconsistent")
		}
	}
	read, err := f.reader.Mailbox(t.Context(), f.p.Anchor, f.box)
	if err != nil || read.ID != f.box || read.OwnerAnchor != f.p.Anchor || read.Kind != "additional" || read.DefaultAddress != f.newAddress || len(read.Addresses) != 2 {
		t.Fatal("Mail read-only binding disagrees with the saved default", err)
	}
	seen := make(map[string]bool)
	for _, a := range read.Addresses {
		if seen[a.Address] || a.Address != f.newAddress && a.Address != f.oldAddress {
			t.Fatal("Mail read-only binding returned a duplicate or foreign address")
		}
		seen[a.Address] = true
		if a.Address == f.newAddress && (a.Kind != "additional" || a.State != "active") || a.Address == f.oldAddress && (a.Kind != "alias" || a.State != oldState) {
			t.Fatal("Mail read-only binding disagrees with the address claim")
		}
	}
	if !seen[f.newAddress] || !seen[f.oldAddress] {
		t.Fatal("Mail read-only binding omitted a required address")
	}
}

func TestLDAPMailManagementAdditionalDefaultAndRetainedAlias(t *testing.T) {
	f := liveDefault(t)
	r := liveManagementRequest(t, f.m, f.p, "additional.default", f.box, f.newAddress)
	result, err := f.adapter.Apply(t.Context(), f.p.Anchor, f.p.Anchor, r, func() error { return nil })
	if err != nil || result.MailboxID != f.box || result.MailReady {
		t.Fatal("Mail adapter default-address write", err)
	}
	f.assertDefault(t, "active")
	again, err := f.adapter.Apply(t.Context(), f.p.Anchor, f.p.Anchor, r, func() error { return nil })
	if err != nil || again != result {
		t.Fatal("default-address replay changed the result", err)
	}
	liveManageApply(t, f.m, f.p, liveManagementRequest(t, f.m, f.p, "alias.remove", f.box, f.oldAddress))
	f.assertDefault(t, "retained")
	// Retention is only a prerequisite for a future transfer: this test neither
	// performs nor claims to implement MAILMOD-R-068 cross-person transfer.
}

func TestLDAPMailManagementAdditionalDefaultRejectsUnsafeTargets(t *testing.T) {
	for _, scenario := range []string{"primary", "current-default", "other-box-alias", "retained", "other-person-box", "unclaimed", "protected", "stale-version"} {
		t.Run(scenario, func(t *testing.T) {
			f := liveDefault(t)
			box, address, want := f.box, f.newAddress, directorymail.ErrConflict
			var other *liveDefaultFixture
			switch scenario {
			case "primary":
				box = f.primary
			case "current-default":
				address = f.oldAddress
			case "other-box-alias":
				address = "primary-alias-" + f.p.Username + "@mailschema.invalid"
				liveManageApply(t, f.m, f.p, liveManagementRequest(t, f.m, f.p, "alias.add", f.primary, address))
			case "retained":
				liveManageApply(t, f.m, f.p, liveManagementRequest(t, f.m, f.p, "alias.remove", f.box, address))
			case "other-person-box":
				other = liveDefault(t)
				box, address = other.box, other.newAddress
			case "unclaimed":
				address = "unclaimed-" + f.p.Username + "@mailschema.invalid"
			case "protected":
				address, want = "postmaster@mailschema.invalid", directorymail.ErrProtected
			}
			r := liveManagementRequest(t, f.m, f.p, "additional.default", box, address)
			if scenario == "stale-version" {
				liveManageApply(t, f.m, f.p, liveManagementRequest(t, f.m, f.p, "alias.add", f.box, "later-"+f.p.Username+"@mailschema.invalid"))
			}
			before := f.view(t)
			var otherBefore directorymail.ManagementView
			if other != nil {
				otherBefore = other.view(t)
			}
			if _, err := f.adapter.Apply(t.Context(), f.p.Anchor, f.p.Anchor, r, func() error { return nil }); !errors.Is(err, want) {
				t.Fatal("unsafe default-address target accepted", err)
			}
			if !reflect.DeepEqual(before, f.view(t)) || other != nil && !reflect.DeepEqual(otherBefore, other.view(t)) {
				t.Fatal("rejected default-address change mutated the directory")
			}
		})
	}
}

func TestLDAPMailManagementAdditionalDefaultRevokedAuthorization(t *testing.T) {
	f := liveDefault(t)
	r := liveManagementRequest(t, f.m, f.p, "additional.default", f.box, f.newAddress)
	before := f.view(t)
	// The real Mail adapter receives the service's authorization decision.
	// This controlled denial is not a live IAM/session acceptance result.
	if _, err := f.adapter.Apply(t.Context(), f.p.Anchor, f.p.Anchor, r, func() error { return directorymail.ErrDenied }); !errors.Is(err, directorymail.ErrDenied) {
		t.Fatal("revoked authorization accepted", err)
	}
	if !reflect.DeepEqual(before, f.view(t)) {
		t.Fatal("revoked authorization changed the directory")
	}
}

func TestLDAPMailManagementAdditionalDefaultEveryWriteRecovery(t *testing.T) {
	for _, lost := range []bool{false, true} {
		for at := 1; at <= 5; at++ {
			t.Run(fmt.Sprintf("lost-reply-%t/write-%d", lost, at), func(t *testing.T) {
				f := liveDefault(t)
				r := liveManagementRequest(t, f.m, f.p, "additional.default", f.box, f.newAddress)
				fault := &liveManagementFault{ResourceLDAP: f.conn, at: at, lost: lost}
				interrupted, err := directorymail.NewManagementDirectory(fault, f.d.config.BaseDN, f.d.config.UsersDN, f.d.config.Mail.Policy, func() error { return nil })
				if err != nil {
					t.Fatal(err)
				}
				_, firstErr := interrupted.Apply(f.p.Anchor, f.p.GUID, f.p.Anchor, r)
				if fault.step < at {
					t.Fatal("default-address write fault was not reached", fault.step)
				}
				t.Logf("real LDAP write boundary reached: write=%d lost_reply=%t first_apply_failed=%t", at, lost, firstErr != nil)
				pending := f.view(t)
				if pending.Pending != nil {
					if *pending.Pending != r {
						t.Fatal("pending operation no longer identifies the original request")
					}
					other := liveManagementRequest(t, f.m, f.p, "alias.add", f.box, "overlap-"+f.p.Username+"@mailschema.invalid")
					if _, err := f.m.Apply(f.p.Anchor, f.p.GUID, f.p.Anchor, other); !errors.Is(err, directorymail.ErrConflict) {
						t.Fatal("another operation overlapped the pending default change", err)
					}
					if !reflect.DeepEqual(pending, f.view(t)) {
						t.Fatal("overlapping operation mutated the pending change")
					}
				}
				// Actual writes remain in Samba; a new LDAPS bind and coordinator
				// must recover without access to the old wrapper's state.
				f.conn.Close()
				f.conn = liveAddressConnection(t, f.d)
				f.m, err = directorymail.NewManagementDirectory(f.conn, f.d.config.BaseDN, f.d.config.UsersDN, f.d.config.Mail.Policy, func() error { return nil })
				if err != nil {
					t.Fatal(err)
				}
				result := liveManageApply(t, f.m, f.p, r)
				if result.MailboxID != f.box || liveManageApply(t, f.m, f.p, r) != result {
					t.Fatal("recovery or replay changed the stable mailbox")
				}
				f.assertDefault(t, "active")
			})
		}
	}
}
