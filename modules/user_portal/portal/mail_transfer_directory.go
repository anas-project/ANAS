package main

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/go-ldap/ldap/v3"
)

// New transfer calls keep the existing ten-second LDAP operation timeout. The
// whole phase also has a real context: cancellation closes this connection and
// cannot leave a detached goroutine performing a later directory write.
func (d *LDAPDirectory) transferConnection(ctx context.Context, write bool) (*ldap.Conn, func(), error) {
	u, e := url.Parse(d.config.LDAPURL)
	if e != nil || u.Scheme != "ldaps" || u.Host == "" || u.User != nil || ctx.Err() != nil {
		return nil, func() {}, errDenied
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "636")
	}
	tlsConfig := d.tls.Clone()
	tlsConfig.ServerName = u.Hostname()
	transport, e := (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: tlsConfig}).DialContext(ctx, "tcp", host)
	if e != nil {
		return nil, func() {}, errDenied
	}
	conn := ldap.NewConn(transport, true)
	conn.Start()
	conn.SetTimeout(10 * time.Second)
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	close := func() { stop(); conn.Close() }
	dn, pw := d.config.LDAPBindDN, d.config.LDAPBindPassword
	if write {
		dn, pw = d.config.CreateBindDN, d.config.CreateBindPassword
	}
	if dn == "" || pw == "" || conn.Bind(dn, pw) != nil || ctx.Err() != nil {
		close()
		return nil, func() {}, errDenied
	}
	return conn, close, nil
}
func (d *LDAPDirectory) TransferPerson(ctx context.Context, anchor string) (Person, error) {
	if !anchorPattern.MatchString(anchor) {
		return Person{}, errDenied
	}
	conn, close, e := d.transferConnection(ctx, false)
	if e != nil {
		return Person{}, e
	}
	defer close()
	rows, e := search(conn, d.peopleBase(), d.users("("+d.config.AnchorAttribute+"="+ldap.EscapeFilter(anchor)+")"), 2, d.attributes())
	if e != nil || len(rows) != 1 {
		return Person{}, errDenied
	}
	groups, e := d.groups(conn)
	if e != nil {
		return Person{}, e
	}
	p, e := d.person(rows[0], groups)
	if e != nil || p.System || p.Anchor != anchor || ctx.Err() != nil {
		return Person{}, errDenied
	}
	return p, nil
}
func transferOwnerBinary(owner string) ([]byte, error) {
	if !directorymail.TransferUUID(owner) {
		return nil, errDenied
	}
	raw, e := hex.DecodeString(strings.ReplaceAll(owner, "-", ""))
	if e != nil || len(raw) != 16 {
		return nil, errDenied
	}
	raw[0], raw[1], raw[2], raw[3] = raw[3], raw[2], raw[1], raw[0]
	raw[4], raw[5] = raw[5], raw[4]
	raw[6], raw[7] = raw[7], raw[6]
	if got, e := guidString(raw); e != nil || got != owner {
		return nil, errDenied
	}
	return raw, nil
}
func (d *LDAPDirectory) transferIdentity(r transferJournalRecord) (string, string, []byte, directorymail.AccountIntent, error) {
	address, e := directorymail.Address(r.Account.Username, d.config.MailDomain)
	if e != nil || !r.Account.valid(d.config.MailDomain) {
		return "", "", nil, directorymail.AccountIntent{}, errDenied
	}
	binary, e := transferOwnerBinary(r.TargetOwner)
	if e != nil {
		return "", "", nil, directorymail.AccountIntent{}, e
	}
	upn := r.Account.Username + "@" + d.config.UPNSuffix
	return address, upn, binary, creationIntent(r.Account, d.config.UsersDN, upn), nil
}
func (d *LDAPDirectory) PrepareTransferAccount(ctx context.Context, r transferJournalRecord, check func() error) (directorymail.PrimaryRegistration, error) {
	if check == nil {
		return directorymail.PrimaryRegistration{}, errDenied
	}
	address, upn, _, intent, e := d.transferIdentity(r)
	if e != nil {
		return directorymail.PrimaryRegistration{}, e
	}
	conn, close, e := d.transferConnection(ctx, true)
	if e != nil {
		return directorymail.PrimaryRegistration{}, e
	}
	defer close()
	// A conflicting address is intentional; username and UPN must still be free.
	rows, e := conn.Search(ldap.NewSearchRequest(d.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 10, false, "(|(sAMAccountName="+ldap.EscapeFilter(r.Account.Username)+")(userPrincipalName="+ldap.EscapeFilter(upn)+"))", []string{"objectGUID"}, directorymail.DomainSearchControls()))
	if e != nil || rows == nil || len(rows.Referrals) != 0 {
		return directorymail.PrimaryRegistration{}, directorymail.ErrUnknown
	}
	// Refused before any directory write: the caller may report it as final.
	if len(rows.Entries) != 0 {
		return directorymail.PrimaryRegistration{}, directorymail.ErrConflict
	}
	resources, e := directorymail.NewPrimaryDirectory(&transferGuardedLDAP{conn, ctx, check}, d.config.BaseDN)
	if e != nil {
		return directorymail.PrimaryRegistration{}, e
	}
	reg, e := resources.PrepareAccount(r.TargetOwner, address, intent)
	if e != nil || ctx.Err() != nil {
		return reg, directorymail.ErrUnknown
	}
	return reg, nil
}

type transferDirectoryObservation struct {
	Registration    directorymail.PrimaryRegistration
	PersonGUID      string
	PersonPresent   bool
	AddAcknowledged bool
}

func (d *LDAPDirectory) ObserveTransferAccount(ctx context.Context, r transferJournalRecord, proof *directorymail.TransferRecord) (transferDirectoryObservation, error) {
	var out transferDirectoryObservation
	address, upn, binary, intent, e := d.transferIdentity(r)
	if e != nil {
		return out, e
	}
	conn, close, e := d.transferConnection(ctx, false)
	if e != nil {
		return out, e
	}
	defer close()
	resources, e := directorymail.NewPrimaryDirectory(conn, d.config.BaseDN)
	if e != nil {
		return out, e
	}
	if proof == nil {
		out.Registration, e = resources.CreationState(r.TargetOwner, address, intent)
		return out, e
	}
	out.Registration, e = resources.TransferredCreationState(r.TargetOwner, address, intent, *proof)
	if e != nil {
		return out, e
	}
	person, code := d.creationPerson(conn, r.Account, r.TargetOwner, binary, address, upn)
	if code != "" || ctx.Err() != nil {
		return out, directorymail.ErrUnknown
	}
	if person != nil {
		out.PersonGUID, e = guidString(person.GetRawAttributeValue("objectGUID"))
		out.PersonPresent = e == nil && out.PersonGUID != ""
	}
	return out, e
}
func (d *LDAPDirectory) ApplyTransferCreation(ctx context.Context, r transferJournalRecord, proof directorymail.TransferRecord, step string, check func() error) (transferDirectoryObservation, error) {
	var out transferDirectoryObservation
	if check == nil || r.Review == nil || !proof.Valid() || !transferProofMatchesReview(proof, *r.Review) {
		return out, errDenied
	}
	address, upn, binary, intent, e := d.transferIdentity(r)
	if e != nil {
		return out, e
	}
	conn, close, e := d.transferConnection(ctx, true)
	if e != nil {
		return out, e
	}
	defer close()
	guarded := &transferGuardedLDAP{conn, ctx, check}
	resources, e := directorymail.NewPrimaryDirectory(guarded, d.config.BaseDN)
	if e != nil {
		return out, e
	}
	reg, e := resources.TransferredCreationState(r.TargetOwner, address, intent, proof)
	if e != nil {
		return out, e
	}
	out.Registration = reg
	person, code := d.creationPerson(conn, r.Account, r.TargetOwner, binary, address, upn)
	if code != "" {
		return out, directorymail.ErrConflict
	}
	if person != nil {
		out.PersonGUID, e = guidString(person.GetRawAttributeValue("objectGUID"))
		out.PersonPresent = e == nil && out.PersonGUID != ""
	}
	if ctx.Err() != nil {
		return out, errDenied
	}
	switch step {
	case "create":
		if reg.Stage != "reserved" || person != nil || r.PersonGUID != "" {
			return out, directorymail.ErrConflict
		}
		// StartCreation is the original atomic winner. A creating record can never
		// elect another Add, including after timeout, restart, or cold restoration.
		reg, e = resources.StartCreation(reg)
		out.Registration = reg
		if e != nil {
			return out, directorymail.ErrUnknown
		}
		if ctx.Err() != nil {
			return out, directorymail.ErrUnknown
		}
		password := "Aa1!" + randomID()[:28]
		add := ldap.NewAddRequest(intent.PersonDN, nil)
		for name, values := range map[string][]string{"objectClass": {"top", "person", "organizationalPerson", "user"}, "cn": {r.Account.Username}, "sAMAccountName": {r.Account.Username}, "userPrincipalName": {upn}, "displayName": {r.Account.Profile.DisplayName}, "mail": {address}, "userAccountControl": {"512"}, "unicodePwd": {passwordValue(password)}, "mS-DS-ConsistencyGuid": {string(binary)}, d.config.AnchorAttribute: {r.TargetOwner}} {
			add.Attribute(name, values)
		}
		if r.Account.Profile.GivenName != "" {
			add.Attribute("givenName", []string{r.Account.Profile.GivenName})
		}
		if r.Account.Profile.Surname != "" {
			add.Attribute("sn", []string{r.Account.Profile.Surname})
		}
		if r.Account.ForceChange {
			add.Attribute("pwdLastSet", []string{"0"})
		}
		addErr := guarded.Add(add)
		password = ""
		person, code = d.creationPerson(conn, r.Account, r.TargetOwner, binary, address, upn)
		if code != "" || person == nil {
			return out, directorymail.ErrUnknown
		}
		out.PersonGUID, e = guidString(person.GetRawAttributeValue("objectGUID"))
		out.PersonPresent = e == nil && out.PersonGUID != ""
		out.AddAcknowledged = addErr == nil
		if e != nil || addErr != nil || ctx.Err() != nil {
			return out, directorymail.ErrUnknown
		}
		return out, nil
	case "confirm":
		if reg.Stage != "creating" || !out.PersonPresent || r.PersonGUID == "" || out.PersonGUID != r.PersonGUID {
			return out, directorymail.ErrConflict
		}
		out.Registration, e = resources.ConfirmAccount(reg, out.PersonGUID)
	case "complete":
		if reg.Stage != "account_created" || !out.PersonPresent || r.PersonGUID == "" || out.PersonGUID != r.PersonGUID || reg.ObjectGUID != out.PersonGUID {
			return out, directorymail.ErrConflict
		}
		out.Registration, e = resources.Complete(reg)
	default:
		return out, errDenied
	}
	if e != nil || ctx.Err() != nil {
		return out, directorymail.ErrUnknown
	}
	return out, nil
}
func transferProofMatchesReview(p directorymail.TransferRecord, r directorymail.TransferReview) bool {
	return p.Valid() && r.Valid() && p.OperationID == r.OperationID && p.Actor == r.Actor && p.Address == r.Address && p.FromKind == r.FromKind && p.FromOwner == r.FromOwner && p.FromMailbox == r.FromMailbox && p.RemainingDefault == r.RemainingDefault && p.ToOwner == r.Preparation.ToOwner && p.ToMailbox == r.Preparation.ToMailbox && p.ToCreationOperation == r.Preparation.ToCreationOperation
}

// This wrapper is purpose-local. Every actual resource CAS or person Add runs
// the current two-controller guard immediately before its one LDAP call. Reads
// cannot consume authority, and a failed guard never invokes the writer.
type transferGuardedLDAP struct {
	directorymail.ResourceLDAP
	ctx   context.Context
	check func() error
}

func (g *transferGuardedLDAP) Add(r *ldap.AddRequest) error {
	if g == nil || g.check == nil || g.ctx.Err() != nil || g.check() != nil || g.ctx.Err() != nil {
		return directorymail.ErrDenied
	}
	return g.ResourceLDAP.Add(r)
}
func (g *transferGuardedLDAP) Modify(r *ldap.ModifyRequest) error {
	if g == nil || g.check == nil || g.ctx.Err() != nil || g.check() != nil || g.ctx.Err() != nil {
		return directorymail.ErrDenied
	}
	return g.ResourceLDAP.Modify(r)
}
