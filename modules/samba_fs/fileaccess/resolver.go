// Package fileaccess resolves current Samba identities and prepares personal
// directories using protected ownership evidence. Resolver itself is read-only;
// prepared observations never authorize a Consumer's actual runtime access.
package fileaccess

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

const resolveTimeout = 30 * time.Second

// Candidate contains identity observations, not an authorization to use Home.
// AccountName and HomeRelative are labels only; existing directory ownership
// and ACLs require a later, separate preparation/inspection operation.
type Candidate struct {
	Identity     access.Identity
	Mapping      access.MappingObservation
	AccountName  string
	HomeRelative string
}

type directoryIdentity struct {
	anchor, domainSID, accountSID, accountName, primarySID string
	flags                                                  uint32
	expires                                                uint64
	groupSIDs                                              []string
}

func (a directoryIdentity) same(b directoryIdentity) bool {
	return a.anchor == b.anchor && a.domainSID == b.domainSID &&
		a.accountSID == b.accountSID && a.accountName == b.accountName &&
		a.primarySID == b.primarySID && a.flags == b.flags &&
		a.expires == b.expires && slices.Equal(a.groupSIDs, b.groupSIDs)
}

type directoryReader interface {
	lookup(context.Context, string, time.Time) (directoryIdentity, error)
}

type accountDirectoryReader interface {
	lookupAccount(context.Context, string, time.Time) (directoryIdentity, error)
}

type winbindReader interface {
	lookup(context.Context, directoryIdentity) (access.Identity, error)
}

// Resolver uses read-only LDAPS and the member's existing Winbind daemon.
// There is no caller-selected command, UID, group or filesystem path.
type Resolver struct {
	shared    SharedSettings
	directory directoryReader
	winbind   winbindReader
	mapping   func() (access.MappingObservation, error)
	now       func() time.Time
}

func NewResolver(config Config) (*Resolver, error) {
	directory, err := newLDAPDirectory(config)
	if err != nil {
		return nil, err
	}
	return &Resolver{
		shared:    config.Shared,
		directory: directory,
		winbind:   &winbindDirectory{workgroup: config.Workgroup, run: runWBInfo},
		mapping:   readMappingObservation,
		now:       time.Now,
	}, nil
}

func (r *Resolver) Resolve(ctx context.Context, anchor string) (Candidate, error) {
	if !validAnchor(anchor) {
		return Candidate{}, errors.New("file identity anchor must be a canonical nonzero UUID")
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	mapping, err := r.mapping()
	if err != nil {
		return Candidate{}, err
	}
	if err := mapping.Validate(); err != nil {
		return Candidate{}, err
	}
	before, err := r.directory.lookup(ctx, anchor, r.now())
	if err != nil {
		return Candidate{}, err
	}
	identity, err := r.winbind.lookup(ctx, before)
	if err != nil {
		return Candidate{}, err
	}
	after, err := r.directory.lookup(ctx, anchor, r.now())
	if err != nil {
		return Candidate{}, err
	}
	if !before.same(after) {
		return Candidate{}, errors.New("directory identity changed during resolution")
	}
	rechecked, err := r.winbind.lookup(ctx, after)
	if err != nil {
		return Candidate{}, err
	}
	if !sameIdentity(identity, rechecked) {
		return Candidate{}, errors.New("Winbind identity changed during resolution")
	}
	if err := identity.Validate(); err != nil {
		return Candidate{}, err
	}
	if !validHomeLabel(before.accountName) {
		return Candidate{}, errors.New("directory account name cannot be used as a Home label")
	}
	if err := ctx.Err(); err != nil {
		return Candidate{}, err
	}
	return Candidate{
		Identity: identity, Mapping: mapping,
		AccountName: before.accountName, HomeRelative: path.Join("Home", before.accountName),
	}, nil
}

// ResolveAccount converts a canonical sAMAccountName delivered by a trusted
// local adapter into the same identity candidate used by anchor consumers.
// It does not authenticate an SMB session or establish safe command transport;
// an adapter must prove those boundaries before calling directory preparation.
// Domain-qualified names, UPNs, normalization and name-only Home adoption are
// deliberately not supported.
func (r *Resolver) ResolveAccount(ctx context.Context, account string) (Candidate, error) {
	if !canonicalAccount(account) {
		return Candidate{}, errors.New("file identity requires a canonical account label")
	}
	reader, ok := r.directory.(accountDirectoryReader)
	if !ok {
		return Candidate{}, errors.New("file identity account lookup is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	mapping, err := r.mapping()
	if err != nil {
		return Candidate{}, err
	}
	if err := mapping.Validate(); err != nil {
		return Candidate{}, err
	}
	before, err := reader.lookupAccount(ctx, account, r.now())
	if err != nil {
		return Candidate{}, err
	}
	candidate, err := r.Resolve(ctx, before.anchor)
	if err != nil {
		return Candidate{}, err
	}
	after, err := reader.lookupAccount(ctx, account, r.now())
	if err != nil {
		return Candidate{}, err
	}
	if !before.same(after) || candidate.AccountName != account ||
		candidate.Identity.Anchor != before.anchor ||
		candidate.Identity.Authority != before.domainSID ||
		candidate.Identity.Principal != before.accountSID {
		return Candidate{}, errors.New("file identity account changed during resolution")
	}
	if err := ctx.Err(); err != nil {
		return Candidate{}, err
	}
	return candidate, nil
}

func sameIdentity(a, b access.Identity) bool {
	return a.Anchor == b.Anchor && a.Authority == b.Authority && a.Principal == b.Principal &&
		a.UID == b.UID && a.GID == b.GID && slices.Equal(a.Groups, b.Groups)
}

func readMappingObservation() (access.MappingObservation, error) {
	return readMappingFiles("/proc/self/uid_map", "/proc/self/gid_map")
}

func readMappingFiles(uidPath, gidPath string) (access.MappingObservation, error) {
	read := func(name string) (string, error) {
		body, err := os.ReadFile(name)
		if err != nil || len(body) == 0 || len(body) > 1024 {
			return "", errors.New("provider user namespace mapping is unavailable")
		}
		return string(body), nil
	}
	uid, err := read(uidPath)
	if err != nil {
		return access.MappingObservation{}, err
	}
	gid, err := read(gidPath)
	if err != nil {
		return access.MappingObservation{}, err
	}
	// This is an observation of the resolver's namespace. The runtime must
	// separately verify the daemon and consumer before treating IDs as host IDs.
	return access.MappingObservation{UIDMap: uid, GIDMap: gid}, nil
}

func requiredEnvironment(getenv func(string) string, key string) (string, error) {
	value := getenv(key)
	if value == "" {
		return "", fmt.Errorf("required provider environment %s is missing", key)
	}
	return value, nil
}
