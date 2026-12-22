package main

import (
	"encoding/json"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/deployment"
)

func TestAutomaticInstanceTemplate(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires workspace owner")
	}
	r := fixture(t)
	r.Env["ANAS_USER_INSTANCE_TEMPLATE"] = "1"
	r.Phase = "calculate"
	calculated, err := handle(r)
	if err != nil || len(calculated.Secrets) != 0 {
		t.Fatal("calculate", err)
	}
	r.Phase = "render_env"
	out, err := handle(r)
	if err != nil {
		t.Fatal(err)
	}
	raw := out.Files["user-instance.json"]
	var u deployment.UserInstanceTemplate
	if len(out.Files) != 2 || actionabi.DecodeTypedObject([]byte(raw), &u) != nil || u.Validate() != nil || u.DefaultPolicy != "background" || len(u.Overrides) != 2 || strings.Contains(raw, "apiToken\\\"") {
		t.Fatal("bad template")
	}
	c, err := readConfig(r.Env)
	if err != nil {
		t.Fatal(err)
	}
	if u.MaxRunningUsers != int(c.MaxRunningUsers) || u.MaxRunningUsers == 0 {
		t.Fatal("running capacity not frozen")
	}
	for _, user := range c.Users {
		profile := u.ForAnchor(user.Anchor)
		want := user.Overrides.Apply(c.DefaultUserPolicy)
		if profile.MemoryBytes != want.MemoryLimitBytes || profile.Guard.QuotaBytes != want.StorageQuotaBytes || len(profile.Files) != len(user.DownloadTargets()) {
			t.Fatal("profile")
		}
		files, err := profile.PrivateConfig(strings.Repeat("b", 64))
		var engine struct {
			Token    string `json:"apiToken"`
			Download struct {
				Max int64 `json:"maxRunning"`
			} `json:"downloadConfig"`
		}
		if err != nil || json.Unmarshal(files["config.json"], &engine) != nil || engine.Token != strings.Repeat("b", 64) || engine.Download.Max != want.MaxRunningTasks {
			t.Fatal("engine settings")
		}
	}
	if !strings.Contains(out.Files["docker-compose.yml"], "/run/anas/instance-tokens") || strings.Contains(out.Files["docker-compose.yml"], "engine_") {
		t.Fatal("gateway mounts")
	}
	id := "u-" + strings.Repeat("a", 32)
	r.Env["ANAS_MANAGED_INSTANCE_ORIGINS"] = `{"` + id + `":{"deployment":"previous","artifact":"original"}}`
	r.Phase = "runtime_restore"
	if _, err = handle(r); err != nil {
		t.Fatal("restore", err)
	}
	body, err := os.ReadFile(filepath.Join(r.Env["DATA_PATH"], "gopeed/configs/controller/config.json"))
	var cfg struct {
		Retained map[string]string `json:"retained_bindings"`
	}
	if err != nil || json.Unmarshal(body, &cfg) != nil || cfg.Retained[id] != "previous" {
		t.Fatal("retained receipt", err)
	}
	r.Env["ANAS_MANAGED_INSTANCE_ORIGINS"] = `{"unknown":{"deployment":"previous","artifact":"original"}}`
	if _, err = handle(r); err == nil {
		t.Fatal("invalid origin accepted")
	}
}

func TestDisabledOverrideBlocksAdmissionOnly(t *testing.T) {
	c, err := readConfig(fixture(t).Env)
	if err != nil {
		t.Fatal(err)
	}
	for name, user := range c.Users {
		user.Enabled = false
		c.Users[name] = user
		u, err := engineTemplate(c, "")
		if err != nil || u.AllowsAnchor(user.Anchor) || !u.AllowsAnchor("33333333-3333-4333-8333-333333333333") || u.AllowsAnchor("") {
			t.Fatal("incorrect admission", err)
		}
		if u.ForAnchor(user.Anchor).Validate() != nil {
			t.Fatal("disabled instance cannot be stopped")
		}
		return
	}
	t.Fatal("no test user")
}

func TestGopeedImageRevision(t *testing.T) {
	var manifest struct {
		Version  string `yaml:"version"`
		Revision int    `yaml:"revision"`
	}
	data, err := os.ReadFile("../module.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("anas-gopeed:%s-r%d", manifest.Version, manifest.Revision)
	compose, err := os.ReadFile("../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if gopeedImage != want || !strings.Contains(string(compose), "/"+want+"\n") {
		t.Fatalf("image must match %s in both Hook and Compose", want)
	}
}
