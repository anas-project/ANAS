//go:build linux

package runtimelimits

import (
	"encoding/binary"
	"testing"
)

func TestNetlinkAttributesRejectTruncationAndDuplicates(t *testing.T) {
	for _, raw := range [][]byte{{1}, {3, 0, 1, 0}, {8, 0, 1, 0}, {4, 0, 1, 0, 4, 0, 1, 0}} {
		if _, err := attributes(raw); err == nil {
			t.Fatal("invalid netlink accepted")
		}
	}
	raw := make([]byte, 8)
	binary.NativeEndian.PutUint16(raw, 8)
	binary.NativeEndian.PutUint16(raw[2:], 1)
	copy(raw[4:], []byte("htb\x00"))
	m, err := attributes(raw)
	if err != nil || string(m[1]) != "htb\x00" {
		t.Fatal(err)
	}
}
