//go:build linux

package runtimelimits

import (
	"encoding/binary"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// HostVeth derives the peer from a pinned Docker init network namespace and
// verifies both netlink indices. A caller cannot submit an interface name.
func HostVeth(pid int, containerID string) (string, error) {
	if pid <= 1 || len(containerID) != 64 {
		return "", ErrScope
	}
	cgroup, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	if err != nil || !(strings.Contains(string(cgroup), "/docker/"+containerID) || strings.Contains(string(cgroup), "/docker-"+containerID+".scope")) {
		return "", ErrScope
	}
	target, err := os.Open("/proc/" + strconv.Itoa(pid) + "/ns/net")
	if err != nil {
		return "", ErrUnavailable
	}
	defer target.Close()
	return hostVethNamespace(target)
}
func hostVethNamespace(target *os.File) (string, error) {
	current, err := os.Open("/proc/self/ns/net")
	if err != nil {
		return "", ErrUnavailable
	}
	defer current.Close()
	a, _ := current.Stat()
	b, _ := target.Stat()
	if a == nil || b == nil || os.SameFile(a, b) {
		return "", ErrScope
	}
	type answer struct {
		index, peer int
		err         error
	}
	channel := make(chan answer, 1)
	// A failed restore terminates this locked thread rather than returning a
	// network namespace-contaminated thread to Go's pool.
	go func() {
		runtime.LockOSThread()
		if unix.Setns(int(target.Fd()), unix.CLONE_NEWNET) != nil {
			runtime.UnlockOSThread()
			channel <- answer{err: ErrUnavailable}
			return
		}
		index, peer, err := namespaceEthernet()
		if unix.Setns(int(current.Fd()), unix.CLONE_NEWNET) != nil {
			channel <- answer{err: ErrUnavailable}
			return
		}
		runtime.UnlockOSThread()
		channel <- answer{index, peer, err}
	}()
	result := <-channel
	if result.err != nil {
		return "", result.err
	}
	host, err := net.InterfaceByIndex(result.peer)
	if err != nil || !vethPattern.MatchString(host.Name) {
		return "", ErrScope
	}
	body, err := syscall.NetlinkRIB(unix.RTM_GETLINK, unix.AF_UNSPEC)
	if err != nil {
		return "", ErrUnavailable
	}
	messages, err := syscall.ParseNetlinkMessage(body)
	if err != nil {
		return "", ErrUnavailable
	}
	for _, m := range messages {
		if m.Header.Type != unix.RTM_NEWLINK || len(m.Data) < 16 || int(binary.NativeEndian.Uint32(m.Data[4:8])) != host.Index {
			continue
		}
		attrs, err := attributes(m.Data[16:])
		if err != nil {
			return "", err
		}
		if len(attrs[unix.IFLA_LINK]) != 4 || int(binary.NativeEndian.Uint32(attrs[unix.IFLA_LINK])) != result.index {
			return "", ErrScope
		}
		return host.Name, nil
	}
	return "", ErrScope
}
func namespaceEthernet() (int, int, error) {
	body, err := syscall.NetlinkRIB(unix.RTM_GETLINK, unix.AF_UNSPEC)
	if err != nil {
		return 0, 0, ErrUnavailable
	}
	messages, err := syscall.ParseNetlinkMessage(body)
	if err != nil {
		return 0, 0, ErrUnavailable
	}
	index, peer, count := 0, 0, 0
	for _, m := range messages {
		if m.Header.Type != unix.RTM_NEWLINK || len(m.Data) < 16 {
			continue
		}
		attrs, err := attributes(m.Data[16:])
		if err != nil {
			return 0, 0, err
		}
		name := strings.TrimRight(string(attrs[unix.IFLA_IFNAME]), "\x00")
		if name == "lo" {
			continue
		}
		count++
		if name != "eth0" || len(attrs[unix.IFLA_LINK]) != 4 {
			return 0, 0, ErrScope
		}
		index = int(binary.NativeEndian.Uint32(m.Data[4:8]))
		peer = int(binary.NativeEndian.Uint32(attrs[unix.IFLA_LINK]))
	}
	if count != 1 || peer <= 0 || index <= 0 {
		return 0, 0, ErrScope
	}
	return index, peer, nil
}

func attributes(raw []byte) (map[uint16][]byte, error) {
	out := map[uint16][]byte{}
	order := binary.NativeEndian
	for len(raw) > 0 {
		if len(raw) < 4 {
			return nil, ErrUnavailable
		}
		size := int(order.Uint16(raw[:2]))
		kind := order.Uint16(raw[2:4]) & 0x3fff
		if size < 4 || size > len(raw) {
			return nil, ErrUnavailable
		}
		if _, ok := out[kind]; ok {
			return nil, ErrUnavailable
		}
		out[kind] = raw[4:size]
		next := (size + 3) &^ 3
		if next > len(raw) {
			return nil, ErrUnavailable
		}
		raw = raw[next:]
	}
	return out, nil
}
