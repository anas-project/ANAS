#!/usr/bin/env python3
# TEST_CASES: GPD-T-036
"""An explicit test derivative: current runtime over the frozen engine/UI.

This does not claim an original release Dockerfile rebuild. No container is
started and no service/credential is copied into its filesystem.
"""
from pathlib import Path
import hashlib
import json
import os
import subprocess

if (os.geteuid() != 0 or
        Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
        not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-') or
        'anas_fileaccess_fixture=1' not in Path('/proc/cmdline').read_text().split()):
    raise SystemExit('marked public-target guest required')
docker = ['docker', '--host', 'unix:///run/docker.sock']
if subprocess.check_output(docker+['info', '--format', '{{.DockerRootDir}}'], text=True, timeout=15).strip() != '/fixture/docker':
    raise SystemExit('wrong Docker root')
root = Path('/fixture/public-runtime-build')
root.mkdir(mode=0o700)
base = json.loads(Path('/inputs/release/built-images.json').read_text())['images']['gopeed']['image_id']
name = 'anas-public-runtime-assembly'
tag = 'ghcr.io/anas-project/anas-gopeed:0.1.0-r1'
sources = {n: Path('/inputs/bin')/n for n in (
    'anas-gopeed', 'engine-guard', 'file-access-guard', 'file-access-prepare')}
sources['gopeed'] = Path('/inputs/bin/gopeed-current')
engine_proof = json.loads(Path('/inputs/gopeed-current-proof.json').read_text())
if hashlib.sha256(sources['gopeed'].read_bytes()).hexdigest() != engine_proof['binary_sha256']:
    raise RuntimeError('current patched engine provenance mismatch')
patches = Path('/inputs/formal-gopeed/engine/patches')
for filename, digest in engine_proof['patches'].items():
    if Path(filename).name != filename or hashlib.sha256((patches/filename).read_bytes()).hexdigest() != digest:
        raise RuntimeError('current engine patch provenance mismatch')
expected = {n: hashlib.sha256(p.read_bytes()).hexdigest() for n, p in sources.items()}
subprocess.run(docker+['create', '--name', name, base], check=True, timeout=30)
try:
    observed = json.loads(subprocess.check_output(docker+['inspect', name], timeout=15))[0]
    if observed['Image'] != base or observed['State']['Status'] != 'created' or observed['State']['Pid'] != 0 or observed['Mounts']:
        raise RuntimeError('assembly is not an unused original filesystem')
    for binary, source in sources.items():
        subprocess.run(docker+['cp', str(source), name+':/'+binary], check=True, timeout=30)
    # Keep the distributed patch record consistent with the executable. The
    # original upstream LICENSE remains in the unchanged base filesystem.
    subprocess.run(docker+['cp', str(patches)+'/.', name+':/licenses/gopeed/patches/'], check=True, timeout=30)
    for binary in ('anas-gopeed', 'engine-guard', 'gopeed', 'file-access-guard', 'file-access-prepare'):
        path = root/binary
        subprocess.run(docker+['cp', name+':/'+binary, str(path)], check=True, timeout=30)
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        if binary in expected and digest != expected[binary]:
            raise RuntimeError('current runtime binary mismatch')
        original = json.loads(Path('/inputs/release/built-images.json').read_text())['images']['gopeed']
        if binary not in expected and digest != original[binary+'_sha256']:
            raise RuntimeError('frozen engine/helper changed')
    image = subprocess.check_output(docker+['commit', name, tag], text=True, timeout=60).strip()
    if not image.startswith('sha256:') or image == base:
        raise RuntimeError('missing explicit derivative identity')
    proof = {'passed': True, 'scope': 'current runtime test derivative, not an original release rebuild',
             'base_image_id': base, 'image_id': image, 'current_binaries': expected,
             'original_ui_preserved': True, 'current_engine_proof': engine_proof,
             'created_not_started': True}
    Path('/fixture/public-runtime-image.json').write_text(json.dumps(proof, indent=2)+'\n')
    os.chmod('/fixture/public-runtime-image.json', 0o600)
    print('CURRENT_PUBLIC_RUNTIME_DERIVATIVE_VERIFIED=true')
finally:
    subprocess.run(docker+['rm', name], check=True, timeout=30)
