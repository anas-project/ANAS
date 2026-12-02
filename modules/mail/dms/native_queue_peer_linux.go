//go:build linux

package dms

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// These observations come only from the connected Unix peer and procfs. Neither
// a request, SMTP macro nor an installation seal can supply a process birth.
func nativeProcess(pid int) (nativeProcessIdentity, int, error) {
	var out nativeProcessIdentity
	if pid < 1 {
		return out, 0, ErrNativeAdmission
	}
	base := "/proc/" + strconv.Itoa(pid)
	raw, err := os.ReadFile(base + "/stat")
	if err != nil || len(raw) > 8192 {
		return out, 0, ErrNativeAdmission
	}
	end := strings.LastIndex(string(raw), ") ")
	if end < 0 {
		return out, 0, ErrNativeAdmission
	}
	fields := strings.Fields(string(raw[end+2:]))
	if len(fields) < 20 {
		return out, 0, ErrNativeAdmission
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil || parent < 1 {
		return out, 0, ErrNativeAdmission
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || ticks == 0 {
		return out, 0, ErrNativeAdmission
	}
	exe, err := os.Readlink(base + "/exe")
	if err != nil || !filepath.IsAbs(exe) || strings.HasSuffix(exe, " (deleted)") {
		return out, 0, ErrNativeAdmission
	}
	f, err := os.Open(base + "/exe")
	if err != nil {
		return out, 0, ErrNativeAdmission
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() < 1 || info.Size() > 64<<20 {
		return out, 0, ErrNativeAdmission
	}
	ownership, ok := info.Sys().(*syscall.Stat_t)
	if !ok || ownership.Uid != 0 {
		return out, 0, ErrNativeAdmission
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, (64<<20)+1))
	if err != nil || n != info.Size() {
		return out, 0, ErrNativeAdmission
	}
	again, err := os.ReadFile(base + "/stat")
	if err != nil {
		return out, 0, ErrNativeAdmission
	}
	last := strings.LastIndex(string(again), ") ")
	if last < 0 {
		return out, 0, ErrNativeAdmission
	}
	stable := strings.Fields(string(again[last+2:]))
	if len(stable) < 20 || stable[19] != fields[19] || stable[1] != fields[1] {
		return out, 0, ErrNativeAdmission
	}
	return nativeProcessIdentity{PID: pid, Birth: fields[19], Executable: exe, SHA256: hex.EncodeToString(hash.Sum(nil))}, parent, nil
}
func nativeMasterIdentity() (nativeProcessIdentity, error) {
	var zero nativeProcessIdentity
	raw, err := os.ReadFile("/var/spool/postfix/pid/master.pid")
	if err != nil || len(raw) > 64 {
		return zero, ErrNativeAdmission
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return zero, ErrNativeAdmission
	}
	out, _, err := nativeProcess(pid)
	if err != nil || filepath.Base(out.Executable) != "master" {
		return zero, ErrNativeAdmission
	}
	return out, nil
}
func nativePeerIdentity(conn net.Conn, uid int) (nativeQueuePeer, error) {
	var out nativeQueuePeer
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return out, ErrNativeAdmission
	}
	raw, err := unix.SyscallConn()
	if err != nil {
		return out, ErrNativeAdmission
	}
	var peer *syscall.Ucred
	var inner error
	if err = raw.Control(func(fd uintptr) {
		peer, inner = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil || inner != nil || peer == nil || peer.Pid < 1 || int(peer.Uid) != uid {
		return out, ErrNativeAdmission
	}
	process, parent, err := nativeProcess(int(peer.Pid))
	if err != nil || filepath.Base(process.Executable) != "smtpd" {
		return out, ErrNativeAdmission
	}
	master, err := nativeMasterIdentity()
	if err != nil || parent != master.PID {
		return out, ErrNativeAdmission
	}
	command, err := os.ReadFile("/proc/" + strconv.Itoa(process.PID) + "/cmdline")
	if err != nil || len(command) > 16384 {
		return out, ErrNativeAdmission
	}
	args := strings.Split(strings.TrimSuffix(string(command), "\x00"), "\x00")
	service, _, err := nativeWorkerArguments(args)
	if err != nil {
		return out, err
	}
	instance, err := nativeContainerInstance()
	if err != nil || !nativeServiceID.MatchString(service) {
		return out, ErrNativeAdmission
	}
	out = nativeQueuePeer{Process: process, Master: master, Instance: instance, Service: service}
	return out, nil
}

func nativeExecutableHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", ErrNativeAdmission
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() < 1 || info.Size() > 64<<20 {
		return "", ErrNativeAdmission
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != 0 {
		return "", ErrNativeAdmission
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(f, (64<<20)+1))
	after, e := f.Stat()
	if err != nil || e != nil || n != info.Size() || after.Size() != info.Size() || after.ModTime() != info.ModTime() {
		return "", ErrNativeAdmission
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
func nativeMasterListeners(master nativeProcessIdentity) ([]nativeListenerIdentity, error) {
	dir := "/proc/" + strconv.Itoa(master.PID) + "/fd"
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 4096 {
		return nil, ErrNativeAdmission
	}
	owned := map[string]bool{}
	for _, entry := range entries {
		link, err := os.Readlink(dir + "/" + entry.Name())
		if err != nil {
			return nil, ErrNativeAdmission
		}
		if strings.HasPrefix(link, "socket:[") && strings.HasSuffix(link, "]") {
			owned[strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")] = true
		}
	}
	listeners := []nativeListenerIdentity{}
	for _, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		raw, err := os.ReadFile(name)
		if err != nil || len(raw) > 8<<20 {
			return nil, ErrNativeAdmission
		}
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) < 1 || !strings.Contains(lines[0], "local_address") {
			return nil, ErrNativeAdmission
		}
		for _, line := range lines[1:] {
			fields := strings.Fields(line)
			if len(fields) < 10 {
				return nil, ErrNativeAdmission
			}
			if fields[3] != "0A" || !owned[fields[9]] {
				continue
			}
			address, port, ok := strings.Cut(fields[1], ":")
			if !ok {
				return nil, ErrNativeAdmission
			}
			n, err := strconv.ParseUint(port, 16, 16)
			if err != nil || n == 0 {
				return nil, ErrNativeAdmission
			}
			encoded, err := hex.DecodeString(address)
			if err != nil || len(encoded) != 4 && len(encoded) != 16 {
				return nil, ErrNativeAdmission
			}
			for at := 0; at < len(encoded); at += 4 {
				word := binary.LittleEndian.Uint32(encoded[at : at+4])
				binary.BigEndian.PutUint32(encoded[at:at+4], word)
			}
			ip, ok := netip.AddrFromSlice(encoded)
			if !ok {
				return nil, ErrNativeAdmission
			}
			family := "tcp6"
			if len(encoded) == 4 {
				family = "tcp4"
			}
			listeners = append(listeners, nativeListenerIdentity{Family: family, Address: ip.String(), Port: int(n)})
		}
	}
	raw, err := os.ReadFile("/proc/net/unix")
	if err != nil || len(raw) > 8<<20 {
		return nil, ErrNativeAdmission
	}
	unixListeners, err := nativeOwnedUnixListeners(raw, owned)
	if err != nil {
		return nil, err
	}
	listeners = append(listeners, unixListeners...)
	after, err := nativeMasterIdentity()
	if err != nil || after != master || len(listeners) == 0 {
		return nil, ErrNativeAdmission
	}
	return nativeSortedListeners(listeners)
}

// A timestamp alone cannot detect a config change followed by restoring the
// same bytes. Device/inode/ctime and the complete content digest are retained.
func nativeProtectedFile(path string, limit int64) ([]byte, nativeFileIdentity, error) {
	var zero nativeFileIdentity
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() < 0 || info.Size() > limit {
		return nil, zero, ErrNativeAdmission
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return nil, zero, ErrNativeAdmission
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, zero, ErrNativeAdmission
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, zero, ErrNativeAdmission
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	after, e := file.Stat()
	named, n := os.Lstat(path)
	if err != nil || e != nil || n != nil || int64(len(raw)) != info.Size() || !os.SameFile(info, named) {
		clear(raw)
		return nil, zero, ErrNativeAdmission
	}
	last, ok := after.Sys().(*syscall.Stat_t)
	namedStat, namedOK := named.Sys().(*syscall.Stat_t)
	same := func(a, b *syscall.Stat_t) bool {
		return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Uid == b.Uid && a.Gid == b.Gid && a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
	}
	if !ok || !namedOK || !same(last, stat) || !same(namedStat, stat) {
		clear(raw)
		return nil, zero, ErrNativeAdmission
	}
	return raw, nativeFileIdentity{Path: path, SHA256: proofDigest(raw), Size: info.Size(), Device: uint64(stat.Dev), Inode: stat.Ino, ModifiedNS: stat.Mtim.Sec*1e9 + stat.Mtim.Nsec, ChangedNS: stat.Ctim.Sec*1e9 + stat.Ctim.Nsec}, nil
}
func nativeBootFence() (uint64, error) {
	// AT_CLKTCK comes from this kernel's auxiliary vector; never assume HZ=100.
	aux, err := os.ReadFile("/proc/self/auxv")
	if err != nil || len(aux) > 65536 {
		return 0, ErrNativeAdmission
	}
	width := strconv.IntSize / 8
	if len(aux)%(2*width) != 0 {
		return 0, ErrNativeAdmission
	}
	word := func(raw []byte) uint64 {
		if width == 8 {
			return binary.NativeEndian.Uint64(raw)
		}
		return uint64(binary.NativeEndian.Uint32(raw))
	}
	hz := uint64(0)
	for i := 0; i < len(aux); i += 2 * width {
		key, value := word(aux[i:i+width]), word(aux[i+width:i+2*width])
		if key == 17 {
			if hz != 0 {
				return 0, ErrNativeAdmission
			}
			hz = value
		}
	}
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil || len(raw) > 128 || hz < 1 || hz > 1000000 {
		return 0, ErrNativeAdmission
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 {
		return 0, ErrNativeAdmission
	}
	whole, fraction, ok := strings.Cut(fields[0], ".")
	if !ok || len(fraction) != 2 {
		return 0, ErrNativeAdmission
	}
	seconds, err := strconv.ParseUint(whole, 10, 64)
	part, e := strconv.ParseUint(fraction, 10, 64)
	if err != nil || e != nil || part > 99 || seconds > 1<<40 {
		return 0, ErrNativeAdmission
	}
	return seconds*hz + (part*hz+99)/100 + 1, nil
}
func nativePostfixProcesses() (map[int]string, error) {
	return nativePostfixProcessesAt("/proc", os.Readlink)
}

func nativePostfixProcessesAt(procRoot string, readlink func(string) (string, error)) (map[int]string, error) {
	entries, err := os.ReadDir(procRoot)
	if err != nil || len(entries) > 8192 {
		return nil, ErrNativeAdmission
	}
	found := map[int]string{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid < 1 || !entry.IsDir() {
			continue
		}
		executable, err := readlink(filepath.Join(procRoot, entry.Name(), "exe"))
		// A process can exit after ReadDir; Linux may report either error.
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return nil, ErrNativeAdmission
		}
		base := filepath.Base(strings.TrimSuffix(executable, " (deleted)"))
		if base == "master" || base == "smtpd" || base == "cleanup" {
			found[pid] = base
		}
	}
	return found, nil
}
func nativePostfixStopped() error {
	all, err := nativePostfixProcesses()
	if err != nil || len(all) != 0 {
		return ErrNativeAdmission
	}
	return nil
}
func nativeWorkersMatch(master nativeProcessIdentity, seal nativeHookSeal, configured map[string]string, smtpdSHA, cleanupSHA string) error {
	if !nativeAfterInstallation(master, seal) {
		return ErrNativeAdmission
	}
	all, err := nativePostfixProcesses()
	if err != nil || len(all) > 256 || all[master.PID] != "master" {
		return ErrNativeAdmission
	}
	for pid, program := range all {
		if program == "master" {
			if pid != master.PID {
				return ErrNativeAdmission
			}
			continue
		}
		process, parent, err := nativeProcess(pid)
		if err != nil || parent != master.PID || !nativeAfterInstallation(process, seal) {
			return ErrNativeAdmission
		}
		want := smtpdSHA
		if program == "cleanup" {
			want = cleanupSHA
		}
		if process.SHA256 != want {
			return ErrNativeAdmission
		}
		raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
		if err != nil || len(raw) > 16384 || len(raw) == 0 || raw[len(raw)-1] != 0 {
			return ErrNativeAdmission
		}
		service, overrides, err := nativeWorkerArguments(strings.Split(string(raw[:len(raw)-1]), "\x00"))
		if err != nil || !nativeWorkerOverrides(service, overrides, configured) {
			return ErrNativeAdmission
		}
	}
	current, err := nativeMasterIdentity()
	if err != nil || current != master {
		return ErrNativeAdmission
	}
	return nil
}
