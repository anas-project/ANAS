//go:build linux

package fileaccess

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"syscall"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

func newDirectoryPreparer(config PreparationConfig) (*DirectoryPreparer, error) {
	return &DirectoryPreparer{config: config}, nil
}

func (p *DirectoryPreparer) prepare(ctx context.Context, candidate Candidate, directory string, create bool) (DirectoryObservation, error) {
	if ctx == nil {
		return DirectoryObservation{}, fmt.Errorf("%w: preparation context is missing", access.ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	if err := p.validateCandidate(candidate); err != nil {
		return DirectoryObservation{}, err
	}
	if os.Geteuid() != 0 || os.Getegid() != 0 {
		return DirectoryObservation{}, fmt.Errorf("%w: preparation requires the root helper identity", access.ErrUnsupported)
	}
	mapping, err := readMappingObservation()
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := mapping.Validate(); err != nil {
		return DirectoryObservation{}, err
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
	home, err := s.ensureHome(ctx, candidate, store, create)
	if err != nil {
		return DirectoryObservation{}, err
	}
	defer home.Close()
	leaf, relative := home, candidate.HomeRelative
	if directory != "" {
		leaf, err = s.ensurePersonal(ctx, candidate, home, directory, store, create)
		if err != nil {
			return DirectoryObservation{}, err
		}
		defer leaf.Close()
		relative = path.Join(relative, directory)
	}
	st, digest, err := inspectPreparationPrivate(leaf, candidate.Identity.UID, candidate.Identity.GID, true)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := s.checkHome(ctx, candidate, home, store.catalog.Homes[candidate.Identity.Anchor].Claim); err != nil {
		return DirectoryObservation{}, err
	}
	if directory != "" {
		if err := checkPreparationName(home, directory, leaf); err != nil {
			return DirectoryObservation{}, err
		}
	}
	return DirectoryObservation{
		Relative: relative, Source: path.Join(p.config.HostRoot, relative),
		Device: uint64(st.Dev), Inode: st.Ino, ACLDigest: digest,
	}, nil
}

// Both the SMB Home-only entry and Consumer purpose preparation reach this
// function. An unclaimed existing Home is never adopted, even if its UID fits.
func (s *preparationSession) ensureHome(ctx context.Context, candidate Candidate, store *preparationStore, create bool) (_ *os.File, result error) {
	id := candidate.Identity
	record, recorded := store.catalog.Homes[id.Anchor]
	if record.RenameTo != "" {
		return nil, preparationBlocked("Home rename pending")
	}
	var home *os.File
	defer func() {
		if result != nil && home != nil {
			_ = home.Close()
		}
	}()
	var err error
	home, err = openPreparationDirectory(s.homes, candidate.AccountName)
	if recorded {
		if err != nil {
			return nil, preparationBlocked("recorded Home is missing or unsafe")
		}
		object, err := preparationObjectOf(home)
		if err != nil || CheckHomeClaim(candidate, record.Claim, object.Device, object.Inode) != nil {
			return nil, preparationBlocked("Home ownership no longer matches")
		}
	} else {
		if err == nil {
			return nil, preparationBlocked("existing Home has no stable ownership record")
		}
		if !errors.Is(err, unix.ENOENT) || !create {
			return nil, preparationBlocked("Home is unavailable")
		}
		for _, prior := range store.catalog.Homes {
			if prior.Claim.Relative == candidate.HomeRelative || prior.RenameTo == candidate.HomeRelative {
				return nil, preparationBlocked("Home name belongs to another recorded identity")
			}
		}
		if err := s.check(ctx); err != nil {
			return nil, err
		}
		home, err = createPreparationHome(s.homes, candidate.AccountName)
		if err != nil {
			return nil, preparationBlocked("new Home could not be created exclusively")
		}
		object, err := preparationObjectOf(home)
		if err != nil {
			return nil, err
		}
		if _, _, err := inspectPreparationPrivate(home, 0, 0, false); err != nil {
			return nil, err
		}
		record = preparationHome{
			Claim: HomeClaim{Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal,
				UID: id.UID, GID: id.GID, Relative: candidate.HomeRelative, Device: object.Device, Inode: object.Inode},
			Phase: "pending", Pending: map[string]pendingPersonalDirectory{},
		}
		store.catalog.Homes[id.Anchor] = record
		if err := s.saveStore(ctx, store); err != nil {
			// An interruption before a durable witness leaves a root-owned
			// directory blocked. A retry must not infer ownership from its name.
			return nil, err
		}
	}
	if record.Phase == "pending" {
		if !create {
			return nil, preparationBlocked("Home creation has not completed")
		}
		check := func() error { return s.checkHomeObject(ctx, candidate, home, record.Claim) }
		if err := finishPreparationOwnership(home, candidate, check); err != nil {
			return nil, err
		}
		if s.homes.Sync() != nil {
			return nil, preparationBlocked("Home creation is not durable")
		}
		record.Phase = "prepared"
		store.catalog.Homes[id.Anchor] = record
		if err := s.saveStore(ctx, store); err != nil {
			return nil, err
		}
	}
	if err := s.checkHome(ctx, candidate, home, record.Claim); err != nil {
		return nil, err
	}
	return home, nil
}

func (s *preparationSession) checkHomeObject(ctx context.Context, candidate Candidate, home *os.File, claim HomeClaim) error {
	if err := s.check(ctx); err != nil {
		return err
	}
	if err := checkPreparationName(s.homes, candidate.AccountName, home); err != nil {
		return err
	}
	object, err := preparationObjectOf(home)
	if err != nil {
		return err
	}
	return CheckHomeClaim(candidate, claim, object.Device, object.Inode)
}

func (s *preparationSession) checkHome(ctx context.Context, candidate Candidate, home *os.File, claim HomeClaim) error {
	if err := s.checkHomeObject(ctx, candidate, home, claim); err != nil {
		return err
	}
	_, _, err := inspectPreparationPrivate(home, candidate.Identity.UID, candidate.Identity.GID, true)
	return err
}

// A rename from the root-controlled staging directory cannot cross the
// Home subvolume boundary. Create as the owner, never chown a path inside
// the writable Home. The caller rechecks the leaf, ACL and Home identity.
func createPersonalAsOwner(ctx context.Context, home *os.File, directory string, uid, gid uint32) (*os.File, error) {
	if uid == 0 || gid == 0 || uid == ^uint32(0) || gid == ^uint32(0) || (directory != "Downloads" && directory != "Documents" && directory != "Media") {
		return nil, preparationBlocked("invalid personal directory identity or purpose")
	}
	cmd := exec.CommandContext(ctx, "/bin/mkdir", "-m", "0700", "--", "/proc/self/fd/3/"+directory)
	cmd.ExtraFiles = []*os.File{home}
	cmd.Env = []string{"LC_ALL=C"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
	if cmd.Run() != nil {
		return nil, preparationBlocked("personal directory creation as owner failed")
	}
	leaf, err := openPreparationDirectory(home, directory)
	if err != nil {
		return nil, err
	}
	if _, _, err = inspectPreparationPrivate(leaf, uid, gid, true); err != nil || leaf.Sync() != nil || home.Sync() != nil {
		_ = leaf.Close()
		return nil, preparationBlocked("personal directory created as owner is unverified")
	}
	return leaf, nil
}

func (s *preparationSession) ensurePersonal(ctx context.Context, candidate Candidate, home *os.File, directory string, store *preparationStore, create bool) (_ *os.File, result error) {
	record := store.catalog.Homes[candidate.Identity.Anchor]
	pending, hasPending := record.Pending[directory]
	var leaf *os.File
	defer func() {
		if result != nil && leaf != nil {
			_ = leaf.Close()
		}
	}()
	var err error
	if !hasPending {
		leaf, err = openPreparationDirectory(home, directory)
		if err == nil {
			if _, _, err := inspectPreparationPrivate(leaf, candidate.Identity.UID, candidate.Identity.GID, true); err != nil {
				return nil, err
			}
			return leaf, nil
		}
		if !errors.Is(err, unix.ENOENT) || !create {
			return nil, preparationBlocked("personal purpose directory is unavailable")
		}
		if err := s.checkHome(ctx, candidate, home, record.Claim); err != nil {
			return nil, err
		}
		btrfs, err := runtimequota.IsBtrfs(home)
		if err != nil {
			return nil, preparationBlocked("personal directory filesystem is unknown")
		}
		if btrfs {
			return createPersonalAsOwner(ctx, home, directory, candidate.Identity.UID, candidate.Identity.GID)
		}
		name, err := preparationRandomName(preparationStageName)
		if err != nil {
			return nil, err
		}
		// Never mkdir then chown through a user-writable parent: that gap
		// would let the user substitute another root-owned object. Stage in
		// the root-controlled Home parent and retain its recorded identity.
		staged, err := createPreparationDirectory(s.homes, name, 0700)
		if err != nil {
			return nil, preparationBlocked("personal purpose staging failed")
		}
		object, objectErr := preparationObjectOf(staged)
		_, _, permissionErr := inspectPreparationPrivate(staged, 0, 0, false)
		_ = staged.Close()
		if objectErr != nil || permissionErr != nil {
			return nil, preparationBlocked("personal purpose staging is unverified")
		}
		pending = pendingPersonalDirectory{Object: object, Staging: name}
		record.Pending[directory] = pending
		store.catalog.Homes[candidate.Identity.Anchor] = record
		if err := s.saveStore(ctx, store); err != nil {
			return nil, err
		}
	} else if !create {
		return nil, preparationBlocked("personal purpose preparation has not completed")
	}
	leaf, err = s.publishPendingPersonal(ctx, candidate, home, directory, record.Claim, pending)
	if err != nil {
		return nil, err
	}
	check := func() error {
		if err := s.checkHome(ctx, candidate, home, record.Claim); err != nil {
			return err
		}
		if err := checkPreparationName(home, directory, leaf); err != nil {
			return err
		}
		object, err := preparationObjectOf(leaf)
		if err != nil || object != pending.Object {
			return preparationBlocked("pending personal directory was replaced")
		}
		return nil
	}
	if err := finishPreparationOwnership(leaf, candidate, check); err != nil {
		return nil, err
	}
	if home.Sync() != nil {
		return nil, preparationBlocked("personal purpose publication is not durable")
	}
	delete(record.Pending, directory)
	store.catalog.Homes[candidate.Identity.Anchor] = record
	if err := s.saveStore(ctx, store); err != nil {
		return nil, err
	}
	if err := check(); err != nil {
		return nil, err
	}
	return leaf, nil
}

func (s *preparationSession) publishPendingPersonal(ctx context.Context, candidate Candidate, home *os.File, directory string, claim HomeClaim, pending pendingPersonalDirectory) (*os.File, error) {
	staged, stageErr := openPreparationDirectory(s.homes, pending.Staging)
	leaf, leafErr := openPreparationDirectory(home, directory)
	if stageErr == nil && leafErr == nil {
		_ = staged.Close()
		_ = leaf.Close()
		return nil, preparationBlocked("personal purpose destination is already occupied")
	}
	if stageErr != nil && !errors.Is(stageErr, unix.ENOENT) || leafErr != nil && !errors.Is(leafErr, unix.ENOENT) {
		if staged != nil {
			_ = staged.Close()
		}
		if leaf != nil {
			_ = leaf.Close()
		}
		return nil, preparationBlocked("personal purpose publication path is unsafe")
	}
	if stageErr == nil {
		fail := func(err error) (*os.File, error) { _ = staged.Close(); return nil, err }
		object, err := preparationObjectOf(staged)
		if err != nil || object != pending.Object {
			return fail(preparationBlocked("personal purpose staging was replaced"))
		}
		if _, _, err := inspectPreparationPrivate(staged, 0, 0, false); err != nil {
			return fail(err)
		}
		if err := s.checkHome(ctx, candidate, home, claim); err != nil {
			return fail(err)
		}
		if err := checkPreparationName(s.homes, pending.Staging, staged); err != nil {
			return fail(err)
		}
		if unix.Renameat2(int(s.homes.Fd()), pending.Staging, int(home.Fd()), directory, unix.RENAME_NOREPLACE) != nil {
			return fail(preparationBlocked("personal purpose destination changed before publication"))
		}
		if s.homes.Sync() != nil || home.Sync() != nil {
			return fail(preparationBlocked("personal purpose publication is uncertain"))
		}
		leaf = staged
	} else if leafErr != nil {
		return nil, preparationBlocked("recorded personal purpose object is missing")
	}
	object, err := preparationObjectOf(leaf)
	if err != nil || object != pending.Object || checkPreparationName(home, directory, leaf) != nil {
		_ = leaf.Close()
		return nil, preparationBlocked("personal purpose object does not match its pending record")
	}
	return leaf, nil
}

func finishPreparationOwnership(file *os.File, candidate Candidate, check func() error) error {
	if err := check(); err != nil {
		return err
	}
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil {
		return preparationBlocked("pending directory metadata is unavailable")
	}
	if st.Uid == 0 {
		if _, _, err := inspectPreparationPrivate(file, 0, 0, false); err != nil {
			return err
		}
		entries, err := file.Readdirnames(1)
		if len(entries) != 0 || err != io.EOF {
			return preparationBlocked("root-owned pending directory is not empty")
		}
		if err := check(); err != nil {
			return err
		}
		if file.Chown(int(candidate.Identity.UID), int(candidate.Identity.GID)) != nil || file.Sync() != nil {
			return preparationBlocked("new private directory ownership could not be completed")
		}
	}
	if _, _, err := inspectPreparationPrivate(file, candidate.Identity.UID, candidate.Identity.GID, true); err != nil {
		return err
	}
	return check()
}
