// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestNativeWriteServiceParameterWhitespace(t *testing.T) {
	const entry = "smtp inet n - n - - smtpd -o content_filter= -o smtpd_client_restrictions={ permit_mynetworks, reject }"
	const key = "smtp/inet/milter_connect_macros"
	const value = "j {daemon_name} {daemon_addr} v _"
	for _, failAt := range []int{0, 1, 2, 3} {
		t.Run("failure-at-"+strconv.Itoa(failAt), func(t *testing.T) {
			calls := 0
			run := func(_ context.Context, name string, args ...string) (string, error) {
				calls++
				want := [][]string{{"-PX", key}, {"-M", "smtp/inet"}, {"-M", "smtp/inet=" + entry + " -o {milter_connect_macros=" + value + "}"}}[calls-1]
				if name != "/usr/sbin/postconf" || !slices.Equal(args, want) {
					t.Fatalf("unexpected command %s %q; want %q", name, args, want)
				}
				if calls == failAt {
					return "", errors.New("postconf failed")
				}
				if calls == 2 {
					return entry + "\n", nil
				}
				return "", nil
			}
			err := nativeWriteServiceParameter(t.Context(), run, key, value)
			if (err != nil) != (failAt != 0) || (failAt != 0 && calls != failAt) {
				t.Fatalf("calls=%d failure=%d err=%v", calls, failAt, err)
			}
		})
	}
}

func TestNativeInstallFailurePreservesErrorAndStage(t *testing.T) {
	err := ConfigureNativeAdmission(t.Context(), nil)
	if !errors.Is(err, ErrNativeAdmission) || !strings.Contains(err.Error(), "install stage descriptor") {
		t.Fatalf("missing installation failure contract: %v", err)
	}
}

func TestNativeGlobalConfigurationPostfixParameters(t *testing.T) {
	c := directDeploymentConfig()
	base := map[string]string{
		"smtpd_milters": "inet:localhost:11332", "anas_intake_native_milters": "inet:localhost:11332",
		"virtual_alias_maps": "texthash:/etc/postfix/virtual", "myhostname": c.SMTPHost,
		"enable_long_queue_ids": "yes", "virtual_mailbox_domains": "/etc/postfix/vhost",
		"queue_directory": "/var/spool/postfix", "enable_original_recipient": "yes",
	}
	for _, drift := range []string{"", "virtual_alias_domains", "queue_directory"} {
		t.Run("drift-"+drift, func(t *testing.T) {
			run := func(_ context.Context, _ string, args ...string) (string, error) {
				var lines []string
				for _, key := range args {
					if key == "-x" {
						continue
					}
					if key == "pid_directory" {
						t.Fatal("queried nonexistent Postfix parameter; PID identity uses the real master.pid file")
					}
					value := base[key]
					if drift != "" && key == drift {
						value = "unexpected"
					}
					lines = append(lines, key+" = "+value)
				}
				return strings.Join(lines, "\n"), nil
			}
			_, err := nativeGlobalConfiguration(t.Context(), c, run)
			if (err != nil) != (drift != "") {
				t.Fatalf("drift=%q err=%v", drift, err)
			}
		})
	}
}

func TestNativeWriteServiceParameterRejectsAmbiguousReadback(t *testing.T) {
	calls := 0
	run := func(_ context.Context, _ string, args ...string) (string, error) {
		calls++
		if calls == 1 {
			return "", nil
		}
		if calls != 2 || !slices.Equal(args, []string{"-M", "smtp/inet"}) {
			t.Fatal("wrote service after invalid readback")
		}
		return "smtp inet n - n - - smtpd\nsubmission inet n - n - - smtpd\n", nil
	}
	if nativeWriteServiceParameter(t.Context(), run, "smtp/inet/milter_connect_macros", "j v") == nil || calls != 2 {
		t.Fatal("ambiguous readback accepted")
	}
}
