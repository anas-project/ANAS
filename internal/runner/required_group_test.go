package runner

import (
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/deployment"
)

func TestRequiredAppGroupSurvivesGlobalFilter(t *testing.T) {
	source, err := loadModuleManifest(filepath.Join(repoRoot(t), "modules", "samba_dc"), "samba_dc")
	if err != nil {
		t.Fatal(err)
	}
	provider := Module{Name: "samba_dc", IdentityGroupCatalog: true, IdentityGroupsFrom: "SAMBA_DC_REGISTERED_GROUPS"}
	for _, d := range source.IdentityGroups {
		if d.Name == "APP_all" {
			provider.IdentityGroups = append(provider.IdentityGroups, d)
		}
	}
	for _, filter := range []string{"true", "false"} {
		a := &app{cfg: &config.File{}, order: []string{"samba_dc", "demo", "other"}, reg: map[string]Module{
			"samba_dc": provider,
			"demo":     {Name: "demo", IdentityAppGroup: true, IdentityRequireAppGroup: true},
			"other":    {Name: "other", IdentityAppGroup: true},
		}, env: map[string]string{"SAMBA_DC_APP_FILTER": filter, "SAMBA_DC_BASE_APP_DN": "OU=Apps,OU=Groups,DC=example"}, envOwner: map[string]string{"SAMBA_DC_BASE_APP_DN": "samba_dc", "SAMBA_DC_APP_FILTER": "samba_dc"}}
		a.publishIAMEnv(a.order)
		if a.env[envIdentityRequiredAppClients] != "demo" || a.env[envIdentityAppClients] != "demo,other" {
			t.Fatal("wrong application group scope")
		}
		if err := a.prepareIdentityGroupCatalog(); err != nil {
			t.Fatal(err)
		}
		want := "APP_all,APP_demo"
		if filter == "true" {
			want += ",APP_other"
		}
		if got := a.env["SAMBA_DC_REGISTERED_GROUPS"]; got != want {
			t.Fatalf("filter %s: got %q want %q", filter, got, want)
		}
	}
}

func TestUserInstanceFileAccessRequiresGroup(t *testing.T) {
	req := fileAccessTestResource()
	a := &app{reg: map[string]Module{req.Consumer: {UserInstance: &deployment.UserInstanceTemplate{}}}}
	expected, err := a.scopedFileAccessRequest(req, fileAccessTestDeployment)
	if err != nil || !expected.Context.RequireApplicationGroup {
		t.Fatalf("missing application group check: %v", err)
	}
	old, err := fileAccessRequest(req, fileAccessTestDeployment)
	if err != nil {
		t.Fatal(err)
	}
	result := fileAccessTestResult(old, "identity_resolved", "")
	if result.Validate(old) != nil || result.Validate(expected) == nil {
		t.Fatal("unscoped result accepted for scoped request")
	}
}

func TestUserInstanceFrozenFileRequests(t *testing.T) {
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "engine", Image: "example:1", StateTarget: "/state", Socket: "/run/gopeed/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle", Policies: []string{"idle"}, MemoryBytes: 128 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60, Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}, {Scope: "shared", Purpose: "downloads", Access: "read_only", Target: "/public"}}}
	a := &app{reg: map[string]Module{"gopeed": {UserInstance: u}}, resolvedBindings: map[string]map[string]string{"gopeed": {"file_access": "samba_fs", "file_access.interface": "local_posix"}}}
	const id = "u-1234567890abcdef1234567890abcdef"
	reqs, err := a.instanceFileRequests("gopeed", fileAccessTestDeployment, fileAccessTestAnchor, id)
	if err != nil || len(reqs) != 2 {
		t.Fatal("expansion", err)
	}
	for i, r := range reqs {
		req, err := a.scopedFileAccessRequest(r, fileAccessTestDeployment)
		if err != nil || req.Spec != u.Files[i].Spec(fileAccessTestAnchor, "engine_"+id[2:]) || req.Context.Provider != "samba_fs" || !req.Context.RequireApplicationGroup {
			t.Fatal("unexpected provider scope", err)
		}
	}
	if _, err := a.instanceFileRequests("gopeed", fileAccessTestDeployment, "alice", id); err == nil {
		t.Fatal("accepted account label")
	}
	delete(a.resolvedBindings, "gopeed")
	if _, err := a.instanceFileRequests("gopeed", fileAccessTestDeployment, fileAccessTestAnchor, id); err == nil {
		t.Fatal("accepted absent binding")
	}
}
