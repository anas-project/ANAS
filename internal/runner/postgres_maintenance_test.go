package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

func postgresMaintenanceFixture() (*deploymentManifest, *deploymentManifest) {
	current := &deploymentManifest{ID: "before", ModuleOrder: []string{"db", "iam", "photos"}, Modules: map[string]deploymentModule{"db": {Name: "db", Version: "18.4.0", Revision: 4, RenderDigest: "old"}}, Resources: []deploymentResource{
		{Consumer: "photos", Contract: "relational_database", Interface: "postgres", Provider: "db", Spec: map[string]any{"postgres": map[string]any{"extensions": []any{"vector"}}}},
		{Consumer: "iam", Contract: "relational_database", Interface: "postgres", Provider: "db"},
	}}
	target := &deploymentManifest{ID: "after", ModuleOrder: current.ModuleOrder, Modules: map[string]deploymentModule{"db": {Name: "db", Version: "18.4.0", Revision: 4, RenderDigest: "new"}}, Resources: current.Resources}
	return current, target
}

func TestPostgresMaintenanceIncludesOrdinaryConsumersAndRevisionChanges(t *testing.T) {
	current, target := postgresMaintenanceFixture()
	providers := postgresMaintenanceProviders("", current, target)
	if !providers["db"] || !reflect.DeepEqual(postgresMaintenanceConsumers(current, target, providers), []string{"iam", "photos"}) {
		t.Fatal("shared ordinary consumer omitted", providers)
	}
	trigger := deploymentSnapshotTrigger(current, target, postgresMaintenanceProviders("", current, target))
	if trigger == nil || !strings.Contains(trigger.detail, "consumers=iam,photos") || !strings.Contains(trigger.detail, "full workspace") {
		t.Fatal(trigger)
	}
	target.Modules["db"] = current.Modules["db"]
	if len(postgresMaintenanceProviders("", current, target)) != 0 {
		t.Fatal("unchanged apply became maintenance")
	}
	target.Modules["db"] = deploymentModule{Name: "db", Version: "18.4.0", Revision: 5, RenderDigest: "old"}
	if !postgresMaintenanceProviders("", current, target)["db"] {
		t.Fatal("release revision ignored")
	}
	if len(postgresMaintenanceProviders("", nil, target)) != 0 {
		t.Fatal("fresh install needs a nonexistent recovery point")
	}
}

func TestPostgresMaintenanceCannotBypassRecoveryPoint(t *testing.T) {
	current, target := postgresMaintenanceFixture()
	_, err := snapshotBeforeApply(t.TempDir(), activateOptions{noSnapshot: true, yes: true}, nil, "", current, target, postgresMaintenanceProviders("", current, target))
	var cli *CLIError
	if !errors.As(err, &cli) || cli.Code != "postgres_recovery_point_required" {
		t.Fatal(err)
	}
}

func TestPostgresBackupCannotTakeLiveNoStopCopy(t *testing.T) {
	workspace, _ := newSnapshotWorkspace(t)
	if _, err := buildBackupPlan(workspace, backupOptions{dest: t.TempDir(), mode: backupModeCopy, noStop: true}); err != nil {
		t.Fatalf("ordinary backup unexpectedly restricted: %v", err)
	}
	artifact, _ := recoveryImageFixture(t, workspace, "image-is-not-read-by-plan")
	manifest, err := loadDeploymentManifest(artifact)
	if err != nil {
		t.Fatal(err)
	}
	// Retained extension binaries require the same protection even when no
	// current application requests an extension or database.
	manifest.Resources = nil
	module := manifest.Modules["photos"]
	module.Providers = []ContractProvider{{Name: "relational_database", Interface: "postgres"}}
	manifest.Modules["photos"] = module
	if err := writeYAMLAtomic(filepath.Join(artifact, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = buildBackupPlan(workspace, backupOptions{dest: t.TempDir(), mode: backupModeCopy, noStop: true})
	failure, ok := err.(*CLIError)
	if !ok || failure.Code != "postgres_backup_quiesce_required" {
		t.Fatalf("live PG backup escaped consistent-capture guard: %v", err)
	}
}

func TestPostgresMaintenanceProtectsRetainedExtensionsAfterDeclarationRemoval(t *testing.T) {
	current, target := postgresMaintenanceFixture()
	for i := range current.Resources {
		current.Resources[i].Spec = nil
	}
	if !postgresMaintenanceProviders("", current, target)["db"] {
		t.Fatal("ordinary resource bypassed recovery after extension request removal")
	}
	if trigger := deploymentSnapshotTrigger(current, target, postgresMaintenanceProviders("", current, target)); trigger == nil {
		t.Fatal("retained extension could change without an ANAS recovery point")
	}
}

func TestPostgresMaintenanceProtectsProviderAfterEveryConsumerWasRemoved(t *testing.T) {
	current, target := postgresMaintenanceFixture()
	for _, manifest := range []*deploymentManifest{current, target} {
		manifest.Resources = nil
		module := manifest.Modules["db"]
		module.Providers = []ContractProvider{{Name: "relational_database", Interface: "postgres"}}
		manifest.Modules["db"] = module
	}
	if !postgresMaintenanceProviders("", current, target)["db"] || deploymentSnapshotTrigger(current, target, postgresMaintenanceProviders("", current, target)) == nil {
		t.Fatal("retained database lost maintenance protection when all consumers disappeared")
	}
	a := &app{order: []string{"db"}, reg: map[string]Module{"db": {ContractProviders: []ContractProvider{{Name: "relational_database", Interface: "postgres"}}}}}
	plans := map[string]map[string]string{}
	a.addPostgresMaintenancePlan(plans)
	if plans["db"]["extension_upgrade"] == "" || plans["db"]["database_consumers"] != "" {
		t.Fatal("unbound provider maintenance is absent from its plan", plans)
	}
}

func TestPostgresMaintenanceRuntimeFlagIsScoped(t *testing.T) {
	a := &app{postgresMaintenance: map[string]bool{"db": true}}
	in := map[string]string{"ANAS_POSTGRES_EXTENSION_MAINTENANCE": "true", "OTHER": "retained"}
	if got := a.postgresMaintenanceHookEnv("photos", in); got["ANAS_POSTGRES_EXTENSION_MAINTENANCE"] != "" || got["OTHER"] != "retained" {
		t.Fatal(got)
	}
	if got := a.postgresMaintenanceHookEnv("db", nil); got["ANAS_POSTGRES_EXTENSION_MAINTENANCE"] != "true" {
		t.Fatal(got)
	}
	if in["ANAS_POSTGRES_EXTENSION_MAINTENANCE"] != "true" {
		t.Fatal("mutated frozen environment")
	}
}

func TestPostgresMaintenanceIntentBlocksRestartAfterCrash(t *testing.T) {
	base := t.TempDir()
	active := &activeDeploymentState{APIVersion: activeStateVersion, ActiveDeployment: "before", RuntimeStatus: "running"}
	if err := recordPostgresMaintenanceIntent(base, active, "after"); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadActiveState(base)
	if err != nil || loaded.RuntimeStatus != "stopped" {
		t.Fatal(loaded, err)
	}
	if pending, err := postgresMaintenancePending(base, "before"); err != nil || pending != "after" {
		t.Fatal(pending, err)
	}
	if err := startDeployment(&app{base: base}, "", nil, false); err == nil || !strings.Contains(err.Error(), "retry frozen deployment after") {
		t.Fatal("old artifact resumed after uncertain maintenance", err)
	}
}

func TestClearCompletedPostgresMaintenanceKeepsOtherFailures(t *testing.T) {
	base := t.TempDir()
	save := func(state deploymentState) {
		t.Helper()
		if err := saveDeploymentState(base, state); err != nil {
			t.Fatal(err)
		}
	}
	intent := func(id, target string) {
		t.Helper()
		if err := recordPostgresMaintenanceIntent(base, &activeDeploymentState{ActiveDeployment: id}, target); err != nil {
			t.Fatal(err)
		}
	}
	const verifiedAt = "2026-12-26T06:55:00Z"
	save(deploymentState{ID: "verified", Status: "previous", VerifiedAt: verifiedAt})
	save(deploymentState{ID: "failed", Status: "failed", Failure: "start failed", FailureDetail: map[string]any{"primary": map[string]any{"code": "start_failed"}}})
	for _, id := range []string{"stale", "restoring", "unverified", "missing", "current"} {
		save(deploymentState{ID: id, Status: "previous", VerifiedAt: verifiedAt})
	}
	intent("stale", "verified")
	intent("restoring", "verified")
	intent("unverified", "failed")
	intent("missing", "gone")
	intent("current", "verified")
	restoring, err := loadDeploymentState(base, "restoring")
	if err != nil {
		t.Fatal(err)
	}
	restoring.Failure = "data restore pending: snapshot:one"
	restoring.FailureDetail[dataRestoreGuardKey] = "snapshot:one"
	save(restoring)

	if err := clearCompletedPostgresMaintenance(base, "current"); err != nil {
		t.Fatal(err)
	}
	states, err := listDeploymentStates(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range states {
		target, _ := state.FailureDetail[postgresMaintenanceTargetKey].(string)
		switch state.ID {
		case "stale", "verified":
			if state.Failure != "" || len(state.FailureDetail) != 0 || state.VerifiedAt != verifiedAt {
				t.Errorf("%s: %+v", state.ID, state)
			}
		case "restoring":
			if target != "" || state.Failure != restoring.Failure || len(state.FailureDetail) != 1 || state.FailureDetail[dataRestoreGuardKey] != "snapshot:one" {
				t.Errorf("restore guard changed: %+v", state)
			}
		case "failed":
			if state.Failure != "start failed" || state.FailureDetail["primary"] == nil {
				t.Errorf("real failure changed: %+v", state)
			}
		default:
			if target == "" || state.Failure != postgresMaintenanceIntentFailure {
				t.Errorf("%s lost an unfinished intent: %+v", state.ID, state)
			}
		}
	}
	index, err := os.ReadFile(filepath.Join(base, "state", "index.yml"))
	if err != nil || strings.Count(string(index), postgresMaintenanceTargetKey) != 3 {
		t.Fatalf("index was not rebuilt: %s, %v", index, err)
	}
}

func TestPostgresMaintenanceFailureNeverRestoresOldImage(t *testing.T) {
	candidate, candidateRoot, _ := stopBarrierFixture(t, false)
	previous, previousRoot, _ := stopBarrierFixture(t, false)
	candidate.postgresMaintenance = map[string]bool{"db": true}
	err := activationFailure(t.TempDir(), "candidate", "start_failed", errors.New("extension failed"), candidate, candidateRoot, previous, previousRoot, false)
	results, ok := err.Detail["recovery"].([]map[string]any)
	if !ok || len(results) != 2 || results[1]["status"] != "failed" || !strings.Contains(results[1]["message"].(string), "shared data may have changed") {
		t.Fatal(err.Detail)
	}
}

func TestPostgresUncertainDataBlocksStaleBackupCompensation(t *testing.T) {
	for _, restoring := range []bool{false, true} {
		t.Run(fmt.Sprint("restore=", restoring), func(t *testing.T) {
			workspace, id := newSnapshotWorkspace(t)
			base := stateDir(workspace)
			active, err := loadActiveState(base)
			if err != nil {
				t.Fatal(err)
			}
			if restoring {
				err = beginDataRestoreGuard(base, id, "snapshot:failed-data-restore")
			} else {
				err = recordPostgresMaintenanceIntent(base, active, "failed-pg-candidate")
			}
			if err != nil {
				t.Fatal(err)
			}
			txn := &containerTransaction{ID: "stale-backup", DeploymentID: id, Modules: []string{"database"}, State: containerTransactionStopped}
			if err := writeContainerTransaction(base, txn); err != nil {
				t.Fatal(err)
			}
			// No Compose endpoint is available: crossing the guard would try
			// to run a real command instead of returning the durable cause.
			err = finishContainerTransaction(base, &app{base: base}, "", txn)
			code := "postgres_recovery_required"
			if restoring {
				code = "data_restore_incomplete"
			}
			failure, ok := err.(*CLIError)
			if !ok || failure.Code != code || !exists(transactionPath(base, txn.ID)) {
				t.Fatalf("unsafe backup compensation: err=%v, transaction retained=%v", err, exists(transactionPath(base, txn.ID)))
			}
		})
	}
}

func TestPostgresMaintenanceRefusesDowngradeAndMajorMigration(t *testing.T) {
	current, target := postgresMaintenanceFixture()
	for _, version := range []string{"17.8.0", "19.0.0", "invalid"} {
		target.Modules["db"] = deploymentModule{Version: version, RenderDigest: "new"}
		if err := postgresMaintenanceTransitionAllowed(current, target, map[string]bool{"db": true}); err == nil {
			t.Fatal("allowed unsafe data open", version)
		}
	}
	target.Modules["db"] = deploymentModule{Version: "18.4.0", Revision: 4, RenderDigest: "new"}
	if err := postgresMaintenanceTransitionAllowed(current, target, map[string]bool{"db": true}); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresRecoveryCoverageRejectsNestedMountAndEscapingSymlink(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	for _, payload := range []string{`{}`, `invalid`, fmt.Sprintf(`{"filesystems":[{"target":"/","children":[{"target":%q}]}]}`, filepath.Join(data, "media"))} {
		if err := validateRecoveryMounts(data, []byte(payload)); err == nil {
			t.Fatal("incomplete mount coverage accepted", payload)
		}
	}
	if err := validateRecoveryMounts(data, []byte(`{"filesystems":[{"target":"/"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(data, "media")); err != nil {
		t.Fatal(err)
	}
	if err := validateRecoveryTree(data, false); err == nil {
		t.Fatal("symlink data omitted by snapshot")
	}
}

// An apply that includes Gopeed runs as the workspace owner without
// CAP_SYS_ADMIN, where `btrfs subvolume list` always fails.
func TestPostgresRecoveryCoverageNeedsNoPrivilegedSubvolumeList(t *testing.T) {
	workspace, _, _ := movingTagSnapshotWorkspace(t)
	bin := os.Getenv("PATH")
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte("#!/bin/sh\necho \"ERROR: can't perform the search: Operation not permitted\" >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dataDir(workspace), "photos", "volume")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := (&app{}).validatePostgresRecoveryData(workspace); err != nil {
		t.Fatalf("complete coverage refused for the workspace owner: %v", err)
	}

	original := recoverySubvolumeRoot
	t.Cleanup(func() { recoverySubvolumeRoot = original })
	recoverySubvolumeRoot = func(info os.FileInfo) bool { return info.Name() == "volume" }
	if err := (&app{}).validatePostgresRecoveryData(workspace); err == nil || !strings.Contains(err.Error(), nested) {
		t.Fatalf("nested subvolume omitted by the snapshot was accepted or not named: %v", err)
	}
	// A file copy reads nested subvolumes, so it only checks links.
	if err := validateRecoveryTree(dataDir(workspace), false); err != nil {
		t.Fatal(err)
	}

	recoverySubvolumeRoot = original
	btrfsSubvolumeCheck = func(string) error { return errors.New("not on Btrfs") }
	if err := (&app{}).validatePostgresRecoveryData(workspace); err == nil {
		t.Fatal("inode check trusted outside Btrfs")
	}
}

const postgresPlanFixtureConfig = "global:\n  base_domain: nas.test\n  email: admin@nas.test\n  timezone: UTC\nenv:\n  IPv6: 'false'\nrollback:\n  snapshot: {backend: none}\n"

type postgresPlanFixture struct {
	workspace, base, modules string
}

// newPostgresPlanFixture prepares a real workspace with a PostgreSQL Provider
// that depends on another Module, so plan and rendering run unmodified.
func newPostgresPlanFixture(t *testing.T) *postgresPlanFixture {
	t.Helper()
	bundle, workspace := t.TempDir(), t.TempDir()
	modules := filepath.Join(bundle, "modules")
	if err := copyDir(filepath.Join("..", "..", "contracts", "relational_database"), filepath.Join(bundle, "contracts", "relational_database")); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"edge/module.yml": `api_version: anas.module/v1
kind: Module
name: edge
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
config:
  defaults: {port: "443", zone: first, postgres_adminer_url: first}
  types: {port: string, zone: string, postgres_adminer_url: string}
  exports: [POSTGRES_ADMINER_URL]
`,
		// gate publishes a variable db claims, but db does not depend on it.
		"gate/module.yml": `api_version: anas.module/v1
kind: Module
name: gate
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
dependencies:
  requires: [realm]
config:
  defaults: {anas_gate_name: first}
  types: {anas_gate_name: string}
  exports: [ANAS_GATE_NAME]
`,
		"realm/module.yml": `api_version: anas.module/v1
kind: Module
name: realm
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
config:
  defaults: {label: first}
  types: {label: string}
`,
		// guard can only supply a harmless variable, as oauth2_proxy does.
		"guard/module.yml": `api_version: anas.module/v1
kind: Module
name: guard
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
dependencies:
  requires: [signin]
config:
  defaults: {anas_forward_auth_middleware: first, domain: first}
  types: {anas_forward_auth_middleware: string, domain: string}
  exports: [ANAS_FORWARD_AUTH_MIDDLEWARE, ANAS_FORWARD_AUTH_URL]
`,
		"signin/module.yml": `api_version: anas.module/v1
kind: Module
name: signin
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
config:
  defaults: {label: first}
  types: {label: string}
`,
		"other/module.yml": `api_version: anas.module/v1
kind: Module
name: other
version: 1.0.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: builtin}
`,
		"db/module.yml": `api_version: anas.module/v1
kind: Module
name: db
version: 18.4.0
revision: 1
status: release
abi: {supports: [anas.module-hook/v1]}
runtime: {type: compose, compose_file: docker-compose.yml}
dependencies:
  requires: [edge]
contracts:
  provides:
    - {name: relational_database, version: 1.0.0, interface: postgres, implementation: provider.yml}
config:
  defaults: {label: first}
  types: {label: string}
  consumes: [EDGE_ZONE, ANAS_GATE_NAME, ANAS_FORWARD_AUTH_MIDDLEWARE, POSTGRES_ADMINER_URL]
`,
		"db/docker-compose.yml": "services:\n  provision: {image: example.invalid/db:1}\n",
		"db/provider.yml": `api_version: anas.provider/v1
kind: ContractProvider
contract: relational_database
contract_version: 1.0.0
interface: postgres
operations:
  ensure: {runtime: compose_run, service: provision, command: [ensure]}
  inspect: {runtime: compose_run, service: provision, command: [inspect]}
`,
	}
	for name, body := range files {
		path := filepath.Join(modules, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := &postgresPlanFixture{workspace: workspace, base: stateDir(workspace), modules: modules}
	if err := runInit([]string{workspace, "--yes"}, true); err != nil {
		t.Fatal(err)
	}
	f.selectModules(t, "db")
	return f
}

func (f *postgresPlanFixture) lock(t *testing.T) {
	t.Helper()
	if err := runLock([]string{"-w", f.workspace, "--root", f.modules}, true); err != nil {
		t.Fatal(err)
	}
}

func (f *postgresPlanFixture) set(t *testing.T, path, value string) {
	t.Helper()
	if err := runConfig([]string{"set", path, value, "--defer", "-w", f.workspace, "--root", f.modules}, true); err != nil {
		t.Fatal(err)
	}
}

// selectModules replaces the selected Modules and locks the result.
func (f *postgresPlanFixture) selectModules(t *testing.T, names ...string) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "config.yml")
	selected := ""
	for _, name := range names {
		selected += "  " + name + ": {}\n"
	}
	if err := os.WriteFile(source, []byte("modules:\n"+selected+postgresPlanFixtureConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runConfig([]string{"import", source, "-w", f.workspace, "--root", f.modules}, true); err != nil {
		t.Fatal(err)
	}
	f.lock(t)
}

func (f *postgresPlanFixture) release(t *testing.T, module, from, to string) {
	t.Helper()
	path := filepath.Join(f.modules, module, "module.yml")
	replaceInFile(t, path, "revision: 1", "revision: 2")
	replaceInFile(t, path, from, to)
	f.lock(t)
}

func (f *postgresPlanFixture) render(t *testing.T) *deploymentManifest {
	t.Helper()
	id, err := materializeDeployment(prepareOptions{workspace: f.workspace, base: f.base, cfgPath: workspaceConfigPath(f.workspace), moduleRoot: f.modules}, false, true)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := loadDeploymentManifest(deploymentArtifactDir(f.base, id))
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func (f *postgresPlanFixture) activate(t *testing.T, manifest *deploymentManifest) {
	t.Helper()
	if err := saveActiveState(f.base, &activeDeploymentState{ActiveDeployment: manifest.ID, RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
}

func (f *postgresPlanFixture) plan(t *testing.T) application.PlanResult {
	t.Helper()
	service := newCLIDeploymentPlanService(f.workspace, workspaceConfigPath(f.workspace), f.modules, nil)
	result, err := service.Plan(context.Background(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPostgresMaintenanceAndPlanFollowRenderedChanges(t *testing.T) {
	bumpRevision := func(t *testing.T, f *postgresPlanFixture) {
		replaceInFile(t, filepath.Join(f.modules, "db", "module.yml"), "revision: 1", "revision: 2")
		f.lock(t)
	}
	cases := []struct {
		name   string
		change func(*testing.T, *postgresPlanFixture)
		want   bool
		plan   string
	}{
		{"nothing changed", func(*testing.T, *postgresPlanFixture) {}, false, ""},
		{"time zone only", func(t *testing.T, f *postgresPlanFixture) { f.set(t, "global.timezone", "Asia/Shanghai") }, false, ""},
		{"time zone and another global value", func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "global.timezone", "Asia/Shanghai")
			f.set(t, "global.email", "other@nas.test")
		}, true, postgresMaintenanceRequired},
		{"time zone and a provider setting", func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "global.timezone", "Asia/Shanghai")
			f.set(t, "db.label", "second")
		}, true, postgresMaintenanceRequired},
		{"time zone and a new revision", func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "global.timezone", "Asia/Shanghai")
			bumpRevision(t, f)
		}, true, postgresMaintenanceRequired},
		{"image under the same revision", func(t *testing.T, f *postgresPlanFixture) {
			replaceInFile(t, filepath.Join(f.modules, "db", "docker-compose.yml"), "db:1", "db:2")
			f.lock(t)
		}, true, postgresMaintenanceRequired},
		{"setting of a dependency", func(t *testing.T, f *postgresPlanFixture) { f.set(t, "edge.port", "8443") }, false, postgresMaintenancePossible},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPostgresPlanFixture(t)
			current := f.render(t)
			f.activate(t, current)
			tc.change(t, f)
			result := f.plan(t)
			if got := result.ModulePlans["db"]["postgres_maintenance"]; got != tc.plan {
				t.Fatalf("plan announced %q, want %q", got, tc.plan)
			}
			if shown := strings.Contains(planResultCLIText(result), "\npostgresql maintenance: "); shown != (tc.plan != "") {
				t.Fatalf("CLI plan text shows maintenance = %v", shown)
			}
			target := f.render(t)
			maintenance := postgresMaintenanceProviders(f.base, current, target)
			if maintenance["db"] != tc.want {
				t.Fatalf("maintenance = %v, want %v", maintenance, tc.want)
			}
			if trigger := deploymentSnapshotTrigger(current, target, maintenance); (trigger != nil) != tc.want {
				t.Fatalf("snapshot trigger = %#v", trigger)
			}
		})
	}
}

// A plan renders nothing, so a change in a Module that can pass values to the
// Provider is announced as possible, whether or not it changes the package.
func TestPostgresPlanAnnouncesChangesInItsInputs(t *testing.T) {
	cases := []struct {
		name    string
		modules []string
		change  func(*testing.T, *postgresPlanFixture)
		want    bool
		plan    string
	}{
		{"dependency upgrade changes a consumed default", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "edge", "zone: first", "zone: second")
		}, true, postgresMaintenancePossible},
		{"dependency upgrade without effect", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "edge", `port: "443"`, `port: "444"`)
		}, false, postgresMaintenancePossible},
		// A plan runs no Hook, so it cannot tell that only a harmless value of a
		// dependency changes, as with the Traefik port in POSTGRES_ADMINER_URL.
		{"setting of a dependency changes a harmless variable", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "edge.postgres_adminer_url", "second")
		}, false, postgresMaintenancePossible},
		{"dependency upgrade changes a harmless variable", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "edge", "url: first", "url: second")
		}, false, postgresMaintenancePossible},
		{"dependency changes a harmless and a consumed variable", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "edge.postgres_adminer_url", "second")
			f.set(t, "edge.zone", "second")
		}, true, postgresMaintenancePossible},
		{"added source of a consumed variable", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db", "gate")
		}, true, postgresMaintenancePossible},
		{"removed source of a consumed variable", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db")
		}, true, postgresMaintenancePossible},
		{"source upgrade changes the variable", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "gate", "anas_gate_name: first", "anas_gate_name: second")
		}, true, postgresMaintenancePossible},
		{"source upgrade stops publishing", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			path := filepath.Join(f.modules, "gate", "module.yml")
			replaceInFile(t, path, "  exports: [ANAS_GATE_NAME]\n", "")
			f.release(t, "gate", "{anas_gate_name: string}", "{anas_gate_name: string} ")
		}, true, postgresMaintenancePossible},
		{"setting of a source", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "gate.anas_gate_name", "second")
		}, true, postgresMaintenancePossible},
		{"upgrade of what a source depends on", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "realm", "label: first", "label: second")
		}, false, postgresMaintenancePossible},
		{"unchanged source", []string{"db", "gate"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "global.timezone", "Asia/Shanghai")
		}, false, ""},
		{"added source of a harmless variable", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db", "guard")
		}, false, ""},
		{"removed source of a harmless variable", []string{"db", "guard"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db")
		}, false, ""},
		{"harmless variable and time zone", []string{"db", "guard"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "guard.anas_forward_auth_middleware", "second")
			f.set(t, "global.timezone", "Asia/Shanghai")
		}, false, ""},
		{"upgrade changes a harmless variable", []string{"db", "guard"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "guard", "middleware: first", "middleware: second")
		}, false, ""},
		{"upgrade of what a harmless source depends on", []string{"db", "guard"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "signin", "label: first", "label: second")
		}, false, ""},
		{"setting of what a harmless source depends on", []string{"db", "guard"}, func(t *testing.T, f *postgresPlanFixture) {
			f.set(t, "signin.label", "second")
		}, false, ""},
		{"harmless variable and a provider setting", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db", "guard")
			f.set(t, "db.label", "second")
		}, true, postgresMaintenanceRequired},
		{"harmless and other sources together", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db", "guard", "gate")
		}, true, postgresMaintenancePossible},
		{"added unrelated Module", []string{"db"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db", "other")
		}, false, ""},
		{"upgraded unrelated Module", []string{"db", "other"}, func(t *testing.T, f *postgresPlanFixture) {
			f.release(t, "other", "version: 1.0.0", "version: 1.1.0")
		}, false, ""},
		{"removed unrelated Module", []string{"db", "other"}, func(t *testing.T, f *postgresPlanFixture) {
			f.selectModules(t, "db")
		}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPostgresPlanFixture(t)
			f.selectModules(t, tc.modules...)
			current := f.render(t)
			f.activate(t, current)
			tc.change(t, f)
			if got := f.plan(t).ModulePlans["db"]["postgres_maintenance"]; got != tc.plan {
				t.Fatalf("plan announced %q, want %q", got, tc.plan)
			}
			if got := postgresMaintenanceProviders(f.base, current, f.render(t))["db"]; got != tc.want {
				t.Fatalf("maintenance = %v, want %v", got, tc.want)
			}
		})
	}
}

// Images built locally disable the exception for harmless variables, so their
// sources are announced again.
func TestPostgresPlanAnnouncesHarmlessSourceAfterImageBuild(t *testing.T) {
	f := newPostgresPlanFixture(t)
	current := f.render(t)
	current.ImagesBuilt = true
	if err := writeYAMLAtomic(filepath.Join(deploymentArtifactDir(f.base, current.ID), "deployment.yml"), current, 0600); err != nil {
		t.Fatal(err)
	}
	f.activate(t, current)
	f.selectModules(t, "db", "guard")
	if got := f.plan(t).ModulePlans["db"]["postgres_maintenance"]; got != postgresMaintenancePossible {
		t.Fatalf("plan announced %q", got)
	}
	if !postgresMaintenanceProviders(f.base, current, f.render(t))["db"] {
		t.Fatal("a rebuilt image behind the same tag bypassed maintenance")
	}
}

// The official PostgreSQL Module must not treat most of the catalog as an
// input, or nearly every plan would announce possible maintenance. Only what it
// depends on remains: oauth2_proxy can supply nothing but a harmless variable.
func TestOfficialPostgresPlanInputsStayNarrow(t *testing.T) {
	reg, err := loadRegistryDir(filepath.Join("..", "..", "modules"))
	if err != nil {
		t.Fatal(err)
	}
	a := &app{reg: reg, deps: map[string][]string{}}
	for name, mod := range reg {
		a.order = append(a.order, name)
		for _, dependency := range mod.Requires {
			a.deps[name] = append(a.deps[name], dependency.Name)
		}
	}
	want := map[string]bool{"postgres": true, "traefik": true, "lego": true}
	if inputs, _ := a.postgresPlanInputs(&deploymentManifest{}, &moduleLock{}, "postgres"); !reflect.DeepEqual(inputs, want) {
		t.Fatalf("Modules publishing to PostgreSQL = %v, want %v", inputs, want)
	}
	want["oauth2_proxy"] = true
	if inputs, _ := a.postgresPlanInputs(&deploymentManifest{ImagesBuilt: true}, &moduleLock{}, "postgres"); !reflect.DeepEqual(inputs, want) {
		t.Fatalf("inputs after an image build = %v, want %v", inputs, want)
	}
}

func TestEnvPatternsOverlap(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		want        bool
	}{
		{"A_B", "A_B", true}, {"A_B", "A_C", false}, {"A_B", "A_*", true}, {"*_B", "A_B", true},
		{"A_*", "A_B_*", true}, {"A_*", "B_*", false}, {"*_A", "*_B_A", true}, {"*_A", "*_B", false}, {"A_*", "*_B", true},
	} {
		if envPatternsOverlap([]string{tc.left}, []string{tc.right}) != tc.want || envPatternsOverlap([]string{tc.right}, []string{tc.left}) != tc.want {
			t.Errorf("overlap of %s and %s is not %v", tc.left, tc.right, tc.want)
		}
	}
}

// RDBEXT-R-037 lists this as an exception: the plan does not check the deployed
// package against its digest, but apply still runs full maintenance.
func TestPostgresPlanDoesNotAnnounceTamperedPackage(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *postgresPlanFixture){
		"time zone":           func(t *testing.T, f *postgresPlanFixture) { f.set(t, "global.timezone", "Asia/Shanghai") },
		"forward auth source": func(t *testing.T, f *postgresPlanFixture) { f.selectModules(t, "db", "guard") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPostgresPlanFixture(t)
			current := f.render(t)
			f.activate(t, current)
			_, dir := modulePackageDir(f.base, current, "db")
			path := filepath.Join(dir, "docker-compose.yml")
			if err := os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
			replaceInFile(t, path, "db:1", "db:3")
			change(t, f)
			if got := f.plan(t).ModulePlans["db"]["postgres_maintenance"]; got != "" {
				t.Fatalf("plan announced %q; update the documented exception", got)
			}
			if !postgresMaintenanceProviders(f.base, current, f.render(t))["db"] {
				t.Fatal("a package that no longer matches its digest was trusted")
			}
		})
	}
}

func TestPostgresTimeZoneExceptionNeedsProvenPackages(t *testing.T) {
	f := newPostgresPlanFixture(t)
	current := f.render(t)
	f.activate(t, current)
	f.set(t, "global.timezone", "Asia/Shanghai")
	target := f.render(t)
	if postgresMaintenanceProviders(f.base, current, target)["db"] {
		t.Fatal("a time zone change became maintenance")
	}
	if !contains(changedOrRemovedModules(current, target), "db") || !contains(activationStartModules(current, target, "running"), "db") {
		t.Fatal("the provider container is not recreated with its new time zone")
	}
	// The next deployment inherits an unchanged package from an earlier one.
	f.activate(t, target)
	inherited := f.render(t)
	if inherited.Modules["db"].ArtifactDeployment != target.ID || postgresMaintenanceProviders(f.base, current, inherited)["db"] {
		t.Fatal("inherited package was not compared through its own deployment")
	}
	if !postgresMaintenanceProviders("", current, target)["db"] {
		t.Fatal("restored data lost its full protection")
	}
	for _, manifest := range []*deploymentManifest{current, target} {
		manifest.ImagesBuilt = true
		if !postgresMaintenanceProviders(f.base, current, target)["db"] {
			t.Fatal("a rebuilt image behind the same tag bypassed maintenance")
		}
		manifest.ImagesBuilt = false
	}
	_, dir := modulePackageDir(f.base, current, "db")
	path := filepath.Join(dir, "docker-compose.yml")
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	replaceInFile(t, path, "db:1", "db:3")
	if !postgresMaintenanceProviders(f.base, current, target)["db"] {
		t.Fatal("a package that no longer matches its digest was trusted")
	}
}

func replaceInFile(t *testing.T, path, from, to string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(body), from) {
		t.Fatal(path, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(body), from, to, 1)), 0600); err != nil {
		t.Fatal(err)
	}
}
