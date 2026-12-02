package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TEST_CASES: FILEACCESS-T-029
func TestDNSRegistrationStagesDoNotLeakOrMutateOnQueryFailure(t *testing.T) {
	for _, mode := range []string{"existing", "absent", "absent-255", "ticket", "query-before", "query-after", "delete", "add", "readback", "signal", "actual-signal", "ambiguous", "mismatch"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			runtime := filepath.Join(dir, "runtime")
			if os.Mkdir(runtime, 0700) != nil {
				t.Fatal("runtime fixture")
			}
			writeTestExecutable(t, filepath.Join(dir, "kinit"), `#!/bin/bash
IFS= read -r password
[[ "$password" == "$SAMBA_DC_ADMIN_PASSWORD" ]] || exit 97
printf '%s\n' "$KRB5CCNAME" > "$CACHE_TRACE"
printf '%s\n' "$SAMBA_DC_ADMIN_PASSWORD" >&2
if [[ "$MODE" == ticket ]]; then exit 7; fi
`)
			writeTestExecutable(t, filepath.Join(dir, "kdestroy"), `#!/bin/bash
printf '%s\n' "$SAMBA_DC_ADMIN_PASSWORD" >&2
exit 1
`)
			writeTestExecutable(t, filepath.Join(dir, "samba-tool"), `#!/bin/bash
set -eu
action=$2
printf '%s\n' "$action" >> "$TRACE_FILE"
printf '%s\n' "$SAMBA_DC_ADMIN_PASSWORD" >&2
case "$action" in
 query)
   n=0; if [[ -f "$QUERY_COUNT" ]]; then read -r n < "$QUERY_COUNT"; fi
   n=$((n+1));printf '%s\n' "$n" > "$QUERY_COUNT"
   if [[ "$MODE" == query-before ]] && ((n==1)); then echo NT_STATUS_ACCESS_DENIED >&2; exit 1; fi
   if [[ "$MODE" == signal ]] && ((n==1)); then exit 139; fi
   if [[ "$MODE" == actual-signal ]] && ((n==1)); then kill -SEGV $$; fi
   if [[ "$MODE" == ambiguous ]] && ((n==1)); then echo 'NT_STATUS_ACCESS_DENIED WERR_DNS_ERROR_NAME_DOES_NOT_EXIST' >&2; exit 1; fi
   if [[ "$MODE" == query-after ]] && ((n==2)); then echo 'Traceback (most recent call last)' >&2; exit 3; fi
   if [[ "$MODE" == absent ]] && ((n==1)); then echo WERR_DNS_ERROR_NAME_DOES_NOT_EXIST >&2; exit 1; fi
   if [[ "$MODE" == absent-255 ]] && ((n==1)); then echo 'ERROR(runtime): Record or zone does not exist. [WERR_DNS_ERROR_NAME_DOES_NOT_EXIST]' >&2; exit 255; fi
   if [[ "$MODE" == add ]] && ((n==1)); then exit 0; fi
   if ((n==1)) && [[ "$MODE" == delete ]]; then echo '  A: 192.0.2.99 (flags=0)'; exit 0; fi
   echo '  A: 192.0.2.42 (flags=0)' ;;
 delete) exit 4 ;;
 add) if [[ "$MODE" == add ]]; then exit 5; fi ;;
 *) exit 98 ;;
esac
`)
			writeTestExecutable(t, filepath.Join(dir, "python3"), `#!/bin/bash
[[ "$1" == /usr/local/libexec/anas-samba-dns-readback.py && "$2" == fs.ad.test && "$3" == 192.0.2.10 && "$4" == 192.0.2.42 ]] || exit 98
printf 'readback\n' >> "$TRACE_FILE"
printf '%s\n' "$SAMBA_DC_ADMIN_PASSWORD" >&2
if [[ "$MODE" == readback ]]; then echo 192.0.2.42; exit 9; fi
if [[ "$MODE" == mismatch ]]; then echo 192.0.2.99; else echo 192.0.2.42; fi
`)
			script, err := filepath.Abs("../samba_fs/root/usr/local/bin/register_ad_dns.sh")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", script, "192.0.2.42")
			secret := "private-password-[$;]-sentinel"
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "MODE="+mode, "XDG_RUNTIME_DIR="+runtime,
				"TRACE_FILE="+filepath.Join(dir, "trace"), "QUERY_COUNT="+filepath.Join(dir, "queries"), "CACHE_TRACE="+filepath.Join(dir, "cache"),
				"SAMBA_DC_ADMIN_NAME=Administrator", "SAMBA_DC_ADMIN_PASSWORD="+secret, "SAMBA_DC_DC_DOMAIN=dc.ad.test", "SAMBA_DC_DNS_SERVER=192.0.2.10", "SAMBA_DC_DOMAIN=ad.test", "SAMBA_FS_HOSTNAME=fs")
			body, err := cmd.CombinedOutput()
			text := string(body)
			success := mode == "existing" || mode == "absent" || mode == "absent-255"
			if (err == nil) != success {
				t.Fatalf("mode=%s err=%v output=%s", mode, err, text)
			}
			if strings.Contains(text, secret) || strings.Contains(text, runtime) || strings.Contains(text, "Traceback") || strings.Contains(text, "Segmentation fault") {
				t.Fatalf("private diagnostic escaped: %s", text)
			}
			entries, e := os.ReadDir(runtime)
			if e != nil || len(entries) != 0 {
				t.Fatal("credential/diagnostic files survived", e, entries)
			}
			want := map[string]string{"ticket": "stage=kerberos-ticket exit=7", "query-before": "stage=rpc-query-before exit=1 category=authentication_or_authorization", "query-after": "stage=rpc-query-after exit=3 category=python_exception", "delete": "stage=rpc-delete exit=4", "add": "stage=rpc-add exit=5", "readback": "stage=dns-readback exit=9", "signal": "stage=rpc-query-before exit=139 category=process_signal", "mismatch": "AD DNS resolver did not return"}[mode]
			if mode == "actual-signal" {
				want = "stage=rpc-query-before exit=139 category=process_signal"
			}
			if mode == "ambiguous" {
				want = "stage=rpc-query-before exit=1 category=authentication_or_authorization"
			}
			if want != "" && !strings.Contains(text, want) {
				t.Fatalf("missing bounded stage diagnostic %q: %s", want, text)
			}
			trace, _ := os.ReadFile(filepath.Join(dir, "trace"))
			if mode == "query-before" || mode == "signal" || mode == "actual-signal" || mode == "ambiguous" || mode == "ticket" {
				if strings.Contains(string(trace), "add") || strings.Contains(string(trace), "delete") || strings.Contains(string(trace), "readback") {
					t.Fatal("failed authority query caused subsequent operations", string(trace))
				}
			}
			if (mode == "absent" || mode == "absent-255") && string(trace) != "query\nadd\nquery\nreadback\n" {
				t.Fatal("missing record not created and verified", string(trace))
			}
		})
	}
}
