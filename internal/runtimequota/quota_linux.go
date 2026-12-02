//go:build linux

package runtimequota

import (
	"encoding/binary"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Linux include/uapi/linux/{btrfs.h,btrfs_tree.h}. Quota-tree headers use
// native endian; on-disk qgroup records are explicitly little endian.
const (
	ioctlSubvolInfo  = 0x81f8943c
	ioctlTreeSearch  = 0xd0009411
	ioctlQgroupLimit = 0x8030942b
	ioctlSync        = 0x9408
)

type searchKey struct {
	Tree, MinObject, MaxObject, MinOffset, MaxOffset, MinTrans, MaxTrans uint64
	MinType, MaxType, Count, Unused                                      uint32
	Reserved                                                             [4]uint64
}
type searchArgs struct {
	Key    searchKey
	Buffer [3992]byte
}
type limitArgs struct{ Group, Flags, MaxReferenced, MaxExclusive, ReservedReferenced, ReservedExclusive uint64 }
type nativeVolume struct {
	file *os.File
	tree uint64
}

func (v *nativeVolume) id() uint64 { return v.tree }
func ioctl(fd uintptr, request uintptr, value unsafe.Pointer) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, request, uintptr(value))
	if errno != 0 {
		return errno
	}
	return nil
}
func openVolume(directory *os.File) (volume, error) {
	if directory == nil {
		return nil, ErrUnavailable
	}
	info, err := directory.Stat()
	if err != nil || !info.IsDir() {
		return nil, ErrUnavailable
	}
	var fs unix.Statfs_t
	if unix.Fstatfs(int(directory.Fd()), &fs) != nil {
		return nil, ErrUnavailable
	}
	if fs.Type != unix.BTRFS_SUPER_MAGIC {
		return nil, ErrUnsupported
	}
	// GET_SUBVOL_INFO alone reports the containing subvolume even for an
	// ordinary directory. Inode 256 is required to bind the directory itself.
	var st unix.Stat_t
	if unix.Fstat(int(directory.Fd()), &st) != nil {
		return nil, ErrUnavailable
	}
	if st.Ino != 256 {
		return nil, ErrSubvolume
	}
	var raw [504]byte
	if ioctl(directory.Fd(), ioctlSubvolInfo, unsafe.Pointer(&raw[0])) != nil {
		return nil, ErrUnavailable
	}
	id := binary.NativeEndian.Uint64(raw[:8])
	flags := binary.NativeEndian.Uint64(raw[288:296])
	if id < 256 || flags&1 != 0 {
		return nil, ErrSubvolume
	} // Never limit the FS root or a read-only backup.
	return &nativeVolume{directory, id}, nil
}
func (v *nativeVolume) item(kind uint32, id uint64) ([]byte, error) {
	if kind != statusKey && kind != infoKey && kind != limitKey || kind == statusKey && id != 0 || kind != statusKey && id != v.tree {
		return nil, ErrUnavailable
	}
	args := searchArgs{Key: searchKey{Tree: 8, MinOffset: id, MaxOffset: id, MaxTrans: ^uint64(0), MinType: kind, MaxType: kind, Count: 1}}
	err := ioctl(v.file.Fd(), ioctlTreeSearch, unsafe.Pointer(&args))
	if err == unix.ENOENT || err == unix.ENOTCONN {
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	return decodeItem(&args, kind, id)
}
func decodeItem(args *searchArgs, kind uint32, id uint64) ([]byte, error) {
	if args.Key.Count == 0 {
		return nil, nil
	}
	if args.Key.Count != 1 {
		return nil, ErrUnavailable
	}
	raw := args.Buffer[:]
	order := binary.NativeEndian
	length := int(order.Uint32(raw[28:32]))
	if order.Uint64(raw[8:16]) != 0 || order.Uint64(raw[16:24]) != id || order.Uint32(raw[24:28]) != kind || length > len(raw)-32 {
		return nil, ErrUnavailable
	}
	return append([]byte{}, raw[32:32+length]...), nil
}
func (v *nativeVolume) sync() error {
	if ioctl(v.file.Fd(), ioctlSync, nil) != nil {
		return ErrUnavailable
	}
	return nil
}
func (v *nativeVolume) set(limit uint64) error {
	// The qgroup is always derived from the authorized subvolume descriptor.
	// Only MAX_RFER is modified; unrelated filesystem settings are untouched.
	args := limitArgs{Group: v.tree, Flags: 1, MaxReferenced: limit}
	if ioctl(v.file.Fd(), ioctlQgroupLimit, unsafe.Pointer(&args)) != nil {
		return ErrUnavailable
	}
	return nil
}
func AvailableBytes(directory *os.File) (uint64, error) {
	if directory == nil {
		return 0, ErrUnavailable
	}
	var stat unix.Statfs_t
	if unix.Fstatfs(int(directory.Fd()), &stat) != nil || stat.Bsize <= 0 || stat.Bavail > ^uint64(0)/uint64(stat.Bsize) {
		return 0, ErrUnavailable
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}
