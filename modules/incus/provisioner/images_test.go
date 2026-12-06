package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/anas-project/ANAS/internal/computeimage"
)

func TestEnsureRefusesWrongImageBeforeRegisteringTrust(t *testing.T) {
	for _, field := range []string{"fingerprint", "architecture", "type"} {
		t.Run(field, func(t *testing.T) {
			d := newFakeDaemon(t)
			d.imageFilter = func(image *imageRecord) {
				switch field {
				case "fingerprint":
					image.Fingerprint = strings.Repeat("d", 64)
				case "architecture":
					image.Architecture = "aarch64"
				case "type":
					image.Type = "container"
				}
			}
			if _, err := ensure(context.Background(), d.clientFor(t), testLease(t, "vm")); err == nil {
				t.Fatal("accepted incompatible image")
			}
			if len(d.certificates) > 0 {
				t.Fatal("registered trust after image verification failed")
			}
		})
	}
}

func TestEnsureImportsMissingImageFromVerifiedSupply(t *testing.T) {
	d := newFakeDaemon(t)
	l := testLease(t, "container")
	metadata := []byte("metadata fixture")
	rootfs := []byte("rootfs fixture")
	sum := sha256String(append(metadata, rootfs...))
	l.ImageAllowlist = []string{sum}
	d.missingImages[sum] = true
	l.ImageSupplyFile = writeSupplyFixture(t, l, metadata, rootfs, strings.Repeat("c", 64))
	if _, err := ensure(context.Background(), d.clientFor(t), l); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if d.asyncWaits != 1 {
		t.Fatalf("image import did not wait for operation completion: waits=%d", d.asyncWaits)
	}
	if _, ok := d.importedImages[sum]; !ok {
		t.Fatal("missing image was not imported from supplied bytes")
	}
}

func TestEnsureRejectsSupplyThatDoesNotMatchFrozenFingerprint(t *testing.T) {
	d := newFakeDaemon(t)
	l := testLease(t, "container")
	metadata := []byte("metadata fixture")
	rootfs := []byte("rootfs fixture")
	l.ImageAllowlist = []string{strings.Repeat("b", 64)}
	d.missingImages[l.ImageAllowlist[0]] = true
	l.ImageSupplyFile = writeSupplyFixture(t, l, metadata, rootfs, strings.Repeat("c", 64))
	if _, err := ensure(context.Background(), d.clientFor(t), l); err == nil {
		t.Fatal("accepted supply whose bytes did not match the frozen fingerprint")
	}
	if len(d.importedImages) != 0 || len(d.certificates) != 0 {
		t.Fatal("invalid supply changed daemon state")
	}
}

func TestEnsureRejectsImportOperationFingerprintMismatchBeforeTrust(t *testing.T) {
	d := newFakeDaemon(t)
	l := testLease(t, "container")
	metadata := []byte("metadata fixture")
	rootfs := []byte("rootfs fixture")
	sum := sha256String(append(metadata, rootfs...))
	l.ImageAllowlist = []string{sum}
	d.missingImages[sum] = true
	d.importFingerprintOverride = strings.Repeat("f", 64)
	l.ImageSupplyFile = writeSupplyFixture(t, l, metadata, rootfs, strings.Repeat("c", 64))
	if _, err := ensure(context.Background(), d.clientFor(t), l); err == nil {
		t.Fatal("accepted import operation with the wrong returned fingerprint")
	}
	if len(d.certificates) != 0 {
		t.Fatal("registered trust after import operation mismatch")
	}
}

func TestLoadImageSupplyRejectsHostileJSON(t *testing.T) {
	for name, mutate := range map[string]func(string) []byte{
		"missing canonical newline": func(valid string) []byte { return []byte(strings.TrimSuffix(valid, "\n")) },
		"noncanonical spaces":       func(valid string) []byte { return []byte(strings.ReplaceAll(valid, `":`, `": `)) },
		"duplicate": func(valid string) []byte {
			return []byte(strings.Replace(valid, `"version":`, `"version":"`+computeimage.ImageSupplyVersion+`","version":`, 1))
		},
		"case alias": func(valid string) []byte {
			return []byte(strings.Replace(valid, `"version":`, `"Version":`, 1))
		},
		"trailing": func(valid string) []byte {
			return []byte(strings.TrimRight(valid, "\n") + "\n{}\n")
		},
		"null": func(valid string) []byte {
			return []byte(strings.Replace(valid, `"images":[`, `"images":[null,`, 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := testLease(t, "container")
			l.ImageAllowlist = []string{sha256String([]byte("metadatarootfs"))}
			path := writeSupplyFixture(t, l, []byte("metadata"), []byte("rootfs"), strings.Repeat("c", 64))
			if _, err := loadImageSupply(path); err != nil {
				t.Fatalf("positive supply control: %v", err)
			}
			valid, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, mutate(string(valid)), 0400); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0400); err != nil {
				t.Fatal(err)
			}
			if _, err := loadImageSupply(path); err == nil {
				t.Fatal("hostile JSON was accepted")
			}
		})
	}
}

func TestOpenSuppliedReadersRejectsUnsafeFiles(t *testing.T) {
	for _, scenario := range []string{"symlink", "fifo", "short"} {
		t.Run(scenario, func(t *testing.T) {
			l := testLease(t, "container")
			l.ImageAllowlist = []string{sha256String([]byte("metadatarootfs"))}
			path := writeSupplyFixture(t, l, []byte("metadata"), []byte("rootfs"), strings.Repeat("c", 64))
			supply, err := loadImageSupply(path)
			if err != nil {
				t.Fatal(err)
			}
			target := supply.Images[0].RootFSPath
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "symlink":
				if err := os.Symlink("/etc/passwd", target); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := syscall.Mkfifo(target, 0400); err != nil {
					t.Fatal(err)
				}
			case "short":
				if err := os.WriteFile(target, []byte("x"), 0400); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := openSuppliedReaders(supply.Images[0]); err == nil {
				t.Fatal("unsafe supplied file was accepted")
			}
		})
	}
}

func TestOpenSuppliedReadersRejectsUnsafeSupplyDirectories(t *testing.T) {
	for _, scenario := range []string{"writable root", "symlink ancestor"} {
		t.Run(scenario, func(t *testing.T) {
			l := testLease(t, "container")
			l.ImageAllowlist = []string{sha256String([]byte("metadatarootfs"))}
			path := writeSupplyFixture(t, l, []byte("metadata"), []byte("rootfs"), strings.Repeat("c", 64))
			supply, err := loadImageSupply(path)
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "writable root":
				if err := os.Chmod(imageSupplyRoot, 0770); err != nil {
					t.Fatal(err)
				}
			case "symlink ancestor":
				realDir := filepath.Join(imageSupplyRoot, "real")
				if err := os.Rename(filepath.Join(imageSupplyRoot, "image"), realDir); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(realDir, filepath.Join(imageSupplyRoot, "image")); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := openSuppliedReaders(supply.Images[0]); err == nil {
				t.Fatal("unsafe supply directory was accepted")
			}
		})
	}
}

func TestCopyImagePartDetectsPathReplacementAfterOpen(t *testing.T) {
	l := testLease(t, "container")
	l.ImageAllowlist = []string{sha256String([]byte("metadatarootfs"))}
	path := writeSupplyFixture(t, l, []byte("metadata"), []byte("rootfs"), strings.Repeat("c", 64))
	supply, err := loadImageSupply(path)
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := openSuppliedReaders(supply.Images[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range parts {
		defer part.file.Close()
	}
	if err := os.Remove(parts[0].path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(parts[0].path, []byte("metadata"), 0400); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writer := multipart.NewWriter(&out)
	err = copyImagePart(writer, "metadata", "incus.tar.xz", parts[0])
	_ = writer.Close()
	if err == nil {
		t.Fatal("path replacement after verification was accepted")
	}
}

func TestImagePrunePlanKeepsCurrentPreviousAndRunning(t *testing.T) {
	a, b, c, d := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64), strings.Repeat("d", 64)
	plan, err := planImagePrune([]string{a, b, c, d, d}, []string{a}, []string{b}, []string{c})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.Retain, ",") != strings.Join([]string{a, b, c}, ",") {
		t.Fatalf("retain = %v", plan.Retain)
	}
	if len(plan.Delete) != 1 || plan.Delete[0] != d {
		t.Fatalf("delete = %v", plan.Delete)
	}
	if _, err := planImagePrune([]string{"invalid"}, []string{a}, nil, nil); err == nil {
		t.Fatal("invalid imported inventory was ignored")
	}
}

func writeSupplyFixture(t *testing.T, l lease, metadata, rootfs []byte, recipeDigest string) string {
	t.Helper()
	root := t.TempDir()
	// testing.TempDir's per-test subdirectory can inherit a group-writable
	// mode under the host's umask. Model the protected production parent
	// explicitly rather than weakening validateSupplyParent for the fixture.
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	oldFile, oldRoot := defaultImageSupplyFile, imageSupplyRoot
	defaultImageSupplyFile = filepath.Join(root, "compute-image-supply.json")
	imageSupplyRoot = filepath.Join(root, "artifacts")
	t.Cleanup(func() {
		defaultImageSupplyFile, imageSupplyRoot = oldFile, oldRoot
	})
	if err := os.MkdirAll(filepath.Join(imageSupplyRoot, "image"), 0700); err != nil {
		t.Fatal(err)
	}
	metadataPath := filepath.Join(imageSupplyRoot, "image", "incus.tar.xz")
	rootfsPath := filepath.Join(imageSupplyRoot, "image", "rootfs.squashfs")
	if err := os.WriteFile(metadataPath, metadata, 0400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rootfsPath, rootfs, 0400); err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256String(append(metadata, rootfs...))
	target := computeimage.Target{Architecture: l.ImageArchitecture, Interface: "incus_" + l.Isolation}
	release := computeimage.ArtifactRelease{
		Entry: computeimage.Entry{Catalog: "anas", Name: "runner", Revision: "r1", Target: target, Fingerprint: fingerprint, RecipeDigest: recipeDigest},
		Artifact: computeimage.Artifact{Version: computeimage.ArtifactVersion, Target: target, Format: computeimage.ArtifactSplit, Fingerprint: fingerprint,
			Parts: []computeimage.ArtifactPart{{Role: "metadata", SHA256: sha256String(metadata), Size: int64(len(metadata))}, {Role: "rootfs", SHA256: sha256String(rootfs), Size: int64(len(rootfs))}}},
	}
	doc := localImageSupply{Version: computeimage.ImageSupplyVersion, Images: []localSupplyImage{{
		SuppliedImage: computeimage.SuppliedImage{Resolution: computeimage.Resolution{
			Reference: computeimage.Reference{Catalog: "anas", Name: "runner", Revision: "r1"}, Target: target, Fingerprint: l.ImageAllowlist[0],
			CatalogDigest: strings.Repeat("d", 64), RecipeDigest: recipeDigest,
		}, Release: release},
		MetadataPath: metadataPath, RootFSPath: rootfsPath,
	}}}
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := defaultImageSupplyFile
	if err := os.WriteFile(path, append(body, '\n'), 0400); err != nil {
		t.Fatal(err)
	}
	return path
}

func sha256String(body []byte) string {
	sum := sha256.Sum256(body)
	return fmt.Sprintf("%x", sum[:])
}

// Incus 7.0.2 counts stored project images against limits.disk. The limit
// carries the allowlisted images on top of the instance budget, so an instance
// using its whole quota still fits (INCUS-R-030).
func TestProjectDiskLimitCarriesImageAllowance(t *testing.T) {
	container, vm := testLease(t, "container"), testLease(t, "vm")
	if projectDiskLimit(container) != "320GiB" || projectDiskLimit(vm) != "331680MiB" {
		t.Fatal("a lease without stored images must keep its instance budget unchanged")
	}
	container.ImageBytes, vm.ImageBytes = 93<<20+1, 93<<20+1
	if got := projectDiskLimit(container); got != "327774MiB" {
		t.Fatalf("container limits.disk = %q, want 320GiB + 94MiB", got)
	}
	if got := projectDiskLimit(vm); got != "331774MiB" {
		t.Fatalf("VM limits.disk = %q, want 8 x (40GiB + 500MiB) + 94MiB", got)
	}
	container.VolumeGiB = 10
	if got := projectDiskLimit(container); got != "338014MiB" {
		t.Fatalf("container with volumes limits.disk = %q", got)
	}
}

func TestEnsureBudgetsStoredAllowlistImagesAndInspectAgrees(t *testing.T) {
	d := newFakeDaemon(t)
	d.imageFilter = func(image *imageRecord) { image.Size = 93<<20 + 1 }
	l := testLease(t, "container")
	l.ImageAllowlist = append(l.ImageAllowlist, strings.Repeat("b", 64))
	c := d.clientFor(t)
	if _, err := ensure(context.Background(), c, l); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if got := d.projects[l.Sandbox]["limits.disk"]; got != "327867MiB" {
		t.Fatalf("limits.disk = %q, want 320GiB + 2 x (93MiB + 1 byte) rounded up", got)
	}
	result, err := inspect(context.Background(), c, l)
	if err != nil || !result.Ready || !result.QuotaEnforced {
		t.Fatalf("inspect must accept the image allowance it reads back: %+v %v", result, err)
	}
	// A quota without the allowance is drift, not a ready lease.
	d.projects[l.Sandbox]["limits.disk"] = "320GiB"
	if result, err := inspect(context.Background(), c, l); err != nil || result.Ready {
		t.Fatalf("inspect accepted a limit without the image allowance: %+v %v", result, err)
	}
}

func TestEnsureBudgetsImageBeforeImportAndConvergesToDaemonSize(t *testing.T) {
	d := newFakeDaemon(t)
	l := testLease(t, "container")
	metadata := bytes.Repeat([]byte("m"), 1<<20)
	rootfs := bytes.Repeat([]byte("r"), 2<<20+7)
	sum := sha256String(append(metadata, rootfs...))
	l.ImageAllowlist = []string{sum}
	d.missingImages[sum] = true
	l.ImageSupplyFile = writeSupplyFixture(t, l, metadata, rootfs, strings.Repeat("c", 64))
	c := d.clientFor(t)
	if _, err := ensure(context.Background(), c, l); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	want := fmt.Sprintf("%dMiB", 320*1024+4)
	if d.limitAtImport != want {
		t.Fatalf("limit at import = %q, want %q: the import must already be budgeted", d.limitAtImport, want)
	}
	if got := d.projects[l.Sandbox]["limits.disk"]; got != want {
		t.Fatalf("limits.disk after import = %q, want %q", got, want)
	}
	// The daemon's own figure wins when it differs from the artifact parts.
	record := d.importedImages[sum]
	record.Size = 5 << 20
	d.importedImages[sum] = record
	if _, err := ensure(context.Background(), c, l); err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if got := d.projects[l.Sandbox]["limits.disk"]; got != fmt.Sprintf("%dMiB", 320*1024+5) {
		t.Fatalf("limits.disk did not converge to the daemon-reported size: %q", got)
	}
	if result, err := inspect(context.Background(), c, l); err != nil || !result.Ready {
		t.Fatalf("inspect after convergence: %+v %v", result, err)
	}
}
