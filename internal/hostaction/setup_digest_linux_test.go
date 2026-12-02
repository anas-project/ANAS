package hostaction

import (
	"testing"

	"github.com/anas-project/ANAS/internal/hostsetup"
)

// Other services writing to the same filesystem between plan and confirm must
// not invalidate the workspace plan; a change to the directory itself must.
func TestWorkspaceStateDigestIgnoresFreeSpace(t *testing.T) {
	owner := hostsetup.Account{UID: 1000, Name: "nan"}
	report := hostsetup.PathReport{Path: "/data", Exists: true, Empty: true, OwnerUID: 1000, Btrfs: true, FreeBytes: 100}
	before := workspaceStateDigest(report, owner, nil)
	report.FreeBytes = 99
	if workspaceStateDigest(report, owner, nil) != before {
		t.Fatal("free space changed the digest")
	}
	report.Empty, report.Entries = false, []string{"x"}
	if workspaceStateDigest(report, owner, nil) == before {
		t.Fatal("new directory contents must change the digest")
	}
}
