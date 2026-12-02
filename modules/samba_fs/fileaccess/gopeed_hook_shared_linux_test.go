//go:build linux

package fileaccess

// TEST_CASES: GPD-T-034
import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

func TestGopeedInstalledHookSharedDownloads(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SHARED_HOOK_TEST") != "1" {
		t.Skip("explicit new current-Hook shared fixture")
	}
	runSambaInstalledSharedMatrix(t, exerciseHookShared)
}

func exerciseHookShared(t *testing.T, root, member, mode, guest string, bindings map[string]access.RuntimeBinding) {
	t.Helper()
	work, err := os.MkdirTemp(root, "hook-")
	if err != nil || os.Chown(work, 1000, 1000) != nil || os.Chmod(work, 0700) != nil {
		t.Fatal("new non-root Hook workspace")
	}
	t.Cleanup(func() { os.RemoveAll(work) })
	raw, err := os.ReadFile("/inputs/gopeed-config.json")
	var fields map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &fields) != nil {
		t.Fatal("current policy fixture")
	}
	users := map[string]config.User{}
	for _, person := range []string{"alice", "bob"} {
		permission := "read_write"
		if bindings[person].Result.Binding.ReadOnly {
			permission = "read_only"
		}
		zero := int64(0)
		users[person] = config.User{Anchor: bindings[person].Result.Identity.Anchor, Enabled: true, Overrides: config.Overrides{StorageQuotaBytes: &zero}, SharedDownloads: permission}
	}
	fields["users"], _ = json.Marshal(users)
	env := map[string]string{"BASE_DOMAIN": "fixture.test", "TRAEFIK_BASE_PORT": "443", "SAMBA_DC_APP_FILTER": "true", "SAMBA_DC_ADMIN_GROUP_NAME": "Domain Admins", "DATA_PATH": work + "/data", "USER_DATA_PATH": root + "/userdata", "ANAS_DEPLOYMENT_ID": "dep-shared-hook", "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": work + "/runtime", "ANAS_TLS_CERTS_DIR": work + "/trust", "ANAS_TLS_TRUST_BUNDLE_NAME": "trust.pem", "ANAS_IAM_BINDING__GOPEED__INTERFACE": "oidc", "ANAS_IAM_BINDING__GOPEED__OIDC_ISSUER_URL": "https://auth.fixture.test/", "ANAS_IAM_BINDING__GOPEED__OIDC_CAEP_EVENTS": "session-revoked"}
	for key, body := range fields {
		value := string(body)
		if len(body) > 0 && body[0] == '"' {
			_ = json.Unmarshal(body, &value)
		}
		env["GOPEED_"+strings.ToUpper(key)] = value
	}
	env["GOPEED_SERVICE_API_CREDENTIALS_DIR"] = work + "/credentials"
	type hookResponse struct {
		Env, Secrets, Files, RuntimeFiles map[string]string
	}
	callHook := func(phase string, secrets map[string]string) hookResponse {
		t.Helper()
		request, _ := json.Marshal(map[string]any{"abi": "anas.module-hook/v1", "module": "gopeed", "phase": phase, "workdir": work, "env": env, "secrets": secrets})
		command := exec.CommandContext(t.Context(), "/inputs/bin/gopeed-hook")
		command.Stdin = bytes.NewReader(request)
		command.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + work}
		command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{1000}}}
		body, err := command.Output()
		var out struct {
			Env          map[string]string `json:"env"`
			Secrets      map[string]string `json:"secrets"`
			Files        map[string]string `json:"files"`
			RuntimeFiles map[string]string `json:"runtime_files"`
		}
		if err != nil || json.Unmarshal(body, &out) != nil {
			t.Fatal("actual non-root Gopeed Hook phase", phase, err)
		}
		return hookResponse{out.Env, out.Secrets, out.Files, out.RuntimeFiles}
	}
	calculated := callHook("calculate", map[string]string{})
	rendered := callHook("render_env", calculated.Secrets)
	for name, body := range rendered.Files {
		if filepath.Base(name) != name || os.WriteFile(filepath.Join(work, name), []byte(body), 0400) != nil || os.Chown(filepath.Join(work, name), 1000, 1000) != nil {
			t.Fatal("freeze exact Hook output")
		}
	}
	restored := callHook("runtime_restore", calculated.Secrets)
	decl, err := access.ParseDeclaration([]byte(rendered.Files["file-access.json"]))
	limits, e := deployment.ParseRuntimeLimits([]byte(rendered.Files["runtime-limits.json"]))
	if err != nil || e != nil || len(decl.Instances) != 2 {
		t.Fatal("exact formal Hook declaration", err, e)
	}
	controllerRaw, err := os.ReadFile(work + "/data/gopeed/configs/controller/config.json")
	controller, e := gateway.Decode(controllerRaw)
	if err != nil || e != nil {
		t.Fatal("current formal controller config", err, e)
	}
	metadata, err := os.ReadFile("/inputs/gopeed-release.json")
	var image struct {
		ID string `json:"image_id"`
	}
	if err != nil || json.Unmarshal(metadata, &image) != nil {
		t.Fatal("original native engine image")
	}
	for _, instance := range decl.Instances {
		if len(instance.Resources) != 2 || limits.Instances[instance.ID].FileTarget != "/downloads" || limits.Instances[instance.ID].QuotaBytes != 0 {
			t.Fatal("shared data was assigned a personal quota or purpose missing")
		}
		person := "alice"
		if instance.Resources[0].Spec.Actor == users["bob"].Anchor {
			person = "bob"
		}
		set := access.RuntimeSet{Schema: access.RuntimeSchema, DeploymentID: env["ANAS_DEPLOYMENT_ID"], Consumer: "gopeed", Service: instance.Service, ControllerUID: 1000}
		for _, intent := range instance.Resources {
			digest, _ := intent.Spec.Digest()
			request, err := access.NewRequest(access.Context{DeploymentID: set.DeploymentID, Consumer: "gopeed", ResourceID: intent.ID, Provider: "samba_fs", BindingVersion: digest}, intent.Spec)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(request)
			share := filepath.Base(filepath.Dir(bindings[person].Result.Binding.Source))
			body, err := sambaInstallDocker(t.Context(), bytes.NewReader(raw), "exec", "-i", "--env=SHARE_DIR_NAME="+share, "--env=SHARE_ACCESS_MODE="+mode, "--env=SHARE_GUEST_READ_ONLY="+guest, member, "/usr/local/bin/anas-samba-file-access", "ensure")
			result, e := access.ParseResult(body, request)
			if err != nil || e != nil {
				t.Fatal("real Provider refused exact Hook resource", person, intent.Spec.Scope, err, e)
			}
			set.Bindings = append(set.Bindings, access.RuntimeBinding{Request: request, Result: result})
		}
		var registration gateway.Instance
		for _, v := range controller.Instances {
			if v.ID == instance.ID {
				registration = v
			}
		}
		if controller.VerifyFileBindings(registration, set, 1000) != nil {
			t.Fatal("formal controller cannot accept actual two-purpose Provider receipts")
		}
		configuration := []byte(restored.RuntimeFiles["applications/"+instance.ID+"/config.json"])
		engine := startConfiguredSharedEngine(t, root, image.ID, person, set, configuration, true)
		if os.WriteFile(engine.ipc+"/source-release", []byte("release"), 0600) != nil {
			t.Fatal("loopback source release")
		}
		for _, target := range []struct {
			path, name string
			binding    access.RuntimeBinding
		}{
			{"/downloads", "hook-personal-" + person + "-" + mode + "-" + guest + ".bin", set.Bindings[0]},
			{"/shared-downloads", "hook-public-" + person + ".bin", set.Bindings[1]},
		} {
			body, err := engine.call("POST", "tasks", map[string]any{"req": map[string]any{"url": "http://127.0.0.1:18080/payload.bin"}, "opts": map[string]any{"path": target.path, "name": target.name}})
			var task string
			if err != nil || json.Unmarshal(body, &task) != nil || task == "" {
				t.Fatal("native task selected fixed purpose", err)
			}
			want := "done"
			if target.binding.Result.Binding.ReadOnly {
				want = "error"
			}
			sharedEngineWait(t, "formal target task result", func() bool { return sharedEngineStatus(t, engine, task) == want })
			name := filepath.Join(target.binding.Result.Binding.Source, target.name)
			if want == "error" {
				if _, err := os.Lstat(name); !os.IsNotExist(err) {
					t.Fatal("formal read-only mount was writable")
				}
				continue
			}
			content, err := os.ReadFile(name)
			st, e := os.Stat(name)
			if err != nil || e != nil || !bytes.Equal(content, sharedGopeedBody()) || st.Sys().(*syscall.Stat_t).Uid != target.binding.Result.Identity.UID {
				t.Fatal("formal target content or actual owner")
			}
			if target.path == "/downloads" && st.Mode().Perm() != 0600 {
				t.Fatal("public grant widened personal data")
			}
		}
		if os.WriteFile(engine.ipc+"/bt-release", []byte("release"), 0600) != nil {
			t.Fatal("private BT source release")
		}
		privateName := "personal-bt-" + mode + "-" + guest + ".bin"
		body, err := engine.call("POST", "tasks", map[string]any{"req": map[string]any{"url": publicBTTorrentURL(privateName)}, "opts": map[string]any{"path": "/downloads"}})
		var privateTask string
		if err != nil || json.Unmarshal(body, &privateTask) != nil || privateTask == "" {
			t.Fatal("personal native BT task", err)
		}
		sharedEngineWait(t, "personal BT did not complete", func() bool { return sharedEngineStatus(t, engine, privateTask) == "done" })
		privatePath := filepath.Join(set.Bindings[0].Result.Binding.Source, privateName)
		privateBytes, err := os.ReadFile(privatePath)
		privateInfo, e := os.Stat(privatePath)
		if err != nil || e != nil || !bytes.Equal(privateBytes, publicBTBody()) || privateInfo.Mode().Perm() != 0600 || privateInfo.Sys().(*syscall.Stat_t).Uid != set.Bindings[0].Result.Identity.UID {
			t.Fatal("BT creation ACL fix widened private files")
		}
		// Even a native caller cannot select another host/private root.
		for _, outside := range []string{"/state", "/downloads/../state", "/etc", "/shared-downloads-other"} {
			_, err := engine.call("POST", "tasks", map[string]any{"req": map[string]any{"url": "http://127.0.0.1:18080/payload.bin"}, "opts": map[string]any{"path": outside, "name": "must-not-write.bin"}})
			if err == nil {
				t.Fatal("native whitelist accepted unapproved path", outside)
			}
		}
		body, err = sambaInstallDocker(context.Background(), nil, "stop", "--time", "5", engine.name)
		if err != nil {
			t.Fatal("guarded engine stop", err, string(body))
		}
		state, _ := sambaInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}}", engine.name)
		if strings.TrimSpace(string(state)) != strconv.Itoa(0) {
			t.Fatal("stopped instance retained a live PID")
		}
	}
	t.Logf("GOPEED_FORMAL_SHARED_TARGETS_VERIFIED mode=%s guest=%s current_hook=true exact_provider_receipts=true private_and_shared=true personal_quota_only=true readonly_denied=true native_path_boundaries=true", mode, guest)
}
