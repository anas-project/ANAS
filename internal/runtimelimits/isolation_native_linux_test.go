//go:build linux

package runtimelimits

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestRuntimeIsolationNativeProbe(t *testing.T) {
	if os.Getenv("ANAS_ISOLATION_PROBE") != "1" {
		t.Skip("private probe child")
	}
	base := os.Getenv("ANAS_ISOLATION_DIR")
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(base, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("peer not transferred")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, args := range [][]string{{"link", "set", "vethcd1234", "name", "eth0"}, {"addr", "add", "11.22.33.2/24", "dev", "eth0"}, {"addr", "add", "10.22.33.2/24", "dev", "eth0"}, {"link", "set", "eth0", "up"}} {
		if _, err := run(t.Context(), "ip", args...); err != nil {
			t.Fatal(err)
		}
	}
	probe := func(network, address string) bool {
		c, err := net.DialTimeout(network, address, 300*time.Millisecond)
		if err != nil {
			return false
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(300 * time.Millisecond))
		if _, err := c.Write([]byte("x")); err != nil {
			return false
		}
		var b [1]byte
		_, err = io.ReadFull(c, b[:])
		return err == nil && b[0] == 'x'
	}
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		var ports struct{ TCP, UDP int }
		if json.Unmarshal(scan.Bytes(), &ports) != nil {
			t.Fatal("probe input")
		}
		result := map[string]bool{}
		for _, host := range []struct{ key, ip string }{{"public", "11.22.33.1"}, {"private", "10.22.33.1"}} {
			result[host.key+"_tcp"] = probe("tcp", net.JoinHostPort(host.ip, strconv.Itoa(ports.TCP)))
			result[host.key+"_udp"] = probe("udp", net.JoinHostPort(host.ip, strconv.Itoa(ports.UDP)))
		}
		json.NewEncoder(os.Stdout).Encode(result)
	}
}

func TestRuntimeIsolationNativePrivateNamespace(t *testing.T) {
	if os.Getenv("ANAS_RUNTIME_ISOLATION_NATIVE") != "1" {
		t.Skip("private namespace fixture required")
	}
	self, _ := os.Readlink("/proc/self/ns/net")
	if os.Geteuid() != 0 || os.Getenv("ANAS_INITIAL_NETNS") == "" || self == os.Getenv("ANAS_INITIAL_NETNS") {
		t.Fatal("initial network namespace refused")
	}
	base, err := os.MkdirTemp("/tmp", "anas-gopeed-isolation-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	for _, args := range [][]string{{"link", "add", "vethab1234", "type", "veth", "peer", "name", "vethcd1234"}, {"addr", "add", "11.22.33.1/24", "dev", "vethab1234"}, {"addr", "add", "10.22.33.1/24", "dev", "vethab1234"}, {"link", "set", "vethab1234", "up"}} {
		if _, err := run(t.Context(), "ip", args...); err != nil {
			t.Fatal(err)
		}
	}
	tcp, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); c.SetDeadline(time.Now().Add(time.Second)); io.CopyN(c, c, 1) }()
		}
	}()
	udp, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	go func() {
		var b [16]byte
		for {
			n, a, err := udp.ReadFrom(b[:])
			if err != nil {
				return
			}
			udp.WriteTo(b[:n], a)
		}
	}()
	command := exec.Command(os.Args[0], "-test.run=^TestRuntimeIsolationNativeProbe$", "-test.count=1")
	command.Env = append(os.Environ(), "ANAS_ISOLATION_PROBE=1", "ANAS_ISOLATION_DIR="+base)
	command.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWNET}
	in, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostic bytes.Buffer
	command.Stderr = &diagnostic
	if command.Start() != nil {
		t.Fatal("probe start")
	}
	defer func() { command.Process.Kill(); command.Wait() }()
	if _, err := run(t.Context(), "ip", "link", "set", "vethcd1234", "netns", strconv.Itoa(command.Process.Pid)); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(base, "ready"), nil, 0600)
	target, err := os.Open("/proc/" + strconv.Itoa(command.Process.Pid) + "/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	// Wait until the probe has renamed the moved peer to eth0.
	deadline := time.Now().Add(3 * time.Second)
	for {
		name, e := hostVethNamespace(target)
		if e == nil && name == "vethab1234" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("peer derivation", name, e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	n := Network{Scope: strings.Repeat("a", 32), Links: []Link{{Instance: "u-1", Interface: "vethab1234"}}}
	n.BlockedPrefixes, _ = IsolationPrefixes(nil)
	if err := AttachNetwork(t.Context(), n, func(context.Context) error { return nil }); err != nil {
		t.Fatal("attach", err)
	}
	if VerifyNetwork(t.Context(), n) != nil {
		t.Fatal("isolation readback")
	}
	decoder := json.NewDecoder(out)
	ports := struct{ TCP, UDP int }{tcp.Addr().(*net.TCPAddr).Port, udp.LocalAddr().(*net.UDPAddr).Port}
	probe := func() map[string]bool {
		t.Helper()
		json.NewEncoder(in).Encode(ports)
		var result map[string]bool
		if err := decoder.Decode(&result); err != nil {
			t.Fatal(err, diagnostic.String())
		}
		return result
	}
	result := probe()
	if !result["public_tcp"] || !result["public_udp"] || result["private_tcp"] || result["private_udp"] {
		t.Fatal("TCP/UDP isolation", result)
	}
	n.BlockedPrefixes, _ = IsolationPrefixes([]string{"11.22.33.1"})
	if err := AttachNetwork(t.Context(), n, func(context.Context) error { return nil }); err != nil {
		for _, hook := range []string{"ingress", "egress"} {
			raw, _ := run(t.Context(), "tc", "-j", "filter", "show", "dev", "vethab1234", hook)
			t.Log(hook, string(raw))
		}
		t.Fatal("host address fence", err)
	}
	result = probe()
	if result["public_tcp"] || result["public_udp"] || result["private_tcp"] || result["private_udp"] {
		t.Fatal("host endpoint reachable", result)
	}
	if _, err := run(t.Context(), "tc", "filter", "add", "dev", "vethab1234", "ingress", "protocol", "all", "pref", "12", "matchall", "action", "drop"); err != nil {
		t.Fatal(err)
	}
	if err := AttachNetwork(t.Context(), n, func(context.Context) error { return nil }); err == nil {
		t.Fatal("foreign filter overwritten")
	}
	t.Log("actual peer derived; TCP/UDP public path passed, private and host destinations blocked; foreign filter refused")
}
