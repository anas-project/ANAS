package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

var anchorPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var attributePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

type DirectoryConfig struct {
	URL, BindDN, Password, UsersDN, GroupsDN, UsageGroupDN, AnchorAttribute string
}

type directoryConnection interface {
	Search(*ldap.SearchRequest) (*ldap.SearchResult, error)
	Close() error
}

type LDAPMembershipReader struct {
	config  DirectoryConfig
	connect func(context.Context) (directoryConnection, error)
	now     func() time.Time
}

// Only the existing read-only bind credential belongs here. No write methods,
// username fallback, plaintext LDAP or certificate-verification bypass.
func NewLDAPMembershipReader(config DirectoryConfig, roots *x509.CertPool) (*LDAPMembershipReader, error) {
	u, err := url.Parse(config.URL)
	if err != nil || u.Scheme != "ldaps" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return nil, fmt.Errorf("directory URL must be a plain ldaps endpoint")
	}
	if config.Password == "" || !attributePattern.MatchString(config.AnchorAttribute) {
		return nil, fmt.Errorf("directory bind credential and anchor attribute are required")
	}
	for _, dn := range []string{config.BindDN, config.UsersDN, config.GroupsDN, config.UsageGroupDN} {
		if parsed, err := ldap.ParseDN(dn); err != nil || len(parsed.RDNs) == 0 {
			return nil, fmt.Errorf("directory distinguished name is invalid")
		}
	}
	group, _ := ldap.ParseDN(config.UsageGroupDN)
	groups, _ := ldap.ParseDN(config.GroupsDN)
	if len(group.RDNs[0].Attributes) != 1 || !strings.EqualFold(group.RDNs[0].Attributes[0].Type, "cn") ||
		!strings.EqualFold(group.RDNs[0].Attributes[0].Value, UsageGroup) || !groups.AncestorOfFold(group) {
		return nil, fmt.Errorf("usage group must be CAP_ai_agent_use within the groups boundary")
	}
	d := &LDAPMembershipReader{config: config, now: time.Now}
	d.connect = func(ctx context.Context) (directoryConnection, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		timeout := 10 * time.Second
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < timeout {
			timeout = time.Until(deadline)
		}
		conn, err := ldap.DialURL(config.URL, ldap.DialWithTLSConfig(&tls.Config{RootCAs: roots, ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}),
			ldap.DialWithDialer(&net.Dialer{Timeout: timeout}))
		if err != nil {
			return nil, fmt.Errorf("directory TLS connection failed")
		}
		conn.SetTimeout(timeout)
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		if err := conn.Bind(config.BindDN, config.Password); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("directory bind failed")
		}
		return conn, nil
	}
	return d, nil
}

func (d *LDAPMembershipReader) Membership(ctx context.Context, anchor string) (Membership, error) {
	denied := Membership{Anchor: anchor}
	if !anchorPattern.MatchString(anchor) {
		return denied, fmt.Errorf("invalid directory anchor")
	}
	conn, err := d.connect(ctx)
	if err != nil {
		return denied, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	search := func(base string, scope int, filter string, attrs []string) ([]*ldap.Entry, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := conn.Search(ldap.NewSearchRequest(base, scope, ldap.NeverDerefAliases, 2, 10, false, filter, attrs, nil))
		if err != nil || result == nil {
			return nil, fmt.Errorf("directory query is incomplete")
		}
		return result.Entries, nil
	}
	identityFilter := "(&(objectClass=user)(!(objectClass=computer))(" + d.config.AnchorAttribute + "=" + ldap.EscapeFilter(anchor) + "))"
	attributes := []string{d.config.AnchorAttribute, "userAccountControl", "accountExpires", "objectSid", "primaryGroupID"}
	entries, err := search(d.config.UsersDN, ldap.ScopeWholeSubtree, identityFilter, attributes)
	if err != nil {
		return denied, err
	}
	if len(entries) != 1 || entries[0].GetAttributeValue(d.config.AnchorAttribute) != anchor {
		return denied, nil
	}
	user := entries[0]
	active, err := directoryAccountActive(user, d.now())
	if err != nil || !active {
		return denied, err
	}
	denied.Active = true
	// AD's in-chain matching rule includes direct and nested memberships.
	// Resolve the anchor again, not the previous DN: a deleted or renamed user's
	// old DN might now name someone else. Check status in this same response.
	entries, err = search(d.config.UsersDN, ldap.ScopeWholeSubtree,
		"(&"+identityFilter+"(memberOf:1.2.840.113556.1.4.1941:="+ldap.EscapeFilter(d.config.UsageGroupDN)+"))", attributes)
	if err != nil {
		return denied, err
	}
	if len(entries) == 1 {
		denied.Active, err = directoryAccountActive(entries[0], d.now())
		denied.Member = err == nil && denied.Active && entries[0].GetAttributeValue(d.config.AnchorAttribute) == anchor
		return denied, err
	}
	if len(entries) != 0 {
		return denied, fmt.Errorf("ambiguous membership response")
	}
	// memberOf excludes a user's primary group. Look up its SID, then apply
	// the same direct/nested group rule. Never compare only a RID across domains.
	sid := append([]byte(nil), user.GetRawAttributeValue("objectSid")...)
	rid, err := strconv.ParseUint(user.GetAttributeValue("primaryGroupID"), 10, 32)
	if err != nil || len(sid) < 12 || sid[0] != 1 || len(sid) != 8+4*int(sid[1]) || rid == 0 {
		return denied, fmt.Errorf("primary group identity is unavailable")
	}
	binary.LittleEndian.PutUint32(sid[len(sid)-4:], uint32(rid))
	var escaped strings.Builder
	for _, b := range sid {
		fmt.Fprintf(&escaped, "\\%02x", b)
	}
	entries, err = search(d.config.GroupsDN, ldap.ScopeWholeSubtree,
		"(&(objectClass=group)(objectSid="+escaped.String()+")(|(distinguishedName="+ldap.EscapeFilter(d.config.UsageGroupDN)+")"+
			"(memberOf:1.2.840.113556.1.4.1941:="+ldap.EscapeFilter(d.config.UsageGroupDN)+")))", []string{"1.1"})
	if err != nil {
		return denied, err
	}
	if len(entries) > 1 {
		return denied, fmt.Errorf("ambiguous primary group membership")
	}
	if len(entries) == 0 {
		return denied, nil
	}
	// The primary-group query concerns a group, not the user. Before accepting,
	// ensure the account is still active and has the same SID and primary group.
	entries, err = search(d.config.UsersDN, ldap.ScopeWholeSubtree, identityFilter, attributes)
	if err != nil || len(entries) != 1 {
		return denied, err
	}
	current := entries[0]
	denied.Active, err = directoryAccountActive(current, d.now())
	denied.Member = err == nil && denied.Active && current.GetAttributeValue(d.config.AnchorAttribute) == anchor &&
		bytes.Equal(current.GetRawAttributeValue("objectSid"), user.GetRawAttributeValue("objectSid")) &&
		current.GetAttributeValue("primaryGroupID") == user.GetAttributeValue("primaryGroupID")
	return denied, err
}

func directoryAccountActive(user *ldap.Entry, now time.Time) (bool, error) {
	flags, err := strconv.ParseUint(user.GetAttributeValue("userAccountControl"), 10, 32)
	if err != nil {
		return false, fmt.Errorf("directory account status is unavailable")
	}
	if flags&2 != 0 {
		return false, nil
	}
	expires, err := strconv.ParseInt(user.GetAttributeValue("accountExpires"), 10, 64)
	if err != nil || expires < 0 {
		return false, fmt.Errorf("directory account expiry is unavailable")
	}
	if expires == 0 || expires == 9223372036854775807 {
		return true, nil
	}
	return now.Before(time.Unix(expires/10000000-11644473600, (expires%10000000)*100)), nil
}
