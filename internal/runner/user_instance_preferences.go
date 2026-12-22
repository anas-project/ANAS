package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// A preference update never starts a container. A stop latch is committed
// before shutdown, so interruption cannot turn a manual stop into autostart.
func WorkspaceInstancePreferences(ctx context.Context, workspace, module string, q userinstance.PreferenceRequest, grant func(context.Context) error) (userinstance.Preferences, error) {
	var empty userinstance.Preferences
	if !filepath.IsAbs(workspace) || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(q.Anchor) || deployment.ValidateID(q.Deployment) != nil || !userinstance.ValidPreferenceAction(q.Action) || grant == nil {
		return empty, errInstanceRegistry
	}
	unlock, verify, err := acquireManagedRuntimeLock(ctx, workspace)
	if err != nil {
		return empty, err
	}
	defer unlock()
	check := func() bool { return ctx.Err() == nil && verify() == nil && grant(ctx) == nil }
	if !check() {
		return empty, errInstanceRegistry
	}
	s := workspaceManagedInstances{workspace: workspace}
	a, m, err := s.loadManagedDeployment(ctx, q.Deployment, true)
	if err != nil {
		return empty, err
	}
	mod := a.reg[module]
	u := mod.UserInstance
	if u.Validate() != nil || u.Guard == nil && u.OIDC == nil || !u.AllowsAnchor(q.Anchor) {
		return empty, errInstanceRegistry
	}
	return s.preferencesLocked(ctx, a, m, module, q, verify, grant, true)
}

func (s *workspaceManagedInstances) preferencesLocked(ctx context.Context, a *app, m *deployment.Manifest, module string, q userinstance.PreferenceRequest, verify func() error, grant func(context.Context) error, allowRepair bool) (userinstance.Preferences, error) {
	var empty userinstance.Preferences
	mod := a.reg[module]
	u := mod.UserInstance
	workspace := s.workspace
	check := func(ctx context.Context) error {
		if ctx.Err() != nil || verify() != nil {
			return errInstanceRegistry
		}
		return grant(ctx)
	}
	repair := func(id string) (userinstance.Preferences, error) {
		if !allowRepair || u.Guard == nil || (q.Action != "visit" && q.Action != "activity") || !userinstance.ValidID(id) || check(ctx) != nil {
			return empty, fileaccess.ErrUnverified
		}
		current, err := s.provisionFileLocked(ctx, a, m, module, q.Anchor, check, verify, (*deployment.UserInstanceTemplate).PrivateConfig, id)
		if err != nil || current != id {
			return empty, fileaccess.ErrUnverified
		}
		// Read the updated registry instead of overwriting the engine checkpoint
		// with the preference snapshot taken before the move.
		return s.preferencesLocked(ctx, a, m, module, q, verify, grant, false)
	}
	raw, err := registryAccess(ctx, workspace, module, registryChange{ExistingOnly: true})
	if err != nil {
		return empty, err
	}
	reg, err := userinstance.DecodeRegistry(raw, module)
	if err != nil {
		return empty, err
	}
	if r, ok := reg.People[q.Anchor]; ok && r.Stage != "ready" && !r.Disabled && !(q.Action == "activity" && r.ManualStop) && r.TokenDigest != "" {
		return repair(r.ID)
	}
	prefs, err := updateInstancePreferences(reg, u, q.Anchor, q.Action)
	if err != nil {
		return empty, err
	}
	if q.Action != "stop" && u.OIDC != nil && a.verifyDashboardAccess(ctx, m, module, q.Anchor) != nil {
		return empty, fileaccess.ErrUnverified
	}
	if q.Action != "stop" && u.Guard != nil {
		mod.UserInstance = u.ForAnchor(q.Anchor)
		a.reg[module] = mod
		uid, err := a.fileControllerUID()
		if err != nil {
			return empty, err
		}
		roots := instanceRoots(workspace, module, prefs.Instance)
		set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(roots[1], "runtime-binding.json"))
		if err != nil || userinstance.VerifyFileReceipt(m, module, q.Anchor, prefs.Instance, uid, set) != nil || a.verifyGuardedServices(ctx, m, module) != nil {
			return empty, fileaccess.ErrUnverified
		}
		if a.verifyInstanceFiles(module, set.DeploymentID, q.Anchor, prefs.Instance, uid, set) != nil {
			return repair(prefs.Instance)
		}
	}
	next, err := json.Marshal(reg)
	if err != nil || check(ctx) != nil {
		return empty, errInstanceRegistry
	}
	if !bytes.Equal(next, raw) {
		if _, err := registryAccess(ctx, workspace, module, registryChange{ExistingOnly: true, Previous: raw, Update: next}); err != nil {
			return empty, err
		}
	}
	return prefs, nil
}

func updateInstancePreferences(reg userinstance.Registry, u *deployment.UserInstanceTemplate, anchor, action string) (userinstance.Preferences, error) {
	var empty userinstance.Preferences
	r, ok := reg.People[anchor]
	if !ok || r.Disabled || !u.AllowsAnchor(anchor) || !userinstance.ValidPreferenceAction(action) {
		return empty, errInstanceRegistry
	}
	if owner, err := reg.ReadyOwner(r.ID, u.MaxUsers); err != nil || owner != anchor {
		return empty, errInstanceRegistry
	}
	allowed := u.Policies
	if r.DefaultOnly {
		allowed = []string{u.DefaultPolicy}
	}
	switch action {
	case "stop":
		r.ManualStop = true
	case "visit":
		r.ManualStop = false
		fallthrough
	case "activity":
		if r.ManualStop {
			return empty, errInstanceRegistry
		}
		r.LastVisit = time.Now().Unix()
	case "read":
	default:
		if r.DefaultOnly && action == u.DefaultPolicy {
			r.Policy = ""
		} else {
			r.Policy = action
		}
	}
	policy, err := u.ResolvePolicy(allowed, r.Policy)
	if err != nil {
		return empty, err
	}
	reg.People[anchor] = r
	return userinstance.Preferences{Instance: r.ID, Policy: policy, Allowed: allowed, ManualStop: r.ManualStop}, nil
}
