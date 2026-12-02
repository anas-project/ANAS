package fileaccess

import (
	"context"
	"path"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

func (p *PreparedProvider) shared(ctx context.Context, request access.Request, create bool) (access.Result, error) {
	if ctx == nil || request.Validate() != nil || request.Spec.Scope != "shared" {
		return access.Result{}, access.ErrInvalid
	}
	identity, ok := p.identity.(sharedIdentityResolver)
	dirs, dok := p.directories.(sharedDirectoryPreparation)
	if !ok || !dok {
		return access.Result{}, access.ErrUnsupported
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
	if verifyCandidate(before, request.Spec.Actor) != nil {
		return access.Result{}, access.ErrUnverified
	}
	policy, err := identity.ResolveSharedPolicy(ctx)
	if err != nil || policy.Authorize(before, request.Spec.Access) != nil {
		return access.Result{}, access.ErrUnverified
	}
	var observed DirectoryObservation
	if create {
		observed, err = dirs.EnsureShared(ctx, before, policy, request.Spec.Purpose)
	} else {
		observed, err = dirs.InspectShared(ctx, before, policy, request.Spec.Purpose)
	}
	if err != nil {
		return access.Result{}, err
	}
	name, err := preparationPurposeName(request.Spec.Purpose)
	if err != nil || verifyDirectoryObservation(observed, path.Join(policy.Directory, name)) != nil {
		return access.Result{}, access.ErrUnverified
	}
	after, err := p.identity.Resolve(ctx, request.Spec.Actor)
	if err != nil || !sameCandidate(before, after) {
		return access.Result{}, access.ErrUnverified
	}
	currentPolicy, err := identity.ResolveSharedPolicy(ctx)
	if err != nil || currentPolicy != policy || currentPolicy.Authorize(after, request.Spec.Access) != nil {
		return access.Result{}, access.ErrUnverified
	}
	current, err := dirs.InspectShared(ctx, after, currentPolicy, request.Spec.Purpose)
	if err != nil || current != observed {
		return access.Result{}, access.ErrUnverified
	}
	if err := ctx.Err(); err != nil {
		return access.Result{}, err
	}
	digest, _ := request.Spec.Digest()
	result := access.Result{APIVersion: access.APIVersion, Stage: access.StagePrepared, Context: request.Context, SpecDigest: digest,
		Identity: after.Identity, Mapping: after.Mapping, Binding: &access.Binding{Source: current.Source, ReadOnly: request.Spec.Access == "read_only",
			Device: current.Device, Inode: current.Inode, ACLProfile: "posix_basic", ACLDigest: current.ACLDigest}}
	return result, result.Validate(request)
}
