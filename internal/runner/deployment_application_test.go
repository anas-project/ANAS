package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/modulestore"
)

func TestCLIApplyCannotReplayActiveFrozenDeployment(t *testing.T) {
	workspace := newWorkspace(t)
	base, id := stateDir(workspace), "dep-active"
	writeLifecycleDeploymentFixture(t, workspace, id)
	if err := saveDeploymentState(base, deploymentState{ID: id, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: id, RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	before, err := loadActiveState(base)
	if err != nil {
		t.Fatal(err)
	}
	service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil)
	_, err = service.Apply(context.Background(), application.ApplyRequest{DeploymentID: id, Confirmed: true, NoSnapshot: true})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "deployment_not_ready")
	after, err := loadActiveState(base)
	if err != nil {
		t.Fatal(err)
	}
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)
	state, err := loadDeploymentState(base, id)
	if err != nil || state.Status != "active" || !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatal("rejected active deployment replay changed its lifecycle state", err)
	}
}

func TestCLIApplyFailedCandidateRequiresExactMaintenanceIntentAndRecoveryPoint(t *testing.T) {
	for _, mode := range []string{"no-intent", "other-target", "missing-recovery"} {
		t.Run(mode, func(t *testing.T) {
			workspace := newWorkspace(t)
			base, before, candidate := stateDir(workspace), "dep-before", "dep-candidate"
			if err := saveDeploymentState(base, deploymentState{ID: before, Status: "active"}); err != nil {
				t.Fatal(err)
			}
			active := &activeDeploymentState{ActiveDeployment: before, RuntimeStatus: "stopped"}
			if err := saveActiveState(base, active); err != nil {
				t.Fatal(err)
			}
			if mode != "no-intent" {
				target := candidate
				if mode == "other-target" {
					target = "dep-other"
				}
				if err := recordPostgresMaintenanceIntent(base, active, target); err != nil {
					t.Fatal(err)
				}
			}
			if err := saveDeploymentState(base, deploymentState{ID: candidate, Status: "failed"}); err != nil {
				t.Fatal(err)
			}
			_, err := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil).Apply(context.Background(), application.ApplyRequest{DeploymentID: candidate, Confirmed: true})
			code := "deployment_not_ready"
			if mode == "missing-recovery" {
				code = "postgres_recovery_point_required"
			}
			assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, code)
		})
	}
}

func TestCLIApplyRetriesFailedFrozenMaintenanceCandidateAfterHookFailure(t *testing.T) {
	prepareApplyStorage(t)
	fakeBtrfs(t)
	fakeRecoveryImageCommands(t, "sha256:"+strings.Repeat("b", 64))
	workspace, before := newSnapshotWorkspace(t)
	base, candidate := stateDir(workspace), "dep-candidate"
	artifact := deploymentArtifactDir(base, before)
	moduleDir := filepath.Join(artifact, "modules", "core")
	manifest, err := loadDeploymentManifest(artifact)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Modules["core"] = deploymentModule{Name: "core", Version: "18.4.0", Revision: 4, RuntimeType: "compose", ComposeFile: "docker-compose.yml", RenderDigest: "before", Providers: []ContractProvider{{Name: "relational_database", Interface: "postgres"}}, Hook: HookConfig{Command: []string{"sh", "hook.sh"}, Phases: []string{"after_start"}}}
	for file, body := range map[string]string{
		".env":               "CONTAINER_PREFIX=anas_test_\n",
		"docker-compose.yml": "services:\n  service:\n    image: fixture-image\n",
		"hook.sh":            "#!/bin/sh\ninput=$(cat)\ncase \"$input\" in *'\"ANAS_POSTGRES_EXTENSION_MAINTENANCE\":\"true\"'*) ;; *) exit 31 ;; esac\nif [ -f fail-maintenance ]; then exit 37; fi\nprintf '{}'\n",
	} {
		if err := os.WriteFile(filepath.Join(moduleDir, file), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeYAMLAtomic(filepath.Join(artifact, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	inventory, err := prepareSnapshotImageInventory(artifact, fakeRecoveryCompose(t), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindAuto, reason: snapshotReasonPreApply, from: before, to: candidate, imageInventory: inventory}); err != nil {
		t.Fatal(err)
	}
	candidateRoot := deploymentArtifactDir(base, candidate)
	if _, err := copyDeploymentTree(artifact, candidateRoot); err != nil {
		t.Fatal(err)
	}
	manifest.ID = candidate
	module := manifest.Modules["core"]
	module.RenderDigest = "after"
	manifest.Modules["core"] = module
	if err := writeYAMLAtomic(filepath.Join(candidateRoot, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveDeploymentState(base, deploymentState{ID: candidate, Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	active, err := loadActiveState(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := recordPostgresMaintenanceIntent(base, active, candidate); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\ncase \"$*\" in *'config --services'*) printf 'service\\n';; esac\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	failure := filepath.Join(candidateRoot, "modules", "core", "fail-maintenance")
	if err := os.WriteFile(failure, []byte("injected"), 0600); err != nil {
		t.Fatal(err)
	}
	service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil)
	request := application.ApplyRequest{DeploymentID: candidate, Confirmed: true}
	_, err = service.Apply(context.Background(), request)
	assertDeploymentApplicationCode(t, err, application.ErrorKindInternal, "start_failed")
	state, err := loadDeploymentState(base, candidate)
	if err != nil || state.Status != "failed" {
		t.Fatal("hook failure did not preserve the retry candidate", state, err)
	}
	if pending, err := postgresMaintenancePending(base, before); err != nil || pending != candidate {
		t.Fatal("maintenance uncertainty was lost after failure", pending, err)
	}
	if err := os.Remove(failure); err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), request)
	if err != nil || result.DeploymentID != candidate {
		t.Fatal("public apply could not retry the qualified frozen candidate", result, err)
	}
	active, err = loadActiveState(base)
	if err != nil || active.ActiveDeployment != candidate || active.RuntimeStatus != "running" {
		t.Fatal("maintenance retry did not commit the candidate", active, err)
	}
	state, err = loadDeploymentState(base, before)
	if err != nil || state.Status != "previous" || state.Failure != "" || len(state.FailureDetail) != 0 {
		t.Fatal("completed maintenance left its intent on the previous deployment", state, err)
	}
}

func TestWorkspaceLifecyclePreviewExpandsFrozenDependenciesAndRejectsDrift(t *testing.T) {
	workspace := newWorkspace(t)
	bin := t.TempDir()
	docker := filepath.Join(bin, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeLifecycleDeploymentFixture(t, workspace, "dep-one")
	if err := saveActiveState(stateDir(workspace), &activeDeploymentState{ActiveDeployment: "dep-one", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	service := NewWorkspaceDeploymentService(workspace)
	preview, err := service.PreviewLifecycle(context.Background(), application.LifecyclePreviewRequest{
		Action: application.LifecycleRestart, Modules: []string{"db"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(preview.AffectedModules, ",") != "db,app" || preview.Digest == "" {
		t.Fatalf("expanded lifecycle preview = %#v", preview)
	}
	_, err = service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{
		Action: application.LifecycleRestart, Modules: []string{"db"}, Confirmed: true,
		ExpectedDeploymentID: preview.DeploymentID, ExpectedDigest: preview.Digest, ExpectedModules: []string{"db"},
	})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "lifecycle_preview_changed")

	writeLifecycleDeploymentFixture(t, workspace, "dep-two")
	if err := saveActiveState(stateDir(workspace), &activeDeploymentState{ActiveDeployment: "dep-two", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	_, err = service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{
		Action: application.LifecycleRestart, Modules: []string{"db"}, Confirmed: true,
		ExpectedDeploymentID: preview.DeploymentID, ExpectedDigest: preview.Digest, ExpectedModules: preview.AffectedModules,
	})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "lifecycle_preview_changed")
}

func writeLifecycleDeploymentFixture(t *testing.T, workspace, id string) {
	t.Helper()
	root := filepath.Join(stateDir(workspace), "deployments", id)
	for _, module := range []string{"db", "app"} {
		if err := os.MkdirAll(filepath.Join(root, "modules", module), 0700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := &deploymentManifest{
		APIVersion: deploymentAPIVersion, ID: id, ModuleOrder: []string{"db", "app"},
		Modules: map[string]deploymentModule{
			"db":  {Name: "db", RuntimeType: "builtin"},
			"app": {Name: "app", RuntimeType: "builtin", Dependencies: []string{"db"}},
		},
	}
	if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceDeploymentPlanUsesPersistedViewAndOpaqueValidatorDigest(t *testing.T) {
	workspace := newWorkspace(t)
	seedDeploymentPlanModuleView(t, workspace)
	service := NewWorkspaceDeploymentPlanService(workspace)

	// Daemon planning must not inherit the CLI discovery escape hatch.
	t.Setenv("ANAS_MODULE_ROOT", filepath.Join(t.TempDir(), "attacker-controlled"))
	first, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Digest == "" || first.Digest != second.Digest {
		t.Fatalf("stable plan digests = %q and %q", first.Digest, second.Digest)
	}
	if !validManagedConfigValidator(first.ConfigValidator) {
		t.Fatalf("config validator = %q", first.ConfigValidator)
	}
	managed, err := readManagedConfigSnapshot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	state := managed.state
	if first.ConfigValidator != state.Validator {
		t.Fatalf("plan validator = %q, state validator = %q", first.ConfigValidator, state.Validator)
	}
	if first.Digest == state.ContentDigest || strings.Contains(first.Digest, state.ContentDigest) {
		t.Fatal("plan digest exposed or reused the internal config content digest")
	}
	body, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), first.ConfigPath) || strings.Contains(string(body), first.ModuleRoot) {
		t.Fatalf("application JSON exposed host paths: %s", body)
	}

	if err := writeManagedConfigState(workspace, "test-validator-rotation"); err != nil {
		t.Fatal(err)
	}
	rotated, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if rotated.ConfigValidator == first.ConfigValidator || rotated.Digest == first.Digest {
		t.Fatalf("validator rotation did not invalidate plan: before=%q/%q after=%q/%q",
			first.ConfigValidator, first.Digest, rotated.ConfigValidator, rotated.Digest)
	}
}

func TestWorkspaceDeploymentPlanLockWaitIsCancelable(t *testing.T) {
	workspace := newWorkspace(t)
	seedDeploymentPlanModuleView(t, workspace)
	unlock, err := acquireRuntimeLock(stateDir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = NewWorkspaceDeploymentPlanService(workspace).Plan(ctx, application.PlanRequest{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("plan lock wait error = %v, want deadline exceeded", err)
	}
	appErr, ok := application.ErrorOf(err)
	if !ok || appErr.Code != "runtime_lock_unavailable" {
		t.Fatalf("plan lock error = %#v, want runtime_lock_unavailable", appErr)
	}
}

func TestDeploymentPlanCLIRenderingPreservesExistingProjection(t *testing.T) {
	provider := "samba_dc"
	result := application.PlanResult{
		ConfigValidator: "cfgv-not-for-cli",
		Digest:          "plan-digest-not-for-cli",
		ConfigPath:      "/workspace/config.yml",
		ModuleRoot:      "/modules",
		Modules:         []string{"samba_dc", "lego", "ddns_go"},
		IAM: application.PlanIAM{Provider: &provider, Consumers: []application.PlanIAMConsumer{
			{Module: "app", Interface: "oidc"},
		}},
		ModulePlans: map[string]map[string]string{
			"zeta": {"zone": "zeta.test", "mode": "auto"},
		},
		CapabilityBindings: map[string]map[string]string{"app": {"iam": "samba_dc"}},
		DNSPlatforms:       map[string]string{"lego": "cloudflare", "ddns_go": "cloudflare"},
		DNSCredentialCompatibility: []application.PlanDNSCredentialCompatibility{
			{Left: "ddns_go", Right: "lego", Platform: "cloudflare", Compatibility: "shared"},
		},
		DynamicDNS:       application.PlanDynamicDNS{Provider: &provider, SelfManaged: []string{"ddns_go"}, Automatic: true},
		ModuleLifecycles: []application.PlanModuleLifecycle{{Module: "lego", Status: "developing"}},
	}
	wantText := "samba_dc\nlego\nddns_go\n" +
		"\niam provider: samba_dc\n  app -> samba_dc/oidc\n" +
		"\ndns platforms:\n  ddns_go -> cloudflare\n  lego -> cloudflare\n  ddns_go/lego credentials: shared\n" +
		"\ndynamic dns: samba_dc (auto)\n  ddns_go runs with its own configuration\n" +
		"module lifecycle: lego=developing (not release quality)\n" +
		"module plan: zeta mode=auto zone=zeta.test\n"
	if got := planResultCLIText(result); got != wantText {
		t.Fatalf("plan CLI text = %q, want %q", got, wantText)
	}
	body, err := json.Marshal(planResultCLIMap(result))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"config_validator", "plan-digest-not-for-cli", "dns_credential_compatibility", "module_lifecycles", "automatic"} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("legacy CLI JSON gained %q: %s", forbidden, body)
		}
	}
}

func TestDeploymentApplicationErrorPreservesRunnerDetailForSafeAdapterProjection(t *testing.T) {
	err := deploymentApplicationErrorFromCLI(&CLIError{
		Code: "guarded_changes", Message: "guarded", Exit: exitPrecondition,
		Detail: map[string]any{"blocked": []string{"global.base_domain (immutable; migrate-service-domain)"}},
	})
	applicationError, ok := application.ErrorOf(err)
	if !ok {
		t.Fatalf("application error = %T", err)
	}
	blocked, ok := applicationError.Detail["blocked"].([]string)
	if !ok || len(blocked) != 1 || blocked[0] != "global.base_domain (immutable; migrate-service-domain)" {
		t.Fatalf("application error detail = %#v", applicationError.Detail)
	}
}

func TestWorkspaceDeploymentApplyRequiresConfirmationAndRejectsPlanDriftBeforeMaterializing(t *testing.T) {
	workspace := newWorkspace(t)
	seedDeploymentPlanModuleView(t, workspace)
	service := NewWorkspaceDeploymentService(workspace)
	plan, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Apply(context.Background(), application.ApplyRequest{
		ExpectedConfigValidator: plan.ConfigValidator,
		ExpectedPlanDigest:      plan.Digest,
	})
	assertDeploymentApplicationCode(t, err, application.ErrorKindPreconditionRequired, "confirmation_required")

	if err := writeManagedConfigState(workspace, "apply-drift-test"); err != nil {
		t.Fatal(err)
	}
	_, err = service.Apply(context.Background(), application.ApplyRequest{
		ExpectedConfigValidator: plan.ConfigValidator,
		ExpectedPlanDigest:      plan.Digest,
		Confirmed:               true,
	})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "plan_changed")
	if entries, readErr := filepath.Glob(filepath.Join(stateDir(workspace), "deployments", "*")); readErr != nil {
		t.Fatal(readErr)
	} else if len(entries) != 0 {
		t.Fatalf("plan drift materialized deployments: %v", entries)
	}
}

func TestWorkspaceDeploymentApplyRejectsNetworkNamespaceBeforeMaterializing(t *testing.T) {
	workspace := newWorkspace(t)
	seedDeploymentPlanModuleView(t, workspace)
	if err := config.SetString(workspaceConfigPath(workspace), []string{"env", "NETWORK_NAMESPACE_PATH"}, "/run/netns/anas-test"); err != nil {
		t.Fatal(err)
	}
	if err := writeManagedConfigState(workspace, "network-namespace-test"); err != nil {
		t.Fatal(err)
	}
	service := NewWorkspaceDeploymentService(workspace)
	plan, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Apply(context.Background(), application.ApplyRequest{
		ExpectedConfigValidator: plan.ConfigValidator,
		ExpectedPlanDigest:      plan.Digest,
		Confirmed:               true,
	})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "network_namespace_requires_tty")
	if entries, readErr := filepath.Glob(filepath.Join(stateDir(workspace), "deployments", "*")); readErr != nil {
		t.Fatal(readErr)
	} else if len(entries) != 0 {
		t.Fatalf("namespace rejection materialized deployments: %v", entries)
	}
}

func assertDeploymentApplicationCode(t *testing.T, err error, kind application.ErrorKind, code string) {
	t.Helper()
	appErr, ok := application.ErrorOf(err)
	if !ok || appErr.Kind != kind || appErr.Code != code {
		t.Fatalf("application error = %#v (%v), want %s/%s", appErr, err, kind, code)
	}
}

func seedDeploymentPlanModuleView(t *testing.T, workspace string) {
	t.Helper()
	if err := saveWorkspaceModuleView(workspace, modulestore.View{
		APIVersion: "anas.module-view/v1",
		Digest:     "sha256:test",
		ModuleRoot: filepath.Join(repoRoot(t), "modules"),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLifecyclePreservesPostgresAndRestorePreconditionsBeforeCompose(t *testing.T) {
	for _, action := range []application.LifecycleAction{application.LifecycleStart, application.LifecycleRestart} {
		for _, restoring := range []bool{false, true} {
			t.Run(string(action)+"/restore="+fmt.Sprint(restoring), func(t *testing.T) {
				workspace := newWorkspace(t)
				base, id := stateDir(workspace), "dep-before"
				writeLifecycleDeploymentFixture(t, workspace, id)
				if err := saveDeploymentState(base, deploymentState{ID: id, Status: "active"}); err != nil {
					t.Fatal(err)
				}
				active := &activeDeploymentState{ActiveDeployment: id, RuntimeStatus: "stopped"}
				if err := saveActiveState(base, active); err != nil {
					t.Fatal(err)
				}
				var err error
				code := "postgres_recovery_required"
				if restoring {
					err = beginDataRestoreGuard(base, id, "snapshot:incomplete")
					code = "data_restore_incomplete"
				} else {
					err = recordPostgresMaintenanceIntent(base, active, "dep-candidate")
				}
				if err != nil {
					t.Fatal(err)
				}
				bin, called := t.TempDir(), filepath.Join(t.TempDir(), "docker-called")
				t.Setenv("ANAS_TEST_DOCKER_CALLED", called)
				if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nprintf called > \"$ANAS_TEST_DOCKER_CALLED\"\nexit 0\n"), 0700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				before, err := os.ReadFile(activeStatePath(base))
				if err != nil {
					t.Fatal(err)
				}
				service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil)
				_, err = service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{Action: action})
				assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, code)
				after, err := os.ReadFile(activeStatePath(base))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before, after) || exists(called) {
					t.Fatal("blocked lifecycle changed state or reached Compose")
				}
			})
		}
	}
}

// REQUIREMENTS: CONSOLE-R-121
// The console's apply job and `anas apply` share this service. It writes the
// active pointer only, which must be enough to lock guarded settings.
func TestFirstApplyLocksGuardedSettings(t *testing.T) {
	prepareApplyStorage(t)
	service, workspace := newConfigApplicationTestService(t, configApplicationTestBody, false)
	base, id := stateDir(workspace), "dep-first"
	writeLifecycleDeploymentFixture(t, workspace, id)
	if err := saveDeploymentState(base, deploymentState{ID: id, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{globalEnvFile, "db/.env", "app/.env"} {
		if err := writeEnv(filepath.Join(deploymentArtifactDir(base, id), "modules", path), map[string]string{"CONTAINER_PREFIX": "anas_test_"}); err != nil {
			t.Fatal(err)
		}
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if workspaceSettingsApplied(workspace) {
		t.Fatal("settings locked before the first apply")
	}
	apply := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil)
	if _, err := apply.Apply(context.Background(), application.ApplyRequest{DeploymentID: id, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if fieldByPath(t, snapshot.Fields, "global.base_domain").Editable {
		t.Fatal("base domain remained editable after the first apply")
	}
}
