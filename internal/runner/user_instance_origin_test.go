package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceReconcileStoppedEngine(t *testing.T) {
	for _, mode := range []string{"reuse", "retag", "missing-image", "replace", "removed", "replacement-id", "wrong-artifact", "wrong-hash", "running", "pid", "failed-rm", "failed-checkpoint"} {
		t.Run(mode, func(t *testing.T) {
			w := t.TempDir()
			a := &app{workspace: w, restrictedProcessEnvironment: true}
			id, hash := strings.Repeat("a", 64), strings.Repeat("b", 64)
			reg := engineRegistration{origin: &userinstance.EngineOrigin{Artifact: "old", Container: id, Hash: hash}}
			saved := false
			reg.checkpoint = func(origin *userinstance.EngineOrigin) error {
				if origin != nil {
					t.Fatal("unexpected origin")
				}
				if mode == "failed-checkpoint" {
					return errors.New("disk")
				}
				saved = true
				return nil
			}
			c := managedContainerObservation{ImageID: "sha256:" + hash, ID: id, State: "exited", Health: "none", StartedAt: "2026-11-03T00:00:00Z", Labels: map[string]string{"com.docker.compose.project": "anas_demo", "com.docker.compose.service": "engine_a", "com.docker.compose.project.working_dir": filepath.Join(stateDir(w), "deployments/old/modules/demo"), "com.docker.compose.config-hash": hash}}
			next := strings.Repeat("c", 64)
			switch mode {
			case "retag":
				c.ImageID = "sha256:" + next
				next = hash
			case "reuse":
				next = hash
			case "replacement-id":
				c.ID = next
			case "wrong-artifact":
				reg.origin.Artifact = "different"
			case "wrong-hash":
				c.Labels["com.docker.compose.config-hash"] = next
			case "running":
				c.State = "running"
			case "pid":
				c.PID = 1
			case "removed":
				c.ID = ""
			}
			raw, _ := json.Marshal(c)
			script := "#!/bin/sh\ncase \"$1\" in\nps) echo '" + c.ID + "' ;;\ninspect) echo '" + string(raw) + "' ;;\nimage) test '" + mode + "' != missing-image || exit 1; echo 'sha256:" + hash + "' ;;\nrm) echo \"$*\" > '" + w + "/deleted'; test '" + mode + "' != failed-rm ;;\n*) exit 1;;\nesac\n"
			if err := os.WriteFile(filepath.Join(w, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", w+string(os.PathListSeparator)+os.Getenv("PATH"))
			err := a.reconcileStoppedEngine(t.Context(), Module{Name: "demo", UserInstance: &deployment.UserInstanceTemplate{Image: "demo:1"}}, nil, "anas_demo", "engine_a", next, &reg)
			success := mode == "reuse" || mode == "retag" || mode == "replace" || mode == "removed"
			if (err == nil) != success || saved != (mode == "retag" || mode == "replace" || mode == "removed") {
				t.Fatal(err, saved)
			}
			deleted, _ := os.ReadFile(filepath.Join(w, "deleted"))
			want := ""
			if mode == "retag" || mode == "replace" || mode == "failed-rm" || mode == "failed-checkpoint" {
				want = "rm " + id + "\n"
			}
			if string(deleted) != want {
				t.Fatalf("unexpected deletion %q", deleted)
			}
		})
	}
}

func TestUserInstanceOriginRetryAndRestore(t *testing.T) {
	s := &workspaceManagedInstances{workspace: t.TempDir()}
	const anchor = "11111111-1111-1111-1111-111111111111"
	var reg engineRegistration
	old := &userinstance.EngineOrigin{Artifact: "old", Container: strings.Repeat("a", 64), Hash: strings.Repeat("b", 64)}
	var id, token string
	attempts := 0
	ops := instanceProvisioning{tokenAuth: true, engine: &reg, authorize: func(context.Context, string) error { return nil }, directory: func(context.Context, string, string) error { return nil }, current: func(string, string) (bool, error) { return false, nil }, container: func(_ context.Context, _, instance, credential string) error {
		attempts++
		if attempts == 1 {
			id, token = instance, credential
			return reg.checkpoint(old)
		}
		if instance != id || credential != token {
			t.Fatal("identity changed")
		}
		if attempts == 2 {
			if reg.origin == nil || *reg.origin != *old {
				t.Fatal("lost origin")
			}
			if err := reg.checkpoint(nil); err != nil {
				return err
			}
			return errors.New("interrupted after removal")
		}
		if reg.origin != nil {
			t.Fatal("stale container after removal or restore")
		}
		return reg.checkpoint(old)
	}}
	visit := func() error { _, e := s.provision(t.Context(), "app", anchor, 1, ops); return e }
	if visit() != nil || visit() == nil || visit() != nil {
		t.Fatal("reconciliation retry")
	}
	if err := os.MkdirAll(instanceRoots(s.workspace, "app", id)[0], 0700); err != nil {
		t.Fatal(err)
	}
	if err := resetRestoredRegistry(s.workspace, "app", 1); err != nil {
		t.Fatal(err)
	}
	if err := visit(); err != nil {
		t.Fatal(err)
	}
}

func guardedTestTemplate() *deployment.UserInstanceTemplate {
	return &deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "engine", Image: "sample:1", StateTarget: "/state",
		Socket: "/run/app/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle",
		Policies: []string{"idle"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60,
		Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}},
		Guard: &deployment.UserInstanceGuard{PreparationService: "prepare", FileTarget: "/downloads", MinFreeBytes: 1, PidsLimit: 32, ConfigJSON: `{"x":1}`, TokenField: "token"},
	}
}

func TestUserInstanceSelectiveOrigins(t *testing.T) {
	const alice = "11111111-1111-1111-1111-111111111111"
	const bob = "22222222-2222-2222-2222-222222222222"
	u := guardedTestTemplate()
	manifest := func(id string) *deploymentManifest {
		return &deploymentManifest{ID: id, APIVersion: deployment.UserInstanceManifestAPIVersion, Modules: map[string]deploymentModule{"app": {RuntimeType: "compose", UserInstance: u.Clone()}, "files": {RenderDigest: "stable"}}, Bindings: map[string]map[string]string{"app": {fileaccess.Contract: "files"}}}
	}
	current, next := manifest("old"), manifest("next")
	m := next.Modules["app"]
	m.UserInstance.MaxRunningUsers = 1
	m.UserInstance.Overrides = []deployment.InstanceOverride{{Anchor: alice, Files: u.Files, ConfigJSON: u.Guard.ConfigJSON, MemoryBytes: u.MemoryBytes * 2, CPUMillis: u.CPUMillis, PidsLimit: 32}}
	key := "u-" + strings.Repeat("a", 32)
	m.InstanceOrigins = map[string]deployment.InstanceOrigin{key: {Deployment: "old", Artifact: "first"}}
	next.Modules["app"] = m
	if err := deployment.ValidateInstanceOrigins(next); err != nil {
		t.Fatal(err)
	}
	if unchangedUserProfile(current, next, "app", alice) || !unchangedUserProfile(current, next, "app", bob) {
		t.Fatal("one person's change affected the wrong profile")
	}
	next.Modules["files"] = deploymentModule{RenderDigest: "changed"}
	if unchangedUserProfile(current, next, "app", bob) {
		t.Fatal("provider change went unnoticed")
	}
	for _, bad := range []deployment.InstanceOrigin{{Deployment: "next", Artifact: "old"}, {Deployment: "old", Artifact: "../x"}, {Deployment: "../x", Artifact: "old"}} {
		m.InstanceOrigins[key] = bad
		if deployment.ValidateInstanceOrigins(next) == nil {
			t.Fatal("accepted invalid origin")
		}
	}
}
