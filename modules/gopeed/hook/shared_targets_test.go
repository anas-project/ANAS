package main

// TEST_CASES: GPD-T-034
import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func TestHookSharedTargetsAreFrozenAndPersonalQuotaRemainsPersonal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("actual non-root Hook workspace")
	}
	for _, mode := range []string{"read_only", "read_write"} {
		t.Run(mode, func(t *testing.T) {
			r := fixture(t)
			r.Phase = "calculate"
			calculated, err := handle(r)
			if err != nil {
				t.Fatal(err)
			}
			r.Secrets, r.Phase = calculated.Secrets, "render_env"
			before, err := handle(r)
			if err != nil {
				t.Fatal(err)
			}
			var users map[string]config.User
			if json.Unmarshal([]byte(r.Env["GOPEED_USERS"]), &users) != nil {
				t.Fatal("fixture users")
			}
			user := users["record_a"]
			user.SharedDownloads = mode
			users["record_a"] = user
			body, _ := json.Marshal(users)
			r.Env["GOPEED_USERS"] = string(body)
			after, err := handle(r)
			if err != nil {
				t.Fatal(err)
			}
			decl, err := fileaccess.ParseDeclaration([]byte(after.Files["file-access.json"]))
			if err != nil {
				t.Fatal(err)
			}
			oldRegistry, _ := deployment.ParseManagedInstances([]byte(before.Files["managed-instances.json"]))
			registry, _ := deployment.ParseManagedInstances([]byte(after.Files["managed-instances.json"]))
			limits, err := deployment.ParseRuntimeLimits([]byte(after.Files["runtime-limits.json"]))
			if err != nil || before.Files["runtime-limits.json"] != after.Files["runtime-limits.json"] || !reflect.DeepEqual(oldRegistry.Instances, registry.Instances) {
				t.Fatal("shared target changed personal quota or identity", err)
			}
			for _, instance := range decl.Instances {
				personal := instance.Resources[0].Spec
				want := 1
				changed := personal.Actor == user.Anchor
				if changed {
					want = 2
				}
				if len(instance.Resources) != want || personal.Scope != "personal" || personal.Target != config.PersonalDownloadTarget || limits.Instances[instance.ID].FileTarget != config.PersonalDownloadTarget || (oldRegistry.ConfigurationDigests[instance.ID] != registry.ConfigurationDigests[instance.ID]) != changed {
					t.Fatal("grant change affected wrong instance or quota target")
				}
				if changed {
					shared := instance.Resources[1].Spec
					if shared.Scope != "shared" || shared.Access != mode || shared.Actor != personal.Actor || shared.Target != config.SharedDownloadTarget || shared.DeletionPolicy != "retain" {
						t.Fatal("shared intent weakened")
					}
				}
			}
			r.Workdir = t.TempDir()
			for name, body := range after.Files {
				if os.WriteFile(filepath.Join(r.Workdir, name), []byte(body), 0600) != nil {
					t.Fatal("frozen fixture")
				}
			}
			r.Phase = "runtime_restore"
			restored, err := handle(r)
			if err != nil {
				t.Fatal(err)
			}
			for _, instance := range decl.Instances {
				targets := (config.User{}).DownloadTargets()
				if len(instance.Resources) == 2 {
					targets = (config.User{SharedDownloads: mode}).DownloadTargets()
				}
				var native struct {
					Paths  []string `json:"whiteDownloadDirs"`
					Config struct {
						Directory string `json:"downloadDir"`
					} `json:"downloadConfig"`
				}
				if json.Unmarshal([]byte(restored.RuntimeFiles["applications/"+instance.ID+"/config.json"]), &native) != nil || !slices.Equal(native.Paths, config.EngineWhitelist(targets)) || native.Config.Directory != config.PersonalDownloadTarget {
					t.Fatal("native target selection differs from frozen authorization")
				}
			}
			user.SharedDownloads = "none"
			users["record_a"] = user
			body, _ = json.Marshal(users)
			r.Env["GOPEED_USERS"] = string(body)
			if _, err := handle(r); err == nil {
				t.Fatal("mutable grant bypassed frozen declaration")
			}
		})
	}
}
