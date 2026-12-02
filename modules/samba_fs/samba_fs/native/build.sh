#!/bin/sh
# TEST_CASES: FILEACCESS-T-027
# Compile only the module object against configured Samba 4.23.6 headers.
# No private struct offsets or handwritten ABI mirror are used.
set -eu
source_dir=$1
output=$2
native=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
cd "$source_dir"
grep -q '^SAMBA_VERSION_MAJOR=4$' VERSION
grep -q '^SAMBA_VERSION_MINOR=23$' VERSION
grep -q '^SAMBA_VERSION_RELEASE=6$' VERSION
cp "$native/vfs_anas_home.c" source3/modules/vfs_anas_home.c
test "$(dpkg-query -W -f='${Version}' samba)" = '2:4.23.6+dfsg-1ubuntu2.2'
runtime=$(smbd --version)
case "$runtime" in 'Version 4.23.6-'*) ;; *) echo 'native adapter requires the exact Samba 4.23.6 runtime' >&2; exit 1 ;; esac
version=${runtime#Version }
case "$version" in *[!A-Za-z0-9:+._-]*) exit 1 ;; esac
printf '#define ANAS_SAMBA_RUNTIME_VERSION "%s"\n' "$version" > source3/modules/anas_home_build.h
if ! grep -q "SAMBA3_MODULE('vfs_anas_home'" source3/modules/wscript_build; then
  cat >> source3/modules/wscript_build <<'WAF'

bld.SAMBA3_MODULE('vfs_anas_home', subsystem='vfs',
    source='vfs_anas_home.c', deps='samba-util', init_function='',
    internal_module=False, enabled=True)
WAF
fi
CC=${CC:-gcc} ./configure --with-system-mitkrb5 --without-ad-dc --without-ads --without-ldap --disable-python \
  --without-pam --without-systemd --disable-cups --disable-iprint \
  --without-libarchive --without-acl-support --without-utmp \
  --disable-cephfs --disable-glusterfs --without-cluster-support \
  --with-shared-modules='!DEFAULT,!FORCED,vfs_anas_home'
PYTHONHASHSEED=1 ./buildtools/bin/waf build --targets=vfs_anas_home.objlist -j2
object=$(find bin/default/source3/modules -name 'vfs_anas_home.c.*.o')
test "$(printf '%s\n' "$object" | wc -l)" -eq 1
test -f "$object"
# Resolve the Samba symbols in the already loaded smbd, not against private
# libraries from this throwaway build tree. libc is the only added dependency.
${CC:-gcc} -shared -Wl,-z,relro,-z,now -o "$output" "$object"
test -s "$output"
