#!/usr/bin/env python3
# TEST_CASES: GPD-T-032
"""Load exact already-built release images only inside the new marked guest."""
from pathlib import Path
import hashlib
import json
import os
import subprocess

if (os.geteuid() != 0 or
        Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
        not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-') or
        'anas_fileaccess_fixture=1' not in Path('/proc/cmdline').read_text().split()):
    raise SystemExit('marked release-stack guest required')
docker = ['docker', '--host', 'unix:///run/docker.sock']
if subprocess.check_output(docker+['info', '--format', '{{.DockerRootDir}}'], text=True, timeout=15).strip() != '/fixture/docker':
    raise SystemExit('wrong Docker root')
root = Path('/inputs/release')
images = {}
for filename in ['built-images.json', 'postgres-built.json']:
    proof = json.loads((root/filename).read_text())
    if not proof.get('passed'):
        raise SystemExit('completed original build proof required')
    images.update(proof['images'])
for name in ['traefik', 'postgres', 'llng', 'gopeed']:
    with (root/(name+'.tar')).open('rb') as f:
        if hashlib.file_digest(f, 'sha256').hexdigest() != images[name]['archive_sha256']:
            raise SystemExit('release archive changed')
    subprocess.run(docker+['load', '-i', str(root/(name+'.tar'))], check=True, timeout=180)
    observed = json.loads(subprocess.check_output(docker+['image', 'inspect', images[name]['image_id']], timeout=20))[0]
    if observed['Id'] != images[name]['image_id'] or observed['Architecture'] != 'amd64':
        raise SystemExit('release image identity changed')
    print('CORE_RELEASE_IMAGE_LOADED='+name, flush=True)
