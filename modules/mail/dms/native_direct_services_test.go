// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// These command models test the guarded setup transition only. They are not
// evidence of a running Postfix, public SMTP, TLS macros or native delivery.
const directManagedMaster = `smtp inet n - n - 1 postscreen
smtpd pass - - n - - smtpd -o smtpd_client_restrictions={ permit_mynetworks,  reject_unknown_client_hostname }
submission inet n - n - - smtpd -o smtpd_sasl_auth_enable=yes
submissions inet n - n - - smtpd -o smtpd_tls_wrappermode=yes
127.0.0.1:2525 inet n - n - - smtpd -o cleanup_service_name=anas_intake_cleanup
tlsproxy unix - - n - 0 tlsproxy
dnsblog unix - - n - 0 dnsblog
smtp unix - - n - - smtp
`

func directDeploymentConfig() *NativeInboundConfig {
	c := nativeTestConfig()
	c.ReceivingMode = "direct"
	c.SMTPDServices = []string{"smtp/inet", "submission/inet", "submissions/inet"}
	return c
}

func directDeploymentRunner(t *testing.T, raw string, target string, corrupt bool, failRemove bool) (nativeCommand, *[][]string) {
	t.Helper()
	entries, err := nativeDirectMasterEntries(raw)
	if err != nil {
		t.Fatal(err)
	}
	calls := [][]string{}
	run := func(ctx context.Context, name string, args ...string) (string, error) {
		if ctx != context.Background() || name != "/usr/sbin/postconf" {
			t.Fatal("setup changed the original context or executable")
		}
		calls = append(calls, slices.Clone(args))
		switch {
		case slices.Equal(args, []string{"-h", "smtpd_service_name"}):
			return target + "\n", nil
		case len(args) == 2 && args[0] == "-M" && strings.HasPrefix(args[1], "smtp/inet="):
			entries["smtp/inet"] = strings.TrimPrefix(args[1], "smtp/inet=")
			return "", nil
		case slices.Equal(args, []string{"-MX", "smtpd/pass"}):
			if failRemove {
				return "", errors.New("original command failed")
			}
			delete(entries, "smtpd/pass")
			return "", nil
		case slices.Equal(args, []string{"-M"}):
			if corrupt {
				entries["submission/inet"] += " -o smtpd_sasl_auth_enable=no"
			}
			keys := make([]string, 0, len(entries))
			for key := range entries {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			lines := make([]string, 0, len(keys))
			for _, key := range keys {
				lines = append(lines, entries[key])
			}
			return strings.Join(lines, "\n") + "\n", nil
		default:
			t.Fatalf("unexpected setup operation %q", args)
			return "", errors.New("unexpected command")
		}
	}
	return run, &calls
}

func TestNativeDirectSMTPDeploymentConvertsManagedPostscreenOnce(t *testing.T) {
	c := directDeploymentConfig()
	run, calls := directDeploymentRunner(t, directManagedMaster, "smtpd", false, false)
	after, err := nativePrepareDirectSMTP(context.Background(), c, directManagedMaster, run)
	if err != nil || len(*calls) != 4 {
		t.Fatalf("guarded original conversion failed: %v, calls=%v", err, *calls)
	}
	beforeEntries, _ := nativeDirectMasterEntries(directManagedMaster)
	afterEntries, _ := nativeDirectMasterEntries(after)
	for _, unchanged := range []string{"submission/inet", "submissions/inet", "127.0.0.1:2525/inet", "tlsproxy/unix", "dnsblog/unix", "smtp/unix"} {
		if beforeEntries[unchanged] != afterEntries[unchanged] {
			t.Fatalf("unrelated service changed: %s", unchanged)
		}
	}
	if _, exists := afterEntries["smtpd/pass"]; exists || !strings.HasSuffix(afterEntries["smtp/inet"], "-o smtpd_client_restrictions={ permit_mynetworks,  reject_unknown_client_hostname }") {
		t.Fatal("old pass remains or original smtpd argument whitespace changed")
	}
	count := len(*calls)
	if again, err := nativePrepareDirectSMTP(context.Background(), c, after, run); err != nil || again != after || len(*calls) != count {
		t.Fatal("complete direct set was not an idempotent read")
	}
	legacy := nativeTestConfig()
	if unchanged, err := nativePrepareDirectSMTP(context.Background(), legacy, directManagedMaster, run); err != nil || unchanged != directManagedMaster || len(*calls) != count {
		t.Fatal("non-direct deployment changed")
	}
}

func TestNativeDirectSMTPDeploymentRejectsUnknownOrDrift(t *testing.T) {
	cases := []struct {
		name, raw, target   string
		corrupt, failRemove bool
		calls               int
	}{
		{"unknown-extra-smtpd", directManagedMaster + "other inet n - n - - smtpd\n", "smtpd", false, false, 0},
		{"undeclared-second-postscreen", directManagedMaster + "other inet n - n - 1 postscreen\n", "smtpd", false, false, 0},
		{"already-direct-extra-postscreen", strings.Replace(directManagedMaster, "smtp inet n - n - 1 postscreen\nsmtpd pass - - n - - smtpd", "smtp inet n - n - - smtpd", 1) + "other inet n - n - 1 postscreen\n", "smtpd", false, false, 0},
		{"absolute-extra-postscreen", directManagedMaster + "other inet n - n - 1 /usr/lib/postfix/sbin/postscreen\n", "smtpd", false, false, 0},
		{"changed-frontend", strings.Replace(directManagedMaster, "1 postscreen", "1 postscreen -o smtpd_service_name=other", 1), "smtpd", false, false, 0},
		{"nonliteral-dispatch", directManagedMaster, "$other", false, false, 1},
		{"readback-drift", directManagedMaster, "smtpd", true, false, 4},
		{"original-remove-failure", directManagedMaster, "smtpd", false, true, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run, calls := directDeploymentRunner(t, tc.raw, tc.target, tc.corrupt, tc.failRemove)
			if result, err := nativePrepareDirectSMTP(context.Background(), directDeploymentConfig(), tc.raw, run); err == nil || result != "" || len(*calls) != tc.calls {
				t.Fatalf("unknown setup admitted or retried: result=%q error=%v calls=%v", result, err, *calls)
			}
		})
	}
}
