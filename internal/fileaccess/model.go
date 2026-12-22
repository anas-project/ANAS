// Package fileaccess defines the provider-neutral local POSIX file contract.
//
// Parsing a Provider observation does not authorize a mount or prove a running
// process's credentials. Core must bind the trusted operation to its deployment,
// and separately verify filesystem objects and the actual consumer at runtime.
package fileaccess

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	Contract              = "file_access"
	Interface             = "local_posix"
	Version               = "1.0.0"
	APIVersion            = "anas.file-access/v1"
	StageIdentityResolved = "identity_resolved"
	StagePrepared         = "prepared"
	MaxJSONBytes          = 64 << 10
)

var (
	ErrInvalid     = errors.New("invalid file-access contract value")
	ErrUnsupported = errors.New("unsupported file-access observation")
	ErrUnverified  = errors.New("file-access result does not match its request")

	identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	servicePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

// Spec is the Consumer's approved intent. Host paths, numeric identities and
// executable commands are deliberately absent; the Provider resolves them.
type Spec struct {
	Actor          string `json:"actor" yaml:"actor"`
	Scope          string `json:"scope" yaml:"scope"`
	Purpose        string `json:"purpose" yaml:"purpose"`
	Access         string `json:"access" yaml:"access"`
	Service        string `json:"service" yaml:"service"`
	Target         string `json:"target" yaml:"target"`
	DeletionPolicy string `json:"deletion_policy" yaml:"deletion_policy"`
}

func ParseSpec(value map[string]any) (Spec, error) {
	var spec Spec
	body, err := json.Marshal(value)
	if err != nil || decode(body, &spec) != nil {
		return Spec{}, fmt.Errorf("%w: resource spec", ErrInvalid)
	}
	if err := spec.Validate(); err != nil {
		return Spec{}, err
	}
	return spec, nil
}

func (s Spec) Validate() error {
	if !validAnchor(s.Actor) {
		return fmt.Errorf("%w: actor must be a canonical nonzero identity anchor", ErrInvalid)
	}
	return s.ValidateIntent()
}

// ValidateIntent checks all non-identity fields before a user is known.
// A concrete provider request must still pass Validate.
func (s Spec) ValidateIntent() error {
	if s.Scope != "personal" && s.Scope != "shared" {
		return fmt.Errorf("%w: scope", ErrInvalid)
	}
	if s.Purpose != "downloads" && s.Purpose != "documents" && s.Purpose != "media" {
		return fmt.Errorf("%w: purpose must name independent user files", ErrInvalid)
	}
	if s.Access != "read_only" && s.Access != "read_write" {
		return fmt.Errorf("%w: access", ErrInvalid)
	}
	if !servicePattern.MatchString(s.Service) || !validPath(s.Target) {
		return fmt.Errorf("%w: service or container target", ErrInvalid)
	}
	if s.DeletionPolicy != "retain" {
		return fmt.Errorf("%w: user files must be retained", ErrInvalid)
	}
	return nil
}

// Digest identifies the approved spec, not an AD revision or a runtime lease.
// An unchanged digest never exempts a binding from event-driven revalidation.
func (s Spec) Digest() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	body, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("%w: spec encoding", ErrInvalid)
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(body)), nil
}

// Context is supplied by Core, not accepted as authorization from a browser.
// BindingVersion is a Core-selected SHA-256 version; it may initially be the
// spec digest. It is not, by itself, evidence of a fresh directory lookup.
type Context struct {
	RequireApplicationGroup bool   `json:"require_application_group,omitempty" yaml:"require_application_group,omitempty"`
	DeploymentID            string `json:"deployment_id" yaml:"deployment_id"`
	Consumer                string `json:"consumer" yaml:"consumer"`
	ResourceID              string `json:"resource_id" yaml:"resource_id"`
	Provider                string `json:"provider" yaml:"provider"`
	BindingVersion          string `json:"binding_version" yaml:"binding_version"`
}

func (c Context) Validate() error {
	if !servicePattern.MatchString(c.DeploymentID) ||
		!identifierPattern.MatchString(c.Consumer) ||
		!identifierPattern.MatchString(c.ResourceID) ||
		!identifierPattern.MatchString(c.Provider) ||
		!validDigest(c.BindingVersion) {
		return fmt.Errorf("%w: request context", ErrInvalid)
	}
	return nil
}

type Request struct {
	APIVersion string  `json:"api_version" yaml:"api_version"`
	Context    Context `json:"context" yaml:"context"`
	Spec       Spec    `json:"spec" yaml:"spec"`
}

func NewRequest(context Context, spec Spec) (Request, error) {
	r := Request{APIVersion: APIVersion, Context: context, Spec: spec}
	return r, r.Validate()
}

func ParseRequest(body []byte) (Request, error) {
	var r Request
	if err := decode(body, &r); err != nil {
		return Request{}, err
	}
	if err := r.Validate(); err != nil {
		return Request{}, err
	}
	return r, nil
}

func (r Request) Validate() error {
	if r.APIVersion != APIVersion {
		return fmt.Errorf("%w: API version", ErrInvalid)
	}
	if err := r.Context.Validate(); err != nil {
		return err
	}
	return r.Spec.Validate()
}

// Authority and Principal are opaque stable identifiers. A Samba Provider uses
// the domain and account SID; the common contract does not parse SID/idmap rules
// or accept an account display name as proof of directory ownership.
type Identity struct {
	Anchor    string   `json:"anchor" yaml:"anchor"`
	Authority string   `json:"authority" yaml:"authority"`
	Principal string   `json:"principal" yaml:"principal"`
	UID       uint32   `json:"uid" yaml:"uid"`
	GID       uint32   `json:"gid" yaml:"gid"`
	Groups    []uint32 `json:"groups" yaml:"groups"`
}

func (i Identity) Validate() error {
	if !validAnchor(i.Anchor) || !validOpaqueID(i.Authority) || !validOpaqueID(i.Principal) ||
		!validID(i.UID) || !validID(i.GID) || i.Groups == nil {
		return fmt.Errorf("%w: resolved identity", ErrInvalid)
	}
	seen := make(map[uint32]bool, len(i.Groups))
	for _, gid := range i.Groups {
		if !validID(gid) || seen[gid] {
			return fmt.Errorf("%w: supplementary groups", ErrInvalid)
		}
		seen[gid] = true
	}
	return nil
}

// MappingObservation preserves the Provider process's actual procfs values.
// Accepting this observation only establishes the supported format/baseline:
// it does not prove the host/Consumer namespaces or grant filesystem access.
type MappingObservation struct {
	UIDMap string `json:"uid_map" yaml:"uid_map"`
	GIDMap string `json:"gid_map" yaml:"gid_map"`
}

func (m MappingObservation) Validate() error {
	for _, value := range []string{m.UIDMap, m.GIDMap} {
		fields := strings.Fields(value)
		if len(value) > 256 || len(fields) != 3 ||
			fields[0] != "0" || fields[1] != "0" || fields[2] != "4294967295" {
			return fmt.Errorf("%w: non-identity namespace mapping", ErrUnsupported)
		}
	}
	return nil
}

// Binding describes a directory the trusted Provider reports as prepared.
// Device/Inode and ACLDigest identify the observed object and permission
// snapshot. Neither this record nor StagePrepared means runtime-ready: Core
// must check the permitted source root, current object and actual mounts/UIDs.
type Binding struct {
	Source     string `json:"source" yaml:"source"`
	ReadOnly   bool   `json:"read_only" yaml:"read_only"`
	Device     uint64 `json:"device" yaml:"device"`
	Inode      uint64 `json:"inode" yaml:"inode"`
	ACLProfile string `json:"acl_profile" yaml:"acl_profile"`
	ACLDigest  string `json:"acl_digest" yaml:"acl_digest"`
}

type Result struct {
	HomeLabel  string             `json:"home_label,omitempty" yaml:"home_label,omitempty"`
	APIVersion string             `json:"api_version" yaml:"api_version"`
	Stage      string             `json:"stage" yaml:"stage"`
	SpecDigest string             `json:"spec_digest" yaml:"spec_digest"`
	Context    Context            `json:"context" yaml:"context"`
	Identity   Identity           `json:"identity" yaml:"identity"`
	Mapping    MappingObservation `json:"mapping" yaml:"mapping"`
	Binding    *Binding           `json:"binding,omitempty" yaml:"binding,omitempty"`
}

// ParseResult accepts exactly one bounded JSON document from the selected
// Provider operation. Callers must not use a Module-supplied file as that output.
func ParseResult(body []byte, expected Request) (Result, error) {
	var r Result
	if err := decode(body, &r); err != nil {
		return Result{}, err
	}
	if err := r.Validate(expected); err != nil {
		return Result{}, err
	}
	return r, nil
}

func (r Result) Validate(expected Request) error {
	if err := expected.Validate(); err != nil {
		return err
	}
	digest, _ := expected.Spec.Digest()
	if r.APIVersion != APIVersion || r.Context != expected.Context ||
		r.SpecDigest != digest || r.Identity.Anchor != expected.Spec.Actor {
		return ErrUnverified
	}
	if err := r.Identity.Validate(); err != nil {
		return err
	}
	if err := r.Mapping.Validate(); err != nil {
		return err
	}
	if r.HomeLabel != "" && (r.Stage != StageIdentityResolved || !r.Context.RequireApplicationGroup || len(r.HomeLabel) > 255 || strings.Contains(r.HomeLabel, "/") || !validPath("/"+r.HomeLabel)) {
		return fmt.Errorf("%w: invalid Home label", ErrInvalid)
	}
	switch r.Stage {
	case StageIdentityResolved:
		if r.Binding != nil {
			return fmt.Errorf("%w: identity-only result contains a file binding", ErrInvalid)
		}
	case StagePrepared:
		b := r.Binding
		if b == nil || !validPath(b.Source) || b.Inode == 0 ||
			b.ACLProfile != "posix_basic" || !validDigest(b.ACLDigest) ||
			b.ReadOnly != (expected.Spec.Access == "read_only") {
			return fmt.Errorf("%w: prepared directory observation", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: result stage", ErrInvalid)
	}
	return nil
}

// ValidateSourcePath checks canonical POSIX spelling and a strict descendant
// relationship to a Core-approved root. It performs no filesystem access.
// Passing it does not detect symlinks, replacement races or mount changes.
func ValidateSourcePath(source, allowedRoot string) error {
	if !validPath(source) || !validPath(allowedRoot) || !strings.HasPrefix(source, allowedRoot+"/") {
		return fmt.Errorf("%w: source outside the approved root", ErrInvalid)
	}
	return nil
}

func validPath(value string) bool {
	return len(value) <= 4096 && utf8.ValidString(value) && path.IsAbs(value) &&
		value != "/" && path.Clean(value) == value &&
		!strings.ContainsAny(value, "\\:$") && !strings.ContainsFunc(value, unicode.IsControl)
}

func validAnchor(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func validID(value uint32) bool { return value != 0 && value != ^uint32(0) }

func validOpaqueID(value string) bool {
	return value != "" && len(value) <= 512 && utf8.ValidString(value) &&
		strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
}

func validDigest(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != 71 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value[7:])
	return err == nil
}
