package fileaccess

import (
	"context"
	"errors"
	"runtime"
	"testing"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

// TEST_CASES: FILEACCESS-T-011
func TestPreparationRejectsUnsafeConfigurationAndPurpose(t *testing.T) {
	valid := PreparationConfig{DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: "/srv/userdata"}
	if err := validatePreparationConfig(valid); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PreparationConfig){
		"relative data":     func(c *PreparationConfig) { c.DataRoot = "userdata" },
		"root host bind":    func(c *PreparationConfig) { c.HostRoot = "/" },
		"path traversal":    func(c *PreparationConfig) { c.StateRoot += "/../state" },
		"state within data": func(c *PreparationConfig) { c.StateRoot = c.DataRoot + "/.state" },
		"data within state": func(c *PreparationConfig) { c.StateRoot = "/var/lib/samba"; c.DataRoot = c.StateRoot + "/data" },
		"interpolation":     func(c *PreparationConfig) { c.HostRoot = "/srv/" + "$" + "{DATA}" },
	} {
		t.Run(name, func(t *testing.T) {
			config := valid
			mutate(&config)
			if _, err := NewDirectoryPreparer(config); !errors.Is(err, access.ErrInvalid) {
				t.Fatalf("invalid configuration was not rejected: %v", err)
			}
		})
	}
	for _, purpose := range []string{"", "Downloads", "../downloads", "database", "home"} {
		var preparer *DirectoryPreparer
		if _, err := preparer.EnsurePersonal(context.Background(), Candidate{}, purpose); !errors.Is(err, access.ErrInvalid) {
			t.Fatalf("invalid purpose %q reached preparation: %v", purpose, err)
		}
	}
	if runtime.GOOS != "linux" {
		if _, err := NewDirectoryPreparer(valid); !errors.Is(err, access.ErrUnsupported) {
			t.Fatalf("non-Linux backend was not rejected: %v", err)
		}
	}
}
