package dms

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func releaseTestLog(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, line := range lines {
		if _, err = f.WriteString(line); err != nil {
			t.Fatal(err)
		}
	}
}

func releaseLine(program, message string) string {
	return string(deliveryTestLine(program, message))
}

func TestNativeAdmissionReleaseAfterQueueRemoval(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	pin, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	// Fill the fixture limit of 8: QREL00001, QREL00002 and six others.
	for _, queue := range []string{"QREL00001", "QREL00002", "QFILL0001", "QFILL0002", "QFILL0003", "QFILL0004", "QFILL0005", "QFILL0006"} {
		if _, err = a.reserveNative(queue, strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = a.reserveNative("QREL00003", strings.Repeat("a", 64), []nativeRecipientPin{pin}); err == nil {
		t.Fatal("full admission list accepted another message")
	}
	dir := t.TempDir()
	current, rotated := filepath.Join(dir, "mail.log"), filepath.Join(dir, "mail.log.1")
	logs := []string{rotated, current}
	// Only the fixed qmgr record releases. Another program or an unfinished
	// line with the same text must not.
	releaseTestLog(t, current,
		releaseLine("postfix/smtpd", "QREL00002: removed"),
		releaseLine("postfix/qmgr", "QREL00001: removed"),
		strings.TrimSuffix(releaseLine("postfix/qmgr", "QREL00002: removed"), "\n"))
	removed := a.nativeLog.removedNativeQueues(t.Context(), logs)
	if !removed["QREL00001"] || removed["QREL00002"] || len(removed) != 1 {
		t.Fatal("unexpected removed queues", removed)
	}
	if err = a.releaseNativeAdmissions(removed); err != nil {
		t.Fatal(err)
	}
	state, err := a.load()
	if err != nil || len(state.NativeAdmission.Admissions) != 7 || state.NativeAdmission.Admissions[0].QueueID != "QREL00002" || state.NativeAdmission.Sequence != 8 {
		t.Fatal("release did not keep the unfinished admission and the sequence", err)
	}
	if _, err = a.reserveNative("QREL00003", strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
		t.Fatal("released capacity was not reusable", err)
	}
	// copytruncate: the rest moves to mail.log.1 and mail.log is emptied.
	raw, _ := os.ReadFile(current)
	releaseTestLog(t, rotated, string(raw)+"\n")
	if err = os.Truncate(current, 0); err != nil {
		t.Fatal(err)
	}
	releaseTestLog(t, current, releaseLine("postfix/qmgr", "QREL00003: removed"))
	removed = a.nativeLog.removedNativeQueues(t.Context(), logs)
	if !removed["QREL00002"] || !removed["QREL00003"] {
		t.Fatal("rotation lost removals", removed)
	}
	if err = a.releaseNativeAdmissions(removed); err != nil {
		t.Fatal(err)
	}
	if again := a.nativeLog.removedNativeQueues(t.Context(), logs); len(again) != 0 {
		t.Fatal("already read lines were read again", again)
	}
	state, _ = a.load()
	if len(state.NativeAdmission.Admissions) != 6 || state.NativeAdmission.Sequence != 9 || state.NativeAdmission.Admissions[0].QueueID != "QFILL0001" {
		t.Fatal("finished admissions were retained")
	}
}

func TestNativeAddressPendingUntilQueueRemoved(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	pin, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.reserveNative("QPEND0001", strings.Repeat("a", 64), []nativeRecipientPin{pin}); err != nil {
		t.Fatal(err)
	}
	state, err := a.load()
	if err != nil || !nativeAddressPending(state.NativeAdmission, "alice@example.test") || nativeAddressPending(state.NativeAdmission, "bob@example.test") {
		t.Fatal("unfinished message must hold only its own address", err)
	}
	if err = a.releaseNativeAdmissions(map[string]bool{"QPEND0001": true}); err != nil {
		t.Fatal(err)
	}
	if state, err = a.load(); err != nil || nativeAddressPending(state.NativeAdmission, "alice@example.test") {
		t.Fatal("finished message still holds the address", err)
	}
}
