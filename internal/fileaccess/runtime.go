package fileaccess

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const RuntimeSchema = "anas.file-access-runtime/v1"

// RuntimeSet is written by the trusted deployment lifecycle to a read-only
// per-service configuration mount. It is not an external authorization API.
type RuntimeSet struct {
	Schema        string           `json:"schema" yaml:"schema"`
	DeploymentID  string           `json:"deployment_id" yaml:"deployment_id"`
	Consumer      string           `json:"consumer" yaml:"consumer"`
	Service       string           `json:"service" yaml:"service"`
	ControllerUID uint32           `json:"controller_uid" yaml:"controller_uid"`
	Bindings      []RuntimeBinding `json:"bindings" yaml:"bindings"`
}

func ParseRuntimeSet(body []byte) (RuntimeSet, error) {
	var result RuntimeSet
	if err := decode(body, &result); err != nil {
		return RuntimeSet{}, err
	}
	return result, result.Validate()
}

func (s RuntimeSet) Validate() error {
	if s.Schema != RuntimeSchema || !servicePattern.MatchString(s.DeploymentID) ||
		!identifierPattern.MatchString(s.Consumer) || !servicePattern.MatchString(s.Service) ||
		!validID(s.ControllerUID) || len(s.Bindings) == 0 || len(s.Bindings) > 16 {
		return fmt.Errorf("%w: runtime service binding set", ErrInvalid)
	}
	first := s.Bindings[0].Result.Identity
	resources := map[string]bool{}
	for index, binding := range s.Bindings {
		ctx, spec, id := binding.Request.Context, binding.Request.Spec, binding.Result.Identity
		if binding.Validate() != nil || ctx.DeploymentID != s.DeploymentID || ctx.Consumer != s.Consumer || spec.Service != s.Service ||
			resources[ctx.ResourceID] || id.Anchor != first.Anchor || id.Authority != first.Authority || id.Principal != first.Principal ||
			id.UID != first.UID || id.GID != first.GID || !slices.Equal(supplementaryGroups(id.GID, id.Groups), supplementaryGroups(first.GID, first.Groups)) {
			return fmt.Errorf("%w: conflicting runtime service bindings", ErrUnverified)
		}
		resources[ctx.ResourceID] = true
		for _, previous := range s.Bindings[:index] {
			other := previous.Request.Spec.Target
			if spec.Target == other || strings.HasPrefix(spec.Target, other+"/") || strings.HasPrefix(other, spec.Target+"/") {
				return fmt.Errorf("%w: overlapping file targets", ErrInvalid)
			}
		}
	}
	return nil
}

func (s RuntimeSet) Digest() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	body, err := json.Marshal(s)
	if err != nil {
		return "", ErrInvalid
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(body)), nil
}

// RuntimeBinding is created by Core from a selected Provider invocation, not
// accepted as a grant from a Consumer or an HTTP request. Its presence is not
// runtime proof: VerifySelf must run after the mount and before the payload.
type RuntimeBinding struct {
	Request Request `json:"request" yaml:"request"`
	Result  Result  `json:"result" yaml:"result"`
}

func (b RuntimeBinding) Validate() error {
	if err := b.Result.Validate(b.Request); err != nil {
		return err
	}
	if b.Result.Stage != StagePrepared || b.Result.Binding == nil {
		return fmt.Errorf("%w: directory preparation is incomplete", ErrUnverified)
	}
	for _, system := range []string{"/proc", "/sys", "/dev"} {
		target := b.Request.Spec.Target
		if target == system || strings.HasPrefix(target, system+"/") || strings.HasPrefix(system, target+"/") {
			return fmt.Errorf("%w: user files cannot shadow kernel observation paths", ErrInvalid)
		}
	}
	return nil
}

// RuntimeProjection contains only values Core may apply to an existing,
// registered service. It cannot create a service, select an image or command,
// or increase capabilities. Bind create_host_path must remain false.
type RuntimeProjection struct {
	Service  string
	User     string
	GroupAdd []string
	Source   string
	Target   string
	ReadOnly bool
}

func (b RuntimeBinding) Projection(approvedRoot string) (RuntimeProjection, error) {
	if err := b.Validate(); err != nil {
		return RuntimeProjection{}, err
	}
	if err := ValidateSourcePath(b.Result.Binding.Source, approvedRoot); err != nil {
		return RuntimeProjection{}, err
	}
	id := b.Result.Identity
	groups := supplementaryGroups(id.GID, id.Groups)
	projection := RuntimeProjection{
		Service: b.Request.Spec.Service, User: strconv.FormatUint(uint64(id.UID), 10) + ":" + strconv.FormatUint(uint64(id.GID), 10),
		GroupAdd: []string{}, Source: b.Result.Binding.Source, Target: b.Request.Spec.Target, ReadOnly: b.Result.Binding.ReadOnly,
	}
	for _, group := range groups {
		projection.GroupAdd = append(projection.GroupAdd, strconv.FormatUint(uint64(group), 10))
	}
	return projection, nil
}

// ProcessObservation must come from the process being admitted, not from the
// Compose user field. All four Linux credential IDs must match. Primary GID
// may appear in Getgroups on some runtimes; it adds no supplementary access.
type ProcessObservation struct {
	UIDs            [4]uint32
	GIDs            [4]uint32
	Groups          []uint32
	Mapping         MappingObservation
	NoNewPrivileges bool
	Capabilities    [4]uint64 // inheritable, permitted, effective, ambient
}

type MountObservation struct {
	Target   string
	Device   uint64
	Inode    uint64
	ReadOnly bool
}

func (b RuntimeBinding) VerifyObserved(process ProcessObservation, mount MountObservation) error {
	if err := b.Validate(); err != nil {
		return err
	}
	id, binding := b.Result.Identity, b.Result.Binding
	if process.Mapping.Validate() != nil || !process.NoNewPrivileges || process.Capabilities != [4]uint64{} {
		return fmt.Errorf("%w: unsupported process privilege boundary", ErrUnverified)
	}
	for index := range process.UIDs {
		if process.UIDs[index] != id.UID || process.GIDs[index] != id.GID {
			return fmt.Errorf("%w: process file identity does not match", ErrUnverified)
		}
	}
	if !slices.Equal(supplementaryGroups(id.GID, process.Groups), supplementaryGroups(id.GID, id.Groups)) {
		return fmt.Errorf("%w: process supplementary groups do not match", ErrUnverified)
	}
	if mount.Target != b.Request.Spec.Target || mount.Device != binding.Device || mount.Inode != binding.Inode || mount.ReadOnly != binding.ReadOnly {
		return fmt.Errorf("%w: actual mount does not match the prepared object", ErrUnverified)
	}
	return nil
}

func supplementaryGroups(primary uint32, groups []uint32) []uint32 {
	result := make([]uint32, 0, len(groups))
	for _, group := range groups {
		if group != primary {
			result = append(result, group)
		}
	}
	slices.Sort(result)
	return result
}
