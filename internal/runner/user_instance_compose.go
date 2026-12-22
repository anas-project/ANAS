package runner

import (
	"context"
	"io"
	"strings"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Reconcile a stopped engine after private file preparation. A lost response
// may have left a container behind. Never replace or start it on a retry.
func (a *app) createGuardedEngine(ctx context.Context, mod Module, env map[string]string, v instanceFileService) (string, error) {
	if mod.UserInstance.Validate() != nil || mod.UserInstance.Guard == nil || mod.Name != v.files.Consumer || len(a.compose.Bin) == 0 {
		return "", fileaccess.ErrInvalid
	}
	doc, err := v.guardedCompose()
	if err != nil {
		return "", err
	}
	project, err := composeProjectName(mod.Name, env)
	if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return "", fileaccess.ErrUnverified
	}
	service := v.files.Service
	environment := a.commandEnvironment(nil)
	hash, err := a.engineConfigHash(ctx, mod, project, service, doc)
	if err != nil {
		return "", err
	}
	if a.compose.RunFileInputContext(ctx, mod.SourceDir, project, "-", environment, doc, io.Discard, "create", "--no-recreate", "--no-build", "--pull", "never", service) != nil {
		return "", fileaccess.ErrUnverified
	}
	observed, err := a.observeManagedContainerHash(ctx, mod, env, project, service, hash)
	if err != nil || observed.State != "created" && observed.State != "exited" || observed.PID != 0 {
		return "", fileaccess.ErrUnverified
	}
	return observed.ID, nil
}

func (a *app) engineConfigHash(ctx context.Context, mod Module, project, service string, doc []byte) (string, error) {
	var hash managedOutputBuffer
	if a.compose.RunFileInputContext(ctx, mod.SourceDir, project, "-", a.commandEnvironment(nil), doc, &hash, "config", "--hash", service) != nil {
		return "", fileaccess.ErrUnverified
	}
	parts := strings.Fields(hash.String())
	if len(parts) != 2 || parts[0] != service || !managedContainerID.MatchString(parts[1]) {
		return "", fileaccess.ErrUnverified
	}
	return parts[1], nil
}

// The registry checkpoint precedes creation so a lost create response can
// only be reconciled against the current artifact, never an arbitrary ID.
type engineRegistration struct {
	origin     *userinstance.EngineOrigin
	checkpoint func(*userinstance.EngineOrigin) error
}

func (a *app) stoppedEngine(ctx context.Context, mod Module, env map[string]string, service string, origin *userinstance.EngineOrigin) (managedContainerObservation, error) {
	project, err := composeProjectName(mod.Name, env)
	if err != nil || origin == nil {
		return managedContainerObservation{}, fileaccess.ErrUnverified
	}
	mod.engineOrigin = origin
	c, err := a.observeManagedContainerHash(ctx, mod, env, project, service, origin.Hash)
	if err != nil || c.PID != 0 || c.State != "created" && c.State != "exited" {
		return c, fileaccess.ErrUnverified
	}
	return c, nil
}

func (a *app) reconcileEngineOrigin(ctx context.Context, mod Module, env map[string]string, v instanceFileService, reg *engineRegistration) (string, error) {
	project, err := composeProjectName(mod.Name, env)
	if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
		return "", fileaccess.ErrUnverified
	}
	doc, err := v.guardedCompose()
	if err != nil {
		return "", err
	}
	hash, err := a.engineConfigHash(ctx, mod, project, v.files.Service, doc)
	if err != nil || reg.origin == nil {
		return hash, err
	}
	return hash, a.reconcileStoppedEngine(ctx, mod, env, project, v.files.Service, hash, reg)
}

func (a *app) reconcileStoppedEngine(ctx context.Context, mod Module, env map[string]string, project, service, hash string, reg *engineRegistration) error {
	ids, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service="+service)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(ids)) != "" {
		c, err := a.stoppedEngine(ctx, mod, env, service, reg.origin)
		if err != nil {
			return err
		}
		// A tag can point to a different image after a new release. Resolve it
		// before deleting anything, so a missing image leaves the old engine intact.
		image, err := a.localEngineImage(ctx, env, mod.UserInstance.Image)
		if err != nil || !validImageID(c.ImageID) {
			return fileaccess.ErrUnverified
		}
		if hash == reg.origin.Hash && c.ImageID == image {
			return nil
		}
		// Never force removal or remove volumes. Docker refuses a concurrent start.
		if _, err := a.managedDockerOutput(ctx, env, "rm", c.ID); err != nil {
			return err
		}
	}
	// Also handles interruption after Docker removed the old container.
	return reg.checkpoint(nil)
}

func validImageID(id string) bool {
	return strings.HasPrefix(id, "sha256:") && managedContainerID.MatchString(strings.TrimPrefix(id, "sha256:"))
}
func (a *app) localEngineImage(ctx context.Context, env map[string]string, tag string) (string, error) {
	raw, err := a.managedDockerOutput(ctx, env, "image", "inspect", "--format", "{{.Id}}", tag)
	id := strings.TrimSpace(string(raw))
	if err != nil || !validImageID(id) {
		return "", fileaccess.ErrUnverified
	}
	return id, nil
}
