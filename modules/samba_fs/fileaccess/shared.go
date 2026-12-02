package fileaccess

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"strconv"
	"strings"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

// SharedSettings is installation-owned, never accepted in a Consumer request.
// A missing setting does not implicitly enable public access.
type SharedSettings struct {
	Directory, Mode, Guest, Writers, Administrators string
}

func (s SharedSettings) validate() error {
	if !validHomeLabel(s.Directory) || strings.EqualFold(s.Directory, "Home") ||
		strings.HasPrefix(s.Directory, ".anas-") || strings.Contains(s.Directory, "%") ||
		(s.Mode != "all_rw" && s.Mode != "all_read_group_write") ||
		(s.Guest != "Yes" && s.Guest != "No") ||
		!canonicalAccount(s.Writers) || !canonicalAccount(s.Administrators) ||
		strings.Contains(s.Writers+s.Administrators, "%") ||
		strings.EqualFold(s.Writers, s.Administrators) ||
		strings.EqualFold(s.Writers, "Domain Users") || strings.EqualFold(s.Administrators, "Domain Users") {
		return errors.New("shared directory configuration is invalid")
	}
	return nil
}

// SharedPolicy joins current directory group SIDs to round-trip verified
// Winbind IDs. It is a transient observation, not a second membership database.
type SharedPolicy struct {
	Directory, Mode, Authority, WritersSID, AdministratorsSID string
	GuestReadOnly                                             bool
	DomainUsers, Writers, Administrators, GuestUID            uint32
}

func (p SharedPolicy) validate() error {
	if !validHomeLabel(p.Directory) || strings.EqualFold(p.Directory, "Home") || strings.HasPrefix(p.Directory, ".anas-") || strings.Contains(p.Directory, "%") ||
		(p.Mode != "all_rw" && p.Mode != "all_read_group_write") || !isDomainSID(p.Authority) {
		return errors.New("shared policy is unverified")
	}
	if !strings.HasPrefix(p.WritersSID, p.Authority+"-") || !strings.HasPrefix(p.AdministratorsSID, p.Authority+"-") ||
		p.WritersSID == p.AdministratorsSID || p.WritersSID == p.Authority+"-513" || p.AdministratorsSID == p.Authority+"-513" {
		return errors.New("shared groups do not match the directory authority")
	}
	for _, sid := range []string{p.WritersSID, p.AdministratorsSID} {
		parts := strings.Split(sid, "-")
		if len(parts) != 8 {
			return errors.New("shared group SID is malformed")
		}
		for _, part := range parts[4:] {
			n, err := strconv.ParseUint(part, 10, 32)
			if err != nil || n == 0 || strconv.FormatUint(n, 10) != part {
				return errors.New("shared group SID is malformed")
			}
		}
	}
	seen := map[uint32]bool{}
	for _, id := range []uint32{p.DomainUsers, p.Writers, p.Administrators} {
		if id == 0 || id == ^uint32(0) || seen[id] {
			return errors.New("shared group mapping is ambiguous")
		}
		seen[id] = true
	}
	if p.GuestUID == 0 || p.GuestUID == ^uint32(0) {
		return errors.New("shared guest identity is unverified")
	}
	return nil
}

// Authorize applies the share-level ceiling, independently of filesystem ACLs.
// Refuse an excessive request instead of silently downgrading its contract.
func (p SharedPolicy) Authorize(candidate Candidate, mode string) error {
	if p.validate() != nil || verifyCandidate(candidate, candidate.Identity.Anchor) != nil ||
		candidate.Identity.Authority != p.Authority || candidate.Identity.UID == p.GuestUID ||
		(mode != "read_only" && mode != "read_write") {
		return access.ErrUnverified
	}
	member := func(gid uint32) bool {
		return candidate.Identity.GID == gid || slices.Contains(candidate.Identity.Groups, gid)
	}
	writer := member(p.Writers) || member(p.Administrators)
	domain := member(p.DomainUsers)
	if !(domain || writer) || (mode == "read_write" && !(writer || domain && p.Mode == "all_rw")) {
		return access.ErrUnverified
	}
	return nil
}

type sharedIdentityResolver interface {
	ResolveSharedPolicy(context.Context) (SharedPolicy, error)
}

type sharedDirectoryPreparation interface {
	EnsureShared(context.Context, Candidate, SharedPolicy, string) (DirectoryObservation, error)
	InspectShared(context.Context, Candidate, SharedPolicy, string) (DirectoryObservation, error)
}

// Exact Linux ACL bytes for the confirmed basic collaborative profile. The
// group-object is the verified writer GID; named groups preserve SMB's profile.
// Both root/leaf access and default ACLs use this canonical ordering.
func (p SharedPolicy) directoryACL() []byte {
	type entry struct {
		tag, perm uint16
		id        uint32
	}
	none := ^uint32(0)
	entries := []entry{{1, 7, none}}
	if p.GuestReadOnly {
		entries = append(entries, entry{2, 5, p.GuestUID})
	}
	entries = append(entries, entry{4, 7, none})
	groups := []uint32{p.DomainUsers, p.Writers, p.Administrators}
	slices.Sort(groups)
	for _, gid := range groups {
		perm := uint16(7)
		if gid == p.DomainUsers && p.Mode == "all_read_group_write" {
			perm = 5
		}
		entries = append(entries, entry{8, perm, gid})
	}
	entries = append(entries, entry{16, 7, none}, entry{32, 0, none})
	raw := make([]byte, 4+8*len(entries))
	binary.LittleEndian.PutUint32(raw, 2)
	for i, e := range entries {
		b := raw[4+8*i : 12+8*i]
		binary.LittleEndian.PutUint16(b, e.tag)
		binary.LittleEndian.PutUint16(b[2:], e.perm)
		binary.LittleEndian.PutUint32(b[4:], e.id)
	}
	return raw
}
