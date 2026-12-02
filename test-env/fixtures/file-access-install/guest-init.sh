#!/bin/sh
# TEST_CASES: FILEACCESS-T-022, FILEACCESS-T-023, FILEACCESS-T-024, FILEACCESS-T-025, FILEACCESS-T-028, GPD-T-003
/bin/busybox mount -t proc proc /proc
if [ "$$" -ne 1 ] || ! /bin/busybox grep -qw 'anas_fileaccess_fixture=1' /proc/cmdline; then
  echo 'Refusing to initialize a non-fixture host' >&2
  exit 2
fi
/bin/busybox mount -t sysfs sysfs /sys
/bin/busybox mount -t devtmpfs devtmpfs /dev
exec >/dev/hvc0 2>&1
echo ANAS_BOOTSTRAP_BEGIN
/bin/busybox modprobe loop
/bin/busybox modprobe squashfs
/bin/busybox mkdir -p /modloop /newroot
/bin/busybox mount -t squashfs -o loop /assets/modloop-virt /modloop || { echo MODLOOP_FAILURE; /bin/busybox poweroff -f; }
/bin/busybox mv /lib/modules /lib/modules-initrd
/bin/busybox ln -s /modloop/modules /lib/modules
for module in virtio_blk ext4 overlay bridge veth br_netfilter ip_tables iptable_nat iptable_filter nf_nat nf_conntrack ifb sch_htb sch_ingress cls_matchall act_mirred act_skbedit act_gact cls_flower; do /bin/busybox modprobe "$module" || echo "MODULE_UNAVAILABLE=$module"; done
if [ -f /inputs/release-build.tar ]; then /bin/busybox modprobe binfmt_misc; fi
/bin/busybox mount -t tmpfs -o mode=0755 tmpfs /newroot
/bin/busybox tar -xzf /assets/samba-dc-rootfs.tgz -C /newroot || { echo ROOTFS_FAILURE; /bin/busybox poweroff -f; }
/bin/busybox mkdir -p /newroot/dev /newroot/proc /newroot/sys /newroot/lib/modules /newroot/fixture /handoff
/bin/busybox mount --bind /dev /newroot/dev
disk_sectors=10485760
if [ -f /inputs/release-build.tar ]; then disk_sectors=25165824; fi
test "$(/bin/busybox cat /sys/block/vda/size)" = "$disk_sectors" || { echo DISK_SCOPE_FAILURE; /bin/busybox poweroff -f; }
/bin/busybox chroot /newroot /usr/sbin/mkfs.ext4 -q -F /dev/vda || { echo FIXTURE_DISK_FAILURE; /bin/busybox poweroff -f; }
/bin/busybox mount -t ext4 /dev/vda /handoff || { echo FIXTURE_MOUNT_FAILURE; /bin/busybox poweroff -f; }
/bin/busybox mv /assets /handoff/assets
/bin/busybox mv /inputs /handoff/inputs
/bin/busybox ln -s /fixture/assets /newroot/assets
/bin/busybox ln -s /fixture/inputs /newroot/inputs
/bin/busybox mount --move /handoff /newroot/fixture
/bin/busybox mount --bind /modloop/modules /newroot/lib/modules
/bin/busybox mount --move /proc /newroot/proc
/bin/busybox mount --move /sys /newroot/sys
exec /bin/busybox switch_root /newroot /bin/bash /inputs/guest-bootstrap.sh
