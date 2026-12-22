//go:build !linux

package hostaction

import "context"

func executeBackupCopy(context.Context, Peer, BackupCopyParameters) error { return ErrUnavailable }
