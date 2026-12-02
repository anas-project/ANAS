// TEST_CASES: MAILMOD-T-015
package dms

import (
	"slices"
	"strings"
	"testing"
)

func TestNativeRuntimeListenerAndOldWorkerFence(t *testing.T) {
	configuration := "smtp inet n - n - 2 smtpd\n127.0.0.1:2525 inet n - n - - smtpd\nsmtpd pass - - n - - smtpd\ncleanup unix n - n - 0 cleanup\n"
	want, err := nativeExpectedListeners(configuration, "all", "all")
	if err != nil || len(want) != 5 {
		t.Fatal("complete TCP and UNIX listener identities", err, want)
	}
	stale := slices.Clone(want)
	for i := range stale {
		if stale[i].Family == "tcp4" && stale[i].Port == 25 {
			stale[i].Address = "127.0.0.2"
		}
	}
	if slices.Equal(want, stale) {
		t.Fatal("same-port stale address was collapsed")
	}
	if _, err = nativeExpectedListeners(configuration+"stale inet n - n - 1 unknown-receiver\n", "all", "all"); err == nil {
		t.Fatal("unclassified native listener ignored")
	}
	if _, err = nativeExpectedListeners(configuration, "all", "unresolved.example.org"); err == nil {
		t.Fatal("unknown bind interface inferred")
	}
	service, overrides, err := nativeWorkerArguments([]string{"smtpd", "-n", "smtp", "-t", "inet", "-u", "-c", "-s", "2", "-o", "stress=yes", "-o", "smtpd_milters=unix:" + nativeAdmissionSocket})
	configured := map[string]string{"smtp/inet/smtpd_milters": "unix:" + nativeAdmissionSocket}
	if err != nil || service != "smtp/inet" || !nativeWorkerOverrides(service, overrides, configured) {
		t.Fatal("reviewed master argv rejected", err)
	}
	overrides["smtpd_milters"] = "inet:old-filter:11332"
	if nativeWorkerOverrides(service, overrides, configured) {
		t.Fatal("old worker reused new on-disk service generation")
	}
	if service, _, err = nativeWorkerArguments([]string{"cleanup", "-z", "-t", "unix", "-u"}); err != nil || service != "cleanup/unix" {
		t.Fatal("implicit -n master grammar", err)
	}
	seal := nativeHookSeal{BootTick: 200}
	if nativeAfterInstallation(nativeProcessIdentity{Birth: "199"}, seal) || nativeAfterInstallation(nativeProcessIdentity{Birth: "200"}, seal) || !nativeAfterInstallation(nativeProcessIdentity{Birth: "201"}, seal) {
		t.Fatal("pre-start worker birth boundary")
	}
	if _, _, err = nativeWorkerArguments([]string{"smtpd", "-t", "inet", "-o", "a=b", "-o", "a=c"}); err == nil {
		t.Fatal("duplicate override accepted")
	}
}
func TestNativeRoutingChecksRejectConditionalRecipients(t *testing.T) {
	safe := []byte("/^X-ANAS-Ingress-Key:/ IGNORE\nif /^Subject:/i\n/bad/ REJECT policy\nendif\n/notice/ PREPEND X-Notice: checked\n")
	if err := nativeCheckMap(safe); err != nil {
		t.Fatal("existing header refusal/ignore rules", err)
	}
	for _, action := range []string{"BCC hidden@example.org", "REDIRECT other@example.org", "FILTER smtp:relay.example.org", "${conditional_action}", "unknown"} {
		if nativeCheckMap([]byte("/rare-input/ "+action+"\n")) == nil {
			t.Fatal("conditional recipient change escaped full map audit", action)
		}
	}
	for _, text := range []string{"if /unterminated/\n/x/ IGNORE\n", "/x/ IGNORE\n CONTINUED BCC hidden@example.org\n"} {
		if nativeCheckMap([]byte(text)) == nil {
			t.Fatal("incomplete map grammar accepted")
		}
	}
	if _, err := nativeCheckPaths("socketmap:inet:example.org:123"); err == nil {
		t.Fatal("dynamic map treated as complete local policy")
	}
	c := nativeTestConfig()
	base := nativeServiceParameters(c)
	base["smtp/inet/milter_connect_macros"] = "j {daemon_name} v"
	base["smtp/inet/milter_end_of_data_macros"] = "i {daemon_name}"
	base["cleanup/unix/milter_end_of_data_macros"] = "i {daemon_name}"
	if err := nativeHookOverrides(c, base); err != nil {
		t.Fatal("positive hook overrides", err)
	}
	for _, key := range []string{"cleanup/unix/sender_bcc_maps", "cleanup/unix/recipient_bcc_maps", "smtp/inet/content_filter"} {
		next := map[string]string{}
		for k, v := range base {
			next[k] = v
		}
		next[key] = "regexp:/etc/postfix/conditional"
		if nativeHookOverrides(c, next) == nil {
			t.Fatal("service-specific recipient override ignored", key)
		}
	}
	if _, err := nativeServiceSet(strings.Replace("smtp inet n - n - - smtpd", "smtpd", "/usr/lib/postfix/sbin/smtpd", 1)); err != nil {
		t.Fatal("absolute smtpd bypassed surface inventory", err)
	}
}
