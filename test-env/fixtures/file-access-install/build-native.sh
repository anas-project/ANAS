#!/bin/bash
# TEST_CASES: FILEACCESS-T-027
set -euo pipefail
test "$$" -ne 1
test "$(cat /run/anas-fileaccess-install/marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
grep -qw 'anas_fileaccess_fixture=1' /proc/cmdline
mkdir /fixture/native-build
tar -xf /inputs/native-build.tar -C /fixture/native-build
cd /fixture/native-build
python3 - <<'PY'
import hashlib,json
from pathlib import Path
for item in json.loads(Path('manifest.json').read_text()):
    name=Path(item['file'])
    assert len(name.parts)==1 and name.is_file()
    assert hashlib.sha256(name.read_bytes()).hexdigest()==item['sha256']
PY
for package in *.deb; do dpkg-deb -x "$package" /; done
ldconfig
python3 -c "import tarfile; tarfile.open('samba_4.23.6+dfsg.orig.tar.xz').extractall(filter='data')"
bash /inputs/native/build.sh /fixture/native-build/samba-4.23.6 /inputs/bin/anas_home.so
printf 'ANAS_NATIVE_MODULE_BASE64='
base64 -w0 /inputs/bin/anas_home.so
printf '\nANAS_NATIVE_BUILD_PASSED\n'
