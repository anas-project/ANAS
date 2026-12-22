package runner

import "golang.org/x/sys/unix"

// Publication must also reject an empty directory created after preflight.
func publishRegisteredTree(stage, target string) error {
	return unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, target, unix.RENAME_NOREPLACE)
}
