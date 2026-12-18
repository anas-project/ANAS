// Package hostsetup holds the host preparation steps shared by the terminal
// (`anas doctor`, guided `anas init`, `anas console register`) and the web
// console's first-time setup, which runs them through anas-hostd. Both paths
// use this code, so they check, plan and register the same way.
package hostsetup

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// TUNAMirror is the one China-mainland mirror ANAS uses for host and image
// packages. It serves the Debian, Ubuntu, Alpine and docker-ce trees under the
// same paths as their origins.
const TUNAMirror = "https://mirrors.tuna.tsinghua.edu.cn"

// DockerArchiveKey signs Docker's docker-ce apt repository and is compiled in
// rather than fetched, so the key never travels over the channel it protects.
// Its primary fingerprint is DockerKeyFingerprint (checked by test against the
// value Docker publishes).
//
//go:embed docker-archive-key.asc
var DockerArchiveKey []byte

const (
	DockerKeyFingerprint = "9DC858229FC7DD38854AE2D88D81803C0EBFCD88"
	DockerKeyPath        = "/etc/apt/keyrings/docker.asc"
	DockerSourcePath     = "/etc/apt/sources.list.d/docker.sources"
	MirrorAPTDir         = "/etc/anas/apt-mirror"
	MirrorAPTLists       = "/var/lib/anas/apt-mirror/lists"
)

const (
	DockerSourceDistro = "distro"
	DockerSourceCE     = "docker-ce"
)

// Package groups doctor knows how to install.
const (
	NeedDocker  = "docker"
	NeedCompose = "compose"
	NeedBtrfs   = "btrfs"
	// NeedDockerGroup adds Env.DockerUser to the docker group.
	NeedDockerGroup = "docker-group"
	// NeedAnasGroup adds Env.DockerUser to the anas group, which may use
	// anasd's terminal socket (docs/architecture/cli-via-anasd.md).
	NeedAnasGroup = "anas-group"
)

type Check struct {
	ID      string `json:"id"`
	Level   string `json:"level"` // ok, note, warning, error
	Summary string `json:"summary"`
	Fix     string `json:"fix,omitempty"`
	// Install names the package group that fixes this check, when doctor can
	// install it on this host.
	Install string `json:"install,omitempty"`
}

type OSInfo struct {
	ID, VersionID, Codename, Pretty string
}

func (o OSInfo) APTSupported() bool { return o.ID == "debian" || o.ID == "ubuntu" }

// Env is everything doctor reads from the host, so the checks and the
// install plan can be tested without touching the machine.
type Env struct {
	GOOS, GOARCH string
	EUID         int
	UserName     string
	// DockerUser is the ordinary account that runs anas commands and so
	// needs Docker access: the invoking user, the user behind sudo, or the
	// workspace owner chosen in the console. Empty for root alone.
	DockerUser string
	// DockerMember reports whether an account is in the docker group.
	DockerMember func(name string) bool
	// AnasMember reports whether an account is in the anas group; nil when
	// the group does not exist (no root anasd on this host).
	AnasMember func(name string) bool
	OS         OSInfo
	LookPath   func(string) (string, error)
	Output     func(name string, args ...string) (string, error)
	Exists     func(string) bool
}

func HostEnv() Env {
	env := Env{
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, EUID: os.Geteuid(),
		LookPath: exec.LookPath,
		Output: func(name string, args ...string) (string, error) {
			out, err := exec.Command(name, args...).CombinedOutput()
			return strings.TrimSpace(string(out)), err
		},
		Exists:       func(path string) bool { _, err := os.Stat(path); return err == nil },
		DockerMember: DockerGroupMember,
	}
	if group, err := os.ReadFile("/etc/group"); err == nil {
		if _, gid := groupMembers(string(group), AnasGroup); gid >= 0 {
			env.AnasMember = func(name string) bool { return GroupMember(AnasGroup, name) }
		}
	}
	if current, err := user.Current(); err == nil {
		env.UserName = current.Username
	}
	switch {
	case env.EUID != 0:
		env.DockerUser = env.UserName
	case os.Getenv("SUDO_USER") != "" && os.Getenv("SUDO_USER") != "root":
		env.DockerUser = os.Getenv("SUDO_USER")
	}
	if raw, err := os.ReadFile("/etc/os-release"); err == nil {
		env.OS = ParseOSRelease(string(raw))
	}
	return env
}

func ParseOSRelease(raw string) OSInfo {
	values := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	info := OSInfo{ID: values["ID"], VersionID: values["VERSION_ID"], Codename: values["VERSION_CODENAME"], Pretty: values["PRETTY_NAME"]}
	if info.Codename == "" {
		info.Codename = values["UBUNTU_CODENAME"]
	}
	return info
}

func (env Env) has(command string) bool {
	_, err := env.LookPath(command)
	return err == nil
}

func (env Env) packageInstalled(name string) bool {
	out, err := env.Output("dpkg-query", "-W", "-f=${Status}", name)
	return err == nil && strings.HasSuffix(out, "install ok installed")
}

// Collect inspects the host. Order is the order a person fixes
// things in: platform, Docker, Compose, Docker access, Btrfs tools, anasd.
func Collect(env Env) []Check {
	var checks []Check
	add := func(c Check) { checks = append(checks, c) }
	installable := func(group string) string {
		if env.OS.APTSupported() {
			return group
		}
		return ""
	}

	platform := env.GOOS + " " + env.GOARCH
	if env.OS.Pretty != "" {
		platform = env.OS.Pretty + ", " + env.GOARCH
	}
	switch {
	case env.GOOS != "linux" || (env.GOARCH != "amd64" && env.GOARCH != "arm64"):
		add(Check{ID: "platform", Level: "error", Summary: "ANAS runs on Linux amd64 or arm64; this is " + env.GOOS + " " + env.GOARCH})
		return checks
	case !env.OS.APTSupported():
		add(Check{ID: "platform", Level: "note", Summary: platform + ": checks run, but automatic installation supports only Debian and Ubuntu",
			Fix: "install Docker Engine, Docker Compose v2 and btrfs-progs with your distribution's package manager"})
	default:
		add(Check{ID: "platform", Level: "ok", Summary: platform})
	}

	if !env.has("docker") {
		add(Check{ID: "docker", Level: "error", Summary: "Docker Engine is not installed", Install: installable(NeedDocker),
			Fix: "anas doctor --install"})
		add(Check{ID: "compose", Level: "error", Summary: "Docker Compose v2 is not installed", Install: installable(NeedCompose),
			Fix: "anas doctor --install"})
	} else {
		server, serverErr := env.Output("docker", "version", "--format", "{{.Server.Version}}")
		switch {
		case serverErr == nil && server != "":
			add(Check{ID: "docker", Level: "ok", Summary: "Docker Engine " + server})
		case strings.Contains(strings.ToLower(server), "permission denied"):
			add(Check{ID: "docker", Level: "ok", Summary: "Docker Engine is installed"})
			if env.DockerUser != "" && env.DockerMember != nil && env.DockerMember(env.DockerUser) {
				add(Check{ID: "docker_access", Level: "warning",
					Summary: env.DockerUser + " is in the docker group, but this login session started before that",
					Fix:     "log out and back in"})
			}
		default:
			add(Check{ID: "docker", Level: "error", Summary: "Docker Engine is installed but its service is not running",
				Fix: "sudo systemctl enable --now docker"})
		}
		if version, err := env.Output("docker", "compose", "version", "--short"); err == nil && version != "" {
			add(Check{ID: "compose", Level: "ok", Summary: "Docker Compose " + strings.TrimPrefix(version, "v")})
		} else {
			add(Check{ID: "compose", Level: "error", Summary: "Docker Compose v2 (the `docker compose` plugin) is not installed",
				Install: installable(NeedCompose), Fix: "anas doctor --install"})
		}
	}

	if env.DockerUser != "" && env.DockerMember != nil && !env.DockerMember(env.DockerUser) {
		c := DockerAccessCheck(env.DockerUser)
		c.Install = installable(NeedDockerGroup)
		add(c)
	}
	if env.DockerUser != "" && env.AnasMember != nil && !env.AnasMember(env.DockerUser) {
		add(Check{ID: "anas_access", Level: "warning", Install: installable(NeedAnasGroup),
			Summary: env.DockerUser + " is not in the anas group, so anas commands run as " + env.DockerUser + " cannot go through anasd",
			Fix:     "anas doctor --install, or sudo usermod -aG anas " + env.DockerUser + "   (members of the anas group can run every anas operation as root through anasd; log out and back in afterwards)"})
	}

	if version, err := env.Output("btrfs", "--version"); err == nil {
		add(Check{ID: "btrfs", Level: "ok", Summary: strings.TrimSpace(strings.SplitN(version, "\n", 2)[0])})
	} else {
		add(Check{ID: "btrfs", Level: "warning", Install: installable(NeedBtrfs), Fix: "anas doctor --install",
			Summary: "btrfs-progs is not installed; a workspace on Btrfs needs it for snapshots, restores and Home usage limits"})
	}

	if env.EUID != 0 && !env.has("sudo") {
		add(Check{ID: "sudo", Level: "warning", Summary: "sudo is not installed; installing software, creating a workspace under a root-owned directory and registering it with anasd need root",
			Fix: "run those steps as root"})
	}

	if env.has("systemctl") {
		if _, err := env.Output("systemctl", "is-active", "--quiet", "anasd.service"); err == nil {
			add(Check{ID: "anasd", Level: "ok", Summary: "anasd (web console) is running"})
		} else if env.Exists(AnasdUnit) {
			add(Check{ID: "anasd", Level: "warning", Summary: "anasd (web console) is installed but not running", Fix: "sudo systemctl enable --now anasd"})
		} else {
			add(Check{ID: "anasd", Level: "note", Summary: "anasd (web console) is not installed; the command line works without it",
				Fix: "curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/anas-project/ANAS/master/install.sh | sh"})
		}
	}
	return checks
}

func Missing(checks []Check) []string {
	var groups []string
	seen := map[string]bool{}
	for _, c := range checks {
		if c.Install != "" && !seen[c.Install] {
			seen[c.Install] = true
			groups = append(groups, c.Install)
		}
	}
	return groups
}

func HasErrors(checks []Check) bool {
	for _, c := range checks {
		if c.Level == "error" {
			return true
		}
	}
	return false
}

// InstallPlan is what doctor will do, shown in full before anything runs.
type InstallPlan struct {
	Packages []string      `json:"packages"`
	Files    []PlannedFile `json:"files"`
	Commands [][]string    `json:"commands"`
}

type PlannedFile struct {
	Path    string `json:"path"`
	Content []byte `json:"-"`
}

// BuildInstallPlan is pure: given the host and the choices, it says which
// packages, files and commands are needed. With chinese speedup the Debian or
// Ubuntu archive is read from TUNA through a private apt configuration, so the
// host's own apt sources stay as they are.
func BuildInstallPlan(env Env, groups []string, dockerSource string, speedup bool) (InstallPlan, error) {
	var plan InstallPlan
	if !env.OS.APTSupported() {
		return plan, fmt.Errorf("automatic installation supports Debian and Ubuntu; this host is %q", env.OS.ID)
	}
	if env.OS.Codename == "" {
		return plan, errors.New("cannot tell the distribution release (VERSION_CODENAME is missing from /etc/os-release)")
	}
	if dockerSource != DockerSourceDistro && dockerSource != DockerSourceCE {
		return plan, fmt.Errorf("unknown Docker source %q (expected %s or %s)", dockerSource, DockerSourceDistro, DockerSourceCE)
	}
	want := map[string]bool{}
	for _, g := range groups {
		want[g] = true
	}
	// Compose has to come from the same place as the Engine already on the
	// host; a docker-ce Engine with the distribution's compose package, or the
	// other way round, conflicts.
	composeSource := dockerSource
	if !want[NeedDocker] && env.has("docker") {
		composeSource = DockerSourceDistro
		if env.packageInstalled("docker-ce") {
			composeSource = DockerSourceCE
		}
	}
	useCE := (want[NeedDocker] && dockerSource == DockerSourceCE) || (want[NeedCompose] && composeSource == DockerSourceCE)
	if want[NeedDocker] {
		if dockerSource == DockerSourceCE {
			plan.Packages = append(plan.Packages, "docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin")
		} else {
			plan.Packages = append(plan.Packages, "docker.io")
			// Debian 13 split the CLI into a recommendation. Our installer
			// uses --no-install-recommends, but both checks require the CLI.
			if env.OS.ID == "debian" && (env.OS.VersionID == "13" || env.OS.Codename == "trixie") {
				plan.Packages = append(plan.Packages, "docker-cli")
			}
		}
	}
	if want[NeedCompose] || want[NeedDocker] {
		switch {
		case composeSource == DockerSourceCE:
			plan.Packages = append(plan.Packages, "docker-compose-plugin")
		case env.OS.ID == "ubuntu":
			plan.Packages = append(plan.Packages, "docker-compose-v2")
		default:
			// Debian 13 packages Compose v2 as docker-compose; Debian 12 only
			// has v1, which the check after installation reports.
			plan.Packages = append(plan.Packages, "docker-compose")
		}
	}
	if want[NeedBtrfs] {
		plan.Packages = append(plan.Packages, "btrfs-progs")
	}
	var join [][]string
	for _, need := range []struct{ want, group string }{{NeedDockerGroup, "docker"}, {NeedAnasGroup, AnasGroup}} {
		if !want[need.want] {
			continue
		}
		if !validAccountName(env.DockerUser) {
			return plan, fmt.Errorf("no valid account to add to the %s group", need.group)
		}
		join = append(join, []string{"usermod", "-aG", need.group, env.DockerUser})
	}
	if len(plan.Packages) == 0 {
		plan.Commands = append(plan.Commands, join...)
		return plan, nil
	}

	cePath := "/linux/" + env.OS.ID
	ceBase := "https://download.docker.com" + cePath
	if speedup {
		ceBase = TUNAMirror + "/docker-ce" + cePath
	}
	if useCE {
		plan.Files = append(plan.Files,
			PlannedFile{Path: DockerKeyPath, Content: DockerArchiveKey},
			PlannedFile{Path: DockerSourcePath, Content: []byte(fmt.Sprintf(
				"Types: deb\nURIs: %s\nSuites: %s\nComponents: stable\nArchitectures: %s\nSigned-By: %s\n",
				ceBase, env.OS.Codename, env.GOARCH, DockerKeyPath))})
	}

	var aptOptions []string
	if speedup {
		keyring := "/usr/share/keyrings/" + env.OS.ID + "-archive-keyring.gpg"
		if !env.Exists(keyring) {
			keyring = strings.TrimSuffix(keyring, ".gpg") + ".pgp"
		}
		var sources strings.Builder
		fmt.Fprintf(&sources, "# Written by `anas doctor --chinese-speedup`; used only while it installs packages.\n")
		if env.OS.ID == "ubuntu" {
			archive := TUNAMirror + "/ubuntu"
			if env.GOARCH != "amd64" {
				archive = TUNAMirror + "/ubuntu-ports"
			}
			for _, suite := range []string{"", "-updates", "-security"} {
				fmt.Fprintf(&sources, "deb [signed-by=%s] %s %s%s main universe\n", keyring, archive, env.OS.Codename, suite)
			}
		} else {
			fmt.Fprintf(&sources, "deb [signed-by=%s] %s/debian %s main\n", keyring, TUNAMirror, env.OS.Codename)
			fmt.Fprintf(&sources, "deb [signed-by=%s] %s/debian %s-updates main\n", keyring, TUNAMirror, env.OS.Codename)
			fmt.Fprintf(&sources, "deb [signed-by=%s] %s/debian-security %s-security main\n", keyring, TUNAMirror, env.OS.Codename)
		}
		if useCE {
			fmt.Fprintf(&sources, "deb [arch=%s signed-by=%s] %s %s stable\n", env.GOARCH, DockerKeyPath, ceBase, env.OS.Codename)
		}
		sourceList := MirrorAPTDir + "/sources.list"
		plan.Files = append(plan.Files, PlannedFile{Path: sourceList, Content: []byte(sources.String())})
		plan.Commands = append(plan.Commands, []string{"mkdir", "-p", MirrorAPTLists + "/partial"})
		aptOptions = []string{
			"-o", "Dir::Etc::sourcelist=" + sourceList,
			"-o", "Dir::Etc::sourceparts=-",
			"-o", "Dir::State::lists=" + MirrorAPTLists,
			"-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=",
		}
	}
	apt := func(args ...string) []string {
		command := []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get"}
		command = append(command, aptOptions...)
		return append(command, args...)
	}
	plan.Commands = append(plan.Commands,
		apt("update"),
		apt(append([]string{"install", "-y", "--no-install-recommends"}, plan.Packages...)...))
	if want[NeedDocker] {
		plan.Commands = append(plan.Commands, []string{"systemctl", "enable", "--now", "docker.service"})
	}
	// The docker group exists once Docker is installed.
	if join != nil {
		plan.Commands = append(plan.Commands, join...)
	}
	return plan, nil
}

var accountName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

func validAccountName(name string) bool { return accountName.MatchString(name) }

// RunInstallPlan executes the plan as root, through sudo when the caller is
// not root (sudo asks for the password itself). Files are staged in a private
// temporary directory and installed with root ownership. Command output and a
// line per step go to out.
func RunInstallPlan(plan InstallPlan, euid int, out io.Writer) error {
	privileged := func(args ...string) *exec.Cmd {
		if euid != 0 {
			args = append([]string{"sudo"}, args...)
		}
		cmd := exec.Command(args[0], args[1:]...)
		// No stdin: sudo asks for a password on the terminal itself, and
		// apt runs non-interactively with -y.
		cmd.Stdout, cmd.Stderr = out, out
		return cmd
	}
	stage, err := os.MkdirTemp("", "anas-setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for i, f := range plan.Files {
		staged := filepath.Join(stage, fmt.Sprintf("%d", i))
		if err := os.WriteFile(staged, f.Content, 0644); err != nil {
			return err
		}
		fmt.Fprintf(out, "+ write %s\n", f.Path)
		if err := privileged("install", "-D", "-m", "0644", "-o", "root", "-g", "root", staged, f.Path).Run(); err != nil {
			return fmt.Errorf("write %s: %w", f.Path, err)
		}
	}
	for _, c := range plan.Commands {
		fmt.Fprintf(out, "+ %s\n", strings.Join(c, " "))
		if err := privileged(c...).Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(c, " "), err)
		}
	}
	return nil
}

// PrintInstallPlan lists every package, file and command before anything runs.
func PrintInstallPlan(out io.Writer, plan InstallPlan, viaSudo bool) {
	prefix := ""
	if viaSudo {
		prefix = "sudo "
	}
	fmt.Fprintf(out, "Packages: %s\n", strings.Join(plan.Packages, " "))
	for _, f := range plan.Files {
		fmt.Fprintf(out, "Write:    %s\n", f.Path)
	}
	for _, c := range plan.Commands {
		fmt.Fprintf(out, "Run:      %s%s\n", prefix, strings.Join(c, " "))
	}
}

// DockerAccessCheck is the warning for an account outside the docker group.
// Adding it is part of the install step, which lists the command and asks
// first: members of the docker group are effectively root on the host.
func DockerAccessCheck(who string) Check {
	return Check{ID: "docker_access", Level: "warning",
		Summary: who + " is not in the docker group, so anas commands run as " + who + " cannot deploy",
		Fix:     "anas doctor --install, or sudo usermod -aG docker " + who + "   (members of the docker group are effectively root on this host; log out and back in afterwards)"}
}
