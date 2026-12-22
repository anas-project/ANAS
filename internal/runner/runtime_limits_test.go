package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/privatefiles"
)

// TEST_CASES: FILEACCESS-T-020
func TestFileAccessCurrentGopeedManifestResolvesProvider(t *testing.T) {
	consumer, err := loadModuleManifest(filepath.Join("..", "..", "modules", "gopeed"), "gopeed")
	if err != nil {
		t.Fatal("real Consumer manifest", err)
	}
	provider, err := loadModuleManifest(filepath.Join("..", "..", "modules", "samba_fs"), "samba_fs")
	if err != nil {
		t.Fatal("real Provider manifest", err)
	}
	if consumer.UserInstanceFile != "user-instance.json" || !consumer.IdentityRequireAppGroup || consumer.InstancesFile != "" || consumer.RuntimeLimitsFile != "" || consumer.FileAccessFile != "" || consumer.PrivateFilesFile != "" {
		t.Fatal("wrong runtime declaration")
	}
	var dependency ContractDependency
	for _, candidate := range consumer.RequiresContracts {
		if candidate.Name == fileaccess.Contract {
			dependency = candidate
		}
	}
	if dependency.SelectedBy != "file_access_interface" || dependency.Default != fileaccess.Interface {
		t.Fatal("missing real interface selection")
	}
	a := &app{cfg: &config.File{}, reg: map[string]Module{"gopeed": consumer, "samba_fs": provider}, env: map[string]string{}, resolvedBindings: map[string]map[string]string{}}
	selected, err := a.resolveContractDependency("gopeed", consumer, dependency)
	if err != nil || selected != "samba_fs" || a.resolvedBindings["gopeed"][fileaccess.Contract+".interface"] != fileaccess.Interface {
		t.Fatal("real Provider resolution", selected, err)
	}
	a.env["GOPEED_FILE_ACCESS_INTERFACE"] = "private"
	if _, err := a.resolveContractDependency("gopeed", consumer, dependency); err == nil {
		t.Fatal("unknown interface accepted")
	}
}

// TEST_CASES: FILEACCESS-T-020
func TestRuntimeLimitsRequireCurrentFileIntent(t *testing.T) {
	_, mod, instance := fileAccessDeclaredApp(t)
	decl, err := readFileAccessDeclaration(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil {
		t.Fatal(err)
	}
	mod.FileAccess = decl
	mod.RuntimeLimitsFile = "limits.json"
	limits := &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 1 << 20, Instances: map[string]deployment.InstanceLimits{instance.ID: {Service: instance.Service, FileTarget: "/documents", QuotaBytes: 8192}}}
	raw, _ := json.Marshal(limits)
	if err := os.WriteFile(filepath.Join(mod.SourceDir, "limits.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	frozen, err := readRuntimeLimits(mod, mod.SourceDir, mod.ManagedInstances)
	if err != nil || frozen.Instances[instance.ID].QuotaBytes != 8192 {
		t.Fatal("current file intent not frozen", err)
	}
	value := limits.Instances[instance.ID]
	value.QuotaBytes = 0
	limits.Instances[instance.ID] = value
	if frozen.Instances[instance.ID].QuotaBytes != 8192 {
		t.Fatal("aliased limit state")
	}
	for _, mutate := range []func(*Module){
		func(m *Module) { m.FileAccess = nil },
		func(m *Module) { m.PrivateFiles = &privatefiles.Declaration{Schema: privatefiles.Schema} },
		func(m *Module) {
			m.RuntimeLimits = frozen.Clone()
			v := m.RuntimeLimits.Instances[instance.ID]
			v.Service = "other"
			m.RuntimeLimits.Instances[instance.ID] = v
		},
		func(m *Module) {
			m.RuntimeLimits = frozen.Clone()
			v := m.RuntimeLimits.Instances[instance.ID]
			v.FileTarget = "/other"
			m.RuntimeLimits.Instances[instance.ID] = v
		},
	} {
		bad := mod
		mutate(&bad)
		if _, err := readRuntimeLimits(bad, mod.SourceDir, mod.ManagedInstances); err == nil {
			t.Fatal("limits escaped current file declaration")
		}
	}
}
