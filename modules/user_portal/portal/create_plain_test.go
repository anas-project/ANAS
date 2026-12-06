// TEST_CASES: PORTAL-T-006
package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
)

// plainLDAP models only the person subtree: no OU=Addresses,OU=Mail exists.
type plainLDAP struct {
	people         []*ldap.Entry
	adds, modifies int
	addErr         error
	dropAfterAdd   bool
	mailTouches    int
}

func (l *plainLDAP) Search(r *ldap.SearchRequest) (*ldap.SearchResult, error) {
	if strings.Contains(r.BaseDN, "OU=Mail") || !strings.HasPrefix(r.Filter, "(|(sAMAccountName=") {
		l.mailTouches++
		return nil, ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no mail directory"))
	}
	return &ldap.SearchResult{Entries: l.people}, nil
}

func (l *plainLDAP) Add(r *ldap.AddRequest) error {
	if strings.Contains(r.DN, "OU=Mail") {
		l.mailTouches++
		return ldap.NewError(ldap.LDAPResultNoSuchObject, errors.New("no mail directory"))
	}
	l.adds++
	if l.addErr != nil {
		return l.addErr
	}
	if !l.dropAfterAdd {
		e := &ldap.Entry{DN: r.DN}
		for _, a := range r.Attributes {
			if a.Type != "unicodePwd" && a.Type != "pwdLastSet" && a.Type != "cn" {
				e.Attributes = append(e.Attributes, ldap.NewEntryAttribute(a.Type, a.Vals))
			}
		}
		e.Attributes = append(e.Attributes, &ldap.EntryAttribute{Name: "objectGUID", Values: []string{string(make([]byte, 16))}, ByteValues: [][]byte{{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}}})
		for _, a := range e.Attributes {
			if a.ByteValues == nil {
				for _, v := range a.Values {
					a.ByteValues = append(a.ByteValues, []byte(v))
				}
			}
		}
		l.people = append(l.people, e)
	}
	return nil
}

func (l *plainLDAP) Modify(r *ldap.ModifyRequest) error {
	if strings.Contains(r.DN, "OU=Mail") {
		l.mailTouches++
	}
	l.modifies++
	return nil
}

func plainCreation() (*LDAPDirectory, NewAccount, string, []byte) {
	d := &LDAPDirectory{config: Config{BaseDN: "DC=example,DC=com", UsersDN: "OU=People,DC=example,DC=com", AnchorAttribute: "anasIdentityAnchor", MailDomain: "example.com", UPNSuffix: "ad.example.com"}}
	binary := []byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 9, 8, 7, 6, 5, 4}
	anchor, _ := guidString(binary)
	return d, NewAccount{Username: "new-person", Profile: Profile{"New", "Person", "New Person"}, ForceChange: true}, anchor, binary
}

// Option B (2026-12-06): with samba_dc.mail_directory_enabled=false the portal
// creates the person without touching OU=Addresses,OU=Mail.
func TestCreationWithoutMailDirectorySkipsReservation(t *testing.T) {
	d, op, anchor, binary := plainCreation()
	l := &plainLDAP{}
	if got := d.createWithoutMail(l, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "saved" {
		t.Fatalf("result = %q", got)
	}
	if l.adds != 1 || l.modifies != 0 || l.mailTouches != 0 {
		t.Fatalf("adds=%d modifies=%d resource searches=%d", l.adds, l.modifies, l.mailTouches)
	}
	p := l.people[0]
	if p.GetAttributeValue("mail") != "new-person@example.com" || p.GetAttributeValue("anasIdentityAnchor") != anchor || p.GetAttributeValue("userPrincipalName") != "new-person@ad.example.com" {
		t.Fatalf("created person = %+v", p.Attributes)
	}
}

func TestCreationWithoutMailDirectoryRejectsAndNeverClaimsUnconfirmedAdds(t *testing.T) {
	d, op, anchor, binary := plainCreation()
	taken := &plainLDAP{people: []*ldap.Entry{{DN: "CN=other,OU=People,DC=example,DC=com", Attributes: []*ldap.EntryAttribute{{Name: "mail", Values: []string{"new-person@example.com"}, ByteValues: [][]byte{[]byte("new-person@example.com")}}}}}}
	if got := d.createWithoutMail(taken, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "conflict" || taken.adds != 0 {
		t.Fatalf("occupied mail: %q adds=%d", got, taken.adds)
	}
	exists := &plainLDAP{addErr: ldap.NewError(ldap.LDAPResultEntryAlreadyExists, errors.New("exists"))}
	if got := d.createWithoutMail(exists, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "conflict" {
		t.Fatalf("entry exists: %q", got)
	}
	timeout := &plainLDAP{addErr: ldap.NewError(ldap.ErrorNetwork, errors.New("timeout"))}
	if got := d.createWithoutMail(timeout, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "unknown" {
		t.Fatalf("timeout: %q", got)
	}
	lost := &plainLDAP{dropAfterAdd: true}
	if got := d.createWithoutMail(lost, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "unknown" {
		t.Fatalf("unconfirmed add: %q", got)
	}
}

// With the mail directory on, creation still reserves first: a directory that
// has no Mail OU is unavailable and no person is added.
func TestCreationWithMailDirectoryStillRequiresReservation(t *testing.T) {
	d, op, anchor, binary := plainCreation()
	d.config.Mail = &MailDirectoryConfig{Schema: "anas.portal-mail/v1"}
	l := &plainLDAP{}
	if got := d.createWithMail(l, op, anchor, binary, "Aa1!secret", "new-person@example.com", "new-person@ad.example.com"); got != "unavailable" || l.adds != 0 {
		t.Fatalf("reservation path: %q adds=%d", got, l.adds)
	}
	if l.mailTouches == 0 {
		t.Fatal("reservation path did not look up the mail directory")
	}
}
