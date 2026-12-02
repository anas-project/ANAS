package hostsetup

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateWorkspacePathKeepsOutOfSystemTrees(t *testing.T) {
	for path, code := range map[string]string{
		"/srv/anas": "", "/data": "", "/mnt/disk1/anas": "", "/home/nan/anas": "", "/opt/anas": "",
		"srv/anas": "workspace_path_relative", "/srv/../etc": "workspace_path_unclean", "/srv/my nas": "workspace_path_unsupported",
		"/": "workspace_path_system", "/home": "workspace_path_system", "/mnt": "workspace_path_system",
		"/etc/anas": "workspace_path_system", "/var/lib/anas": "workspace_path_system", "/usr": "workspace_path_system",
		"/tmp/x": "workspace_path_system", "/root/anas": "workspace_path_system",
	} {
		err := ValidateWorkspacePath(path)
		var e *Error
		switch {
		case code == "" && err != nil:
			t.Errorf("%s: unexpected %v", path, err)
		case code != "" && (!errors.As(err, &e) || e.Code != code):
			t.Errorf("%s: got %v, want %s", path, err, code)
		}
	}
}

func TestAccountsOfferOnlyOrdinaryLoginAccounts(t *testing.T) {
	passwd := strings.Join([]string{
		"root:x:0:0:root:/root:/bin/bash",
		"daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin",
		"nan:x:1000:1000:nan:/home/nan:/bin/bash",
		"svc:x:1001:1001::/home/svc:/usr/sbin/nologin",
		"bob:x:1002:1002::/home/bob:/bin/zsh",
		"nobody:x:65534:65534:nobody:/nonexistent:/bin/sh",
	}, "\n")
	group := "docker:x:998:nan\nbob:x:1002:\n"
	accounts := parseAccounts(passwd, group)
	if len(accounts) != 2 || accounts[0].Name != "nan" || !accounts[0].DockerAccess || accounts[1].Name != "bob" || accounts[1].DockerAccess {
		t.Fatalf("accounts = %+v", accounts)
	}
}

func TestMountsListDiskFilesystemsOnce(t *testing.T) {
	info := strings.Join([]string{
		`22 1 0:21 / / rw - ext4 /dev/sda1 rw`,
		`23 22 0:22 / /boot rw - ext4 /dev/sda2 rw`,
		`24 22 0:23 / /data rw - btrfs /dev/sdb rw`,
		`25 22 0:23 /@x /data rw - btrfs /dev/sdb rw`,
		`26 22 0:24 / /run rw - tmpfs tmpfs rw`,
		`27 22 0:25 / /mnt/my\040disk rw - xfs /dev/sdc rw`,
		`30 22 0:28 / /mnt/usb rw - ext4 /dev/sde rw`,
		`28 22 0:26 / /var/lib/docker rw - ext4 /dev/sdd rw`,
		`29 22 0:27 / /snap/core/1 ro - squashfs /dev/loop0 ro`,
	}, "\n")
	mounts, err := parseMounts(strings.NewReader(info), func(string) (Filesystem, error) { return Filesystem{FreeBytes: 1}, nil })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range mounts {
		got = append(got, m.Mount)
	}
	if strings.Join(got, ",") != "/,/data,/mnt/usb" {
		t.Fatalf("mounts = %v", got)
	}
}

func TestFormatBytes(t *testing.T) {
	if FormatBytes(512) != "512 B" || FormatBytes(3<<30) != "3.0 GiB" {
		t.Fatal(FormatBytes(512), FormatBytes(3<<30))
	}
}
