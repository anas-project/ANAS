//go:build linux

package fileaccess

import (
	"context"
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// ReconcileHome is a separate, stopped-instance operation. Neither an SMB
// login nor ordinary ensure/inspect may authorize a move. Both names are
// relative to the same protected Home parent, never supplied by a client.
func (p *DirectoryPreparer) ReconcileHome(ctx context.Context, c Candidate) error {
	if ctx == nil || os.Geteuid() != 0 || os.Getegid() != 0 || p.validateCandidate(c) != nil {
		return preparationBlocked("invalid Home rename scope")
	}
	mapping, err := readMappingObservation()
	if err != nil || mapping != c.Mapping {
		return preparationBlocked("Home mapping changed")
	}
	s, err := p.openSession(ctx, false)
	if err != nil {
		return err
	}
	defer s.close()
	store, err := s.loadStore(false)
	if err != nil {
		return err
	}
	anchor := c.Identity.Anchor
	r, ok := store.catalog.Homes[anchor]
	if !ok || r.Phase != "prepared" || len(r.Pending) != 0 || (r.RenameTo != "" && r.RenameTo != c.HomeRelative) {
		return preparationBlocked("no stable Home for this rename")
	}
	old := c
	old.HomeRelative = r.Claim.Relative
	old.AccountName = strings.TrimPrefix(old.HomeRelative, "Home/")
	home, err := openPreparationDirectory(s.homes, old.AccountName)
	if err == nil {
		defer home.Close()
		if err = s.checkHome(ctx, old, home, r.Claim); err != nil {
			return err
		}
		if old.AccountName == c.AccountName {
			return nil
		}
		if !missingHomeName(s.homes, c.AccountName) {
			return preparationBlocked("Home destination exists")
		}
		if r.RenameTo == "" {
			r.RenameTo = c.HomeRelative
			store.catalog.Homes[anchor] = r
			if err = s.saveStore(ctx, store); err != nil {
				return err
			}
		}
		if err = s.checkHome(ctx, old, home, r.Claim); err != nil {
			return err
		}
		fd := int(s.homes.Fd())
		if unix.Renameat2(fd, old.AccountName, fd, c.AccountName, unix.RENAME_NOREPLACE) != nil {
			return preparationBlocked("exclusive Home rename failed")
		}
	} else {
		// A matching destination alone is never evidence that we moved it.
		if r.RenameTo == "" || !errors.Is(err, unix.ENOENT) {
			return preparationBlocked("recorded Home missing")
		}
		home, err = openPreparationDirectory(s.homes, c.AccountName)
		if err != nil {
			return preparationBlocked("pending Home rename cannot be verified")
		}
		defer home.Close()
	}
	r.Claim.Relative = c.HomeRelative
	if !missingHomeName(s.homes, old.AccountName) || s.homes.Sync() != nil || s.checkHome(ctx, c, home, r.Claim) != nil {
		return preparationBlocked("Home rename not confirmed")
	}
	r.RenameTo = ""
	store.catalog.Homes[anchor] = r
	return s.saveStore(ctx, store)
}

func missingHomeName(parent *os.File, name string) bool {
	var st unix.Stat_t
	return errors.Is(unix.Fstatat(int(parent.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW), unix.ENOENT)
}
