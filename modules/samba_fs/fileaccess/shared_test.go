package fileaccess

import (
	"context"
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
)

func sharedPolicyFixture() SharedPolicy {
	return SharedPolicy{Directory: "Team Files", Mode: "all_read_group_write", Authority: preparationCandidate().Identity.Authority,
		WritersSID: preparationCandidate().Identity.Authority + "-2000", AdministratorsSID: preparationCandidate().Identity.Authority + "-2001",
		DomainUsers: 20513, Writers: 22000, Administrators: 22001, GuestUID: 65534}
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedPolicyFourModesAndCallerCeiling(t *testing.T) {
	for _, mode := range []string{"all_rw", "all_read_group_write"} {
		for _, guest := range []bool{false, true} {
			p := sharedPolicyFixture()
			p.Mode, p.GuestReadOnly = mode, guest
			for _, role := range []string{"ordinary", "writer", "admin", "outsider", "guest", "other-authority"} {
				c := preparationCandidate()
				switch role {
				case "writer":
					c.Identity.Groups = append(c.Identity.Groups, p.Writers)
				case "admin":
					c.Identity.Groups = append(c.Identity.Groups, p.Administrators)
				case "outsider":
					c.Identity.GID = 29999
					c.Identity.Groups = []uint32{29999}
				case "guest":
					c.Identity.UID = p.GuestUID
				case "other-authority":
					c.Identity.Authority = "S-1-5-21-9-8-7"
				}
				for _, rw := range []string{"read_only", "read_write"} {
					want := role == "writer" || role == "admin" || role == "ordinary" && (rw == "read_only" || mode == "all_rw")
					if got := p.Authorize(c, rw) == nil; got != want {
						t.Fatalf("mode=%s guest=%v role=%s access=%s got=%v", mode, guest, role, rw, got)
					}
				}
			}
			raw := p.directoryACL()
			if binary.LittleEndian.Uint32(raw) != 2 || len(raw) != 4+8*(7+map[bool]int{false: 0, true: 1}[guest]) {
				t.Fatal("noncanonical shared ACL")
			}
		}
	}
	for _, edit := range []func(*SharedPolicy){func(p *SharedPolicy) { p.Directory = "../Home" }, func(p *SharedPolicy) { p.Directory = "Home" }, func(p *SharedPolicy) { p.Writers = p.DomainUsers }, func(p *SharedPolicy) { p.AdministratorsSID = p.WritersSID }, func(p *SharedPolicy) { p.Mode = "unknown" }, func(p *SharedPolicy) { p.GuestUID = 0 }} {
		p := sharedPolicyFixture()
		edit(&p)
		if p.Authorize(preparationCandidate(), "read_only") == nil {
			t.Fatal("unverified shared policy accepted")
		}
	}
}

type sharedFakeIdentity struct {
	*preparationIdentity
	policy      SharedPolicy
	policyCalls int
	change      func(*SharedPolicy, int)
}

func (r *sharedFakeIdentity) ResolveSharedPolicy(context.Context) (SharedPolicy, error) {
	r.policyCalls++
	p := r.policy
	if r.change != nil {
		r.change(&p, r.policyCalls)
	}
	return p, nil
}

type sharedFakeDirectories struct{ *preparationDirectories }

func (d *sharedFakeDirectories) EnsureShared(_ context.Context, _ Candidate, _ SharedPolicy, p string) (DirectoryObservation, error) {
	return d.operation("ensure-shared:" + p)
}
func (d *sharedFakeDirectories) InspectShared(_ context.Context, _ Candidate, _ SharedPolicy, p string) (DirectoryObservation, error) {
	return d.operation("inspect-shared:" + p)
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedProviderRevalidatesPolicyIdentityAndObject(t *testing.T) {
	for _, mode := range []string{"valid-ro", "valid-rw", "ordinary-rw", "changed-policy", "changed-group", "changed-object", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			_, identity, dirs, calls := preparationProvider(t)
			p := sharedPolicyFixture()
			dirs.observation.Relative = p.Directory + "/Downloads"
			dirs.observation.Source = "/host/samba/" + dirs.observation.Relative
			r := &sharedFakeIdentity{preparationIdentity: identity, policy: p}
			d := &sharedFakeDirectories{dirs}
			provider, _ := NewPreparedProvider(r, d)
			request := preparationRequest(t)
			request.Spec.Scope = "shared"
			request.Spec.Access = "read_only"
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "valid-rw":
				request.Spec.Access = "read_write"
				identity.values[0].Identity.Groups = append(identity.values[0].Identity.Groups, p.Writers)
			case "ordinary-rw":
				request.Spec.Access = "read_write"
			case "changed-policy":
				r.change = func(p *SharedPolicy, n int) {
					if n == 2 {
						p.GuestReadOnly = true
					}
				}
			case "changed-group":
				r.change = func(p *SharedPolicy, n int) {
					if n == 2 {
						p.Writers++
					}
				}
			case "changed-object":
				dirs.afterInspect = func(o *DirectoryObservation) { o.Inode++ }
			case "cancelled":
				cancel()
			}
			request.Context.BindingVersion, _ = request.Spec.Digest()
			result, err := provider.Ensure(ctx, request)
			valid := strings.HasPrefix(mode, "valid-")
			if (err == nil) != valid {
				t.Fatal("wrong shared result", mode, err)
			}
			if valid && (result.Validate(request) != nil || result.Binding.ReadOnly != (request.Spec.Access == "read_only") || result.Binding.Source != dirs.observation.Source) {
				t.Fatal("shared grant changed caller intent")
			}
			if mode == "ordinary-rw" || mode == "cancelled" {
				for _, c := range *calls {
					if strings.Contains(c, "shared:") {
						t.Fatal("denied request touched shared storage")
					}
				}
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedLDAPRoleQueriesAreUniqueSecurityGroups(t *testing.T) {
	for _, mode := range []string{"valid", "duplicate", "referral", "not-group", "distribution-group", "foreign-sid", "missing-type", "error"} {
		t.Run(mode, func(t *testing.T) {
			d, c := directoryFixture(nil)
			settings := SharedSettings{Directory: "Team Files", Mode: "all_rw", Guest: "No", Writers: "File Writers", Administrators: "File Admins"}
			c.search = func(q *ldap.SearchRequest) (*ldap.SearchResult, error) {
				if q.SizeLimit != 2 || q.DerefAliases != ldap.NeverDerefAliases || len(q.Controls) != 1 || q.Controls[0].GetControlType() != ldapDomainScopeOID {
					t.Fatal("unbounded group search")
				}
				if q.Scope == ldap.ScopeBaseObject {
					return &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry(d.config.BaseDN, map[string][]string{"objectSid": {string(sidBytes(testDomain))}})}}, nil
				}
				name, sid := "File Writers", testDomain+"-2000"
				if q.Filter == "(sAMAccountName=File Admins)" {
					name, sid = "File Admins", testDomain+"-2001"
				} else if q.Filter != "(sAMAccountName=File Writers)" {
					t.Fatal("unexpected role search")
				}
				a := map[string][]string{"objectClass": {"group"}, "objectSid": {string(sidBytes(sid))}, "sAMAccountName": {name}, "groupType": {"-2147483646"}}
				switch mode {
				case "not-group":
					a["objectClass"] = []string{"user"}
				case "distribution-group":
					a["groupType"] = []string{"2"}
				case "foreign-sid":
					a["objectSid"] = []string{string(sidBytes("S-1-5-21-9-8-7-2000"))}
				case "missing-type":
					delete(a, "groupType")
				case "error":
					return nil, errors.New("private detail")
				}
				res := &ldap.SearchResult{Entries: []*ldap.Entry{ldap.NewEntry("CN="+name+",CN=Users,"+d.config.BaseDN, a)}}
				if mode == "duplicate" {
					res.Entries = append(res.Entries, res.Entries[0])
				}
				if mode == "referral" {
					res.Referrals = []string{"ldaps://outside.invalid"}
				}
				return res, nil
			}
			got, err := d.sharedGroups(t.Context(), settings)
			if (err == nil) != (mode == "valid") {
				t.Fatal("group classification", mode, err)
			}
			if mode == "valid" && !reflect.DeepEqual(got, sharedGroups{testDomain, testDomain + "-2000", testDomain + "-2001"}) {
				t.Fatal("wrong role observation")
			}
			if err != nil && strings.Contains(err.Error(), "private detail") {
				t.Fatal("LDAP diagnostic leaked")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-031
func TestSharedSMBPolicyMustMatchInstalledCeiling(t *testing.T) {
	s := SharedSettings{Directory: "Team Files", Mode: "all_read_group_write", Guest: "No", Writers: "File Writers", Administrators: "File Admins"}
	base := func() sharedSMBProfile {
		return sharedSMBProfile{Path: "/userdata/Team Files", ReadOnly: true, GuestAccount: "nobody", IgnoreSystemACLs: "no",
			ValidUsers: []string{"nobody", "@FACCESS+Domain Users", "@FACCESS+File Writers", "@FACCESS+File Admins"},
			WriteList:  []string{"@File Writers", "@File Admins"}, AdminUsers: []string{"@File Admins"}, VFS: []string{"acl_xattr"}}
	}
	for _, mode := range []string{"all_rw", "all_read_group_write"} {
		for _, guest := range []string{"No", "Yes"} {
			current := s
			current.Mode, current.Guest = mode, guest
			p := base()
			p.GuestOK = guest == "Yes"
			if mode == "all_rw" {
				p.WriteList = append(p.WriteList, "@Domain Users")
			}
			if p.validate(current, "FACCESS") != nil {
				t.Fatal("configured basic profile rejected", mode, guest)
			}
		}
	}
	for name, edit := range map[string]func(*sharedSMBProfile){
		"wrong-path":       func(p *sharedSMBProfile) { p.Path = "/userdata/Other" },
		"writable-default": func(p *sharedSMBProfile) { p.ReadOnly = false },
		"guest-on":         func(p *sharedSMBProfile) { p.GuestOK = true },
		"guest-only":       func(p *sharedSMBProfile) { p.GuestOnly = true },
		"forced-user":      func(p *sharedSMBProfile) { p.ForceUser = "root" },
		"forced-group":     func(p *sharedSMBProfile) { p.ForceGroup = "Domain Admins" },
		"writer-removed":   func(p *sharedSMBProfile) { p.WriteList = p.WriteList[1:] },
		"extra-writer":     func(p *sharedSMBProfile) { p.WriteList = append(p.WriteList, "@Domain Users") },
		"invalid-users":    func(p *sharedSMBProfile) { p.InvalidUsers = []string{"alice"} },
		"read-list":        func(p *sharedSMBProfile) { p.ReadList = []string{"@File Writers"} },
		"valid-users":      func(p *sharedSMBProfile) { p.ValidUsers = p.ValidUsers[:3] },
		"duplicate-alias":  func(p *sharedSMBProfile) { p.WriteList = []string{"@File Writers", "@FACCESS+File Writers"} },
		"unexpected-admin": func(p *sharedSMBProfile) { p.AdminUsers = []string{"root"} },
		"ignoring-posix":   func(p *sharedSMBProfile) { p.IgnoreSystemACLs = "yes" },
		"foreign-vfs":      func(p *sharedSMBProfile) { p.VFS = append(p.VFS, "acl_tdb") },
		"guest-account":    func(p *sharedSMBProfile) { p.GuestAccount = "another" },
	} {
		t.Run(name, func(t *testing.T) {
			p := base()
			edit(&p)
			if p.validate(s, "FACCESS") == nil {
				t.Fatal("Samba restriction mismatch was ignored")
			}
		})
	}
	for _, name := range []string{"%U", ".anas-staging", "Home"} {
		s.Directory = name
		if s.validate() == nil {
			t.Fatal("unsafe shared location")
		}
	}
}
