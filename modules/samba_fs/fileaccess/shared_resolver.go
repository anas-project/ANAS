package fileaccess

import (
	"context"
	"errors"
	"os/user"
	"strconv"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

type sharedGroups struct{ authority, writers, administrators string }
type sharedGroupReader interface {
	sharedGroups(context.Context, SharedSettings) (sharedGroups, error)
}

func (r *Resolver) ResolveSharedPolicy(ctx context.Context) (SharedPolicy, error) {
	if ctx == nil || r == nil || r.shared.validate() != nil {
		return SharedPolicy{}, errors.New("shared policy configuration is unavailable")
	}
	directory, ok := r.directory.(sharedGroupReader)
	winbind, wok := r.winbind.(*winbindDirectory)
	if !ok || !wok {
		return SharedPolicy{}, errors.New("shared policy resolution is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	smbBefore, err := readSharedSMB(ctx, r.shared, winbind.workgroup)
	if err != nil {
		return SharedPolicy{}, err
	}
	before, err := directory.sharedGroups(ctx, r.shared)
	if err != nil {
		return SharedPolicy{}, err
	}
	mapGroup := func(sid string) (uint32, error) {
		raw, err := winbind.run(ctx, "--sid-to-gid="+sid)
		if err != nil {
			return 0, errors.New("shared group mapping failed")
		}
		raw = strings.TrimSpace(raw)
		gid, err := unixID(raw)
		if err != nil {
			return 0, err
		}
		reverse, err := winbind.run(ctx, "--gid-to-sid="+raw)
		if err != nil || strings.TrimSpace(reverse) != sid {
			return 0, errors.New("shared group reverse mapping changed")
		}
		return gid, nil
	}
	p := SharedPolicy{Directory: r.shared.Directory, Mode: r.shared.Mode, GuestReadOnly: r.shared.Guest == "Yes",
		Authority: before.authority, WritersSID: before.writers, AdministratorsSID: before.administrators}
	for _, item := range []struct {
		sid string
		dst *uint32
	}{{before.authority + "-513", &p.DomainUsers}, {before.writers, &p.Writers}, {before.administrators, &p.Administrators}} {
		*item.dst, err = mapGroup(item.sid)
		if err != nil {
			return SharedPolicy{}, err
		}
	}
	// NSS is part of the fixed member installation. No caller-provided guest ID.
	guest, err := user.Lookup("nobody")
	if err != nil {
		return SharedPolicy{}, errors.New("member guest account is unavailable")
	}
	p.GuestUID, err = unixID(guest.Uid)
	if err != nil {
		return SharedPolicy{}, err
	}
	after, err := directory.sharedGroups(ctx, r.shared)
	if err != nil || after != before {
		return SharedPolicy{}, errors.New("shared directory groups changed during resolution")
	}
	for _, item := range []struct {
		sid  string
		want uint32
	}{{before.authority + "-513", p.DomainUsers}, {before.writers, p.Writers}, {before.administrators, p.Administrators}} {
		got, err := mapGroup(item.sid)
		if err != nil || got != item.want {
			return SharedPolicy{}, errors.New("shared group mapping changed during resolution")
		}
	}
	if err := ctx.Err(); err != nil {
		return SharedPolicy{}, err
	}
	smbAfter, err := readSharedSMB(ctx, r.shared, winbind.workgroup)
	if err != nil || !sameSharedSMB(smbBefore, smbAfter) {
		return SharedPolicy{}, errors.New("installed Samba policy changed during resolution")
	}
	return p, p.validate()
}

func (d *ldapDirectory) sharedGroups(ctx context.Context, settings SharedSettings) (sharedGroups, error) {
	if settings.validate() != nil {
		return sharedGroups{}, errors.New("invalid shared configuration")
	}
	c, err := d.connect(ctx)
	if err != nil {
		return sharedGroups{}, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	search := func(scope int, filter string, attrs []string) ([]*ldap.Entry, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		res, err := c.Search(ldap.NewSearchRequest(d.config.BaseDN, scope, ldap.NeverDerefAliases, 2, 5, false, filter, attrs, []ldap.Control{ldap.NewControlString(ldapDomainScopeOID, true, "")}))
		if err != nil || res == nil || len(res.Referrals) != 0 || len(res.Entries) != 1 {
			return nil, errors.New("shared group lookup is incomplete or ambiguous")
		}
		return res.Entries, nil
	}
	rows, err := search(ldap.ScopeBaseObject, "(objectClass=domainDNS)", []string{"objectSid"})
	if err != nil {
		return sharedGroups{}, err
	}
	raw, err := singleRaw(rows[0], "objectSid")
	if err != nil {
		return sharedGroups{}, err
	}
	authority, err := decodeSID(raw)
	if err != nil || !isDomainSID(authority) {
		return sharedGroups{}, errors.New("shared directory authority is invalid")
	}
	result := sharedGroups{authority: authority}
	for _, item := range []struct {
		name string
		dst  *string
	}{{settings.Writers, &result.writers}, {settings.Administrators, &result.administrators}} {
		rows, err = search(ldap.ScopeWholeSubtree, "(sAMAccountName="+ldap.EscapeFilter(item.name)+")", []string{"objectClass", "objectSid", "sAMAccountName", "groupType"})
		if err != nil {
			return sharedGroups{}, err
		}
		name, e := singleString(rows[0], "sAMAccountName")
		kind, ke := singleString(rows[0], "groupType")
		flags, fe := strconv.ParseInt(kind, 10, 32)
		group := false
		for _, class := range rows[0].GetAttributeValues("objectClass") {
			group = group || strings.EqualFold(class, "group")
		}
		if e != nil || ke != nil || fe != nil || !group || !strings.EqualFold(name, item.name) || uint32(flags)&0x80000000 == 0 {
			return sharedGroups{}, errors.New("shared role is not a unique security group")
		}
		raw, err = singleRaw(rows[0], "objectSid")
		if err != nil {
			return sharedGroups{}, err
		}
		sid, err := decodeSID(raw)
		if err != nil || !strings.HasPrefix(sid, authority+"-") {
			return sharedGroups{}, errors.New("shared role is outside the directory authority")
		}
		*item.dst = sid
	}
	return result, nil
}
