package fileaccess

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// HomeClaim is a persisted ownership witness, not a filesystem authorization.
// It must only be recorded after an independent, descriptor-bound inspection
// of the real directory. In particular, a matching username is insufficient.
type HomeClaim struct {
	Anchor    string `json:"anchor" yaml:"anchor"`
	Authority string `json:"authority" yaml:"authority"`
	Principal string `json:"principal" yaml:"principal"`
	UID       uint32 `json:"uid" yaml:"uid"`
	GID       uint32 `json:"gid" yaml:"gid"`
	Relative  string `json:"relative" yaml:"relative"`
	Device    uint64 `json:"device" yaml:"device"`
	Inode     uint64 `json:"inode" yaml:"inode"`
}

// CheckHomeClaim fails closed for renamed users, recycled account names,
// domain migration, UID remapping and directory replacement. It never adopts
// an unclaimed existing directory and never changes ownership or permissions.
func CheckHomeClaim(candidate Candidate, claim HomeClaim, device, inode uint64) error {
	id := candidate.Identity
	if err := id.Validate(); err != nil {
		return fmt.Errorf("home identity is invalid: %w", err)
	}
	if !validHomeLabel(candidate.AccountName) ||
		candidate.HomeRelative != "Home/"+candidate.AccountName ||
		path.Clean(candidate.HomeRelative) != candidate.HomeRelative {
		return errors.New("home path label is invalid")
	}
	if claim.Anchor != id.Anchor || claim.Authority != id.Authority ||
		claim.Principal != id.Principal || claim.UID != id.UID || claim.GID != id.GID ||
		claim.Relative != candidate.HomeRelative ||
		claim.Inode == 0 || inode == 0 ||
		claim.Device != device || claim.Inode != inode {
		return errors.New("home ownership witness does not match the current identity and directory")
	}
	return nil
}

func validHomeLabel(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 ||
		strings.TrimSpace(name) != name || strings.HasSuffix(name, ".") {
		return false
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == 0 || r < 32 || r == 127 {
			return false
		}
	}
	return true
}
