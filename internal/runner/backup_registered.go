package runner

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/hostaction"
)

type backupTreeCopier interface {
	CopyBackupTree(context.Context, hostaction.BackupCopyParameters) error
}

// A backup owner keeps the transaction, metadata and publication. The queued
// action only sees registered IDs and one fixed tree at a time.
type registeredBackupCopy struct {
	authority                              *consoleconfig.Config
	ctx                                    context.Context
	queue                                  backupTreeCopier
	workspaceID, targetID, workspace, dest string
}

func (c *registeredBackupCopy) copy(workspace, dest, id, direction, tree string) error {
	return c.copyWithIndex(workspace, dest, id, direction, tree, "")
}
func (c *registeredBackupCopy) copyWithIndex(workspace, dest, id, direction, tree, digest string) error {
	if c.queue == nil || c.ctx == nil || workspace != c.workspace || dest != c.dest || !filepath.IsAbs(dest) || !filepath.IsAbs(workspace) {
		return hostaction.ErrDenied
	}
	return c.queue.CopyBackupTree(c.ctx, hostaction.BackupCopyParameters{VolumeDigest: digest, Schema: hostaction.BackupCopySchema, WorkspaceID: c.workspaceID, TargetID: c.targetID, BackupID: id, Direction: direction, Tree: tree})
}

func (c *registeredBackupCopy) stage(workspace, dest string, m *backupManifest, root string) error {
	if !validRegisteredVolumeIndex(root, *m) || m.Mode != backupModeCopy || len(m.UserVolumes) != 0 || validateBackupID(m.BackupID) != nil || root != backupRoot(dest, m.BackupID) {
		return hostaction.ErrDenied
	}
	for _, tree := range []string{"data", "userdata"} {
		if tree == "userdata" && !exists(backupUserDataPath(root)) {
			continue
		}
		if err := os.Mkdir(filepath.Join(workspace, ".anas-restore-"+tree), 0700); err != nil {
			return err
		}
		var digest string
		if tree == "userdata" {
			digest = m.RegisteredVolumeDigest
		}
		if err := c.copyWithIndex(workspace, dest, m.BackupID, "restore", tree, digest); err != nil {
			return err
		}
	}
	return nil
}

func registeredVolumeDigest(root string) (string, error) {
	f, e := os.OpenFile(filepath.Join(root, hostaction.BackupVolumeFile), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > hostaction.BackupVolumeMaxBytes {
		return "", hostaction.ErrDenied
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, hostaction.BackupVolumeMaxBytes+1))
	if e != nil || n != st.Size() {
		return "", hostaction.ErrDenied
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func validRegisteredVolumeIndex(root string, m backupManifest) bool {
	if m.RegisteredVolumeDigest == "" {
		_, err := os.Lstat(filepath.Join(root, hostaction.BackupVolumeFile))
		return os.IsNotExist(err)
	}
	if m.Mode != backupModeCopy || len(m.UserVolumes) != 0 || !contains(m.Channels, backupChannelUserData) {
		return false
	}
	digest, e := registeredVolumeDigest(root)
	return e == nil && digest == m.RegisteredVolumeDigest
}
