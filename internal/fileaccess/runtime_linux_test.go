//go:build linux

package fileaccess

import (
	"strings"
	"testing"
)

// TEST_CASES: FILEACCESS-T-016
func TestRuntimeKernelStatusAndMountParsingRejectIncompleteEvidence(t *testing.T) {
	status := "Name:\tguard\nUid:\t20001 20001 20001 20001\nGid:\t20000 20000 20000 20000\nGroups:\t20002\nNoNewPrivs:\t1\nCapInh:\t0000000000000000\nCapPrm:\t0000000000000000\nCapEff:\t0000000000000000\nCapAmb:\t0000000000000000\n"
	got, err := parseProcessStatus(status)
	if err != nil || got.UIDs[3] != 20001 || len(got.Groups) != 1 || !got.NoNewPrivileges {
		t.Fatalf("status: %+v %v", got, err)
	}
	for _, bad := range []string{status + "Uid: 0 0 0 0\n", strings.Replace(status, "NoNewPrivs:\t1\n", "", 1), strings.Replace(status, "20002", "-1", 1), strings.Replace(status, "20001 20001 20001 20001", "20001 20001", 1)} {
		if _, err := parseProcessStatus(bad); err == nil {
			t.Fatal("incomplete/ambiguous kernel status accepted")
		}
	}
	mount := "30 20 8:1 /userdata/alice/Downloads /downloads rw,nosuid,nodev - ext4 /dev/sda1 rw\n"
	if ro, err := exactMountReadOnly(mount, "/downloads"); err != nil || ro {
		t.Fatalf("mount: %v %v", ro, err)
	}
	for _, bad := range []string{mount + mount, strings.Replace(mount, " - ext4 ", " malformed ext4 ", 1), strings.Replace(mount, "rw,nosuid", "ro,rw,nosuid", 1), strings.Replace(mount, " /downloads ", " /other ", 1), mount + strings.Replace(mount, " /downloads ", " /downloads/child ", 1)} {
		if _, err := exactMountReadOnly(bad, "/downloads"); err == nil {
			t.Fatal("non-exact or shadowed runtime mount accepted")
		}
	}
}
