package userinstance

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

// Only descend from the restore tree descriptor. No guest path from the
// registry or old receipt may select a host directory.
func RebindRestoredApplications(ctx context.Context, data int) error {
	base, err := restoreOpen(data, ".user-instances", unix.O_DIRECTORY)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	defer base.Close()
	for {
		names, e := base.Readdirnames(32)
		if errors.Is(e, io.EOF) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, name := range names {
			if !deployment.ValidManagedInstanceID(name) {
				return ErrRegistry
			}
			if err := rebindModule(ctx, int(base.Fd()), name); err != nil {
				return err
			}
		}
	}
}

func restoreOpen(parent int, name string, flags int) (*os.File, error) {
	fd, e := unix.Openat2(parent, name, &unix.OpenHow{Flags: uint64(unix.O_CLOEXEC | unix.O_RDONLY | unix.O_NONBLOCK | flags), Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(fd), name), nil
}

func rebindModule(ctx context.Context, base int, name string) error {
	dir, err := restoreOpen(base, name, unix.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer dir.Close()
	root := int(dir.Fd())
	// Dashboard instances have no file-access preparation record.
	configs, err := restoreOpen(root, "configs", unix.O_DIRECTORY)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	defer configs.Close()
	f, err := restoreOpen(root, "registry.json", 0)
	if err != nil {
		return err
	}
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(int(f.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Mode&0077 != 0 {
		return ErrRegistry
	}
	raw, err := io.ReadAll(io.LimitReader(f, RegistryLimit+1))
	if err != nil {
		return err
	}
	reg, err := DecodeRegistry(raw, name)
	if err != nil {
		return err
	}
	for anchor, r := range reg.People {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Stage == "deleting" || r.Stage != "ready" && r.Engine == nil {
			continue
		}
		// OIDC-only dashboards create the parent but have no per-user
		// file receipt. Core separately requires a config for each ready
		// guarded instance against the restored deployment manifest.
		config, e := restoreOpen(int(configs.Fd()), r.ID, unix.O_DIRECTORY)
		if errors.Is(e, unix.ENOENT) {
			continue
		}
		if e != nil {
			return e
		}
		state, e := restoreOpen(root, "instances/"+r.ID, unix.O_DIRECTORY)
		if e == nil {
			e = fileaccess.RebindRestoredApplication(state, config, name, r.ID, anchor, st.Uid)
			state.Close()
		}
		config.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
