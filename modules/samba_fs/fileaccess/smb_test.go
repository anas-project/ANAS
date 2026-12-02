package fileaccess

import (
	"os"
	"strings"
	"testing"
)

// TEST_CASES: FILEACCESS-T-015
func TestSMBTemplateUsesSharedEnsureAndClosesFailedConnections(t *testing.T) {
	template, err := os.ReadFile("../samba_fs/root/etc/samba/smb.conf.envsubst")
	if err != nil {
		t.Fatal(err)
	}
	home := strings.Split(strings.Split(string(template), "[Home]")[1], "[${SHARE_DIR_NAME}]")[0]
	for _, required := range []string{"path = /userdata/Home\n", "vfs objects = anas_home ${GLOBAL_BTRFS} acl_xattr ${GLOBAL_RECYCLE}", "guest ok = No", "admin users =\n", "force user =\n", "force group =\n"} {
		if !strings.Contains(home, required) {
			t.Fatalf("Home omits native enforcement: %s", required)
		}
	}
	for _, forbidden := range []string{"%U", "%u", "root preexec", "valid users ="} {
		if strings.Contains(home, forbidden) {
			t.Fatalf("lossy identity transport reintroduced: %s", forbidden)
		}
	}
}

// TEST_CASES: FILEACCESS-T-027
// This checks the fixed diagnostic surface only. Actual execution and
// architecture support are established separately by installed-image tests.
func TestSMBNativeDiagnosticsKeepPinnedExecutionAndPrivateFrames(t *testing.T) {
	body, err := os.ReadFile("../samba_fs/native/vfs_anas_home.c")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, required := range []string{
		`fexecve(executable, argv, environ)`,
		`O_RDONLY | O_NOFOLLOW | O_CLOEXEC`,
		`CLOSE_RANGE_CLOEXEC`,
		`dup2(nullfd, STDERR_FILENO)`,
		`"ANAS Home helper rejected stage=%s errno=%d child_exit=%d child_signal=%d\n"`,
		`"ANAS Home rejected stage=%s errno=%d\n", stage, saved_errno`,
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing protected native boundary %q", required)
		}
	}
	if strings.Count(text, "DBG_WARNING(") != 2 {
		t.Fatal("native logging surface changed without reviewing private session fields")
	}
	for _, call := range strings.Split(text, "DBG_WARNING(")[1:] {
		call = strings.SplitN(call, ");", 2)[0]
		for _, private := range []string{"account", "domain", "request", "reply", "environ", "sid", "path"} {
			if strings.Contains(call, private) {
				t.Fatalf("native diagnostic references private session data: %s", private)
			}
		}
	}
	for _, fallback := range []string{"system(", "popen(", "execl(", "execv(", "execve(HOME_HELPER"} {
		if strings.Contains(text, fallback) {
			t.Fatalf("unpinned executable fallback appeared: %s", fallback)
		}
	}
}
