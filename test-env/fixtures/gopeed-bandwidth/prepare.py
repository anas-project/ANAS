#!/usr/bin/env python3
"""Explicit administrator fixture; never installed or exposed by hostd."""
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import json
import signal
import shutil
import subprocess
import sys
import tarfile
import tempfile

assert os.geteuid() == 0 and len(sys.argv) == 4
# A transport disconnect must not interrupt cleanup or destroy final evidence.
signal.signal(signal.SIGHUP, signal.SIG_IGN)
def announce(*values):
    try:
        print(*values, flush=True)
    except (BrokenPipeError, OSError):
        pass
archive, expected, binary = Path(sys.argv[1]), sys.argv[2], Path(sys.argv[3])
assert re.fullmatch(r'/tmp/anas-gpd-bandwidth-inputs-[A-Za-z0-9_.-]+\.tar\.gz', str(archive))
assert re.fullmatch('[0-9a-f]{64}', expected)
assert archive.is_file() and not archive.is_symlink() and archive.stat().st_size <= 16 << 20
raw = archive.read_bytes()
assert hashlib.sha256(raw).hexdigest() == expected
with gzip.GzipFile(fileobj=io.BytesIO(raw)) as gz:
    unpacked = gz.read((32 << 20)+1)
assert len(unpacked) <= 32 << 20
root = Path(tempfile.mkdtemp(prefix='anas-gpd-bandwidth-', dir='/tmp'))
os.chmod(root, 0o700)
evidence = Path(tempfile.mkdtemp(prefix='anas-gpd-bandwidth-evidence-', dir='/tmp'))
os.chmod(evidence, 0o700)
receipt = {'fixture': str(root), 'evidence': str(evidence)}
announce('FIXTURE', root)
announce('EVIDENCE', evidence)
try:
    with tarfile.open(fileobj=io.BytesIO(unpacked), mode='r:') as tf:
        assert sorted(m.name for m in tf.getmembers()) == ['gopeed-m8-network.test', 'peer.py', 'run.py']
        for member in tf.getmembers():
            assert member.isfile() and member.size < 8 << 20
            target = root/('network.test' if member.name.endswith('.test') else member.name)
            target.write_bytes(tf.extractfile(member).read())
            os.chmod(target, 0o700 if target.name == 'network.test' else 0o600)
    data = binary.read_bytes()
    assert hashlib.sha256(data).hexdigest() == '8a581d66d1420f9cd188a0cfe1324e26bbaf3270aa251e08158deb685066f208'
    (root/'gopeed').write_bytes(data)
    os.chmod(root/'gopeed', 0o700)
    before = subprocess.check_output(['ip', '-j', 'link', 'show'])
    newly_loaded = not Path('/sys/module/ifb').exists()
    if newly_loaded:
        subprocess.run(['/usr/sbin/modprobe', 'ifb', 'numifbs=0'], check=True)
    assert Path('/sys/module/ifb').exists()
    receipt['ifb_newly_loaded'] = newly_loaded
    announce('IFB_NEWLY_LOADED', newly_loaded)
    env = dict(os.environ, ANAS_INITIAL_NETNS=os.readlink('/proc/self/ns/net'))
    with (evidence/'run.log').open('wb') as output:
        result = subprocess.run(['timeout', '220', 'unshare', '--mount', '--net', '--pid', '--fork', '--mount-proc',
                                 '/usr/bin/python3', str(root/'run.py'), str(root)], env=env, stdout=output, stderr=output)
    receipt['native_exit'] = result.returncode
    if (root/'result.json').is_file():
        shutil.copyfile(root/'result.json', evidence/'result.json')
    announce('NATIVE_EXIT', result.returncode)
    if result.returncode:
        for log in sorted(root.glob('gopeed-*.log')):
            shutil.copyfile(log, evidence/log.name)
    after = subprocess.check_output(['ip', '-j', 'link', 'show'])
    receipt['host_interfaces_unchanged'] = before == after
    announce('HOST_INTERFACES_UNCHANGED', before == after)
    assert before == after
    if result.returncode:
        raise SystemExit(result.returncode)
finally:
    shutil.rmtree(root)
    receipt['fixture_removed'] = not root.exists()
    (evidence/'receipt.json').write_text(json.dumps(receipt, indent=2))
    announce('FIXTURE_REMOVED', not root.exists())
