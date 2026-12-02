//go:build linux

package hostaction

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/runtimequota"
	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
	"golang.org/x/sys/unix"
)

// The Samba file Provider's fixed workspace layout: its userdata tree and the
// state directory holding its Home ownership records.
var (
	sambaUserdata = filepath.Join("userdata", "samba_fs")
	sambaState    = filepath.Join("data", "samba_fs", "var", "anas-file-access")
)

func executeLocalUserdataLimit(ctx context.Context, action string, p UserdataLimitParameters) (UserdataLimitResult, error) {
	if peer, ok := ctx.Value(runtimePeerContextKey{}).(Peer); ok && authorizeRuntimeWorkspace(p.WorkspaceID, peer.uid) != nil {
		return UserdataLimitResult{}, ErrDenied
	}
	workspace, err := runtimeWorkspacePath(p.WorkspaceID)
	if err != nil {
		return UserdataLimitResult{}, err
	}
	result := UserdataLimitResult{Schema: UserdataLimitActionSchema, Kind: p.Kind, Anchor: p.Anchor, Share: p.Share}
	if p.Kind == UserdataQuota {
		return userdataQuota(workspace, action, p, result)
	}
	relative := p.Share
	var claim samba.HomeClaim
	if p.Kind == UserdataLimitHome {
		claim, err = samba.ReadHomeClaim(filepath.Join(workspace, sambaState), p.Anchor)
		if err != nil {
			return UserdataLimitResult{}, ErrUnavailable
		}
		relative = claim.Relative
		if path.Clean(relative) != relative || path.Dir(relative) != "Home" || !validShareName(path.Base(relative)) {
			return UserdataLimitResult{}, ErrUnavailable
		}
	}
	root, err := os.OpenFile(filepath.Join(workspace, sambaUserdata), os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return UserdataLimitResult{}, ErrUnavailable
	}
	defer root.Close()
	fd, err := unix.Openat2(int(root.Fd()), relative, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
	if err != nil {
		return UserdataLimitResult{}, ErrUnavailable
	}
	dir := os.NewFile(uintptr(fd), relative)
	defer dir.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil {
		return UserdataLimitResult{}, ErrUnavailable
	}
	// The recorded Home must be exactly the object the Provider claimed.
	if p.Kind == UserdataLimitHome && (uint64(st.Dev) != claim.Device || st.Ino != claim.Inode) {
		return UserdataLimitResult{}, ErrDenied
	}
	state, err := runtimequota.QuotaStatus(dir)
	if err != nil {
		return UserdataLimitResult{}, ErrUnavailable
	}
	result.Btrfs, result.QuotaEnabled, result.Rescanning = state.Btrfs, state.Enabled, state.Enabled && state.Rescanning
	if !state.Btrfs || st.Ino != 256 || !state.Enabled {
		if action == ActionUserdataLimitApply && p.LimitBytes > 0 {
			return UserdataLimitResult{}, runtimequota.ErrUnsupported
		}
		return result, nil
	}
	if state.Rescanning || state.Inconsistent {
		// Accounting is being rebuilt: usage is not known yet and a limit
		// cannot be confirmed until the rescan finishes.
		if action == ActionUserdataLimitApply {
			return UserdataLimitResult{}, runtimequota.ErrInconsistent
		}
		result.Supported = true
		return result, nil
	}
	var usage runtimequota.Usage
	if action == ActionUserdataLimitApply {
		usage, err = runtimequota.SetLimit(dir, p.LimitBytes)
	} else {
		usage, err = runtimequota.Inspect(dir)
	}
	if err != nil {
		if errors.Is(err, runtimequota.ErrLimit) || errors.Is(err, runtimequota.ErrUnsupported) {
			return UserdataLimitResult{}, err
		}
		return UserdataLimitResult{}, ErrUnavailable
	}
	if usage.Backend == "none" {
		// Btrfs quotas are not enabled: report unsupported, never unlimited.
		if action == ActionUserdataLimitApply && p.LimitBytes > 0 {
			return UserdataLimitResult{}, runtimequota.ErrUnsupported
		}
		return result, nil
	}
	result.Supported, result.UsageKnown, result.UsedBytes = true, usage.UsageKnown, usage.ReferencedBytes
	result.HasLimit, result.LimitBytes = usage.HasLimit, usage.LimitBytes
	if !strings.EqualFold(usage.Backend, "btrfs_qgroup") {
		return UserdataLimitResult{}, ErrUnavailable
	}
	return result, nil
}

// userdataQuota turns quota accounting on or off for the filesystem holding
// the Samba userdata tree and reports its state.
func userdataQuota(workspace, action string, p UserdataLimitParameters, result UserdataLimitResult) (_ UserdataLimitResult, retErr error) {
	stage := "open"
	defer func() {
		if retErr != nil {
			// Fixed stage and error class only; no paths or request data.
			fmt.Fprintf(os.Stderr, "Usage limit switch failed: stage=%s error=%v\n", stage, retErr)
		}
	}()
	root, err := os.OpenFile(filepath.Join(workspace, sambaUserdata), os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return UserdataLimitResult{}, ErrUnavailable
	}
	defer root.Close()
	if action == ActionUserdataLimitApply {
		stage = "status-before"
		before, err := runtimequota.QuotaStatus(root)
		if err != nil || !before.Btrfs {
			return UserdataLimitResult{}, fmt.Errorf("%w: %v", runtimequota.ErrUnsupported, err)
		}
		if before.Enabled != p.Enabled {
			stage = "switch"
			if err := runtimequota.SetQuota(root, p.Enabled); err != nil {
				return UserdataLimitResult{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
			}
		}
	}
	stage = "status-after"
	state, err := runtimequota.QuotaStatus(root)
	if err != nil {
		return UserdataLimitResult{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if action == ActionUserdataLimitApply && state.Enabled != p.Enabled {
		return UserdataLimitResult{}, fmt.Errorf("%w: state %+v", ErrUnavailable, state)
	}
	result.Btrfs, result.QuotaEnabled, result.Rescanning = state.Btrfs, state.Enabled, state.Enabled && state.Rescanning
	result.Supported = state.Enabled
	return result, nil
}
