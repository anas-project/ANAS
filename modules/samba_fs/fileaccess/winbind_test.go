package fileaccess

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func testPerson() directoryIdentity {
	return directoryIdentity{
		anchor: testAnchor, domainSID: testDomain, accountSID: testAccount, accountName: "alice",
		primarySID: testPrimary, flags: 512, groupSIDs: []string{testWriter, testPrimary},
	}
}

func winbindResponses() map[string]string {
	return map[string]string{
		"--domain-info=EXAMPLE":       "Name : EXAMPLE\nSID : " + testDomain + "\nActive Directory : Yes\nPrimary : Yes\n",
		"--sid-to-uid=" + testAccount: "22005",
		"--uid-to-sid=22005":          testAccount,
		"--sid-to-gid=" + testPrimary: "23001",
		"--gid-to-sid=23001":          testPrimary,
		"--user-info=EXAMPLE+alice":   "EXAMPLE+alice:*:22005:23001:Alice:/unrelated/nss/home:/bin/false",
		"--user-groups=EXAMPLE+alice": "23002\n23001\n",
		"--gid-to-sid=23002":          testWriter,
		"--sid-to-gid=" + testWriter:  "23002",
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func installWBInfo(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wbinfo"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return dir
}

// TEST_CASES: FILEACCESS-T-008
func TestWinbindProtocolExecutesFixedQueriesAndChecksRoundTrips(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "arguments")
	responses := winbindResponses()
	keys := make([]string, 0, len(responses))
	for key := range responses {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var script strings.Builder
	fmt.Fprintf(&script, "printf '%%s\\n' \"$@\" >> %s\ncase \"$1\" in\n", shellQuote(logPath))
	for _, key := range keys {
		fmt.Fprintf(&script, "%s) printf '%%s\\n' %s ;;\n", shellQuote(key), shellQuote(responses[key]))
	}
	script.WriteString("*) printf '%s\\n' 'unexpected command' >&2; exit 9 ;;\nesac\n")
	installWBInfo(t, script.String())
	reader := &winbindDirectory{workgroup: "EXAMPLE", run: runWBInfo}
	identity, err := reader.lookup(context.Background(), testPerson())
	if err != nil {
		t.Fatal(err)
	}
	if identity.Anchor != testAnchor || identity.Authority != testDomain || identity.Principal != testAccount ||
		identity.UID != 22005 || identity.GID != 23001 || !slices.Equal(identity.Groups, []uint32{23001, 23002}) {
		t.Fatalf("wrong real-command observation: %#v", identity)
	}
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 11 {
		t.Fatalf("unexpected query count %d: %s", len(lines), calls)
	}
	for _, line := range lines {
		if _, ok := responses[line]; !ok {
			t.Fatalf("unregistered command reached wbinfo: %q", line)
		}
	}
	// IDs deliberately differ from RID arithmetic. The output must use the
	// observed mappings, and the unrelated NSS home must never become a grant.
}

// TEST_CASES: FILEACCESS-T-008
func TestWinbindRejectsStaleOrUnverifiedIdentityAndGroups(t *testing.T) {
	tests := []struct{ name, key, value string }{
		{"wrong_domain", "--domain-info=EXAMPLE", "Name : EXAMPLE\nSID : S-1-5-21-9-9-9\nActive Directory : Yes\nPrimary : Yes"},
		{"trusted_not_primary", "--domain-info=EXAMPLE", "Name : EXAMPLE\nSID : " + testDomain + "\nActive Directory : Yes\nPrimary : No"},
		{"root_uid", "--sid-to-uid=" + testAccount, "0"},
		{"uid_reverse_mismatch", "--uid-to-sid=22005", testDomain + "-1200"},
		{"root_primary_gid", "--sid-to-gid=" + testPrimary, "0"},
		{"primary_gid_reverse_mismatch", "--gid-to-sid=23001", testWriter},
		{"wrong_user_record", "--user-info=EXAMPLE+alice", "EXAMPLE+mallory:*:22005:23001:Mallory:/home:/bin/false"},
		{"wrong_record_uid", "--user-info=EXAMPLE+alice", "alice:*:22006:23001:Alice:/home:/bin/false"},
		{"missing_groups", "--user-groups=EXAMPLE+alice", ""},
		{"primary_omitted", "--user-groups=EXAMPLE+alice", "23002"},
		{"root_supplementary_group", "--user-groups=EXAMPLE+alice", "23001\n0"},
		{"duplicate_group", "--user-groups=EXAMPLE+alice", "23001\n23001"},
		{"stale_group_membership", "--gid-to-sid=23002", testDomain + "-9000"},
		{"group_mapping_mismatch", "--sid-to-gid=" + testWriter, "23999"},
		{"noncanonical_numeric", "--sid-to-uid=" + testAccount, "022005"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			responses := winbindResponses()
			responses[test.key] = test.value
			reader := &winbindDirectory{workgroup: "EXAMPLE", run: func(_ context.Context, args ...string) (string, error) {
				if len(args) != 1 {
					t.Fatalf("unexpected argument vector: %q", args)
				}
				result, ok := responses[args[0]]
				if !ok {
					return "", errors.New("unregistered query")
				}
				return result, nil
			}}
			if _, err := reader.lookup(context.Background(), testPerson()); err == nil {
				t.Fatal("unverified Winbind identity was accepted")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-008
func TestWinbindOwnSIDIsNotAGroupGrantAndBuiltinStillNeedsADProof(t *testing.T) {
	for _, mode := range []string{"confirmed", "own-roundtrip-mismatch", "foreign-user", "unconfirmed-builtin", "root-own-map"} {
		t.Run(mode, func(t *testing.T) {
			person := testPerson()
			person.groupSIDs = append(person.groupSIDs, "S-1-5-32-545")
			responses := winbindResponses()
			responses["--user-groups=EXAMPLE+alice"] = "22005\n23001\n23002\n3001\n"
			responses["--gid-to-sid=22005"] = testAccount
			responses["--sid-to-gid="+testAccount] = "22005"
			responses["--gid-to-sid=3001"] = "S-1-5-32-545"
			responses["--sid-to-gid=S-1-5-32-545"] = "3001"
			switch mode {
			case "own-roundtrip-mismatch":
				responses["--sid-to-gid="+testAccount] = "22006"
			case "foreign-user":
				responses["--gid-to-sid=22005"] = testDomain + "-1200"
			case "unconfirmed-builtin":
				person.groupSIDs = testPerson().groupSIDs
			case "root-own-map":
				responses["--user-groups=EXAMPLE+alice"] = "0\n23001\n23002\n3001\n"
			}
			reader := &winbindDirectory{workgroup: "EXAMPLE", run: func(_ context.Context, args ...string) (string, error) {
				if len(args) != 1 {
					t.Fatal("unexpected query")
				}
				value, ok := responses[args[0]]
				if !ok {
					return "", errors.New("unexpected query")
				}
				return value, nil
			}}
			identity, err := reader.lookup(t.Context(), person)
			if mode == "confirmed" {
				if err != nil || !slices.Equal(identity.Groups, []uint32{3001, 23001, 23002}) {
					t.Fatal("own SID was granted or confirmed group lost", identity, err)
				}
			} else if err == nil {
				t.Fatal("unverified mapping became a group grant")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-008
func TestWBInfoRunnerPassesLiteralArgumentsWithoutShell(t *testing.T) {
	installWBInfo(t, "printf '%s' \"$1\"\n")
	argument := "--user-info=EXAMPLE+alice; printf injected"
	got, err := runWBInfo(context.Background(), argument)
	if err != nil || got != argument {
		t.Fatalf("argument was not passed literally: %q %v", got, err)
	}
}

// TEST_CASES: FILEACCESS-T-008
func TestWBInfoRunnerBoundsOutputCancellationAndDiagnostics(t *testing.T) {
	t.Run("stderr", func(t *testing.T) {
		installWBInfo(t, "printf '%s' 'sensitive-directory-response' >&2\nexit 7\n")
		result, err := runWBInfo(context.Background(), "--domain-info=EXAMPLE")
		if err == nil || result != "" || strings.Contains(err.Error(), "sensitive-directory-response") {
			t.Fatalf("child diagnostics escaped: %q %v", result, err)
		}
	})
	t.Run("output_limit", func(t *testing.T) {
		installWBInfo(t, "printf '%070000d' 0\n")
		if result, err := runWBInfo(context.Background(), "--domain-info=EXAMPLE"); err == nil || result != "" {
			t.Fatalf("oversized output accepted: %d %v", len(result), err)
		}
	})
	t.Run("cancellation", func(t *testing.T) {
		installWBInfo(t, "while :; do :; done\n")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		if _, err := runWBInfo(ctx, "--domain-info=EXAMPLE"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cancellation not preserved: %v", err)
		}
	})
}
