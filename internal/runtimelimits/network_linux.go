//go:build linux

package runtimelimits

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 1<<20 {
		return 0, ErrUnavailable
	}
	return b.Buffer.Write(p)
}
func run(ctx context.Context, program string, args ...string) ([]byte, error) {
	if program != "ip" && program != "tc" {
		return nil, ErrScope
	}
	path := ""
	for _, base := range []string{"/usr/sbin", "/sbin", "/usr/bin"} {
		p, err := filepath.EvalSymlinks(filepath.Join(base, program))
		if err != nil {
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 {
			continue
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if ok && st.Uid == 0 {
			path = p
			break
		}
	}
	if path == "" {
		return nil, ErrUnavailable
	}
	command := exec.CommandContext(ctx, path, args...)
	command.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out boundedOutput
	command.Stdout = &out
	command.Stderr = io.Discard
	if command.Run() != nil {
		return nil, ErrUnavailable
	}
	return out.Bytes(), nil
}

type linkInfo struct {
	Name  string `json:"ifname"`
	Alias string `json:"ifalias"`
	Info  struct {
		Kind string `json:"info_kind"`
	} `json:"linkinfo"`
}

func inspectLink(ctx context.Context, name string) (linkInfo, error) {
	var list []linkInfo
	raw, err := run(ctx, "ip", "-d", "-j", "link", "show", "dev", name)
	if err != nil || json.Unmarshal(raw, &list) != nil || len(list) != 1 || list[0].Name != name {
		return linkInfo{}, ErrUnavailable
	}
	return list[0], nil
}

// CheckNetworkTools has no side effects.
func CheckNetworkTools(ctx context.Context) error {
	if _, err := run(ctx, "ip", "-Version"); err != nil {
		return err
	}
	if _, err := run(ctx, "tc", "-Version"); err != nil {
		return err
	}
	return nil
}
func (n Network) verifyLinks(ctx context.Context) error {
	for _, l := range n.Links {
		if l.Interface == "" {
			continue
		}
		got, err := inspectLink(ctx, l.Interface)
		if err != nil || got.Info.Kind != "veth" {
			return ErrScope
		}
	}
	return nil
}

// ApplyNetwork installs the isolation filters on every attached veth. check
// MUST revalidate that the engines are stopped or gated and hold the existing
// workspace lifecycle lock; it runs before any engine is released.
func ApplyNetwork(ctx context.Context, n Network, check func(context.Context) error) error {
	return attach(ctx, n, check)
}

// AttachNetwork installs the isolation filters on the selected stopped or
// gated engine's veth. Other users' veths are not touched.
func AttachNetwork(ctx context.Context, n Network, check func(context.Context) error) error {
	return attach(ctx, n, check)
}

func attach(ctx context.Context, n Network, check func(context.Context) error) error {
	if n.Validate() != nil || os.Geteuid() != 0 || check == nil || check(ctx) != nil {
		return ErrScope
	}
	if n.verifyLinks(ctx) != nil || n.rejectForeignHooks(ctx) != nil {
		return ErrScope
	}
	commands, err := n.Program()
	if err != nil {
		return err
	}
	for step, command := range commands {
		if check(ctx) != nil || n.verifyLinks(ctx) != nil {
			return ErrScope
		}
		if _, err := run(ctx, command.Program, command.Args...); err != nil {
			return fmt.Errorf("link command %d: %w", step, err)
		}
	}
	if err := VerifyNetwork(ctx, n); err != nil {
		return fmt.Errorf("attached link readback: %w", err)
	}
	return nil
}

// Refuse foreign ingress/clsact objects before replacing any rule. Merely
// discovering them during post-write verification would already have damaged
// someone else's filters at the reserved preference.
func (n Network) rejectForeignHooks(ctx context.Context) error {
	for _, l := range n.Links {
		if l.Interface == "" {
			continue
		}
		raw, err := run(ctx, "tc", "-j", "qdisc", "show", "dev", l.Interface)
		var qs []struct {
			Kind string `json:"kind"`
		}
		if err != nil || json.Unmarshal(raw, &qs) != nil {
			return ErrUnavailable
		}
		clsact := false
		for _, q := range qs {
			if q.Kind == "ingress" {
				return ErrScope
			}
			if q.Kind == "clsact" {
				clsact = true
			}
		}
		if !clsact {
			continue
		}
		for _, down := range []bool{false, true} {
			list, err := hookFilters(ctx, l.Interface, down)
			if err != nil {
				return err
			}
			for _, f := range list {
				if n.isolationFilter(f, down) != nil {
					return ErrScope
				}
			}
		}
	}
	return nil
}

func hookFilters(ctx context.Context, device string, down bool) ([]filter, error) {
	hook := "ingress"
	if down {
		hook = "egress"
	}
	raw, err := run(ctx, "tc", "-j", "filter", "show", "dev", device, hook)
	var list []filter
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return nil, ErrUnavailable
	}
	return list, nil
}

type filter struct {
	Kind       string `json:"kind"`
	Preference int    `json:"pref"`
	Protocol   string `json:"protocol"`
	Chain      *int   `json:"chain"`
	Options    struct {
		Keys    map[string]string `json:"keys"`
		SkipHW  bool              `json:"skip_hw"`
		Actions []struct {
			Kind      string `json:"kind"`
			Priority  string `json:"priority"`
			Device    string `json:"to_dev"`
			Direction string `json:"direction"`
			Mirred    string `json:"mirred_action"`
			Control   struct {
				Type string `json:"type"`
			} `json:"control_action"`
		} `json:"actions"`
	} `json:"options"`
}

func (n Network) isolationFilter(f filter, down bool) error {
	i := f.Preference - 31000
	if f.Kind != "flower" || i < 0 || i >= len(n.BlockedPrefixes) || f.Chain == nil || *f.Chain != 0 {
		return ErrScope
	}
	p, _ := netip.ParsePrefix(n.BlockedPrefixes[i])
	protocol, eth := "ip", "ipv4"
	if p.Addr().Is6() {
		protocol, eth = "ipv6", "ipv6"
	}
	if f.Protocol != protocol {
		return ErrScope
	}
	if len(f.Options.Actions) == 0 {
		return nil
	}
	key := "dst_ip"
	if down {
		key = "src_ip"
	}
	raw, ok := f.Options.Keys[key]
	if !ok || len(f.Options.Keys) != 2 || f.Options.Keys["eth_type"] != eth || !f.Options.SkipHW {
		return ErrScope
	}
	prefix, err := netip.ParsePrefix(raw)
	if err != nil {
		a, e := netip.ParseAddr(raw)
		if e != nil {
			return ErrScope
		}
		prefix = netip.PrefixFrom(a, a.BitLen())
	}
	actions := f.Options.Actions
	if prefix != p || len(actions) != 1 || actions[0].Kind != "gact" || actions[0].Control.Type != "drop" {
		return ErrScope
	}
	return nil
}

// VerifyNetwork reads back every attached veth: each hook has exactly the
// isolation filters for this scope and nothing else.
func VerifyNetwork(ctx context.Context, n Network) error {
	if n.Validate() != nil || n.verifyLinks(ctx) != nil {
		return ErrScope
	}
	for _, l := range n.Links {
		if l.Interface == "" {
			continue
		}
		for _, down := range []bool{false, true} {
			list, err := hookFilters(ctx, l.Interface, down)
			if err != nil {
				return err
			}
			isolation := map[int]int{}
			for _, f := range list {
				if n.isolationFilter(f, down) != nil {
					return ErrScope
				}
				if len(f.Options.Actions) > 0 {
					isolation[f.Preference]++
				} // iproute2 may also emit a filter header.
			}
			for i := range n.BlockedPrefixes {
				if isolation[31000+i] != 1 {
					return ErrUnavailable
				}
			}
		}
	}
	return nil
}
