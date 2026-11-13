// TEST_CASES: MAILACCESS-T-026
package main

import "testing"

func TestDirectoryPasswordChangeRevokesLoginSessions(t *testing.T) {
	s := testDirectoryWatchSettings(t)
	s.attributes["pwdlastset"] = true
	s.applications = []directoryApplication{{Application: "mail", Groups: []string{"APP_mail"}, Protocol: "oidc"}}
	for _, tc := range []struct {
		name, previous, current string
		revoke, invalid         bool
	}{
		{"unchanged", "134000000000000000", "134000000000000000", false, false},
		{"changed", "134000000000000000", "134000000010000000", true, false},
		{"initial-baseline", "", "134000000000000000", true, false},
		{"missing-current", "134000000000000000", "", false, true},
		{"invalid-current", "134000000000000000", "invalid", false, true},
		{"must-change", "134000000000000000", "0", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := casdoorManagedUser{ID: "id", Name: "alice", ExternalID: "anchor", Groups: []string{"anas/APP_mail"}, Properties: map[string]string{s.identityAnchor: "anchor", "pwdLastSet": tc.previous}}
			d := casdoorDirectoryUser{UID: "alice", Attributes: map[string]string{s.identityAnchor: "anchor", "pwdLastSet": tc.current}}
			requests, err := planDirectoryRevocations([]casdoorDirectoryUser{d}, []casdoorManagedUser{u}, map[string][]string{"anchor": {"anas/APP_mail"}}, s)
			if tc.invalid {
				if err == nil {
					t.Fatal("unknown password state accepted")
				}
				return
			}
			if err != nil || (len(requests) == 1) != tc.revoke {
				t.Fatalf("requests=%#v error=%v", requests, err)
			}
			if tc.revoke && (!requests[0].All || len(requests[0].PolicyApplications) != 0) {
				t.Fatal("password change must end login sessions without an application admission-loss event", requests)
			}
		})
	}
}
