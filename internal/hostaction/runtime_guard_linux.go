//go:build linux

package hostaction

import (
	"context"
	"net"
	"path/filepath"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
	"github.com/anas-project/ANAS/internal/runtimelimits"
)

var observeRuntimeVeth = runtimelimits.HostVeth

func (s *runtimeScope) guardSocket(ctx context.Context, p RuntimeLimitsParameters, c runtimeContainer) (string, error) {
	if c.State.Status != "running" || c.State.Pid <= 1 || s.verifyContainerFiles(p, c) != nil {
		return "", ErrDenied
	}
	if fileaccess.VerifyProcess(ctx, c.State.Pid, s.fileSet.Bindings) != nil {
		return "", ErrDenied
	}
	socket := ""
	for _, m := range c.Mounts {
		if m.Destination == "/run/anas/guard" {
			expected := filepath.Join(s.workspace, ".anas/runtime-state/shared", p.Module, "communications", p.Instance)
			if socket != "" || m.Type != "bind" || !m.RW || m.Source != expected {
				return "", ErrDenied
			}
			socket = filepath.Join(expected, runtimeguard.SocketName)
		}
	}
	if socket == "" {
		return "", ErrDenied
	}
	return socket, nil
}

// A known runtime-check failure can close the same registered fence even when
// the broken network rules can no longer be attested. RPC unavailability alone
// does not make correctly installed kernel limits disappear.
func (s *runtimeScope) revokeGuard(parent context.Context, p RuntimeLimitsParameters) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), time.Second)
	defer cancel()
	if s.containers(ctx, p, false) != nil {
		return
	}
	c, err := observeRuntimeContainer(ctx, s.project, s.limit.Service)
	if err != nil {
		return
	}
	socket, err := s.guardSocket(ctx, p, c)
	if err != nil {
		return
	}
	status, err := runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{})
	if err != nil {
		return
	}
	_, _ = runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{Nonce: status.Nonce, Revoke: true})
}

func (s *runtimeScope) runningNetwork(ctx context.Context, p RuntimeLimitsParameters, c runtimeContainer) (runtimelimits.Network, string, error) {
	n := s.network(p)
	socket, err := s.guardSocket(ctx, p, c)
	if err != nil {
		return n, "", err
	}
	iface, err := observeRuntimeVeth(c.State.Pid, c.ID)
	if err != nil {
		return n, "", err
	}
	for i := range n.Links {
		if n.Links[i].Instance == p.Instance {
			n.Links[i].Interface = iface
		}
	}
	addresses := []string{}
	interfaces, err := net.Interfaces()
	if err != nil {
		return n, "", ErrUnavailable
	}
	for _, i := range interfaces {
		values, err := i.Addrs()
		if err != nil {
			return n, "", ErrUnavailable
		}
		for _, v := range values {
			ip, _, err := net.ParseCIDR(v.String())
			if err != nil {
				return n, "", ErrUnavailable
			}
			addresses = append(addresses, ip.String())
		}
	}
	n.BlockedPrefixes, err = runtimelimits.IsolationPrefixes(addresses)
	if err != nil {
		return n, "", err
	}
	return n, socket, nil
}
func (s *runtimeScope) guardEngine(ctx context.Context, p RuntimeLimitsParameters, c runtimeContainer, r RuntimeLimitsResult) (RuntimeLimitsResult, error) {
	n, socket, err := s.runningNetwork(ctx, p, c)
	if err != nil {
		return RuntimeLimitsResult{}, err
	}
	status, err := runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{})
	if err != nil {
		return RuntimeLimitsResult{}, err
	}
	revoke := func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		runtimeguard.Exchange(cleanup, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{Nonce: status.Nonce, Revoke: true})
	}
	if !r.QuotaVerified || !r.SpaceVerified {
		revoke()
		return r, nil
	}
	check := func(context.Context) error {
		if s.containers(ctx, p, false) != nil {
			return ErrDenied
		}
		current, err := runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{})
		if err != nil || current.Nonce != status.Nonce || current.Running {
			return ErrDenied
		}
		return nil
	}
	if runtimelimits.VerifyNetwork(ctx, n) != nil {
		revoke()
		// Wait for the trusted PID 1 to freeze all payload descendants before
		// attaching a fresh veth. Shared IFB roots are never changed here.
		deadline := time.Now().Add(time.Second)
		for check(ctx) != nil {
			if ctx.Err() != nil || time.Now().After(deadline) {
				return r, ErrDenied
			}
			time.Sleep(25 * time.Millisecond)
		}
		if err := runtimelimits.AttachNetwork(ctx, n, check); err != nil {
			return r, err
		}
	}
	if s.containers(ctx, p, false) != nil {
		revoke()
		return r, ErrDenied
	}
	instanceDigest, digestErr := s.module.RuntimeLimits.InstanceDigest(p.Instance)
	if digestErr != nil {
		revoke()
		return r, ErrDenied
	}
	granted, err := runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{Nonce: status.Nonce, Generation: p.Generation, LimitsDigest: instanceDigest, MinFreeBytes: uint64(s.module.RuntimeLimits.MinFreeBytes), Release: true})
	if err != nil || granted.Nonce != status.Nonce || !granted.SpaceOK {
		revoke()
		return r, ErrDenied
	}
	deadline := time.Now().Add(time.Second)
	for !granted.Running {
		if ctx.Err() != nil || time.Now().After(deadline) {
			revoke()
			return r, ErrDenied
		}
		time.Sleep(25 * time.Millisecond)
		granted, err = runtimeguard.Exchange(ctx, socket, c.State.Pid, s.engineUID(), runtimeguard.Request{})
		if err != nil {
			revoke()
			return r, ErrDenied
		}
	}
	if s.containers(ctx, p, false) != nil || runtimelimits.VerifyNetwork(ctx, n) != nil {
		revoke()
		return r, ErrDenied
	}
	r.NetworkVerified, r.GuardVerified, r.Ready = true, true, true
	return r, nil
}
