// TEST_CASES: AUTHUX-T-001
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDirectoryDefaultKeepsAnExplicitRecoveryEntry(t *testing.T) {
	e := map[string]string{"CASDOOR_DOMAIN_FULL": "https://auth.example", "CASDOOR_DB_HOST": "db", "CASDOOR_DB_PORT": "5432", "CASDOOR_DB_USERNAME": "casdoor", "CASDOOR_DB_PASSWORD": "fixture", "CASDOOR_DB_NAME": "casdoor"}
	conf, err := renderAppConf(e)
	if err != nil || !strings.Contains(conf, `defaultApplication = "app-anas-directory"`) {
		t.Fatalf("directory default not rendered: %v", err)
	}
	data, err := renderInitData(casdoorTestEnv())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Organizations []map[string]any }
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Organizations[0]["defaultApplication"] != "app-built-in" || doc.Organizations[1]["defaultApplication"] != "app-anas-directory" {
		t.Fatal("directory and recovery organizations share the wrong application")
	}
	html := portalEntryHTML(`https://portal.example/?x=</script>`)
	if strings.Contains(html, "__ANAS_PORTAL_REDIRECT__") || strings.Count(html, "</script>") != 1 || strings.Contains(html, "__ANAS_PORTAL_URL__") || !strings.Contains(html, `\u003c/script\u003e`) {
		t.Fatal("portal URL escaped the script or was not substituted")
	}
}
