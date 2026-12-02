package config

// TEST_CASES: GPD-T-034
import (
	"encoding/json"
	"testing"
)

func TestSharedDownloadsRequireExplicitPerUserGrant(t *testing.T) {
	for _, value := range []any{nil, "none", "read_only", "read_write", "", "rw", "/userdata/Share", true, 1, map[string]any{"access": "read_write"}} {
		m := configObject(t)
		user := m["users"].(map[string]any)["record_a"].(map[string]any)
		if value != nil {
			user["shared_downloads"] = value
		}
		body, _ := json.Marshal(m)
		c, err := Decode(body)
		want := value == nil || value == "none" || value == "read_only" || value == "read_write"
		if (err == nil) != want {
			t.Fatalf("unexpected grant acceptance for %T", value)
		}
		if !want {
			continue
		}
		targets := c.Users["record_a"].DownloadTargets()
		count := 1
		if value == "read_only" || value == "read_write" {
			count = 2
		}
		if len(targets) != count || targets[0].Path != PersonalDownloadTarget || len(c.Users["record_b"].DownloadTargets()) != 1 {
			t.Fatal("grant widened another user or changed private default")
		}
		if count == 2 && (targets[1].Path != SharedDownloadTarget || targets[1].Scope != "shared" || targets[1].Access != value) {
			t.Fatal("host path or access was invented")
		}
	}
}
