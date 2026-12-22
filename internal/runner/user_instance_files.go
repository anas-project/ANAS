package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// instanceFileProvisioning is scoped to one locked provisioning attempt. The
// directory authority must agree with the first identity observation before
// every mutation. No static resource record is created for a dynamic instance.
func (a *app) instanceFileProvisioning(module, deploymentID string, controllerUID uint32, grant func(context.Context) error, create func(context.Context, string, string, fileaccess.RuntimeSet) error) (instanceProvisioning, error) {
	u := a.reg[module].UserInstance
	if u.Validate() != nil || len(u.Files) == 0 || grant == nil || create == nil || controllerUID == 0 || controllerUID == ^uint32(0) {
		return instanceProvisioning{}, fileaccess.ErrInvalid
	}
	var first *fileaccess.Result
	var set fileaccess.RuntimeSet
	sameIdentity := func(r fileaccess.Result) bool {
		return first != nil && reflect.DeepEqual(r.Identity, first.Identity) && r.Mapping == first.Mapping
	}
	authorize := func(ctx context.Context, anchor string) error {
		if err := grant(ctx); err != nil {
			return err
		}
		// A new account has neither an instance ID nor a prepared directory.
		// This read-only operation only needs the service template and actor.
		r, err := a.instanceFileRequest(module, deploymentID, anchor, u.Service, "instance_identity", u.Files[0])
		if err != nil {
			return err
		}
		observed, err := a.fileAccessResourceAtDeployment(r, a.artifactRoot, "inspect_identity", false, deploymentID)
		if err != nil {
			return err
		}
		if first == nil {
			first = &observed
		}
		if !sameIdentity(observed) || observed.HomeLabel != first.HomeLabel {
			return fileaccess.ErrUnverified
		}
		return grant(ctx)
	}
	directory := func(ctx context.Context, anchor, id string) error {
		requests, err := a.instanceFileRequests(module, deploymentID, anchor, id)
		if err != nil {
			return err
		}
		set = fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: deploymentID, Consumer: module, ControllerUID: controllerUID}
		for _, r := range requests {
			if err := grant(ctx); err != nil {
				return err
			}
			expected, err := a.scopedFileAccessRequest(r, deploymentID)
			if err != nil {
				return err
			}
			result, err := a.fileAccessResourceAtDeployment(r, a.artifactRoot, "ensure", false, deploymentID)
			if err != nil {
				return err
			}
			if !sameIdentity(result) {
				return fileaccess.ErrUnverified
			}
			set.Service = expected.Spec.Service
			set.Bindings = append(set.Bindings, fileaccess.RuntimeBinding{Request: expected, Result: result})
		}
		return set.Validate()
	}
	container := func(ctx context.Context, anchor, id, token string) error {
		if err := a.verifyInstanceFiles(module, deploymentID, anchor, id, controllerUID, set); err != nil {
			return err
		}
		if err := grant(ctx); err != nil {
			return err
		}
		return create(ctx, id, token, set)
	}
	return instanceProvisioning{identity: func() fileaccess.Result { return *first }, tokenAuth: u.Auth == "token", authorize: authorize, directory: directory, container: container}, nil
}

// A changed group list invalidates the receipt for every caller. Only
// provisioning can replace it, after checking that the engine is stopped.
var errInstanceGroupsChanged = fmt.Errorf("%w: instance groups changed", fileaccess.ErrUnverified)

// Recompute every request from the active template, never from a receipt.
// Both the file authority and actual directory must still match.
func (a *app) verifyInstanceFiles(module, deploymentID, anchor, id string, controllerUID uint32, set fileaccess.RuntimeSet) error {
	if set.Validate() != nil || set.ControllerUID != controllerUID || set.Consumer != module || set.DeploymentID != deploymentID {
		return fileaccess.ErrUnverified
	}
	requests, err := a.instanceFileRequests(module, deploymentID, anchor, id)
	if err != nil || len(requests) != len(set.Bindings) {
		return fileaccess.ErrUnverified
	}
	var changed bool
	var groups []uint32
	for i, r := range requests {
		expected, err := a.scopedFileAccessRequest(r, deploymentID)
		if err != nil || expected != set.Bindings[i].Request {
			return fileaccess.ErrUnverified
		}
		observed, err := a.fileAccessResourceAtDeployment(r, a.artifactRoot, "inspect", false, deploymentID)
		if err != nil || i > 0 && !reflect.DeepEqual(groups, observed.Identity.Groups) {
			return fileaccess.ErrUnverified
		}
		groups = observed.Identity.Groups
		previous := set.Bindings[i].Result
		if !reflect.DeepEqual(previous.Identity.Groups, groups) {
			changed = true
			previous.Identity.Groups = groups
		}
		if err := fileApplicationAuthorizationRecheck(previous, observed, nil); err != nil {
			return err
		}
	}
	if changed {
		return errInstanceGroupsChanged
	}
	return nil
}

// ProvisionWorkspaceInstance accepts only the service scope and verified anchor.
// Private files are assembled from the active deployment under the runtime lock.
func ProvisionWorkspaceInstance(ctx context.Context, workspace, module, anchor string, grant func(context.Context) error) (string, error) {
	s := &workspaceManagedInstances{workspace: workspace}
	return s.provisionActiveFileInstance(ctx, module, anchor, grant, (*deployment.UserInstanceTemplate).PrivateConfig)
}

// provisionActiveFileInstance resolves both services inside the same lock as
// registration. Private files come from the daemon, never the service API caller.
func (s *workspaceManagedInstances) provisionActiveFileInstance(ctx context.Context, module, anchor string, grant func(context.Context) error, render func(*deployment.UserInstanceTemplate, string) (map[string][]byte, error)) (string, error) {
	if ctx == nil || !filepath.IsAbs(s.workspace) || filepath.Clean(s.workspace) != s.workspace || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(anchor) || grant == nil || render == nil {
		return "", fileaccess.ErrInvalid
	}
	unlock, verify, err := acquireManagedRuntimeLock(ctx, s.workspace)
	if err != nil {
		return "", err
	}
	defer unlock()
	check := func(ctx context.Context) error {
		if err := verify(); err != nil {
			return err
		}
		return grant(ctx)
	}
	if err := check(ctx); err != nil {
		return "", err
	}
	a, m, err := s.loadManagedDeployment(ctx, "", true)
	if err != nil {
		return "", err
	}
	if mod := a.reg[module]; mod.UserInstance != nil && mod.UserInstance.OIDC != nil {
		return s.provisionDashboard(ctx, a, m, mod, anchor, check, verify)
	}
	return s.provisionFileLocked(ctx, a, m, module, anchor, check, verify, render, "")
}

// A visit may reconcile an existing engine but cannot allocate an instance
// or refresh unrelated permissions on an arbitrary inspection failure.
func (s *workspaceManagedInstances) provisionFileLocked(ctx context.Context, a *app, m *deployment.Manifest, module, anchor string, check func(context.Context) error, verify func() error, render func(*deployment.UserInstanceTemplate, string) (map[string][]byte, error), existing string) (string, error) {
	if existing != "" {
		raw, err := registryAccess(ctx, s.workspace, module, registryChange{ExistingOnly: true})
		reg, e := userinstance.DecodeRegistry(raw, module)
		if err != nil || e != nil || reg.People[anchor].ID != existing || reg.People[anchor].TokenDigest == "" {
			return "", fileaccess.ErrUnverified
		}
	}
	if err := a.verifyGuardedServices(ctx, m, module); err != nil {
		return "", err
	}
	mod := a.reg[module]
	if !mod.UserInstance.AllowsAnchor(anchor) {
		return "", fileaccess.ErrUnverified
	}
	mod.UserInstance = mod.UserInstance.ForAnchor(anchor)
	a.reg[module] = mod
	provider := a.reg[a.resolvedBindings[module][fileaccess.Contract]]
	uid, err := a.fileControllerUID()
	if err != nil {
		return "", err
	}
	var engine engineRegistration
	ops, err := a.instanceFileProvisioning(module, m.ID, uid, check, func(ctx context.Context, id, token string, set fileaccess.RuntimeSet) error {
		service, err := s.fileServiceConfig(m, module, anchor, id, uid, set, a.moduleEnv(provider.SourceDir)[fileAccessProviderRootEnv])
		if err != nil {
			return err
		}
		if err := check(ctx); err != nil {
			return err
		}
		files, err := render(mod.UserInstance.Clone(), token)
		if err != nil {
			return fileaccess.ErrInvalid
		}
		v := instanceFileService{id: id, files: set, service: service}
		env := a.moduleEnv(mod.SourceDir)
		hash, err := a.reconcileEngineOrigin(ctx, mod, env, v, &engine)
		if err != nil {
			return err
		}
		if err := s.prepareGuardedEngine(ctx, a, mod, anchor, id, set, files); err != nil {
			return err
		}
		if err := a.verifyInstanceFiles(module, m.ID, anchor, id, uid, set); err != nil {
			return err
		}
		if err := check(ctx); err != nil {
			return err
		}
		if engine.origin != nil {
			_, err = a.stoppedEngine(ctx, mod, env, set.Service, engine.origin)
			return err
		}
		container, err := a.createGuardedEngine(ctx, mod, env, v)
		if err != nil {
			return err
		}
		artifact := m.Modules[module].ArtifactDeployment
		if artifact == "" {
			artifact = m.ID
		}
		return engine.checkpoint(&userinstance.EngineOrigin{Artifact: artifact, Hash: hash, Container: container})
	})
	if err != nil {
		return "", err
	}
	ops.engine = &engine
	ops.current = func(owner, id string) (bool, error) {
		receipt, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(s.workspace, module, id)[1], "runtime-binding.json"))
		if err != nil || !receiptOwnedBy(receipt, module, owner, mod.UserInstance.Service+"_"+id[2:], uid) {
			return false, fileaccess.ErrUnverified
		}
		if receipt.DeploymentID != m.ID && receipt.DeploymentID != m.Modules[module].InstanceOrigin(m.ID, id).Deployment {
			if existing != "" {
				return false, fileaccess.ErrUnverified
			}
			return false, nil
		}
		if userinstance.VerifyFileReceipt(m, module, owner, id, uid, receipt) != nil {
			return false, fileaccess.ErrUnverified
		}
		fresh := ops.identity()
		for i, b := range receipt.Bindings {
			if b.Request.Spec.Scope != "personal" || fresh.HomeLabel == "" || b.Result.Binding == nil || filepath.Base(filepath.Dir(b.Result.Binding.Source)) == fresh.HomeLabel {
				continue
			}
			old, now := b.Result.Identity, fresh.Identity
			if old.Anchor != now.Anchor || old.Authority != now.Authority || old.Principal != now.Principal || old.UID != now.UID || old.GID != now.GID || b.Result.Mapping != fresh.Mapping || i >= len(mod.UserInstance.Files) {
				return false, fileaccess.ErrUnverified
			}
			// Verify the old mount and container before moving its parent. Keep the
			// old receipt until normal provisioning has rebuilt the service.
			env := a.moduleEnv(mod.SourceDir)
			project, e := composeProjectName(module, env)
			if e != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
				return false, fileaccess.ErrUnverified
			}
			current := mod
			hash, _, e := s.resolveGuardedControl(ctx, a, m, &current, id, project, false)
			if e != nil {
				return false, e
			}
			observed, e := a.observeManagedContainerHash(ctx, current, env, project, receipt.Service, hash)
			if e != nil {
				return false, e
			}
			if e = a.stopVerifiedEngine(ctx, current, env, project, id, hash, observed); e != nil {
				return false, e
			}
			if e = ops.authorize(ctx, owner); e != nil {
				return false, e
			}
			r, e := a.instanceFileRequest(module, m.ID, owner, mod.UserInstance.Service, "instance_identity", mod.UserInstance.Files[i])
			if e != nil {
				return false, e
			}
			moved, e := a.fileAccessResourceAtDeployment(r, a.artifactRoot, "reconcile_home", false, m.ID)
			if e != nil {
				return false, e
			}
			if moved.HomeLabel != fresh.HomeLabel || !reflect.DeepEqual(moved.Identity, now) || moved.Mapping != fresh.Mapping {
				return false, fileaccess.ErrUnverified
			}
			return false, ops.authorize(ctx, owner)
		}
		if existing != "" {
			return false, fileaccess.ErrUnverified
		}
		err = a.verifyInstanceFiles(module, receipt.DeploymentID, owner, id, uid, receipt)
		if err == errInstanceGroupsChanged {
			env := a.moduleEnv(mod.SourceDir)
			project, e := composeProjectName(module, env)
			if e != nil || a.requireFileInstanceStopped(env, project, receipt.Service) != nil {
				return false, fileaccess.ErrUnverified
			}
			return false, nil
		}
		return err == nil, err
	}
	return s.provisionLocked(ctx, module, anchor, mod.UserInstance.MaxUsers, ops, verify)
}

func receiptOwnedBy(set fileaccess.RuntimeSet, module, anchor, service string, uid uint32) bool {
	if set.Validate() != nil || set.Consumer != module || set.Service != service || set.ControllerUID != uid {
		return false
	}
	for _, b := range set.Bindings {
		if b.Request.Spec.Actor != anchor || b.Result.Identity.Anchor != anchor {
			return false
		}
	}
	return len(set.Bindings) > 0
}

// The token is only for the private configuration writer. It never belongs
// in Compose arguments, environment variables or labels.
type instanceFileService struct {
	id      string
	files   fileaccess.RuntimeSet
	service map[string]any
}

func (s *workspaceManagedInstances) fileServiceConfig(m *deployment.Manifest, module, anchor, id string, uid uint32, set fileaccess.RuntimeSet, root string) (map[string]any, error) {
	if err := userinstance.VerifyFileReceipt(m, module, anchor, id, uid, set); err != nil {
		return nil, err
	}
	service, err := s.serviceConfig(module, id, m.Modules[module].UserInstance.ForAnchor(anchor))
	if err != nil {
		return nil, err
	}
	volumes := service["volumes"].([]map[string]any)
	for _, b := range set.Bindings {
		projection, err := b.Projection(root)
		if err != nil || b.Result.Identity.UID == uid {
			return nil, fileaccess.ErrUnverified
		}
		service["user"] = projection.User
		service["group_add"] = projection.GroupAdd
		volumes = append(volumes, map[string]any{"type": "bind", "source": projection.Source, "target": projection.Target, "read_only": projection.ReadOnly, "bind": map[string]bool{"create_host_path": false}})
	}
	if u := m.Modules[module].UserInstance.ForAnchor(anchor); u.Guard != nil {
		intent, _, err := userinstance.GuardedInstance(u, anchor, id)
		if err != nil {
			return nil, err
		}
		roots := instanceRoots(s.workspace, module, id)
		config, ipc := roots[1], roots[2]
		volumes = append(volumes, map[string]any{"type": "bind", "source": config, "target": "/run/anas/file-access", "read_only": true, "bind": map[string]bool{"create_host_path": false}})
		for _, target := range intent.IPCTargets {
			volumes = append(volumes, map[string]any{"type": "bind", "source": ipc, "target": target, "bind": map[string]bool{"create_host_path": false}})
		}
		service["entrypoint"] = []string{"/file-access-guard", "/engine-guard"}
		service["command"] = []string{}
		service["healthcheck"] = map[string]bool{"disable": true}
		service["read_only"] = true
		service["restart"] = "no"
		service["pids_limit"] = u.Guard.PidsLimit
		// Include file-backed settings in the Compose hash without exposing secrets.
		profile, err := json.Marshal(u.Guard)
		if err != nil {
			return nil, err
		}
		service["labels"] = map[string]string{"anas.engine.profile": fmt.Sprintf("%x", sha256.Sum256(profile))}
		service["tmpfs"] = []string{"/tmp:rw,noexec,nosuid,nodev,size=67108864,mode=1777"}
		service["networks"] = []string{"network_" + id[2:]}
	}
	service["volumes"] = volumes
	return service, nil
}

// Only the engine joins this bridge. The gateway uses the private socket.
func (v instanceFileService) guardedCompose() ([]byte, error) {
	if !userinstance.ValidID(v.id) || v.files.Validate() != nil || v.service == nil {
		return nil, fileaccess.ErrInvalid
	}
	network := "network_" + v.id[2:]
	return json.Marshal(map[string]any{
		"services": map[string]any{v.files.Service: v.service},
		"networks": map[string]any{network: map[string]any{"driver": "bridge", "driver_opts": map[string]string{"com.docker.network.bridge.enable_icc": "false"}}},
	})
}

func (a *app) verifyGuardedServices(ctx context.Context, m *deployment.Manifest, module string) error {
	return a.verifyInstanceServices(ctx, m, module, false)
}
func (a *app) verifyInstanceServices(ctx context.Context, m *deployment.Manifest, module string, applicationOnly bool) error {
	mod := a.reg[module]
	provider := a.reg[a.resolvedBindings[module][fileaccess.Contract]]
	if mod.UserInstance.Validate() != nil || (mod.UserInstance.OIDC == nil && (mod.UserInstance.Guard == nil || len(mod.UserInstance.Files) == 0)) || provider.Name == "" || provider.Name == module {
		return fileaccess.ErrInvalid
	}
	for _, item := range []Module{mod, provider} {
		artifact := m.Modules[item.Name].ArtifactDeployment
		if artifact == "" {
			artifact = m.ID
		}
		digest, err := normalizedModuleDigest(item.SourceDir, filepath.Join(a.base, "deployments", artifact))
		if err != nil || digest == "" || digest != m.Modules[item.Name].RenderDigest {
			return fileaccess.ErrUnverified
		}
	}
	if err := validateInstanceController(mod, mod.SourceDir); err != nil {
		return err
	}
	contract, ok := provider.providedContract(fileaccess.Contract, fileaccess.Interface)
	if !ok || contract.Version != fileaccess.Version {
		return fileaccess.ErrUnverified
	}
	services := map[string]bool{}
	operations := []string{"inspect_application"}
	if !applicationOnly && mod.UserInstance.Guard != nil {
		operations = []string{"inspect_identity", "ensure", "inspect"}
	}
	for _, name := range operations {
		op := contract.Operations[name]
		if _, err := fileAccessOperationComposeArgs(op); err != nil || op.Runtime != "compose_exec" {
			return fileaccess.ErrInvalid
		}
		services[op.Service] = true
	}
	verifyService := func(item Module, service string) error {
		env := a.moduleEnv(item.SourceDir)
		project, err := composeProjectName(item.Name, env)
		if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
			return fileaccess.ErrUnverified
		}
		c, err := a.observeManagedContainer(ctx, item, env, project, service)
		if err != nil || c.State != "running" || (c.Health != "healthy" && c.Health != "none") {
			return fileaccess.ErrUnverified
		}
		return nil
	}
	if err := verifyService(mod, mod.UserInstance.Controller); err != nil {
		return err
	}
	for service := range services {
		if err := verifyService(provider, service); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) verifyDashboardAccess(ctx context.Context, m *deployment.Manifest, module, anchor string) error {
	return a.verifyApplicationRole(ctx, m, module, anchor, false)
}

func VerifyInstanceAdministrator(ctx context.Context, workspace, module, anchor, id string, grant func(context.Context) error) error {
	if !filepath.IsAbs(workspace) || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(anchor) || deployment.ValidateID(id) != nil || grant == nil {
		return fileaccess.ErrUnverified
	}
	unlock, verify, err := acquireManagedRuntimeLock(ctx, workspace)
	if err != nil {
		return err
	}
	defer unlock()
	if verify() != nil || grant(ctx) != nil {
		return fileaccess.ErrUnverified
	}
	a, m, err := (&workspaceManagedInstances{workspace: workspace}).loadManagedDeployment(ctx, id, true)
	if err != nil {
		return err
	}
	if a.verifyApplicationRole(ctx, m, module, anchor, true) != nil || verify() != nil || grant(ctx) != nil {
		return fileaccess.ErrUnverified
	}
	return ctx.Err()
}

func (a *app) verifyApplicationRole(ctx context.Context, m *deployment.Manifest, module, anchor string, admin bool) error {
	binding := a.resolvedBindings[module]
	provider := a.reg[binding[fileaccess.Contract]]
	schema := fileaccess.ApplicationAccessSchema
	if admin {
		schema = fileaccess.AdministratorSchema
	}
	q := fileaccess.ApplicationQuery{Schema: schema, Deployment: m.ID, Consumer: module, Provider: provider.Name, Anchor: anchor}
	u := a.reg[module].UserInstance
	if ctx.Err() != nil || !q.Valid() || u == nil || (!admin && u.OIDC == nil && u.Guard == nil) || !u.AllowsAnchor(anchor) || binding[fileaccess.Contract+".interface"] != fileaccess.Interface || a.verifyInstanceServices(ctx, m, module, true) != nil {
		return fileaccess.ErrUnverified
	}
	contract, _ := provider.providedContract(fileaccess.Contract, fileaccess.Interface)
	op := contract.Operations["inspect_application"]
	if op.Runtime != "compose_exec" {
		return fileaccess.ErrInvalid
	}
	args, err := fileAccessOperationComposeArgs(op)
	if err != nil {
		return err
	}
	env := cloneMap(a.moduleEnv(provider.SourceDir))
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	env[fileAccessRequestEnv] = string(raw)
	out, err := a.runFileAccessProvider(provider.SourceDir, provider.Name, provider.ComposeFile, env, args)
	if err != nil || ctx.Err() != nil {
		return fileaccess.ErrUnverified
	}
	return q.Verify(out)
}
