// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import "testing"

func TestNativeMilterSeparatesConnectionAndCleanupDaemons(t *testing.T) {
	c := directDeploymentConfig()
	for _, tc := range []struct {
		name, service, connection, eom string
		want                           bool
	}{
		{"smtp", "smtp/inet", "anas-native-0", nativeCleanupDaemon, true},
		{"submission", "submission/inet", "anas-native-1", nativeCleanupDaemon, true},
		{"wrong-service", "submission/inet", "anas-native-0", nativeCleanupDaemon, false},
		{"missing-connection", "smtp/inet", "", nativeCleanupDaemon, false},
		{"old-eom-assumption", "smtp/inet", "anas-native-0", "anas-native-0", false},
		{"wrong-cleanup", "smtp/inet", "anas-native-0", "other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &nativeMilterMessage{peer: &nativeQueuePeer{Service: tc.service}, connectionDaemon: tc.connection, daemon: tc.eom}
			if got := nativeMilterDaemonsMatch(c, state); got != tc.want {
				t.Fatalf("daemon stage binding = %t; want %t", got, tc.want)
			}
		})
	}
}

func TestNativeCleanupMacrosRemainRequired(t *testing.T) {
	c := directDeploymentConfig()
	base := nativeServiceParameters(c)
	for name, required := range nativeAdmissionMacros(c) {
		value, err := nativeMacroList("", required...)
		if err != nil {
			t.Fatal(err)
		}
		for _, service := range nativeMacroServices(c, name) {
			base[service+"/"+name] = value
		}
	}
	if err := nativeHookOverrides(c, base); err != nil {
		t.Fatal(err)
	}
	delete(base, "cleanup/unix/milter_end_of_data_macros")
	if nativeHookOverrides(c, base) == nil {
		t.Fatal("missing cleanup EOM macros accepted")
	}
}
