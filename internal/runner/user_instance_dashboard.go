package runner

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func dashboardService(u *deployment.UserInstanceTemplate, id string) string {
	return u.Service + "_" + strings.TrimPrefix(id, "u-")
}

// Called only after checking the authenticated gateway service grant and
// acquiring the deployment lock. No browser input supplies Docker settings.
func (s *workspaceManagedInstances) provisionDashboard(ctx context.Context, a *app, m *deployment.Manifest, mod Module, anchor string, grant func(context.Context) error, verify func() error) (string, error) {
	u := mod.UserInstance
	if u.Validate() != nil || u.OIDC == nil || !u.AllowsAnchor(anchor) || validateInstanceController(mod, mod.SourceDir) != nil {
		return "", errInstanceRegistry
	}
	artifact := m.Modules[mod.Name].ArtifactDeployment
	if artifact == "" {
		artifact = m.ID
	}
	digest, e := normalizedModuleDigest(mod.SourceDir, filepath.Join(stateDir(s.workspace), "deployments", artifact))
	if e != nil || digest == "" || digest != m.Modules[mod.Name].RenderDigest {
		return "", errInstanceRegistry
	}
	env := a.moduleEnv(mod.SourceDir)
	project, e := composeProjectName(mod.Name, env)
	if e != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return "", errInstanceRegistry
	}
	check := func(ctx context.Context, owner string) error {
		if owner != anchor || grant(ctx) != nil || a.verifyDashboardAccess(ctx, m, mod.Name, owner) != nil {
			return errInstanceRegistry
		}
		c, err := a.observeManagedContainer(ctx, mod, env, project, u.Controller)
		if err != nil || c.State != "running" {
			return errInstanceRegistry
		}
		return nil
	}
	var engine engineRegistration
	ops := instanceProvisioning{engine: &engine, authorize: check, tokenAuth: true}
	ops.directory = func(ctx context.Context, owner, id string) error {
		if !userinstance.ValidID(id) || owner != anchor {
			return errInstanceRegistry
		}
		return ctx.Err()
	}
	ops.current = func(owner, id string) (bool, error) {
		current := mod
		hash, _, err := s.resolveGuardedControl(ctx, a, m, &current, id, project, false)
		if err != nil {
			return false, nil
		}
		c, e := a.observeManagedContainerHash(ctx, current, env, project, dashboardService(u, id), hash)
		if e != nil {
			return false, nil
		}
		image, e := a.localEngineImage(ctx, env, u.Image)
		if e != nil || c.ImageID != image {
			return false, e
		}
		if c.State == "running" {
			gateway, e := a.observeManagedContainer(ctx, mod, env, project, u.Controller)
			if e != nil || gateway.State != "running" {
				return false, errInstanceRegistry
			}
			if _, e = a.dashboardEndpoint(ctx, env, id, c.ID, gateway.ID, u.Port, true); e != nil {
				return false, e
			}
		}
		return true, nil
	}
	ops.container = func(ctx context.Context, owner, id, _ string) error {
		service := dashboardService(u, id)
		doc, err := s.dashboardCompose(mod.Name, owner, id, u, env)
		if err != nil {
			return err
		}
		hash, err := a.engineConfigHash(ctx, mod, project, service, doc)
		if err != nil {
			return err
		}
		if engine.origin != nil {
			if err = a.reconcileStoppedEngine(ctx, mod, env, project, service, hash, &engine); err != nil {
				return err
			}
		}
		if err = a.requireFileInstanceStopped(env, project, service); err != nil {
			return err
		}
		if _, err = registryAccess(ctx, s.workspace, mod.Name, registryChange{PrepareAnchor: owner, PrepareID: id, DashboardStateOnly: true}); err != nil {
			return err
		}
		if err = check(ctx, owner); err != nil {
			return err
		}
		if engine.origin != nil {
			_, err = a.stoppedEngine(ctx, mod, env, service, engine.origin)
			return err
		}
		if a.compose.RunFileInputContext(ctx, mod.SourceDir, project, "-", a.commandEnvironment(nil), doc, io.Discard, "create", "--no-recreate", "--no-build", "--pull", "never", service) != nil {
			return errInstanceRegistry
		}
		observed, err := a.observeManagedContainerHash(ctx, mod, env, project, service, hash)
		if err != nil || observed.PID != 0 || observed.State != "created" && observed.State != "exited" {
			return errInstanceRegistry
		}
		return engine.checkpoint(&userinstance.EngineOrigin{Artifact: artifact, Hash: hash, Container: observed.ID})
	}
	return s.provisionLocked(ctx, mod.Name, anchor, u.MaxUsers, ops, verify)
}
