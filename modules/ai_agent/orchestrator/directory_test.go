package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
)

func directoryTestConfig() DirectoryConfig {
	return DirectoryConfig{URL: "ldaps://directory.example:636", BindDN: "CN=reader,DC=example", Password: "do-not-print",
		UsersDN: "OU=People,DC=example", GroupsDN: "OU=Groups,DC=example",
		UsageGroupDN: "CN=CAP_ai_agent_use,OU=Cap,OU=Groups,DC=example", AnchorAttribute: "anasIdentityAnchor"}
}

type fakeDirectoryConnection struct {
	search func(*ldap.SearchRequest) (*ldap.SearchResult, error)
	closed atomic.Int32
}

func (f *fakeDirectoryConnection) Search(r *ldap.SearchRequest) (*ldap.SearchResult, error) {
	return f.search(r)
}
func (f *fakeDirectoryConnection) Close() error { f.closed.Add(1); return nil }

func directoryUser() *ldap.Entry {
	// S-1-5-21-10-20-30-1000; the primary group has RID 513.
	sid := []byte{1, 5, 0, 0, 0, 0, 0, 5}
	for _, part := range []uint32{21, 10, 20, 30, 1000} {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], part)
		sid = append(sid, b[:]...)
	}
	return ldap.NewEntry("CN=renamed,OU=People,DC=example", map[string][]string{
		"anasIdentityAnchor": {"anchor-1"}, "userAccountControl": {"512"}, "accountExpires": {"0"},
		"objectSid": {string(sid)}, "primaryGroupID": {"513"},
	})
}

func TestDirectoryMembershipUsesAnchorAndRecursiveGroup(t *testing.T) {
	for _, primary := range []bool{false, true} {
		t.Run(strconv.FormatBool(primary), func(t *testing.T) {
			d, err := NewLDAPMembershipReader(directoryTestConfig(), nil)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			conn := &fakeDirectoryConnection{search: func(r *ldap.SearchRequest) (*ldap.SearchResult, error) {
				calls++
				switch calls {
				case 1:
					if !strings.Contains(r.Filter, "(anasIdentityAnchor=anchor-1)") || strings.Contains(r.Filter, "sAMAccountName") || r.BaseDN != d.config.UsersDN || r.SizeLimit != 2 {
						t.Fatalf("identity query=%+v", r)
					}
					return &ldap.SearchResult{Entries: []*ldap.Entry{directoryUser()}}, nil
				case 2:
					if r.BaseDN != d.config.UsersDN || !strings.Contains(r.Filter, "(anasIdentityAnchor=anchor-1)") || !strings.Contains(r.Filter, "(memberOf:1.2.840.113556.1.4.1941:="+d.config.UsageGroupDN+")") {
						t.Fatalf("group query=%+v", r)
					}
					if primary {
						return &ldap.SearchResult{}, nil
					}
					return &ldap.SearchResult{Entries: []*ldap.Entry{directoryUser()}}, nil
				case 3:
					if !primary || r.BaseDN != d.config.GroupsDN || !strings.Contains(r.Filter, `\01\02\00\00`) || !strings.Contains(r.Filter, "(distinguishedName="+d.config.UsageGroupDN+")") {
						t.Fatalf("primary group query=%+v", r)
					}
				case 4:
					if !primary || r.BaseDN != d.config.UsersDN || !strings.Contains(r.Filter, "(anasIdentityAnchor=anchor-1)") {
						t.Fatalf("primary group identity recheck=%+v", r)
					}
					return &ldap.SearchResult{Entries: []*ldap.Entry{directoryUser()}}, nil
				default:
					t.Fatal("extra directory query")
				}
				return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(r.BaseDN, nil)}}, nil
			}}
			d.connect = func(context.Context) (directoryConnection, error) { return conn, nil }
			got, err := d.Membership(context.Background(), "anchor-1")
			if err != nil || !got.Active || !got.Member || got.Anchor != "anchor-1" {
				t.Fatal(got, err)
			}
			if conn.closed.Load() == 0 {
				t.Fatal("connection not closed")
			}
		})
	}
}

func TestDirectoryMembershipRefusesIncompleteOrAmbiguousAnswers(t *testing.T) {
	for _, mode := range []string{"missing", "duplicate", "wrong anchor", "partial", "not a member", "disabled", "expired", "invalid flags", "invalid expiry"} {
		t.Run(mode, func(t *testing.T) {
			d, _ := NewLDAPMembershipReader(directoryTestConfig(), nil)
			calls := 0
			d.connect = func(context.Context) (directoryConnection, error) {
				return &fakeDirectoryConnection{search: func(r *ldap.SearchRequest) (*ldap.SearchResult, error) {
					calls++
					if calls > 1 {
						return &ldap.SearchResult{}, nil
					}
					user := directoryUser()
					set := func(name, value string) {
						for _, a := range user.Attributes {
							if a.Name == name {
								a.Values = []string{value}
							}
						}
					}
					switch mode {
					case "missing":
						return &ldap.SearchResult{}, nil
					case "duplicate":
						return &ldap.SearchResult{Entries: []*ldap.Entry{user, user}}, nil
					case "wrong anchor":
						set("anasIdentityAnchor", "anchor-2")
					case "partial":
						return &ldap.SearchResult{Entries: []*ldap.Entry{user}}, errors.New("size limit")
					case "disabled":
						set("userAccountControl", "514")
					case "expired":
						set("accountExpires", "1")
					case "invalid flags":
						set("userAccountControl", "")
					case "invalid expiry":
						set("accountExpires", "unknown")
					}
					return &ldap.SearchResult{Entries: []*ldap.Entry{user}}, nil
				}}, nil
			}
			got, err := d.Membership(context.Background(), "anchor-1")
			if got.Member {
				t.Fatalf("%s accepted: %+v %v", mode, got, err)
			}
		})
	}
}

// A DN may be reused, or the account may change while group lookup is in flight.
func TestDirectoryMembershipRechecksIdentityAndStatus(t *testing.T) {
	for _, primary := range []bool{false, true} {
		for _, change := range []string{"anchor", "disabled", "expired", "missing", "duplicate", "partial", "primary group", "SID"} {
			t.Run(strconv.FormatBool(primary)+"/"+change, func(t *testing.T) {
				d, _ := NewLDAPMembershipReader(directoryTestConfig(), nil)
				calls := 0
				d.connect = func(context.Context) (directoryConnection, error) {
					return &fakeDirectoryConnection{search: func(r *ldap.SearchRequest) (*ldap.SearchResult, error) {
						calls++
						if calls == 1 {
							return &ldap.SearchResult{Entries: []*ldap.Entry{directoryUser()}}, nil
						}
						if primary && calls == 2 {
							return &ldap.SearchResult{}, nil
						}
						if primary && calls == 3 {
							return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(r.BaseDN, nil)}}, nil
						}
						user := directoryUser()
						for _, attr := range user.Attributes {
							switch {
							case change == "anchor" && attr.Name == "anasIdentityAnchor":
								attr.Values = []string{"other-anchor"}
							case change == "disabled" && attr.Name == "userAccountControl":
								attr.Values = []string{"514"}
							case change == "expired" && attr.Name == "accountExpires":
								attr.Values = []string{"1"}
							case change == "primary group" && attr.Name == "primaryGroupID":
								attr.Values = []string{"999"}
							case change == "SID" && attr.Name == "objectSid":
								attr.ByteValues = [][]byte{[]byte("other SID")}
							}
						}
						switch change {
						case "missing":
							return &ldap.SearchResult{}, nil
						case "duplicate":
							return &ldap.SearchResult{Entries: []*ldap.Entry{user, user}}, nil
						case "partial":
							return &ldap.SearchResult{Entries: []*ldap.Entry{user}}, errors.New("partial result")
						}
						return &ldap.SearchResult{Entries: []*ldap.Entry{user}}, nil
					}}, nil
				}
				got, err := d.Membership(context.Background(), "anchor-1")
				// A direct membership does not depend on SID or primaryGroupID.
				want := !primary && (change == "primary group" || change == "SID")
				if got.Member != want {
					t.Fatalf("membership=%+v error=%v", got, err)
				}
			})
		}
	}
}

func TestDirectoryAccountExpiryBoundary(t *testing.T) {
	u := directoryUser()
	now := time.Date(2026, 10, 23, 1, 0, 0, 0, time.UTC)
	for _, a := range u.Attributes {
		if a.Name == "accountExpires" {
			a.Values = []string{strconv.FormatInt((now.Unix()+11644473600)*10000000, 10)}
		}
	}
	if active, err := directoryAccountActive(u, now.Add(-time.Nanosecond)); err != nil || !active {
		t.Fatal(active, err)
	}
	if active, err := directoryAccountActive(u, now); err != nil || active {
		t.Fatal(active, err)
	}
}

func TestDirectoryRejectsUnsafeConfigurationAndInvalidAnchor(t *testing.T) {
	for _, change := range []func(*DirectoryConfig){
		func(c *DirectoryConfig) { c.URL = "ldap://directory.example" },
		func(c *DirectoryConfig) { c.URL = "ldaps://user:password@directory.example" },
		func(c *DirectoryConfig) { c.Password = "" },
		func(c *DirectoryConfig) { c.AnchorAttribute = "cn)(objectClass=*" },
		func(c *DirectoryConfig) { c.UsageGroupDN = "CN=Admins,OU=Groups,DC=example" },
		func(c *DirectoryConfig) { c.UsageGroupDN = "CN=CAP_ai_agent_use,OU=Elsewhere,DC=example" },
	} {
		c := directoryTestConfig()
		change(&c)
		if _, err := NewLDAPMembershipReader(c, nil); err == nil {
			t.Fatal("unsafe directory configuration accepted")
		}
	}
	d, _ := NewLDAPMembershipReader(directoryTestConfig(), nil)
	d.connect = func(context.Context) (directoryConnection, error) {
		t.Fatal("invalid anchor caused directory access")
		return nil, nil
	}
	if _, err := d.Membership(context.Background(), "*)(cn=*)"); err == nil {
		t.Fatal("filter injection accepted")
	}
}

func TestDirectoryTLSDoesNotTrustAnUnknownCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected HTTP request") }))
	defer server.Close()
	c := directoryTestConfig()
	c.URL = strings.Replace(server.URL, "https://", "ldaps://", 1)
	d, err := NewLDAPMembershipReader(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := d.Membership(ctx, "anchor-1"); err == nil || strings.Contains(err.Error(), c.Password) {
		t.Fatalf("TLS failure not safely refused: %v", err)
	}
}
