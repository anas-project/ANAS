// Package hostaction is the compiled host-action executor boundary, separate
// from the manifest-controlled Module registry. It supplies no listener,
// installer, root binary, job store or production dispatcher.
package hostaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/incusprovision"
)

var (
	ErrDenied       = errors.New("host action peer is not authorized")
	ErrNoExecution  = errors.New("host action was not submitted to the privileged executor")
	ErrRequest      = errors.New("host action is unavailable or its parameters are invalid")
	ErrAudit        = errors.New("host action audit could not be confirmed")
	ErrUnavailable  = errors.New("host action boundary is unavailable")
	ErrActionFailed = errors.New("host action reported failure")
)

type Descriptor struct {
	Name            string   `json:"name"`
	Scope           string   `json:"scope"`
	ReadOnly        bool     `json:"read_only"`
	RequiresRoot    bool     `json:"requires_root"`
	RequiresConfirm bool     `json:"requires_confirmation"`
	Implementation  string   `json:"implementation"`
	RequirementIDs  []string `json:"requirement_ids"`
}

type ActionKind string

const (
	ActionStatus         = "incus.status"
	ActionInstallPlan    = "incus.install.plan"
	ActionConfigurePlan  = "incus.configure.plan"
	ActionEnrollPlan     = "incus.enroll.plan"
	ActionUninstallPlan  = "incus.uninstall.plan"
	ActionImagePrunePlan = "incus.image-prune.plan"
	ActionInstall        = "incus.install"
	ActionConfigure      = "incus.configure"
	ActionEnroll         = "incus.enroll"
	ActionUninstall      = "incus.uninstall"
	ActionImagePrune     = "incus.image-prune"
	// ActionTraefikSync refreshes the anas-traefik address set from Docker.
	// incus.configure approves it once; each run needs no confirmation.
	ActionTraefikSync = "incus.traefik.sync"
	// ActionPortsSync replaces the port binding maps from the frozen
	// deployments hostd reads itself, inside the range incus.configure
	// approved (INCUS-R-152, R-158).
	ActionPortsSync = "incus.ports.sync"

	planScope       = "installation-plan"
	applyScope      = "installation-apply"
	prunePlanScope  = "image-prune-plan"
	pruneApplyScope = "image-prune-apply"
	syncScope       = "approved-sync"
	setupScope      = "first-time-setup"
)

type ActionSpec struct {
	Descriptor
	Mutating bool
	// Sync marks a bounded sync action (HOSTACT-R-014, R-015): it changes the
	// host inside a boundary incus.configure approved, takes no parameters,
	// and hostd derives everything it writes from the host itself.
	Sync    bool
	Policy  consolejobs.ActionConcurrency
	Phase   incusprovision.Phase
	PlanFor string
	Timeout int
}

// Catalog lists ONLY compiled handlers. These copies cannot register or change
// an action and never point to caller-provided command, argv, path or script.
func Catalog() []Descriptor {
	specs := actionSpecs()
	out := make([]Descriptor, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.Descriptor)
	}
	return out
}

func LookupAction(name string) (ActionSpec, bool) {
	for _, spec := range actionSpecs() {
		if spec.Name == name {
			return spec, true
		}
	}
	return ActionSpec{}, false
}

func ApplyActionNames() []string {
	return []string{ActionInstall, ActionConfigure, ActionEnroll, ActionUninstall}
}

func PlanActionFor(apply string) (string, bool) {
	for _, spec := range actionSpecs() {
		if spec.PlanFor == apply {
			return spec.Name, true
		}
	}
	return "", false
}

// IsSyncAction reports a bounded sync action: mutating, never confirmed.
func IsSyncAction(name string) bool {
	spec, ok := LookupAction(name)
	return ok && spec.Sync
}

func IsApplyAction(name string) bool {
	return slices.Contains(ApplyActionNames(), name) || name == ActionImagePrune || name == ActionSetupPackages || name == ActionSetupWorkspace
}

func actionSpecs() []ActionSpec {
	reqs := []string{"INCUS-R-047", "INCUS-R-048", "INCUS-R-049", "INCUS-R-050", "INCUS-R-051", "INCUS-R-057", "HOSTACT-R-001", "HOSTACT-R-003", "HOSTACT-R-004", "HOSTACT-R-007", "HOSTACT-R-009", "HOSTACT-R-010", "HOSTACT-R-013"}
	pruneReqs := []string{"INCUS-R-072", "HOSTACT-R-001", "HOSTACT-R-003", "HOSTACT-R-004", "HOSTACT-R-007", "HOSTACT-R-009", "HOSTACT-R-010", "HOSTACT-R-013"}
	return []ActionSpec{
		{Descriptor: Descriptor{Name: ActionStatus, Scope: "installation-preflight", ReadOnly: true, RequiresRoot: false, RequiresConfirm: false, Implementation: "internal-only", RequirementIDs: []string{"INCUS-R-048", "INCUS-R-049", "HOSTACT-R-001", "HOSTACT-R-012", "HOSTACT-R-013"}}, Policy: consolejobs.ActionCoalesce, Timeout: 5},
		{Descriptor: Descriptor{Name: ActionInvocationStatus, Scope: "invocation-status", ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"HOSTACT-R-002", "HOSTACT-R-007", "HOSTACT-R-013"}}, Policy: consolejobs.ActionCoalesce, Timeout: 5},
		{Descriptor: Descriptor{Name: ActionInstallPlan, Scope: planScope, ReadOnly: true, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: reqs}, Policy: consolejobs.ActionCoalesce, Phase: incusprovision.PhaseInstall, PlanFor: ActionInstall, Timeout: 30},
		{Descriptor: Descriptor{Name: ActionConfigurePlan, Scope: planScope, ReadOnly: true, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: reqs}, Policy: consolejobs.ActionCoalesce, Phase: incusprovision.PhaseConfigure, PlanFor: ActionConfigure, Timeout: 30},
		{Descriptor: Descriptor{Name: ActionEnrollPlan, Scope: planScope, ReadOnly: true, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: reqs}, Policy: consolejobs.ActionCoalesce, Phase: incusprovision.PhaseEnroll, PlanFor: ActionEnroll, Timeout: 30},
		{Descriptor: Descriptor{Name: ActionUninstallPlan, Scope: planScope, ReadOnly: true, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: reqs}, Policy: consolejobs.ActionCoalesce, Phase: incusprovision.PhaseUninstall, PlanFor: ActionUninstall, Timeout: 30},
		{Descriptor: Descriptor{Name: ActionImagePrunePlan, Scope: prunePlanScope, ReadOnly: true, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: pruneReqs}, Policy: consolejobs.ActionReject, PlanFor: ActionImagePrune, Timeout: 60},
		{Descriptor: Descriptor{Name: ActionInstall, Scope: applyScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: reqs}, Mutating: true, Policy: consolejobs.ActionReject, Phase: incusprovision.PhaseInstall, Timeout: int(incusprovision.InstallTimeout / time.Second)},
		{Descriptor: Descriptor{Name: ActionConfigure, Scope: applyScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: reqs}, Mutating: true, Policy: consolejobs.ActionReject, Phase: incusprovision.PhaseConfigure, Timeout: 600},
		{Descriptor: Descriptor{Name: ActionEnroll, Scope: applyScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: reqs}, Mutating: true, Policy: consolejobs.ActionReject, Phase: incusprovision.PhaseEnroll, Timeout: 300},
		{Descriptor: Descriptor{Name: ActionUninstall, Scope: applyScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: reqs}, Mutating: true, Policy: consolejobs.ActionReject, Phase: incusprovision.PhaseUninstall, Timeout: 600},
		{Descriptor: Descriptor{Name: ActionTraefikSync, Scope: syncScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: []string{"INCUS-R-118", "INCUS-R-119", "HOSTACT-R-001", "HOSTACT-R-013", "HOSTACT-R-014", "HOSTACT-R-015"}}, Mutating: true, Sync: true, Phase: incusprovision.Phase("traefik-sync"), Policy: consolejobs.ActionQueue, Timeout: 60},
		{Descriptor: Descriptor{Name: ActionPortsSync, Scope: syncScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: false, Implementation: "compiled-hostd", RequirementIDs: []string{"INCUS-R-152", "INCUS-R-158", "INCUS-R-160", "INCUS-R-161", "HOSTACT-R-001", "HOSTACT-R-013", "HOSTACT-R-014", "HOSTACT-R-015"}}, Mutating: true, Sync: true, Phase: incusprovision.Phase("ports-sync"), Policy: consolejobs.ActionQueue, Timeout: 120},
		{Descriptor: Descriptor{Name: ActionImagePrune, Scope: pruneApplyScope, ReadOnly: false, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: pruneReqs}, Mutating: true, Phase: incusprovision.Phase("image-prune"), Policy: consolejobs.ActionReject, Timeout: 600},
		{Descriptor: Descriptor{Name: ActionRuntimeGuard, Scope: "registered-runtime", RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"GPD-R-020", "GPD-R-035", "GPD-R-044"}}, Mutating: true, Policy: consolejobs.ActionCoalesce, Phase: "runtime-guard", Timeout: 30},
		{Descriptor: Descriptor{Name: ActionRuntimePrepare, Scope: "registered-runtime", RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"GPD-R-020", "GPD-R-035", "HOSTACT-R-015"}}, Mutating: true, Policy: consolejobs.ActionQueue, Phase: "runtime-prepare", Timeout: 60},
		{Descriptor: Descriptor{Name: ActionRuntimeQuotaApply, Scope: "registered-runtime", RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"GPD-R-020", "GPD-R-038", "GPD-R-041"}}, Mutating: true, Policy: consolejobs.ActionQueue, Phase: "runtime-quota", Timeout: 60},
		{Descriptor: Descriptor{Name: ActionBackupCopy, Scope: "registered-backup", RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"BACKUP-R-007", "UINST-R-015"}}, Mutating: true, Policy: consolejobs.ActionQueue, Phase: "backup-copy", Timeout: 1800},
		{Descriptor: Descriptor{Name: ActionUserdataLimitApply, Scope: "registered-userdata", RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"FILEACCESS-R-032", "FILEACCESS-R-033"}}, Mutating: true, Policy: consolejobs.ActionQueue, Phase: "userdata-limit", Timeout: 30},
		{Descriptor: Descriptor{Name: ActionUserdataLimitRead, Scope: "registered-userdata", ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"FILEACCESS-R-034"}}, Policy: consolejobs.ActionCoalesce, Timeout: 30},
		{Descriptor: Descriptor{Name: ActionSetupCheck, Scope: setupScope, ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"SETUP-R-001", "SETUP-R-004", "SETUP-R-007", "SETUP-R-008", "SETUP-R-014"}}, Policy: consolejobs.ActionCoalesce, Timeout: 60},
		{Descriptor: Descriptor{Name: ActionSetupPackagesPlan, Scope: setupScope, ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"SETUP-R-001", "SETUP-R-005", "SETUP-R-014"}}, Policy: consolejobs.ActionCoalesce, PlanFor: ActionSetupPackages, Timeout: 60},
		{Descriptor: Descriptor{Name: ActionSetupPackages, Scope: setupScope, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: []string{"SETUP-R-001", "SETUP-R-005", "SETUP-R-006", "SETUP-R-014", "SETUP-R-015"}}, Mutating: true, Policy: consolejobs.ActionReject, Phase: "setup-packages", Timeout: 1800},
		{Descriptor: Descriptor{Name: ActionSetupWorkspacePlan, Scope: setupScope, ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"SETUP-R-001", "SETUP-R-007", "SETUP-R-008", "SETUP-R-009", "SETUP-R-014"}}, Policy: consolejobs.ActionCoalesce, PlanFor: ActionSetupWorkspace, Timeout: 60},
		{Descriptor: Descriptor{Name: ActionSetupWorkspace, Scope: setupScope, RequiresRoot: true, RequiresConfirm: true, Implementation: "compiled-hostd", RequirementIDs: []string{"SETUP-R-001", "SETUP-R-009", "SETUP-R-010", "SETUP-R-011", "SETUP-R-014", "SETUP-R-015"}}, Mutating: true, Policy: consolejobs.ActionReject, Phase: "setup-workspace", Timeout: 600},
		{Descriptor: Descriptor{Name: ActionRuntimeLimitsCheck, Scope: "registered-runtime", ReadOnly: true, RequiresRoot: true, Implementation: "compiled-hostd", RequirementIDs: []string{"GPD-R-020", "GPD-R-035", "GPD-R-039"}}, Policy: consolejobs.ActionCoalesce, Timeout: 60},
	}
}

// PeerPolicy admits root/root and, only for a v4 installation, one exact
// non-root service UID/primary GID for runtime actions. Group membership alone
// grants no authority; processes sharing the enrolled UID share its authority.
type PeerPolicy struct{ runtime *RuntimePeerIdentity }

// admittedPeer is a private fixture seam for the root identity (production 0/0).
var admittedPeer = struct{ uid, gid uint32 }{0, 0}

func rootPeer(peer Peer) bool { return peer.uid == admittedPeer.uid && peer.gid == admittedPeer.gid }

func (p PeerPolicy) authorizes(ctx context.Context, peer Peer) bool {
	return ctx != nil && ctx.Err() == nil && peer.pid > 1 && (rootPeer(peer) || p.runtime.valid() && peer.uid == p.runtime.UID && peer.gid == p.runtime.GID)
}

func (p PeerPolicy) authorizesAction(ctx context.Context, peer Peer, action string) bool {
	return p.authorizes(ctx, peer) && (rootPeer(peer) || isWorkspaceAction(action) || action == ActionInvocationStatus)
}

type Peer struct {
	pid      int32
	uid      uint32
	gid      uint32
	verified bool
}

// Invocation is detached from the request and carries transport-verified peer
// identity. A zero value cannot execute; callers cannot supply pid/uid/gid.
// Its single-use guard is not durable idempotency: the shared job store owns it.
type Invocation struct {
	request     actionabi.Request
	peer        Peer
	runtimeOnly bool
	used        atomic.Bool
}

func (*Invocation) String() string     { return "[host action invocation: redacted]" }
func (i *Invocation) GoString() string { return i.String() }

func prepare(request actionabi.Request, peer Peer) (*Invocation, error) {
	if !peer.verified {
		return nil, ErrDenied
	}
	wire, err := actionabi.EncodeRequest(request)
	if err != nil {
		return nil, ErrRequest
	}
	request, err = actionabi.DecodeRequest(wire)
	if err != nil {
		return nil, ErrRequest
	}
	spec, ok := LookupAction(request.Action)
	if !ok {
		return nil, ErrRequest
	}
	var compact bytes.Buffer
	if json.Compact(&compact, request.Parameters) != nil {
		return nil, ErrRequest
	}
	if _, err := CanonicalWireParameters(spec.Name, compact.Bytes()); err != nil {
		return nil, ErrRequest
	}
	request.Parameters = json.RawMessage(bytes.Clone(compact.Bytes()))
	return &Invocation{request: request, peer: peer}, nil
}
