package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Emulate only the Compose child. Use the normal request decoder and result
// parser so a missing group requirement or wrong operation cannot pass.
func TestUserInstanceFileProviderProcess(t *testing.T) {
	if os.Getenv("INSTANCE_FILE_FIXTURE") != "1" {
		return
	}
	req, err := fileaccess.ParseRequest([]byte(os.Getenv(fileAccessRequestEnv)))
	if err != nil || !req.Context.RequireApplicationGroup || req.Spec.Actor != fileAccessTestAnchor {
		os.Exit(90)
	}
	op := os.Args[len(os.Args)-1]
	mode := os.Getenv("INSTANCE_FILE_MODE")
	stage := fileaccess.StagePrepared
	switch op {
	case "inspect-identity":
		if req.Context.ResourceID != "instance_identity" || mode == "denied" {
			os.Exit(91)
		}
		stage = fileaccess.StageIdentityResolved
	case "ensure", "inspect":
		if req.Context.ResourceID == "instance_identity" {
			os.Exit(92)
		}
	default:
		os.Exit(93)
	}
	result := fileAccessTestResult(req, stage, os.Getenv(fileAccessProviderRootEnv))
	if mode == "remap" && op == "ensure" {
		result.Identity.UID++
	}
	if mode == "groups" || mode == "groups-replaced" {
		result.Identity.Groups = []uint32{21201}
	}
	if (mode == "replaced" || mode == "groups-replaced") && op == "inspect" {
		result.Binding.Inode++
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		os.Exit(94)
	}
	os.Exit(0)
}

func TestUserInstanceFileProvisioning(t *testing.T) {
	a, _ := fileAccessTestApp(t)
	fileAccessTestOwner(t, a)
	a.env["INSTANCE_FILE_FIXTURE"] = "1"
	a.compose.Bin = []string{os.Args[0], "-test.run=^TestUserInstanceFileProviderProcess$", "--"}
	const module = "sample_editor"
	mod := a.reg[module]
	mod.UserInstance = &deployment.UserInstanceTemplate{Controller: "gateway", Service: "engine", Image: "example:1", StateTarget: "/state", Socket: "/run/editor/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle", Policies: []string{"idle"}, MemoryBytes: 128 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60, Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "documents", Access: "read_write", Target: "/documents"}}}
	a.reg[module] = mod
	ops := a.reg["sample_files"].ContractProviders[0].Operations
	for key, command := range map[string]string{"ensure": "ensure", "inspect_identity": "inspect-identity"} {
		op := ops["inspect"]
		op.Command = []string{op.Command[0], command}
		ops[key] = op
	}
	s := workspaceManagedInstances{workspace: a.workspace}
	dir := filepath.Join(dataDir(a.workspace), ".user-instances", module)
	var created int
	var receipt fileaccess.RuntimeSet
	run := func(mode string) (string, error) {
		a.env["INSTANCE_FILE_MODE"] = mode
		uid, err := a.fileControllerUID()
		if err != nil {
			t.Fatal(err)
		}
		steps, err := a.instanceFileProvisioning(module, fileAccessTestDeployment, uid, func(ctx context.Context) error { return ctx.Err() }, func(ctx context.Context, id, token string, set fileaccess.RuntimeSet) error {
			if len(token) != 64 {
				t.Fatal("missing token")
			}
			created++
			receipt = set
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return s.provision(t.Context(), module, fileAccessTestAnchor, 1, steps)
	}
	if id, err := run("denied"); err == nil || id != "" {
		t.Fatal("denied user registered")
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal("denied attempt touched registry")
	}
	var allocated string
	for _, tc := range []struct{ mode, stage string }{{"remap", "directory"}, {"replaced", "container"}} {
		if id, err := run(tc.mode); err == nil || id != "" || created != 0 {
			t.Fatal("unsafe creation", tc.mode)
		}
		registry, err := readInstanceRegistry(dir, module)
		if err != nil {
			t.Fatal(err)
		}
		r := registry.People[fileAccessTestAnchor]
		if r.Failure != tc.stage+"_failed" || allocated != "" && allocated != r.ID {
			t.Fatal("wrong recovery state", r)
		}
		allocated = r.ID
	}
	id, err := run("ok")
	if err != nil || id != allocated || created != 1 || receipt.Validate() != nil {
		t.Fatalf("retry %q: %v, calls=%d", id, err, created)
	}
	m := &deployment.Manifest{APIVersion: deployment.UserInstanceManifestAPIVersion, ID: fileAccessTestDeployment, Bindings: a.resolvedBindings, Modules: map[string]deployment.Module{module: {RuntimeType: "compose", UserInstance: mod.UserInstance}, "sample_files": {Providers: a.reg["sample_files"].ContractProviders}}}
	if !receiptOwnedBy(receipt, module, fileAccessTestAnchor, receipt.Service, receipt.ControllerUID) ||
		receiptOwnedBy(receipt, module, fileAccessTestAnchor, "other", receipt.ControllerUID) ||
		receiptOwnedBy(receipt, module, "33333333-3333-3333-3333-333333333333", receipt.Service, receipt.ControllerUID) ||
		receiptOwnedBy(receipt, module, fileAccessTestAnchor, receipt.Service, receipt.ControllerUID+1) {
		t.Fatal("receipt refresh identity")
	}
	verify := func(person, instance string) error {
		return userinstance.VerifyFileReceipt(m, module, person, instance, receipt.ControllerUID, receipt)
	}
	if verify(fileAccessTestAnchor, id) != nil || verify("33333333-3333-3333-3333-333333333333", id) == nil || verify(fileAccessTestAnchor, "u-00000000000000000000000000000000") == nil {
		t.Fatal("receipt ownership check")
	}
	service, err := s.fileServiceConfig(m, module, fileAccessTestAnchor, id, receipt.ControllerUID, receipt, a.env[fileAccessProviderRootEnv])
	if err != nil || service["user"] != "21101:20513" {
		t.Fatal("wrong service identity", err)
	}
	volumes := service["volumes"].([]map[string]any)
	if len(volumes) != 2 || volumes[1]["target"] != "/documents" || volumes[1]["source"] != receipt.Bindings[0].Result.Binding.Source || volumes[1]["read_only"] != false || volumes[1]["bind"].(map[string]bool)["create_host_path"] {
		t.Fatal("unsafe file projection")
	}
	if _, err := s.fileServiceConfig(m, module, fileAccessTestAnchor, id, receipt.ControllerUID, receipt, "/other"); err == nil {
		t.Fatal("unapproved provider root")
	}
	for _, mode := range []string{"groups", "groups-replaced", "ok"} {
		a.env["INSTANCE_FILE_MODE"] = mode
		err := a.verifyInstanceFiles(module, m.ID, fileAccessTestAnchor, id, receipt.ControllerUID, receipt)
		if (err == nil) != (mode == "ok") || (err == errInstanceGroupsChanged) != (mode == "groups") {
			t.Fatal("incorrect group refresh classification", mode, err)
		}
	}
	// Only an explicit per-instance origin may carry the old receipt.
	u := m.Modules[module]
	u.UserInstance = u.UserInstance.Clone()
	u.UserInstance.Guard = &deployment.UserInstanceGuard{FileTarget: "/documents", PreparationService: "prepare", MinFreeBytes: 1, PidsLimit: 32}
	u.InstanceOrigins = map[string]deployment.InstanceOrigin{id: {Deployment: m.ID, Artifact: "original"}}
	old := m.Modules[module]
	m.Modules[module] = u
	m.ID = "replacement"
	if err := verify(fileAccessTestAnchor, id); err != nil {
		t.Fatal("sealed prior receipt", err)
	}
	u.InstanceOrigins[id] = deployment.InstanceOrigin{Deployment: "different", Artifact: "original"}
	if verify(fileAccessTestAnchor, id) == nil {
		t.Fatal("accepted unrelated receipt")
	}
	m.ID = fileAccessTestDeployment
	m.Modules[module] = old
	receipt.Bindings[0].Request.Context.RequireApplicationGroup = false
	receipt.Bindings[0].Result.Context.RequireApplicationGroup = false
	if receipt.Validate() != nil || verify(fileAccessTestAnchor, id) == nil {
		t.Fatal("legacy authorization accepted")
	}
	if id, err := run("denied"); err == nil || id != "" || created != 1 {
		t.Fatal("revoked user reused a ready binding")
	}
}

func TestUserInstanceMaintenanceBlocksRegistration(t *testing.T) {
	a, _ := fileAccessTestApp(t)
	s := workspaceManagedInstances{workspace: a.workspace}
	if err := os.MkdirAll(configTransactionDirectory(a.workspace), 0700); err != nil {
		t.Fatal(err)
	}
	checked := false
	id, err := s.provisionActiveFileInstance(t.Context(), "sample_editor", fileAccessTestAnchor, func(context.Context) error { checked = true; return nil }, func(*deployment.UserInstanceTemplate, string) (map[string][]byte, error) {
		t.Fatal("unexpected creation")
		return nil, nil
	})
	if !checked || id != "" || err == nil {
		t.Fatal(checked, id, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir(a.workspace), ".user-instances")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
