package dms

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeAdmissionReinstallsOnlyAfterRestart(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "CONTAINER_START")
	oldMarker, oldConfigure := dmsRestartMarker, configureNativeAdmission
	t.Cleanup(func() { dmsRestartMarker, configureNativeAdmission = oldMarker, oldConfigure })
	dmsRestartMarker = marker
	calls := 0
	want := errors.New("install failed")
	configureNativeAdmission = func(_ context.Context, c *NativeInboundConfig) error {
		calls++
		if c == nil {
			t.Fatal("missing native inbound config")
		}
		return want
	}
	a := &Adapter{NativeInbound: &NativeInboundConfig{}}

	// New container: user-patches.sh installs after docker-mailserver setup.
	if err := a.ReinstallNativeAdmissionAfterRestart(context.Background()); err != nil || calls != 0 {
		t.Fatalf("new container: err=%v calls=%d", err, calls)
	}
	if err := os.WriteFile(marker, []byte("date\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Restarted container: the seal must be rewritten for this instance.
	if err := a.ReinstallNativeAdmissionAfterRestart(context.Background()); !errors.Is(err, want) || calls != 1 {
		t.Fatalf("restart: err=%v calls=%d", err, calls)
	}
	// Without native inbound there is nothing to install.
	if err := (&Adapter{}).ReinstallNativeAdmissionAfterRestart(context.Background()); err != nil || calls != 1 {
		t.Fatalf("disabled: err=%v calls=%d", err, calls)
	}
}
