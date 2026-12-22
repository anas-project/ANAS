package fileaccess

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
)

const testAnchor = "12345678-1234-5678-9abc-def012345678"
const testDomain = "S-1-5-21-111-222-333"
const testAccount = testDomain + "-1100"
const testPrimary = testDomain + "-513"
const testWriter = testDomain + "-2000"

func testConfig() Config {
	return Config{
		LDAPURL: "ldaps://dc.example.test:636", BindDN: "CN=svc_ldap,OU=Service Accounts,DC=example,DC=test",
		BindPassword: "test-readonly-secret", BaseDN: "DC=example,DC=test", UsersDN: "OU=People,DC=example,DC=test",
		Workgroup: "EXAMPLE", AnchorAttribute: "anasIdentityAnchor", BinaryAnchorAttribute: "mS-DS-ConsistencyGuid",
	}
}

func sidBytes(value string) []byte {
	parts := strings.Split(value, "-")
	raw := make([]byte, 8+4*(len(parts)-3))
	raw[0], raw[1] = 1, byte(len(parts)-3)
	authority, _ := strconv.ParseUint(parts[2], 10, 48)
	for n := 7; n >= 2; n-- {
		raw[n] = byte(authority)
		authority >>= 8
	}
	for n, part := range parts[3:] {
		value, _ := strconv.ParseUint(part, 10, 32)
		binary.LittleEndian.PutUint32(raw[8+n*4:], uint32(value))
	}
	return raw
}

func personAttributes() map[string][]string {
	anchor, _ := hex.DecodeString("78563412341278569abcdef012345678")
	return map[string][]string{
		"objectClass":        {"top", "person", "organizationalPerson", "user"},
		"anasIdentityAnchor": {testAnchor}, "mS-DS-ConsistencyGuid": {string(anchor)},
		"objectSid": {string(sidBytes(testAccount))}, "sAMAccountName": {"alice"},
		"sAMAccountType": {"805306368"}, "primaryGroupID": {"513"},
		"userAccountControl": {"512"}, "accountExpires": {"0"},
		"isCriticalSystemObject": {"FALSE"},
		"tokenGroups":            {string(sidBytes(testPrimary)), string(sidBytes(testWriter))},
	}
}

func personEntry() *ldap.Entry {
	return ldap.NewEntry("CN=Alice,OU=People,DC=example,DC=test", personAttributes())
}

type testLDAPConnection struct {
	search   func(*ldap.SearchRequest) (*ldap.SearchResult, error)
	requests []*ldap.SearchRequest
	closed   bool
}

func (c *testLDAPConnection) Search(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
	c.requests = append(c.requests, request)
	return c.search(request)
}
func (c *testLDAPConnection) Close() error { c.closed = true; return nil }

func directoryFixture(entry *ldap.Entry) (*ldapDirectory, *testLDAPConnection) {
	config := testConfig()
	conn := &testLDAPConnection{}
	conn.search = func(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
		value := entry
		if request.BaseDN == config.BaseDN && request.Scope == ldap.ScopeBaseObject {
			value = ldap.NewEntry(config.BaseDN, map[string][]string{"objectSid": {string(sidBytes(testDomain))}})
		}
		return &ldap.SearchResult{Entries: []*ldap.Entry{value}}, nil
	}
	reader := &ldapDirectory{config: config, connect: func(context.Context) (ldapConnection, error) { return conn, nil }}
	return reader, conn
}

// TEST_CASES: FILEACCESS-T-007
func TestLDAPResolvesUniqueAuthorityPersonAndAuthoritativeGroups(t *testing.T) {
	reader, conn := directoryFixture(personEntry())
	got, err := reader.lookup(context.Background(), testAnchor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.anchor != testAnchor || got.domainSID != testDomain || got.accountSID != testAccount ||
		got.primarySID != testPrimary || got.accountName != "alice" ||
		!slices.Equal(got.groupSIDs, []string{testWriter, testPrimary}) {
		t.Fatalf("wrong directory observation: %#v", got)
	}
	if !conn.closed || len(conn.requests) != 3 {
		t.Fatalf("connection/query lifecycle: closed=%v queries=%d", conn.closed, len(conn.requests))
	}
	for _, query := range conn.requests {
		if len(query.Controls) != 1 {
			t.Fatal("query did not pin one domain naming context")
		}
		control, ok := query.Controls[0].(*ldap.ControlString)
		if !ok || control.ControlType != "1.2.840.113556.1.4.1339" || !control.Criticality || control.ControlValue != "" {
			t.Fatal("domain scope must be a critical, valueless control")
		}
	}
	unique, groups := conn.requests[1], conn.requests[2]
	if unique.BaseDN != testConfig().BaseDN || unique.Scope != ldap.ScopeWholeSubtree ||
		unique.Filter != "(anasIdentityAnchor="+testAnchor+")" || unique.SizeLimit != 2 ||
		unique.DerefAliases != ldap.NeverDerefAliases {
		t.Fatalf("uniqueness query did not use the authority boundary: %#v", unique)
	}
	if groups.BaseDN != personEntry().DN || groups.Scope != ldap.ScopeBaseObject ||
		!slices.Contains(groups.Attributes, "tokenGroups") {
		t.Fatalf("tokenGroups was not read at the verified object: %#v", groups)
	}
}

// TEST_CASES: FILEACCESS-T-007
func TestLDAPRejectsWrongIdentityStatusAndPersonScope(t *testing.T) {
	tests := []struct {
		name string
		edit func(map[string][]string)
		dn   string
	}{
		{"missing_anchor", func(a map[string][]string) { delete(a, "anasIdentityAnchor") }, ""},
		{"ambiguous_anchor_attribute", func(a map[string][]string) { a["anasIdentityAnchor"] = []string{testAnchor, testAnchor} }, ""},
		{"binary_anchor_mismatch", func(a map[string][]string) { a["mS-DS-ConsistencyGuid"] = []string{strings.Repeat("x", 16)} }, ""},
		{"computer", func(a map[string][]string) { a["objectClass"] = append(a["objectClass"], "computer") }, ""},
		{"service_account", nil, "CN=svc_ldap,OU=Service Accounts,DC=example,DC=test"},
		{"builtin_container", nil, "CN=Administrator,CN=Users,DC=example,DC=test"},
		{"critical_object", func(a map[string][]string) { a["isCriticalSystemObject"] = []string{"TRUE"} }, ""},
		{"computer_sam_type", func(a map[string][]string) { a["sAMAccountType"] = []string{"805306369"} }, ""},
		{"disabled", func(a map[string][]string) { a["userAccountControl"] = []string{"514"} }, ""},
		{"trust_account", func(a map[string][]string) { a["userAccountControl"] = []string{"4608"} }, ""},
		{"expired", func(a map[string][]string) { a["accountExpires"] = []string{"116444736010000000"} }, ""},
		{"missing_expiry", func(a map[string][]string) { delete(a, "accountExpires") }, ""},
		{"wrong_authority", func(a map[string][]string) { a["objectSid"] = []string{string(sidBytes("S-1-5-21-444-555-666-1100"))} }, ""},
		{"builtin_rid", func(a map[string][]string) { a["objectSid"] = []string{string(sidBytes(testDomain + "-500"))} }, ""},
		{"missing_primary", func(a map[string][]string) { delete(a, "primaryGroupID") }, ""},
		{"path_label_escape", func(a map[string][]string) { a["sAMAccountName"] = []string{"../alice"} }, ""},
		{"winbind_separator", func(a map[string][]string) { a["sAMAccountName"] = []string{"OTHER+alice"} }, ""},
		{"system_account", func(a map[string][]string) { a["sAMAccountName"] = []string{"krbtgt_123"} }, ""},
		{"missing_groups", func(a map[string][]string) { delete(a, "tokenGroups") }, ""},
		{"malformed_group_sid", func(a map[string][]string) { a["tokenGroups"] = []string{"not-a-binary-sid"} }, ""},
		{"duplicate_group_sid", func(a map[string][]string) {
			a["tokenGroups"] = []string{string(sidBytes(testPrimary)), string(sidBytes(testPrimary))}
		}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			attributes := personAttributes()
			if test.edit != nil {
				test.edit(attributes)
			}
			dn := test.dn
			if dn == "" {
				dn = personEntry().DN
			}
			reader, _ := directoryFixture(ldap.NewEntry(dn, attributes))
			if _, err := reader.lookup(context.Background(), testAnchor, time.Now()); err == nil {
				t.Fatal("unverifiable directory identity was accepted")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-007
func TestLDAPRejectsIncompleteAndAmbiguousQueriesWithoutLeakingErrors(t *testing.T) {
	for _, mode := range []string{"duplicate_anchor", "missing_anchor", "referral", "server_error", "unsupported_domain_scope", "group_change", "domain_missing"} {
		t.Run(mode, func(t *testing.T) {
			reader, conn := directoryFixture(personEntry())
			original := conn.search
			conn.search = func(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
				result, err := original(request)
				if request.Scope == ldap.ScopeWholeSubtree {
					switch mode {
					case "duplicate_anchor":
						result.Entries = append(result.Entries, personEntry())
					case "missing_anchor":
						result.Entries = nil
					case "referral":
						result.Referrals = []string{"ldap://untrusted.example"}
					case "server_error":
						return nil, errors.New("server leaked test-readonly-secret")
					case "unsupported_domain_scope":
						return nil, ldap.NewError(ldap.LDAPResultUnavailableCriticalExtension, errors.New("domain scope unavailable"))
					}
				}
				if mode == "group_change" && slices.Contains(request.Attributes, "tokenGroups") {
					values := personAttributes()
					values["sAMAccountName"] = []string{"different-person"}
					result.Entries = []*ldap.Entry{ldap.NewEntry(personEntry().DN, values)}
				}
				if mode == "domain_missing" && request.BaseDN == testConfig().BaseDN && request.Scope == ldap.ScopeBaseObject {
					result.Entries = nil
				}
				return result, err
			}
			_, err := reader.lookup(context.Background(), testAnchor, time.Now())
			if err == nil || strings.Contains(err.Error(), "test-readonly-secret") || !conn.closed {
				t.Fatalf("failed closed query: %v, closed=%v", err, conn.closed)
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-007
func TestLDAPRejectsFilterInjectionBeforeConnectingAndRequiresStrictTLSConfiguration(t *testing.T) {
	reader, conn := directoryFixture(personEntry())
	for _, anchor := range []string{"*)(objectClass=*)", "alice", strings.ToUpper(testAnchor), "00000000-0000-0000-0000-000000000000"} {
		if _, err := reader.lookup(context.Background(), anchor, time.Now()); err == nil {
			t.Fatalf("accepted malformed anchor %q", anchor)
		}
	}
	if len(conn.requests) != 0 {
		t.Fatal("invalid anchor reached directory queries")
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.LDAPURL = "ldap://dc.example.test" },
		func(c *Config) { c.LDAPURL = "ldaps://user:secret@dc.example.test" },
		func(c *Config) { c.LDAPURL = "ldaps://dc.example.test/?insecure=true" },
		func(c *Config) { c.AnchorAttribute = "anasIdentityAnchor)(objectClass=*)" },
		func(c *Config) { c.UsersDN = c.BaseDN },
		func(c *Config) { c.BindDN = "CN=Administrator,CN=Users," + c.BaseDN },
		func(c *Config) { c.BindPassword = "" },
	} {
		config := testConfig()
		change(&config)
		if _, err := newLDAPDirectory(config); err == nil {
			t.Fatalf("unsafe provider configuration accepted: %s", config.LDAPURL)
		}
	}
	if _, err := newLDAPDirectory(testConfig()); err != nil {
		t.Fatalf("valid strict LDAPS configuration: %v", err)
	}
}

// TEST_CASES: FILEACCESS-T-007
func TestBinarySIDAndAnchorValidation(t *testing.T) {
	if got, err := decodeSID(sidBytes(testAccount)); err != nil || got != testAccount {
		t.Fatalf("SID decode: %q %v", got, err)
	}
	for _, raw := range [][]byte{nil, {1, 0, 0, 0, 0, 0, 0, 5}, append(sidBytes(testAccount), 0)} {
		if _, err := decodeSID(raw); err == nil {
			t.Fatalf("malformed SID accepted: %x", raw)
		}
	}
	raw, _ := hex.DecodeString("78563412341278569abcdef012345678")
	if !matchesBinaryAnchor(testAnchor, raw) || matchesBinaryAnchor(testAnchor, raw[:15]) {
		t.Fatal("GUID byte-order validation failed")
	}
}

// TEST_CASES: FILEACCESS-T-012
func TestLDAPAccountLookupResolvesCanonicalLabelAndRereadsByAnchor(t *testing.T) {
	reader, conn := directoryFixture(personEntry())
	got, err := reader.lookupAccount(context.Background(), "alice", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.anchor != testAnchor || got.accountName != "alice" || got.accountSID != testAccount ||
		!slices.Equal(got.groupSIDs, []string{testWriter, testPrimary}) {
		t.Fatalf("wrong canonical account observation: %#v", got)
	}
	if !conn.closed || len(conn.requests) != 3 {
		t.Fatalf("account lookup lifecycle: closed=%v queries=%d", conn.closed, len(conn.requests))
	}
	unique, groups := conn.requests[1], conn.requests[2]
	if unique.BaseDN != testConfig().BaseDN || unique.Scope != ldap.ScopeWholeSubtree ||
		unique.Filter != "(sAMAccountName=alice)" || unique.SizeLimit != 2 ||
		unique.DerefAliases != ldap.NeverDerefAliases {
		t.Fatalf("account lookup did not enforce whole-authority uniqueness: %#v", unique)
	}
	if groups.BaseDN != personEntry().DN || groups.Scope != ldap.ScopeBaseObject ||
		groups.Filter != "(anasIdentityAnchor="+testAnchor+")" ||
		!slices.Contains(groups.Attributes, "tokenGroups") {
		t.Fatalf("account groups were not bound to the verified anchor: %#v", groups)
	}
}

// TEST_CASES: FILEACCESS-T-012
func TestLDAPAccountLookupRejectsAliasesAndEscapesFilterValues(t *testing.T) {
	for _, account := range []string{"", "EXAMPLE+alice", "EXAMPLE\\alice", "alice@example.test", " alice", "alice ", "alice.", ".", "..", "../alice", "alice\n", "alice\x00", strings.Repeat("a", 256)} {
		t.Run(strconv.Quote(account), func(t *testing.T) {
			reader, _ := directoryFixture(personEntry())
			reader.connect = func(context.Context) (ldapConnection, error) {
				t.Fatal("noncanonical account reached LDAP")
				return nil, nil
			}
			if _, err := reader.lookupAccount(context.Background(), account, time.Now()); err == nil {
				t.Fatal("noncanonical account was accepted")
			}
		})
	}
	for _, account := range []string{"ALICE", "alice*)(sAMAccountName=*)"} {
		t.Run(account, func(t *testing.T) {
			reader, conn := directoryFixture(personEntry())
			if _, err := reader.lookupAccount(context.Background(), account, time.Now()); err == nil {
				t.Fatal("a case alias or a different canonical account was accepted")
			}
			if len(conn.requests) != 2 || conn.requests[1].Filter != "(sAMAccountName="+ldap.EscapeFilter(account)+")" || !conn.closed {
				t.Fatalf("unescaped account query or unexpected lifecycle: %#v", conn.requests)
			}
			if _, err := ldap.CompileFilter(conn.requests[1].Filter); err != nil {
				t.Fatalf("account value changed LDAP filter syntax: %v", err)
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-012
func TestLDAPAccountLookupRejectsAmbiguousOrUnavailablePeople(t *testing.T) {
	for _, mode := range []string{"absent", "duplicate", "missing_anchor", "malformed_anchor", "binary_anchor_mismatch", "disabled", "expired", "service_account", "wrong_authority", "renamed_before_groups", "anchor_changed_before_groups", "referral", "query_error"} {
		t.Run(mode, func(t *testing.T) {
			attributes := personAttributes()
			dn := personEntry().DN
			switch mode {
			case "missing_anchor":
				delete(attributes, "anasIdentityAnchor")
			case "malformed_anchor":
				attributes["anasIdentityAnchor"] = []string{"not-an-anchor"}
			case "binary_anchor_mismatch":
				attributes["mS-DS-ConsistencyGuid"] = []string{strings.Repeat("x", 16)}
			case "disabled":
				attributes["userAccountControl"] = []string{"514"}
			case "expired":
				attributes["accountExpires"] = []string{"116444736010000000"}
			case "service_account":
				dn = "CN=alice,OU=Service Accounts,DC=example,DC=test"
			case "wrong_authority":
				attributes["objectSid"] = []string{string(sidBytes("S-1-5-21-444-555-666-1100"))}
			}
			reader, conn := directoryFixture(ldap.NewEntry(dn, attributes))
			original := conn.search
			conn.search = func(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
				result, err := original(request)
				if request.Scope == ldap.ScopeWholeSubtree {
					switch mode {
					case "absent":
						result.Entries = nil
					case "duplicate":
						// A duplicate outside People must not be filtered away.
						result.Entries = append(result.Entries, ldap.NewEntry("CN=alice,OU=Service Accounts,DC=example,DC=test", personAttributes()))
					case "referral":
						result.Referrals = []string{"ldap://other.example"}
					case "query_error":
						return nil, errors.New("directory error contains test-readonly-secret")
					}
				}
				if slices.Contains(request.Attributes, "tokenGroups") {
					changed := personAttributes()
					switch mode {
					case "renamed_before_groups":
						changed["sAMAccountName"] = []string{"renamed"}
						result.Entries = []*ldap.Entry{ldap.NewEntry(personEntry().DN, changed)}
					case "anchor_changed_before_groups":
						changed["anasIdentityAnchor"] = []string{"87654321-1234-5678-9abc-def012345678"}
						result.Entries = []*ldap.Entry{ldap.NewEntry(personEntry().DN, changed)}
					}
				}
				return result, err
			}
			_, err := reader.lookupAccount(context.Background(), "alice", time.Now())
			if err == nil || strings.Contains(err.Error(), "test-readonly-secret") || !conn.closed {
				t.Fatalf("account lookup failed open or exposed a secret: err=%v closed=%v", err, conn.closed)
			}
		})
	}
}

func TestLDAPApplicationGroupRequiresCurrentDomainSID(t *testing.T) {
	for _, tc := range []struct {
		name, sid string
		ok        bool
	}{
		{"member", testWriter, true}, {"revoked", testDomain + "-2001", false}, {"missing", "", false}, {"different domain", "S-1-5-21-111-222-444-2000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, conn := directoryFixture(personEntry())
			reader.config.ApplicationConsumer = "gopeed"
			search := conn.search
			conn.search = func(q *ldap.SearchRequest) (*ldap.SearchResult, error) {
				if q.BaseDN != "CN=APP_gopeed,OU=Apps,OU=Groups,"+reader.config.BaseDN {
					return search(q)
				}
				if q.Scope != ldap.ScopeBaseObject || !strings.Contains(q.Filter, "(sAMAccountName=APP_gopeed)") || !strings.Contains(q.Filter, "groupType:") {
					t.Fatal("wrong application group query")
				}
				r := &ldap.SearchResult{}
				if tc.sid != "" {
					r.Entries = []*ldap.Entry{ldap.NewEntry(q.BaseDN, map[string][]string{"objectSid": {string(sidBytes(tc.sid))}})}
				}
				return r, nil
			}
			_, err := reader.lookup(context.Background(), testAnchor, time.Now())
			if (err == nil) != tc.ok || len(conn.requests) != 4 {
				t.Fatalf("unexpected application membership result: %v", err)
			}
		})
	}
}

func TestLDAPPlatformAdministratorAccess(t *testing.T) {
	for _, tc := range []struct {
		name, sid string
		allowed   bool
	}{
		{"platform admin", testWriter, true}, {"removed", testDomain + "-2001", false}, {"foreign role", "S-1-5-21-111-222-444-2000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, conn := directoryFixture(personEntry())
			reader.config.ApplicationConsumer = "gopeed"
			reader.config.PlatformAdminGroup = "Admins"
			search := conn.search
			conn.search = func(q *ldap.SearchRequest) (*ldap.SearchResult, error) {
				var sid string
				switch q.BaseDN {
				case "CN=APP_gopeed,OU=Apps,OU=Groups," + reader.config.BaseDN:
					sid = testDomain + "-2002"
				case "CN=Admins,OU=Role,OU=Groups," + reader.config.BaseDN:
					if q.Scope != ldap.ScopeBaseObject || !strings.Contains(q.Filter, "(sAMAccountName=Admins)") || !strings.Contains(q.Filter, "groupType:") {
						t.Fatal("wrong role lookup")
					}
					sid = tc.sid
				default:
					return search(q)
				}
				return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(q.BaseDN, map[string][]string{"objectSid": {string(sidBytes(sid))}})}}, nil
			}
			person, err := reader.lookup(context.Background(), testAnchor, time.Now())
			if (err == nil) != tc.allowed || tc.allowed && person.anchor != testAnchor {
				t.Fatalf("unexpected admin admission: %v", err)
			}
		})
	}
}

func TestLDAPAdministratorOnly(t *testing.T) {
	for _, tc := range []struct {
		name, sid string
		allowed   bool
	}{
		{"platform admin", testWriter, true}, {"removed", testDomain + "-2001", false}, {"foreign role", "S-1-5-21-111-222-444-2000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, conn := directoryFixture(personEntry())
			reader.config.ApplicationConsumer = "gopeed"
			reader.config.PlatformAdminGroup = "Admins"
			reader.config.AdministratorOnly = true
			search := conn.search
			conn.search = func(q *ldap.SearchRequest) (*ldap.SearchResult, error) {
				var sid string
				switch q.BaseDN {
				case "CN=APP_gopeed,OU=Apps,OU=Groups," + reader.config.BaseDN:
					t.Fatal("application membership must not authorize administration")
				case "CN=Admins,OU=Role,OU=Groups," + reader.config.BaseDN:
					if q.Scope != ldap.ScopeBaseObject || !strings.Contains(q.Filter, "(sAMAccountName=Admins)") || !strings.Contains(q.Filter, "groupType:") {
						t.Fatal("wrong role lookup")
					}
					sid = tc.sid
				default:
					return search(q)
				}
				return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(q.BaseDN, map[string][]string{"objectSid": {string(sidBytes(sid))}})}}, nil
			}
			person, err := reader.lookup(context.Background(), testAnchor, time.Now())
			if (err == nil) != tc.allowed || tc.allowed && person.anchor != testAnchor {
				t.Fatalf("unexpected admin admission: %v", err)
			}
		})
	}
}
