//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

// Kept in the existing root-private preparation journal. Only ownership and
// exact objects persist; current access policy/membership is always resolved.
type preparationShare struct {
	Authority, WritersSID, AdministratorsSID string
	DomainUsers, Writers, Administrators     uint32
	Root                                     preparationObject
	Purposes                                 map[string]preparationObject
	Pending                                  map[string]pendingPersonalDirectory
}

func (r preparationShare) validate(name string) error {
	p := SharedPolicy{Directory: name, Mode: "all_rw", Authority: r.Authority, WritersSID: r.WritersSID, AdministratorsSID: r.AdministratorsSID,
		DomainUsers: r.DomainUsers, Writers: r.Writers, Administrators: r.Administrators, GuestUID: 65534}
	if p.validate() != nil || r.Root.Inode == 0 || r.Purposes == nil || r.Pending == nil || len(r.Purposes) > 3 || len(r.Pending) > 3 {
		return preparationBlocked("shared ownership record is invalid")
	}
	valid := func(name string) bool { return name == "Downloads" || name == "Documents" || name == "Media" }
	for name, object := range r.Purposes {
		if !valid(name) || object.Inode == 0 {
			return preparationBlocked("shared purpose record is invalid")
		}
	}
	for name, pending := range r.Pending {
		if !valid(name) || pending.Object.Inode == 0 || !validPreparationStagingName(pending.Staging) {
			return preparationBlocked("shared pending record is invalid")
		}
		if _, ok := r.Purposes[name]; ok {
			return preparationBlocked("shared purpose is both pending and ready")
		}
	}
	return nil
}

func (r preparationShare) matches(p SharedPolicy, root preparationObject) bool {
	return r.Authority == p.Authority && r.WritersSID == p.WritersSID && r.AdministratorsSID == p.AdministratorsSID &&
		r.DomainUsers == p.DomainUsers && r.Writers == p.Writers && r.Administrators == p.Administrators && r.Root == root
}

func (p *DirectoryPreparer) EnsureShared(ctx context.Context, c Candidate, policy SharedPolicy, purpose string) (DirectoryObservation, error) {
	return p.prepareShared(ctx, c, policy, purpose, true)
}
func (p *DirectoryPreparer) InspectShared(ctx context.Context, c Candidate, policy SharedPolicy, purpose string) (DirectoryObservation, error) {
	return p.prepareShared(ctx, c, policy, purpose, false)
}

func inspectSharedDirectory(f *os.File, p SharedPolicy) (unix.Stat_t, string, error) {
	var st unix.Stat_t
	if p.validate() != nil || unix.Fstat(int(f.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != 0 || st.Gid != p.Writers || st.Mode&07777 != 02770 {
		return st, "", preparationBlocked("shared directory owner, group or mode differs from the basic profile")
	}
	want := p.directoryACL()
	digest, err := inspectPreparationACLProfile(f, st, func(a, d []byte) bool { return bytes.Equal(a, want) && bytes.Equal(d, want) })
	return st, digest, err
}

func (p *DirectoryPreparer) prepareShared(ctx context.Context, c Candidate, policy SharedPolicy, purpose string, create bool) (DirectoryObservation, error) {
	if ctx == nil || p.validateCandidate(c) != nil || policy.Authorize(c, "read_only") != nil {
		return DirectoryObservation{}, access.ErrUnverified
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	name, err := preparationPurposeName(purpose)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if os.Geteuid() != 0 || os.Getegid() != 0 {
		return DirectoryObservation{}, access.ErrUnsupported
	}
	mapping, err := readMappingObservation()
	if err != nil || mapping.Validate() != nil {
		return DirectoryObservation{}, access.ErrUnsupported
	}
	s, err := p.openSession(ctx, create)
	if err != nil {
		return DirectoryObservation{}, err
	}
	defer s.close()
	store, err := s.loadStore(create)
	if err != nil {
		return DirectoryObservation{}, err
	}
	root, err := openPreparationDirectory(s.data, policy.Directory)
	if err != nil {
		return DirectoryObservation{}, preparationBlocked("configured shared root is unavailable")
	}
	defer root.Close()
	object, err := preparationObjectOf(root)
	if err != nil {
		return DirectoryObservation{}, err
	}
	checkRoot := func() error {
		if err := s.check(ctx); err != nil {
			return err
		}
		if err := checkPreparationName(s.data, policy.Directory, root); err != nil {
			return err
		}
		_, _, err := inspectSharedDirectory(root, policy)
		return err
	}
	if err := checkRoot(); err != nil {
		return DirectoryObservation{}, err
	}
	record, exists := store.catalog.Shares[policy.Directory]
	if exists && !record.matches(policy, object) {
		return DirectoryObservation{}, preparationBlocked("shared root or authority changed")
	}
	if !exists {
		if !create {
			return DirectoryObservation{}, preparationBlocked("shared root has no ownership record")
		}
		record = preparationShare{Authority: policy.Authority, WritersSID: policy.WritersSID, AdministratorsSID: policy.AdministratorsSID,
			DomainUsers: policy.DomainUsers, Writers: policy.Writers, Administrators: policy.Administrators, Root: object,
			Purposes: map[string]preparationObject{}, Pending: map[string]pendingPersonalDirectory{}}
		if store.catalog.Shares == nil {
			store.catalog.Shares = map[string]preparationShare{}
		}
		store.catalog.Shares[policy.Directory] = record
		if err := s.saveStore(ctx, store); err != nil {
			return DirectoryObservation{}, err
		}
	}
	leaf, err := s.sharedPurpose(ctx, root, policy, name, store, record, create, checkRoot)
	if err != nil {
		return DirectoryObservation{}, err
	}
	defer leaf.Close()
	st, digest, err := inspectSharedDirectory(leaf, policy)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := checkRoot(); err != nil {
		return DirectoryObservation{}, err
	}
	if err := checkPreparationName(root, name, leaf); err != nil {
		return DirectoryObservation{}, err
	}
	relative := path.Join(policy.Directory, name)
	return DirectoryObservation{Relative: relative, Source: path.Join(p.config.HostRoot, relative), Device: uint64(st.Dev), Inode: st.Ino, ACLDigest: digest}, nil
}

// A Btrfs share is a separate subvolume. A new directory inside the
// verified setgid root inherits its writer group and both ACLs. Never
// chown, chmod or repair an entry in this user-writable parent.
func createInheritedStage(root *os.File, stage string, policy SharedPolicy) (*os.File, error) {
	if !validPreparationStagingName(stage) {
		return nil, preparationBlocked("invalid shared staging name")
	}
	if _, _, err := inspectSharedDirectory(root, policy); err != nil {
		return nil, err
	}
	if err := unix.Mkdirat(int(root.Fd()), stage, 0770); err != nil {
		return nil, err
	}
	f, e := openPreparationDirectory(root, stage)
	if e != nil {
		return nil, e
	}
	if _, _, e = inspectSharedDirectory(f, policy); e != nil || checkPreparationName(root, stage, f) != nil || f.Sync() != nil || root.Sync() != nil {
		_ = f.Close()
		return nil, preparationBlocked("shared stage did not inherit the verified profile")
	}
	return f, nil
}

func (s *preparationSession) sharedPurpose(ctx context.Context, root *os.File, policy SharedPolicy, name string, store *preparationStore, record preparationShare, create bool, checkRoot func() error) (_ *os.File, result error) {
	leaf, leafErr := openPreparationDirectory(root, name)
	defer func() {
		if result != nil && leaf != nil {
			_ = leaf.Close()
		}
	}()
	if ready, ok := record.Purposes[name]; ok {
		if leafErr != nil {
			return nil, preparationBlocked("recorded shared purpose is unavailable")
		}
		observed, err := preparationObjectOf(leaf)
		if err != nil || observed != ready {
			return nil, preparationBlocked("shared purpose was replaced")
		}
		return leaf, nil
	}
	stageRoot := s.data
	btrfs, err := runtimequota.IsBtrfs(root)
	if err != nil {
		return nil, preparationBlocked("shared filesystem is unknown")
	}
	if btrfs {
		stageRoot = root
	}
	pending, hasPending := record.Pending[name]
	if !create {
		return nil, preparationBlocked("shared purpose preparation is incomplete")
	}
	if !hasPending {
		if !errors.Is(leafErr, unix.ENOENT) {
			return nil, preparationBlocked("unrecorded shared purpose will not be adopted or rewritten")
		}
		if err := checkRoot(); err != nil {
			return nil, err
		}
		stage, err := preparationRandomName(preparationStageName)
		if err != nil {
			return nil, err
		}
		var staged *os.File
		if btrfs {
			staged, err = createInheritedStage(root, stage, policy)
		} else {
			staged, err = createPreparationDirectory(stageRoot, stage, 0700)
		}
		if err != nil {
			return nil, err
		}
		defer staged.Close()
		if !btrfs {
			fd := int(staged.Fd())
			acl := policy.directoryACL()
			if unix.Fchown(fd, 0, int(policy.Writers)) != nil || unix.Fchmod(fd, 02770) != nil ||
				unix.Fsetxattr(fd, "system.posix_acl_access", acl, 0) != nil || unix.Fsetxattr(fd, "system.posix_acl_default", acl, 0) != nil || staged.Sync() != nil {
				return nil, preparationBlocked("new shared purpose permissions could not be established")
			}
		}
		if _, _, err := inspectSharedDirectory(staged, policy); err != nil {
			return nil, err
		}
		object, err := preparationObjectOf(staged)
		if err != nil {
			return nil, err
		}
		pending = pendingPersonalDirectory{Object: object, Staging: stage}
		record.Pending[name] = pending
		store.catalog.Shares[policy.Directory] = record
		if err := s.saveStore(ctx, store); err != nil {
			return nil, err
		}
	}
	staged, stageErr := openPreparationDirectory(stageRoot, pending.Staging)
	if stageErr == nil {
		defer staged.Close()
		if !errors.Is(leafErr, unix.ENOENT) {
			return nil, preparationBlocked("shared purpose publication is occupied")
		}
		object, err := preparationObjectOf(staged)
		if err != nil || object != pending.Object {
			return nil, preparationBlocked("shared staging object was replaced")
		}
		if _, _, err := inspectSharedDirectory(staged, policy); err != nil {
			return nil, err
		}
		if err := checkRoot(); err != nil {
			return nil, err
		}
		if checkPreparationName(stageRoot, pending.Staging, staged) != nil || unix.Renameat2(int(stageRoot.Fd()), pending.Staging, int(root.Fd()), name, unix.RENAME_NOREPLACE) != nil {
			return nil, preparationBlocked("shared purpose could not be published exclusively")
		}
		leaf, leafErr = openPreparationDirectory(root, name)
	} else if !errors.Is(stageErr, unix.ENOENT) {
		return nil, preparationBlocked("shared staging is unsafe")
	}
	if leafErr != nil {
		return nil, preparationBlocked("shared purpose is missing")
	}
	object, err := preparationObjectOf(leaf)
	if err != nil || object != pending.Object || checkPreparationName(root, name, leaf) != nil {
		return nil, preparationBlocked("shared purpose changed during publication")
	}
	if _, _, err := inspectSharedDirectory(leaf, policy); err != nil {
		return nil, err
	}
	if err := checkRoot(); err != nil {
		return nil, err
	}
	if root.Sync() != nil || s.data.Sync() != nil {
		return nil, preparationBlocked("shared purpose publication is not durable")
	}
	delete(record.Pending, name)
	record.Purposes[name] = object
	store.catalog.Shares[policy.Directory] = record
	if err := s.saveStore(ctx, store); err != nil {
		return nil, err
	}
	return leaf, nil
}
