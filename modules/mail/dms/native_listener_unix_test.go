// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import "testing"

func TestNativeOwnedUnixListenersConnectedDatagram(t *testing.T) {
	raw := []byte("Num RefCount Protocol Flags Type St Inode Path\n" +
		"0000: 00000002 00000000 00000000 0002 03 100\n" +
		"0001: 00000002 00000000 00000000 0002 01 101 public/postlog\n" +
		"0002: 00000002 00000000 00010000 0001 01 102 private/smtp\n")
	listeners, err := nativeOwnedUnixListeners(raw, map[string]bool{"100": true, "101": true, "102": true})
	if err != nil || len(listeners) != 2 || listeners[0].Family != "unix-dgram" || listeners[0].Address != "/var/spool/postfix/public/postlog" || listeners[1].Address != "/var/spool/postfix/private/smtp" {
		t.Fatalf("incorrect listener set: %+v, %v", listeners, err)
	}
}

func TestNativeOwnedUnixListenersRejectsUnboundOrOutsideListener(t *testing.T) {
	for _, row := range []string{
		"0000: 00000002 00000000 00000000 0002 01 100",
		"0000: 00000002 00000000 00000000 0002 01 100 @hidden",
		"0000: 00000002 00000000 00010000 0001 01 100 /tmp/other",
	} {
		if _, err := nativeOwnedUnixListeners([]byte("Num RefCount Protocol Flags Type St Inode Path\n"+row+"\n"), map[string]bool{"100": true}); err == nil {
			t.Fatalf("unexpected listener accepted: %q", row)
		}
	}
}
