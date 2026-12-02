//go:build linux

package fileaccess

import (
	"context"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// RebindRestored refreshes the recorded object identities after an
// administrator restored userdata. A restore recreates every directory and
// subvolume with a new device number, so the old identities never match again
// and every Home would be refused. Each recorded path is reopened beneath the
// userdata root without following links; a Home must still be a directory
// owned by its recorded account (or by root while it is being prepared).
// Only then are its new device and inode recorded. Interrupted preparations
// whose staging directory did not come back are dropped. Identities, owners,
// names and authorities in the record are never changed.
func RebindRestored(ctx context.Context, dataRoot, stateRoot string) (int, error) {
	if os.Geteuid() != 0 {
		return 0, preparationBlocked("ownership rebind requires root")
	}
	p := &DirectoryPreparer{config: PreparationConfig{DataRoot: dataRoot, StateRoot: stateRoot}}
	s, err := p.openSession(ctx, false)
	if err != nil {
		return 0, err
	}
	defer s.close()
	store, err := s.loadStore(false)
	if err != nil {
		return 0, err
	}
	changed := 0
	identify := func(parent *os.File, name string, owner func(unix.Stat_t) bool) (preparationObject, bool, error) {
		file, err := openPreparationDirectory(parent, name)
		if err != nil {
			return preparationObject{}, false, nil
		}
		defer file.Close()
		var st unix.Stat_t
		if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || owner != nil && !owner(st) {
			return preparationObject{}, true, preparationBlocked("restored directory owner does not match its record")
		}
		return preparationObject{Device: uint64(st.Dev), Inode: st.Ino}, true, nil
	}
	for anchor, home := range store.catalog.Homes {
		claim := home.Claim
		if path.Dir(claim.Relative) != "Home" {
			return 0, preparationBlocked("recorded Home path is invalid")
		}
		object, found, err := identify(s.homes, path.Base(claim.Relative), func(st unix.Stat_t) bool {
			return st.Uid == claim.UID && st.Gid == claim.GID || home.Phase == "pending" && st.Uid == 0
		})
		if err != nil {
			return 0, err
		}
		if !found {
			continue // Not restored; the Provider keeps refusing it.
		}
		if claim.Device != object.Device || claim.Inode != object.Inode {
			home.Claim.Device, home.Claim.Inode = object.Device, object.Inode
			changed++
		}
		for name, pending := range home.Pending {
			staged, found, err := identify(s.homes, pending.Staging, nil)
			if err != nil {
				return 0, err
			}
			if !found {
				delete(home.Pending, name)
				changed++
			} else if staged != pending.Object {
				pending.Object = staged
				home.Pending[name] = pending
				changed++
			}
		}
		store.catalog.Homes[anchor] = home
	}
	for directory, share := range store.catalog.Shares {
		object, found, err := identify(s.data, directory, nil)
		if err != nil || !found {
			if err != nil {
				return 0, err
			}
			continue
		}
		if share.Root != object {
			share.Root = object
			changed++
		}
		root, err := openPreparationDirectory(s.data, directory)
		if err != nil {
			return 0, err
		}
		for name, recorded := range share.Purposes {
			purpose, found, err := identify(root, name, nil)
			if err != nil {
				root.Close()
				return 0, err
			}
			if found && purpose != recorded {
				share.Purposes[name] = purpose
				changed++
			}
		}
		root.Close()
		for name, pending := range share.Pending {
			staged, found, err := identify(s.data, pending.Staging, nil)
			if err != nil {
				return 0, err
			}
			if !found {
				delete(share.Pending, name)
				changed++
			} else if staged != pending.Object {
				pending.Object = staged
				share.Pending[name] = pending
				changed++
			}
		}
		store.catalog.Shares[directory] = share
	}
	if changed == 0 {
		return 0, nil
	}
	if err := s.saveStore(ctx, store); err != nil {
		return 0, err
	}
	return changed, nil
}
