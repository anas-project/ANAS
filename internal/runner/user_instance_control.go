package runner

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Reconstruct the service under the existing workspace lock. Inspection and
// shutdown do not require the owner to retain a live account or token.
func (s *workspaceManagedInstances) resolveGuardedControl(ctx context.Context, a *app, m *deployment.Manifest, mod *Module, id, project string, start bool) (string, uint32, error) {
	fail := func() (string, uint32, error) { return "", 0, fileaccess.ErrUnverified }
	u := mod.UserInstance
	if u.Validate() != nil || u.Guard == nil && u.OIDC == nil || validateInstanceController(*mod, mod.SourceDir) != nil {
		return fail()
	}
	raw, err := registryAccess(ctx, s.workspace, mod.Name, registryChange{ExistingOnly: true})
	if err != nil {
		return fail()
	}
	reg, err := userinstance.DecodeRegistry(raw, mod.Name)
	if err != nil {
		return fail()
	}
	anchor, err := reg.ReadyOwner(id, u.MaxUsers)
	if err != nil || start && (!u.AllowsAnchor(anchor) || reg.People[anchor].Disabled || reg.People[anchor].ManualStop) {
		return fail()
	}
	if u.OIDC != nil {
		service := dashboardService(u, id)
		doc, err := s.dashboardCompose(mod.Name, anchor, id, u, a.moduleEnv(mod.SourceDir))
		if err != nil {
			return fail()
		}
		hash, err := a.engineConfigHash(ctx, *mod, project, service, doc)
		origin := reg.People[anchor].Engine
		if err != nil || origin == nil || origin.Hash != hash {
			return fail()
		}
		if start {
			if a.verifyDashboardAccess(ctx, m, mod.Name, anchor) != nil {
				return fail()
			}
			token, e := registryAccess(ctx, s.workspace, mod.Name, registryChange{Previous: raw, TokenAnchor: anchor, ExistingOnly: true})
			if e != nil || userinstance.TokenDigest(string(token)) != reg.People[anchor].TokenDigest {
				return fail()
			}
		}
		mod.engineOrigin = origin
		mod.ManagedInstances = &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: u.Controller, Instances: map[string]string{id: service}}
		return hash, 0, nil
	}
	intent, limits, err := userinstance.GuardedInstance(u, anchor, id)
	if err != nil {
		return fail()
	}
	uid, err := a.fileControllerUID()
	if err != nil {
		return fail()
	}
	roots := instanceRoots(s.workspace, mod.Name, id)
	set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(roots[1], "runtime-binding.json"))
	if err != nil {
		return fail()
	}
	provider := a.reg[a.resolvedBindings[mod.Name][fileaccess.Contract]]
	service, err := s.fileServiceConfig(m, mod.Name, anchor, id, uid, set, a.moduleEnv(provider.SourceDir)[fileAccessProviderRootEnv])
	if err != nil {
		return fail()
	}
	doc, err := (instanceFileService{id: id, files: set, service: service}).guardedCompose()
	if err != nil {
		return fail()
	}
	hash, err := a.engineConfigHash(ctx, *mod, project, intent.Service, doc)
	if err != nil {
		return fail()
	}
	if start {
		token, err := registryAccess(ctx, s.workspace, mod.Name, registryChange{Previous: raw, TokenAnchor: anchor, ExistingOnly: true})
		if err != nil || userinstance.TokenDigest(string(token)) != reg.People[anchor].TokenDigest || a.verifyGuardedServices(ctx, m, mod.Name) != nil || a.verifyInstanceFiles(mod.Name, set.DeploymentID, anchor, id, uid, set) != nil {
			return fail()
		}
	}
	mod.engineOrigin = reg.People[anchor].Engine
	if mod.engineOrigin == nil || mod.engineOrigin.Hash != hash {
		return fail()
	}
	mod.ManagedInstances = &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: u.Controller, Instances: map[string]string{id: intent.Service}}
	mod.RuntimeLimits = limits
	return hash, set.Bindings[0].Result.Identity.UID, nil
}

// The static Compose file cannot stop services created from stdin. Callers
// hold the workspace lock, including during backup and deployment changes.
// Reuse the stop path's receipt, generation and immutable-ID checks. A lost
// credential or revoked account must not prevent a shutdown.
func (a *app) stopGuardedEngines(mod Module) error {
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 150*time.Second)
	defer cancel()
	env := a.moduleEnv(mod.SourceDir)
	project, err := composeProjectName(mod.Name, env)
	if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return fileaccess.ErrUnverified
	}
	list := func() ([]string, error) {
		body, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--filter", "label=com.docker.compose.project="+project, "--format", `{{.State}} {{.Label "com.docker.compose.service"}}`)
		if err != nil {
			return nil, err
		}
		return activeGuardedIDs(body, mod.UserInstance)
	}
	ids, err := list()
	if err != nil || len(ids) == 0 {
		return err
	}
	m, err := loadDeploymentManifest(filepath.Dir(a.artifactRoot))
	if err != nil || m.ID != filepath.Base(filepath.Dir(a.artifactRoot)) || !reflect.DeepEqual(m.Modules[mod.Name].UserInstance, mod.UserInstance) {
		return fileaccess.ErrUnverified
	}
	s := workspaceManagedInstances{workspace: a.workspace}
	for _, id := range ids {
		current := mod
		hash, _, err := s.resolveGuardedControl(ctx, a, m, &current, id, project, false)
		if err != nil {
			return err
		}
		service := current.ManagedInstances.Instances[id]
		observed, err := a.observeManagedContainerHash(ctx, current, env, project, service, hash)
		if err != nil {
			return err
		}
		if err := a.stopVerifiedEngine(ctx, current, env, project, id, hash, observed); err != nil {
			return err
		}
	}
	if remaining, err := list(); err != nil || len(remaining) != 0 {
		return fileaccess.ErrUnverified
	}
	return nil
}

func activeGuardedIDs(body []byte, u *deployment.UserInstanceTemplate) ([]string, error) {
	var ids []string
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		if line == "" {
			continue
		}
		state, service, ok := strings.Cut(line, " ")
		if !ok || service == "" {
			return nil, fileaccess.ErrUnverified
		}
		if service == u.Controller || u.Guard != nil && service == u.Guard.PreparationService || state == "created" || state == "exited" {
			continue
		}
		suffix, engine := strings.CutPrefix(service, u.Service+"_")
		if !engine {
			continue
		}
		id := "u-" + suffix
		if state != "running" || !userinstance.ValidID(id) || slices.Contains(ids, id) {
			return nil, fileaccess.ErrUnverified
		}
		ids = append(ids, id)
	}
	return ids, nil
}
