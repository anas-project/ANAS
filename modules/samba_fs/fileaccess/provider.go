package fileaccess

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

// IdentityResolver obtains current authoritative identity. A persisted Home
// claim is never a substitute for this lookup.
type IdentityResolver interface {
	Resolve(context.Context, string) (Candidate, error)
}

type accountIdentityResolver interface {
	ResolveAccount(context.Context, string) (Candidate, error)
}

// DirectoryPreparation is shared by the SMB Home adapter and Consumer resource
// operations. It describes observations, not running process authorizations.
type DirectoryPreparation interface {
	EnsureHome(context.Context, Candidate) (DirectoryObservation, error)
	InspectHome(context.Context, Candidate) (DirectoryObservation, error)
	EnsurePersonal(context.Context, Candidate, string) (DirectoryObservation, error)
	InspectPersonal(context.Context, Candidate, string) (DirectoryObservation, error)
}

type PreparedProvider struct {
	identity    IdentityResolver
	directories DirectoryPreparation
}

func NewPreparedProvider(identity IdentityResolver, directories DirectoryPreparation) (*PreparedProvider, error) {
	if identity == nil || directories == nil {
		return nil, errors.New("file preparation dependencies are unavailable")
	}
	return &PreparedProvider{identity: identity, directories: directories}, nil
}

func (p *PreparedProvider) Ensure(ctx context.Context, request access.Request) (access.Result, error) {
	if request.Spec.Scope == "shared" {
		return p.shared(ctx, request, true)
	}
	return p.personal(ctx, request, true)
}

func (p *PreparedProvider) Inspect(ctx context.Context, request access.Request) (access.Result, error) {
	if request.Spec.Scope == "shared" {
		return p.shared(ctx, request, false)
	}
	return p.personal(ctx, request, false)
}

func (p *PreparedProvider) personal(ctx context.Context, request access.Request, create bool) (access.Result, error) {
	if err := request.Validate(); err != nil {
		return access.Result{}, err
	}
	if request.Spec.Scope != "personal" {
		return access.Result{}, fmt.Errorf("%w: shared directory policy and ACL preparation are not implemented", access.ErrUnsupported)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	before, err := p.identity.Resolve(ctx, request.Spec.Actor)
	if err != nil {
		return access.Result{}, err
	}
	if err := verifyCandidate(before, request.Spec.Actor); err != nil {
		return access.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	var observed DirectoryObservation
	if create {
		observed, err = p.directories.EnsurePersonal(ctx, before, request.Spec.Purpose)
	} else {
		observed, err = p.directories.InspectPersonal(ctx, before, request.Spec.Purpose)
	}
	if err != nil {
		return access.Result{}, err
	}
	purposeName, err := preparationPurposeName(request.Spec.Purpose)
	if err != nil {
		return access.Result{}, err
	}
	if err := verifyDirectoryObservation(observed, before.HomeRelative+"/"+purposeName); err != nil {
		return access.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	after, err := p.identity.Resolve(ctx, request.Spec.Actor)
	if err != nil {
		return access.Result{}, err
	}
	if err := verifyCandidate(after, request.Spec.Actor); err != nil || !sameCandidate(before, after) {
		return access.Result{}, errors.New("file identity changed during directory preparation")
	}
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	// LDAP/Winbind revalidation takes time. Re-open and inspect the actual
	// directory afterwards rather than returning an earlier inode/ACL snapshot.
	current, err := p.directories.InspectPersonal(ctx, after, request.Spec.Purpose)
	if err != nil || current != observed {
		return access.Result{}, errors.New("prepared directory changed during identity revalidation")
	}
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	digest, _ := request.Spec.Digest()
	result := access.Result{
		APIVersion: access.APIVersion, Stage: access.StagePrepared,
		Context: request.Context, SpecDigest: digest, Identity: after.Identity, Mapping: after.Mapping,
		Binding: &access.Binding{
			Source: current.Source, ReadOnly: request.Spec.Access == "read_only",
			Device: current.Device, Inode: current.Inode, ACLProfile: "posix_basic", ACLDigest: current.ACLDigest,
		},
	}
	if err := result.Validate(request); err != nil {
		return access.Result{}, err
	}
	return result, nil
}

// ensureSMBHome is shared by the native session adapter and its internal
// tests. It resolves current identity twice around the same Home preparation.
func (p *PreparedProvider) ensureSMBHome(ctx context.Context, account string, verifySession func(Candidate) error) (DirectoryObservation, error) {
	resolver, ok := p.identity.(accountIdentityResolver)
	if !ok {
		return DirectoryObservation{}, errors.New("SMB identity lookup is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	before, err := resolver.ResolveAccount(ctx, account)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := verifyCandidate(before, before.Identity.Anchor); err != nil {
		return DirectoryObservation{}, err
	}
	if account != before.AccountName {
		return DirectoryObservation{}, errors.New("SMB account label does not match the verified identity")
	}
	if verifySession != nil {
		if err := verifySession(before); err != nil {
			return DirectoryObservation{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	observed, err := p.directories.EnsureHome(ctx, before)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := verifyDirectoryObservation(observed, before.HomeRelative); err != nil {
		return DirectoryObservation{}, err
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	after, err := resolver.ResolveAccount(ctx, account)
	if err != nil {
		return DirectoryObservation{}, err
	}
	if err := verifyCandidate(after, before.Identity.Anchor); err != nil || !sameCandidate(before, after) {
		return DirectoryObservation{}, errors.New("SMB identity changed during Home preparation")
	}
	if verifySession != nil {
		if err := verifySession(after); err != nil {
			return DirectoryObservation{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	current, err := p.directories.InspectHome(ctx, after)
	if err != nil || current != observed {
		return DirectoryObservation{}, errors.New("Home changed during identity revalidation")
	}
	if err := ctx.Err(); err != nil {
		return DirectoryObservation{}, err
	}
	return current, nil
}

func verifyCandidate(candidate Candidate, anchor string) error {
	if err := candidate.Identity.Validate(); err != nil {
		return err
	}
	if candidate.Identity.Anchor != anchor || !validHomeLabel(candidate.AccountName) || candidate.HomeRelative != "Home/"+candidate.AccountName {
		return errors.New("file identity does not match the requested subject and Home")
	}
	return candidate.Mapping.Validate()
}

func sameCandidate(a, b Candidate) bool {
	return sameIdentity(a.Identity, b.Identity) && a.Mapping == b.Mapping &&
		a.AccountName == b.AccountName && a.HomeRelative == b.HomeRelative
}

// This checks the internal backend's output shape and requested object. Actual
// inode/ACL proof belongs to the backend; Core still chooses its trusted root.
func verifyDirectoryObservation(observed DirectoryObservation, relative string) error {
	suffix := "/" + relative
	if observed.Relative != relative || observed.Inode == 0 || !strings.HasSuffix(observed.Source, suffix) {
		return errors.New("directory observation does not match the requested object")
	}
	root := strings.TrimSuffix(observed.Source, suffix)
	if err := access.ValidateSourcePath(observed.Source, root); err != nil {
		return err
	}
	if len(observed.ACLDigest) != 71 || !strings.HasPrefix(observed.ACLDigest, "sha256:") || strings.ToLower(observed.ACLDigest) != observed.ACLDigest {
		return errors.New("directory permission observation is invalid")
	}
	if _, err := hex.DecodeString(observed.ACLDigest[7:]); err != nil {
		return errors.New("directory permission observation is invalid")
	}
	return nil
}
