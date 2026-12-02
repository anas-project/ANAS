package gateway

// TEST_CASES: GPD-T-034
import (
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func TestTaskTargetSelectionRejectsUnapprovedAndReadOnly(t *testing.T) {
	for _, mode := range []string{"", "none", "read_only", "read_write"} {
		targets := (config.User{SharedDownloads: mode}).DownloadTargets()
		for _, row := range []struct {
			endpoint, body string
			allowed        bool
		}{
			{"tasks", `{"req":{"url":"https://example.test/a"}}`, true},
			{"tasks", `{"opts":{"path":"/downloads/subdir"}}`, true},
			{"tasks", `{"opts":{"path":"/downloads/1/2/3/4/5/6/7/8"}}`, true},
			{"tasks", `{"opts":{"path":"/downloads/1/2/3/4/5/6/7/8/9"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads/subdir/"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads/./subdir"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads//subdir"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads/sub\\dir"}}`, false},
			{"tasks/batch", `{"reqs":[{"opts":{"path":"/downloads/a/b"}}]}`, true},
			{"tasks", `{"opts":{"path":"/shared-downloads"}}`, mode == "read_write"},
			{"resolve", `{"opts":{"path":"/shared-downloads"}}`, mode == "read_write"},
			{"tasks", `{"opts":{"path":"/shared-downloads/subdir"}}`, mode == "read_write"},
			{"tasks", `{"opts":{"path":"/shared-downloads-other/subdir"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads/../state"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads-other"}}`, false},
			{"tasks", `{"opts":{"path":"/state"}}`, false},
			{"tasks", `{"opts":{"Path":"/state"}}`, false},
			{"tasks", `{"Opts":{"path":"/state"}}`, false},
			{"tasks", `{"opts":{"path":"/downloads","path":"/state"}}`, false},
			{"tasks", `{"opts":{"path":null}}`, false},
			{"tasks/batch", `{"reqs":[{"req":{}},{"opts":{"path":"/shared-downloads"}}]}`, mode == "read_write"},
			{"tasks/batch", `{"opts":{"path":"/downloads"},"reqs":[{"opts":{"path":"/state"}}]}`, false},
		} {
			r := httptest.NewRequest("POST", "/api/v1/"+row.endpoint, strings.NewReader(row.body))
			err := validateTaskTargets(r, targets)
			if (err == nil) != row.allowed {
				t.Fatalf("mode=%q endpoint=%s request=%s error=%v", mode, row.endpoint, row.body, err)
			}
			if err == nil {
				body, _ := io.ReadAll(r.Body)
				if string(body) != row.body {
					t.Fatal("native request rewritten")
				}
			}
		}
	}
}

// The gateway preflight and the native filepath.Match whitelist must accept
// exactly the same folders, or a request passes one check and fails the other.
func TestEngineWhitelistMatchesGatewaySubdirectoryRule(t *testing.T) {
	for _, mode := range []string{"", "read_only", "read_write"} {
		targets := (config.User{SharedDownloads: mode}).DownloadTargets()
		patterns := config.EngineWhitelist(targets)
		for _, selected := range []string{"/downloads", "/downloads/a", "/downloads/a/b/c/d/e/f/g/h", "/downloads/a/b/c/d/e/f/g/h/i",
			"/downloads-x/a", "/shared-downloads", "/shared-downloads/a", "/shared-downloads/a/b/c/d/e/f/g/h/i", "/state", "/"} {
			gateway := false
			for _, target := range targets {
				gateway = gateway || target.Access == "read_write" && target.Contains(selected)
			}
			native := false
			for _, pattern := range patterns {
				match, err := filepath.Match(pattern, selected)
				native = native || match && err == nil
			}
			// Read-only roots stay listed natively for browsing; the gateway and
			// the read-only kernel mount still reject writes there.
			if mode == "read_only" && selected == config.SharedDownloadTarget {
				if gateway || !native {
					t.Fatalf("read-only root mode=%q", mode)
				}
				continue
			}
			if gateway != native {
				t.Fatalf("mode=%q path=%s gateway=%v native=%v", mode, selected, gateway, native)
			}
		}
	}
}
