//go:build linux

package runtimequota

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

func TestBtrfsUAPIStructLayout(t *testing.T) {
	if unsafe.Sizeof(searchKey{}) != 104 || unsafe.Sizeof(searchArgs{}) != 4096 || unsafe.Sizeof(limitArgs{}) != 48 {
		t.Fatal("Btrfs UAPI layout differs")
	}
}
func TestBtrfsTreeSearchRejectsWrongOwnerAndMalformedItem(t *testing.T) {
	a := searchArgs{Key: searchKey{Count: 1}}
	o := binary.NativeEndian
	o.PutUint64(a.Buffer[16:24], 300)
	o.PutUint32(a.Buffer[24:28], infoKey)
	o.PutUint32(a.Buffer[28:32], 40)
	if _, err := decodeItem(&a, infoKey, 300); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeItem(&a, infoKey, 301); err == nil {
		t.Fatal("another subvolume accepted")
	}
	o.PutUint32(a.Buffer[28:32], 4096)
	if _, err := decodeItem(&a, infoKey, 300); err == nil {
		t.Fatal("truncated item accepted")
	}
}
