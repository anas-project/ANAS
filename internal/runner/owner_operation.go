package runner

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"golang.org/x/sys/unix"
)

// ownerModule is prepared and started only by a non-root workspace owner; its
// Hook and controller refuse root.
const ownerModule = "gopeed"

// ownerApplyInput carries exactly one operation to the workspace owner's
// process. Confirmed is separate because the requests never serialize it.
type ownerApplyInput struct {
	Workspace, Modules  string
	Terminal, Confirmed bool
	Apply               *application.ApplyRequest
	Lifecycle           *application.LifecycleRequest
	Rollback            *application.RollbackRequest
}

type ownerApplyEvent struct {
	Bridge    []string
	Progress  *application.ProgressEvent
	Warning   *application.WarningEvent
	Log       *application.LogEvent
	Apply     *application.ApplyResult
	Lifecycle *application.LifecycleResult
	Rollback  *application.RollbackResult
	Failure   *application.Error
}

// Tests replace these.
var (
	processUID     = os.Geteuid
	ownerOperation = (*workspaceDeploymentPlanApplication).runAsOwner
)

// ownerFor returns the account that must run an operation on the owner's
// Module, or zero when this process may run it. The console uses the account
// it registered. Terminal commands run as root, directly or through anasd, and
// take the owner of the workspace directory, which only loses privilege.
func (s *workspaceDeploymentPlanApplication) ownerFor(involved bool) (int, int, error) {
	if !involved {
		return 0, 0, nil
	}
	if s.ownerUID != 0 {
		return s.ownerUID, s.ownerGID, nil
	}
	if s.daemon || processUID() != 0 {
		return 0, 0, nil
	}
	var st unix.Stat_t
	if err := unix.Lstat(s.workspace, &st); err != nil {
		return 0, 0, deploymentApplicationError("owner_unavailable", err)
	}
	if st.Uid == 0 || st.Gid == 0 {
		return 0, 0, ownerUnavailable("workspace " + s.workspace + " belongs to root, but Gopeed must be deployed by a non-root workspace owner; deploy it in a workspace owned by an ordinary account in the docker group")
	}
	return int(st.Uid), int(st.Gid), nil
}

func ownerUnavailable(message string) error {
	return &application.Error{Kind: application.ErrorKindFailedPrecondition, Code: "owner_unavailable", Message: message}
}

func hasModule(modules map[string]config.ModuleConfig, name string) bool {
	module, ok := modules[name]
	return ok && module.IsEnabled()
}

func ownerResultMissing() error {
	return deploymentApplicationError("owner_result_missing", io.ErrUnexpectedEOF)
}

func deploymentIncludesOwnerModule(base, id string) bool {
	if validateDeploymentID(id) != nil {
		return false
	}
	manifest, err := loadDeploymentManifest(filepath.Join(base, "deployments", id))
	return err == nil && contains(manifest.ModuleOrder, ownerModule)
}

// applyAsOwner runs with the exclusive lock held. Unreadable configuration is
// left to applyLocked, which reports it.
func (s *workspaceDeploymentPlanApplication) applyAsOwner(ctx context.Context, r application.ApplyRequest) (application.ApplyResult, error) {
	involved := deploymentIncludesOwnerModule(stateDir(s.workspace), r.DeploymentID)
	if cfg, err := config.Load(s.configPath); err == nil {
		involved = involved || hasModule(cfg.Modules.Values, ownerModule)
	}
	uid, gid, err := s.ownerFor(involved)
	if err != nil {
		return application.ApplyResult{}, err
	}
	if uid == 0 {
		return s.applyLocked(ctx, r, false)
	}
	event, err := ownerOperation(s, ctx, uid, gid, ownerApplyInput{Apply: &r, Confirmed: r.Confirmed})
	if err != nil {
		return application.ApplyResult{}, err
	}
	if event.Apply == nil {
		return application.ApplyResult{}, ownerResultMissing()
	}
	event.Apply.DeploymentPath = filepath.Join(stateDir(s.workspace), "deployments", event.Apply.DeploymentID)
	return *event.Apply, nil
}
