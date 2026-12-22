package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
)

type instanceObjects struct {
	Directories [3]fileaccess.ObjectReference
	GID         uint32
}

func instanceRoots(workspace, module, id string) [3]string {
	data := filepath.Join(dataDir(workspace), ".user-instances", module)
	return [3]string{filepath.Join(data, "instances", id), filepath.Join(data, "configs", id), filepath.Join(stateDir(workspace), "runtime-state", "shared", module, "communications", id)}
}

// Invoked as the verified workspace owner. The gateway's communications
// directory is established during apply, before any engine can be requested.
func prepareInstanceObjects(workspace, module, id string) ([]byte, error) {
	absolute, err := filepath.Abs(workspace)
	if err != nil || os.Getegid() <= 0 {
		return nil, fileaccess.ErrInvalid
	}
	roots := instanceRoots(absolute, module, id)
	ipc := filepath.Dir(roots[2])
	canonical, err := filepath.EvalSymlinks(ipc)
	if err != nil || canonical != ipc {
		return nil, fileaccess.ErrUnverified
	}
	info, err := os.Lstat(ipc)
	if err != nil || securefs.ValidateDirectoryInfo(info, "communications") != nil {
		return nil, fileaccess.ErrUnverified
	}
	objects, err := prepareFileApplicationRoots(roots)
	if err != nil {
		return nil, err
	}
	return json.Marshal(instanceObjects{Directories: objects, GID: uint32(os.Getegid())})
}

func (s *workspaceManagedInstances) prepareGuardedEngine(ctx context.Context, a *app, mod Module, anchor, id string, set fileaccess.RuntimeSet, files map[string][]byte) error {
	u := mod.UserInstance
	if u.Validate() != nil || u.Guard == nil || set.Validate() != nil || len(files) == 0 {
		return fileaccess.ErrInvalid
	}
	env := a.moduleEnv(mod.SourceDir)
	project, err := composeProjectName(mod.Name, env)
	if err != nil || a.requireFileInstanceStopped(env, project, set.Service) != nil {
		return fileaccess.ErrUnverified
	}
	raw, err := registryAccess(ctx, s.workspace, mod.Name, registryChange{PrepareAnchor: anchor, PrepareID: id})
	var objects instanceObjects
	if err != nil || json.Unmarshal(raw, &objects) != nil {
		return fileaccess.ErrUnverified
	}
	roots := instanceRoots(s.workspace, mod.Name, id)
	plan := fileaccess.ApplicationPlan{Schema: fileaccess.ApplicationSchema, Instance: id, Runtime: set, ControllerGID: objects.GID, State: objects.Directories[0], Config: objects.Directories[1], IPC: objects.Directories[2], Files: files}
	if err := plan.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(plan)
	if err != nil {
		return fileaccess.ErrInvalid
	}
	args := []string{"run", "--rm", "--no-deps", "--no-TTY"}
	for i, target := range []string{"/state", "/config", "/ipc"} {
		args = append(args, "--volume", roots[i]+":"+target+":rw")
	}
	args = append(args, u.Guard.PreparationService)
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	var out managedOutputBuffer
	err = a.compose.RunFileInputContext(ctx, mod.SourceDir, project, mod.ComposeFile, a.commandEnvironment(nil), body, &out, args...)
	if err := fileApplicationPreparationResult(out.Bytes(), err); err != nil {
		return err
	}
	receipt, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(roots[1], "runtime-binding.json"))
	if err != nil || !reflect.DeepEqual(receipt, set) {
		return fileaccess.ErrUnverified
	}
	return nil
}

// Apply initializes only the controller mounts and empty registry. Creating
// tokens or instance directories still requires an authorized first visit.
func (a *app) prepareInstanceController(mod Module) error {
	if os.Geteuid() == 0 || os.Getegid() == 0 || mod.UserInstance.Validate() != nil || mod.UserInstance.Guard == nil && mod.UserInstance.OIDC == nil || stateDir(a.workspace) != a.base {
		return fileaccess.ErrInvalid
	}
	raw, err := registryLocal(a.workspace, mod.Name, registryChange{})
	if err != nil {
		return err
	}
	registry, err := userinstance.DecodeRegistry(raw, mod.Name)
	if err != nil || len(registry.People) > mod.UserInstance.MaxUsers {
		return errInstanceRegistry
	}
	tokens := filepath.Join(dataDir(a.workspace), ".user-instances", mod.Name, "tokens")
	for anchor, r := range registry.People {
		if r.Stage == "deleting" || r.TokenDigest == "" && r.Stage == "directory" {
			continue
		}
		token, err := userinstance.ReadToken(tokens, mod.Name, anchor, r.ID)
		if err != nil || userinstance.TokenDigest(token) != r.TokenDigest {
			return userinstance.ErrInstanceToken
		}
	}
	for _, dir := range []string{tokens, filepath.Join(dataDir(a.workspace), ".user-instances", mod.Name, "configs"), filepath.Join(a.base, "runtime-state", "shared", mod.Name, "communications")} {
		d, created, err := securefs.OpenDirectory(dir, "instance controller")
		if err != nil {
			return err
		}
		d.Close()
		if err := securefs.SyncCreatedDirectoryEntries(created); err != nil {
			return err
		}
	}
	return nil
}
