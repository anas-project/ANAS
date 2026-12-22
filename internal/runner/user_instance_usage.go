package runner

import (
	"context"
	"path/filepath"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Resolve the target from the current registry and frozen receipt. The
// existing host action checks the Samba claim and the actual Home inode.
// Do not use UserdataLimits.Usage here: it can repair a configured limit.
func ReadInstanceHomeUsage(ctx context.Context, workspace, wsID, module string, q userinstance.UsageRequest, grant func(context.Context) error, host UserdataLimitHost) (userinstance.HomeUsage, error) {
	var none userinstance.HomeUsage
	if host == nil || grant == nil || wsID == "" || !filepath.IsAbs(workspace) || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(q.Anchor) || !userinstance.ValidID(q.Instance) || deployment.ValidateID(q.Deployment) != nil {
		return none, fileaccess.ErrInvalid
	}
	unlock, verify, e := acquireManagedRuntimeLock(ctx, workspace)
	if e != nil {
		return none, e
	}
	defer unlock()
	if verify() != nil || grant(ctx) != nil {
		return none, fileaccess.ErrUnverified
	}
	a, m, e := (&workspaceManagedInstances{workspace: workspace}).loadManagedDeployment(ctx, q.Deployment, true)
	if e != nil {
		return none, e
	}
	u := a.reg[module].UserInstance
	if u == nil || u.Guard == nil || len(u.Files) == 0 || !u.AllowsAnchor(q.Anchor) {
		return none, fileaccess.ErrUnverified
	}
	raw, e := registryAccess(ctx, workspace, module, registryChange{ExistingOnly: true})
	if e != nil {
		return none, e
	}
	reg, e := userinstance.DecodeRegistry(raw, module)
	if e != nil {
		return none, e
	}
	owner, e := authorizedUsageOwner(reg, q, u.MaxUsers, func(admin bool) error { return a.verifyApplicationRole(ctx, m, module, q.Anchor, admin) })
	if e != nil || !u.AllowsAnchor(owner) {
		return none, userinstance.ErrUsageDenied
	}
	uid, e := a.fileControllerUID()
	if e != nil {
		return none, e
	}
	set, e := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, module, q.Instance)[1], "runtime-binding.json"))
	if e != nil || userinstance.VerifyFileReceipt(m, module, owner, q.Instance, uid, set) != nil || len(set.Bindings) == 0 || set.Bindings[0].Request.Spec.Scope != "personal" || verify() != nil || grant(ctx) != nil {
		return none, fileaccess.ErrUnverified
	}
	result, e := host.ReadUserdataLimit(ctx, hostaction.UserdataLimitParameters{Schema: hostaction.UserdataLimitActionSchema, WorkspaceID: wsID, Kind: hostaction.UserdataLimitHome, Anchor: owner})
	if verify() != nil || grant(ctx) != nil || ctx.Err() != nil {
		return none, fileaccess.ErrUnverified
	}
	if e != nil {
		return none, ErrUserdataLimitUnavailable
	}
	return projectHomeUsage(owner, result)
}

func authorizedUsageOwner(reg userinstance.Registry, q userinstance.UsageRequest, max int, check func(bool) error) (string, error) {
	owner, err := reg.ReadyOwner(q.Instance, max)
	if err != nil || check(owner != q.Anchor) != nil {
		return "", fileaccess.ErrUnverified
	}
	return owner, nil
}

func projectHomeUsage(owner string, r hostaction.UserdataLimitResult) (userinstance.HomeUsage, error) {
	if r.Validate() != nil || r.Kind != hostaction.UserdataLimitHome || r.Anchor != owner || r.Share != "" {
		return userinstance.HomeUsage{}, fileaccess.ErrUnverified
	}
	if !r.Btrfs || !r.Supported || !r.UsageKnown || r.Rescanning {
		return userinstance.HomeUsage{}, nil
	}
	v := userinstance.HomeUsage{Known: true, UsedBytes: r.UsedBytes, HasLimit: r.HasLimit, LimitBytes: r.LimitBytes}
	if !v.Valid() {
		return userinstance.HomeUsage{}, fileaccess.ErrUnverified
	}
	return v, nil
}
