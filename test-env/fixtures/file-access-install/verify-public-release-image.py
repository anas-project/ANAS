#!/usr/bin/env python3
# TEST_CASES: GPD-T-037
"""Read back original rebuilt image files without replacing or committing them."""
from pathlib import Path
import hashlib
import json
import os
import subprocess


def main():
    if (os.geteuid() != 0 or
            Path('/run/anas-fileaccess-install/marker').read_text() != 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' or
            not Path('/var/lib/cloud/data/instance-id').read_text().startswith('anas-fa-native-') or
            'anas_fileaccess_fixture=1' not in Path('/proc/cmdline').read_text().split()):
        raise SystemExit('marked original-release guest required')
    docker = ['docker', '--host', 'unix:///run/docker.sock']
    def run(*args):
        return subprocess.check_output(docker + list(args), stderr=subprocess.PIPE, timeout=60)
    if run('info', '--format', '{{.DockerRootDir}}').decode().strip() != '/fixture/docker':
        raise SystemExit('wrong Docker root')
    root = Path('/fixture/public-release-extraction')
    root.mkdir(mode=0o700)
    metadata = json.loads(Path('/inputs/release/built-images.json').read_text())
    if metadata.get('passed') is not True:
        raise SystemExit('completed original build required')
    expected = metadata['images']['gopeed']
    image = json.loads(run('image', 'inspect', 'ghcr.io/anas-project/anas-gopeed:0.1.0-r1'))[0]
    if (image['Id'] != expected['image_id'] or image['Architecture'] != 'amd64' or
            image['Config']['Entrypoint'] != ['/anas-gopeed'] or image['Config']['User'] != '65532:65532'):
        raise SystemExit('release image metadata differs')
    # The separate networkless engine verifier consumes this exact observation.
    artifacts = Path('/fixture/artifacts')
    artifacts.mkdir(mode=0o700)
    (artifacts/'gopeed-inspect.json').write_text(json.dumps([image])+'\n')
    name = 'anas-public-release-extraction'
    run('create', '--name', name, '--network', 'none', image['Id'])
    try:
        container = json.loads(run('inspect', name))[0]
        if container['State']['Status'] != 'created' or container['State']['Pid'] != 0 or container['Mounts']:
            raise RuntimeError('extraction container was started or mounted')
        observed = {}
        for binary in ['anas-gopeed', 'engine-guard', 'file-access-guard', 'file-access-prepare', 'gopeed']:
            run('cp', name+':/'+binary, str(root/binary))
            observed[binary] = hashlib.sha256((root/binary).read_bytes()).hexdigest()
            if observed[binary] != expected[binary+'_sha256']:
                raise RuntimeError('release executable differs from original build')
        run('cp', name+':/licenses/gopeed/patches', str(root/'patches'))
        source = Path('/inputs/formal-gopeed/engine/patches')
        if {p.name for p in (root/'patches').iterdir()} != {p.name for p in source.iterdir()}:
            raise RuntimeError('release patch set differs')
        patches = {}
        for p in source.iterdir():
            if not p.is_file() or p.read_bytes() != (root/'patches'/p.name).read_bytes():
                raise RuntimeError('release patch provenance differs')
            patches[p.name] = hashlib.sha256(p.read_bytes()).hexdigest()
        proof = {'passed': True, 'scope': 'original Dockerfile release, extraction only; no derivative commit',
                 'image_id': image['Id'], 'base_image_id': image['Id'], 'original_release_image': True,
                 'current_binaries': observed, 'patches': patches, 'created_not_started': True}
        path = Path('/fixture/public-runtime-image.json')
        with path.open('x') as output:
            json.dump(proof, output, indent=2)
        path.chmod(0o600)
        print('ORIGINAL_PUBLIC_RELEASE_IMAGE_VERIFIED=true')
    finally:
        run('rm', name)


if __name__ == '__main__':
    main()
