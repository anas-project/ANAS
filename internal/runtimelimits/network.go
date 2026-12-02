// Package runtimelimits contains the bounded network program used by a host
// executor. Its input must come from a registered deployment and daemon-owned
// container observations, never from a browser or arbitrary service request.
package runtimelimits

import (
	"errors"
	"net/netip"
	"regexp"
)

var ErrUnavailable = errors.New("runtime network limits unavailable")
var ErrScope = errors.New("runtime network scope mismatch")
var scopePattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var vethPattern = regexp.MustCompile(`^veth[0-9a-f]{4,11}$`)
var instancePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// Link identifies a daemon-observed host veth, not a caller-selected interface.
// An empty Interface means a stopped instance with nothing to attach yet.
type Link struct {
	Instance, Interface string
}

// Network is the isolation program for one module's engine veths: each
// attached veth drops traffic to non-public prefixes and this host. Speed is
// limited by the engine and module, not here.
type Network struct {
	BlockedPrefixes []string
	Scope           string
	Links           []Link
}
type Command struct {
	Program string
	Args    []string
}

func (n Network) Validate() error {
	if !scopePattern.MatchString(n.Scope) || n.Links == nil {
		return ErrScope
	}
	if len(n.BlockedPrefixes) > 1024 {
		return ErrScope
	}
	seenPrefixes := map[string]bool{}
	for _, v := range n.BlockedPrefixes {
		p, err := netip.ParsePrefix(v)
		if err != nil || p.Masked().String() != v || seenPrefixes[v] {
			return ErrScope
		}
		seenPrefixes[v] = true
	}
	ids, ifaces := map[string]bool{}, map[string]bool{}
	for _, l := range n.Links {
		if !instancePattern.MatchString(l.Instance) || l.Interface != "" && (!vethPattern.MatchString(l.Interface) || ifaces[l.Interface]) || ids[l.Instance] {
			return ErrScope
		}
		ids[l.Instance] = true
		ifaces[l.Interface] = true
	}
	return nil
}

// Program contains only fixed tc verbs for the observed veths. Callers must
// verify object ownership BEFORE executing any command. It never targets a
// physical interface, deletes a foreign filter, or accepts shell text.
func (n Network) Program() ([]Command, error) {
	if n.Validate() != nil {
		return nil, ErrScope
	}
	var out []Command
	add := func(program string, args ...string) { out = append(out, Command{program, args}) }
	for _, l := range n.Links {
		if l.Interface == "" {
			continue
		}
		add("tc", "qdisc", "replace", "dev", l.Interface, "clsact")
		for _, down := range []bool{false, true} {
			out = append(out, n.isolationCommands(l, down)...)
		}
	}
	return out, nil
}
