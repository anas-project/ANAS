package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
)

// TestIdentityChainAgainstLiveDirectory drives the real authorization chain
// for one `@` request: Forgejo's fixed user ID and external authentication
// binding, the repository permission, and CAP_ai_agent_use membership read
// over LDAPS from a Samba AD DC that carries the ANAS identity schema. It is
// opt-in; the fixture provides the directory users named below.
//
//	AI_AGENT_TEST_FORGEJO_URL / _USER / _PASSWORD / _ORG   Forgejo administrator fixture
//	AI_AGENT_TEST_FORGEJO_AUTH_SOURCE_ID                   an external authentication source ID
//	AI_AGENT_TEST_FORGEJO_REPO_PRIVATE                     private repository in _ORG
//	AI_AGENT_TEST_LDAP_URL / _CA_FILE                      ldaps://<dc-host>:636 and its CA
//	AI_AGENT_TEST_LDAP_BIND_DN / _BIND_PASSWORD            read-only bind
//	AI_AGENT_TEST_LDAP_ADMIN_DN / _ADMIN_PASSWORD          used only to change membership/status
//	AI_AGENT_TEST_LDAP_USERS_DN / _GROUPS_DN / _CAP_DN
//
// Directory users (anasIdentityAnchor = the user's objectGUID, as the anchor
// worker writes it): alice direct member,
// carol via a nested group, dave through his primary group, frank direct
// member (removed during the test), erin direct member (disabled during the
// test), bob not a member, mallory a member without repository access.
func TestIdentityChainAgainstLiveDirectory(t *testing.T) {
	env := func(key string) string { return os.Getenv("AI_AGENT_TEST_" + key) }
	required := []string{"FORGEJO_URL", "FORGEJO_USER", "FORGEJO_PASSWORD", "FORGEJO_ORG", "FORGEJO_AUTH_SOURCE_ID",
		"FORGEJO_REPO_PRIVATE", "LDAP_URL", "LDAP_CA_FILE", "LDAP_BIND_DN", "LDAP_BIND_PASSWORD", "LDAP_ADMIN_DN",
		"LDAP_ADMIN_PASSWORD", "LDAP_USERS_DN", "LDAP_GROUPS_DN", "LDAP_CAP_DN"}
	for _, key := range required {
		if env(key) == "" {
			t.Skip("set the AI_AGENT_TEST_FORGEJO_* and AI_AGENT_TEST_LDAP_* identity variables to run this test")
		}
	}
	ctx := context.Background()
	baseURL, admin, password := env("FORGEJO_URL"), env("FORGEJO_USER"), env("FORGEJO_PASSWORD")
	sourceID, err := strconv.ParseInt(env("FORGEJO_AUTH_SOURCE_ID"), 10, 64)
	if err != nil || sourceID <= 0 {
		t.Fatalf("AI_AGENT_TEST_FORGEJO_AUTH_SOURCE_ID must be a positive ID")
	}
	repo, err := ParseRepo(env("FORGEJO_ORG") + "/" + env("FORGEJO_REPO_PRIVATE"))
	if err != nil {
		t.Fatalf("repository: %v", err)
	}
	pem, err := os.ReadFile(env("LDAP_CA_FILE"))
	if err != nil {
		t.Fatalf("read CA: %v", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("the CA file holds no certificate")
	}
	usageGroup := "CN=" + UsageGroup + "," + env("LDAP_CAP_DN")
	dirConfig := DirectoryConfig{URL: env("LDAP_URL"), BindDN: env("LDAP_BIND_DN"), Password: env("LDAP_BIND_PASSWORD"),
		UsersDN: env("LDAP_USERS_DN"), GroupsDN: env("LDAP_GROUPS_DN"), UsageGroupDN: usageGroup, AnchorAttribute: "anasIdentityAnchor"}
	directory, err := NewLDAPMembershipReader(dirConfig, roots)
	if err != nil {
		t.Fatalf("NewLDAPMembershipReader: %v", err)
	}
	redactor := NewRedactor(password, env("LDAP_BIND_PASSWORD"), env("LDAP_ADMIN_PASSWORD"))
	forgejo := &forgejoClient{baseURL: strings.TrimRight(baseURL, "/"), username: admin, password: password,
		redactor: redactor, http: defaultHTTPClient()}
	store := NewMemoryStore()
	engine := &PolicyEngine{Store: store, Permissions: NewPermissionReader(baseURL, admin, password, redactor),
		Directory: directory, Registry: testRegistry(t), Settings: func(Repo) RepoSettings { return RepoSettings{Enabled: true} }}

	dirAdmin := ldapAdmin(t, env("LDAP_URL"), roots, env("LDAP_ADMIN_DN"), env("LDAP_ADMIN_PASSWORD"))
	defer dirAdmin.Close()
	anchors := map[string]string{}
	for _, name := range []string{"alice", "bob", "carol", "dave", "erin", "frank", "mallory"} {
		anchors[name] = directoryAnchor(t, dirAdmin, env("LDAP_USERS_DN"), name)
	}

	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 36)
	type person struct {
		login string
		id    int64
	}
	external := func(name string, collaborate bool) person {
		t.Helper()
		login := name + "-" + suffix
		var created ForgejoUser
		body := map[string]any{"username": login, "email": login + "@localhost.invalid", "password": suffix + "-Aa1!x" + suffix,
			"must_change_password": false, "source_id": sourceID, "login_name": anchors[name]}
		if err := forgejo.do(ctx, http.MethodPost, "/api/v1/admin/users", body, &created, nil, http.StatusCreated); err != nil {
			t.Fatalf("create Forgejo user %s: %v", login, err)
		}
		if collaborate {
			if err := forgejo.do(ctx, http.MethodPut, "/api/v1/repos/"+repo.Owner+"/"+repo.Name+"/collaborators/"+login,
				map[string]any{"permission": "read"}, nil, nil, http.StatusNoContent); err != nil {
				t.Fatalf("grant %s read: %v", login, err)
			}
		}
		return person{login, created.ID}
	}
	event := 0
	decide := func(p person) Decision {
		t.Helper()
		event++
		d, err := engine.Decide(ctx, Request{User: p.login, UserID: p.id, Repo: repo, Issue: 1, Agent: "codex",
			Action: ActionReply, Source: "webhook", EventID: "live-" + suffix + "-" + strconv.Itoa(event)})
		if err != nil {
			t.Fatalf("Decide(%s): %v", p.login, err)
		}
		return d
	}
	expect := func(label string, d Decision, allowed bool, reason string) {
		t.Helper()
		if d.Allowed != allowed || (reason != "" && !strings.Contains(d.Reason, reason)) {
			t.Errorf("%s: allowed=%v reason=%q; want allowed=%v reason containing %q", label, d.Allowed, d.Reason, allowed, reason)
		}
	}

	alice, carol, dave := external("alice", true), external("carol", true), external("dave", true)
	bob, mallory := external("bob", true), external("mallory", false)
	frank, erin := external("frank", true), external("erin", true)

	expect("direct member", decide(alice), true, "")
	if d := decide(alice); d.Principal.DirectoryAnchor != anchors["alice"] || d.Principal.AuthSourceID != sourceID {
		t.Errorf("principal = %+v; want the external binding and anchor", d.Principal)
	}
	expect("nested-group member", decide(carol), true, "")
	expect("primary-group member", decide(dave), true, "")
	expect("non-member", decide(bob), false, UsageGroup)
	expect("member without repository access", decide(mallory), false, "cannot access this repository")

	var self ForgejoUser
	if err := forgejo.do(ctx, http.MethodGet, "/api/v1/users/"+admin, nil, &self, nil, http.StatusOK); err != nil {
		t.Fatalf("read administrator: %v", err)
	}
	expect("local account", decide(person{admin, self.ID}), false, "")

	// Live revocation: no cache, so the next decision already sees it.
	frankDN := userDN(t, dirAdmin, env("LDAP_USERS_DN"), "frank")
	expect("member before removal", decide(frank), true, "")
	modifyMember(t, dirAdmin, usageGroup, frankDN, false)
	expect("removed from group", decide(frank), false, UsageGroup)
	modifyMember(t, dirAdmin, usageGroup, frankDN, true)

	erinDN := userDN(t, dirAdmin, env("LDAP_USERS_DN"), "erin")
	expect("enabled member", decide(erin), true, "")
	setDisabled(t, dirAdmin, erinDN, true)
	expect("disabled account", decide(erin), false, UsageGroup)
	setDisabled(t, dirAdmin, erinDN, false)

	// Same login recreated: the old fixed ID must not inherit the new account.
	if err := forgejo.do(ctx, http.MethodDelete, "/api/v1/admin/users/"+alice.login+"?purge=true", nil, nil, nil, http.StatusNoContent); err != nil {
		t.Fatalf("delete %s: %v", alice.login, err)
	}
	var recreated ForgejoUser
	if err := forgejo.do(ctx, http.MethodPost, "/api/v1/admin/users", map[string]any{"username": alice.login,
		"email": alice.login + "@localhost.invalid", "password": suffix + "-Aa1!x" + suffix, "must_change_password": false,
		"source_id": sourceID, "login_name": anchors["bob"]}, &recreated, nil, http.StatusCreated); err != nil {
		t.Fatalf("recreate %s: %v", alice.login, err)
	}
	if recreated.ID == alice.id {
		t.Fatalf("Forgejo reused user ID %d", alice.id)
	}
	_ = forgejo.do(ctx, http.MethodPut, "/api/v1/repos/"+repo.Owner+"/"+repo.Name+"/collaborators/"+alice.login,
		map[string]any{"permission": "read"}, nil, nil, http.StatusNoContent)
	expect("stale ID after same-name recreation", decide(alice), false, "verified")

	// Directory failure denies; it never falls back to an earlier answer.
	badRoots := x509.NewCertPool()
	broken, err := NewLDAPMembershipReader(dirConfig, badRoots)
	if err != nil {
		t.Fatalf("NewLDAPMembershipReader: %v", err)
	}
	engine.Directory = broken
	expect("untrusted directory certificate", decide(carol), false, "could not be verified")
	wrong := dirConfig
	wrong.Password = "not-the-password"
	if broken, err = NewLDAPMembershipReader(wrong, roots); err != nil {
		t.Fatalf("NewLDAPMembershipReader: %v", err)
	}
	engine.Directory = broken
	expect("rejected bind", decide(carol), false, "could not be verified")

	audit, err := store.Audit(ctx, 1000)
	if err != nil {
		t.Fatalf("Audit: %v", err)
	}
	var denied int
	for _, record := range audit {
		if record.Decision == "denied" {
			denied++
		}
	}
	if len(audit) != event || denied == 0 {
		t.Errorf("audit has %d records (%d denied); want one per decision (%d)", len(audit), denied, event)
	}
	t.Logf("%d decisions, %d denied, all audited", len(audit), denied)
}

func ldapAdmin(t *testing.T, rawURL string, roots *x509.CertPool, dn, password string) *ldap.Conn {
	t.Helper()
	host := strings.TrimPrefix(rawURL, "ldaps://")
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	conn, err := ldap.DialURL(rawURL, ldap.DialWithTLSConfig(&tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12}))
	if err != nil {
		t.Fatalf("directory admin connection: %v", err)
	}
	if err := conn.Bind(dn, password); err != nil {
		conn.Close()
		t.Fatalf("directory admin bind failed")
	}
	return conn
}

func directoryAnchor(t *testing.T, conn *ldap.Conn, base, account string) string {
	t.Helper()
	result, err := conn.Search(ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 10, false,
		"(sAMAccountName="+ldap.EscapeFilter(account)+")", []string{"anasIdentityAnchor"}, nil))
	if err != nil || len(result.Entries) != 1 || result.Entries[0].GetAttributeValue("anasIdentityAnchor") == "" {
		t.Fatalf("read the anchor of %s: %v", account, err)
	}
	return result.Entries[0].GetAttributeValue("anasIdentityAnchor")
}

func userDN(t *testing.T, conn *ldap.Conn, base, account string) string {
	t.Helper()
	result, err := conn.Search(ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 10, false,
		"(sAMAccountName="+ldap.EscapeFilter(account)+")", []string{"1.1"}, nil))
	if err != nil || len(result.Entries) != 1 {
		t.Fatalf("find directory user %s: %v", account, err)
	}
	return result.Entries[0].DN
}

func modifyMember(t *testing.T, conn *ldap.Conn, group, member string, add bool) {
	t.Helper()
	request := ldap.NewModifyRequest(group, nil)
	if add {
		request.Add("member", []string{member})
	} else {
		request.Delete("member", []string{member})
	}
	if err := conn.Modify(request); err != nil {
		t.Fatalf("change membership of %s: %v", member, err)
	}
}

func setDisabled(t *testing.T, conn *ldap.Conn, dn string, disabled bool) {
	t.Helper()
	result, err := conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 10, false,
		"(objectClass=user)", []string{"userAccountControl"}, nil))
	if err != nil || len(result.Entries) != 1 {
		t.Fatalf("read account control of %s: %v", dn, err)
	}
	flags, err := strconv.ParseUint(result.Entries[0].GetAttributeValue("userAccountControl"), 10, 32)
	if err != nil {
		t.Fatalf("parse account control: %v", err)
	}
	if disabled {
		flags |= 2
	} else {
		flags &^= 2
	}
	request := ldap.NewModifyRequest(dn, nil)
	request.Replace("userAccountControl", []string{fmt.Sprint(flags)})
	if err := conn.Modify(request); err != nil {
		t.Fatalf("set account control of %s: %v", dn, err)
	}
}
