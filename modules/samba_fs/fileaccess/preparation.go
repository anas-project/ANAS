package fileaccess

import (
	"context"
	"fmt"
	"path"
	"strings"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

// PreparationConfig comes from the Provider's fixed installation configuration,
// never from a Consumer request. HostRoot is only used to report the host-side
// spelling of an object inspected through DataRoot.
type PreparationConfig struct {
	DataRoot  string
	StateRoot string
	HostRoot  string
}

// DirectoryObservation reports one actual directory. It is neither an access
// grant nor evidence that a Consumer's identity or bind mount has been checked.
type DirectoryObservation struct {
	Relative  string
	Source    string
	Device    uint64
	Inode     uint64
	ACLDigest string
}

type DirectoryPreparer struct {
	config PreparationConfig
}

func NewDirectoryPreparer(config PreparationConfig) (*DirectoryPreparer, error) {
	if err := validatePreparationConfig(config); err != nil {
		return nil, err
	}
	return newDirectoryPreparer(config)
}

func validatePreparationConfig(config PreparationConfig) error {
	for _, root := range []string{config.DataRoot, config.StateRoot, config.HostRoot} {
		if err := access.ValidateSourcePath(root+"/.file-access-check", root); err != nil {
			return fmt.Errorf("%w: directory preparation root", access.ErrInvalid)
		}
	}
	// Ownership records cannot live in a tree an ordinary file user can alter.
	if config.StateRoot == config.DataRoot ||
		strings.HasPrefix(config.StateRoot, config.DataRoot+"/") ||
		strings.HasPrefix(config.DataRoot, config.StateRoot+"/") {
		return fmt.Errorf("%w: data and preparation state roots overlap", access.ErrInvalid)
	}
	return nil
}

func (p *DirectoryPreparer) EnsureHome(ctx context.Context, candidate Candidate) (DirectoryObservation, error) {
	return p.prepare(ctx, candidate, "", true)
}

func (p *DirectoryPreparer) InspectHome(ctx context.Context, candidate Candidate) (DirectoryObservation, error) {
	return p.prepare(ctx, candidate, "", false)
}

func (p *DirectoryPreparer) EnsurePersonal(ctx context.Context, candidate Candidate, purpose string) (DirectoryObservation, error) {
	name, err := preparationPurposeName(purpose)
	if err != nil {
		return DirectoryObservation{}, err
	}
	return p.prepare(ctx, candidate, name, true)
}

func (p *DirectoryPreparer) InspectPersonal(ctx context.Context, candidate Candidate, purpose string) (DirectoryObservation, error) {
	name, err := preparationPurposeName(purpose)
	if err != nil {
		return DirectoryObservation{}, err
	}
	return p.prepare(ctx, candidate, name, false)
}

func preparationPurposeName(purpose string) (string, error) {
	switch purpose {
	case "downloads":
		return "Downloads", nil
	case "documents":
		return "Documents", nil
	case "media":
		return "Media", nil
	default:
		return "", fmt.Errorf("%w: personal file purpose", access.ErrInvalid)
	}
}

func (p *DirectoryPreparer) validateCandidate(candidate Candidate) error {
	if p == nil {
		return fmt.Errorf("%w: directory preparer is missing", access.ErrInvalid)
	}
	if err := candidate.Identity.Validate(); err != nil {
		return err
	}
	if err := candidate.Mapping.Validate(); err != nil {
		return err
	}
	if !validHomeLabel(candidate.AccountName) || candidate.HomeRelative != "Home/"+candidate.AccountName {
		return fmt.Errorf("%w: Home label", access.ErrInvalid)
	}
	return access.ValidateSourcePath(path.Join(p.config.HostRoot, candidate.HomeRelative), p.config.HostRoot)
}

func preparationBlocked(detail string) error {
	return fmt.Errorf("%w: directory preparation blocked: %s", access.ErrUnverified, detail)
}
