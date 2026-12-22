package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
)

var errInstanceRegistry = userinstance.ErrRegistry

const registryLimit = userinstance.RegistryLimit

type registryChange struct {
	ExistingOnly             bool
	DashboardStateOnly       bool
	PrepareAnchor, PrepareID string
	Previous, Update         []byte
	TokenAnchor              string
}

func readInstanceRegistry(dir, module string) (userinstance.Registry, error) {
	var registry userinstance.Registry
	f, err := securefs.OpenExistingNamedFileReadOnly(filepath.Join(dir, "registry.json"), "instance registry")
	if err != nil {
		return registry, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, registryLimit+1))
	if err != nil {
		return registry, err
	}
	return userinstance.DecodeRegistry(raw, module)
}

// Only anasd supplies these operations from a verified deployment. Both must
// reconcile existing resources: a crash may follow a successful side effect.
type instanceProvisioning struct {
	identity  func() fileaccess.Result
	engine    *engineRegistration
	current   func(anchor, id string) (bool, error)
	authorize func(context.Context, string) error
	tokenAuth bool
	container func(context.Context, string, string, string) error
	directory func(context.Context, string, string) error
}

// Serialize with apply, backup and other instance mutations. The gateway never
// selects an ID. A failed or interrupted attempt retries with the same ID and
// revalidates the directory before touching a container.
func (s *workspaceManagedInstances) provision(ctx context.Context, module, anchor string, limit int, ops instanceProvisioning) (string, error) {
	if !filepath.IsAbs(s.workspace) || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(anchor) || limit < 1 || ops.authorize == nil || ops.directory == nil || ops.container == nil {
		return "", errInstanceRegistry
	}
	if filepath.Clean(s.workspace) != s.workspace {
		return "", errInstanceRegistry
	}
	unlock, verify, err := acquireManagedRuntimeLock(ctx, s.workspace)
	if err != nil {
		return "", err
	}
	defer unlock()
	return s.provisionLocked(ctx, module, anchor, limit, ops, verify)
}

func (s *workspaceManagedInstances) provisionLocked(ctx context.Context, module, anchor string, limit int, ops instanceProvisioning, verify func() error) (string, error) {
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := verify(); err != nil {
			return err
		}
		return ops.authorize(ctx, anchor)
	}
	if err := check(); err != nil {
		return "", err
	}
	access := func(previous, update []byte) ([]byte, error) {
		if verify() != nil {
			return nil, errInstanceRegistry
		}
		body, err := registryAccess(ctx, s.workspace, module, registryChange{Previous: previous, Update: update})
		if err != nil || verify() != nil {
			return nil, errInstanceRegistry
		}
		return body, nil
	}
	previous, err := access(nil, nil)
	if err != nil {
		return "", err
	}
	registry, err := userinstance.DecodeRegistry(previous, module)
	if err != nil {
		return "", err
	}
	r, ok := registry.People[anchor]
	if r.Disabled {
		return "", errInstanceRegistry
	}
	if ok && (r.TokenDigest != "" && !ops.tokenAuth || ops.tokenAuth && r.TokenDigest == "" && r.Stage != "directory") {
		return "", errInstanceRegistry
	}
	var token string
	loadToken := func() error {
		if !ops.tokenAuth {
			if r.TokenDigest != "" {
				return errInstanceRegistry
			}
			return nil
		}
		if verify() != nil || r.TokenDigest == "" && r.Stage != "directory" {
			return errInstanceRegistry
		}
		raw, err := registryAccess(ctx, s.workspace, module, registryChange{Previous: previous, TokenAnchor: anchor})
		if err != nil || len(raw) != 64 || verify() != nil {
			return userinstance.ErrInstanceToken
		}
		digest := userinstance.TokenDigest(string(raw))
		if r.TokenDigest != "" && digest != r.TokenDigest {
			return userinstance.ErrInstanceToken
		}
		r.TokenDigest = digest
		token = string(raw)
		return nil
	}
	if !ok {
		if len(registry.People) >= limit {
			return "", userinstance.ErrEnrollmentLimit
		}
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return "", err
		}
		r.ID = "u-" + hex.EncodeToString(id[:])
		for _, other := range registry.People {
			if other.ID == r.ID {
				return "", errInstanceRegistry
			}
		}
	} else if r.Stage == "ready" {
		if err := loadToken(); err != nil {
			return "", err
		}
		if ops.current == nil {
			return r.ID, nil
		}
		current, err := ops.current(anchor, r.ID)
		if err != nil {
			return "", err
		}
		if current {
			return r.ID, nil
		}
		// A different deployment must issue its own file receipt. Keep
		// the ID and token and use the same stopped-engine retry path.
	}
	save := func(stage, failure string) error {
		r.Stage, r.Failure = stage, failure
		registry.People[anchor] = r
		raw, err := json.Marshal(registry)
		if err != nil || len(raw) > registryLimit {
			return errInstanceRegistry
		}
		if _, err := access(previous, raw); err != nil {
			return err
		}
		previous = raw
		return nil
	}
	if ops.engine != nil {
		ops.engine.origin = r.Engine
		ops.engine.checkpoint = func(origin *userinstance.EngineOrigin) error {
			r.Engine = origin
			ops.engine.origin = origin
			return save("container", "")
		}
	}
	for _, step := range []struct {
		name string
		run  func(context.Context, string, string) error
	}{
		{"directory", func(ctx context.Context, anchor, id string) error {
			if err := ops.directory(ctx, anchor, id); err != nil {
				return err
			}
			if err := check(); err != nil {
				return err
			}
			return loadToken()
		}}, {"container", func(ctx context.Context, anchor, id string) error { return ops.container(ctx, anchor, id, token) }},
	} {
		if err := save(step.name, ""); err != nil {
			return "", err
		}
		if err := check(); err != nil {
			return "", err
		}
		if err := step.run(ctx, anchor, r.ID); err != nil {
			// Never persist provider diagnostics containing paths or credentials.
			return "", errors.Join(err, save(step.name, step.name+"_failed"))
		}
	}
	if err := check(); err != nil {
		return "", err
	}
	if err := save("ready", ""); err != nil {
		return "", err
	}
	return r.ID, nil
}

// serviceConfig builds the fixed part of a per-instance Compose service.
// Only the controller can supply a persisted instance ID. No path, flags or
// resource limits are copied from the caller's request.
func (s *workspaceManagedInstances) serviceConfig(module, id string, u *deployment.UserInstanceTemplate) (map[string]any, error) {
	if !filepath.IsAbs(s.workspace) || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidID(id) || u.Validate() != nil {
		return nil, errInstanceRegistry
	}
	state := filepath.Join(dataDir(s.workspace), ".user-instances", module, "instances", id)
	service := map[string]any{
		"image":        u.Image,
		"mem_limit":    u.MemoryBytes,
		"cpus":         float64(u.CPUMillis) / 1000,
		"security_opt": []string{"no-new-privileges:true"},
		"cap_drop":     []string{"ALL"},
		"volumes":      []map[string]any{{"type": "bind", "source": state, "target": u.StateTarget, "bind": map[string]bool{"create_host_path": false}}},
	}
	if len(u.Command) > 0 {
		service["command"] = append([]string(nil), u.Command...)
	}
	return service, nil
}

// registryLocal runs only as the workspace owner, with the daemon holding the
// workspace lock. Changes must still match the last snapshot read by the daemon.
func registryLocal(workspace, module string, change registryChange) ([]byte, error) {
	previous, update := change.Previous, change.Update
	if !deployment.ValidManagedInstanceID(module) {
		return nil, errInstanceRegistry
	}
	info, err := os.Lstat(workspace)
	if err != nil || !info.IsDir() || securefs.ValidateCurrentOwner(info, "workspace") != nil {
		return nil, errInstanceRegistry
	}
	for _, parent := range []string{dataDir(workspace), filepath.Join(dataDir(workspace), ".user-instances")} {
		info, err := os.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil || !info.IsDir() || securefs.ValidateCurrentOwner(info, "instance state") != nil {
			return nil, errInstanceRegistry
		}
	}
	dir := filepath.Join(dataDir(workspace), ".user-instances", module)
	if change.ExistingOnly {
		info, err := os.Lstat(dir)
		if err != nil || securefs.ValidateDirectoryInfo(info, "instance registry") != nil {
			return nil, errInstanceRegistry
		}
	}
	d, created, err := securefs.OpenDirectory(dir, "instance registry")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	if err := securefs.SyncCreatedDirectoryEntries(created); err != nil {
		return nil, err
	}
	registry, err := readInstanceRegistry(dir, module)
	if errors.Is(err, os.ErrNotExist) && len(created) > 0 && len(update) == 0 && !change.ExistingOnly {
		registry = userinstance.Registry{Module: module, People: map[string]userinstance.Record{}}
		empty, _ := json.Marshal(registry)
		if err := securefs.ReplaceFile(dir, "registry.json", empty); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, errInstanceRegistry
	}

	body, err := json.Marshal(registry)
	if err != nil || securefs.VerifyOpenDirectory(d, dir, "instance registry") != nil {
		return nil, errInstanceRegistry
	}
	if change.PrepareAnchor != "" || change.PrepareID != "" || change.DashboardStateOnly {
		r, ok := registry.People[change.PrepareAnchor]
		if !ok || r.ID != change.PrepareID || r.Stage != "container" || r.Failure != "" || r.TokenDigest == "" || change.TokenAnchor != "" || len(previous)+len(update) != 0 {
			return nil, errInstanceRegistry
		}
		if change.DashboardStateOnly {
			// A per-instance configs directory means a guarded engine with
			// a file-access receipt to the staged restore verifier.
			parent := filepath.Join(dir, "instances")
			for _, path := range []string{parent, filepath.Join(parent, r.ID)} {
				f, created, err := securefs.OpenDirectory(path, "dashboard state")
				if err != nil {
					return nil, err
				}
				err = securefs.SyncCreatedDirectoryEntries(created)
				f.Close()
				if err != nil {
					return nil, err
				}
			}
			return nil, nil
		}
		return prepareInstanceObjects(workspace, module, r.ID)
	}
	if anchor := change.TokenAnchor; anchor != "" {
		r, ok := registry.People[anchor]
		if !ok || len(update) != 0 || !bytes.Equal(previous, body) {
			return nil, errInstanceRegistry
		}
		read := userinstance.ReadToken
		if r.TokenDigest == "" && r.Stage == "directory" {
			read = userinstance.EnsureToken
		}
		token, err := read(filepath.Join(dir, "tokens"), module, anchor, r.ID)
		return []byte(token), err
	}
	if len(update) == 0 {
		return body, nil
	}
	if !bytes.Equal(previous, body) {
		return nil, errInstanceRegistry
	}
	if _, err := userinstance.DecodeRegistry(update, module); err != nil {
		return nil, err
	}
	return nil, securefs.ReplaceFile(dir, "registry.json", update)
}

// The controller must exist in the rendered Compose document. The template
// itself must not start as an ordinary service when the Module starts.
func validateInstanceController(mod Module, dir string) error {
	u := mod.UserInstance
	if u.Validate() != nil || !mod.IdentityAppGroup || mod.RuntimeType != "compose" {
		return deployment.ErrUserInstance
	}
	services, doc, err := temporaryComposeServices(filepath.Join(dir, mod.ComposeFile))
	if err != nil || services[u.Controller] == nil || services[u.Service] != nil || temporaryMappingValue(doc.Content[0], "include") != nil {
		return deployment.ErrUserInstance
	}
	if u.Guard != nil {
		helper := services[u.Guard.PreparationService]
		if validateFilePreparationService(helper) != nil {
			return deployment.ErrUserInstance
		}
		for i := 0; i < len(helper.Content); i += 2 {
			switch helper.Content[i].Value {
			case "image", "pull_policy", "entrypoint", "command", "user", "read_only", "restart", "network_mode", "cap_drop", "cap_add", "security_opt", "pids_limit", "mem_limit":
			default:
				return deployment.ErrUserInstance
			}
		}
		image := temporaryMappingValue(helper, "image")
		// Compose v2.21 run lacks --pull. Require the same restriction in the frozen service.
		pull := temporaryMappingValue(helper, "pull_policy")
		if image == nil || image.Value != u.Image || pull == nil || pull.Kind != yaml.ScalarNode || pull.Value != "never" {
			return deployment.ErrUserInstance
		}
	}
	return nil
}
