package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/directorymail"
)

func mailBootstrapFixture(t *testing.T) (string, application.ConfigDocument, map[string]any) {
	t.Helper()
	ws := t.TempDir()
	for _, dir := range []string{dataDir(ws), userDataDir(ws), filepath.Join(stateDir(ws), "deployments")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	params := map[string]any{}
	doc := application.ConfigDocument{"global": map[string]any{"base_domain": "home.test"}, "modules": map[string]any{"mail": map[string]any{}, "samba_dc": map[string]any{"config": params}}}
	return ws, doc, params
}

func TestMailBootstrapDefaults(t *testing.T) {
	for _, tc := range []struct{ ad, mail, want string }{{"", "", "home.test"}, {"ad.test", "", "ad.test"}, {"ad.test", "mail.test", "mail.test"}} {
		ws, doc, params := mailBootstrapFixture(t)
		params["domain"], params["mail_domain"] = tc.ad, tc.mail
		for range 2 {
			if err := prepareBootstrapMail(ws, doc); err != nil {
				t.Fatal(err)
			}
			if params["mail_initial_source_domain"] != tc.want || params["mail_initial_snapshot_id"] != freshMailBaseline || params["mail_directory_enabled"] != true {
				t.Fatal(params)
			}
			p, err := directorymail.ParsePolicyJSON(params["mail_management_policy"].(string))
			if err != nil || len(p.Domains) != 1 || p.Domains[0] != tc.want || p.CapacityBytes != 2<<30 || p.SendPerMinute != 30 || p.MaxAliases != 10 || p.MaxAdditional != 2 {
				t.Fatal(p, err)
			}
		}
	}
}

func TestMailBootstrapGuards(t *testing.T) {
	for _, dir := range []string{"data", "userdata", ".anas/deployments"} {
		ws, doc, _ := mailBootstrapFixture(t)
		if err := prepareBootstrapMail(ws, doc); err != nil {
			t.Fatal(err)
		}
		a := &app{base: stateDir(ws), env: map[string]string{"SAMBA_DC_MAIL_INITIAL_SNAPSHOT_ID": freshMailBaseline}}
		if err := a.checkMailBaseline(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, dir, "file"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		if prepareBootstrapMail(ws, doc) == nil || a.checkMailBaseline() == nil {
			t.Fatal("accepted data added after preview", dir)
		}
	}
	ws, doc, p := mailBootstrapFixture(t)
	doc["env"] = map[string]any{"SAMBA_DC_DOMAIN_ACTION": "join"}
	if prepareBootstrapMail(ws, doc) == nil {
		t.Fatal("accepted join")
	}
	delete(doc, "env")
	const custom = `{"domains":["home.test"],"protected_addresses":[],"max_additional":0,"max_aliases":0,"capacity_bytes":1073741824,"send_per_minute":1}`
	p["mail_management_policy"] = custom
	if err := prepareBootstrapMail(ws, doc); err != nil || p["mail_management_policy"] != custom {
		t.Fatal("custom policy lost", err)
	}
	p["mail_management_policy"] = "{}"
	if prepareBootstrapMail(ws, doc) == nil {
		t.Fatal("accepted incomplete policy")
	}
	delete(doc["modules"].(map[string]any), "mail")
	if err := prepareBootstrapMail(ws, doc); err != nil || p["mail_directory_enabled"] != nil {
		t.Fatal("automatic enablement retained", err)
	}
}

// After the first activation the frozen deployment, not config-applied.yml,
// says the bootstrap baseline was used, so later applies are not a new import.
func TestMailBaselineAcceptsUpdatesOfActiveDeployment(t *testing.T) {
	ws, _, _ := mailBootstrapFixture(t)
	base, id := stateDir(ws), "dep-first"
	const key = "modules.samba_dc.config.mail_initial_snapshot_id"
	if err := os.MkdirAll(filepath.Join(base, "deployments", id), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(value string) {
		t.Helper()
		if err := writeYAMLAtomic(filepath.Join(base, "deployments", id, "deployment.yml"), &deploymentManifest{
			APIVersion: deploymentAPIVersion, ID: id,
			Settings: map[string]deploymentSetting{key: {Fingerprint: hashSetting(value)}},
		}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(freshMailBaseline)
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: id, RuntimeStatus: "running", ActivatedAt: "2026-12-25T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	a := &app{base: base, env: map[string]string{"SAMBA_DC_MAIL_INITIAL_SNAPSHOT_ID": freshMailBaseline}}
	if err := a.checkMailBaseline(); err != nil {
		t.Fatal(err)
	}
	write("other")
	if a.checkMailBaseline() == nil {
		t.Fatal("accepted a fresh baseline the active deployment never used")
	}
}

// preparedMailAttempt records a prepared first deployment the way
// materializeDeployment does, with the directory the Mail Hook creates.
func preparedMailAttempt(t *testing.T, ws, id, baseline string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dataDir(ws), "mail", "service-client"), 0700); err != nil {
		t.Fatal(err)
	}
	writeLifecycleDeploymentFixture(t, ws, id)
	root := deploymentArtifactDir(stateDir(ws), id)
	manifest, err := loadDeploymentManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Settings = map[string]deploymentSetting{mailBaselineSetting: {Fingerprint: hashSetting(baseline)}}
	if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveDeploymentState(stateDir(ws), deploymentState{ID: id, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
}

func checkMailRetry(ws string, doc application.ConfigDocument) error {
	a := &app{base: stateDir(ws), env: map[string]string{"SAMBA_DC_MAIL_INITIAL_SNAPSHOT_ID": freshMailBaseline}}
	return errors.Join(prepareBootstrapMail(ws, doc), a.checkMailBaseline())
}

func TestMailBootstrapRetriesAfterEarlyFailure(t *testing.T) {
	prepareApplyStorage(t)
	useTemporaryStorageFixture(t)
	temporaryFilesystemProbe = func(string) (TemporaryFilesystem, uint64, uint64, error) {
		return TemporaryFilesystem{Type: "test", ID: "full", MountPoint: "/", MountRoot: "/"}, 0, 0, nil
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ws, doc, _ := mailBootstrapFixture(t)
	const id = "dep-first"
	preparedMailAttempt(t, ws, id, freshMailBaseline)
	root := deploymentArtifactDir(stateDir(ws), id)
	manifest, err := loadDeploymentManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	module := manifest.Modules["app"]
	module.TemporaryDirectories = []TemporaryDirectory{{Name: "cache", Service: "app", Target: "/cache", Lifecycle: "container", UID: os.Getuid(), GID: os.Getgid(), Mode: "0700", MinFreeBytes: 1024, MinFreeInodes: 2}}
	manifest.Modules["app"] = module
	if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{globalEnvFile, "db/.env", "app/.env"} {
		if err := writeEnv(filepath.Join(root, "modules", path), map[string]string{"CONTAINER_PREFIX": "anas_test_", "DATA_PATH": dataDir(ws)}); err != nil {
			t.Fatal(err)
		}
	}
	apply := newCLIDeploymentPlanService(ws, workspaceConfigPath(ws), "", nil)
	_, err = apply.Apply(context.Background(), application.ApplyRequest{DeploymentID: id, Confirmed: true})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "temp_preflight_failed")

	if err := checkMailRetry(ws, doc); err != nil {
		t.Fatal("retry refused after a failed first deployment:", err)
	}
	// The prepared deployment binds the directory and can be applied by ID.
	if !exists(filepath.Join(dataDir(ws), "mail", "service-client")) || !exists(root) {
		t.Fatal("failed attempt lost its record or directories")
	}
	// It never started a container, so it cannot explain any file.
	kept := filepath.Join(dataDir(ws), "samba_dc", "sam.ldb")
	if err := os.MkdirAll(filepath.Dir(kept), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if checkMailRetry(ws, doc) == nil {
		t.Fatal("accepted data no attempt could have written")
	}
	if body, err := os.ReadFile(kept); err != nil || string(body) != "existing" {
		t.Fatal("existing data changed", err)
	}
}

func TestMailBootstrapRetriesAfterStartFailure(t *testing.T) {
	for _, tc := range []struct {
		name, baseline string
		change         func(*deploymentState)
		ok             bool
	}{
		{"mail attempt", freshMailBaseline, func(*deploymentState) {}, true},
		{"attempt without the fresh baseline", "", func(*deploymentState) {}, false},
		{"interrupted attempt", freshMailBaseline, func(s *deploymentState) { s.Status = "ready" }, false},
		{"once active", freshMailBaseline, func(s *deploymentState) { s.ActivatedAt = "2026-12-25T00:00:00Z" }, false},
		{"previous", freshMailBaseline, func(s *deploymentState) { s.Status = "previous" }, false},
		{"unfinished restore", freshMailBaseline, func(s *deploymentState) { s.FailureDetail[dataRestoreGuardKey] = "snapshot" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, doc, _ := mailBootstrapFixture(t)
			base, id := stateDir(ws), "dep-first"
			preparedMailAttempt(t, ws, id, tc.baseline)
			for _, dir := range []string{dataDir(ws), userDataDir(ws)} {
				if err := os.WriteFile(filepath.Join(dir, "written"), []byte("data"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			recordActivationFailure(base, id, "start_failed", errors.New("nextcloud unhealthy"), func() []map[string]any { return nil })
			state, err := loadDeploymentState(base, id)
			if err != nil {
				t.Fatal(err)
			}
			tc.change(&state)
			if err := saveDeploymentState(base, state); err != nil {
				t.Fatal(err)
			}
			if err := checkMailRetry(ws, doc); (err == nil) != tc.ok {
				t.Fatal("retry:", err)
			}
			for _, dir := range []string{dataDir(ws), userDataDir(ws)} {
				if body, err := os.ReadFile(filepath.Join(dir, "written")); err != nil || string(body) != "data" {
					t.Fatal("data changed", err)
				}
			}
		})
	}
}

func TestMailBootstrapRejectsLinksAndUnrecordedDeployments(t *testing.T) {
	ws, doc, _ := mailBootstrapFixture(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(dataDir(ws), "samba_dc")); err != nil {
		t.Fatal(err)
	}
	if checkMailRetry(ws, doc) == nil {
		t.Fatal("accepted a link out of the workspace")
	}
	ws, doc, _ = mailBootstrapFixture(t)
	writeLifecycleDeploymentFixture(t, ws, "dep-unrecorded")
	if checkMailRetry(ws, doc) == nil {
		t.Fatal("accepted a deployment without a record")
	}
}
