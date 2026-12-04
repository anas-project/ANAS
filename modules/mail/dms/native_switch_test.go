// TEST_CASES: MAILMOD-T-125
package dms

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// MAILMOD-T-125 (MAILMOD-R-077): a changed native_inbound declaration is
// adopted at startup only after the old generation is drained (no retained
// admission, empty Postfix queue), with a never-used generation; the old
// native state is archived unchanged and undrained or reused switches refuse.

func nativeSwitchFixture(t *testing.T) (*Adapter, string) {
	t.Helper()
	a, in := fixture(t)
	a.NativeInbound = nativeTestConfig()
	a.NativeInbound.ReceivingMode = "direct"
	spool := filepath.Join(t.TempDir(), "spool")
	for _, name := range []string{"active", "deferred", "hold", "incoming", "maildrop"} {
		if err := os.MkdirAll(filepath.Join(spool, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.prepareNativeAdmission([]string{spool}); err != nil {
		t.Fatal("initial preparation", err)
	}
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	return a, spool
}

func nativeSwitchConfig(generation string) *NativeInboundConfig {
	c := nativeTestConfig()
	c.Generation = generation
	return c
}

func nativeStateBytes(t *testing.T, a *Adapter) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(a.StateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestNativeSwitchAfterDrainArchivesOldGeneration(t *testing.T) {
	a, spool := nativeSwitchFixture(t)
	before, err := a.load()
	if err != nil || len(before.NativeAdmission.Bindings) == 0 {
		t.Fatal("fixture has no bindings", err)
	}
	old := before.NativeAdmission
	a.NativeInbound = nativeSwitchConfig("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	if err = a.prepareNativeAdmission([]string{spool}); err != nil {
		t.Fatal("drained switch refused", err)
	}
	after, err := a.load()
	if err != nil || !reflect.DeepEqual(after.NativeAdmission.Config, *a.NativeInbound) || len(after.NativeAdmission.Admissions) != 0 {
		t.Fatal("new declaration not adopted", err)
	}
	if len(after.NativeAdmission.Bindings) != len(old.Bindings) {
		t.Fatal("recipient bindings not rebuilt for the new generation", after.NativeAdmission.Bindings)
	}
	for _, b := range after.NativeAdmission.Bindings {
		if b.Pin.Generation != a.NativeInbound.Generation || b.ClosedSequence != nil {
			t.Fatal("binding not opened in the new generation", b)
		}
	}
	if !reflect.DeepEqual(after.Boxes, before.Boxes) {
		t.Fatal("mailbox state changed by the switch")
	}
	archived, err := os.ReadFile(filepath.Join(a.StateDir, nativeHistoryDir, old.Config.Generation+".json"))
	want, _ := json.Marshal(old)
	if err != nil || !bytes.Equal(archived, want) {
		t.Fatal("old generation not archived unchanged", err)
	}
	pin, err := a.nativeRecipient("alice@example.test")
	if err != nil || pin.Generation != a.NativeInbound.Generation {
		t.Fatal("new generation does not admit mail", pin, err)
	}
	if _, err = a.reserveNative("QSWITCH0001", strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
		t.Fatal("reservation in the new generation", err)
	}
}

func TestNativeSwitchRefusesUndrainedOrReusedGeneration(t *testing.T) {
	t.Run("retained admission", func(t *testing.T) {
		a, spool := nativeSwitchFixture(t)
		pin, err := a.nativeRecipient("alice@example.test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.reserveNative("QRETAINED01", strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
			t.Fatal(err)
		}
		raw := nativeStateBytes(t, a)
		a.NativeInbound = nativeSwitchConfig("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
		if a.prepareNativeAdmission([]string{spool}) == nil || !bytes.Equal(raw, nativeStateBytes(t, a)) {
			t.Fatal("switch with a retained admission was not refused unchanged")
		}
	})
	t.Run("queued mail", func(t *testing.T) {
		a, spool := nativeSwitchFixture(t)
		if err := os.WriteFile(filepath.Join(spool, "deferred", "QUEUED"), []byte("queued"), 0600); err != nil {
			t.Fatal(err)
		}
		raw := nativeStateBytes(t, a)
		a.NativeInbound = nativeSwitchConfig("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
		if a.prepareNativeAdmission([]string{spool}) == nil || !bytes.Equal(raw, nativeStateBytes(t, a)) {
			t.Fatal("switch with queued mail was not refused unchanged")
		}
		if _, err := os.Stat(filepath.Join(a.StateDir, nativeHistoryDir)); !os.IsNotExist(err) {
			t.Fatal("refused switch wrote an archive")
		}
	})
	t.Run("same generation", func(t *testing.T) {
		a, spool := nativeSwitchFixture(t)
		a.NativeInbound = nativeSwitchConfig(a.NativeInbound.Generation)
		if a.prepareNativeAdmission([]string{spool}) == nil {
			t.Fatal("changed declaration reused its generation")
		}
	})
	t.Run("returning to an archived generation", func(t *testing.T) {
		a, spool := nativeSwitchFixture(t)
		first := *a.NativeInbound
		a.NativeInbound = nativeSwitchConfig("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
		if err := a.prepareNativeAdmission([]string{spool}); err != nil {
			t.Fatal(err)
		}
		a.NativeInbound = &first
		if a.prepareNativeAdmission([]string{spool}) == nil {
			t.Fatal("archived generation was reused")
		}
	})
}

func TestNativeSwitchRetriesAfterArchiveBeforeStateWrite(t *testing.T) {
	a, spool := nativeSwitchFixture(t)
	before, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	next := nativeSwitchConfig("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	a.NativeInbound = next
	if err = a.archiveDrainedNativeAdmission(before, []string{spool}); err != nil {
		t.Fatal(err)
	}
	// A crash here leaves the old state with its archive already written.
	if err = a.prepareNativeAdmission([]string{spool}); err != nil {
		t.Fatal("retry after archive refused", err)
	}
	if after, err := a.load(); err != nil || after.NativeAdmission.Config.Generation != next.Generation {
		t.Fatal("retry did not adopt the new declaration", err)
	}
}
