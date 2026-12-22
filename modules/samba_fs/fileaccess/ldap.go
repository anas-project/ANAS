package fileaccess

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-ldap/ldap/v3"
)

const maxGroups = 256

// Keep uniqueness and group queries within the configured domain naming
// context. A normal AD subtree search otherwise returns subordinate naming-
// context referrals even when it found exactly one matching person. Requiring
// this control avoids those referrals without following them or suppressing
// incomplete/error results. Unsupported controls fail closed.
const ldapDomainScopeOID = "1.2.840.113556.1.4.1339"

var (
	anchorPattern    = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
	attributePattern = regexp.MustCompile("^[A-Za-z][A-Za-z0-9-]{0,63}$")
	workgroupPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,14}$")
)

// Config is supplied by the Samba FS module's scoped environment, never by
// the file resource request. BindPassword is the existing read-only account.
type Config struct {
	// ApplicationConsumer comes only from a validated Core request.
	ApplicationConsumer                               string
	AdministratorOnly                                 bool
	PlatformAdminGroup                                string
	LDAPURL, BindDN, BindPassword, BaseDN, UsersDN    string
	Workgroup, AnchorAttribute, BinaryAnchorAttribute string
	Shared                                            SharedSettings
}

func ConfigFromEnv(getenv func(string) string) (Config, error) {
	var config Config
	fields := []struct {
		key string
		dst *string
	}{
		{"SAMBA_DC_LDAPS_SERVER_URL_PORT", &config.LDAPURL},
		{"SAMBA_DC_LDAP_BIND_DN", &config.BindDN},
		{"SAMBA_DC_LDAP_BIND_PASSWORD", &config.BindPassword},
		{"SAMBA_DC_BASE_DN", &config.BaseDN},
		{"SAMBA_DC_BASE_USERS_DN", &config.UsersDN},
		{"SAMBA_DC_WORKGROUP", &config.Workgroup},
		{"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE", &config.AnchorAttribute},
		{"SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE", &config.BinaryAnchorAttribute},
	}
	for _, field := range fields {
		value, err := requiredEnvironment(getenv, field.key)
		if err != nil {
			return Config{}, err
		}
		*field.dst = value
	}
	config.PlatformAdminGroup = getenv("SAMBA_DC_ADMIN_GROUP_NAME")
	config.Shared = SharedSettings{Directory: getenv("SHARE_DIR_NAME"), Mode: getenv("SHARE_ACCESS_MODE"), Guest: getenv("SHARE_GUEST_READ_ONLY"), Writers: getenv("SAMBA_DC_FS_SHARE_RW_GROUP_NAME"), Administrators: getenv("SAMBA_DC_FS_ADMIN_GROUP_NAME")}
	if _, err := config.validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (c Config) validate() (*url.URL, error) {
	endpoint, err := url.Parse(c.LDAPURL)
	if err != nil || endpoint.Scheme != "ldaps" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" ||
		endpoint.Path != "" || endpoint.Opaque != "" {
		return nil, errors.New("file identity directory requires a plain LDAPS endpoint")
	}
	if endpoint.Port() != "" {
		port, err := strconv.ParseUint(endpoint.Port(), 10, 16)
		if err != nil || port == 0 {
			return nil, errors.New("file identity directory port is invalid")
		}
	}
	if c.BindPassword == "" || !attributePattern.MatchString(c.AnchorAttribute) ||
		!attributePattern.MatchString(c.BinaryAnchorAttribute) ||
		strings.EqualFold(c.AnchorAttribute, c.BinaryAnchorAttribute) ||
		!workgroupPattern.MatchString(c.Workgroup) {
		return nil, errors.New("file identity provider configuration is incomplete")
	}
	for _, value := range []string{c.BaseDN, c.UsersDN, c.BindDN} {
		dn, err := ldap.ParseDN(value)
		if err != nil || len(dn.RDNs) == 0 {
			return nil, errors.New("file identity directory boundary is invalid")
		}
	}
	base, _ := ldap.ParseDN(c.BaseDN)
	users, _ := ldap.ParseDN(c.UsersDN)
	expected, _ := ldap.ParseDN("OU=People," + c.BaseDN)
	bind, _ := ldap.ParseDN(c.BindDN)
	services, _ := ldap.ParseDN("OU=Service Accounts," + c.BaseDN)
	if expected == nil || services == nil || !users.EqualFold(expected) ||
		!base.AncestorOfFold(users) || !services.AncestorOfFold(bind) {
		return nil, errors.New("file identity requires managed People and a service bind account")
	}
	return endpoint, nil
}

type ldapConnection interface {
	Search(*ldap.SearchRequest) (*ldap.SearchResult, error)
	Close() error
}

type ldapDirectory struct {
	config  Config
	connect func(context.Context) (ldapConnection, error)
}

func newLDAPDirectory(config Config) (*ldapDirectory, error) {
	endpoint, err := config.validate()
	if err != nil {
		return nil, err
	}
	reader := &ldapDirectory{config: config}
	reader.connect = func(ctx context.Context) (ldapConnection, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		timeout := 5 * time.Second
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < timeout {
			timeout = time.Until(deadline)
		}
		// RootCAs=nil uses the system store prepared by 01-anas-ca.sh.
		// Neither plaintext LDAP nor TLS verification overrides are accepted.
		conn, err := ldap.DialURL(config.LDAPURL,
			ldap.DialWithTLSConfig(&tls.Config{ServerName: endpoint.Hostname(), MinVersion: tls.VersionTLS12}),
			ldap.DialWithDialer(&net.Dialer{Timeout: timeout}))
		if err != nil {
			return nil, errors.New("file identity LDAPS connection failed")
		}
		conn.SetTimeout(timeout)
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		if err := conn.Bind(config.BindDN, config.BindPassword); err != nil {
			_ = conn.Close()
			return nil, errors.New("file identity read-only bind failed")
		}
		if err := ctx.Err(); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return conn, nil
	}
	return reader, nil
}

func (d *ldapDirectory) lookup(ctx context.Context, anchor string, now time.Time) (directoryIdentity, error) {
	if !validAnchor(anchor) {
		return directoryIdentity{}, errors.New("file identity anchor is invalid")
	}
	filter := "(" + d.config.AnchorAttribute + "=" + ldap.EscapeFilter(anchor) + ")"
	return d.lookupSubject(ctx, filter, anchor, "", now)
}

func (d *ldapDirectory) lookupAccount(ctx context.Context, account string, now time.Time) (directoryIdentity, error) {
	if !canonicalAccount(account) {
		return directoryIdentity{}, errors.New("file identity requires a canonical account label")
	}
	filter := "(sAMAccountName=" + ldap.EscapeFilter(account) + ")"
	return d.lookupSubject(ctx, filter, "", account, now)
}

// lookupSubject applies one set of authority, People, account-status and group
// checks to both lookup keys. Only its callers construct the escaped filter.
func (d *ldapDirectory) lookupSubject(ctx context.Context, filter, anchor, account string, now time.Time) (directoryIdentity, error) {
	conn, err := d.connect(ctx)
	if err != nil {
		return directoryIdentity{}, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	search := func(base string, scope int, filter string, attributes []string) ([]*ldap.Entry, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		controls := []ldap.Control{ldap.NewControlString(ldapDomainScopeOID, true, "")}
		result, err := conn.Search(ldap.NewSearchRequest(base, scope, ldap.NeverDerefAliases, 2, 5, false, filter, attributes, controls))
		if err != nil || result == nil || len(result.Referrals) != 0 {
			return nil, errors.New("file identity directory query is incomplete")
		}
		return result.Entries, nil
	}
	domains, err := search(d.config.BaseDN, ldap.ScopeBaseObject, "(objectClass=domainDNS)", []string{"objectSid"})
	if err != nil || len(domains) != 1 {
		return directoryIdentity{}, errors.New("file identity authority is unavailable")
	}
	domainRaw, err := singleRaw(domains[0], "objectSid")
	if err != nil {
		return directoryIdentity{}, err
	}
	domainSID, err := decodeSID(domainRaw)
	if err != nil || !isDomainSID(domainSID) {
		return directoryIdentity{}, errors.New("file identity domain SID is invalid")
	}
	// Search the whole authority for uniqueness before checking People scope.
	// Adding objectClass/People filters here could hide a duplicate subject.
	attributes := []string{d.config.AnchorAttribute, d.config.BinaryAnchorAttribute, "objectClass",
		"objectSid", "sAMAccountName", "sAMAccountType", "primaryGroupID",
		"userAccountControl", "accountExpires", "isCriticalSystemObject"}
	users, err := search(d.config.BaseDN, ldap.ScopeWholeSubtree, filter, attributes)
	if err != nil || len(users) != 1 {
		return directoryIdentity{}, errors.New("file identity subject is absent or ambiguous")
	}
	if anchor == "" {
		anchor, err = singleString(users[0], d.config.AnchorAttribute)
		if err != nil || !validAnchor(anchor) {
			return directoryIdentity{}, errors.New("file identity account has no valid unique anchor")
		}
	}
	person, err := d.person(users[0], anchor, domainSID, now)
	if err != nil {
		return directoryIdentity{}, err
	}
	// LDAP name matching may be case-insensitive. A local SMB adapter must
	// provide the actual canonical label, not an alias or a case-folded guess.
	if account != "" && person.accountName != account {
		return directoryIdentity{}, errors.New("file identity account label is not canonical")
	}
	// tokenGroups is a computed base-scope attribute. It is the authority's
	// group evidence; a stale Winbind group alone cannot grant a candidate GID.
	// Once located by name, reread by anchor so name/DN reuse cannot switch
	// the identity whose groups are being observed.
	anchorFilter := "(" + d.config.AnchorAttribute + "=" + ldap.EscapeFilter(anchor) + ")"
	users, err = search(users[0].DN, ldap.ScopeBaseObject, anchorFilter, append(attributes, "tokenGroups"))
	if err != nil || len(users) != 1 {
		return directoryIdentity{}, errors.New("file identity group observation is unavailable")
	}
	again, err := d.person(users[0], anchor, domainSID, now)
	if err != nil || !person.same(again) {
		return directoryIdentity{}, errors.New("file identity changed while reading group membership")
	}
	rawGroups := users[0].GetRawAttributeValues("tokenGroups")
	if len(rawGroups) == 0 || len(rawGroups) > maxGroups {
		return directoryIdentity{}, errors.New("file identity group membership is incomplete")
	}
	seen := make(map[string]bool, len(rawGroups))
	for _, raw := range rawGroups {
		sid, err := decodeSID(raw)
		if err != nil || seen[sid] {
			return directoryIdentity{}, errors.New("file identity group SID is invalid or duplicated")
		}
		seen[sid] = true
		person.groupSIDs = append(person.groupSIDs, sid)
	}
	if consumer := d.config.ApplicationConsumer; consumer != "" {
		// APP_all is nested in the application group. Platform administrators
		// qualify separately, without acquiring another user's file permissions.
		member := func(name, ou string) (bool, error) {
			dn := "CN=" + ldap.EscapeDN(name) + ",OU=" + ou + ",OU=Groups," + d.config.BaseDN
			filter := "(&(objectClass=group)(sAMAccountName=" + ldap.EscapeFilter(name) + ")(groupType:1.2.840.113556.1.4.803:=2147483648))"
			rows, err := search(dn, ldap.ScopeBaseObject, filter, []string{"objectSid"})
			if err != nil || len(rows) != 1 || rows[0] == nil || !strings.EqualFold(rows[0].DN, dn) {
				return false, errors.New("required application group is unavailable")
			}
			raw, err := singleRaw(rows[0], "objectSid")
			if err != nil {
				return false, err
			}
			sid, err := decodeSID(raw)
			if err != nil || !strings.HasPrefix(sid, domainSID+"-") {
				return false, errors.New("application group authority is invalid")
			}
			return seen[sid], nil
		}
		allowed := false
		if !d.config.AdministratorOnly {
			allowed, err = member("APP_"+consumer, "Apps")
		}
		if err == nil && !allowed && d.config.PlatformAdminGroup != "" {
			allowed, err = member(d.config.PlatformAdminGroup, "Role")
		}
		if err != nil || !allowed {
			return directoryIdentity{}, errors.New("required application membership is unavailable")
		}
	}
	slices.Sort(person.groupSIDs)
	return person, nil
}

func (d *ldapDirectory) person(entry *ldap.Entry, anchor, domainSID string, now time.Time) (directoryIdentity, error) {
	users, _ := ldap.ParseDN(d.config.UsersDN)
	dn, err := ldap.ParseDN(entry.DN)
	if err != nil || !users.AncestorOfFold(dn) {
		return directoryIdentity{}, errors.New("file identity is outside managed People")
	}
	classes := entry.GetAttributeValues("objectClass")
	isUser, isComputer := false, false
	for _, class := range classes {
		isUser = isUser || strings.EqualFold(class, "user")
		isComputer = isComputer || strings.EqualFold(class, "computer")
	}
	critical := entry.GetAttributeValues("isCriticalSystemObject")
	if !isUser || isComputer || len(critical) > 1 ||
		(len(critical) == 1 && !strings.EqualFold(critical[0], "FALSE")) {
		return directoryIdentity{}, errors.New("file identity is not a managed person")
	}
	textAnchor, err := singleString(entry, d.config.AnchorAttribute)
	if err != nil || textAnchor != anchor {
		return directoryIdentity{}, errors.New("file identity anchor does not match")
	}
	binaryAnchor, err := singleRaw(entry, d.config.BinaryAnchorAttribute)
	if err != nil || !matchesBinaryAnchor(anchor, binaryAnchor) {
		return directoryIdentity{}, errors.New("file identity binary anchor does not match")
	}
	account, err := singleString(entry, "sAMAccountName")
	if err != nil || !validAccountName(account) || strings.HasPrefix(strings.ToLower(account), "krbtgt") {
		return directoryIdentity{}, errors.New("file identity account label is invalid")
	}
	accountType, err := singleUint(entry, "sAMAccountType", 32)
	if err != nil || accountType != 805306368 {
		return directoryIdentity{}, errors.New("file identity is not an ordinary user account")
	}
	flags, err := singleUint(entry, "userAccountControl", 32)
	if err != nil || flags&512 == 0 || flags&(2|16|2048|4096|8192) != 0 {
		return directoryIdentity{}, errors.New("file identity account is disabled or unavailable")
	}
	expires, err := singleUint(entry, "accountExpires", 64)
	if err != nil || expires > 9223372036854775807 {
		return directoryIdentity{}, errors.New("file identity account expiry is unavailable")
	}
	if expires != 0 && expires != 9223372036854775807 {
		expiresAt := time.Unix(int64(expires/10000000)-11644473600, int64(expires%10000000)*100)
		if !now.Before(expiresAt) {
			return directoryIdentity{}, errors.New("file identity account has expired")
		}
	}
	rawSID, err := singleRaw(entry, "objectSid")
	if err != nil {
		return directoryIdentity{}, err
	}
	accountSID, err := decodeSID(rawSID)
	if err != nil || !strings.HasPrefix(accountSID, domainSID+"-") {
		return directoryIdentity{}, errors.New("file identity account SID belongs to another authority")
	}
	ridText := strings.TrimPrefix(accountSID, domainSID+"-")
	rid, err := strconv.ParseUint(ridText, 10, 32)
	if err != nil || rid < 1000 || rid == 4294967295 {
		return directoryIdentity{}, errors.New("file identity account SID is not a managed person")
	}
	primary, err := singleUint(entry, "primaryGroupID", 32)
	if err != nil || primary == 0 || primary == 4294967295 {
		return directoryIdentity{}, errors.New("file identity primary group is unavailable")
	}
	return directoryIdentity{
		anchor: anchor, domainSID: domainSID, accountSID: accountSID, accountName: account,
		primarySID: domainSID + "-" + strconv.FormatUint(primary, 10),
		flags:      uint32(flags), expires: expires,
	}, nil
}

func validAnchor(value string) bool {
	return anchorPattern.MatchString(value) && value != "00000000-0000-0000-0000-000000000000"
}

func validAccountName(value string) bool {
	if value == "" || len(value) > 256 || value == "." || value == ".." ||
		!utf8.ValidString(value) || strings.ContainsAny(value, "/\\+:") {
		return false
	}
	return !strings.ContainsFunc(value, unicode.IsControl)
}

func canonicalAccount(value string) bool {
	return validAccountName(value) && validHomeLabel(value) && !strings.Contains(value, "@")
}

func matchesBinaryAnchor(anchor string, value []byte) bool {
	if len(value) != 16 {
		return false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(anchor, "-", ""))
	if err != nil {
		return false
	}
	want := []byte{raw[3], raw[2], raw[1], raw[0], raw[5], raw[4], raw[7], raw[6]}
	want = append(want, raw[8:]...)
	return bytes.Equal(want, value)
}

func singleRaw(entry *ldap.Entry, name string) ([]byte, error) {
	values := entry.GetRawAttributeValues(name)
	if len(values) != 1 || len(values[0]) == 0 {
		return nil, errors.New("file identity directory attribute is missing or ambiguous")
	}
	return values[0], nil
}

func singleString(entry *ldap.Entry, name string) (string, error) {
	raw, err := singleRaw(entry, name)
	if err != nil || !utf8.Valid(raw) {
		return "", errors.New("file identity directory text attribute is invalid")
	}
	return string(raw), nil
}

func singleUint(entry *ldap.Entry, name string, bits int) (uint64, error) {
	value, err := singleString(entry, name)
	if err != nil || value == "" {
		return 0, errors.New("file identity directory number is unavailable")
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return 0, errors.New("file identity directory number is invalid")
		}
	}
	number, err := strconv.ParseUint(value, 10, bits)
	if err != nil {
		return 0, errors.New("file identity directory number is invalid")
	}
	return number, nil
}

func decodeSID(raw []byte) (string, error) {
	if len(raw) < 12 || raw[0] != 1 || raw[1] == 0 || raw[1] > 15 || len(raw) != 8+4*int(raw[1]) {
		return "", errors.New("invalid binary SID")
	}
	authority := uint64(0)
	for _, part := range raw[2:8] {
		authority = authority<<8 | uint64(part)
	}
	var sid strings.Builder
	fmt.Fprintf(&sid, "S-1-%d", authority)
	for offset := 8; offset < len(raw); offset += 4 {
		fmt.Fprintf(&sid, "-%d", binary.LittleEndian.Uint32(raw[offset:offset+4]))
	}
	return sid.String(), nil
}

func isDomainSID(value string) bool {
	parts := strings.Split(value, "-")
	return len(parts) == 7 && parts[0] == "S" && parts[1] == "1" && parts[2] == "5" && parts[3] == "21"
}
