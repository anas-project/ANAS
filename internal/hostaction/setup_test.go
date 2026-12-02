package hostaction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostconfirmation"
	"github.com/anas-project/ANAS/internal/hostsetup"
)

func TestInstallationPolicySetupSwitch(t *testing.T) {
	release := installedRelease()
	for name, tc := range map[string]struct {
		policy installationPolicy
		ok     bool
	}{
		"absent":             {installationPolicy{Schema: installationSchema, Release: release}, true},
		"enabled":            {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{Enabled: true, OwnerUID: 1000, CLI: "/usr/local/bin/anas"}}, true},
		"enabled, no owner":  {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{Enabled: true, CLI: "/usr/local/bin/anas"}}, true},
		"disabled":           {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{}}, true},
		"enabled, no cli":    {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{Enabled: true}}, false},
		"relative cli":       {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{Enabled: true, CLI: "anas"}}, false},
		"root owner":         {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{Enabled: true, OwnerUID: 999, CLI: "/usr/local/bin/anas"}}, false},
		"disabled but owner": {installationPolicy{Schema: installationSchema, Release: release, Setup: &SetupPolicy{OwnerUID: 1000}}, false},
		// A non-root daemon cannot run setup at all.
		"runtime peer": {installationPolicy{Schema: runtimeInstallationSchema, Release: release, RuntimePeer: &RuntimePeerIdentity{UID: 10, GID: 10}, Setup: &SetupPolicy{}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			body, _ := json.Marshal(tc.policy)
			policy, err := decodeInstallation(body, release)
			if (err == nil) != tc.ok {
				t.Fatalf("decode %s = %v", body, err)
			}
			if err == nil && tc.policy.Setup != nil && policy.setup() != *tc.policy.Setup {
				t.Fatalf("setup = %+v", policy.setup())
			}
		})
	}
}

func TestSetupParametersAreStrict(t *testing.T) {
	valid := map[string]string{
		ActionSetupCheck:         `{"schema":"anas.host-action.setup/v1","path":"/srv/anas"}`,
		ActionSetupPackagesPlan:  `{"schema":"anas.host-action.setup/v1","docker_source":"docker-ce","chinese_speedup":true}`,
		ActionSetupWorkspacePlan: `{"schema":"anas.host-action.setup/v1","path":"/data","owner_uid":1000,"workspace_id":"data","use_nonempty":false,"accept_non_btrfs":true}`,
	}
	for action, body := range valid {
		if _, err := CanonicalParameters(action, []byte(body)); err != nil {
			t.Fatalf("%s rejected: %v", action, err)
		}
	}
	for action, body := range map[string]string{
		ActionSetupCheck + " unknown":      `{"schema":"anas.host-action.setup/v1","command":"id"}`,
		ActionSetupPackagesPlan + " repo":  `{"schema":"anas.host-action.setup/v1","docker_source":"https://evil.example","chinese_speedup":false}`,
		ActionSetupWorkspacePlan + " etc":  `{"schema":"anas.host-action.setup/v1","path":"/etc/anas","owner_uid":1000,"workspace_id":"x","use_nonempty":false,"accept_non_btrfs":false}`,
		ActionSetupWorkspacePlan + " root": `{"schema":"anas.host-action.setup/v1","path":"/srv/anas","owner_uid":0,"workspace_id":"x","use_nonempty":false,"accept_non_btrfs":false}`,
		ActionSetupWorkspacePlan + " id":   `{"schema":"anas.host-action.setup/v1","path":"/srv/anas","owner_uid":1000,"workspace_id":"host:setup","use_nonempty":false,"accept_non_btrfs":false}`,
	} {
		name, _, _ := strings.Cut(action, " ")
		if _, err := CanonicalParameters(name, []byte(body)); err == nil {
			t.Fatalf("%s accepted %s", action, body)
		}
	}
}

type fakeSetupBackend struct {
	created  int
	packages int
}

func (f *fakeSetupBackend) Check(context.Context, SetupPolicy, SetupCheckParameters) (SetupCheckResult, error) {
	return SetupCheckResult{Schema: SetupActionSchema, Available: true, Checks: []hostsetup.Check{{ID: "platform", Level: "ok", Summary: "Debian"}},
		Missing: []string{}, Accounts: []hostsetup.Account{}, Mounts: []hostsetup.Filesystem{}, NonBtrfsLosses: hostsetup.NonBtrfsLosses}, nil
}

func (f *fakeSetupBackend) PlanPackages(context.Context, SetupPolicy, SetupPackagesRequest) (SetupPackagesPlan, error) {
	return SetupPackagesPlan{}, ErrUnavailable
}

func (f *fakeSetupBackend) InstallPackages(context.Context, SetupPolicy, SetupPackagesRequest, SetupBinding, setupLog) (SetupPackagesResult, error) {
	f.packages++
	return SetupPackagesResult{}, ErrUnavailable
}

func (f *fakeSetupBackend) PlanWorkspace(_ context.Context, _ SetupPolicy, r SetupWorkspaceRequest) (SetupWorkspacePlan, error) {
	return SetupWorkspacePlan{Path: r.Path, WorkspaceID: r.WorkspaceID, Owner: hostsetup.Account{UID: 1000, GID: 1000, Name: "nan", Home: "/home/nan"},
		Inspection: hostsetup.PathReport{Path: r.Path, Existing: "/srv", Filesystem: "btrfs", Btrfs: true}, CreateDir: true,
		WritePaths: []string{}, NonBtrfsLosses: []string{}, Digest: strings.Repeat("1", 64), StateDigest: strings.Repeat("2", 64)}, nil
}

func (f *fakeSetupBackend) CreateWorkspace(_ context.Context, _ SetupPolicy, r SetupWorkspaceRequest, b SetupBinding, log setupLog) (SetupWorkspaceResult, error) {
	if err := log.Phase("create-directory"); err != nil {
		return SetupWorkspaceResult{}, err
	}
	f.created++
	return SetupWorkspaceResult{Schema: SetupActionSchema, WorkspaceID: r.WorkspaceID, Path: r.Path, OwnerUID: 1000, Btrfs: true, DataIsSubvolume: true,
		Registered: true, WritePaths: []string{}, RestartRequired: true}, nil
}

func setupCall(t *testing.T, job, action string, parameters []byte) *Invocation {
	t.Helper()
	canonical, err := CanonicalWireParameters(action, parameters)
	if err != nil {
		t.Fatal(err)
	}
	call, err := prepare(actionabi.Request{ABI: actionabi.Version, JobID: job, InvocationID: "call-" + job, Action: action, Parameters: canonical}, Peer{pid: 123, verified: true})
	if err != nil {
		t.Fatal(err)
	}
	return call
}

func TestSetupPlanConfirmApplyRunsOnlyTheConfirmedPlan(t *testing.T) {
	backend := &fakeSetupBackend{}
	oldBackend, oldLedger := newSetupBackend, openConfirmationLedger
	t.Cleanup(func() { newSetupBackend, openConfirmationLedger = oldBackend, oldLedger })
	newSetupBackend = func() setupBackend { return backend }
	release := installedRelease()
	ctx := context.WithValue(context.Background(), setupPolicyContextKey{}, SetupPolicy{Enabled: true, CLI: "/usr/local/bin/anas"})
	var phases []string
	progress := func(e actionabi.Event) error { phases = append(phases, e.Progress.Phase); return nil }

	request := `{"schema":"anas.host-action.setup/v1","path":"/srv/anas","owner_uid":1000,"workspace_id":"anas","use_nonempty":false,"accept_non_btrfs":false}`
	planEvent, err := executeSetup(ctx, setupCall(t, "plan-1", ActionSetupWorkspacePlan, []byte(request)), &memoryAudit{}, release, progress)
	if err != nil || planEvent.Result == nil {
		t.Fatal(planEvent, err)
	}
	public, err := ProjectActionEvent(ActionSetupWorkspacePlan, planEvent)
	if err != nil {
		t.Fatalf("plan result is not projectable: %v\n%s", err, planEvent.Result.Value)
	}
	var plan setupPlanValue[SetupWorkspacePlan, SetupWorkspaceApplyParameters]
	if json.Unmarshal(public.Result.Value, &plan) != nil || plan.Action != ActionSetupWorkspace || plan.Parameters.Binding.PlanDigest != plan.Plan.Digest {
		t.Fatalf("plan = %s", public.Result.Value)
	}

	// anasd adds the confirmation fields to the plan's own parameters.
	publicParams, _ := json.Marshal(plan.Parameters)
	var wire map[string]any
	_ = json.Unmarshal(publicParams, &wire)
	bindingDigest := strings.Repeat("b", 64)
	wire[consolejobs.ActionConfirmationBindingDigestRequestKey] = bindingDigest
	for _, key := range []string{consolejobs.ActionConfirmationParametersDigestRequestKey, consolejobs.ActionConfirmationStateDigestRequestKey,
		consolejobs.ActionConfirmationSummaryDigestRequestKey, consolejobs.ActionConfirmationReleaseDigestRequestKey} {
		wire[key] = strings.Repeat("c", 64)
	}
	for _, key := range []string{consolejobs.ConfirmationPlanJobRequestKey, consolejobs.ConfirmationActionRequestKey, consolejobs.ActionConfirmationPlanInvocationRequestKey} {
		wire[key] = "plan-1"
	}
	body, _ := json.Marshal(wire)
	receipt := hostconfirmation.ClaimReceipt{BindingDigest: bindingDigest, Action: ActionSetupWorkspace, ParametersDigest: plan.Confirm["parameters_digest"],
		StateDigest: plan.Plan.StateDigest, SummaryDigest: plan.Plan.Digest, ReleaseDigest: plan.Confirm["release_digest"], ApplyJobID: "apply-1", InvocationID: "call-apply-1"}
	openConfirmationLedger = func(context.Context, AuditJournal) (ConfirmationClaimer, error) {
		return &claimLedgerFixture{receipt: receipt}, nil
	}
	applyEvent, err := executeSetup(ctx, setupCall(t, "apply-1", ActionSetupWorkspace, body), &memoryAudit{}, release, progress)
	if err != nil || applyEvent.Result == nil || backend.created != 1 {
		t.Fatalf("apply = %+v, %v, created %d", applyEvent, err, backend.created)
	}
	if _, err := ProjectActionEvent(ActionSetupWorkspace, applyEvent); err != nil {
		t.Fatalf("apply result is not projectable: %v", err)
	}
	if strings.Join(phases, ",") != "create-directory" {
		t.Fatalf("phases = %v", phases)
	}

	// A receipt for another plan never runs.
	receipt.SummaryDigest = strings.Repeat("9", 64)
	openConfirmationLedger = func(context.Context, AuditJournal) (ConfirmationClaimer, error) {
		return &claimLedgerFixture{receipt: receipt}, nil
	}
	denied, _ := executeSetup(ctx, setupCall(t, "apply-2", ActionSetupWorkspace, body), &memoryAudit{}, release, progress)
	if denied.Error == nil || backend.created != 1 {
		t.Fatalf("drifted receipt ran: %+v", denied)
	}
	if _, err := ProjectActionEvent(ActionSetupWorkspace, denied); err != nil {
		t.Fatalf("setup failure is not projectable: %v", err)
	}
}

func TestSetupRefusesWhenSwitchedOff(t *testing.T) {
	backend := &fakeSetupBackend{}
	old := newSetupBackend
	t.Cleanup(func() { newSetupBackend = old })
	newSetupBackend = func() setupBackend { return backend }
	event, err := executeSetup(context.Background(), setupCall(t, "check-1", ActionSetupCheck, []byte(`{"schema":"anas.host-action.setup/v1"}`)),
		&memoryAudit{}, installedRelease(), func(actionabi.Event) error { return nil })
	if err != nil || event.Error == nil || event.Error.Code != SetupFailedCode || event.Error.Message != SetupUnavailable {
		t.Fatalf("switched-off setup = %+v, %v", event, err)
	}
}

func TestSetupProjectionAllowsOnlyFixedMessagesAndPhases(t *testing.T) {
	spec, _ := LookupAction(ActionSetupPackages)
	for _, e := range []actionabi.Event{
		{ABI: actionabi.Version, JobID: "j", InvocationID: "i", Type: "error", Error: &actionabi.Failure{Outcome: actionabi.Failed, Code: SetupFailedCode, Message: "apt: /root/secret"}},
		{ABI: actionabi.Version, JobID: "j", InvocationID: "i", Type: "progress", Progress: &actionabi.Progress{Phase: "rm -rf"}},
	} {
		if _, err := projectSetupEvent(ActionSetupPackages, spec, e); !errors.Is(err, ErrRequest) {
			t.Fatalf("projected %+v", e)
		}
	}
	ok := actionabi.Event{ABI: actionabi.Version, JobID: "j", InvocationID: "i", Type: "progress", Progress: &actionabi.Progress{Phase: "apt-install"}}
	if _, err := projectSetupEvent(ActionSetupPackages, spec, ok); err != nil {
		t.Fatal(err)
	}
}

// Setup plans are confirmed like every host action, so the reserved scope
// and a bootstrap actor must form a valid confirmation binding.
func TestSetupScopeFormsAConfirmationBinding(t *testing.T) {
	binding := actionabi.ConfirmationBinding{ABI: actionabi.Version, PlanJobID: "job-1", PlanInvocationID: "call-1", Action: ActionSetupWorkspace,
		WorkspaceID: SetupWorkspaceID, Actor: "bootstrap:tx-1", ParametersDigest: strings.Repeat("a", 64), StateDigest: strings.Repeat("b", 64),
		SummaryDigest: strings.Repeat("c", 64), ReleaseDigest: strings.Repeat("d", 64), PlannedAt: time.Now().UTC()}
	if err := binding.Validate(); err != nil {
		t.Fatal(err)
	}
}
