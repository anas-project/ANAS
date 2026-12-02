package hostsetup

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// NonBtrfsLosses are the features a workspace outside Btrfs does without.
// The terminal and the web console show the same list before asking.
var NonBtrfsLosses = []string{
	"snapshots and restoring data from them",
	"automatic data snapshots before Module upgrades",
	"incremental backups (backups copy whole directories instead)",
	"per-user Home disk usage limits",
}

// systemTrees hold the operating system, ANAS's own state or volatile data.
// A workspace may not be one of them or inside one.
var systemTrees = []string{
	"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/proc",
	"/root", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var",
}

// containerDirs only hold other directories; a workspace goes inside them.
var containerDirs = []string{"/", "/home", "/mnt", "/media"}

// temporaryFilesystems lose their content on reboot.
var temporaryFilesystems = map[string]bool{"tmpfs": true, "ramfs": true, "devtmpfs": true}

// ValidateWorkspacePath applies the rules a workspace path must meet before
// anything is created: absolute, clean, listable in the anasd unit and outside
// the system trees. It does not touch the filesystem.
func ValidateWorkspacePath(path string) error {
	switch {
	case path == "" || !filepath.IsAbs(path):
		return precondition("workspace_path_relative", "use an absolute path, such as /srv/anas")
	case filepath.Clean(path) != path:
		return precondition("workspace_path_unclean", "%s is not in canonical form; use %s", path, filepath.Clean(path))
	case len(path) > 1024:
		return precondition("workspace_path_too_long", "the path is too long")
	case UnsupportedUnitPath(path):
		return precondition("workspace_path_unsupported", "the path contains whitespace, quotes or backslashes, which the anasd service unit cannot list")
	}
	for _, dir := range containerDirs {
		if path == dir {
			return precondition("workspace_path_system", "%s holds other directories; choose a directory inside it", path)
		}
	}
	for _, tree := range systemTrees {
		if pathWithinOrEqual(path, tree) {
			return precondition("workspace_path_system", "%s is inside %s, which belongs to the operating system", path, tree)
		}
	}
	return nil
}

// PathReport describes a candidate workspace directory as it is now.
type PathReport struct {
	Path        string   `json:"path"`
	Exists      bool     `json:"exists"`
	Empty       bool     `json:"empty"`
	Entries     []string `json:"entries,omitempty"`
	MoreEntries int      `json:"more_entries,omitempty"`
	OwnerUID    int      `json:"owner_uid"`
	// Workspace: the directory already is a workspace (problem
	// workspace_exists). First-time setup resumes such a directory when it
	// belongs to the chosen owner, so a setup interrupted after `anas init`
	// can still finish by registering it.
	Workspace bool `json:"workspace,omitempty"`
	// Existing is the deepest directory that exists: Path itself, or the
	// parent a new directory is created under.
	Existing   string `json:"existing"`
	Filesystem string `json:"filesystem"`
	Btrfs      bool   `json:"btrfs"`
	FreeBytes  uint64 `json:"free_bytes"`
	// Problem is a stable code when the path cannot be used at all.
	Problem string `json:"problem,omitempty"`
	Message string `json:"message,omitempty"`
}

// InspectPath validates path and reports its state. Symbolic links anywhere
// in the existing part of the path are refused, so the directory that is
// checked is the one that is later created and registered.
func InspectPath(path string) PathReport {
	report := PathReport{Path: path, OwnerUID: -1}
	fail := func(err error) PathReport {
		var e *Error
		if errors.As(err, &e) {
			report.Problem, report.Message = e.Code, e.Message
		} else {
			report.Problem, report.Message = "workspace_path_unavailable", err.Error()
		}
		return report
	}
	if err := ValidateWorkspacePath(path); err != nil {
		return fail(err)
	}
	existing := path
	for {
		info, err := os.Lstat(existing)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fail(precondition("workspace_path_symlink", "%s is a symbolic link; use the real path", existing))
			}
			if !info.IsDir() {
				return fail(precondition("workspace_path_not_directory", "%s is a file, not a directory", existing))
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fail(precondition("workspace_path_unavailable", "cannot inspect %s: %v", existing, err))
		}
		existing = filepath.Dir(existing)
	}
	if resolved, err := filepath.EvalSymlinks(existing); err != nil || resolved != existing {
		return fail(precondition("workspace_path_symlink", "%s goes through a symbolic link; use the real path", existing))
	}
	report.Existing = existing
	report.Exists = existing == path
	fs, err := filesystemOf(existing)
	if err != nil {
		return fail(precondition("workspace_path_unavailable", "cannot tell the filesystem of %s: %v", existing, err))
	}
	report.Filesystem, report.Btrfs, report.FreeBytes = fs.Type, fs.Btrfs, fs.FreeBytes
	if temporaryFilesystems[fs.Type] {
		return fail(precondition("workspace_path_temporary", "%s is on %s, which is emptied on every reboot", path, fs.Type))
	}
	if report.Exists {
		report.OwnerUID = ownerUID(path)
		if _, err := os.Stat(filepath.Join(path, ".anas")); err == nil {
			report.Workspace = true
			return fail(precondition("workspace_exists", "%s is already a workspace", path))
		}
		if _, err := os.Stat(filepath.Join(path, "config.yml")); err == nil {
			return fail(precondition("workspace_has_config", "%s already contains config.yml; choose an empty directory and import that file instead", path))
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return fail(precondition("workspace_path_unavailable", "cannot read %s: %v", path, err))
		}
		report.Empty = len(entries) == 0
		for i, entry := range entries {
			if i == 5 {
				report.MoreEntries = len(entries) - 5
				break
			}
			report.Entries = append(report.Entries, entry.Name())
		}
	}
	return report
}

// Filesystem is one mounted filesystem a workspace could live on.
type Filesystem struct {
	Mount      string `json:"mount"`
	Type       string `json:"type"`
	Btrfs      bool   `json:"btrfs"`
	FreeBytes  uint64 `json:"free_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
}

// diskFilesystems are the types worth offering for a workspace.
var diskFilesystems = map[string]bool{"btrfs": true, "ext4": true, "ext3": true, "xfs": true, "zfs": true, "f2fs": true, "bcachefs": true}

// Mounts lists the disk filesystems from mountinfo, skipping system mounts
// (/boot, /snap, container layers) and repeated mounts of the same point.
func Mounts() ([]Filesystem, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return parseMounts(file, filesystemOf)
}

func parseMounts(r io.Reader, stat func(string) (Filesystem, error)) ([]Filesystem, error) {
	seen := map[string]bool{}
	var out []Filesystem
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		// "36 35 98:0 /root /mnt rw,noatime master:1 - ext3 /dev/root rw"
		left, right, ok := strings.Cut(scanner.Text(), " - ")
		fields, tail := strings.Fields(left), strings.Fields(right)
		if !ok || len(fields) < 5 || len(tail) < 1 {
			continue
		}
		mount, fstype := unescapeMount(fields[4]), tail[0]
		if !diskFilesystems[fstype] || seen[mount] || ValidateWorkspacePath(filepath.Join(mount, "anas")) != nil ||
			strings.HasPrefix(mount, "/snap/") || strings.Contains(mount, "/docker/") || strings.HasPrefix(mount, "/boot") {
			continue
		}
		seen[mount] = true
		fs, err := stat(mount)
		if err != nil {
			continue
		}
		fs.Mount = mount
		out = append(out, fs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out, scanner.Err()
}

func unescapeMount(field string) string {
	var b strings.Builder
	for i := 0; i < len(field); i++ {
		if field[i] == '\\' && i+3 < len(field) {
			if n, err := strconv.ParseUint(field[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(field[i])
	}
	return b.String()
}

// Account is a login account a workspace can belong to.
type Account struct {
	UID          int    `json:"uid"`
	GID          int    `json:"gid"`
	Name         string `json:"name"`
	Home         string `json:"home"`
	DockerAccess bool   `json:"docker_access"`
}

// Accounts lists ordinary login accounts: UID 1000-59999 with a usable
// shell. root and system accounts are never offered.
func Accounts() ([]Account, error) {
	passwd, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return nil, err
	}
	group, _ := os.ReadFile("/etc/group")
	return parseAccounts(string(passwd), string(group)), nil
}

// ValidOwnerUID reports whether uid may own a workspace.
func ValidOwnerUID(uid int) bool { return uid >= 1000 && uid <= 59999 }

// DockerGroupMember reports whether the account is in the docker group,
// either listed as a member or with docker as its primary group.
// AnasGroup may use anasd's terminal socket; install.sh creates it with a
// root anasd.
const AnasGroup = "anas"

func DockerGroupMember(name string) bool { return GroupMember("docker", name) }

// GroupMember reports whether an account is in a group, by supplementary
// membership or primary group, from /etc/passwd and /etc/group.
func GroupMember(groupName, name string) bool {
	passwd, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return false
	}
	group, _ := os.ReadFile("/etc/group")
	return groupMember(string(passwd), string(group), groupName, name)
}

func dockerGroupMember(passwd, group, name string) bool {
	return groupMember(passwd, group, "docker", name)
}

func groupMember(passwd, group, groupName, name string) bool {
	members, gid := groupMembers(group, groupName)
	if members[name] {
		return true
	}
	for _, line := range strings.Split(passwd, "\n") {
		f := strings.Split(line, ":")
		if len(f) >= 4 && f[0] == name {
			primary, err := strconv.Atoi(f[3])
			return err == nil && gid >= 0 && primary == gid
		}
	}
	return false
}

func dockerGroup(group string) (map[string]bool, int) { return groupMembers(group, "docker") }

func groupMembers(group, groupName string) (map[string]bool, int) {
	members, gid := map[string]bool{}, -1
	for _, line := range strings.Split(group, "\n") {
		f := strings.Split(line, ":")
		if len(f) >= 4 && f[0] == groupName {
			gid, _ = strconv.Atoi(f[2])
			for _, member := range strings.Split(f[3], ",") {
				if member != "" {
					members[member] = true
				}
			}
		}
	}
	return members, gid
}

func parseAccounts(passwd, group string) []Account {
	dockerMembers, dockerGID := dockerGroup(group)
	var accounts []Account
	for _, line := range strings.Split(passwd, "\n") {
		f := strings.Split(line, ":")
		if len(f) < 7 {
			continue
		}
		uid, err1 := strconv.Atoi(f[2])
		gid, err2 := strconv.Atoi(f[3])
		shell := filepath.Base(f[6])
		if err1 != nil || err2 != nil || !ValidOwnerUID(uid) || f[6] == "" || shell == "nologin" || shell == "false" || shell == "sync" {
			continue
		}
		accounts = append(accounts, Account{UID: uid, GID: gid, Name: f[0], Home: f[5], DockerAccess: dockerMembers[f[0]] || dockerGID >= 0 && gid == dockerGID})
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].UID < accounts[j].UID })
	return accounts
}

// LookupAccount returns the account with uid from Accounts.
func LookupAccount(uid int) (Account, error) {
	accounts, err := Accounts()
	if err != nil {
		return Account{}, err
	}
	for _, a := range accounts {
		if a.UID == uid {
			return a, nil
		}
	}
	return Account{}, precondition("workspace_owner_invalid", "UID %d is not an ordinary login account", uid)
}

func pathWithinOrEqual(path, parent string) bool {
	if parent == "/" {
		return true
	}
	return path == parent || strings.HasPrefix(path, strings.TrimSuffix(parent, "/")+"/")
}

// FormatBytes renders a size for messages ("12.3 GiB").
func FormatBytes(n uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	value, unit := float64(n), 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
