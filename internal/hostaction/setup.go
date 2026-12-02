package hostaction

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostconfirmation"
	"github.com/anas-project/ANAS/internal/hostsetup"
)

// First-time setup from the web console (SETUP-R-001 to R-015). While no
// workspace is registered, the Owner can check the host, install the software
// ANAS needs and create and register the first workspace. hostd reads
// anasd.yml itself before every action and refuses once any workspace exists,
// so these actions cannot be used for anything after the first setup.
const (
	ActionSetupCheck         = "setup.check"
	ActionSetupPackagesPlan  = "setup.packages.plan"
	ActionSetupPackages      = "setup.packages"
	ActionSetupWorkspacePlan = "setup.workspace.plan"
	ActionSetupWorkspace     = "setup.workspace"
	SetupActionSchema        = "anas.host-action.setup/v1"
	// SetupWorkspaceID is the job-store scope of setup jobs. It can never be
	// a registered workspace ID, which has no colon, yet it is a valid action
	// ABI opaque ID, as confirmation bindings require.
	SetupWorkspaceID = "host:setup"
	// SetupLogDir keeps each setup job's command output, readable by root
	// anasd for the console (SETUP-R-006).
	SetupLogDir = "/var/lib/anas/setup-logs"
	// SetupFailedCode is the one error code setup actions report; the
	// message is always one of setupFailureMessages.
	SetupFailedCode = "setup_failed"
)

// The fixed failure messages, so a public job never carries host output.
// The detail is in the job's setup log.
const (
	SetupUnavailable     = "First-time setup is not available"
	SetupHostChanged     = "The host changed after the plan was made; make a new plan"
	SetupInstallFailed   = "Software installation failed"
	SetupDirectoryFailed = "The workspace directory could not be prepared"
	SetupInitFailed      = "The workspace could not be initialized"
	SetupRegisterFailed  = "The workspace could not be registered with the console"
	SetupCheckFailed     = "The host could not be checked"
)

var setupFailureMessages = []string{SetupUnavailable, SetupHostChanged, SetupInstallFailed, SetupDirectoryFailed, SetupInitFailed, SetupRegisterFailed, SetupCheckFailed}

// setupPhases are the progress steps each mutating setup action reports.
var setupPhases = map[string][]string{
	ActionSetupPackages:  {"setup-packages", "write-files", "apt-update", "apt-install", "enable-docker", "docker-group", "anas-group", "verify"},
	ActionSetupWorkspace: {"setup-workspace", "create-directory", "initialize", "register"},
}

var setupJobID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func isSetupAction(action string) bool {
	switch action {
	case ActionSetupCheck, ActionSetupPackagesPlan, ActionSetupPackages, ActionSetupWorkspacePlan, ActionSetupWorkspace:
		return true
	}
	return false
}

// IsSetupAction reports the first-time setup family.
func IsSetupAction(action string) bool { return isSetupAction(action) }

// SetupPolicy is the setup part of the root-owned hostd installation policy,
// written by install.sh (SETUP-R-002). CLI is the installed anas binary that
// initializes the workspace as its owner; OwnerUID is the account that ran the
// installer, offered as the default owner.
type SetupPolicy struct {
	Enabled  bool   `json:"enabled"`
	OwnerUID int    `json:"owner_uid,omitempty"`
	CLI      string `json:"cli,omitempty"`
}

func (p *SetupPolicy) valid() bool {
	if p == nil {
		return true
	}
	if !p.Enabled {
		return p.OwnerUID == 0 && p.CLI == ""
	}
	return (p.OwnerUID == 0 || hostsetup.ValidOwnerUID(p.OwnerUID)) && filepath.IsAbs(p.CLI) && filepath.Clean(p.CLI) == p.CLI &&
		len(p.CLI) <= 256 && !hostsetup.UnsupportedUnitPath(p.CLI)
}

type SetupCheckParameters struct {
	Schema string `json:"schema"`
	// Path, when set, is inspected as a candidate workspace directory.
	Path string `json:"path,omitempty"`
	// OwnerUID, when set, is the account whose docker group membership is
	// checked; otherwise the installation's default owner.
	OwnerUID int `json:"owner_uid,omitempty"`
}

type SetupPackagesRequest struct {
	Schema       string `json:"schema"`
	DockerSource string `json:"docker_source"`
	Speedup      bool   `json:"chinese_speedup"`
	// OwnerUID is the account added to the docker group when it is not a
	// member; zero means the installation's default owner.
	OwnerUID int `json:"owner_uid,omitempty"`
}

type SetupWorkspaceRequest struct {
	Schema         string `json:"schema"`
	Path           string `json:"path"`
	OwnerUID       int    `json:"owner_uid"`
	WorkspaceID    string `json:"workspace_id"`
	UseNonEmpty    bool   `json:"use_nonempty"`
	AcceptNonBtrfs bool   `json:"accept_non_btrfs"`
}

// SetupBinding ties an apply to the plan the Owner confirmed: the plan
// itself and the host state it was made from.
type SetupBinding struct {
	PlanDigest  string `json:"plan_digest"`
	StateDigest string `json:"state_digest"`
}

type SetupPackagesApplyParameters struct {
	Schema  string               `json:"schema"`
	Request SetupPackagesRequest `json:"request"`
	Binding SetupBinding         `json:"binding"`
}

type SetupWorkspaceApplyParameters struct {
	Schema  string                `json:"schema"`
	Request SetupWorkspaceRequest `json:"request"`
	Binding SetupBinding          `json:"binding"`
}

func validDockerSource(source string) bool {
	return source == hostsetup.DockerSourceDistro || source == hostsetup.DockerSourceCE
}

func validSetupWorkspaceRequest(r SetupWorkspaceRequest) bool {
	return r.Schema == SetupActionSchema && hostsetup.ValidateWorkspacePath(r.Path) == nil && hostsetup.ValidOwnerUID(r.OwnerUID) &&
		runtimeWorkspaceID.MatchString(r.WorkspaceID)
}

func validSetupBinding(b SetupBinding) bool {
	return confirmationDigestPattern.MatchString(b.PlanDigest) && confirmationDigestPattern.MatchString(b.StateDigest)
}

func canonicalSetupParameters(action string, body []byte) (json.RawMessage, error) {
	switch action {
	case ActionSetupCheck:
		var p SetupCheckParameters
		if strictDecode(body, &p) != nil || p.Schema != SetupActionSchema || len(p.Path) > 1024 || !validOptionalOwner(p.OwnerUID) {
			return nil, ErrRequest
		}
		return marshalCanonical(p)
	case ActionSetupPackagesPlan:
		var p SetupPackagesRequest
		if strictDecode(body, &p) != nil || p.Schema != SetupActionSchema || !validDockerSource(p.DockerSource) || !validOptionalOwner(p.OwnerUID) {
			return nil, ErrRequest
		}
		return marshalCanonical(p)
	case ActionSetupPackages:
		var p SetupPackagesApplyParameters
		if strictDecode(body, &p) != nil || p.Schema != SetupActionSchema || p.Request.Schema != SetupActionSchema ||
			!validDockerSource(p.Request.DockerSource) || !validOptionalOwner(p.Request.OwnerUID) || !validSetupBinding(p.Binding) {
			return nil, ErrRequest
		}
		return marshalCanonical(p)
	case ActionSetupWorkspacePlan:
		var p SetupWorkspaceRequest
		if strictDecode(body, &p) != nil || !validSetupWorkspaceRequest(p) {
			return nil, ErrRequest
		}
		return marshalCanonical(p)
	case ActionSetupWorkspace:
		var p SetupWorkspaceApplyParameters
		if strictDecode(body, &p) != nil || p.Schema != SetupActionSchema || !validSetupWorkspaceRequest(p.Request) || !validSetupBinding(p.Binding) {
			return nil, ErrRequest
		}
		return marshalCanonical(p)
	}
	return nil, ErrRequest
}

func validOptionalOwner(uid int) bool { return uid == 0 || hostsetup.ValidOwnerUID(uid) }

// SetupCheckResult is what the console shows before the Owner chooses.
type SetupCheckResult struct {
	Schema    string `json:"schema"`
	Available bool   `json:"available"`
	// Reason is a stable code when setup is not available.
	Reason          string                 `json:"reason,omitempty"`
	OS              string                 `json:"os"`
	APTSupported    bool                   `json:"apt_supported"`
	Checks          []hostsetup.Check      `json:"checks"`
	Missing         []string               `json:"missing"`
	Accounts        []hostsetup.Account    `json:"accounts"`
	DefaultOwnerUID int                    `json:"default_owner_uid,omitempty"`
	Mounts          []hostsetup.Filesystem `json:"mounts"`
	Path            *hostsetup.PathReport  `json:"path,omitempty"`
	NonBtrfsLosses  []string               `json:"non_btrfs_losses"`
}

type SetupPackagesPlan struct {
	Packages     []string   `json:"packages"`
	Files        []string   `json:"files"`
	Commands     [][]string `json:"commands"`
	DockerSource string     `json:"docker_source"`
	Speedup      bool       `json:"chinese_speedup"`
	Digest       string     `json:"digest"`
	StateDigest  string     `json:"state_digest"`
}

type SetupWorkspacePlan struct {
	Path        string               `json:"path"`
	WorkspaceID string               `json:"workspace_id"`
	Owner       hostsetup.Account    `json:"owner"`
	Inspection  hostsetup.PathReport `json:"inspection"`
	CreateDir   bool                 `json:"create_directory"`
	ChangeOwner bool                 `json:"change_owner"`
	// Resume: the directory is already a workspace of this owner; only
	// registration is left (SETUP-R-012).
	Resume         bool     `json:"resume,omitempty"`
	WritePaths     []string `json:"extra_write_paths"`
	ConsoleConfig  string   `json:"console_config"`
	DropIn         string   `json:"write_paths_drop_in"`
	NonBtrfsLosses []string `json:"non_btrfs_losses"`
	Digest         string   `json:"digest"`
	StateDigest    string   `json:"state_digest"`
}

type setupPlanValue[P any, A any] struct {
	Schema     string            `json:"schema"`
	Action     string            `json:"action"`
	Plan       P                 `json:"plan"`
	Parameters A                 `json:"parameters"`
	Confirm    map[string]string `json:"action_confirmation"`
}

type SetupPackagesResult struct {
	Schema    string            `json:"schema"`
	Installed []string          `json:"installed"`
	Checks    []hostsetup.Check `json:"checks"`
}

type SetupWorkspaceResult struct {
	Schema          string   `json:"schema"`
	WorkspaceID     string   `json:"workspace_id"`
	Path            string   `json:"path"`
	OwnerUID        int      `json:"owner_uid"`
	Btrfs           bool     `json:"btrfs"`
	DataIsSubvolume bool     `json:"data_is_subvolume"`
	Registered      bool     `json:"registered"`
	WritePaths      []string `json:"extra_write_paths"`
	// RestartRequired: anasd must restart to load the workspace; the console
	// asks anasd to restart itself once this job is recorded.
	RestartRequired bool `json:"restart_required"`
}

func validConfirm(confirm map[string]string, plan, state string) bool {
	if len(confirm) != 4 || confirm["summary_digest"] != plan || confirm["state_digest"] != state {
		return false
	}
	for _, key := range []string{"parameters_digest", "state_digest", "summary_digest", "release_digest"} {
		if !confirmationDigestPattern.MatchString(confirm[key]) {
			return false
		}
	}
	return true
}

// projectSetupEvent is the output allowlist for setup actions.
func projectSetupEvent(action string, spec ActionSpec, e actionabi.Event) (actionabi.Event, error) {
	switch e.Type {
	case "progress":
		if spec.Mutating && e.Progress != nil && slices.Contains(setupPhases[action], e.Progress.Phase) &&
			e.Progress.Current == nil && e.Progress.Total == nil && e.Progress.TotalEstimated == nil && e.Progress.Unit == "" {
			return e, nil
		}
		return actionabi.Event{}, ErrRequest
	case "error":
		if e.Error != nil && e.Error.Outcome == actionabi.Failed && e.Error.Code == SetupFailedCode && slices.Contains(setupFailureMessages, e.Error.Message) {
			return e, nil
		}
		return actionabi.Event{}, ErrRequest
	}
	if e.Type != "result" || e.Result == nil || e.Result.Outcome != actionabi.Succeeded || e.Result.Changed == nil || *e.Result.Changed != spec.Mutating {
		return actionabi.Event{}, ErrRequest
	}
	var value any
	ok := false
	switch action {
	case ActionSetupCheck:
		var r SetupCheckResult
		ok = decodePublicActionValue(e.Result.Value, &r) == nil && r.Schema == SetupActionSchema
		value = r
	case ActionSetupPackagesPlan:
		var r setupPlanValue[SetupPackagesPlan, SetupPackagesApplyParameters]
		ok = decodePublicActionValue(e.Result.Value, &r) == nil && r.Schema == SetupActionSchema && r.Action == ActionSetupPackages &&
			r.Parameters.Binding == (SetupBinding{r.Plan.Digest, r.Plan.StateDigest}) && validConfirm(r.Confirm, r.Plan.Digest, r.Plan.StateDigest)
		value = r
	case ActionSetupWorkspacePlan:
		var r setupPlanValue[SetupWorkspacePlan, SetupWorkspaceApplyParameters]
		ok = decodePublicActionValue(e.Result.Value, &r) == nil && r.Schema == SetupActionSchema && r.Action == ActionSetupWorkspace &&
			r.Parameters.Binding == (SetupBinding{r.Plan.Digest, r.Plan.StateDigest}) && validConfirm(r.Confirm, r.Plan.Digest, r.Plan.StateDigest)
		value = r
	case ActionSetupPackages:
		var r SetupPackagesResult
		ok = decodePublicActionValue(e.Result.Value, &r) == nil && r.Schema == SetupActionSchema
		value = r
	case ActionSetupWorkspace:
		var r SetupWorkspaceResult
		ok = decodePublicActionValue(e.Result.Value, &r) == nil && r.Schema == SetupActionSchema && r.Registered
		value = r
	}
	if !ok {
		return actionabi.Event{}, ErrRequest
	}
	body, err := json.Marshal(value)
	if err != nil {
		return actionabi.Event{}, ErrRequest
	}
	e.Result.Value = body
	return e, nil
}

// setupFailure carries one of the fixed public messages; the cause goes to
// the job's setup log only.
type setupFailure struct {
	message string
	cause   error
}

func (f *setupFailure) Error() string { return f.message + ": " + fmt.Sprint(f.cause) }

func failSetup(message string, cause error) error {
	return &setupFailure{message: message, cause: cause}
}

type setupPolicyContextKey struct{}

// setupBackend is the host side of setup; production uses the Linux backend.
type setupBackend interface {
	Check(ctx context.Context, policy SetupPolicy, p SetupCheckParameters) (SetupCheckResult, error)
	PlanPackages(ctx context.Context, policy SetupPolicy, r SetupPackagesRequest) (SetupPackagesPlan, error)
	InstallPackages(ctx context.Context, policy SetupPolicy, r SetupPackagesRequest, b SetupBinding, log setupLog) (SetupPackagesResult, error)
	PlanWorkspace(ctx context.Context, policy SetupPolicy, r SetupWorkspaceRequest) (SetupWorkspacePlan, error)
	CreateWorkspace(ctx context.Context, policy SetupPolicy, r SetupWorkspaceRequest, b SetupBinding, log setupLog) (SetupWorkspaceResult, error)
}

// setupLog receives command output and step changes for one job.
type setupLog interface {
	Write([]byte) (int, error)
	Phase(string) error
}

var newSetupBackend = func() setupBackend { return localSetupBackend{} }

func executeSetup(ctx context.Context, call *Invocation, journal AuditJournal, release ReleaseIdentity, progress func(actionabi.Event) error) (actionabi.Event, error) {
	if ctx == nil || call == nil || !call.peer.verified || journal == nil || !isSetupAction(call.request.Action) || !call.used.CompareAndSwap(false, true) {
		return actionabi.Event{}, ErrUnavailable
	}
	spec, _ := LookupAction(call.request.Action)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(spec.Timeout)*time.Second)
	defer cancel()
	policy, _ := ctx.Value(setupPolicyContextKey{}).(SetupPolicy)
	auditEvent := func(kind, outcome string) audit.Event {
		return audit.Event{Type: kind, Actor: fmt.Sprintf("uid:%d", call.peer.uid), Outcome: outcome, Details: map[string]any{
			"action": call.request.Action, "job_id": call.request.JobID, "invocation_id": call.request.InvocationID,
			"peer_uid": call.peer.uid, "peer_gid": call.peer.gid, "peer_pid": call.peer.pid,
			"parameters_digest": consolejobs.DigestRequest(call.request.Parameters)}}
	}
	if _, err := journal.AppendContext(ctx, auditEvent("host_action_started", "")); err != nil {
		return actionabi.Event{}, ErrAudit
	}
	log := openSetupLog(call.request.JobID, func(phase string) error {
		return progress(actionabi.Event{ABI: actionabi.Version, JobID: call.request.JobID, InvocationID: call.request.InvocationID,
			Type: "progress", Progress: &actionabi.Progress{Phase: phase}})
	})
	defer log.Close()
	value, runErr := runSetup(ctx, newSetupBackend(), call, journal, policy, release, log)
	if runErr == nil {
		runErr = ctx.Err()
	}
	event := actionabi.Event{ABI: actionabi.Version, JobID: call.request.JobID, InvocationID: call.request.InvocationID}
	if runErr == nil {
		body, err := json.Marshal(value)
		if err == nil {
			changed := spec.Mutating
			event.Type, event.Result = "result", &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &changed, Value: body}
		} else {
			runErr = err
		}
	}
	if runErr != nil {
		message := SetupCheckFailed
		if spec.Mutating {
			message = SetupInstallFailed
			if call.request.Action == ActionSetupWorkspace {
				message = SetupDirectoryFailed
			}
		}
		if f, ok := runErr.(*setupFailure); ok {
			message = f.message
		}
		fmt.Fprintf(log, "\nerror: %v\n", runErr)
		event.Type, event.Error = "error", &actionabi.Failure{Outcome: actionabi.Failed, Code: SetupFailedCode, Message: message}
	}
	outcome := actionabi.Succeeded
	if event.Error != nil {
		outcome = event.Error.Outcome
	}
	finish, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if _, err := journal.AppendContext(finish, auditEvent("host_action_completed", string(outcome))); err != nil {
		event.Type, event.Result = "error", nil
		event.Error = &actionabi.Failure{Outcome: actionabi.Unknown, Code: "host_audit_unconfirmed", Message: "Host action audit completion could not be confirmed"}
		return event, ErrAudit
	}
	return event, nil
}

func runSetup(ctx context.Context, backend setupBackend, call *Invocation, journal AuditJournal, policy SetupPolicy, release ReleaseIdentity, log setupLog) (any, error) {
	action, body := call.request.Action, call.request.Parameters
	if !policy.Enabled {
		return nil, failSetup(SetupUnavailable, fmt.Errorf("web setup is switched off in the hostd installation policy"))
	}
	switch action {
	case ActionSetupCheck:
		var p SetupCheckParameters
		if json.Unmarshal(body, &p) != nil {
			return nil, ErrRequest
		}
		return backend.Check(ctx, policy, p)
	case ActionSetupPackagesPlan:
		var r SetupPackagesRequest
		if json.Unmarshal(body, &r) != nil {
			return nil, ErrRequest
		}
		plan, err := backend.PlanPackages(ctx, policy, r)
		if err != nil {
			return nil, err
		}
		params := SetupPackagesApplyParameters{Schema: SetupActionSchema, Request: r, Binding: SetupBinding{plan.Digest, plan.StateDigest}}
		return setupPlanResult(ActionSetupPackages, plan, params, plan.Digest, plan.StateDigest, release)
	case ActionSetupWorkspacePlan:
		var r SetupWorkspaceRequest
		if json.Unmarshal(body, &r) != nil {
			return nil, ErrRequest
		}
		plan, err := backend.PlanWorkspace(ctx, policy, r)
		if err != nil {
			return nil, err
		}
		params := SetupWorkspaceApplyParameters{Schema: SetupActionSchema, Request: r, Binding: SetupBinding{plan.Digest, plan.StateDigest}}
		return setupPlanResult(ActionSetupWorkspace, plan, params, plan.Digest, plan.StateDigest, release)
	case ActionSetupPackages:
		var p SetupPackagesApplyParameters
		digest, err := decodeSetupApply(action, body, &p)
		if err != nil {
			return nil, err
		}
		if err := claimSetupApproval(ctx, journal, digest, call, release, p, p.Binding); err != nil {
			return nil, err
		}
		return backend.InstallPackages(ctx, policy, p.Request, p.Binding, log)
	case ActionSetupWorkspace:
		var p SetupWorkspaceApplyParameters
		digest, err := decodeSetupApply(action, body, &p)
		if err != nil {
			return nil, err
		}
		if err := claimSetupApproval(ctx, journal, digest, call, release, p, p.Binding); err != nil {
			return nil, err
		}
		return backend.CreateWorkspace(ctx, policy, p.Request, p.Binding, log)
	}
	return nil, ErrRequest
}

func setupPlanResult[P any, A any](apply string, plan P, params A, digest, state string, release ReleaseIdentity) (any, error) {
	body, err := marshalCanonical(params)
	if err != nil {
		return nil, err
	}
	_, frozen, err := FrozenRequest(apply, release, body)
	if err != nil {
		return nil, err
	}
	return setupPlanValue[P, A]{Schema: SetupActionSchema, Action: apply, Plan: plan, Parameters: params, Confirm: map[string]string{
		"parameters_digest": consolejobsDigest(frozen), "state_digest": state, "summary_digest": digest,
		"release_digest": consolejobsDigest([]byte(release.Version + "/" + release.Commit)),
	}}, nil
}

// decodeSetupApply separates the confirmation fields anasd added from the
// public apply parameters and returns the binding digest to claim.
func decodeSetupApply(action string, body json.RawMessage, out any) (string, error) {
	var raw map[string]json.RawMessage
	if strictDecode(body, &raw) != nil {
		return "", ErrRequest
	}
	var digest string
	if json.Unmarshal(raw[consolejobs.ActionConfirmationBindingDigestRequestKey], &digest) != nil || !confirmationDigestPattern.MatchString(digest) {
		return "", ErrRequest
	}
	for key := range reservedConfirmationFields {
		delete(raw, key)
	}
	public, err := json.Marshal(raw)
	if err != nil {
		return "", ErrRequest
	}
	canonical, err := CanonicalParameters(action, public)
	if err != nil || json.Unmarshal(canonical, out) != nil {
		return "", ErrRequest
	}
	return digest, nil
}

func claimSetupApproval(ctx context.Context, journal AuditJournal, digest string, call *Invocation, release ReleaseIdentity, params any, binding SetupBinding) error {
	store, err := openConfirmationLedger(ctx, journal)
	if err != nil {
		return ErrDenied
	}
	receipt, claimErr := store.Claim(ctx, hostconfirmation.ClaimRequest{BindingDigest: digest, ApplyJobID: call.request.JobID, InvocationID: call.request.InvocationID})
	closeErr := store.Close()
	if claimErr != nil || closeErr != nil {
		return ErrDenied
	}
	if receipt.Action != call.request.Action || receipt.ApplyJobID != call.request.JobID || receipt.InvocationID != call.request.InvocationID ||
		receipt.SummaryDigest != binding.PlanDigest || receipt.StateDigest != binding.StateDigest ||
		receipt.ReleaseDigest != consolejobsDigest([]byte(release.Version+"/"+release.Commit)) {
		return ErrDenied
	}
	public, err := marshalCanonical(params)
	if err != nil {
		return ErrDenied
	}
	_, frozen, err := FrozenRequest(call.request.Action, release, public)
	if err != nil || consolejobsDigest(frozen) != receipt.ParametersDigest {
		return ErrDenied
	}
	return nil
}

// SetupDigest hashes a canonical JSON value; plans and host states are
// compared by it.
func SetupDigest(value any) string {
	body, _ := json.Marshal(value)
	return consolejobsDigest(body)
}
