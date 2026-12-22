package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceTokens(t *testing.T) {
	s := workspaceManagedInstances{workspace: t.TempDir()}
	const a = "11111111-1111-1111-1111-111111111111"
	const b = "22222222-2222-2222-2222-222222222222"
	tokens := map[string]string{}
	ops := instanceProvisioning{tokenAuth: true, authorize: func(context.Context, string) error { return nil }, directory: func(context.Context, string, string) error { return nil }, container: func(_ context.Context, anchor, id, token string) error { tokens[anchor] = token; return nil }}
	run := func(anchor string) (string, error) { return s.provision(t.Context(), "app", anchor, 2, ops) }
	id, err := run(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run(b); err != nil || len(tokens[a]) != 64 || tokens[a] == tokens[b] {
		t.Fatal("credentials not independent", err)
	}
	root := filepath.Join(dataDir(s.workspace), ".user-instances", "app")
	dir := filepath.Join(root, "tokens")
	path := filepath.Join(dir, id+".json")
	registry, err := os.ReadFile(filepath.Join(root, "registry.json"))
	if err != nil || bytes.Contains(registry, []byte(tokens[a])) {
		t.Fatal("credential in registry")
	}
	if token, err := userinstance.ReadToken(dir, "app", a, id); err != nil || token != tokens[a] {
		t.Fatal("gateway credential mismatch")
	}
	if _, err := userinstance.ReadToken(dir, "app", b, id); err == nil {
		t.Fatal("wrong subject accepted")
	}
	if _, err := userinstance.ReadToken(dir, "other", a, id); err == nil {
		t.Fatal("wrong module accepted")
	}
	reject := func() {
		t.Helper()
		if id, err := run(a); err == nil || id != "" {
			t.Fatal("inconsistent credential accepted")
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.Chmod(path, 0644) != nil {
		t.Fatal("chmod")
	}
	reject()
	if os.Chmod(path, 0600) != nil || os.Link(path, path+".alias") != nil {
		t.Fatal("link")
	}
	reject()
	if os.Remove(path+".alias") != nil || os.WriteFile(path, bytes.ReplaceAll(raw, []byte(tokens[a]), []byte(tokens[b])), 0600) != nil {
		t.Fatal("replace")
	}
	reject()
	if os.Remove(path) != nil {
		t.Fatal("remove")
	}
	reject()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("lost credential reissued")
	}
	if os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("restore")
	}
	if recovered, err := run(a); err != nil || recovered != id {
		t.Fatal("recovery failed", err)
	}
}

func TestUserInstanceRestoreRechecksAuthority(t *testing.T) {
	workspace, dep := newSnapshotWorkspace(t)
	s := workspaceManagedInstances{workspace: workspace}
	const anchor = "11111111-1111-4111-8111-111111111111"
	allowed := true
	var credentials []string
	ops := instanceProvisioning{tokenAuth: true, authorize: func(context.Context, string) error {
		if !allowed {
			return os.ErrPermission
		}
		return nil
	}, directory: func(context.Context, string, string) error { return nil }, container: func(_ context.Context, _, id, token string) error {
		credentials = append(credentials, token)
		return nil
	}}
	visit := func() (string, error) { return s.provision(t.Context(), "app", anchor, 1, ops) }
	id, err := visit()
	if err != nil {
		t.Fatal(err)
	}
	reset := func() error { return resetRestoredRegistry(s.workspace, "app", 1) }
	if reset() == nil {
		t.Fatal("accepted missing state")
	}
	state := instanceRoots(s.workspace, "app", id)[0]
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	progress := filepath.Join(state, "progress")
	if err := os.WriteFile(progress, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	// This test uses the dashboard template because it has no file mounts.
	// Guarded configuration and ACLs are verified in the Linux release guest.
	// Copy to an empty workspace so that missing data cannot be supplied by
	// the original registry, token files, or progress directory.
	artifact := deploymentArtifactDir(stateDir(workspace), dep)
	m, err := loadDeploymentManifest(artifact)
	if err != nil {
		t.Fatal(err)
	}
	m.APIVersion = deployment.UserInstanceManifestAPIVersion
	m.Modules["app"] = deploymentModule{Name: "app", Version: "1.0.0", RuntimeType: "compose", UserInstance: dashboardTestTemplate()}
	operations := map[string]deployment.ProviderOperation{}
	for _, op := range []string{"inspect_application"} {
		operations[op] = deployment.ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"provider", op}}
	}
	m.Modules["files"] = deploymentModule{Name: "files", Version: "1.0.0", RuntimeType: "compose", Providers: []deployment.ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface, Operations: operations}}}
	m.Bindings = map[string]map[string]string{"app": {fileaccess.Contract: "files", fileaccess.Contract + ".interface": fileaccess.Interface}}
	m.ModuleOrder = append(m.ModuleOrder, "files", "app")
	if err := writeYAMLAtomic(filepath.Join(artifact, "deployment.yml"), m, 0600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	outcome, err := createBackup(workspace, &backupPlan{Mode: backupModeCopy, Dest: dest}, backupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	backup, all, err := selectBackup(dest, outcome.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	s.workspace = t.TempDir()
	if err := ensureRuntimeLayout(stateDir(s.workspace)); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreBackup(s.workspace, dest, backup, all, false); err != nil {
		t.Fatal(err)
	}
	progress = filepath.Join(instanceRoots(s.workspace, "app", id)[0], "progress")
	root := filepath.Join(dataDir(s.workspace), ".user-instances", "app")
	reg, err := readInstanceRegistry(root, "app")
	if err != nil || reg.People[anchor].Stage != "directory" {
		t.Fatal("restored route ready before preparation", err)
	}
	if err := reset(); err != nil {
		t.Fatal(err)
	}
	allowed = false
	if _, err := visit(); err == nil || len(credentials) != 1 {
		t.Fatal("provisioned without authority")
	}
	allowed = true
	if got, err := visit(); err != nil || got != id || len(credentials) != 2 || credentials[0] != credentials[1] {
		t.Fatal("lost original enrollment", err)
	}
	if b, err := os.ReadFile(progress); err != nil || string(b) != "saved" {
		t.Fatal("lost progress")
	}
	if err := os.Remove(filepath.Join(root, "tokens", id+".json")); err != nil {
		t.Fatal(err)
	}
	if reset() == nil {
		t.Fatal("accepted missing token")
	}
	if _, err = visit(); err == nil || len(credentials) != 2 {
		t.Fatal("reprovisioned without original token")
	}
	if _, err = os.Lstat(filepath.Join(root, "tokens", id+".json")); !os.IsNotExist(err) {
		t.Fatal("recreated missing token", err)
	}
	// Losing the ownership record must not turn an existing owner into
	// a first visitor or allow a fresh empty registry to be published.
	registry := filepath.Join(root, "registry.json")
	if err = os.Remove(registry); err != nil {
		t.Fatal(err)
	}
	if reset() == nil {
		t.Fatal("accepted missing registry")
	}
	if _, err = visit(); err == nil || len(credentials) != 2 {
		t.Fatal("claimed instance after registry loss")
	}
	if _, err = os.Lstat(registry); !os.IsNotExist(err) {
		t.Fatal("recreated missing registry", err)
	}
	if b, err := os.ReadFile(progress); err != nil || string(b) != "saved" {
		t.Fatal("damaged retained state")
	}
}
