//go:build linux

package hostsetup

import (
	"os"
	"syscall"
)

// Superblock magic numbers from statfs(2) for the types setup tells apart.
var filesystemMagic = map[int64]string{
	0x9123683e: "btrfs", 0xef53: "ext4", 0x58465342: "xfs", 0x2fc12fc1: "zfs", 0xf2f52010: "f2fs",
	0xca451a4e: "bcachefs", 0x01021994: "tmpfs", 0x858458f6: "ramfs", 0x6969: "nfs", 0xff534d42: "cifs",
	0x65735546: "fuse", 0x794c7630: "overlay", 0x4d44: "vfat", 0x5346544e: "ntfs", 0x2011bab0: "exfat",
}

func filesystemOf(path string) (Filesystem, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Filesystem{}, err
	}
	name, ok := filesystemMagic[int64(st.Type)]
	if !ok {
		name = "other"
	}
	return Filesystem{Type: name, Btrfs: name == "btrfs", FreeBytes: st.Bavail * uint64(st.Bsize), TotalBytes: st.Blocks * uint64(st.Bsize)}, nil
}

func ownerUID(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}
