package fileaccess

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

type directoryFunc func(context.Context, string, time.Time) (directoryIdentity, error)

func (f directoryFunc) lookup(ctx context.Context, anchor string, now time.Time) (directoryIdentity, error) {
	return f(ctx, anchor, now)
}

type accountDirectoryFuncs struct {
	directoryFunc
	account func(context.Context, string, time.Time) (directoryIdentity, error)
}

func (f accountDirectoryFuncs) lookupAccount(ctx context.Context, account string, now time.Time) (directoryIdentity, error) {
	return f.account(ctx, account, now)
}

type winbindFunc func(context.Context, directoryIdentity) (access.Identity, error)

func (f winbindFunc) lookup(ctx context.Context, person directoryIdentity) (access.Identity, error) {
	return f(ctx, person)
}

func identityFixture() access.Identity {
	return access.Identity{
		Anchor: testAnchor, Authority: testDomain, Principal: testAccount,
		UID: 22005, GID: 23001, Groups: []uint32{23001, 23002},
	}
}
func mappingFixture() access.MappingObservation {
	return access.MappingObservation{UIDMap: "0 0 4294967295\n", GIDMap: "0 0 4294967295\n"}
}

// TEST_CASES: FILEACCESS-T-009
func TestResolverRequiresConsistentDirectoryAndWinbindObservations(t *testing.T) {
	for _, mode := range []string{"stable", "renamed", "group_changed", "mapping_changed", "directory_failed", "unsafe_home_label"} {
		t.Run(mode, func(t *testing.T) {
			directoryCalls, winbindCalls := 0, 0
			resolver := &Resolver{
				mapping: func() (access.MappingObservation, error) { return mappingFixture(), nil }, now: time.Now,
				directory: directoryFunc(func(_ context.Context, anchor string, _ time.Time) (directoryIdentity, error) {
					directoryCalls++
					if anchor != testAnchor {
						t.Fatal("resolver changed the requested anchor")
					}
					person := testPerson()
					if directoryCalls == 2 {
						switch mode {
						case "renamed":
							person.accountName = "new-label"
						case "group_changed":
							person.groupSIDs = []string{testPrimary}
						case "directory_failed":
							return directoryIdentity{}, errors.New("directory unavailable")
						}
					}
					if mode == "unsafe_home_label" {
						person.accountName = "../reused"
					}
					return person, nil
				}),
				winbind: winbindFunc(func(context.Context, directoryIdentity) (access.Identity, error) {
					winbindCalls++
					identity := identityFixture()
					if mode == "mapping_changed" && winbindCalls == 2 {
						identity.UID++
					}
					return identity, nil
				}),
			}
			candidate, err := resolver.Resolve(context.Background(), testAnchor)
			if mode == "stable" {
				if err != nil || candidate.AccountName != "alice" || candidate.HomeRelative != "Home/alice" ||
					candidate.Identity.UID != 22005 || directoryCalls != 2 || winbindCalls != 2 {
					t.Fatalf("stable resolution: %#v %v calls=%d/%d", candidate, err, directoryCalls, winbindCalls)
				}
			} else if err == nil {
				t.Fatal("changing or incomplete identity was accepted")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-009
func TestResolverRejectsUnsupportedNamespaceBeforeDirectoryQueries(t *testing.T) {
	resolver := &Resolver{
		mapping: func() (access.MappingObservation, error) {
			return access.MappingObservation{UIDMap: "0 100000 65536\n", GIDMap: "0 100000 65536\n"}, nil
		},
		directory: directoryFunc(func(context.Context, string, time.Time) (directoryIdentity, error) {
			t.Fatal("unsupported namespace reached LDAP")
			return directoryIdentity{}, nil
		}),
		now: time.Now,
	}
	if _, err := resolver.Resolve(context.Background(), testAnchor); err == nil {
		t.Fatal("remapped provider namespace was accepted")
	}
}

// TEST_CASES: FILEACCESS-T-009
func TestMappingObservationReadsActualFilesAndFailsClosed(t *testing.T) {
	dir := t.TempDir()
	uidPath, gidPath := filepath.Join(dir, "uid_map"), filepath.Join(dir, "gid_map")
	for _, name := range []string{uidPath, gidPath} {
		if err := os.WriteFile(name, []byte("         0          0 4294967295\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	observed, err := readMappingFiles(uidPath, gidPath)
	if err != nil || observed.Validate() != nil || observed.UIDMap != "         0          0 4294967295\n" {
		t.Fatalf("mapping read: %#v %v", observed, err)
	}
	if err := os.WriteFile(gidPath, []byte("0 200000 65536\n"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err = readMappingFiles(uidPath, gidPath)
	if err != nil || observed.Validate() == nil {
		t.Fatalf("mapping reader concealed an unsupported map: %#v %v", observed, err)
	}
	if err := os.WriteFile(uidPath, []byte(strings.Repeat("x", 1025)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readMappingFiles(uidPath, gidPath); err == nil {
		t.Fatal("oversized mapping file accepted")
	}
	if _, err := readMappingFiles(filepath.Join(dir, "missing"), gidPath); err == nil {
		t.Fatal("missing mapping file accepted")
	}
}

// TEST_CASES: FILEACCESS-T-007
func TestConfigUsesExplicitReadOnlyDirectoryEnvironment(t *testing.T) {
	config := testConfig()
	env := map[string]string{
		"SAMBA_DC_LDAPS_SERVER_URL_PORT": config.LDAPURL, "SAMBA_DC_LDAP_BIND_DN": config.BindDN,
		"SAMBA_DC_LDAP_BIND_PASSWORD": config.BindPassword, "SAMBA_DC_BASE_DN": config.BaseDN,
		"SAMBA_DC_BASE_USERS_DN": config.UsersDN, "SAMBA_DC_WORKGROUP": config.Workgroup,
		"SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE":        config.AnchorAttribute,
		"SAMBA_DC_IDENTITY_ANCHOR_BINARY_ATTRIBUTE": config.BinaryAnchorAttribute,
	}
	getenv := func(key string) string { return env[key] }
	got, err := ConfigFromEnv(getenv)
	if err != nil || got != config {
		t.Fatalf("scoped config: %#v %v", got, err)
	}
	delete(env, "SAMBA_DC_LDAP_BIND_PASSWORD")
	env["SAMBA_DC_ADMIN_PASSWORD"] = "administrative-password-must-not-be-used"
	if _, err := ConfigFromEnv(getenv); err == nil || strings.Contains(err.Error(), "administrative-password-must-not-be-used") {
		t.Fatalf("read-only credential was replaced or exposed: %v", err)
	}
}

// TEST_CASES: FILEACCESS-T-012
func TestResolveAccountRevalidatesNameAnchorAndWinbindIdentity(t *testing.T) {
	for _, mode := range []string{"stable", "name_changed", "anchor_changed", "authority_changed", "principal_changed", "status_changed", "expiry_changed", "groups_changed", "initial_query_failed", "final_query_failed", "anchor_absent", "anchor_label_mismatch", "resolved_principal_mismatch", "canceled_after_lookup"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			accountCalls := 0
			var observations []string
			resolver := &Resolver{
				mapping: func() (access.MappingObservation, error) { return mappingFixture(), nil }, now: time.Now,
				directory: accountDirectoryFuncs{
					directoryFunc: func(_ context.Context, anchor string, _ time.Time) (directoryIdentity, error) {
						observations = append(observations, "anchor:"+anchor)
						if anchor != testAnchor {
							t.Fatalf("name lookup did not supply the anchor: %q", anchor)
						}
						if mode == "anchor_absent" {
							return directoryIdentity{}, errors.New("anchor is no longer unique")
						}
						person := testPerson()
						if mode == "anchor_label_mismatch" {
							person.accountName = "someone-else"
						}
						return person, nil
					},
					account: func(_ context.Context, account string, _ time.Time) (directoryIdentity, error) {
						accountCalls++
						observations = append(observations, "account:"+account)
						if account != "alice" {
							t.Fatalf("adapter name was transformed: %q", account)
						}
						if mode == "initial_query_failed" && accountCalls == 1 || mode == "final_query_failed" && accountCalls == 2 {
							return directoryIdentity{}, errors.New("account query unavailable")
						}
						person := testPerson()
						if accountCalls == 2 {
							switch mode {
							case "name_changed":
								person.accountName = "renamed"
							case "anchor_changed":
								person.anchor = "87654321-1234-5678-9abc-def012345678"
							case "authority_changed":
								person.domainSID = "S-1-5-21-444-555-666"
							case "principal_changed":
								person.accountSID = testDomain + "-1200"
							case "status_changed":
								person.flags = 514
							case "expiry_changed":
								person.expires = 116444736010000000
							case "groups_changed":
								person.groupSIDs = []string{testPrimary}
							case "canceled_after_lookup":
								cancel()
							}
						}
						return person, nil
					},
				},
				winbind: winbindFunc(func(_ context.Context, person directoryIdentity) (access.Identity, error) {
					observations = append(observations, "winbind:"+person.anchor)
					identity := identityFixture()
					if mode == "resolved_principal_mismatch" {
						identity.Principal = testDomain + "-1200"
					}
					return identity, nil
				}),
			}
			candidate, err := resolver.ResolveAccount(ctx, "alice")
			if mode != "stable" {
				if err == nil || candidate.AccountName != "" || candidate.Identity.Anchor != "" {
					t.Fatalf("inconsistent account returned a usable candidate: %#v %v", candidate, err)
				}
				return
			}
			wantObservations := []string{"account:alice", "anchor:" + testAnchor, "winbind:" + testAnchor, "anchor:" + testAnchor, "winbind:" + testAnchor, "account:alice"}
			if err != nil || !sameIdentity(candidate.Identity, identityFixture()) ||
				candidate.AccountName != "alice" || candidate.HomeRelative != "Home/alice" ||
				!slices.Equal(observations, wantObservations) {
				t.Fatalf("canonical account did not use the verified anchor/Winbind path: %#v %v observations=%v", candidate, err, observations)
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-012
func TestResolveAccountRejectsAliasesAndUnsupportedNamespaceBeforeLookup(t *testing.T) {
	reader := accountDirectoryFuncs{
		directoryFunc: func(context.Context, string, time.Time) (directoryIdentity, error) {
			t.Fatal("unsupported adapter input reached anchor lookup")
			return directoryIdentity{}, nil
		},
		account: func(context.Context, string, time.Time) (directoryIdentity, error) {
			t.Fatal("unsupported adapter input reached account lookup")
			return directoryIdentity{}, nil
		},
	}
	resolver := &Resolver{
		directory: reader, now: time.Now,
		mapping: func() (access.MappingObservation, error) { return mappingFixture(), nil },
	}
	for _, account := range []string{"", "EXAMPLE+alice", "EXAMPLE\\alice", "alice@example.test", " alice", "alice ", "alice.", "../alice", "alice\n"} {
		if _, err := resolver.ResolveAccount(context.Background(), account); err == nil {
			t.Fatalf("noncanonical adapter account %q was accepted", account)
		}
	}
	resolver.mapping = func() (access.MappingObservation, error) {
		return access.MappingObservation{UIDMap: "0 100000 65536\n", GIDMap: "0 100000 65536\n"}, nil
	}
	if _, err := resolver.ResolveAccount(context.Background(), "alice"); err == nil {
		t.Fatal("remapped provider namespace reached account resolution")
	}
	resolver.directory = reader.directoryFunc
	if _, err := resolver.ResolveAccount(context.Background(), "alice"); err == nil {
		t.Fatal("directory without canonical account lookup was accepted")
	}
}
