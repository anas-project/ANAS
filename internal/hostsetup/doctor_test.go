package hostsetup

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

type fakeHost struct {
	commands map[string]bool   // on PATH
	outputs  map[string]string // "name args" -> output
	failing  map[string]bool   // "name args" -> exit non-zero
	files    map[string]bool
	docker   map[string]bool // docker group members
}

func (h fakeHost) env(id, codename, arch string) Env {
	return Env{
		GOOS: "linux", GOARCH: arch, EUID: 1000, UserName: "nan", DockerUser: "nan",
		DockerMember: func(name string) bool { return h.docker[name] },
		OS:           OSInfo{ID: id, Codename: codename, Pretty: id + " " + codename},
		LookPath: func(name string) (string, error) {
			if h.commands[name] {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		},
		Output: func(name string, args ...string) (string, error) {
			key := strings.TrimSpace(name + " " + strings.Join(args, " "))
			if h.failing[key] {
				return h.outputs[key], errors.New("exit status 1")
			}
			out, ok := h.outputs[key]
			if !ok {
				return "", errors.New("not found")
			}
			return out, nil
		},
		Exists: func(path string) bool { return h.files[path] },
	}
}

func checkLevels(checks []Check) string {
	var parts []string
	for _, c := range checks {
		parts = append(parts, c.ID+"="+c.Level)
	}
	return strings.Join(parts, " ")
}

func TestDoctorReportsMissingSoftwareAsInstallable(t *testing.T) {
	host := fakeHost{commands: map[string]bool{"sudo": true, "systemctl": true}, failing: map[string]bool{"systemctl is-active --quiet anasd.service": true}}
	checks := Collect(host.env("ubuntu", "resolute", "amd64"))
	if got := checkLevels(checks); got != "platform=ok docker=error compose=error docker_access=warning btrfs=warning anasd=note" {
		t.Fatalf("checks = %s", got)
	}
	if got := strings.Join(Missing(checks), ","); got != "docker,compose,docker-group,btrfs" {
		t.Fatalf("missing = %s", got)
	}
	if !HasErrors(checks) {
		t.Fatal("missing Docker must be an error")
	}
}

func TestDoctorSeparatesDockerAccessFromAMissingDaemon(t *testing.T) {
	host := fakeHost{
		commands: map[string]bool{"docker": true, "btrfs": true, "sudo": true},
		outputs: map[string]string{
			"docker version --format {{.Server.Version}}": "permission denied while trying to connect to the docker API at unix:///var/run/docker.sock",
			"docker compose version --short":              "2.40.3",
			"btrfs --version":                             "btrfs-progs v6.17.1",
		},
		failing: map[string]bool{"docker version --format {{.Server.Version}}": true},
	}
	checks := Collect(host.env("ubuntu", "resolute", "amd64"))
	if got := checkLevels(checks); got != "platform=ok docker=ok compose=ok docker_access=warning btrfs=ok" {
		t.Fatalf("checks = %s", got)
	}
	if fix := checks[3].Fix; !strings.Contains(fix, "usermod -aG docker nan") || !strings.Contains(fix, "root") {
		t.Fatalf("docker access fix = %q", fix)
	}
	if HasErrors(checks) || strings.Join(Missing(checks), ",") != NeedDockerGroup {
		t.Fatalf("a missing docker group membership is fixed by the install step: %v", Missing(checks))
	}

	// A member whose login session predates the membership only needs to
	// log in again; there is nothing to install.
	host.docker = map[string]bool{"nan": true}
	checks = Collect(host.env("ubuntu", "resolute", "amd64"))
	if got := checkLevels(checks); got != "platform=ok docker=ok docker_access=warning compose=ok btrfs=ok" || len(Missing(checks)) != 0 {
		t.Fatalf("member checks = %s, missing %v", got, Missing(checks))
	}
	if !strings.Contains(checks[2].Fix, "log out") {
		t.Fatalf("session fix = %q", checks[2].Fix)
	}
}

func TestInstallPlanAddsTheDockerUserLast(t *testing.T) {
	env := fakeHost{commands: map[string]bool{"docker": true}}.env("ubuntu", "resolute", "amd64")
	plan, err := BuildInstallPlan(env, []string{NeedDockerGroup}, DockerSourceDistro, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Packages) != 0 || commandsText(plan) != "usermod -aG docker nan" {
		t.Fatalf("group-only plan = %v %s", plan.Packages, commandsText(plan))
	}
	plan, err = BuildInstallPlan(env, []string{NeedDocker, NeedDockerGroup}, DockerSourceDistro, false)
	if err != nil {
		t.Fatal(err)
	}
	if last := plan.Commands[len(plan.Commands)-1]; strings.Join(last, " ") != "usermod -aG docker nan" {
		t.Fatalf("the group is joined after Docker creates it: %s", commandsText(plan))
	}
	env.DockerUser = "nan; rm -rf /"
	if _, err := BuildInstallPlan(env, []string{NeedDockerGroup}, DockerSourceDistro, false); err == nil {
		t.Fatal("an invalid account name must be refused")
	}
}

func TestDoctorOnlyInstallsOnDebianAndUbuntu(t *testing.T) {
	checks := Collect(fakeHost{}.env("fedora", "", "amd64"))
	if checks[0].Level != "note" || len(Missing(checks)) != 0 {
		t.Fatalf("fedora checks = %s, missing %v", checkLevels(checks), Missing(checks))
	}
	if _, err := BuildInstallPlan(fakeHost{}.env("fedora", "", "amd64"), []string{NeedDocker}, DockerSourceDistro, false); err == nil {
		t.Fatal("fedora install plan must be refused")
	}
}

func TestInstallPlanDebianDistroCLI(t *testing.T) {
	for _, tc := range []struct{ codename, packages string }{
		{"trixie", "docker.io docker-cli docker-compose"},
		{"bookworm", "docker.io docker-compose"},
	} {
		plan, err := BuildInstallPlan(fakeHost{}.env("debian", tc.codename, "amd64"), []string{NeedDocker, NeedCompose}, DockerSourceDistro, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(plan.Packages, " "); got != tc.packages || !strings.Contains(commandsText(plan), tc.packages) {
			t.Errorf("%s: packages %q, commands %s", tc.codename, got, commandsText(plan))
		}
	}
}

func TestInstallPlanDistroUsesSystemSourcesWithoutSpeedup(t *testing.T) {
	plan, err := BuildInstallPlan(fakeHost{}.env("ubuntu", "resolute", "amd64"), []string{NeedDocker, NeedCompose, NeedBtrfs}, DockerSourceDistro, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Packages, " "); got != "docker.io docker-compose-v2 btrfs-progs" {
		t.Fatalf("packages = %s", got)
	}
	if len(plan.Files) != 0 {
		t.Fatalf("plan writes %d files without speedup", len(plan.Files))
	}
	joined := commandsText(plan)
	if strings.Contains(joined, "Dir::Etc") || !strings.Contains(joined, "systemctl enable --now docker.service") {
		t.Fatalf("commands = %s", joined)
	}
}

func TestInstallPlanSpeedupReadsTUNAWithoutTouchingSystemSources(t *testing.T) {
	host := fakeHost{files: map[string]bool{"/usr/share/keyrings/debian-archive-keyring.gpg": true}}
	plan, err := BuildInstallPlan(host.env("debian", "trixie", "arm64"), []string{NeedDocker}, DockerSourceCE, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Packages, " "); got != "docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin" {
		t.Fatalf("packages = %s", got)
	}
	files := map[string]string{}
	for _, f := range plan.Files {
		if strings.HasPrefix(f.Path, "/etc/apt/sources.list") && f.Path != DockerSourcePath {
			t.Fatalf("plan rewrites a system apt source: %s", f.Path)
		}
		files[f.Path] = string(f.Content)
	}
	if files[DockerKeyPath] != string(DockerArchiveKey) {
		t.Fatal("docker key is not the embedded one")
	}
	if !strings.Contains(files[DockerSourcePath], "URIs: "+TUNAMirror+"/docker-ce/linux/debian\nSuites: trixie\n") ||
		!strings.Contains(files[DockerSourcePath], "Architectures: arm64\n") {
		t.Fatalf("docker source = %s", files[DockerSourcePath])
	}
	mirror := files[MirrorAPTDir+"/sources.list"]
	for _, want := range []string{
		TUNAMirror + "/debian trixie main",
		TUNAMirror + "/debian-security trixie-security main",
		"signed-by=/usr/share/keyrings/debian-archive-keyring.gpg",
		TUNAMirror + "/docker-ce/linux/debian trixie stable",
	} {
		if !strings.Contains(mirror, want) {
			t.Fatalf("mirror sources missing %q:\n%s", want, mirror)
		}
	}
	if joined := commandsText(plan); !strings.Contains(joined, "Dir::Etc::sourceparts=-") || !strings.Contains(joined, "Dir::State::lists="+MirrorAPTLists) {
		t.Fatalf("apt is not isolated: %s", joined)
	}
}

func TestInstallPlanUbuntuArmUsesPortsAndComposeFollowsTheEngine(t *testing.T) {
	host := fakeHost{
		commands: map[string]bool{"docker": true},
		outputs:  map[string]string{"dpkg-query -W -f=${Status} docker-ce": "install ok installed"},
	}
	plan, err := BuildInstallPlan(host.env("ubuntu", "noble", "arm64"), []string{NeedCompose}, DockerSourceDistro, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Packages, " "); got != "docker-compose-plugin" {
		t.Fatalf("compose for a docker-ce engine = %s", got)
	}
	var mirror string
	for _, f := range plan.Files {
		if f.Path == MirrorAPTDir+"/sources.list" {
			mirror = string(f.Content)
		}
	}
	if !strings.Contains(mirror, TUNAMirror+"/ubuntu-ports noble main universe") || !strings.Contains(mirror, "-archive-keyring.pgp") {
		t.Fatalf("arm64 mirror = %s", mirror)
	}
	if strings.Contains(commandsText(plan), "systemctl enable") {
		t.Fatal("installing only compose must not touch the docker service")
	}
}

func commandsText(plan InstallPlan) string {
	var lines []string
	for _, c := range plan.Commands {
		lines = append(lines, strings.Join(c, " "))
	}
	return strings.Join(lines, "\n")
}

func TestParseOSRelease(t *testing.T) {
	info := ParseOSRelease("PRETTY_NAME=\"Ubuntu Resolute\"\nID=ubuntu\nVERSION_ID=\"26.04\"\nUBUNTU_CODENAME=resolute\n")
	if info.ID != "ubuntu" || info.Codename != "resolute" || info.VersionID != "26.04" || info.Pretty != "Ubuntu Resolute" {
		t.Fatalf("parsed %+v", info)
	}
}

// The compiled key must be the one Docker publishes for its apt repositories
// (https://docs.docker.com/engine/install/debian/). Replacing it is a
// deliberate trust change, never a routine refresh.
func TestDockerArchiveKeyHasThePublishedFingerprint(t *testing.T) {
	lines := strings.Split(strings.TrimRight(string(DockerArchiveKey), "\n"), "\n")
	if lines[0] != "-----BEGIN PGP PUBLIC KEY BLOCK-----" || lines[len(lines)-1] != "-----END PGP PUBLIC KEY BLOCK-----" {
		t.Fatal("embedded key is not a single ASCII-armored public key block")
	}
	var body strings.Builder
	for _, line := range lines[1 : len(lines)-1] {
		if line == "" || strings.HasPrefix(line, "=") || strings.Contains(line, ": ") {
			continue
		}
		body.WriteString(line)
	}
	data, err := base64.StdEncoding.DecodeString(body.String())
	if err != nil || len(data) < 4 {
		t.Fatal("embedded key armor does not decode")
	}
	header := data[0]
	var tag, length, offset int
	switch {
	case header&0xc0 == 0xc0:
		tag = int(header & 0x3f)
		switch first := int(data[1]); {
		case first < 192:
			length, offset = first, 2
		case first < 224:
			length, offset = ((first-192)<<8)+int(data[2])+192, 3
		default:
			t.Fatal("unexpected primary key packet length encoding")
		}
	case header&0xc0 == 0x80:
		tag = int(header>>2) & 0x0f
		switch header & 0x03 {
		case 0:
			length, offset = int(data[1]), 2
		case 1:
			length, offset = int(data[1])<<8|int(data[2]), 3
		default:
			t.Fatal("unexpected primary key packet length encoding")
		}
	default:
		t.Fatal("embedded key does not start with an OpenPGP packet")
	}
	if tag != 6 || offset+length > len(data) || data[offset] != 4 {
		t.Fatal("embedded key does not start with a v4 primary public key")
	}
	packet := data[offset : offset+length]
	sum := sha1.Sum(append([]byte{0x99, byte(length >> 8), byte(length)}, packet...))
	if got := strings.ToUpper(hex.EncodeToString(sum[:])); got != DockerKeyFingerprint {
		t.Fatalf("embedded key fingerprint = %s, want %s", got, DockerKeyFingerprint)
	}
}

// With a root anasd the owner also joins the anas group, which may use the
// terminal socket (docs/architecture/cli-via-anasd.md).
func TestDoctorAddsTheOwnerToTheAnasGroup(t *testing.T) {
	env := fakeHost{commands: map[string]bool{"docker": true}}.env("ubuntu", "resolute", "amd64")
	if hasCheck(Collect(env), "anas_access") {
		t.Fatal("no anas group, no check")
	}
	env.AnasMember = func(string) bool { return false }
	checks := Collect(env)
	if !hasCheck(checks, "anas_access") || !slices.Contains(Missing(checks), NeedAnasGroup) {
		t.Fatalf("checks = %s, missing %v", checkLevels(checks), Missing(checks))
	}
	plan, err := BuildInstallPlan(env, []string{NeedDockerGroup, NeedAnasGroup}, DockerSourceDistro, false)
	if err != nil {
		t.Fatal(err)
	}
	if commandsText(plan) != "usermod -aG docker nan\nusermod -aG anas nan" {
		t.Fatalf("plan = %q", commandsText(plan))
	}
	env.AnasMember = func(string) bool { return true }
	if hasCheck(Collect(env), "anas_access") {
		t.Fatal("a member needs no fix")
	}
}

func hasCheck(checks []Check, id string) bool {
	return slices.ContainsFunc(checks, func(c Check) bool { return c.ID == id })
}
